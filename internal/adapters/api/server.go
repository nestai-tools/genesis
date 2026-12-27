// Package api exposes a local, authenticated subset of the Genesis actions.
// A workspace is always resolved by the server, never supplied as a path.
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/skills"
)

const maxUpload = 128 << 20
const maxInput = 8 << 20

type Reader func(context.Context) (analysis.WorkspaceStatus, bool, error)
type Options struct {
	Token, Root, Version string
	Workspaces           []string
	Write, AllowAI       bool
	Prepare              func(string, *genesis.Input) (analysis.Generate, error)
	Watch                func(string) Reader
}
type Server struct {
	opts     Options
	ctx      context.Context
	cancel   context.CancelFunc
	mux      *http.ServeMux
	catalog  map[string]skills.Action
	mu       sync.Mutex
	busy     map[string]bool
	jobs     map[string]*job
	order    []string
	tasks    sync.WaitGroup
	requests chan struct{}
	streams  chan struct{}
}

func New(ctx context.Context, o Options) (*Server, error) {
	if len(o.Token) < 32 || len(o.Token) > 512 || strings.IndexFunc(o.Token, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return nil, errors.New("GENESIS_SERVE_TOKEN must have 32..512 printable ASCII characters without spaces")
	}
	if o.AllowAI && (!o.Write || o.Prepare == nil) {
		return nil, errors.New("--allow-ai requires --write and a provider adapter")
	}
	if o.Root != "" {
		if len(o.Workspaces) > 0 {
			return nil, errors.New("choose --root or --workspace")
		}
		dir, err := filepath.Abs(o.Root)
		if err != nil {
			return nil, err
		}
		dir, err = filepath.EvalSymlinks(dir)
		if err != nil {
			return nil, fmt.Errorf("open --root: %w", err)
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return nil, errors.New("--root must be an existing directory")
		}
		o.Root = dir
	}
	for _, name := range o.Workspaces {
		if name == "" {
			return nil, errors.New("empty workspace alias")
		}
		if _, err := genesis.Resolve(name); err != nil {
			return nil, err
		}
	}
	scope, cancel := context.WithCancel(ctx)
	s := &Server{opts: o, ctx: scope, cancel: cancel, mux: http.NewServeMux(), catalog: map[string]skills.Action{}, busy: map[string]bool{}, jobs: map[string]*job{}, requests: make(chan struct{}, 24), streams: make(chan struct{}, 12)}
	for _, a := range skills.Actions() {
		if readable(a.ID) || writable(a.ID) && o.Write {
			a.Required = withoutRoot(a.Required)
			a.Optional = withoutRoot(a.Optional)
			s.catalog[a.ID] = a
		}
	}
	m := s.mux
	for _, prefix := range []string{"/v1", "/v2"} {
		m.HandleFunc("GET "+prefix+"/health", func(w http.ResponseWriter, r *http.Request) {
			respond(w, 200, map[string]any{"status": "ok", "version": o.Version, "write": o.Write, "allow_ai": o.AllowAI, "can_create": o.Write && o.Root != ""})
		})
		m.HandleFunc("GET "+prefix+"/actions", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, s.catalog) })
		m.HandleFunc("GET "+prefix+"/workspaces", s.list)
		m.HandleFunc("POST "+prefix+"/workspaces", s.create)
		for _, endpoint := range []string{"status", "plan", "documents"} {
			id := endpoint
			if id == "documents" {
				id = "list.documents"
			}
			m.HandleFunc("GET "+prefix+"/workspaces/{workspace}/"+endpoint, func(w http.ResponseWriter, r *http.Request) {
				s.work(w, r, call{Action: id}, false)
			})
		}
		m.HandleFunc("POST "+prefix+"/workspaces/{workspace}/documents", s.upload)
		m.HandleFunc("GET "+prefix+"/workspaces/{workspace}/events", s.workspaceEvents)
		for _, endpoint := range []string{"actions", "runs"} {
			m.HandleFunc("POST "+prefix+"/workspaces/{workspace}/"+endpoint, func(w http.ResponseWriter, r *http.Request) {
				var c call
				if decode(w, r, &c) {
					s.work(w, r, c, endpoint == "runs")
				}
			})
		}
		m.HandleFunc("GET "+prefix+"/runs", s.runs)
		m.HandleFunc("GET "+prefix+"/runs/{id}", s.run)
		m.HandleFunc("GET "+prefix+"/runs/{id}/events", s.runEvents)
		m.HandleFunc("DELETE "+prefix+"/runs/{id}", s.stop)
		m.HandleFunc("POST "+prefix+"/runs/{id}/control", s.control)
	}
	return s, nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.cancel()
	s.mu.Lock()
	s.mu.Unlock() // synchronize with admission before Wait
	done := make(chan struct{})
	go func() { s.tasks.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/v2/") {
		w = binaryResponse{w}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if (host != "127.0.0.1" && host != "localhost") || r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		problem(w, 403, "local backend requests only")
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.opts.Token)) != 1 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		problem(w, 401, "invalid bearer token")
		return
	}
	if r.Method == "HEAD" {
		problem(w, 405, "use GET")
		return
	}
	select {
	case s.requests <- struct{}{}:
		defer func() { <-s.requests }()
	default:
		problem(w, 429, "too many requests")
		return
	}
	if isBinary(w) {
		if _, pattern := s.mux.Handler(r); pattern == "" {
			problem(w, 404, "unknown endpoint")
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}
func respond(w http.ResponseWriter, code int, v any) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(time.Minute))
	if isBinary(w) {
		binaryReply(w, code, v)
		return
	}
	raw, err := json.Marshal(v)
	if err != nil {
		code = 500
		raw = []byte(`{"error":"cannot encode response"}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(append(raw, '\n'))
}
func problem(w http.ResponseWriter, code int, msg string) {
	respond(w, code, map[string]string{"error": msg})
}
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if isBinary(w) {
		return binaryInput(w, r, mt, dst)
	}
	if mt != "application/json" {
		problem(w, 415, "use application/json")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxInput))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil || dec.Decode(new(any)) != io.EOF {
		if _, ok := err.(*http.MaxBytesError); ok {
			problem(w, 413, "JSON request exceeds 8 MiB")
		} else {
			problem(w, 400, "expected one JSON object with supported fields")
		}
		return false
	}
	return true
}

func (s *Server) visible(name, root string) bool {
	if len(s.opts.Workspaces) > 0 && !slices.Contains(s.opts.Workspaces, name) {
		return false
	}
	if s.opts.Root == "" {
		return true
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(s.opts.Root, real)
	return err == nil && rel != "." && filepath.IsLocal(rel) && filepath.Base(rel) == rel
}
func (s *Server) resolve(w http.ResponseWriter, r *http.Request) string {
	name := r.PathValue("workspace")
	if name != "" {
		if root, err := genesis.Resolve(name); err == nil && s.visible(name, root) {
			return root
		}
	}
	problem(w, 404, "workspace unavailable")
	return ""
}
func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	entries, err := genesis.ListRegistered(false)
	if err != nil {
		problem(w, 500, "cannot list registered workspaces")
		return
	}
	out := []genesis.RegisteredWorkspace{}
	for _, e := range entries {
		if e.Available && s.visible(e.Name, e.Path) {
			out = append(out, e)
		}
	}
	respond(w, 200, out)
}

var slug = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,95}$`)

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	if !s.opts.Write || s.opts.Root == "" {
		problem(w, 403, "creating workspaces requires --write --root DIR")
		return
	}
	var v struct {
		Name     string   `json:"name"`
		Profiles []string `json:"profiles"`
	}
	if !decode(w, r, &v) {
		return
	}
	if !slug.MatchString(v.Name) || !filepath.IsLocal(v.Name) {
		problem(w, 400, "use a short alphanumeric workspace slug with - or _")
		return
	}
	if err := analysis.ValidateProfiles(v.Profiles); err != nil {
		problem(w, 400, err.Error())
		return
	}
	dir, err := os.OpenRoot(s.opts.Root)
	if err != nil {
		problem(w, 500, "workspace parent unavailable")
		return
	}
	defer dir.Close()
	entries, err := genesis.ListRegistered(true)
	if err != nil {
		problem(w, 500, "cannot read registry")
		return
	}
	for _, e := range entries {
		if e.Name == v.Name {
			problem(w, 409, "workspace alias in use")
			return
		}
	}
	if err := dir.Mkdir(v.Name, 0700); err != nil {
		problem(w, 409, "cannot create this workspace directory")
		return
	}
	target := filepath.Join(s.opts.Root, v.Name)
	result, err := genesis.Invoke(r.Context(), "init", genesis.Input{Directory: target, Name: v.Name, Profiles: v.Profiles}, nil)
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	respond(w, 201, result)
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	if !s.opts.Write {
		problem(w, 403, "start with --write")
		return
	}
	root := s.resolve(w, r)
	if root == "" {
		return
	}
	q := r.URL.Query()
	name := q.Get("filename")
	if q.Get("id") == "" || !filepath.IsLocal(name) || filepath.Ext(name) == "" || strings.ContainsAny(name, "/\\:\x00\r\n") || len(name) > 220 {
		problem(w, 400, "supply id and a filename with extension, without a path")
		return
	}
	if !s.claim(root) {
		problem(w, 409, "workspace busy")
		return
	}
	defer s.release(root)
	tmp, err := os.MkdirTemp("", "genesis-upload-")
	if err != nil {
		problem(w, 500, "upload storage unavailable")
		return
	}
	defer os.RemoveAll(tmp)
	path := filepath.Join(tmp, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		problem(w, 400, "invalid filename")
		return
	}
	n, err := io.Copy(f, http.MaxBytesReader(w, r.Body, maxUpload))
	err = errors.Join(err, f.Close())
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		problem(w, 413, "upload exceeds 128 MiB")
		return
	}
	if err != nil || n == 0 || r.Context().Err() != nil {
		problem(w, 400, "incomplete or empty upload")
		return
	}
	result, err := genesis.Add(root, path, q.Get("id"), q["tag"])
	if err != nil {
		problem(w, 422, err.Error())
		return
	}
	respond(w, 201, result)
}

package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

const token = "a-very-long-disposable-test-token-123"

func fixture(t *testing.T, o Options) *Server {
	t.Helper()
	home := t.TempDir()
	t.Setenv("APPDATA", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_DATA_HOME", home)
	t.Setenv("GENESIS_INDEX_ENV", filepath.Join(home, "missing"))
	o.Token = token
	if o.Root == "" {
		o.Root = t.TempDir()
	}
	s, err := New(t.Context(), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if err := s.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	})
	return s
}
func request(method, path, body string) *http.Request {
	r := httptest.NewRequest(method, "http://127.0.0.1:7890/v1/"+path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	return r
}
func hit(t *testing.T, s *Server, code int, method, path, body string) string {
	t.Helper()
	w := httptest.NewRecorder()
	s.ServeHTTP(w, request(method, path, body))
	if w.Code != code {
		t.Fatalf("%s %s expected %d, got %d: %s", method, path, code, w.Code, w.Body.String())
	}
	return w.Body.String()
}
func setupBook(t *testing.T, s *Server) {
	t.Helper()
	hit(t, s, 201, "POST", "workspaces", `{"name":"books"}`)
	hit(t, s, 201, "POST", "workspaces/books/documents?id=book&filename=first.txt&tag=sample", "Alicja spotkała Kota.")
}
func TestLocalOnly(t *testing.T) {
	if _, err := New(t.Context(), Options{Token: "short"}); err == nil {
		t.Fatal("short token")
	}
	if _, err := New(t.Context(), Options{Token: token, AllowAI: true}); err == nil {
		t.Fatal("AI without permission")
	}
	s := fixture(t, Options{})
	for _, tc := range []struct {
		host, auth, origin string
		code               int
	}{
		{"localhost", "", "", 401}, {"127.0.0.1:7890", "bad", "", 401}, {"other.test", token, "", 403},
		{"localhost", token, "https://external.test", 403}, {"localhost:7890", token, "", 200},
	} {
		r := request("GET", "health", "")
		r.Host = tc.host
		r.Header.Set("Authorization", "Bearer "+tc.auth)
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != tc.code || strings.Contains(w.Body.String(), token) {
			t.Fatal(w.Code, w.Body)
		}
	}
	hit(t, s, 403, "POST", "workspaces", `{"name":"bad"}`)
	hit(t, s, 403, "POST", "workspaces/books/documents?id=x&filename=x.md", "test")
	hit(t, s, 403, "POST", "workspaces/books/actions", `{"action":"process"}`)
	hit(t, s, 403, "POST", "workspaces/books/actions", `{"action":"workspace.register"}`)
	if got := hit(t, s, 200, "GET", "actions", ""); strings.Contains(got, `"root"`) || strings.Contains(got, `"process"`) {
		t.Fatal("wrong catalog")
	}
}
func TestGrantsWorkspaceScopeAndActions(t *testing.T) {
	s := fixture(t, Options{Write: true})
	_, err := genesis.Init(t.TempDir(), "private")
	if err != nil {
		t.Fatal(err)
	}
	if got := hit(t, s, 200, "GET", "workspaces", ""); strings.Contains(got, "private") {
		t.Fatal(got)
	}
	hit(t, s, 404, "GET", "workspaces/private/status", "")
	for _, body := range []string{`{"name":"../foo"}`, `{"name":"z","root":"/"}`, `{"name":"z","profiles":["fake"]}`, `{} {}`} {
		hit(t, s, 400, "POST", "workspaces", body)
	}
	hit(t, s, 201, "POST", "workspaces", `{"name":"grants1","profiles":["grants"]}`)
	hit(t, s, 409, "POST", "workspaces", `{"name":"grants1"}`)
	hit(t, s, 200, "POST", "workspaces/grants1/actions", `{"action":"schema.show"}`)
	setupBook(t, s)
	for _, path := range []string{"status", "plan", "documents"} {
		if b := hit(t, s, 200, "GET", "workspaces/books/"+path, ""); !strings.Contains(b, `"book"`) {
			t.Fatal(path, b)
		}
	}
	hit(t, s, 400, "POST", "workspaces/books/documents?id=book&filename=..%2Ffile.md", "unsafe")
	hit(t, s, 403, "POST", "workspaces/books/actions", `{"action":"add","input":{"path":"any"}}`)
	hit(t, s, 403, "POST", "workspaces/books/actions", `{"action":"knowledge.crosscheck"}`)
	hit(t, s, 403, "POST", "workspaces/books/runs", `{"action":"process","ai":true}`)
	for _, body := range []string{
		`{"action":"status","input":{"root":"/etc"}}`,
		`{"action":"status","input":{"Root":"../test"}}`,
		`{"action":"project.read","input":{"name":"knowledge","path":"index.md","tex":"other"}}`,
		`{"action":"process","input":{"workers":33}}`,
		`{"action":"process","input":{"crosscheck":"strict"}}`,
		`{"action":"plan","input":{"group_size":10}}`,
		`{"action":"history","input":{}}`,
	} {
		hit(t, s, 400, "POST", "workspaces/books/actions", body)
	}
	hit(t, s, 200, "POST", "workspaces/books/actions", `{"action":"history","input":{"id":"book"}}`)
	hit(t, s, 200, "POST", "workspaces/books/actions", `{"action":"project.build","input":{"name":"knowledge"}}`)
	hit(t, s, 200, "POST", "workspaces/books/actions", `{"action":"project.read","input":{"name":"knowledge","path":"index.md"}}`)
	b := hit(t, s, 200, "POST", "workspaces/books/actions", `{"action":"analyze.structure","input":{"id":"book"}}`)
	if !strings.Contains(b, `"ticket"`) {
		t.Fatal(b)
	}
	restricted, err := New(t.Context(), Options{Token: token, Workspaces: []string{"private"}})
	if err != nil {
		t.Fatal(err)
	}
	defer restricted.Shutdown(context.Background())
	hit(t, restricted, 404, "GET", "workspaces/books/status", "")
	hit(t, restricted, 200, "GET", "workspaces/private/status", "")
}
func TestWorkspaceEventStream(t *testing.T) {
	s := fixture(t, Options{Write: true})
	setupBook(t, s)
	ctx, cancel := context.WithCancel(t.Context())
	r := request("GET", "workspaces/books/events", "").WithContext(ctx)
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { s.ServeHTTP(&onFlush{w, cancel}, r); close(done) }()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		cancel()
		t.Fatal("stream did not stop")
	}
	if !strings.HasPrefix(w.Body.String(), "event: status\ndata: ") || !w.Flushed {
		t.Fatal(w.Body)
	}
}

type onFlush struct {
	*httptest.ResponseRecorder
	on func()
}

func (w *onFlush) Flush() { w.ResponseRecorder.Flush(); w.on() }

func TestProcessStreamsAndControls(t *testing.T) {
	for _, cancelRun := range []bool{false, true} {
		t.Run(map[bool]string{true: "cancel", false: "complete"}[cancelRun], func(t *testing.T) {
			started, release := make(chan struct{}, 1), make(chan struct{})
			s := fixture(t, Options{Write: true, AllowAI: true, Prepare: func(_ string, in *genesis.Input) (analysis.Generate, error) {
				if !in.AdaptiveEffort || in.PreferLow == cancelRun {
					t.Errorf("unexpected process defaults: adaptive=%v prefer=%v", in.AdaptiveEffort, in.PreferLow)
				}
				in.Settings = analysis.Settings{Provider: "mock", Language: "pl"}
				return func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
					started <- struct{}{}
					select {
					case <-ctx.Done():
						return nil, ctx.Err()
					case <-release:
					}
					return json.RawMessage(`{"document_type":"opowiadanie","sections":[{"first":1,"last":1,"title":"Na łące","kind":"scena","summary":"Spotkanie.","topics":["łąka"],"continues":false}]}`), nil
				}, nil
			}})
			setupBook(t, s)
			body := `{"action":"process","ai":true,"input":{"until":"structure","workers":2}}`
			if cancelRun {
				body = `{"action":"process","ai":true,"input":{"until":"structure","workers":2,"prefer_low":false}}`
			}
			response := hit(t, s, 202, "POST", "workspaces/books/runs", body)
			var v runView
			if err := json.Unmarshal([]byte(response), &v); err != nil || v.ID == "" {
				t.Fatal(response)
			}
			url := "runs/" + v.ID
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal(hit(t, s, 200, "GET", url, ""))
			}
			hit(t, s, 409, "POST", "workspaces/books/runs", body)
			hit(t, s, 409, "POST", "workspaces/books/documents?id=two&filename=a.txt", "wait")
			hit(t, s, 202, "POST", url+"/control", `{"workers":4}`)
			hit(t, s, 202, "POST", url+"/control", `{"paused":true}`)
			hit(t, s, 202, "POST", url+"/control", `{"paused":false}`)
			// A client leaving the stream does not cancel the underlying process.
			ctx, cancel := context.WithCancel(t.Context())
			w := httptest.NewRecorder()
			s.ServeHTTP(&onFlush{w, cancel}, request("GET", url+"/events", "").WithContext(ctx))
			if !strings.Contains(w.Body.String(), "event: progress") || strings.Contains(w.Body.String(), "Alicja") {
				t.Fatal(w.Body)
			}
			expected := "complete"
			if cancelRun {
				expected = "cancelled"
				hit(t, s, 202, "DELETE", url, "")
			} else {
				close(release)
			}
			ctx, stop := context.WithTimeout(t.Context(), 6*time.Second)
			defer stop()
			w = httptest.NewRecorder()
			s.ServeHTTP(w, request("GET", url+"/events", "").WithContext(ctx))
			raw, _ := io.ReadAll(w.Body)
			if !strings.Contains(string(raw), "event: finished") || !strings.Contains(string(raw), `"state":"`+expected+`"`) {
				t.Fatal(string(raw))
			}
			if b := hit(t, s, 200, "GET", url, ""); !strings.Contains(b, `"state":"`+expected+`"`) {
				t.Fatal(b)
			}
			hit(t, s, 409, "DELETE", url, "")
			hit(t, s, 404, "GET", "runs/unknown", "")
		})
	}
}

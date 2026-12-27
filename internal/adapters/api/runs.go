package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

const maxActive = 8
const maxJobs = 32

type runView struct {
	ID        string             `json:"id"`
	Workspace string             `json:"workspace"`
	Action    string             `json:"action"`
	State     string             `json:"state"`
	Started   time.Time          `json:"started_at"`
	Finished  time.Time          `json:"finished_at,omitzero"`
	Progress  *analysis.Progress `json:"progress,omitempty"`
	Error     string             `json:"error,omitempty"`
	Result    any                `json:"result,omitempty"`
}
type job struct {
	root    string
	cancel  context.CancelFunc
	mu      sync.Mutex
	view    runView
	changed chan struct{}
}

func (s *Server) claim(root string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil || s.busy[root] {
		return false
	}
	s.busy[root] = true
	return true
}
func (s *Server) release(root string) { s.mu.Lock(); delete(s.busy, root); s.mu.Unlock() }
func (j *job) snapshot(result bool) (runView, <-chan struct{}) {
	j.mu.Lock()
	defer j.mu.Unlock()
	v := j.view
	if !result {
		v.Result = nil
	}
	return v, j.changed
}
func (j *job) notify() {
	close(j.changed)
	j.changed = make(chan struct{})
}
func (j *job) observe(p analysis.Progress) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.view.Progress = &p
	j.notify()
}
func (s *Server) start(w http.ResponseWriter, r *http.Request, c call, root string, claim bool, run func(context.Context) (any, error)) {
	s.mu.Lock()
	active := 0
	oldest := -1
	for i, id := range s.order {
		v, _ := s.jobs[id].snapshot(false)
		if v.Finished.IsZero() {
			active++
		} else if oldest < 0 {
			oldest = i
		}
	}
	if s.ctx.Err() != nil || active >= maxActive {
		s.mu.Unlock()
		problem(w, 503, "job limit reached or server stopping")
		return
	}
	if claim && s.busy[root] {
		s.mu.Unlock()
		problem(w, 409, "workspace busy")
		return
	}
	if len(s.order) >= maxJobs {
		delete(s.jobs, s.order[oldest])
		s.order = slices.Delete(s.order, oldest, oldest+1)
	}
	if claim {
		s.busy[root] = true
	}
	ctx, cancel := context.WithCancel(s.ctx)
	v := runView{ID: rand.Text(), Workspace: r.PathValue("workspace"), Action: c.Action, State: "running", Started: time.Now().UTC()}
	j := &job{root: root, cancel: cancel, view: v, changed: make(chan struct{})}
	s.order = append(s.order, v.ID)
	s.jobs[v.ID] = j
	s.tasks.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.tasks.Done()
		defer cancel()
		var result any
		var err error
		defer func() {
			if p := recover(); p != nil {
				err = errors.New("internal action failure")
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if claim {
				delete(s.busy, root)
			}
			j.mu.Lock()
			defer j.mu.Unlock()
			j.view.Finished = time.Now().UTC()
			j.view.Result = result
			j.view.State = "complete"
			if err != nil {
				j.view.State = "failed"
				j.view.Error = err.Error()
				if errors.Is(err, context.Canceled) {
					j.view.State = "cancelled"
				}
				if errors.Is(err, analysis.ErrBlocked) {
					j.view.State = "blocked"
				}
			}
			j.notify()
		}()
		var value any
		value, err = run(analysis.WithProgress(ctx, j.observe))
		if value != nil {
			data, marshalErr := wire.Marshal(value)
			if len(data) > 16<<20 {
				marshalErr = errors.New("result exceeds 16 MiB, use a synchronous request or pagination")
			}
			if marshalErr == nil {
				result = value
			} else if err == nil {
				err = marshalErr
			}
		}
	}()
	version := "/v1/"
	if isBinary(w) {
		version = "/v2/"
	}
	w.Header().Set("Location", version+"runs/"+v.ID)
	respond(w, 202, v)
}

func (s *Server) find(w http.ResponseWriter, r *http.Request) *job {
	s.mu.Lock()
	j := s.jobs[r.PathValue("id")]
	s.mu.Unlock()
	if j == nil {
		problem(w, 404, "unknown or expired run")
	}
	return j
}
func (s *Server) runs(w http.ResponseWriter, r *http.Request) {
	out := []runView{}
	s.mu.Lock()
	for _, id := range s.order {
		v, _ := s.jobs[id].snapshot(false)
		out = append(out, v)
	}
	s.mu.Unlock()
	respond(w, 200, out)
}
func (s *Server) run(w http.ResponseWriter, r *http.Request) {
	if j := s.find(w, r); j != nil {
		v, _ := j.snapshot(true)
		respond(w, 200, v)
	}
}
func (s *Server) stop(w http.ResponseWriter, r *http.Request) {
	j := s.find(w, r)
	if j == nil {
		return
	}
	v, _ := j.snapshot(false)
	if !v.Finished.IsZero() {
		problem(w, 409, "run finished")
		return
	}
	j.cancel()
	respond(w, 202, map[string]string{"id": v.ID, "state": "cancel_requested"})
}
func (s *Server) control(w http.ResponseWriter, r *http.Request) {
	if !s.opts.Write {
		problem(w, 403, "start with --write")
		return
	}
	j := s.find(w, r)
	if j == nil {
		return
	}
	var opt struct {
		Paused  *bool `json:"paused"`
		Workers *int  `json:"workers"`
	}
	if !decode(w, r, &opt) {
		return
	}
	if (opt.Paused == nil) == (opt.Workers == nil) {
		problem(w, 400, "supply paused or workers")
		return
	}
	v, _ := j.snapshot(false)
	if !v.Finished.IsZero() || v.Progress == nil || v.Progress.RunID == "" {
		problem(w, 409, "no controllable stage")
		return
	}
	var err error
	if opt.Paused != nil {
		err = analysis.SetPaused(j.root, v.Progress.RunID, *opt.Paused)
	} else {
		err = analysis.SetWorkers(j.root, v.Progress.RunID, *opt.Workers)
	}
	if err != nil {
		problem(w, 409, err.Error())
		return
	}
	respond(w, 202, map[string]string{"state": "requested"})
}

// Streams send the latest snapshot on connect and coalesce updates while a
// client is slow. An observer never blocks the analysis or owns its lifetime.
func (s *Server) stream(w http.ResponseWriter) bool {
	select {
	case s.streams <- struct{}{}:
	default:
		problem(w, 429, "too many event streams")
		return false
	}
	if isBinary(w) {
		w.Header().Set("Content-Type", wire.MediaType)
	} else {
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	}
	w.Header().Set("X-Accel-Buffering", "no")
	return true
}
func event(w http.ResponseWriter, name string, value any) error {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(20 * time.Second))
	if isBinary(w) {
		if name == "" {
			name = "heartbeat"
		}
		if err := wire.Write(w, struct {
			Event string `json:"event"`
			Data  any    `json:"data,omitempty"`
		}{name, value}); err != nil {
			return err
		}
	} else if name == "" {
		if _, err := fmt.Fprint(w, ": heartbeat\n\n"); err != nil {
			return err
		}
	} else {
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data); err != nil {
			return err
		}
	}
	return rc.Flush()
}
func (s *Server) runEvents(w http.ResponseWriter, r *http.Request) {
	j := s.find(w, r)
	if j == nil || !s.stream(w) {
		return
	}
	defer func() { <-s.streams }()
	pulse := time.NewTicker(10 * time.Second)
	defer pulse.Stop()
	for {
		v, changed := j.snapshot(false)
		if !v.Finished.IsZero() {
			_ = event(w, "finished", v)
			return
		}
		if event(w, "progress", v) != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			return
		case <-changed:
		case <-pulse.C:
			if event(w, "", nil) != nil {
				return
			}
		}
	}
}
func (s *Server) workspaceEvents(w http.ResponseWriter, r *http.Request) {
	root := s.resolve(w, r)
	if root == "" {
		return
	}
	if !s.stream(w) {
		return
	}
	defer func() { <-s.streams }()
	reader := Reader(func(ctx context.Context) (analysis.WorkspaceStatus, bool, error) {
		state, err := analysis.Status(ctx, root)
		return state, true, err
	})
	if s.opts.Watch != nil {
		reader = s.opts.Watch(root)
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	pulse := time.Now()
	for {
		state, changed, err := reader(r.Context())
		if err != nil {
			_ = event(w, "error", map[string]string{"error": err.Error()})
			return
		}
		if changed {
			if event(w, "status", state) != nil {
				return
			}
			pulse = time.Now()
		} else if time.Since(pulse) >= 10*time.Second {
			if event(w, "", nil) != nil {
				return
			}
			pulse = time.Now()
		}
		select {
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			return
		case <-tick.C:
		}
	}
}

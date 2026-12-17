package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"syscall"
	"time"

	"github.com/nestai-tools/genesis/internal/workspace"
)

const runLock = ".genesis/run.lock"

func pausePath(id string) string { return ".genesis/pause-" + digest([]byte(id)) }

// The lock belongs to the publisher, never to the dashboard. Closing a watch
// therefore neither stops a job nor releases its claim on the workspace.
func beginProgress(ctx context.Context, root, mode string) (*progressTracker, error) {
	t := startProgress(ctx, root, true)
	if t.dir == nil {
		return nil, errors.New("cannot open workspace for progress")
	}
	f, err := t.dir.OpenFile(runLock, os.O_CREATE|os.O_RDWR, 0600)
	if err == nil {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	}
	if err != nil {
		if f != nil {
			f.Close()
		}
		t.dir.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.New("another run is active in this workspace")
		}
		return nil, err
	}
	t.lock = f
	t.snapshot.Mode = mode
	return t, nil
}

func (p *Progress) Active() bool {
	return p != nil && (p.Phase == "running" || p.Phase == "checking" || p.Phase == "pausing" || p.Phase == "paused")
}

// Provider commands invoked directly use the same lock and pause boundary as
// their process counterparts. Nested steps already have a tracker and slots.
func standalone[T any](ctx context.Context, root string, step Step, settings Settings, workers int, generate Generate, work func(context.Context, Generate) (T, error)) (T, error) {
	if generate == nil || ctx.Value(taskKey{}) != nil {
		return work(ctx, generate)
	}
	t, err := beginProgress(ctx, root, "step")
	if err != nil {
		var zero T
		return zero, err
	}
	phase := "failed"
	defer func() { t.close(phase) }()
	t.snapshot.Workers = workers
	t.model(settings)
	t.stage([]Step{step})
	ctx = t.task(ctx, 0)
	out, err := work(ctx, limitCalls(generate, workers))
	if err == nil {
		phase = "complete"
		reportTask(ctx, func(p *TaskProgress) { p.Finished = true })
	} else if errors.Is(err, ErrBlocked) {
		phase = "blocked"
	}
	return out, err
}

func controlStatus(dir *os.Root, p *Progress) error {
	if !p.Active() || p.Mode == "" {
		return nil
	}
	f, err := dir.Open(runLock)
	if errors.Is(err, fs.ErrNotExist) {
		p.Phase = "stopped"
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
	if err == nil {
		p.Phase = "stopped"
		return nil
	}
	if !errors.Is(err, syscall.EWOULDBLOCK) {
		return err
	}
	if p.Phase == "running" && pauseRequested(dir, p.RunID) {
		p.Phase = "pausing"
	}
	return nil
}

func pauseRequested(dir *os.Root, id string) bool {
	raw, err := dir.ReadFile(pausePath(id))
	return err == nil && string(raw) == id
}

// SetPaused targets one run only. A stale terminal cannot pause a new run,
// execute instructions from workspace data, or signal an unrelated process.
func SetPaused(root, id string, paused bool) error {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	if _, err := activeRun(dir, id); err != nil {
		return err
	}
	if paused {
		return workspace.Publish(dir, pausePath(id), []byte(id), false)
	}
	if !pauseRequested(dir, id) {
		return errors.New("no pause pending for this run")
	}
	return dir.Remove(pausePath(id))
}

func activeRun(dir *os.Root, id string) (*Progress, error) {
	raw, err := dir.ReadFile(progressPath)
	if err != nil {
		return nil, err
	}
	var p Progress
	if err = json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if err = controlStatus(dir, &p); err != nil {
		return nil, err
	}
	if id == "" || p.RunID != id || p.Mode == "" || !p.Active() {
		return nil, errors.New("run changed or finished")
	}
	return &p, nil
}

// Never wait while holding the progress mutex. Workers already inside a
// provider may finish, validate and save their replies before the next call.
func checkpoint(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	rep, ok := ctx.Value(taskKey{}).(taskReporter)
	if !ok || rep.tracker == nil || rep.tracker.lock == nil {
		return nil
	}
	t := rep.tracker
	for {
		t.mu.Lock()
		p := &t.snapshot
		wait := pauseRequested(t.dir, p.RunID)
		if wait && p.Phase != "paused" {
			busy := false
			for _, task := range p.Tasks {
				busy = busy || len(task.Active) > 0
			}
			if !busy {
				p.Phase = "paused"
				p.PausedAt = time.Now().UTC()
				t.emit()
			}
		} else if !wait && p.Phase == "paused" {
			duration := time.Since(p.PausedAt)
			p.PausedFor += duration
			p.PausedSinceBatch += duration
			p.PausedAt = time.Time{}
			p.Phase = "running"
			t.emit()
		}
		t.mu.Unlock()
		if !wait {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// Only a matching live plan can authorize the next step displayed in watch.
// Omit progress overlays and all source text from the token.
func (s WorkspaceStatus) NextToken() string {
	if s.Next == nil {
		return ""
	}
	type doc struct {
		ID, SHA, Structure string
		Revision           int
		Changes            []string
	}
	var docs []doc
	for _, d := range s.Documents {
		docs = append(docs, doc{d.ID, d.SHA, d.StructureSHA, d.Revision, d.Changes})
	}
	raw, _ := json.Marshal([]any{s.WorkspaceID, s.InstanceID, s.SchemaSHA, s.Next, docs, s.ReviewCount})
	return digest(raw)
}

func verifyNext(s WorkspaceStatus, token string) error {
	if token != "" && token != s.NextToken() {
		return errors.New("queue changed, select the next step again")
	}
	return nil
}

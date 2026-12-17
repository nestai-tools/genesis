package analysis

import (
	"context"
	"errors"
	"math/bits"
	"os"
	"strconv"
	"time"

	"github.com/nestai-tools/genesis/internal/workspace"
)

type workerControlKey struct{}

// WithWorkerControl lets a local watch change the provider concurrency of this
// run. Opt in only with providers that support up to 32 simultaneous requests.
// Other callers retain the fixed concurrency promised by WorkflowOptions.
func WithWorkerControl(ctx context.Context) context.Context {
	return context.WithValue(ctx, workerControlKey{}, true)
}

func workerPath(id string) string { return ".genesis/workers-" + digest([]byte(id)) }

// SetWorkers addresses the run that was displayed when the user pressed a key.
// Only the process owning the run lock publishes the effective value in progress.
func SetWorkers(root, id string, n int) error {
	if n < 1 || n > 32 {
		return errors.New("workers must be 1..32")
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	p, err := activeRun(dir, id)
	if err != nil {
		return err
	}
	if !p.WorkerControl {
		return errors.New("this run has a fixed worker limit")
	}
	return workspace.Publish(dir, workerPath(id), []byte(strconv.Itoa(n)), false)
}

// One set of numbered provider slots for all documents, stages, retries and
// fallback models. The tracker mutex guards the slots, limit and change signal.
type liveWorkers struct {
	busy       uint32
	changed    chan struct{}
	released   chan struct{}
	stop, done chan struct{}
}

func (t *progressTracker) startWorkerControl() {
	if t.live != nil || t.lock == nil || t.snapshot.Workers < 1 || t.ctx.Value(workerControlKey{}) != true {
		return
	}
	t.snapshot.WorkerControl = true
	w := &liveWorkers{changed: make(chan struct{}), released: make(chan struct{}, 32), stop: make(chan struct{}), done: make(chan struct{})}
	t.live = w
	path := workerPath(t.snapshot.RunID)
	// A single watcher can wake a saturated queue even while every provider
	// request is in flight. Idle workers never poll the workspace individually.
	go func() {
		defer close(w.done)
		ticker := time.NewTicker(150 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-w.stop:
				return
			case <-ticker.C:
				data, err := t.dir.ReadFile(path)
				if err != nil {
					continue
				}
				n, err := strconv.Atoi(string(data))
				if err != nil || n < 1 || n > 32 {
					continue
				}
				t.mu.Lock()
				if t.snapshot.Workers != n {
					t.snapshot.Workers = n
					if t.snapshot.Model != nil {
						t.snapshot.RateElapsed = t.snapshot.StageElapsed(time.Now())
						t.snapshot.RateBaseline = 0
						for _, task := range t.snapshot.Tasks {
							t.snapshot.RateBaseline += task.Done - task.Reused
						}
					}
					for i := range t.snapshot.Tasks {
						r := &t.snapshot.Tasks[i].Review
						if r.RecheckWorkers > 0 {
							r.RecheckWorkers = n
						}
					}
					close(w.changed)
					w.changed = make(chan struct{})
					t.emit()
				}
				t.mu.Unlock()
			}
		}
	}()
}

func (t *progressTracker) stopWorkerControl() {
	if t.live == nil {
		return
	}
	close(t.live.stop)
	<-t.live.done
	_ = t.dir.Remove(workerPath(t.snapshot.RunID))
}

func liveTracker(ctx context.Context) *progressTracker {
	rep, _ := ctx.Value(taskKey{}).(taskReporter)
	if rep.tracker != nil && rep.tracker.live != nil {
		return rep.tracker
	}
	return nil
}

// Schedulers listen only for limit changes. A slot becoming available is
// handled independently by the provider gate, including across nested queues.
func workerCapacity(ctx context.Context, fallback int) (int, <-chan struct{}) {
	if t := liveTracker(ctx); t != nil {
		t.mu.Lock()
		defer t.mu.Unlock()
		return t.snapshot.Workers, t.live.changed
	}
	return fallback, nil
}

func (t *progressTracker) acquireWorker(ctx context.Context) (int, error) {
	w := t.live
	for {
		if err := checkpoint(ctx); err != nil {
			return 0, err
		}
		t.mu.Lock()
		if bits.OnesCount32(w.busy) < t.snapshot.Workers {
			slot := bits.TrailingZeros32(^w.busy)
			w.busy |= 1 << slot
			t.mu.Unlock()
			return slot + 1, nil
		}
		changed := w.changed
		t.mu.Unlock()
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-changed:
		case <-w.released:
		}
	}
}

func (t *progressTracker) releaseWorker(id int) {
	t.mu.Lock()
	t.live.busy &^= 1 << (id - 1)
	t.mu.Unlock()
	select {
	case t.live.released <- struct{}{}:
	default:
	}
}

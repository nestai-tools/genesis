package analysis

import (
	"context"
	"errors"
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
	lastTimeout time.Time
	growAfter   time.Time
	successes   int
	workerQueue
	stop, done chan struct{}
}

func (t *progressTracker) startWorkerControl() {
	if t.live != nil || t.lock == nil || t.snapshot.Workers < 1 || (t.ctx.Value(workerControlKey{}) != true && !t.recovery.AdaptiveWorkers) {
		return
	}
	t.snapshot.WorkerControl = t.ctx.Value(workerControlKey{}) == true
	w := &liveWorkers{stop: make(chan struct{}), done: make(chan struct{})}
	t.live = w
	if t.recovery.AdaptiveWorkers {
		t.snapshot.WorkerCeiling = t.snapshot.Workers
		if n := t.recovery.WorkerStart; n > 0 && n < t.snapshot.WorkerCeiling {
			t.snapshot.Workers = n
			w.growAfter = time.Now().Add(t.recovery.WorkerCooldown)
		}
	}
	w.workerQueue = workerQueue{mu: &t.mu, limit: t.snapshot.Workers, changed: make(chan struct{})}
	if !t.snapshot.WorkerControl {
		close(w.done)
		return
	}
	path := workerPath(t.snapshot.RunID)
	// A single watcher can wake a saturated queue even while every provider
	// request is in flight. Idle workers never poll the workspace individually.
	go func() {
		defer close(w.done)
		var applied os.FileInfo
		ticker := time.NewTicker(150 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-w.stop:
				return
			case <-ticker.C:
				// A manual command is applied once, not on every poll after an automatic decrease.
				info, err := t.dir.Stat(path)
				if err != nil || applied != nil && os.SameFile(info, applied) && info.ModTime() == applied.ModTime() {
					continue
				}
				data, err := t.dir.ReadFile(path)
				if err != nil {
					continue
				}
				n, err := strconv.Atoi(string(data))
				if err != nil || n < 1 || n > 32 {
					continue
				}
				t.mu.Lock()
				applied = info
				if t.recovery.AdaptiveWorkers {
					// Even a manual request equal to the reduced limit pins a new ceiling.
					t.snapshot.WorkerCeiling = n
				}
				t.setWorkerLimit(n, time.Now())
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

// Called with t.mu held. Both manual and automatic changes use the same gate.
func (t *progressTracker) setWorkerLimit(n int, now time.Time) {
	w := t.live
	w.lastTimeout = time.Time{}
	w.successes = 0
	w.growAfter = now.Add(t.recovery.WorkerCooldown)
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
	w.limit = n
	w.notify()
	t.emit()
}

// Two timeouts within a provider deadline suggest saturation. Requests
// launched before the most recent change must not trigger another decrease.
func (t *progressTracker) providerTimeout(generation <-chan struct{}, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	w := t.live
	if !t.recovery.AdaptiveWorkers || generation != w.changed {
		return
	}
	w.successes = 0
	w.growAfter = now.Add(t.recovery.WorkerCooldown)
	if t.snapshot.Workers <= 1 {
		return
	}
	if w.lastTimeout.IsZero() || now.Sub(w.lastTimeout) > 15*time.Minute {
		w.lastTimeout = now
		return
	}
	t.snapshot.WorkerReductions++
	t.setWorkerLimit(max(1, t.snapshot.Workers-2), now)
}

// Count only fresh, fully validated replies after the checkpoint write.
// The generation is captured before submission, so calls queued or started
// before a reduction cannot immediately undo it. Cache hits bypass this path.
func recordProviderResult(ctx context.Context, generation <-chan struct{}, err error) {
	rep, ok := ctx.Value(taskKey{}).(taskReporter)
	if !ok || rep.tracker == nil || ctx.Err() != nil {
		return
	}
	rep.tracker.providerResult(generation, err, time.Now())
}

func (t *progressTracker) providerResult(generation <-chan struct{}, err error, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err == nil {
		t.freshResult = true
	}
	w := t.live
	if w == nil || !t.recovery.AdaptiveWorkers || t.recovery.WorkerSuccesses == 0 || generation != w.changed || t.snapshot.Workers >= t.snapshot.WorkerCeiling {
		return
	}
	if err != nil {
		w.successes = 0
		return
	}
	w.successes++
	if w.successes < t.recovery.WorkerSuccesses || now.Before(w.growAfter) {
		return
	}
	// Retrace the downward steps, including the final 2 -> 1 reduction.
	next := t.snapshot.Workers + 2
	if next == 3 && t.snapshot.WorkerCeiling%2 == 0 {
		next = 2
	}
	t.snapshot.WorkerIncreases++
	t.setWorkerLimit(min(next, t.snapshot.WorkerCeiling), now)
}

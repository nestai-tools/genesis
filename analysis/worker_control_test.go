package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func liveFixture(t *testing.T, initial int) (context.Context, string, *progressTracker) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".genesis", "analysis"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(WithWorkerControl(t.Context()), 10*time.Second)
	t.Cleanup(cancel)
	tracker, err := beginProgress(ctx, root, "continuous")
	if err != nil {
		t.Fatal(err)
	}
	tracker.snapshot.Workers = initial
	tracker.stage([]Step{{Action: "analyze.knowledge", ID: "one"}, {Action: "analyze.knowledge", ID: "two"}})
	return tracker.task(ctx, 0), root, tracker
}

func waitCapacity(t *testing.T, ctx context.Context, want int) {
	t.Helper()
	for {
		n, changed := workerCapacity(ctx, 0)
		if n == want {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("limit %d, want %d", n, want)
		case <-changed:
		}
	}
}

func TestLiveWorkersSharedLimit(t *testing.T) {
	ctx, root, tracker := liveFixture(t, 1)
	id := tracker.snapshot.RunID
	for _, n := range []int{-1, 0, 33} {
		if SetWorkers(root, id, n) == nil {
			t.Fatal("invalid limit accepted", n)
		}
	}
	if SetWorkers(root, "old", 8) == nil {
		t.Fatal("changed the wrong process")
	}
	started := make(chan int, 20)
	release := make(chan struct{}, 20)
	var count, peak atomic.Int32
	gen := func(ctx context.Context, task Task) (json.RawMessage, error) {
		n := count.Add(1)
		defer count.Add(-1)
		for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
		}
		number := ctx.Value(batchKey{}).(int)
		started <- number
		select {
		case <-release:
			return []byte("{}"), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	// Independent fallback and primary wrappers across two documents still
	// compete for one shared set of live slots.
	a, b := limitCalls(gen, 1), limitCalls(gen, 1)
	done := make(chan error, 1)
	go func() {
		done <- workers(ctx, 2, 1, func(ctx context.Context, doc int) error {
			ctx = tracker.task(ctx, doc)
			reportTotal(ctx, 6)
			return runBatches(ctx, 6, 1, 0, func(ctx context.Context, i int) (bool, error) {
				call := a
				if i%2 == 1 {
					call = b
				}
				_, err := call(ctx, Task{})
				return false, err
			})
		})
	}()
	receive := func(n int) {
		t.Helper()
		for range n {
			select {
			case <-started:
			case err := <-done:
				t.Fatal("finished too early", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
	}
	receive(1)
	if err := SetWorkers(root, id, 4); err != nil {
		t.Fatal(err)
	}
	receive(3)
	if count.Load() != 4 {
		t.Fatal("did not expand while saturated", count.Load())
	}
	p, err := ReadProgress(root)
	if err != nil || p.Workers != 4 || !p.WorkerControl {
		t.Fatal(p, err)
	}
	ids := map[int]bool{}
	for _, job := range p.Tasks {
		for _, w := range job.Active {
			ids[w.ID] = true
		}
	}
	if len(ids) != 4 {
		t.Fatal("duplicate worker IDs", p)
	}
	if err := SetWorkers(root, id, 2); err != nil {
		t.Fatal(err)
	}
	waitCapacity(t, ctx, 2)
	release <- struct{}{}
	release <- struct{}{}
	select {
	case <-started:
		t.Fatal("issued additional call before draining")
	case <-time.After(100 * time.Millisecond):
	}
	release <- struct{}{}
	receive(1)
	if count.Load() != 2 {
		t.Fatal("incorrect live count", count.Load())
	}
	for range 9 {
		release <- struct{}{}
	}
	if err := <-done; err != nil || peak.Load() != 4 || len(started) != 7 {
		t.Fatal(err, peak.Load(), len(started))
	}
	tracker.stage([]Step{{Action: "knowledge.review"}})
	p, err = ReadProgress(root)
	if err != nil || p.Workers != 2 || p.RunID != id {
		t.Fatal("did not retain limit", p, err)
	}
	tracker.close("complete")
	if SetWorkers(root, id, 4) == nil {
		t.Fatal("changed completed run")
	}
	if _, err := os.Stat(filepath.Join(root, workerPath(id))); !os.IsNotExist(err) {
		t.Fatal("limit marker left behind", err)
	}
}

func TestLiveWorkersPausedAndCancelled(t *testing.T) {
	ctx, root, tracker := liveFixture(t, 2)
	defer tracker.close("failed")
	id := tracker.snapshot.RunID
	if err := SetPaused(root, id, true); err != nil {
		t.Fatal(err)
	}
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	var calls atomic.Int32
	generate := limitCalls(func(context.Context, Task) (json.RawMessage, error) { calls.Add(1); return nil, nil }, 2)
	done := make(chan error, 1)
	go func() {
		done <- workers(child, 40, 2, func(ctx context.Context, i int) error {
			_, err := generate(ctx, Task{})
			return err
		})
	}()
	if err := SetWorkers(root, id, 32); err != nil {
		t.Fatal(err)
	}
	waitCapacity(t, ctx, 32)
	if p, err := ReadProgress(root); err != nil || p.Phase != "paused" || p.Workers != 32 {
		t.Fatal(p, err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) || calls.Load() != 0 {
		t.Fatal("provider call during pause", err, calls.Load())
	}
}

func TestLiveWorkersMergeChecks(t *testing.T) {
	ctx, root, tracker := liveFixture(t, 1)
	defer tracker.close("complete")
	tracker.stage([]Step{{Action: "knowledge.review"}})
	reportTask(ctx, func(p *TaskProgress) {
		p.Cells = "d"
		p.Total = 1
		p.Done = 1
		p.Review = ReviewProgress{Candidates: 5, Reviewed: 5, Merges: 5}
	})
	r, g := mergeFixture()
	started := make(chan string, 3)
	release := make(chan struct{})
	gen := func(ctx context.Context, task Task) (json.RawMessage, error) {
		id, err := fixtureCheck(task)
		if err != nil {
			return nil, err
		}
		started <- id
		select {
		case <-release:
			return answerMerge(id, id)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	runID := tracker.snapshot.RunID
	done := make(chan error, 1)
	go func() {
		_, err := r.runMergeChecks(ctx, batchRunner{tracker.dir, limitCalls(gen, 1)}, ReviewOptions{workers: 1}, g)
		done <- err
	}()
	for i := range 2 {
		select {
		case <-started:
		case err := <-done:
			t.Fatal("checks failed", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		if i == 0 {
			if err := SetWorkers(root, runID, 2); err != nil {
				t.Fatal(err)
			}
		}
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if p, err := ReadProgress(root); err != nil || p.Tasks[0].Review.RecheckWorkers != 2 || p.Tasks[0].Review.Resolved != 5 {
		t.Fatal(p, err)
	}
}

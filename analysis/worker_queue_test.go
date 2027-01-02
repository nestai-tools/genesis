package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func waitWorkerQueue(t *testing.T, q *workerQueue, n int) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for {
		q.mu.Lock()
		got := len(q.waiting)
		q.mu.Unlock()
		if got == n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("queue length %d, want %d", got, n)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestWorkerReservationOrder(t *testing.T) {
	for _, tc := range []struct{ limit, want int }{{1, 0}, {2, 1}, {4, 1}, {6, 2}, {8, 2}, {12, 3}, {32, 8}} {
		q := newCallPool(tc.limit).fixed
		high := &workerRequest{}
		q.waiting = []*workerRequest{high, {easy: true}}
		for i := 0; i <= tc.want; i++ {
			if got := q.next(); (got == 1) != (i < tc.want) {
				t.Fatalf("limit %d active easy %d picked %d", tc.limit, i, got)
			}
			q.busy |= 1 << i
			q.easy |= 1 << i
		}
		q.waiting = []*workerRequest{high}
		q.easy = 0
		for i := 0; i < tc.limit; i++ {
			q.busy = (1 << i) - 1
			if q.next() != 0 {
				t.Fatalf("idle capacity without low at %d/%d", i, tc.limit)
			}
		}
	}
}

// Exercise the actual wrappers across documents. Start fully occupied by
// hard calls and enqueue hard first. Priority attaches to the role even
// when the configured adapter names the easy level "basic".
func TestWorkerReservationLive(t *testing.T) {
	for _, role := range []string{"easy", "fast", "low", "helper"} {
		t.Run(role, func(t *testing.T) { checkWorkerReservation(t, role) })
	}
}
func checkWorkerReservation(t *testing.T, role string) {
	ctx, _, tracker := liveFixture(t, 4)
	defer tracker.close("complete")
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	q := &tracker.live.workerQueue
	type event struct {
		id      int
		release chan struct{}
	}
	started := make(chan event, 16)
	done := make(chan error, 16)
	gen := func(ctx context.Context, _ Task) (json.RawMessage, error) {
		ev := event{ctx.Value(batchKey{}).(int), make(chan struct{})}
		started <- ev
		select {
		case <-ev.release:
			return []byte("{}"), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	ex := extractor{}
	hard := ex.effortCall("hard", "high", limitCalls(gen, 4))
	easy := ex.effortCall(role, "basic", limitCalls(gen, 4))
	launch := func(i int, call Generate) {
		c := withBatch(tracker.task(ctx, i%2), i)
		c = context.WithValue(c, effortAttemptKey{}, &effortAttempt{})
		go func() { _, err := call(c, Task{}); done <- err }()
	}
	take := func(id int) event {
		t.Helper()
		select {
		case e := <-started:
			if e.id != id {
				t.Fatalf("started %d, want %d", e.id, id)
			}
			return e
		case <-ctx.Done():
			t.Fatal(ctx.Err())
			return event{}
		}
	}
	var running []event
	for i := range 4 {
		launch(i, hard)
		running = append(running, take(i))
	}
	launch(4, hard)
	waitWorkerQueue(t, q, 1)
	launch(5, easy)
	waitWorkerQueue(t, q, 2)
	launch(6, easy)
	waitWorkerQueue(t, q, 3)
	close(running[0].release)
	running[0] = take(5)
	// At 4 the easy minimum is now met. The older hard request is next.
	close(running[1].release)
	running[1] = take(4)
	launch(7, hard)
	waitWorkerQueue(t, q, 2)
	tracker.mu.Lock()
	tracker.setWorkerLimit(6, time.Now())
	tracker.mu.Unlock()
	// Both newly available slots must be filled, independent of start order.
	seen := map[int]bool{}
	for range 2 {
		select {
		case e := <-started:
			seen[e.id] = true
			running = append(running, e)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if !seen[6] || !seen[7] {
		t.Fatal(seen)
	}
	for _, e := range running {
		close(e.release)
	}
	for range 8 {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestWorkerReservationCancelAndRefill(t *testing.T) {
	q := newCallPool(2).fixed
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	a, _, err := q.acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := q.acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		name string
		id   int
		err  error
	}
	done := make(chan result, 5)
	launch := func(c context.Context, name, class string) {
		c = context.WithValue(c, effortAttemptKey{}, &effortAttempt{class: class})
		go func() { id, _, err := q.acquire(c); done <- result{name, id, err} }()
	}
	cancelCtx, stop := context.WithCancel(ctx)
	defer stop()
	launch(ctx, "old", "hard")
	waitWorkerQueue(t, q, 1)
	launch(cancelCtx, "cancel", "easy")
	waitWorkerQueue(t, q, 2)
	stop()
	if r := <-done; r.name != "cancel" || !errors.Is(r.err, context.Canceled) {
		t.Fatal(r)
	}
	waitWorkerQueue(t, q, 1)
	launch(ctx, "first", "easy")
	waitWorkerQueue(t, q, 2)
	launch(ctx, "second", "easy")
	waitWorkerQueue(t, q, 3)
	for _, want := range []string{"first", "second", "old"} {
		q.release(a)
		r := <-done
		if r.name != want || r.id != a || r.err != nil {
			t.Fatal(want, r)
		}
	}
	q.release(a)
	q.release(b)
	waitWorkerQueue(t, q, 0)
	if q.easy != 0 || q.busy != 0 {
		t.Fatal("leaked worker")
	}
}

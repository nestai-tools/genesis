package analysis

import (
	"context"
	"math/bits"
	"slices"
	"sync"
)

// All model wrappers in a run share one admission queue. Fixed pools own
// their lock. A live pool uses the tracker lock so limit changes, generation
// and worker assignments are atomic with respect to each other.
type callPool struct{ fixed *workerQueue }

func newCallPool(limit int) callPool {
	return callPool{fixed: &workerQueue{mu: new(sync.Mutex), limit: limit}}
}

type workerQueue struct {
	mu         *sync.Mutex
	limit      int
	changed    chan struct{}
	busy, easy uint32
	waiting    []*workerRequest
}
type workerRequest struct {
	easy  bool
	ready chan struct{}
}

// Easy extraction and its helper share the reservation regardless of API level names.
// Refill its quarter of the current capacity only when there is demand.
// Beyond that minimum use FIFO. With one worker neither class can monopolize it.
func (q *workerQueue) next() int {
	if len(q.waiting) == 0 || bits.OnesCount32(q.busy) >= q.limit {
		return -1
	}
	if q.limit > 1 && bits.OnesCount32(q.easy) < (q.limit+3)/4 {
		for i, r := range q.waiting {
			if r.easy {
				return i
			}
		}
	}
	return 0
}

// Signal only the next eligible waiter. It checks pause, cancellation and
// capacity again before taking the slot, then wakes the next one if needed.
func (q *workerQueue) notify() {
	if i := q.next(); i >= 0 {
		select {
		case q.waiting[i].ready <- struct{}{}:
		default:
		}
	}
}

func (q *workerQueue) acquire(ctx context.Context) (int, <-chan struct{}, error) {
	attempt, _ := ctx.Value(effortAttemptKey{}).(*effortAttempt)
	r := &workerRequest{easy: attempt != nil && (attempt.class == "easy" || attempt.class == "fast" || attempt.class == "low" || attempt.class == "helper"), ready: make(chan struct{}, 1)}
	q.mu.Lock()
	q.waiting = append(q.waiting, r)
	q.mu.Unlock()
	for {
		err := checkpoint(ctx)
		q.mu.Lock()
		if err != nil {
			i := slices.Index(q.waiting, r)
			q.waiting = slices.Delete(q.waiting, i, i+1)
			q.notify()
			q.mu.Unlock()
			return 0, nil, err
		}
		if i := q.next(); i >= 0 && q.waiting[i] == r {
			q.waiting = slices.Delete(q.waiting, i, i+1)
			slot := bits.TrailingZeros32(^q.busy)
			q.busy |= 1 << slot
			if r.easy {
				q.easy |= 1 << slot
			}
			generation := q.changed
			q.notify()
			q.mu.Unlock()
			return slot + 1, generation, nil
		}
		q.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-r.ready:
		}
	}
}

func (q *workerQueue) release(id int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.busy &^= 1 << (id - 1)
	q.easy &^= 1 << (id - 1)
	q.notify()
}

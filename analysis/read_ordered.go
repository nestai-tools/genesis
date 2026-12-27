package analysis

import (
	"runtime"
	"sync"
)

// readOrdered visits disjoint index ranges under the caller's workspace
// lock. The caller owns a result slot per index. Preserve both result order
// and the first validation error independently of goroutine scheduling.
// These local file reads do not compete for slots in the AI job queue.
func readOrdered(n, perWorker int, read func(int) error) error {
	workers := min(6, runtime.GOMAXPROCS(0), max(1, (n+perWorker-1)/perWorker))
	visit := func(lo, hi int) error {
		for i := lo; i < hi; i++ {
			if err := read(i); err != nil {
				return err
			}
		}
		return nil
	}
	if workers == 1 {
		return visit(0, n)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	for k := range workers {
		wg.Go(func() { errs[k] = visit(n*k/workers, n*(k+1)/workers) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

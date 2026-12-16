package analysis

import (
	"context"
	"errors"
	"fmt"
)

// BlockedBatch describes an exhausted provider request without exposing
// source text, model output or tickets in progress files.
type BlockedBatch struct {
	Batch     int    `json:"batch"`
	Block     int    `json:"block,omitempty"`
	FirstRow  int    `json:"first_row,omitempty"`
	LastRow   int    `json:"last_row,omitempty"`
	TotalRows int    `json:"total_rows,omitempty"`
	Attempts  int    `json:"attempts"`
	Reason    string `json:"reason"`
	Detail    string `json:"detail,omitempty"`
	Part      string `json:"part,omitempty"`
}

func (b BlockedBatch) String() string {
	label := fmt.Sprintf("#%d", b.Batch)
	if b.Block > 0 {
		label += fmt.Sprintf(" block %d", b.Block)
	}
	if b.FirstRow > 0 {
		label += fmt.Sprintf(" rows %d–%d", b.FirstRow, b.LastRow)
	}
	if b.Part != "" {
		label += " part " + b.Part
	}
	msg := fmt.Sprintf("%s · %s (%d attempts)", label, b.Reason, b.Attempts)
	if b.Detail != "" {
		msg += " · " + b.Detail
	}
	return msg
}

// ErrBlocked is returned after independent work has drained and at least
// one leaf still needs a valid response. See TaskProgress.Blocked for details.
var ErrBlocked = errors.New("blocked batches")

type retryKey struct{}
type retryQueue struct {
	location BlockedBatch
	jobs     []func(context.Context) error
}

func setLocation(ctx context.Context, block int, part *tablePart) {
	if q, _ := ctx.Value(retryKey{}).(*retryQueue); q != nil {
		q.location = BlockedBatch{Batch: q.location.Batch, Block: block}
		if part != nil {
			q.location.FirstRow, q.location.LastRow, q.location.TotalRows = part.FirstRow, part.LastRow, part.TotalRows
		}
	}
}

// A root owns its result slots. Run every independent root before its retry
// queue. Only the failed leaves are retried, in the same worker limit. No
// waiting goroutine holds a provider slot. Drain siblings before returning
// ErrBlocked, but propagate cancellation and infrastructure errors immediately.
func runBatches(ctx context.Context, n, limit, offset int, work func(context.Context, int) (bool, error)) error {
	queues := make([]retryQueue, n)
	err := workers(ctx, n, limit, func(ctx context.Context, i int) error {
		q := &queues[i]
		q.location.Batch = offset + i + 1
		ctx = withBatch(context.WithValue(ctx, retryKey{}, q), offset+i)
		cached, err := work(ctx, i)
		if err == nil && len(q.jobs) > 0 {
			return nil
		}
		return finishBatch(ctx, cached, err)
	})
	if err != nil {
		return err
	}
	var pending []int
	for i := range queues {
		if len(queues[i].jobs) > 0 {
			pending = append(pending, i)
		}
	}
	return workers(ctx, len(pending), limit, func(ctx context.Context, j int) error {
		i := pending[j]
		ctx = withBatch(ctx, offset+i)
		var blocked error
		for _, retry := range queues[i].jobs {
			if err := retry(ctx); errors.Is(err, ErrBlocked) {
				blocked = errors.Join(blocked, err)
			} else if err != nil {
				return finishBatch(ctx, false, err)
			}
		}
		if blocked != nil {
			reportTask(ctx, func(p *TaskProgress) { p.mark(offset+i, 'b') })
			return blocked
		}
		return finishBatch(ctx, false, nil)
	})
}

// Package generation holds transport-neutral limits shared by analysis and projections.
package generation

import (
	"context"
	"errors"
	"fmt"
)

var (
	Invalid = errors.New("invalid model response")
	Length  = fmt.Errorf("%w: generation limit reached (finish_reason=length)", Invalid)
	Context = errors.New("request exceeds context window")
)

func Limited(err error) bool { return errors.Is(err, Length) || errors.Is(err, Context) }

// Keep the public recipe callback compatible with existing SDK integrations.
type RowBatch struct{ Rows, Fields int }
type rowKey struct{}

func WithRows(ctx context.Context, rows, fields int) context.Context {
	return context.WithValue(ctx, rowKey{}, RowBatch{rows, fields})
}
func Rows(ctx context.Context) RowBatch { r, _ := ctx.Value(rowKey{}).(RowBatch); return r }

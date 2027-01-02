package projection

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/nestai-tools/genesis/internal/generation"
)

func TestProjectionLimitsAndRowRepair(t *testing.T) {
	for _, mode := range []string{"length", "missing", "invalid", "cancelled"} {
		rows := []row{{"a": 1}, {"a": 2}, {"a": 3}}
		var calls []int
		gen := func(ctx context.Context, _ string, _ json.RawMessage) (json.RawMessage, error) {
			n := generation.Rows(ctx).Rows
			calls = append(calls, n)
			if len(calls) == 1 {
				if mode == "length" {
					return nil, generation.Length
				}
				return []byte(`{"items":[{"row":0,"b":"a"},{"row":2,"b":"c"}]}`), nil
			}
			if mode == "length" {
				if n == 1 {
					return []byte(`{"items":[{"row":0,"b":"a"}]}`), nil
				}
				return []byte(`{"items":[{"row":2,"b":"c"},{"row":1,"b":"b"}]}`), nil
			}
			if mode == "invalid" {
				return []byte(`{"items":[{"row":0,"b":"wrong"}]}`), nil
			}
			if mode == "cancelled" {
				return nil, context.Canceled
			}
			return []byte(`{"items":[{"row":1,"b":"b"}]}`), nil
		}
		err := (RecipeOutput{Path: "synthetic", Enrich: []string{"b"}}).enrich(t.Context(), Input{Generate: gen}, rows)
		if mode == "invalid" || mode == "cancelled" {
			if err == nil || rows[0]["b"] != nil || mode == "cancelled" && !errors.Is(err, context.Canceled) {
				t.Fatal(mode, err, rows)
			}
			continue
		}
		want := []int{3, 1}
		if mode == "length" {
			want = append(want, 2)
		}
		if err != nil || !slices.Equal(calls, want) || fmt.Sprint(rows[0]["b"], rows[1]["b"], rows[2]["b"]) != "abc" {
			t.Fatal(mode, err, rows, calls)
		}
	}
}

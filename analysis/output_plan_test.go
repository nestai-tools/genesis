package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func TestPlanAndSplitKnowledgeOutput(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		reserve    int
		truncate   bool
		want       []string
	}{
		{"short", "Nazwa firmy", 3600, false, []string{"1-4"}},
		{"dense", "Koszt wynosi 5%, 10%, 12%, 15%, 20%, 30%, 40%, 50%, 55%, 60%.", 3600, false, []string{"1-2", "3-4"}},
		{"length", "Nazwa firmy", 3600, true, []string{"1-4", "1-2", "3-4"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, _ := verificationConfig(t, strings.TrimSpace(strings.Repeat(tc.body+"\n\n", 4)))
			opt := smartOptions(func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
				return []byte(`{"ends":[4]}`), nil
			})
			opt.AnswerBudget = func(settings analysis.Settings) int { return tc.reserve }
			var calls []string
			generate := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
				in, err := decodeInput(task)
				if err != nil {
					return nil, err
				}
				calls = append(calls, fmt.Sprintf("%d-%d", in.Blocks[0].ID, in.Blocks[len(in.Blocks)-1].ID))
				if tc.truncate && len(in.Blocks) == 4 {
					return nil, analysis.ErrOutputLength
				}
				return []byte(emptyGrouped), nil
			}
			if _, err := analysis.Process(t.Context(), root, opt, generate); err != nil || !slices.Equal(calls, tc.want) {
				t.Fatalf("calls=%v err=%v", calls, err)
			}
			// Replaying the same workspace under a tighter budget must not ask for
			// any of the validated groups again.
			opt.AnswerBudget = func(analysis.Settings) int { return 1 }
			if _, err := analysis.Process(t.Context(), root, opt, generate); err != nil || !slices.Equal(calls, tc.want) {
				t.Fatalf("replayed calls=%v err=%v", calls, err)
			}
		})
	}
}

func TestLengthOnAtomicLeaf(t *testing.T) {
	for _, rescue := range []bool{false, true} {
		t.Run(fmt.Sprintf("rescue=%v", rescue), func(t *testing.T) {
			root, opt := verificationConfig(t, "Termin wynosi 3 dni.")
			opt.Effort = "high"
			var calls []string
			provider := func(level string) analysis.StageProvider {
				settings := opt.Settings
				settings.Effort = level
				return analysis.StageProvider{Settings: settings, Generate: func(context.Context, analysis.Task) (json.RawMessage, error) {
					calls = append(calls, level)
					if level == "extreme" {
						return []byte(emptyGrouped), nil
					}
					return nil, analysis.ErrOutputLength
				}}
			}
			if rescue {
				opt.Providers["analyze.knowledge.effort.rescue"] = provider("extreme")
			}
			_, err := analysis.Process(t.Context(), root, opt, provider("high").Generate)
			if rescue {
				if err != nil || !slices.Equal(calls, []string{"high", "extreme"}) {
					t.Fatal(calls, err)
				}
			} else if !errors.Is(err, analysis.ErrBlocked) || !slices.Equal(calls, []string{"high"}) || !strings.Contains(err.Error(), "output length") {
				t.Fatal(calls, err)
			}
		})
	}
}

func TestOutputPlanPreservesTableRows(t *testing.T) {
	var table strings.Builder
	table.WriteString("| Typ | Kwota | Udział |\n| --- | --- | --- |\n")
	for i := 1; i <= 16; i++ {
		fmt.Fprintf(&table, "| wariant %d | %d PLN | %d%% |\n", i, i*1000, i)
	}
	text := strings.TrimSpace(table.String())
	root, opt := verificationConfig(t, text)
	opt.SmartGrouping = true
	opt.AnswerBudget = func(analysis.Settings) int { return 3600 }
	var got strings.Builder
	var windows []int
	_, err := analysis.Process(t.Context(), root, opt, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		in, err := decodeInput(task)
		if err != nil {
			return nil, err
		}
		if in.Table == nil || len(in.Blocks) != 1 || !strings.Contains(in.Table.Header, "Kwota") {
			return nil, errors.New("missing table boundaries or schema")
		}
		windows = append(windows, in.Table.First, in.Table.Last)
		got.WriteString(in.Blocks[0].Text)
		return []byte(emptyGrouped), nil
	})
	if err != nil || !slices.Equal(windows, []int{1, 8, 9, 16}) || got.String() != text {
		t.Fatal(err, windows, got.String())
	}
}

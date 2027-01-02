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

func TestCoveragePipeline(t *testing.T) {
	for _, tc := range []string{"complete", "gap", "local", "interrupted", "rescue", "dismiss", "false dismissal", "helper timeout", "both invalid"} {
		t.Run(tc, func(t *testing.T) {
			text := "Alicja spotkała Kota. Limit wynosi 34 punkty."
			if tc == "local" || tc == "false dismissal" {
				text += " Na etapie oceny nie ma możliwości uzupełniania i poprawy wniosku."
			}
			root, o := verificationConfig(t, text+"\n\nDodatkowy akapit kontrolny.")
			o.Effort = "high"
			o.PreferLow = true
			o.BatchSections = 2
			var calls []string
			var verified bool
			stop := errors.New("stop before supplement")
			first := true
			provider := func(level string) analysis.StageProvider {
				cfg := o.Settings
				cfg.Effort = level
				if level == "helper" {
					cfg.Model = "system-one"
					cfg.Effort = "fast"
				}
				return analysis.StageProvider{Settings: cfg, Generate: func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
					calls = append(calls, level)
					_, payload, _ := strings.Cut(task.Prompt, "Input JSON\n")
					switch level {
					case "basic":
						if !task.LongExtraction {
							return nil, errors.New("short extraction")
						}
						return groupedReply(1), nil
					case "helper":
						if tc == "helper timeout" {
							return nil, context.DeadlineExceeded
						}
						if !strings.Contains(payload, "Dodatkowy akapit") || !strings.Contains(payload, "spotkała") || !strings.Contains(payload, "facts") {
							return nil, errors.New("missing comparison input")
						}
						if tc == "complete" || tc == "local" {
							return []byte(`{"gaps":[]}`), nil
						}
						return []byte(`{"gaps":[{"block":1,"reason":"Brakuje limitu."}]}`), nil
					case "high", "max":
						if !task.LongExtraction || strings.Contains(payload, "Dodatkowy akapit") || !strings.Contains(payload, "gaps") {
							return nil, errors.New("regenerated entire input")
						}
						if tc == "interrupted" && first {
							first = false
							return nil, stop
						}
						if tc == "both invalid" || tc == "rescue" && level == "high" {
							return []byte(`{}`), nil
						}
						if tc == "dismiss" || tc == "false dismissal" && level == "high" {
							return []byte(`{"additions":` + emptyGrouped + `,"dismissed":[{"block":1,"reason":"Already covered"}]}`), nil
						}
						var in struct{ Known []struct{ ID string } }
						if err := json.Unmarshal([]byte(payload), &in); err != nil || len(in.Known) != 1 {
							return nil, errors.New("missing existing objects")
						}
						pred, value, quote := "limit", "34", "Limit wynosi 34 punkty."
						if tc == "local" || tc == "false dismissal" {
							pred, value, quote = "correction_permitted", "false", "Na etapie oceny nie ma możliwości uzupełniania i poprawy wniosku."
						}
						return []byte(fmt.Sprintf(`{"additions":{"artifacts":[],"mentions":[],"relations":[],"evidence":[{"block":1,"quote":%q}],"assertions":[{"subject":%q,"predicate":%q,"value":%q,"evidence":0}]},"dismissed":[]}`, quote, in.Known[0].ID, pred, value)), nil
					}
					return nil, errors.New("unexpected call")
				}}
			}
			for k, v := range map[string]string{"easy": "basic", "normal": "medium", "hard": "high", "rescue": "max"} {
				o.Providers["analyze.knowledge.effort."+k] = provider(v)
			}
			o.Providers["analyze.knowledge.coverage"] = provider("helper")
			o.Providers["knowledge.verify"] = verifier("main", func(raw string, ids []int) error {
				verified = true
				n := 3
				if tc == "complete" || tc == "dismiss" {
					n = 2
				}
				if len(ids) != n || !strings.Contains(raw, "spotkała") {
					return fmt.Errorf("merge mismatch: %v", ids)
				}
				return nil
			}, nil)
			var stats analysis.ExtractionProgress
			ctx := analysis.WithProgress(t.Context(), func(p analysis.Progress) {
				if p.Stage == "analyze.knowledge" {
					stats = p.ExtractionTotals()
				}
			})
			run := func() error { _, err := analysis.Process(ctx, root, o, provider("high").Generate); return err }
			if tc == "helper timeout" || tc == "both invalid" {
				want := []string{"basic", "helper", "helper"}
				if tc == "both invalid" {
					want = []string{"basic", "helper", "high", "max"}
				}
				if err := run(); !errors.Is(err, analysis.ErrBlocked) || !slices.Equal(calls, want) || verified {
					t.Fatal(err, calls, verified)
				}
				return
			}
			if tc == "interrupted" {
				if err := run(); !errors.Is(err, stop) {
					t.Fatal(calls, err)
				}
			}
			if err := run(); err != nil {
				t.Fatal(calls, err)
			}
			want := []string{"basic", "helper"}
			if tc != "complete" {
				want = append(want, "high")
			}
			if tc == "interrupted" {
				want = append(want, "high")
			}
			if tc == "rescue" || tc == "false dismissal" {
				want = append(want, "max")
			}
			if !verified || !slices.Equal(calls, want) || stats.CheckedDrafts != 1 {
				t.Fatal(verified, calls, stats)
			}
			if tc == "interrupted" && stats.CoverageReused != 1 {
				t.Fatal(stats)
			}
			if tc == "dismiss" && stats.DismissedBlocks != 1 {
				t.Fatal(stats)
			}
			if tc != "complete" && tc != "dismiss" && stats.SupplementalFacts != 1 {
				t.Fatal(stats)
			}
			if err := run(); err != nil || !slices.Equal(calls, want) {
				t.Fatal(err, calls)
			}
		})
	}
}

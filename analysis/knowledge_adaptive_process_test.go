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

type syntheticCall func(string, analysis.Task) (json.RawMessage, error)

func adaptiveProviders(o *analysis.ProcessOptions, call syntheticCall) analysis.Generate {
	o.SmartGrouping, o.PreferLow, o.KeepHardEffort = true, true, true
	o.BatchSections = 4
	o.Effort = "high"
	o.AnswerBudget = func(analysis.Settings) int { return 3600 }
	add := func(key, level string) analysis.Generate {
		cfg := o.Settings
		cfg.Effort = level
		run := func(_ context.Context, t analysis.Task) (json.RawMessage, error) { return call(level, t) }
		o.Providers["analyze.knowledge."+key] = analysis.StageProvider{Settings: cfg, Generate: run}
		return run
	}
	for k, v := range map[string]string{"fast": "fast", "low": "low", "normal": "medium", "hard": "high", "rescue": "extreme"} {
		add("effort."+k, v)
	}
	add("assistant", "medium")
	add("coverage", "medium")
	return o.Providers["analyze.knowledge.effort.hard"].Generate
}

func TestAdaptivePartialAndResume(t *testing.T) {
	root, o := verificationConfig(t, "Alicja spotkała Kota. Limit kosztów 34 PLN.\n\nDrugi akapit kontrolny.")
	var plans, extractions, repairs, verified int
	stop := errors.New("stop at supplement")
	gen := adaptiveProviders(&o, func(level string, task analysis.Task) (json.RawMessage, error) {
		_, body, _ := strings.Cut(task.Prompt, "Input JSON\n")
		switch {
		case strings.Contains(body, `"outline"`):
			plans++
			if strings.Contains(body, "Alicja") || !strings.Contains(string(task.Schema), "citations") {
				return nil, errors.New("invalid planning scope")
			}
			return []byte(`{"groups":[{"end":2,"kind":"list","difficulty":"low","facts":3,"relations":1,"citations":3}]}`), nil
		case strings.Contains(body, `"gaps"`):
			repairs++
			if level != "high" || strings.Contains(body, "Drugi akapit") || !strings.Contains(body, "spotkała") || !strings.Contains(body, "unknown subject") {
				return nil, errors.New("wrong repair scope")
			}
			if repairs == 1 {
				return nil, stop
			}
			var in struct{ Known []struct{ ID string } }
			if err := json.Unmarshal([]byte(body), &in); err != nil || len(in.Known) != 1 {
				return nil, errors.New("missing known")
			}
			return []byte(fmt.Sprintf(`{"additions":{"artifacts":[],"mentions":[],"relations":[],"evidence":[{"block":1,"quote":"Limit kosztów 34 PLN."}],"assertions":[{"subject":%q,"predicate":"limit","value":"34","evidence":0}]},"dismissed":[]}`, in.Known[0].ID)), nil
		case !task.LongExtraction:
			if level != "high" {
				return nil, errors.New("weak sample")
			}
			return []byte(`{"gaps":[]}`), nil
		default:
			extractions++
			if task.AnswerTokens != 1500 || level != "low" {
				return nil, fmt.Errorf("wrong level %s, answer %d", level, task.AnswerTokens)
			}
			return []byte(strings.Replace(string(groupedReply(1)), `"assertions":[`, `"assertions":[{"subject":"missing","predicate":"limit","value":"34","evidence":0},`, 1)), nil
		}
	})
	o.Providers["knowledge.verify"] = verifier("main", func(body string, ids []int) error {
		if len(ids) != 3 || !strings.Contains(body, "spotkała") || !strings.Contains(body, "34") {
			return fmt.Errorf("lost facts %v", ids)
		}
		verified++
		return nil
	}, nil)
	if _, err := analysis.Process(t.Context(), root, o, gen); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	if _, err := analysis.Process(t.Context(), root, o, gen); err != nil || plans != 1 || extractions != 1 || repairs != 2 || verified != 1 {
		t.Fatal(err, plans, extractions, repairs, verified)
	}
}

func TestAdaptiveSplitAndLearning(t *testing.T) {
	for _, mode := range []string{"length", "forecast", "invalid plan", "bad reference"} {
		t.Run(mode, func(t *testing.T) {
			root, o := verificationConfig(t, "Kontakt A.\n\nKontakt B.\n\nKontakt C.\n\nKontakt D.")
			o.VerifyKnowledge = false
			var got []string
			outlines := 0
			gen := adaptiveProviders(&o, func(level string, task analysis.Task) (json.RawMessage, error) {
				if !task.LongExtraction {
					outlines++
					if mode == "invalid plan" {
						return []byte(`{"groups":[]}`), nil
					}
					facts := 4
					if mode == "forecast" {
						facts = 100
					}
					return []byte(fmt.Sprintf(`{"groups":[{"end":4,"kind":"contact","difficulty":"low","facts":%d,"relations":0,"citations":%d}]}`, facts, facts)), nil
				}
				in, e := decodeInput(task)
				if e != nil {
					return nil, e
				}
				got = append(got, fmt.Sprintf("%d-%d-%s-%d", in.Blocks[0].ID, len(in.Blocks), level, task.AnswerTokens))
				if len(in.Blocks) > 2 {
					if mode == "length" {
						return nil, analysis.ErrOutputLength
					}
					if mode == "bad reference" {
						return []byte(`{}`), nil
					}
				}
				return []byte(emptyGrouped), nil
			})
			want := map[string][]string{
				"length":        {"1-4-low-1500", "1-2-low-2250", "3-2-low-2250"},
				"forecast":      {"1-2-low-8000", "3-2-low-8000"},
				"invalid plan":  {"1-4-medium-4000"},
				"bad reference": {"1-4-low-1500", "1-2-medium-1500", "3-2-medium-1500"},
			}[mode]
			for range 2 {
				if _, err := analysis.Process(t.Context(), root, o, gen); err != nil || !slices.Equal(got, want) || outlines != 1 {
					t.Fatal(err, got, outlines)
				}
			}
		})
	}
}

func TestAdaptiveSplitSupplement(t *testing.T) {
	root, o := verificationConfig(t, "Alicja spotkała Kota. Limit 34 PLN.\n\nKwota 55 PLN.\n\nOdrębne informacje.")
	var sizes []int
	generated := 0
	gen := adaptiveProviders(&o, func(level string, task analysis.Task) (json.RawMessage, error) {
		_, body, _ := strings.Cut(task.Prompt, "Input JSON\n")
		if strings.Contains(body, `"outline"`) {
			return []byte(`{"groups":[{"end":3,"kind":"prose","difficulty":"medium","facts":3,"relations":0,"citations":3}]}`), nil
		}
		if !task.LongExtraction {
			return []byte(`{"gaps":[]}`), nil
		}
		if !strings.Contains(body, `"gaps"`) {
			generated++
			return groupedReply(1), nil
		}
		var input struct {
			Gaps  []struct{ Block int }
			Known []struct{ ID string }
		}
		if err := json.Unmarshal([]byte(body), &input); err != nil || len(input.Known) != 1 || len(input.Gaps) == 0 || strings.Contains(body, "Odrębne") {
			return nil, errors.New("bad supplement")
		}
		sizes = append(sizes, len(input.Gaps))
		if len(input.Gaps) > 1 {
			return nil, analysis.ErrOutputLength
		}
		id := input.Gaps[0].Block
		value := "34"
		if id == 2 {
			value = "55"
		}
		return []byte(fmt.Sprintf(`{"additions":{"artifacts":[],"mentions":[],"relations":[],"evidence":[{"block":%d,"quote":"@full"}],"assertions":[{"subject":%q,"predicate":"limit","value":%q,"evidence":0}]},"dismissed":[]}`, id, input.Known[0].ID, value)), nil
	})
	o.Providers["knowledge.verify"] = verifier("main", func(body string, ids []int) error {
		if len(ids) != 4 || !strings.Contains(body, "34") || !strings.Contains(body, "55") {
			return errors.New("lost supplement")
		}
		return nil
	}, nil)
	if _, err := analysis.Process(t.Context(), root, o, gen); err != nil || generated != 1 || !slices.Equal(sizes, []int{2, 1, 1}) {
		t.Fatal(err, generated, sizes)
	}
}

func TestAdaptiveLegacyResume(t *testing.T) {
	root, o := verificationConfig(t, "Alicja spotkała Kota. Limit 34 PLN.\n\nKontakt z biurem.")
	stop := errors.New("stop before second group")
	o.Effort = "high"
	o.SmartGrouping = true
	o.BatchSections = 4
	cfg := o.Settings
	cfg.Effort = "medium"
	o.Providers["analyze.knowledge.assistant"] = analysis.StageProvider{Settings: cfg, Generate: func(context.Context, analysis.Task) (json.RawMessage, error) { return []byte(`{"ends":[1,2]}`), nil }}
	old := func(ctx context.Context, t analysis.Task) (json.RawMessage, error) {
		in, e := decodeInput(t)
		if e != nil {
			return nil, e
		}
		if in.Blocks[0].ID != 1 {
			return nil, stop
		}
		return groupedReply(1), nil
	}
	o.Providers["analyze.knowledge.effort.hard"] = analysis.StageProvider{Settings: cfg, Generate: old}
	if _, err := analysis.Process(t.Context(), root, o, old); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	generated := 0
	gen := adaptiveProviders(&o, func(level string, task analysis.Task) (json.RawMessage, error) {
		_, body, _ := strings.Cut(task.Prompt, "Input JSON\n")
		if strings.Contains(body, "Alicja") || strings.Contains(body, "outline") || strings.Contains(body, `"gaps"`) {
			return nil, errors.New("old work requested again")
		}
		if !task.LongExtraction {
			return []byte(`{"gaps":[]}`), nil
		}
		generated++
		return []byte(emptyGrouped), nil
	})
	o.Providers["knowledge.verify"] = verifier("main", func(body string, ids []int) error {
		if len(ids) != 2 {
			return fmt.Errorf("lost cached claims: %v", ids)
		}
		return nil
	}, nil)
	if _, err := analysis.Process(t.Context(), root, o, gen); err != nil || generated != 1 {
		t.Fatal(err, generated)
	}
}

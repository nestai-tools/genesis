package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

func smartOptions(assist analysis.Generate) analysis.ProcessOptions {
	cfg := analysis.Settings{Provider: "host", Model: "demo", Effort: "high", Language: "pl"}
	opt := analysis.ProcessOptions{SmartGrouping: true, Until: "knowledge", WorkflowOptions: analysis.WorkflowOptions{Settings: cfg, Workers: 1}}
	cfg.Effort = "low"
	opt.Providers = map[string]analysis.StageProvider{"analyze.knowledge.assistant": {Settings: cfg, Generate: assist}}
	return opt
}

func TestSmartGroupingPlan(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		want        []int
	}{
		{"AI boundary", `{"ends":[2,6]}`, []int{2, 4}},
		{"missing suffix", `{"ends":[1,4]}`, []int{6}},
		{"reordered", `{"ends":[4,3,6]}`, []int{6}},
		{"extra fields", `{"ends":[3,6],"evil":true}`, []int{6}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := sample(t, strings.TrimSpace(strings.Repeat(example+"\n\n", 6)))
			if _, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{Until: "structure"}, onePerBlock); err != nil {
				t.Fatal(err)
			}
			plans := 0
			opt := smartOptions(func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
				if strings.Contains(task.Prompt, "Alicja") || !strings.Contains(task.Prompt, "\"outline\"") {
					return nil, errors.New("source leaked or missing outline")
				}
				plans++
				return []byte(tc.reply), nil
			})
			var got []int
			_, err := analysis.Process(t.Context(), root, opt, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
				in, e := decodeInput(task)
				if e != nil {
					return nil, e
				}
				got = append(got, len(in.Blocks))
				return []byte(emptyGrouped), nil
			})
			if err != nil || plans != 1 || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("calls=%d, groups=%v, err=%v", plans, got, err)
			}
		})
	}
}

const badName = `{"evidence":[{"block":1,"quote":"@full"}],"artifacts":[{"key":"org","label":"Fundacja Tryton","type":"Organization","description":"Organizator","aliases":[]}],"mentions":[{"artifact":"org","name":"Fundacja Tryton","evidence":0}],"assertions":[{"subject":"org","predicate":"role","value":"organizator","evidence":0}],"relations":[]}`

func TestSmartGroupingCitation(t *testing.T) {
	for _, mode := range []string{"direct", "second", "resume", "cancellation", "quote"} {
		t.Run(mode, func(t *testing.T) {
			root := sample(t, "Raport składa się do Fundacji Tryton.\n\nDRUGI BLOK.\n\nTRZECI BLOK.")
			if _, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{Until: "structure"}, onePerBlock); err != nil {
				t.Fatal(err)
			}
			plans, cheap, focused, main, other := 0, 0, 0, 0, 0
			var ticket string
			retry := false
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			fix := func(task analysis.Task) (json.RawMessage, error) {
				if strings.Contains(task.Prompt, "DRUGI BLOK") || strings.Contains(task.Prompt, "organizator") || !strings.Contains(task.Prompt, "Fundacji Tryton") {
					return nil, errors.New("repair escaped the failed fragment")
				}
				if mode == "quote" {
					return []byte(`{"text":"Raport składa się do Fundacji Tryton."}`), nil
				}
				return []byte(`{"text":"Fundacji Tryton"}`), nil
			}
			opt := smartOptions(func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
				if strings.Contains(task.Prompt, "\"outline\"") {
					plans++
					return []byte(`{"ends":[2,3]}`), nil
				}
				cheap++
				if mode == "cancellation" && !retry {
					cancel()
					return nil, context.Canceled
				}
				if (mode == "second" || mode == "resume") && !retry {
					return []byte(`{"text":"Raport"}`), nil
				}
				return fix(task)
			})
			primary := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
				if strings.Contains(task.Prompt, "Fix just one rejected") {
					focused++
					if mode == "resume" {
						return []byte(`{"text":"Tryton"}`), nil
					}
					return fix(task)
				}
				in, err := decodeInput(task)
				if err != nil {
					return nil, err
				}
				if in.Blocks[0].ID == 3 {
					other++
					return []byte(emptyGrouped), nil
				}
				main++
				ticket = task.Ticket
				if mode == "quote" {
					return []byte(strings.NewReplacer("\"name\":\"Fundacja Tryton\"", "\"name\":\"Fundacji Tryton\"", "@full", "Raport składa się do Fundacji Tryton!").Replace(badName)), nil
				}
				return []byte(badName), nil
			}
			_, err := analysis.Process(ctx, root, opt, primary)
			base := filepath.Join(root, ".genesis", "analysis", ticket)
			if mode == "resume" || mode == "cancellation" {
				want := analysis.ErrBlocked
				if mode == "cancellation" {
					want = context.Canceled
				}
				if !errors.Is(err, want) {
					t.Fatalf("want %v, got %v", want, err)
				}
				if _, e := os.Stat(base + ".gfb"); !errors.Is(e, os.ErrNotExist) {
					t.Fatal("unvalidated checkpoint")
				}
				if _, e := os.Stat(base + ".citation"); e != nil {
					t.Fatal(e)
				}
				retry = true
				_, err = analysis.Process(t.Context(), root, opt, primary)
			}
			if err != nil || main != 1 || other != 1 || plans != 1 {
				t.Fatalf("plans=%d, primary=%d, siblings=%d, error %v", plans, main, other, err)
			}
			wantCheap := 1
			if retry {
				wantCheap++
			}
			if (mode == "second" || mode == "resume") != (focused == 1) || cheap != wantCheap {
				t.Fatal("unexpected attempts", cheap, focused)
			}
			if _, e := os.Stat(base + ".citation"); !errors.Is(e, os.ErrNotExist) {
				t.Fatal("pending file retained")
			}
			var checked map[string][]map[string]any
			if e := wire.Unmarshal(read(t, base+".gfb"), &checked); e != nil {
				t.Fatal(e)
			}
			if checked["mentions"][0]["name"] != "Fundacji Tryton" || checked["artifacts"][0]["label"] != "Fundacja Tryton" || checked["assertions"][0]["value"] != "organizator" {
				t.Fatal("unexpected citation result", checked)
			}
		})
	}
}

func TestResumeWithRaisedKnowledgeEffort(t *testing.T) {
	root, o := verificationConfig(t, "Imię.\n\nNazwisko.")
	o.Effort = "high"
	o.PreferLow = true
	o.SmartGrouping = true
	o.BatchSections = 2
	stop := errors.New("stop before second group")
	var calls []string
	var counts analysis.ExtractionProgress
	ctx := analysis.WithProgress(t.Context(), func(p analysis.Progress) {
		if p.Stage == "analyze.knowledge" {
			counts = p.ExtractionTotals()
		}
	})
	provider := func(level string) analysis.StageProvider {
		cfg := o.Settings
		cfg.Effort = level
		return analysis.StageProvider{Settings: cfg, Generate: func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
			if strings.Contains(task.Prompt, "Plan extraction groups") {
				calls = append(calls, level+"-outline")
				return []byte(`{"ends":[1,2]}`), nil
			}
			if strings.Contains(task.Prompt, "\"facts\"") {
				calls = append(calls, level+"-coverage")
				return []byte(`{"gaps":[]}`), nil
			}
			in, err := decodeInput(task)
			if err != nil || len(in.Blocks) != 1 {
				return nil, errors.New("unexpected group")
			}
			if in.Blocks[0].ID == 2 && level == "low" {
				return nil, stop
			}
			calls = append(calls, level+"-"+strings.TrimSpace(in.Blocks[0].Text))
			return []byte(emptyGrouped), nil
		}}
	}
	run := func(level string) error {
		for _, role := range []string{"assistant", "effort.easy", "effort.normal", "coverage"} {
			o.Providers["analyze.knowledge."+role] = provider(level)
		}
		o.Providers["analyze.knowledge.effort.hard"] = provider("high")
		_, err := analysis.Process(ctx, root, o, provider("high").Generate)
		return err
	}
	if err := run("low"); !errors.Is(err, stop) {
		t.Fatal(err, calls)
	}
	o.Providers["analyze.knowledge.reuse"] = analysis.StageProvider{Settings: provider("low").Settings}
	if err := run("medium"); err != nil {
		t.Fatal(err, calls)
	}
	if counts.OutlineReused != 1 || counts.CoverageReused != 1 || !reflect.DeepEqual(calls, []string{"low-outline", "low-Imię.", "low-coverage", "medium-Nazwisko.", "medium-coverage"}) {
		t.Fatal(calls, counts.OutlineReused, counts.CoverageReused)
	}
}

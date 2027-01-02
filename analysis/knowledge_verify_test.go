package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
	"sync/atomic"
)

func verificationConfig(t *testing.T, body string) (string, analysis.ProcessOptions) {
	t.Helper()
	root := sample(t, body)
	if _, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{Until: "structure"}, onePerBlock); err != nil {
		t.Fatal(err)
	}
	o := analysis.ProcessOptions{Until: "knowledge", VerifyKnowledge: true, BatchSections: 1,
		WorkflowOptions: analysis.WorkflowOptions{Settings: analysis.Settings{Provider: "host", Model: "main", Language: "pl"}, Workers: 1},
		Providers:       map[string]analysis.StageProvider{}}
	return root, o
}

func verifier(model string, check func(string, []int) error, status map[int]string) analysis.StageProvider {
	return analysis.StageProvider{Settings: analysis.Settings{Provider: "host", Model: model, Language: "pl"},
		Generate: func(ctx context.Context, t analysis.Task) (json.RawMessage, error) {
			_, raw, _ := strings.Cut(t.Prompt, "Input JSON\n")
			var in struct{ Claims []struct{ ID int } }
			if err := json.Unmarshal([]byte(raw), &in); err != nil {
				return nil, err
			}
			var ids []int
			var answers []string
			for _, c := range in.Claims {
				ids = append(ids, c.ID)
				s := status[c.ID]
				if s == "" {
					s = "verified"
				}
				answers = append(answers, fmt.Sprintf(`{"id":%d,"status":"%s","quote":"","name":""}`, c.ID, s))
			}
			if err := check(raw, ids); err != nil {
				return nil, err
			}
			return []byte(`{"decisions":[` + strings.Join(answers, ",") + `]}`), nil
		}}
}
func TestVerifyKnowledgeDocumentBarrier(t *testing.T) {
	root, o := verificationConfig(t, example)
	another := filepath.Join(t.TempDir(), "other.txt")
	if err := os.WriteFile(another, []byte(example+" Dalszy tekst."), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := genesis.Add(root, another, "other", []string{"Test"}); err != nil {
		t.Fatal(err)
	}
	if _, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{Until: "structure"}, onePerBlock); err != nil {
		t.Fatal(err)
	}
	o.Workers = 2
	var extracted, checked atomic.Int32
	o.Providers["knowledge.verify"] = verifier("main", func(_ string, ids []int) error {
		if extracted.Load() != 2 {
			return errors.New("verification before extraction barrier")
		}
		checked.Add(1)
		return nil
	}, nil)
	r, err := analysis.Process(t.Context(), root, o, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		extracted.Add(1)
		return groupedReply(1), nil
	})
	if err != nil || checked.Load() != 2 || len(r.Completed) != 4 || r.Completed[2].Action != "knowledge.verify" {
		t.Fatal(err, r.Completed, checked.Load())
	}
}

func TestVerifyKnowledgeLowFirst(t *testing.T) {
	root, o := verificationConfig(t, example)
	o.Effort = "high"
	low := verifier("main", func(_ string, ids []int) error {
		if !slices.Equal(ids, []int{1, 2}) {
			return fmt.Errorf("low ids %v", ids)
		}
		return nil
	}, map[int]string{2: "unsupported"})
	low.Settings.Effort = "low"
	high := verifier("main", func(_ string, ids []int) error {
		if !slices.Equal(ids, []int{2}) {
			return fmt.Errorf("unnecessary escalation %v", ids)
		}
		return nil
	}, nil)
	high.Settings.Effort = "high"
	o.Providers["knowledge.verify.low"] = low
	o.Providers["knowledge.verify"] = high
	_, err := analysis.Process(t.Context(), root, o, func(context.Context, analysis.Task) (json.RawMessage, error) { return groupedReply(1), nil })
	if err != nil {
		t.Fatal(err)
	}
	p, err := analysis.ReadProgress(root)
	if err != nil || p == nil {
		t.Fatal(p, err)
	}
	v := p.ExtractionTotals()
	if v.LowCalls != 1 || v.VerifyCalls != 1 || v.DecisionCalls != 0 || v.Verified != 2 {
		t.Fatal(v)
	}
}

func TestVerifyKnowledgeRouting(t *testing.T) {
	root, o := verificationConfig(t, "Raport składa się do Fundacji Tryton.\n\nDrugi blok.")
	var calls []string
	o.Providers["knowledge.verify.system-one"] = verifier("fast", func(raw string, ids []int) error {
		if !slices.Equal(ids, []int{1, 2}) || !strings.Contains(raw, `"name":"Fundacji Tryton"`) || !strings.Contains(raw, `"subject":"Fundacja Tryton"`) {
			return fmt.Errorf("wrong verifier input %s", raw)
		}
		calls = append(calls, "fast")
		return nil
	}, map[int]string{2: "ambiguous"})
	o.Providers["knowledge.verify"] = verifier("main", func(_ string, ids []int) error {
		if !slices.Equal(ids, []int{2}) {
			return fmt.Errorf("wrong ids %v", ids)
		}
		calls = append(calls, "main")
		return nil
	}, map[int]string{2: "ambiguous"})
	o.Providers["analyze.knowledge.fallback"] = verifier("strong", func(_ string, ids []int) error {
		if !slices.Equal(ids, []int{2}) {
			return fmt.Errorf("wrong fallback ids %v", ids)
		}
		calls = append(calls, "strong")
		return nil
	}, map[int]string{2: "unsupported"})
	extract := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		calls = append(calls, "extract")
		if len(calls) == 1 {
			return []byte(badName), nil
		}
		return []byte(emptyGrouped), nil
	}
	r, err := analysis.Process(t.Context(), root, o, extract)
	if err != nil || !slices.Equal(calls, []string{"extract", "extract", "fast", "main", "strong"}) {
		t.Fatal(err, calls)
	}
	if len(r.Completed) != 2 || r.Completed[1].Action != "knowledge.verify" {
		t.Fatal(r.Completed)
	}
	p, err := analysis.ReadProgress(root)
	if err != nil || p == nil || p.Stage != "knowledge.verify" {
		t.Fatal(p, err)
	}
	v := p.ExtractionTotals()
	if v.Corrected != 1 || v.Unsupported != 1 || v.DecisionCalls != 1 || v.Escalations != 1 || v.VerifyCalls != 1 || v.LocalMatches != 1 {
		t.Fatal(v)
	}
	folder := filepath.Dir(r.Completed[1].Index)
	audit := read(t, filepath.Join(root, folder, "verification.json"))
	if !json.Valid(audit) || !strings.Contains(string(audit), `"status": "unsupported"`) {
		t.Fatal(string(audit))
	}
	data := read(t, filepath.Join(root, "knowledge", "changes", filepath.Base(folder)+".gfb"))
	var d struct {
		Assertions []any
		Mentions   []struct{ Name string }
		Artifacts  []struct{ Label string }
		Evidence   []struct{ Quote string }
	}
	if err := wire.Decode(data, &d); err != nil || len(d.Assertions) != 0 || len(d.Mentions) != 1 || d.Mentions[0].Name != "Fundacji Tryton" || d.Artifacts[0].Label != "Fundacja Tryton" || !strings.Contains(d.Evidence[0].Quote, d.Mentions[0].Name) {
		t.Fatal(err, d)
	}
}

func TestVerifyKnowledgeResumeAndQuarantine(t *testing.T) {
	root, o := verificationConfig(t, example)
	var ticket string
	count := 0
	extract := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		ticket = task.Ticket
		count++
		return []byte(knowledge), nil
	}
	stop := errors.New("stop")
	o.Providers["knowledge.verify"] = verifier("main", func(string, []int) error { return stop }, nil)
	if _, err := analysis.Process(t.Context(), root, o, extract); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	base := filepath.Join(root, ".genesis", "analysis", ticket)
	if _, err := os.Stat(base + ".gfb"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unverified cache entry")
	}
	if err := os.Rename(base+".draft", base+".citation"); err != nil {
		t.Fatal(err)
	}
	// A previous build left an answer awaiting citation repair. Resume without
	// issuing the extraction request. Reject one identity and its dependent edge.
	o.Providers["knowledge.verify"] = verifier("alternate", func(string, []int) error { return nil }, map[int]string{2: "contradicted"})
	r, err := analysis.Process(t.Context(), root, o, extract)
	if err != nil || count != 1 {
		t.Fatal(err, count)
	}
	folder := filepath.Dir(r.Completed[1].Index)
	var d struct{ Artifacts, Relations, Mentions, Assertions []any }
	if err = wire.Decode(read(t, filepath.Join(root, "knowledge", "changes", filepath.Base(folder)+".gfb")), &d); err != nil || len(d.Artifacts) != 1 || len(d.Relations) != 0 || len(d.Mentions) != 1 || len(d.Assertions) != 1 {
		t.Fatal(err, d)
	}
	p, err := analysis.ReadProgress(root)
	if err != nil || p == nil || p.ExtractionTotals().Ambiguous != 1 || p.ExtractionTotals().Contradicted != 1 {
		t.Fatal(err, p)
	}
}
func TestVerifyKnowledgeAgain(t *testing.T) {
	root, o := verificationConfig(t, example)
	o.Providers["knowledge.verify"] = verifier("first", func(string, []int) error { return nil }, map[int]string{3: "ambiguous"})
	calls := 0
	extract := func(context.Context, analysis.Task) (json.RawMessage, error) { calls++; return []byte(knowledge), nil }
	r, err := analysis.Process(t.Context(), root, o, extract)
	if err != nil {
		t.Fatal(err)
	}
	o.Reverify = filepath.Base(filepath.Dir(r.Completed[1].Index))
	o.Until = ""
	first := o.Reverify
	seen := 0
	o.Providers["knowledge.verify"] = verifier("second", func(_ string, ids []int) error { seen += len(ids); return nil }, nil)
	r, err = analysis.Process(t.Context(), root, o, extract)
	if err != nil || seen != 4 || calls != 1 || len(r.Completed) != 1 || r.Completed[0].Change == first {
		t.Fatal(err, seen, calls, r.Completed)
	}
	if len(r.State.Documents[0].Changes) != 1 || r.State.Documents[0].Changes[0] != r.Completed[0].Change {
		t.Fatal(r.State.Documents)
	}
	if _, err = analysis.Process(t.Context(), root, o, extract); err == nil {
		t.Fatal("superseded proposal reopened")
	}
	o.Reverify = r.Completed[0].Change
	r, err = analysis.Process(t.Context(), root, o, extract)
	if err != nil || seen != 4 || calls != 1 || r.Completed[0].Change != o.Reverify {
		t.Fatal(err, seen, calls, r.Completed)
	}
	if err = os.WriteFile(filepath.Join(root, "knowledge", "reviews", o.Reverify, "verification.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = analysis.Process(t.Context(), root, o, extract); err == nil || seen != 4 {
		t.Fatal("invalid audit was reused")
	}
}

func TestVerifyKnowledgeGuards(t *testing.T) {
	root, o := verificationConfig(t, "Raport składa się do Fundacji Tryton. Maksymalnie 40%.")
	o.Providers["knowledge.verify"] = verifier("main", func(string, []int) error { return nil }, nil)
	_, err := analysis.Process(t.Context(), root, o, func(context.Context, analysis.Task) (json.RawMessage, error) {
		return []byte(strings.Replace(badName, `"value":"organizator"`, `"value":"50%"`, 1)), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := analysis.ReadProgress(root)
	if err != nil || p == nil || p.ExtractionTotals().Ambiguous != 1 || p.ExtractionTotals().Corrected != 1 {
		t.Fatal(p, err)
	}
}

func TestVerifyKnowledgeInterruptedSplit(t *testing.T) {
	for _, mode := range []string{"length", "missing", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			root, opt := verificationConfig(t, example)
			opt.KeepHardEffort = true
			opt.Effort = "medium"
			var requested []string
			stop := errors.New("stop")
			interrupted := false
			primary := verifier("main", func(_ string, ids []int) error { return nil }, nil)
			primary.Settings.Effort = "medium"
			reply := primary.Generate
			primary.Generate = func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
				if task.AnswerTokens == 0 {
					return nil, errors.New("missing reserve")
				}
				data, err := reply(ctx, task)
				if err != nil {
					return nil, err
				}
				var out struct {
					Decisions []map[string]any `json:"decisions"`
				}
				if err = json.Unmarshal(data, &out); err != nil {
					return nil, err
				}
				var ids []int
				for _, d := range out.Decisions {
					ids = append(ids, int(d["id"].(float64)))
				}
				requested = append(requested, fmt.Sprint(ids))
				if len(ids) > 1 {
					if mode == "length" {
						return nil, analysis.ErrOutputLength
					}
					if mode == "missing" {
						out.Decisions = out.Decisions[:1]
					} else {
						out.Decisions = append(out.Decisions, out.Decisions[1])
					}
					return json.Marshal(out)
				}
				if ids[0] == 2 && !interrupted {
					interrupted = true
					return nil, stop
				}
				return data, nil
			}
			opt.Providers["knowledge.verify"] = primary
			extract := func(context.Context, analysis.Task) (json.RawMessage, error) { return groupedReply(1), nil }
			if _, err := analysis.Process(t.Context(), root, opt, extract); !errors.Is(err, stop) {
				t.Fatal(err, requested)
			}
			if _, err := analysis.Process(t.Context(), root, opt, extract); err != nil {
				t.Fatal(err, requested)
			}
			expected := []string{"[1 2]", "[2]", "[2]"}
			if mode == "length" {
				expected = []string{"[1 2]", "[1]", "[2]", "[2]"}
			}
			if !slices.Equal(requested, expected) {
				t.Fatal(requested)
			}
			p, err := analysis.ReadProgress(root)
			if err != nil || p.ExtractionTotals().Verified != 2 || len(p.Tasks[0].Profiles) != 1 || p.Tasks[0].Profiles[0].Validated != 1 {
				t.Fatal(err, p)
			}
		})
	}
}

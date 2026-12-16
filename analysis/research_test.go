package analysis_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

const researchPlan = `{"actions":[{"tool":"search","query":"Alicja"}]}`
const researchAnswer = `{"status":"answered","claims":[{"text":"Alicja spotkała kota.","citations":[{"source":1,"quote":"spotkała Kota."}]},{"text":"Alicja znała go od lat.","citations":[{"source":1,"quote":"Alicja"}]}]}`
const researchReview = `{"complete":true,"verdicts":[{"claim":2,"decision":"unsupported"},{"claim":1,"decision":"supported"}]}`

func researchWorkspace(t *testing.T) string {
	t.Helper()
	root := sample(t, example)
	modelRun(t, root, "book", "structure", sections)
	proposal := modelRun(t, root, "book", "knowledge", knowledge)
	if p, err := analysis.Research(t.Context(), root, analysis.ResearchOptions{Query: "Alicja"}, nil); err != nil || p.Reason != "no_current_knowledge" || p.Task != nil {
		t.Fatal(p, err)
	}
	if _, err := analysis.ReviewChange(t.Context(), root, proposalID(proposal), true, nil); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestResearchHostAndProvider(t *testing.T) {
	root := researchWorkspace(t)
	ctx := t.Context()
	in := genesis.Input{Root: root, Query: "Kogo znała Alicja?", Rounds: 2, Budget: 500}
	get := func(in genesis.Input) analysis.ResearchResult {
		t.Helper()
		raw, err := genesis.Invoke(ctx, "research", in, nil)
		if err != nil {
			t.Fatal(err)
		}
		return raw.(analysis.ResearchResult)
	}
	next := get(in)
	replies := []string{researchPlan, `{"actions":[{"tool":"relations","query":"Kot"},{"tool":"read_section","query":"1"}]}`, researchAnswer, researchReview}
	var tickets []string
	for i, stage := range []string{"research-plan", "research-plan", "research-answer", "research-verify"} {
		if next.Task == nil || next.Stage != stage || len(next.History) != i || (i > 0) != strings.Contains(next.Task.Prompt, example) {
			t.Fatalf("step %d: %+v", i, next)
		}
		if i == 1 && (!strings.Contains(next.Task.Prompt, "Kot") || next.Included != 1 || next.Tokens > 500) {
			t.Fatal(next)
		}
		tickets = append(tickets, next.Task.Ticket)
		in.History = next.History
		in.Ticket = next.Task.Ticket
		in.Answer = []byte(replies[i])
		bad := in
		bad.Budget++
		if _, err := genesis.Invoke(ctx, "research", bad, nil); err == nil {
			t.Fatal("changed budget accepted")
		}
		if i == 2 {
			bad = in
			bad.Answer = []byte(strings.Replace(replies[i], "spotkała Kota.", "miała psa.", 1))
			if _, err := genesis.Invoke(ctx, "research", bad, nil); err == nil || !strings.Contains(err.Error(), "exact, unique") {
				t.Fatal("fabricated quote accepted", err)
			}
		}
		if i == 3 {
			bad = in
			bad.Answer = []byte(strings.Replace(researchReview, `"claim":2`, `"claim":1`, 1))
			if _, err := genesis.Invoke(ctx, "research", bad, nil); err == nil {
				t.Fatal("duplicate verdict")
			}
			bad = in
			bad.History = append([]analysis.ResearchTurn(nil), in.History...)
			bad.History[0].Answer = []byte(`{"actions":[]}`)
			if _, err := genesis.Invoke(ctx, "research", bad, nil); err == nil {
				t.Fatal("rewritten history")
			}
		}
		next = get(in)
	}
	if next.Status != "partial" || !next.Verified || next.Rejected != 1 || len(next.Claims) != 1 || len(next.Sources) != 1 || next.Task != nil || len(next.History) != 0 || strings.Contains(next.Answer, "od lat") || len(next.Trace) != 3 || next.Rounds != 2 || next.Included != 1 {
		t.Fatal(next)
	}
	src := next.Sources[0]
	if example[src.Start:src.End] != src.Quote || src.Document != "book" || src.Block != 1 || src.Revision != 1 {
		t.Fatal(src)
	}
	calls := 0
	direct, err := analysis.Research(ctx, root, analysis.ResearchOptions{Query: in.Query, Budget: in.Budget, Rounds: 2}, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		if calls >= len(replies) || task.Ticket != tickets[calls] {
			t.Fatalf("unexpected task %d", calls)
		}
		calls++
		return []byte(replies[calls-1]), nil
	})
	if err != nil || calls != 4 || direct.Answer != next.Answer {
		t.Fatal(direct, err)
	}
}

func TestResearchLimitsAndUntrustedRequests(t *testing.T) {
	root := researchWorkspace(t)
	for _, tc := range []struct {
		name   string
		plan   string
		budget int
		want   string
		calls  int
	}{
		{"empty", `{"actions":[]}`, 1000, "no_matching_blocks", 1},
		{"traversal", `{"actions":[{"tool":"read_section","query":"../../genesis.init.json"}]}`, 1000, "no_matching_blocks", 2},
		{"tiny", researchPlan, 1, "budget_too_small", 1},
		{"loop", researchPlan, 1000, "unsupported", 3},
		{"badop", `{"actions":[{"tool":"shell","query":"echo"}]}`, 100, "error", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			res, err := analysis.Research(t.Context(), root, analysis.ResearchOptions{Query: "Kto?", Budget: tc.budget}, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
				calls++
				if strings.Contains(task.Prompt, `"stage":"research-answer"`) {
					return []byte(`{"status":"insufficient","claims":[]}`), nil
				}
				return []byte(tc.plan), nil
			})
			if calls != tc.calls || (err != nil) != (tc.want == "error") || err == nil && (res.Status != "insufficient" || res.Reason != tc.want || res.Tokens > tc.budget || len(res.Sources) > 0) {
				t.Fatal(calls, res, err)
			}
		})
	}
	t.Run("cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		_, err := analysis.Research(ctx, root, analysis.ResearchOptions{Query: "Kto?"}, func(context.Context, analysis.Task) (json.RawMessage, error) {
			cancel()
			return []byte(researchPlan), nil
		})
		if err == nil {
			t.Fatal("ignored cancellation")
		}
	})
	t.Run("source_change", func(t *testing.T) {
		path := filepath.Join(root, "documents/book/sections/0001.md")
		raw := read(t, path)
		_, err := analysis.Research(t.Context(), root, analysis.ResearchOptions{Query: "Kto?", Rounds: 1}, func(context.Context, analysis.Task) (json.RawMessage, error) {
			if err := os.WriteFile(path, []byte(strings.ReplaceAll(string(raw), "Alicja", "Ela")), 0600); err != nil {
				t.Fatal(err)
			}
			return []byte(researchPlan), nil
		})
		if err == nil || !strings.Contains(err.Error(), "Markdown") {
			t.Fatal("modified evidence accepted", err)
		}
	})
}

func TestResearchRepeatedQuoteAndCorrectionLimit(t *testing.T) {
	root := researchWorkspace(t)
	const invalid = `{"status":"answered","claims":[{"text":"Kogoś spotkano.","citations":[{"source":1,"quote":"a"}]}]}`
	for _, correct := range []bool{false, true} {
		calls := 0
		result, err := analysis.Research(t.Context(), root, analysis.ResearchOptions{Query: "Kogo?", Rounds: 1}, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
			calls++
			switch calls {
			case 1:
				return []byte(researchPlan), nil
			case 2:
				return []byte(invalid), nil
			case 3:
				if !strings.Contains(task.Prompt, `"unique_excerpts":{"1"`) || !strings.Contains(task.Prompt, "validation_error") {
					t.Fatal("missing correction feedback")
				}
				if correct {
					return []byte(researchAnswer), nil
				}
				return []byte(invalid), nil
			case 4:
				return []byte(researchReview), nil
			}
			t.Fatal("too many attempts")
			return nil, nil
		})
		if correct && (err != nil || calls != 4 || result.Corrections != 1 || !result.Verified) || !correct && (err == nil || calls != 3) {
			t.Fatal(result, calls, err)
		}
	}
}

func TestResearchRejectsAllAndChecksSnapshot(t *testing.T) {
	root := researchWorkspace(t)
	for _, changed := range []bool{false, true} {
		replies := []string{researchPlan, researchAnswer, strings.Replace(researchReview, `"supported"`, `"uncertain"`, 1)}
		result, err := analysis.Research(t.Context(), root, analysis.ResearchOptions{Query: "Kto?", Rounds: 1}, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
			if len(replies) == 1 && changed {
				addText(t, root, "book", "Nowy tekst.")
			}
			s := replies[0]
			replies = replies[1:]
			return []byte(s), nil
		})
		if changed {
			if err == nil || !strings.Contains(err.Error(), "changed during research") {
				t.Fatal("expected changed snapshot", err)
			}
		} else if err != nil || result.Status != "insufficient" || result.Rejected != 2 || result.Answer != "" || len(result.Sources) != 0 {
			t.Fatal(result, err)
		}
	}
}

package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/nestai-tools/genesis/analysis"
)

func TestAutoResumeProgressBudget(t *testing.T) {
	for _, test := range []struct {
		name                                string
		limit, okAt, wantCalls, wantResumes int
	}{
		{"disabled", 0, 3, 2, 0},
		{"no progress", 1, 0, 4, 1},
		{"custom", 2, 0, 6, 2},
		{"one recovered", 1, 3, 6, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := structuredGrants(t, true)
			policy := analysis.DefaultRecovery()
			if policy.Attempts != 1 || policy.Delay != 15*time.Minute || !policy.AdaptiveWorkers {
				t.Fatal(policy)
			}
			policy.Delay = time.Millisecond
			policy.Attempts = test.limit
			opt := analysis.ProcessOptions{NextOnly: true, Recovery: &policy}
			calls := map[string]int{}
			var last analysis.Progress
			ctx := analysis.WithProgress(t.Context(), func(p analysis.Progress) { last = p })
			_, err := analysis.Process(ctx, root, opt, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
				input, e := decodeInput(task)
				if e != nil {
					return nil, e
				}
				calls[input.Document]++
				if input.Document == "book" && calls[input.Document] == test.okAt {
					return grantsModel(ctx, task)
				}
				return nil, context.DeadlineExceeded
			})
			if !errors.Is(err, analysis.ErrBlocked) || calls["second"] != test.wantCalls || last.AutoResumes != test.wantResumes || last.Phase != "blocked" || !last.ResumeAt.IsZero() {
				t.Fatal(err, calls, last)
			}
			if test.name == "one recovered" && (calls["book"] != 3 || last.Tasks[0].Reused != 1) {
				t.Fatal(calls, last)
			}
		})
	}
}

func TestAutoResumeCancel(t *testing.T) {
	root := structuredGrants(t, false)
	policy := analysis.DefaultRecovery()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var waiting bool
	ctx = analysis.WithProgress(ctx, func(p analysis.Progress) {
		if !p.ResumeAt.IsZero() {
			waiting = true
			cancel()
		}
	})
	calls := 0
	_, err := analysis.Process(ctx, root, analysis.ProcessOptions{Recovery: &policy}, func(context.Context, analysis.Task) (json.RawMessage, error) {
		calls++
		return nil, context.DeadlineExceeded
	})
	if !waiting || !errors.Is(err, context.Canceled) || calls != 2 {
		t.Fatal(err, waiting, calls)
	}
	p, e := analysis.ReadProgress(root)
	if e != nil || p.Phase != "stopped" || !p.ResumeAt.IsZero() {
		t.Fatal(p, e)
	}
}

func TestAutoResumeStructureSkipsPublished(t *testing.T) {
	root := sample(t, "First")
	addText(t, root, "second", "Other")
	policy := analysis.DefaultRecovery()
	policy.Delay = time.Millisecond
	book, other := 0, 0
	opt := analysis.ProcessOptions{Until: "structure", Recovery: &policy}
	result, err := analysis.Process(t.Context(), root, opt, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(task.Prompt, `"document":"book"`) {
			book++
			if book <= 2 {
				return nil, context.DeadlineExceeded
			}
		} else {
			other++
		}
		return onePerBlock(ctx, task)
	})
	if err != nil || result.Status != "complete" || book != 3 || other != 1 {
		t.Fatal(err, book, other)
	}
}

func TestAutoResumeSchemaFallbackAndQuote(t *testing.T) {
	root := structuredGrants(t, false)
	var calls, backup int
	fb := analysis.StageProvider{Settings: analysis.Settings{Provider: "host", Language: "pl", Model: "strong"}, Generate: func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		backup++
		if !strings.Contains(task.Prompt, "Previous attempts failed") {
			return nil, errors.New("missing diagnosis")
		}
		return proposeField("SpecialistRequirement", "Requirement", "minimum_experience", "duration", "specjalist", "Specjalista  musi\nmieć 5 lat doświadczenia."), nil
	}}
	opt := analysis.ProcessOptions{NextOnly: true, WorkflowOptions: analysis.WorkflowOptions{Settings: analysis.Settings{Provider: "host", Language: "pl", Model: "main"}}, Providers: map[string]analysis.StageProvider{"schema.discover.fallback": fb}}
	_, err := analysis.Process(t.Context(), root, opt, func(context.Context, analysis.Task) (json.RawMessage, error) {
		calls++
		return nil, context.DeadlineExceeded
	})
	if err != nil || calls != 2 || backup != 1 {
		t.Fatal(err, calls, backup)
	}
	s := schemaState(t, root)
	if len(s.Proposals) != 1 || s.Proposals[0].Model.Model != "strong" || s.Proposals[0].Proofs[0].Quote != "Specjalista musi mieć 5 lat doświadczenia." {
		t.Fatal(s.Proposals)
	}
	p, e := analysis.ReadProgress(root)
	if e != nil || p.ExtractionTotals().FallbackValidated != 1 || p.ExtractionTotals().CitationFixes != 1 {
		t.Fatal(p, e)
	}
}

package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/internal/generation"
)

func TestTaskPlanScopedLearning(t *testing.T) {
	ctx := WithTaskPlanning(t.Context(), "nano")
	plan := func(stage string, n int) Task {
		task := Task{work: workload{stage: stage, expected: n, model: "nano"}}
		p, _ := task.planned(ctx, true)
		return p
	}
	first := plan("schema-review", 1200)
	if first.AnswerTokens != 1500 || first.work.effort != "medium" {
		t.Fatal(first)
	}
	first.observe(ctx, ErrOutputLength)
	next := plan("schema-review", 1200)
	if next.AnswerTokens != 4000 || plan("discovery", 1200).AnswerTokens != 1500 {
		t.Fatal(next)
	}
	next.observe(ctx, ErrInvalidModelResponse)
	if plan("schema-review", 1200).work.effort != "high" || plan("discovery", 1200).work.effort != "medium" {
		t.Fatal("history crossed task types")
	}
	for range 3 {
		plan("schema-review", 1200).observe(ctx, nil)
	}
	if plan("schema-review", 1200).work.effort != "medium" {
		t.Fatal("promotion did not expire")
	}
	if _, split := (Task{work: workload{stage: "schema-review", expected: 9000}}).planned(ctx, true); !split {
		t.Fatal("expected planned split")
	}
	for _, input := range []Task{{work: workload{stage: "knowledge"}}, {AnswerTokens: 6500, work: workload{stage: "discovery"}}, {work: workload{stage: "discovery", model: "another"}}} {
		got, split := input.planned(ctx, true)
		if split || got.AnswerTokens != input.AnswerTokens || got.work.effort != "" {
			t.Fatal(got)
		}
	}
}

func TestIdentityLengthPreservesChoices(t *testing.T) {
	root := t.TempDir()
	r, _ := mergeFixture()
	r.Matches = []Match{{"B", "A", "A"}, {"E", "F", "F"}}
	opt := ReviewOptions{Settings: Settings{Model: "nano", Language: "pl"}, automatic: map[string]bool{}}
	ctx := WithTaskPlanning(t.Context(), "nano")
	var sizes []int
	model := func(_ context.Context, t Task) (json.RawMessage, error) {
		var in reviewPayload
		_, body, _ := strings.Cut(t.Prompt, "Input JSON\n")
		if err := json.Unmarshal([]byte(body), &in); err != nil {
			return nil, err
		}
		sizes = append(sizes, len(in.Matches))
		if len(in.Matches) > 1 {
			return nil, ErrOutputLength
		}
		m := in.Matches[0]
		return json.Marshal(map[string]any{"decisions": []Decision{{m.Incoming, m.Candidate, "high", "ok"}}})
	}
	out, err := r.generateChoices(ctx, root, opt, model)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.validateChoices(out); err != nil || !slices.Equal(sizes, []int{2, 1, 1}) || r.Decisions["B"] != "A" || r.Decisions["E"] != "F" {
		t.Fatal(err, sizes, r.Decisions)
	}
}

func TestDiscoveryLengthSplitsReviewWithEvidence(t *testing.T) {
	root := t.TempDir()
	ctx := WithTaskPlanning(t.Context(), "base")
	opt := WorkflowOptions{Settings: Settings{Provider: "host", Model: "base"}, Workers: 1}
	var sizes []int
	model := func(_ context.Context, task Task) (json.RawMessage, error) {
		if !strings.Contains(string(task.Schema), `"verdicts"`) {
			return []byte(`{"proposals":[{"subject":"a","target":"c","predicate":"p","reason":"ok","confidence":"high","evidence":["qa","qc"]},{"subject":"b","target":"c","predicate":"p","reason":"ok","confidence":"high","evidence":["qb","qc"]}]}`), nil
		}
		var in discoveryGroup
		_, body, _ := strings.Cut(task.Prompt, "Input JSON\n")
		if err := json.Unmarshal([]byte(body), &in); err != nil {
			return nil, err
		}
		sizes = append(sizes, len(in.Proposals))
		if len(in.Premises) != 3 {
			return nil, errors.New("lost source context")
		}
		if len(in.Proposals) > 1 {
			return nil, ErrOutputLength
		}
		return []byte(fmt.Sprintf(`{"verdicts":[{"id":"%s","reason":"ok","decision":"accept"}]}`, in.Proposals[0].ID)), nil
	}
	for range 2 {
		r := DiscoveryReport{Snapshot: strings.Repeat("a", 64)}
		_, err := runDiscovery(ctx, root, &r, []discoveryGroup{repairGroup()}, opt, model)
		if err != nil || len(r.Proposals) != 2 || r.Proposals[0].verdict() != "accept" || r.Proposals[1].verdict() != "accept" || !slices.Equal(sizes, []int{2, 1, 1}) {
			t.Fatal(err, sizes, r.Proposals)
		}
	}
}

func TestTaskPlanLengthAndCache(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err := dir.MkdirAll(".genesis/analysis", 0700); err != nil {
		t.Fatal(err)
	}
	ctx := WithTaskPlanning(t.Context(), "nano")
	var levels []string
	model := func(_ context.Context, t Task) (json.RawMessage, error) {
		levels = append(levels, fmt.Sprintf("%s:%d", t.work.effort, t.AnswerTokens))
		if len(levels) == 1 {
			return nil, ErrOutputLength
		}
		return []byte(`{"valid":true}`), nil
	}
	runner := batchRunner{dir, model}
	task := Task{Ticket: strings.Repeat("a", 64), work: workload{stage: "identity.merge", expected: 1100}}
	accept := func([]byte) error { return nil }
	if _, err := runner.run(ctx, task, false, accept); err != nil {
		t.Fatal(err)
	}
	task.work.expected = 10000
	if hit, err := runner.run(ctx, task, true, accept); err != nil || !hit || !slices.Equal(levels, []string{"high:1500", "extreme:10000"}) {
		t.Fatal(err, levels)
	}
	task.Ticket = strings.Repeat("c", 64)
	if _, err := runner.run(ctx, task, true, accept); !errors.Is(err, errSplit) || len(levels) != 2 {
		t.Fatal(err, levels)
	}
	task.Ticket = strings.Repeat("d", 64)
	task.work.expected = 1000
	runner.generate = func(context.Context, Task) (json.RawMessage, error) { return nil, generation.Context }
	if _, err := runner.run(ctx, task, true, accept); !errors.Is(err, errSplit) {
		t.Fatal(err)
	}
}

func TestIdentityRepairsOnlyBadDecision(t *testing.T) {
	root := t.TempDir()
	r, _ := mergeFixture()
	r.Matches = []Match{{"B", "A", "A"}, {"E", "F", "F"}}
	opt := ReviewOptions{Settings: Settings{Model: "nano", Language: "pl"}, automatic: map[string]bool{}}
	ctx := WithTaskPlanning(t.Context(), "nano")
	var requested []string
	model := func(_ context.Context, t Task) (json.RawMessage, error) {
		var input reviewPayload
		_, body, _ := strings.Cut(t.Prompt, "Input JSON\n")
		if err := json.Unmarshal([]byte(body), &input); err != nil {
			return nil, err
		}
		var choices []Decision
		for _, m := range input.Matches {
			name := input.Profiles[m.Incoming].Label
			requested = append(requested, name)
			confidence := "high"
			if len(requested) == 2 {
				confidence = "low"
			}
			choices = append(choices, Decision{m.Incoming, m.Candidate, confidence, "test"})
		}
		return json.Marshal(map[string]any{"decisions": choices})
	}
	out, err := r.generateChoices(ctx, root, opt, model)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.validateChoices(out); err != nil || !slices.Equal(requested, []string{"B", "E", "E"}) {
		t.Fatal(err, requested)
	}
}

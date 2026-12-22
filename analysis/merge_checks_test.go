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
	"time"
)

// B → A and E → X are safe. C → B and F → E need independent checks.
// D → A is valid only if C does not merge into A, because D relates to C.
func mergeFixture() (Review, *mergeGraph) {
	keys := []string{"B", "C", "D", "E", "F"}
	grouped := map[string][]Match{
		"B": {{"B", "A", "a"}},
		"C": {{"C", "B", "a"}, {"C", "A", "a"}},
		"D": {{"D", "A", "a"}, {"D", "Z", "a"}},
		"E": {{"E", "X", "x"}},
		"F": {{"F", "E", "x"}, {"F", "X", "x"}},
	}
	r := Review{Task: &Task{Ticket: "original"}}
	r.Profiles = map[string]*identityProfile{}
	for _, id := range []string{"A", "B", "C", "D", "E", "F", "X", "Z"} {
		r.Profiles[id] = &identityProfile{Artifact: artifact{ID: id, Label: id, Type: "person"}}
	}
	var choices []Decision
	for _, id := range keys {
		choices = append(choices, Decision{id, grouped[id][0].Candidate, "high", "initial"})
	}
	slices.Reverse(choices)
	g := newMergeGraph(keys, grouped, choices, []relation{{Subject: "D", Target: "C"}, {Subject: "C", Target: "D"}})
	return r, g
}

func runFixtureChecks(t *testing.T, root string, n int, gen Generate) ([]Decision, TaskProgress, int, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := os.MkdirAll(root+"/.genesis/analysis", 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	r, g := mergeFixture()
	peak := 0
	tracker := startProgress(WithProgress(ctx, func(p Progress) {
		task := p.Tasks[0]
		peak = max(peak, len(task.Active))
		if v := task.Review; v.Waiting < 0 || v.Resolved > v.Candidates || v.Resolved+v.Waiting > v.Candidates {
			t.Errorf("inconsistent progress %+v", v)
		}
	}), root, false)
	tracker.stage([]Step{{Action: "knowledge.review", ID: "test"}})
	ctx = tracker.task(ctx, 0)
	reportTask(ctx, func(p *TaskProgress) {
		p.Cells = "d"
		p.Total = 1
		p.Done = 1
		p.Review = ReviewProgress{Candidates: 5, Reviewed: 5, Merges: 5}
	})
	out, err := r.runMergeChecks(ctx, batchRunner{dir, limitCalls(gen, n)}, ReviewOptions{workers: n}, g)
	return out, tracker.snapshot.Tasks[0], peak, err
}

func fixtureCheck(task Task) (string, error) {
	_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
	var part reviewPayload
	if err := json.Unmarshal([]byte(raw), &part); err != nil {
		return "", err
	}
	id := part.Profiles[part.Matches[0].Incoming].Label
	allowed := map[string]string{"C": "C, A", "D": "D, Z", "F": "F, X"}
	_, tail, ok := strings.Cut(task.Prompt, "eligible targets are ")
	names, _, _ := strings.Cut(tail, ".\n")
	var labels []string
	for _, ref := range strings.Split(names, ", ") {
		labels = append(labels, part.Profiles[ref].Label)
	}
	if !ok || allowed[id] == "" || strings.Join(labels, ", ") != allowed[id] {
		return "", fmt.Errorf("wrong constraints for %s", id)
	}
	return id, nil
}

func answerMerge(id, target string) (json.RawMessage, error) {
	return json.Marshal(map[string]any{"decisions": []Decision{{id, target, "high", "checked"}}})
}

func TestIndependentMergeChecks(t *testing.T) {
	fStarted, dStarted := make(chan struct{}), make(chan struct{})
	provider := func(parallel bool) Generate {
		return func(ctx context.Context, task Task) (json.RawMessage, error) {
			id, err := fixtureCheck(task)
			if err != nil {
				return nil, err
			}
			if parallel {
				switch id {
				case "C":
					select {
					case <-fStarted:
					case <-ctx.Done():
						return nil, ctx.Err()
					}
				case "F":
					close(fStarted)
					// A barrier across unrelated branches would deadlock here.
					select {
					case <-dStarted:
					case <-ctx.Done():
						return nil, ctx.Err()
					}
				case "D":
					close(dStarted)
				}
			}
			return answerMerge(id, map[string]string{"C": "A", "D": "Z", "F": "F"}[id])
		}
	}
	serial, _, _, err := runFixtureChecks(t, t.TempDir(), 1, provider(false))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	got, task, peak, err := runFixtureChecks(t, root, 2, provider(true))
	if err != nil || !slices.Equal(serial, got) || peak != 2 || task.Cells != "dddd" || task.Retries != 0 {
		t.Fatal(got, task, peak, err)
	}
	for i, target := range []string{"A", "A", "Z", "X", "F"} {
		if got[i].Target != target {
			t.Fatal(got)
		}
	}
	v := task.Review
	if v.Rechecks != 3 || v.Resolved != 5 || v.Waiting != 0 || v.Confirmed != 1 || v.Separate != 1 || v.Redirected != 1 || v.Merges != 4 {
		t.Fatal(v)
	}
	cached, p, _, err := runFixtureChecks(t, root, 1, func(context.Context, Task) (json.RawMessage, error) { return nil, fmt.Errorf("unexpected call") })
	if err != nil || !slices.Equal(got, cached) || p.Reused != 3 || p.Cells != "dccc" || p.Review.Resolved != 5 {
		t.Fatal(p, err)
	}
}

func TestBlockedMergeDoesNotReleaseDependents(t *testing.T) {
	root := t.TempDir()
	decisions, p, _, err := runFixtureChecks(t, root, 2, func(_ context.Context, task Task) (json.RawMessage, error) {
		id, err := fixtureCheck(task)
		if err != nil {
			return nil, err
		}
		if id == "C" {
			return answerMerge("C", "B")
		}
		if id != "F" {
			return nil, fmt.Errorf("ran dependent %s", id)
		}
		return answerMerge("F", "X")
	})
	if !errors.Is(err, ErrBlocked) || decisions != nil || p.Retries != 1 || len(p.Blocked) != 1 || p.Review.Waiting != 1 || p.Review.Resolved != 3 || p.Review.Confirmed != 1 {
		t.Fatal(p, err)
	}
	// The separate decision for C now permits D → A without another call.
	got, p, _, err := runFixtureChecks(t, root, 3, func(_ context.Context, task Task) (json.RawMessage, error) {
		id, err := fixtureCheck(task)
		if err != nil || id != "C" {
			return nil, fmt.Errorf("unexpected resume %s %v", id, err)
		}
		return answerMerge("C", "C")
	})
	if err != nil || len(got) != 5 || got[2].Target != "A" || p.Reused != 1 || p.Review.Waiting != 0 || p.Review.Resolved != 5 {
		t.Fatal(got, p, err)
	}
}

func TestFirstPassOnlyOffersCompatibleTargets(t *testing.T) {
	r, _ := mergeFixture()
	r.Profiles["A"].Artifact.Type = "work"
	r.Profiles["X"].Artifact.Type = "WORK"
	r.Profiles["Z"].Artifact.Type = "place"
	r.Matches = []Match{
		{"B", "A", "b"}, {"B", "C", "b"}, {"B", "Z", "b"},
		{"D", "A", "d"}, {"D", "Z", "d"}, {"X", "A", "x"},
	}
	settings := Settings{Language: "pl"}
	old, err := r.task(settings, "parent")
	if err != nil {
		t.Fatal(err)
	}
	task, prior, err := r.typedTask(old, settings)
	if err != nil || task.Ticket == old.Ticket || !slices.Equal(prior, []string{old.Ticket}) {
		t.Fatal(prior, err)
	}
	_, body, _ := strings.Cut(task.Prompt, "Input JSON\n")
	var prompt DecisionLog
	if err := json.Unmarshal([]byte(body), &prompt); err != nil {
		t.Fatal(err)
	}
	if len(prompt.Matches) != 3 || prompt.Matches[0] != r.Matches[1] ||
		prompt.Matches[1].Incoming != "D" || prompt.Matches[1].Candidate != "D" ||
		prompt.Matches[2] != r.Matches[5] || prompt.Profiles["Z"] != nil ||
		len(r.Matches) != 6 || r.Matches[3].Candidate != "A" {
		t.Fatal(prompt.Matches, r.Matches)
	}
	same, priorAgain, err := prompt.typedTask(task, settings)
	if err != nil || same != task || len(priorAgain) > 0 {
		t.Fatal("already filtered", err)
	}
	// A previously validated answer remains usable. Its ticket and the full
	// audit input must not change when the worker limit or filter changes.
	root := t.TempDir()
	if err := os.MkdirAll(root+"/.genesis/analysis", 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"decisions": []Decision{
		{"B", "C", "high", "match"}, {"D", "D", "medium", "different types"}, {"X", "A", "high", "match"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/.genesis/analysis/"+old.Ticket+".json", raw, 0600); err != nil {
		t.Fatal(err)
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	reused, err := (batchRunner{dir, nil}).runWithPrior(t.Context(), *task, prior, false, func(data []byte) error {
		_, err := r.validateChoices(data)
		return err
	})
	if err != nil || !reused || r.Decisions["D"] != "D" {
		t.Fatal(reused, err)
	}
	// New batches omit D. The two remaining choices still come from the
	// old full batch, and D is explicitly marked as a local decision.
	r.Task = old
	opt := ReviewOptions{Settings: settings, automatic: map[string]bool{}}
	got, err := r.generateChoices(t.Context(), root, opt, func(context.Context, Task) (json.RawMessage, error) {
		return nil, fmt.Errorf("unexpected call after upgrade")
	})
	if err != nil {
		t.Fatal(err)
	}
	cs, err := r.validateChoices(got)
	if err != nil || len(cs) != 3 || len(opt.automatic) != 1 || !opt.automatic["D"] || r.Decisions["B"] != "C" || r.Decisions["X"] != "A" {
		t.Fatal(cs, opt.automatic, err)
	}
}

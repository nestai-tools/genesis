package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

func TestIdentityContextWithinBlock(t *testing.T) {
	const text = "Siedziba\nTelefon A\nZespół\nTelefon B"
	src := &source{fragments: []workspace.SourceFragment{{Text: text}}}
	st := structure{Blocks: blocksFor(src.fragments), Sections: []section{{
		First: 1, Last: 1, Title: "Kontakt", Layout: []layoutItem{
			{1, "group", "Siedziba", 0}, {1, "field", "Telefon", 1},
			{1, "group", "Zespół", 0}, {1, "field", "Telefon", 1},
		},
	}}}
	check := func(quote, want string) {
		t.Helper()
		start := strings.Index(text, quote)
		section, group := src.identityContext(st, evidence{Fragment: 1, Start: start, End: start + len(quote)})
		if section != "Kontakt" || group != want {
			t.Errorf("%q got %q / %q, want %q", quote, section, group, want)
		}
	}
	check("Telefon A", "Siedziba")
	check("Telefon B", "Zespół")
	check("Telefon A\nZespół", "")
	// With one field and two possible addresses the section is still known.
	st.Sections[0].Layout = st.Sections[0].Layout[:2]
	check("Telefon B", "")
}

func TestIdentityReviewRulesAndReuse(t *testing.T) {
	root := t.TempDir()
	r, _ := mergeFixture()
	// X has a different type, and D and Z are endpoints of a relation.
	// B merges with A. This leaves C with no eligible target.
	r.Matches = []Match{
		{"X", "A", "A"}, {"B", "A", "A"}, {"C", "B", "B"},
		{"D", "Z", "Z"}, {"E", "F", "F"},
	}
	r.Profiles["X"].Artifact.Type = "place"
	r.relations = []relation{{Subject: "D", Target: "Z"}}
	src := evidence{ID: "private-evidence-id", SourceSHA: "private-checksum", DocumentID: "form",
		Revision: 1, Fragment: 1, End: 7, Quote: "Telefon", Section: "Dane", Group: "Zespół"}
	for _, p := range r.Profiles {
		p.Excerpts = []evidence{src}
	}
	settings := Settings{Model: "one", Language: "pl"}
	run := func(want ...string) {
		t.Helper()
		opt := ReviewOptions{Settings: settings, automatic: map[string]bool{}}
		var groups [][]string
		raw, err := r.generateChoices(t.Context(), root, opt, func(_ context.Context, task Task) (json.RawMessage, error) {
			_, body, ok := strings.Cut(task.Prompt, "Input JSON\n")
			var input reviewPayload
			if !ok || json.Unmarshal([]byte(body), &input) != nil || strings.Contains(body, "private-") {
				return nil, fmt.Errorf("unexpected review payload")
			}
			var group []string
			var decisions []Decision
			for _, m := range input.Matches {
				from := input.Profiles[m.Incoming]
				if m.Incoming == from.Label || len(from.Refs) != 1 || input.Sources[input.Excerpts[from.Refs[0]].Source].Section != "Dane" {
					return nil, fmt.Errorf("missing reference or invalid short ID")
				}
				group = append(group, from.Label)
				decisions = append(decisions, Decision{m.Incoming, m.Candidate, "high", "checked"})
			}
			if len(groups) == 0 && r.Task.Ticket == "original" && len(input.Excerpts) != 1 {
				return nil, fmt.Errorf("shared excerpt was repeated")
			}
			groups = append(groups, group)
			return json.Marshal(map[string]any{"decisions": decisions})
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(groups) > 1 || !slices.Equal(slices.Concat(groups...), want) {
			t.Fatalf("provider saw %v, want %v", groups, want)
		}
		choices, err := r.validateChoices(raw)
		if err != nil || len(choices) != 5 || !maps.Equal(r.Decisions, map[string]string{"X": "X", "B": "A", "C": "C", "D": "D", "E": "F"}) ||
			!maps.Equal(opt.automatic, map[string]bool{"X": true, "C": true, "D": true}) {
			t.Fatal(choices, opt.automatic, err)
		}
	}
	run("B", "C", "E")
	r.Change, r.Task.Ticket = "unrelated-change", "different-snapshot"
	run()
	r.Profiles["C"].Excerpts[0].Group = "Siedziba"
	run("C")
	r.Profiles["F"].Excerpts[0].SourceSHA = "different"
	run("E")
	r.relations = append(r.relations, relation{Subject: "E", Target: "D"})
	run("E")
	r.Matches = append(r.Matches, Match{"E", "X", "F"})
	run("E")
	settings.Model = "two"
	run("B", "C", "E")
}

func TestIdentityReviewUsesGraphContextAndRechecksChangedNeighbors(t *testing.T) {
	root := t.TempDir()
	r, _ := mergeFixture()
	r.Matches = []Match{{"B", "A", "A"}}
	sig := &indexes.Signals{
		Labels: map[string]string{"x": "Innostart"}, Types: map[string]string{"x": "Program"},
		Neighbors: map[string][]string{"B": {"x", "x"}},
	}
	ctx := context.WithValue(t.Context(), indexContextKey{}, sig)
	opt := ReviewOptions{Settings: Settings{Model: "test", Language: "pl"}}
	run := func(wantCalls int) {
		t.Helper()
		calls := 0
		raw, err := r.generateChoices(ctx, root, opt, func(_ context.Context, task Task) (json.RawMessage, error) {
			calls++
			_, body, _ := strings.Cut(task.Prompt, "Input JSON\n")
			var input reviewPayload
			if err := json.Unmarshal([]byte(body), &input); err != nil {
				return nil, err
			}
			if len(input.Matches) != 1 || len(input.Profiles) != 2 {
				return nil, fmt.Errorf("graph context changed the eligible matches")
			}
			m := input.Matches[0]
			if got := input.Profiles[m.Incoming].Neighbors; !slices.Equal(got, []string{"Program / " + sig.Labels["x"]}) {
				return nil, fmt.Errorf("unexpected graph context %v", got)
			}
			return json.Marshal(map[string]any{"decisions": []Decision{{m.Incoming, m.Candidate, "high", "checked"}}})
		})
		if err != nil || calls != wantCalls {
			t.Fatalf("provider calls %d, want %d, error %v", calls, wantCalls, err)
		}
		if _, err := r.validateChoices(raw); err != nil || r.Decisions["B"] != "A" {
			t.Fatal(string(raw), err)
		}
	}
	run(1)
	run(0)
	sig.Labels["x"] = "Inny program"
	run(1)
}

func TestCompactReviewRejectsInvalidChoices(t *testing.T) {
	r, _ := mergeFixture()
	r.Matches = []Match{{"B", "A", "a"}, {"D", "Z", "z"}}
	policy, err := newReviewPolicy(Settings{})
	if err != nil {
		t.Fatal(err)
	}
	req, err := policy.request(r.DecisionLog, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 1 → 3 and 2 → 4 are the two allowed merges.
	for _, c := range []Decision{
		{"1", "4", "high", "borrowed"}, {"1", "999", "high", "unknown"},
		{"1", "A", "high", "mixed"}, {"1", "3", "low", "uncertain"},
		{"B", "A", "high", "mixed across decisions"},
		{"2", "4", "high", "duplicate"}, {"1", "3", "high", " "},
	} {
		raw, _ := json.Marshal(map[string]any{"decisions": []Decision{c, {"2", "4", "high", "checked"}}})
		if _, err := req.choices(r.DecisionLog, raw); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
}

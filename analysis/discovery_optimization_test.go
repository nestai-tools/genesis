package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestDiscoveryPackingLargerWindows(t *testing.T) {
	a, b := smallComparisons()
	for i := range 5 {
		a.Premises = append(a.Premises, Fact{Kind: "relation", Subject: "a", Target: "x", Predicate: fmt.Sprint(i), Source: a.Premises[0].Source})
	}
	var groups []discoveryGroup
	pack := discoveryPacker{yield: func(g discoveryGroup) { groups = append(groups, g) }}
	pack.push(a)
	pack.push(b)
	pack.flush()
	if len(groups) != 1 || groups[0].comparisons() != 2 || len(groups[0].Comparisons[0].Premises) != 7 {
		t.Fatal("lost comparisons or did not pack a short window with more than four premises")
	}
	if !canInfer(a.Via, a.Premises[:1], a.Premises[1:2]) {
		t.Fatal("skipped a valid comparison")
	}
	groups = nil
	a.Premises[0].Source.Group = strings.Repeat("x", 24000)
	pack.push(a)
	pack.push(b)
	pack.flush()
	if len(groups) != 2 {
		t.Fatal("long source context exceeded the group budget")
	}
	if canInfer(a.Via, a.Premises[:1], a.Premises[:1]) {
		t.Fatal("accepted the same source twice")
	}
	same := a.Premises[1]
	same.Subject = a.Premises[0].Subject
	if canInfer(a.Via, a.Premises[:1], []Fact{same}) {
		t.Fatal("no distinct endpoints")
	}
}

func TestDiscoveryProviderReferences(t *testing.T) {
	g := repairGroup()
	// Use different opaque IDs for the bridge, outer nodes, sources and conclusion.
	ids := []string{"00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002", "00000000-0000-4000-8000-000000000003", "00000000-0000-4000-8000-000000000004"}
	g.Via = ids[3]
	g.Labels = map[string]string{g.Via: "System"}
	for i := range g.Premises {
		f := &g.Premises[i]
		g.Labels[ids[i]] = f.Subject
		f.Subject, f.Target = ids[i], g.Via
		f.Source.ID = fmt.Sprintf("10000000-0000-4000-8000-%012d", i)
		f.Source.Quote = "cytat " + fmt.Sprint(i)
		f.Source.evidence.Section = "Kontakt"
		f.Source.Group = "Siedziba"
	}
	g.Premises[1].Source = g.Premises[0].Source
	g.Findings = []discoveryFinding{{Document: "one", Finding: Finding{Kind: "relation", Artifact: ids[1], Target: ids[0]}}}
	g.Existing = []Fact{{Kind: "relation", Subject: ids[1], Target: ids[0]}}
	full, _ := json.Marshal(g)
	if !strings.Contains(string(full), ids[0]) || !strings.Contains(string(full), "Siedziba") {
		t.Fatal("missing UUID or context for the ticketed agent")
	}
	raw := string(g.providerInput())
	if strings.Contains(raw, "-0000-4000-") || strings.Count(raw, "cytat 0") != 1 || !strings.Contains(raw, "Siedziba") || !strings.Contains(raw, "Kontakt") {
		t.Fatal(raw)
	}
	var in struct {
		Via                string
		Premises, Existing []Fact
		Crosscheck         []Finding
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	a, b, c := in.Premises[0], in.Premises[1], in.Premises[2]
	if a.Target != in.Via || b.Source.ID != a.Source.ID || in.Existing[0].Subject != b.Subject || in.Crosscheck[0].Target != a.Subject {
		t.Fatal("inconsistent IDs")
	}
	proposal := PremiseRelation{Subject: a.Subject, Predicate: "p", Target: c.Subject, Evidence: []string{a.Source.ID, c.Source.ID}, Reason: "cytat 0", Confidence: "high"}
	submit := func(p PremiseRelation) error {
		reply, _ := json.Marshal(map[string]any{"proposals": []PremiseRelation{p}})
		return g.propose("snapshot", reply)
	}
	foreign := proposal
	foreign.Subject = ids[0]
	if submit(foreign) == nil {
		t.Fatal("accepted an ID outside the local namespace")
	}
	if err := submit(proposal); err != nil {
		t.Fatal(err)
	}
	p := g.Proposals[0]
	if p.Subject != ids[0] || p.Target != ids[2] || p.Evidence[0] != g.Premises[0].Source.ID {
		t.Fatal("lost original IDs")
	}
	g.Proposals = nil
	again, _ := json.Marshal(g)
	if string(full) != string(again) {
		t.Fatal("mutated audit data")
	}
}

func TestDiscoveryComparisonReuse(t *testing.T) {
	root := t.TempDir()
	opt := WorkflowOptions{Settings: Settings{Provider: "host", Model: "first"}, Workers: 1}
	a, b := smallComparisons()
	// A yields a proposal, B yields none. Both must survive repacking.
	var calls []string
	gen := func(_ context.Context, task Task) (json.RawMessage, error) {
		_, body, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var input struct {
			Proposals   []Inference
			Comparisons []comparisonWindow
			Premises    []Fact
		}
		if err := json.Unmarshal([]byte(body), &input); err != nil {
			return nil, err
		}
		switch {
		case len(input.Proposals) > 0:
			calls = append(calls, "review")
			return []byte(fmt.Sprintf(`{"verdicts":[{"id":%q,"decision":"accept","reason":"ok"}]}`, input.Proposals[0].ID)), nil
		case len(input.Comparisons) > 0:
			calls = append(calls, "a+b")
			return []byte(`{"comparisons":[` + packAnswer(1, "a") + `,{"id":2,"answer":{"proposals":[]}}]}`), nil
		case input.Premises[0].Subject == "a":
			calls = append(calls, "a")
			return []byte(oneAnswer("a")), nil
		default:
			calls = append(calls, "b")
			return []byte(`{"proposals":[]}`), nil
		}
	}
	run := func(snapshot string, groups []discoveryGroup, want ...string) string {
		t.Helper()
		calls = nil
		r := DiscoveryReport{Snapshot: snapshot, Groups: len(groups)}
		_, err := runDiscovery(t.Context(), root, &r, groups, opt, gen)
		if err != nil || !slices.Equal(calls, want) || len(r.Proposals) != 1 || r.Proposals[0].verdict() != "accept" || r.Proposals[0].ID != r.Proposals[0].id(snapshot) {
			t.Fatalf("got %v, want %v, report %+v, error %v", calls, want, r, err)
		}
		return r.Proposals[0].ID
	}
	pair := func() []discoveryGroup { return []discoveryGroup{packComparisons([]discoveryGroup{a, b})} }
	original := run("one", pair(), "a+b", "review")
	if original == run("two", pair()) {
		t.Fatal("reused a snapshot-specific inference ID")
	}
	run("three", []discoveryGroup{b, a}, "review")
	b.Premises[0].Source.Group = "new field group"
	run("four", pair(), "b", "review")
	a.Premises[0].Source.SourceSHA = "new version"
	run("five", pair(), "a", "review")
	a.Context = []string{"other context"}
	run("six", pair(), "a", "review")
	b.Findings = []discoveryFinding{{Finding: Finding{Artifact: "b", Kind: "ambiguous", Note: "check again"}}}
	run("seven", pair(), "b", "review")
	opt.Model = "second"
	run("eight", pair(), "a+b", "review")
}

func TestDiscoverySplitAroundReusedComparison(t *testing.T) {
	root := t.TempDir()
	opt := WorkflowOptions{Settings: Settings{Provider: "host", Model: "test"}, Workers: 1}
	a, b := smallComparisons()
	d, _ := smallComparisons()
	d.Premises[0].Subject, d.Premises[0].Source.ID = "d", "qd"
	d.Labels["d"] = "d"
	delete(d.Labels, "a")
	var calls, order []string
	generate := func(_ context.Context, task Task) (json.RawMessage, error) {
		_, body, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var input struct {
			Proposals   []Inference
			Comparisons []comparisonWindow
			Premises    []Fact
		}
		if err := json.Unmarshal([]byte(body), &input); err != nil {
			return nil, err
		}
		if len(input.Proposals) > 0 {
			order = nil
			var verdicts []map[string]string
			for _, p := range input.Proposals {
				order = append(order, p.Subject)
				verdicts = append(verdicts, map[string]string{"id": p.ID, "decision": "accept", "reason": "ok"})
			}
			return json.Marshal(map[string]any{"verdicts": verdicts})
		}
		if len(input.Comparisons) > 0 {
			if len(input.Comparisons) != 2 || strings.Contains(body, `"qb"`) {
				return nil, fmt.Errorf("already validated B was resubmitted")
			}
			return []byte(`{"comparisons":[]}`), nil // force split into two individual calls
		}
		id := input.Premises[0].Subject
		calls = append(calls, id)
		return []byte(oneAnswer(id)), nil
	}
	run := func(g discoveryGroup) {
		t.Helper()
		report := DiscoveryReport{Snapshot: "graph", Groups: 1}
		if _, err := runDiscovery(t.Context(), root, &report, []discoveryGroup{g}, opt, generate); err != nil {
			t.Fatal(err)
		}
	}
	run(b)
	run(packComparisons([]discoveryGroup{a, b, d}))
	if !slices.Equal(calls, []string{"b", "a", "d"}) || !slices.Equal(order, []string{"a", "b", "d"}) {
		t.Fatal(calls, order)
	}
}

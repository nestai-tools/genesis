package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestStructuralLayoutRanking(t *testing.T) {
	b, _ := domainBundle([]string{"grants"})
	v := structuralView(b, "ApplicationField", "FormSection", "FormSection")
	q := v.Rows["a"][0].Source
	for _, test := range []struct{ section, group, want string }{
		{"", "", "b"}, {"c", "", "c"}, {"b", "Form › Data › c", "c"},
	} {
		q.Section, q.Group = test.section, test.group
		h := v.structuralInput(b).groups[0].Cases[0]
		if h.Child.ID != "a" || h.Child.Evidence.Group != q.Group || len(h.Parents) != 2 || h.Parents[0].ID != test.want {
			t.Fatal(test, h)
		}
	}
}

func TestStructuralPacking(t *testing.T) {
	b, _ := domainBundle([]string{"grants"})
	v := structuralView(b, "ApplicationField", "ApplicationField", "GrantApplication")
	g := v.structuralInput(b).groups[0]
	h := g.Cases[0]
	cost := h.windowCost()
	h.Child.Evidence.Group = "Nested group"
	h.Parents[0].Evidence.Group = "Parent group"
	if h.windowCost() != cost || h.Parents[0].Evidence.Group != "Parent group" {
		t.Fatal("layout hints must not displace source text or mutate candidates")
	}
	h.Parents[0].Evidence.Group = ""
	g.Blocks[0].page = 2
	g.Blocks[0].Text = "Label #1"
	const id = "00000000-0000-4000-8000-000000000001"
	for i := range g.Cases {
		parent := &g.Cases[i].Parents[0]
		parent.ID, parent.Evidence.Quote = id, id
	}
	one, two := g, g
	one.Cases, two.Cases = g.Cases[:1], g.Cases[1:]
	packs := structuralPacks([]structuralGroup{one, two, one, two}, structuralStage, true)
	if len(packs) != 2 || len(packs[0]) != 3 || len(packs[0].pages()) != 1 {
		t.Fatal("wrong window or page count")
	}
	refs := newLocalRefs()
	req := refs.structuralRequest(packs[0][:2], structuralStage)
	if len(req.Nodes) != 1 || req.Nodes[0].Evidence.Quote != id || len(req.Blocks) != 1 || req.Blocks[0].Text != "Label #1" || req.Pages[1] != 2 {
		t.Fatal("missing or duplicated source", req)
	}
	for _, c := range req.Cases {
		parent := c.Parents[0]
		if parent.Node != 1 || parent.ID == id || refs.decode(parent.ID) != id || parent.ID != req.Nodes[0].ID {
			t.Fatal("incorrect parent reference", parent)
		}
	}
	two.Cases[0].Parents[0].Evidence.ID = "other"
	if len(refs.structuralRequest(packs[0][:2], structuralStage).Nodes) != 2 {
		t.Fatal("lost distinct parent evidence")
	}
	if len(structuralPacks([]structuralGroup{one, two}, structuralStage, false)) != 2 {
		t.Fatal("changed the ticketed agent protocol")
	}
	large := two
	large.Findings = []StructuralFinding{{StructuralProposal: StructuralProposal{Reason: strings.Repeat("x", structuralPackLimit)}}}
	if len(structuralPacks([]structuralGroup{one, large}, structuralStage+"-review", true)) != 2 {
		t.Fatal("review exceeded the joining budget")
	}
	for _, change := range []func(*structuralGroup){
		func(g *structuralGroup) { g.Document = "other" },
		func(g *structuralGroup) { g.Revision++ },
		func(g *structuralGroup) { g.Cases = slices.Repeat(g.Cases, 8) },
		func(g *structuralGroup) { g.Blocks = []passage{{Block: 2, Text: strings.Repeat("x", 64000)}} },
	} {
		different := two
		change(&different)
		if len(structuralPacks([]structuralGroup{one, different}, structuralStage, true)) != 2 {
			t.Fatal("combined incompatible groups")
		}
	}
}

func TestStructuralPackedValidation(t *testing.T) {
	b, _ := domainBundle([]string{"grants"})
	v := structuralView(b, "ApplicationField", "ApplicationField", "GrantApplication", "GrantApplication")
	in := v.structuralInput(b)
	g := in.groups[0]
	pack := structuralPack{g, g}
	pack[0].Cases, pack[1].Cases = g.Cases[:1], g.Cases[1:]
	pack[0].Cases[0].Parents = pack[0].Cases[0].Parents[:1]
	pack[1].Cases[0].Parents = pack[1].Cases[0].Parents[1:]
	pack[1].Blocks = []passage{{Block: 2, Text: "B"}}
	pack[1].Outline = nil
	first := structuralDecision("a", "c").StructuralProposal
	second := structuralDecision("b", "d").StructuralProposal
	first.Containers, second.Containers = []StructuralContainer{}, []StructuralContainer{}
	batch := in.localBatch(t.Context(), pack, structuralStage, "policy", "")
	submit := func(p StructuralProposal) error {
		raw, _ := json.Marshal(map[string]any{"proposals": []StructuralProposal{first, p}})
		return batch.apply(raw)
	}
	for _, parent := range []string{"#999", "c"} {
		bad := second
		bad.Parent = parent
		if submit(bad) == nil || len(pack[0].Findings) > 0 {
			t.Fatal("accepted unknown or foreign candidate", parent)
		}
	}
	bad := second
	bad.Containers = []StructuralContainer{{"FormSection", "Data", 1, "Data."}}
	if err := submit(bad); err == nil || !strings.Contains(err.Error(), "outside supplied blocks") || len(pack[0].Findings) > 0 {
		t.Fatal("borrowed a block from another window", err)
	}
	left, right := batch.split()
	proposals := []StructuralProposal{first, second}
	for i, part := range []workflowBatch{left, right} {
		raw, _ := json.Marshal(map[string]any{"proposals": proposals[i : i+1]})
		if err := part.apply(raw); err != nil || len(pack[i].Findings) != 1 {
			t.Fatal("lost result after splitting", i, err)
		}
	}
	review := in.localBatch(t.Context(), pack, structuralStage+"-review", "policy", "")
	findings := review.input.(structuralRequest).Findings
	votes := []structuralVerdict{{findings[0].ID, "accept", "ok"}, {findings[0].ID, "accept", "ok"}}
	raw, _ := json.Marshal(map[string]any{"verdicts": votes})
	if review.apply(raw) == nil || len(pack[0].Findings[0].History) != 0 {
		t.Fatal("accepted duplicate reviews")
	}
	votes[1].ID = findings[1].ID
	raw, _ = json.Marshal(map[string]any{"verdicts": votes})
	if err := review.apply(raw); err != nil || !accepted(pack[1].Findings[0].History) {
		t.Fatal("invalid review after splitting", err)
	}
}

func TestStructuralLocalReuse(t *testing.T) {
	b, _ := domainBundle([]string{"grants"})
	v := structuralView(b, "ApplicationField", "ApplicationField", "GrantApplication")
	root := t.TempDir()
	opt := WorkflowOptions{Settings: Settings{Provider: "host", Model: "fixture", Language: "pl"}, Workers: 1}
	var calls []string
	gen := func(_ context.Context, task Task) (json.RawMessage, error) {
		_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var data structuralRequest
		if err := json.Unmarshal([]byte(raw), &data); err != nil {
			return nil, err
		}
		switch data.Stage {
		case structuralStage:
			var paths []StructuralProposal
			for _, c := range data.Cases {
				calls = append(calls, "propose "+c.Child.ID)
				paths = append(paths, StructuralProposal{c.Child.ID, c.Parents[0].ID, []StructuralContainer{}, "high", "source"})
			}
			return json.Marshal(map[string]any{"proposals": paths})
		case structuralStage + "-review":
			var votes []structuralVerdict
			for _, f := range data.Findings {
				calls = append(calls, "review "+f.Subject)
				votes = append(votes, structuralVerdict{f.ID, "accept", "verified"})
			}
			return json.Marshal(map[string]any{"verdicts": votes})
		case globalStructureStage:
			calls = append(calls, "global")
			return json.RawMessage(`{"summary":"ok","changes":[]}`), nil
		}
		return nil, fmt.Errorf("unexpected stage %q", data.Stage)
	}
	run := func(snapshot string, want ...string) {
		t.Helper()
		calls = nil
		result, _, err := v.structuralInput(b).run(t.Context(), root, SynthesisHeader{Snapshot: snapshot, Model: opt.Settings}, opt, gen)
		if err != nil || !slices.Equal(calls, want) {
			t.Fatalf("calls %v, want %v, error %v", calls, want, err)
		}
		fs := result.(*StructuralReport).Findings
		if len(fs) != 2 || fs[0].Subject != "a" || fs[1].Subject != "b" || !accepted(fs[0].History) || !accepted(fs[1].History) {
			t.Fatal("lost order or verdicts", fs)
		}
	}
	all := []string{"propose a", "propose b", "review a", "review b", "global"}
	run("initial", all...)
	run("other document", "global")
	run("other document")
	v.Rows["a"][0].Source.Group = "new group"
	run("changed group", "propose a", "review a", "global")
	opt.Model = "second"
	run("new model", all...)
	v.passages[v.Sections[0].Path][0].sha = "new source"
	run("new source", all...)
}

func TestStructuralGlobalTable(t *testing.T) {
	var g structuralOverview
	for i := range 10 {
		g.Items = append(g.Items, structuralItem{ID: fmt.Sprintf("long-artifact-%d", i), Status: "fixed"})
	}
	child, parent := g.Items[0].ID, g.Items[9].ID
	g.Items[0].Parents = []string{parent}
	g.Items[0].Quote = child
	g.Items[0].Block, g.Items[0].Page = 3, 7
	g.Changes = []StructuralEdit{approvedChange("reparent", child, parent)}
	refs := newLocalRefs()
	req := refs.globalRequest(g)
	rows := req.Items.([][10]any)
	if len(req.Columns) != 10 || len(rows) != 10 || rows[0][4] != 3 || rows[0][5] != 7 || rows[0][7] != child || rows[0][8] != "fixed" {
		t.Fatal("lost global context", rows)
	}
	e := req.Changes[0]
	if e.Subjects[0] != rows[0][0] || e.Target != rows[9][0] || rows[0][6].([]string)[0] != e.Target || refs.decode(e.ID) != g.Changes[0].ID || refs.decode(e.Target) != parent {
		t.Fatal("broken references", e)
	}
	if g.Changes[0].Subjects[0] != child || g.Items[0].Parents[0] != parent {
		t.Fatal("modified original hierarchy")
	}
}

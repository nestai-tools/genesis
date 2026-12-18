package analysis

import (
	"encoding/json"
	"slices"
	"testing"
)

func structuralView(b SchemaBundle, types ...string) *View {
	const file = "documents/book/sections/0001.md"
	v := &View{structuralSchema: b, ByID: map[string]Entity{}, Rows: map[string][]Fact{}, Sections: []TopicSection{{Document: "book", Revision: 1, Number: 1, Path: file, Title: "Data"}}, passages: map[string][]passage{file: {{Document: "book", revision: 1, Block: 1, Text: "Form. Data. Group. A B", path: file}}}}
	for i, typ := range types {
		id := string(rune('a' + i))
		e := Entity{ID: id, Label: id, Type: typ}
		v.Entities = append(v.Entities, e)
		v.ByID[id] = e
		c := &Citation{evidence: evidence{ID: "q" + id, DocumentID: "book", Revision: 1, Quote: "Form. Data. Group. A B"}, Block: 1, Path: file}
		v.Rows[id] = []Fact{{Kind: "mention", Subject: id, Source: c}}
	}
	return v
}
func structuralDecision(id, parent string, containers ...StructuralContainer) StructuralFinding {
	f := StructuralFinding{StructuralProposal: StructuralProposal{Subject: id, Parent: parent, Containers: containers, Confidence: "high", Reason: "Source heading"}, Source: "q" + id, History: []Judgment{judgment("ai", "accept", "Confirmed")}}
	if parent != "" {
		f.ParentSource = "q" + parent
	}
	f.ID = f.key()
	return f
}

func TestStructuralPathValidation(t *testing.T) {
	b, _ := domainBundle([]string{"grants"})
	v := structuralView(b, "ApplicationField", "ApplicationField")
	root := StructuralContainer{"GrantApplication", "Form", 1, "Form."}
	section := StructuralContainer{"FormSection", "Data", 1, "Data."}
	group := StructuralContainer{"RepeatingGroup", "Group", 1, "Group."}
	in := v.structuralInput(b)
	if len(in.groups) != 1 || len(in.groups[0].Cases) != 2 || len(in.groups[0].Cases[0].Parents) != 0 {
		t.Fatal("missing orphan fields")
	}
	r := StructuralReport{Findings: []StructuralFinding{structuralDecision("a", "", root, section, group), structuralDecision("b", "", root, section, group)}}
	r.Findings[1].Containers[2].Quote = "Group. A B"
	r.Findings[1].ID = r.Findings[1].key()
	layer, err := v.compileStructure(b, &r, false)
	if err != nil || len(layer.edges) != 4 || len(layer.nodes) != 3 {
		t.Fatal(layer, err)
	}
	for _, e := range layer.edges {
		for _, n := range layer.nodes {
			if e.Target == n.ID && e.Sources[len(e.Sources)-1].ID != n.source.ID {
				t.Fatal("unpublished heading evidence")
			}
		}
	}
	v.structural = layer
	if audit := v.withStructure().hierarchyGroups(b, false, nil); audit.Missing != 0 || audit.Inferred != 4 {
		t.Fatal(audit)
	}
	if len(v.Entities) != 2 || len(v.Inferred) != 0 || len(v.Sections[0].Entities) != 0 {
		t.Fatal("base was mutated")
	}
	for _, bad := range []StructuralFinding{
		structuralDecision("a", "", section),
		structuralDecision("a", "", root, group, section),
		structuralDecision("a", "", root, StructuralContainer{"FormSection", "Wrong", 1, "Data."}),
		structuralDecision("a", "", root, StructuralContainer{"FormSection", "Data", 2, "Data."}),
		structuralDecision("a", "", root, StructuralContainer{"FormSection", "Data", 1, "Data!"}),
		structuralDecision("a", "", root, StructuralContainer{"Person", "Data", 1, "Data."}),
		structuralDecision("a", ""),
	} {
		if _, err := v.compileStructure(b, &StructuralReport{Findings: []StructuralFinding{bad}}, false); err == nil {
			t.Fatal("accepted invalid decision", bad)
		}
	}
	g := in.groups[0]
	if err := in.propose(&g, []byte(`{"proposals":[]}`)); err == nil {
		t.Fatal("missing cases")
	}
	proposals := []StructuralProposal{r.Findings[0].StructuralProposal, r.Findings[1].StructuralProposal}
	proposals[0].Confidence = "low"
	raw, _ := json.Marshal(map[string]any{"proposals": proposals})
	if err := in.propose(&g, raw); err != nil {
		t.Fatal(err)
	}
	votes := []map[string]string{{"id": g.Findings[0].ID, "decision": "accept", "reason": "ok"}, {"id": g.Findings[1].ID, "decision": "accept", "reason": "ok"}}
	answer := func() error { raw, _ := json.Marshal(map[string]any{"verdicts": votes}); return g.review(raw) }
	if answer() == nil {
		t.Fatal("accepted low confidence")
	}
	votes[0]["decision"] = "ambiguous"
	if err := answer(); err != nil {
		t.Fatal(err)
	}
	votes[0]["id"] = votes[1]["id"]
	if answer() == nil {
		t.Fatal("duplicate review ID")
	}
}

func TestStructuralConflictingRootsAndCycles(t *testing.T) {
	b, _ := domainBundle([]string{"grants"})
	v := structuralView(b, "ApplicationField", "ApplicationField", "GrantApplication", "GrantApplication")
	section := StructuralContainer{"FormSection", "Data", 1, "Data."}
	r := StructuralReport{Findings: []StructuralFinding{structuralDecision("a", "c", section), structuralDecision("b", "d", section)}}
	if _, err := v.compileStructure(b, &r, false); err == nil {
		t.Fatal("accepted two roots")
	}
	layer, err := v.compileStructure(b, &r, true)
	if err != nil || len(layer.edges) != 0 || !slices.EqualFunc(r.Findings, []string{"ambiguous", "ambiguous"}, func(f StructuralFinding, want string) bool { return current(f.History).Decision == want }) {
		t.Fatal(layer, err)
	}
	b.Hierarchy = map[string]HierarchyRule{"Chapter": {Predicate: "part_of", Parents: []string{"Chapter"}}}
	v = structuralView(b, "Chapter", "Chapter")
	r = StructuralReport{Findings: []StructuralFinding{structuralDecision("a", "b"), structuralDecision("b", "a")}}
	if _, err := v.compileStructure(b, &r, false); err == nil {
		t.Fatal("published cycle")
	}
	v.Rows["b"][0].Source.DocumentID = "other"
	if _, err := v.structuralPath(b, r.Findings[0]); err == nil {
		t.Fatal("cross-document parent")
	}
}

func TestStructuralSingleQuoteAndManualDecision(t *testing.T) {
	b, _ := domainBundle([]string{"grants"})
	v := structuralView(b, "ApplicationField", "GrantApplication")
	v.Rows["b"][0].Source = v.Rows["a"][0].Source
	in := v.structuralInput(b)
	if len(in.groups) != 1 || len(in.groups[0].Cases[0].Parents) != 1 {
		t.Fatal("missing parent in same quote")
	}
	f := structuralDecision("a", "b")
	f.ParentSource = f.Source
	f.ID = f.key()
	layer, err := v.compileStructure(b, &StructuralReport{Findings: []StructuralFinding{f}}, false)
	if err != nil || len(layer.edges) != 1 || len(layer.edges[0].Sources) != 1 {
		t.Fatal(layer, err)
	}
	v.discovery = &DiscoveryReport{Proposals: []Inference{{Kind: "hierarchy", PremiseRelation: PremiseRelation{Subject: "a", Target: "b"}, History: []RelationDecision{{"ai", "accept", "data"}, {"manual", "reject", "unrelated"}}}}}
	if len(v.structuralInput(b).groups) > 0 {
		t.Fatal("overrode a manual rejection")
	}
}

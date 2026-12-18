package analysis

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestHierarchyProfile(t *testing.T) {
	b, _ := domainBundle([]string{"technical"})
	typ := b.Types["Procedure"]
	typ.Relations = []string{"part_of"}
	b.Types[typ.Name] = typ
	b.Hierarchy = map[string]HierarchyRule{"Procedure": {"part_of", []string{"Procedure", "Document"}}}
	if err := b.check(); err != nil || !strings.Contains(b.instructions(), "part_of") {
		t.Fatal(err)
	}
	b.Aliases["Method"] = "Procedure"
	draft := delta{Artifacts: []artifact{{ID: "a", Type: "Method"}, {ID: "b", Type: "Procedure"}, {ID: "c", Type: "Person"}}, Relations: []relation{{Subject: "a", Predicate: "part_of", Target: "b"}}}
	if err := b.validateFacts(&draft, nil); err != nil {
		t.Fatal(err)
	}
	for _, edge := range []relation{{Subject: "b", Predicate: "part_of", Target: "c"}, {Subject: "b", Predicate: "part_of", Target: "a"}, {Subject: "b", Predicate: "part_of", Target: "b"}} {
		draft.Relations = append(draft.Relations[:1], edge)
		if b.validateFacts(&draft, nil) == nil {
			t.Fatal("invalid containment", edge)
		}
	}
	for _, invalid := range []HierarchyRule{{"unknown", []string{"Document"}}, {"part_of", []string{"Unknown"}}, {"part_of", nil}} {
		b.Hierarchy["Procedure"] = invalid
		if b.check() == nil {
			t.Fatal("accepted invalid rule", invalid)
		}
	}
}

func TestHierarchyGapsAndEvidence(t *testing.T) {
	b, _ := domainBundle([]string{"grants"})
	v := View{ByID: map[string]Entity{}, Rows: map[string][]Fact{}}
	add := func(id, typ, doc string, block int) {
		e := Entity{ID: id, Label: "Tytuł", Type: typ}
		v.ByID[id] = e
		v.Entities = append(v.Entities, e)
		v.Rows[id] = []Fact{{Kind: "mention", Subject: id, Source: &Citation{evidence: evidence{ID: "q" + id, DocumentID: doc, Revision: 1, Quote: "Tytuł " + id}, Block: block}}}
	}
	add("form", "GrantApplication", "source", 1)
	add("linked", "ApplicationField", "source", 2)
	add("attachment", "RequiredDocument", "source", 3)
	add("field", "ApplicationField", "source", 4)
	add("second", "ApplicationField", "source", 5)
	add("external", "RequiredDocument", "extra", 1)
	add("missing", "ApplicationField", "empty", 1)
	add("archived", "ApplicationField", "source", 1)
	v.Rows["archived"][0].Source.Archived = true
	f := Fact{Subject: "linked", Target: "form", Kind: "relation", Predicate: "part_of_form", Source: v.Rows["linked"][0].Source}
	v.Rows["form"] = append(v.Rows["form"], f)
	v.Rows["linked"] = append(v.Rows["linked"], f)
	var group discoveryGroup
	a := v.hierarchyGroups(b, true, func(g discoveryGroup) { group = g })
	if a.Checked != 4 || a.Missing != 3 || a.Direct != 1 || a.NoCandidate != 1 || a.Groups != 1 || len(group.Hierarchy) != 2 {
		t.Fatal(a)
	}
	left, right, ok := group.partition()
	if !ok || left.Hierarchy[0].Child.ID != "field" || right.Hierarchy[0].Child.ID != "second" || len(left.Hierarchy[0].Parents) != 1 || left.Hierarchy[0].Parents[0].ID != "form" {
		t.Fatal(group)
	}
	rel := PremiseRelation{Subject: "field", Target: "form", Predicate: "part_of_form", Reason: "scoped", Confidence: "high", Evidence: []string{"qform", "qfield"}}
	submit := func(p PremiseRelation) error {
		raw, _ := json.Marshal(map[string]any{"proposals": []PremiseRelation{p}})
		return group.propose("base", raw)
	}
	if err := submit(rel); err != nil {
		t.Fatal(err)
	}
	p := group.Proposals[0]
	if _, err := v.inferenceSources(b, p); err != nil {
		t.Fatal(err)
	}
	for _, e := range [][]string{{"qform", "qform"}, {"qsecond", "qform"}, {"qfield", "qexternal"}, {"qfield", "qform", "qsecond"}} {
		bad := rel
		bad.Evidence = e
		if submit(bad) == nil {
			t.Fatal(e)
		}
	}
	p.Target = "external"
	p.Evidence = []string{"qfield", "qexternal"}
	if _, err := v.inferenceSources(b, p); err == nil {
		t.Fatal("linked to a different document")
	}
	p.Target = "form"
	p.Evidence = rel.Evidence
	v.Rows["form"][0].Source.Revision++
	if _, err := v.inferenceSources(b, p); err == nil {
		t.Fatal("linked across revisions")
	}
	v.Rows["form"][0].Source.Revision--
	v.Rows["form"][0].Source.Archived = true
	if _, err := v.inferenceSources(b, p); err == nil {
		t.Fatal("archived parent")
	}
}

func TestHierarchyGuardsConflicts(t *testing.T) {
	b, _ := domainBundle([]string{"generic"})
	b.Hierarchy = map[string]HierarchyRule{"Object": {"part_of", []string{"Object"}}}
	v := View{ByID: map[string]Entity{}}
	for _, id := range []string{"a", "b", "c"} {
		v.ByID[id] = Entity{ID: id, Type: "Object"}
	}
	edge := func(a, b string) Inference {
		return Inference{Kind: "hierarchy", PremiseRelation: PremiseRelation{Subject: a, Target: b, Predicate: "part_of"}, History: []RelationDecision{{"ai", "accept", "verified"}}}
	}
	for _, other := range []Inference{edge("a", "c"), edge("b", "a")} {
		report := DiscoveryReport{Proposals: []Inference{edge("a", "b"), other}}
		if v.guardHierarchy(b, &report, false) == nil {
			t.Fatal("unsafe manual publication")
		}
		if err := v.guardHierarchy(b, &report, true); err != nil {
			t.Fatal(err)
		}
		for _, p := range report.Proposals {
			if p.verdict() != "ambiguous" || len(p.History) != 2 || p.History[0].Decision != "accept" {
				t.Fatal(p)
			}
		}
	}
}

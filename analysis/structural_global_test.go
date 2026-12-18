package analysis

import (
	"context"
	"encoding/json"
	"testing"
)

func approvedChange(op, subject, target string, levels ...StructuralContainer) StructuralEdit {
	e := StructuralEdit{Operation: op, Subjects: []string{subject}, Target: target, Containers: levels, Confidence: "high", Reason: "Checked the source heading.", History: []Judgment{judgment("ai", "accept", "Confirmed.")}}
	e.ID = e.key()
	return e
}

func TestGlobalMergePreservesAncestorsAndSubgroups(t *testing.T) {
	b, _ := domainBundle([]string{"grants"})
	v := structuralView(b, "ApplicationField", "ApplicationField", "GrantApplication", "ApplicationField")
	section := StructuralContainer{"FormSection", "Data", 1, "Data."}
	group := StructuralContainer{"FieldGroup", "Group", 1, "Group."}
	sibling := StructuralContainer{"FormSection", "Group", 1, "Group."}
	nested := StructuralContainer{"FieldGroup", "A", 1, "A B"}
	r := &StructuralReport{Findings: []StructuralFinding{
		structuralDecision("a", "c", section, group), structuralDecision("b", "c", sibling), structuralDecision("d", "c", sibling, nested),
	}}
	local, err := v.compileLocal(b, r, false)
	if err != nil {
		t.Fatal(err)
	}
	from, to := local.paths["a"][1].ID, local.paths["b"][1].ID
	e := approvedChange("merge", from, to)
	r.Global = &StructuralGlobal{Changes: []StructuralEdit{e}}
	got, err := v.compileStructure(b, r, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.nodes) != 3 || len(got.edges) != 6 || got.paths["b"][2].Label != "Data" || got.paths["d"][1].Label != "A" || got.paths["d"][2].ID != to || got.edits["a"] != e.ID {
		t.Fatalf("lost hierarchy: %+v", got.paths)
	}
	if r.Findings[0].Containers[1] != group || len(r.Findings[1].Containers) != 1 {
		t.Fatal("original findings changed")
	}
	r.Global.Changes[0].History = append(e.History, judgment("manual", "reject", "Restore"))
	got, err = v.compileStructure(b, r, false)
	if err != nil || len(got.nodes) != 4 || got.paths["a"][1].ID != from {
		t.Fatal("rollback", err)
	}
	r.Global.Changes[0] = approvedChange("merge", from, local.paths["a"][2].ID)
	if _, err = v.compileStructure(b, r, false); err == nil {
		t.Fatal("unrelated headings collapsed")
	}
	r.Global.Changes[0] = e
	r.Findings[0].History = append(r.Findings[0].History, judgment("manual", "accept", "Protected"))
	if _, err = v.compileStructure(b, r, true); err == nil {
		t.Fatal("manual decision overwritten")
	}
}

func TestGlobalEditsRespectScopeAndVotes(t *testing.T) {
	b, _ := domainBundle([]string{"grants"})
	v := structuralView(b, "ApplicationField", "ApplicationField", "GrantApplication", "GrantApplication", "GrantApplication", "ApplicationField")
	level := StructuralContainer{"FormSection", "Data", 1, "Data."}
	other := StructuralContainer{"FieldGroup", "Group", 1, "Group."}
	r := &StructuralReport{Findings: []StructuralFinding{structuralDecision("a", "c", level), structuralDecision("b", "c", level), structuralDecision("f", "d")}, Global: &StructuralGlobal{}}
	for _, e := range []StructuralEdit{approvedChange("split", "a", "c", level, other), approvedChange("retype", "a", "c", StructuralContainer{"FieldGroup", "Data", 1, "Data."}), approvedChange("link", "c", "d"), approvedChange("reparent", "a", "c")} {
		r.Global.Changes = []StructuralEdit{e}
		got, err := v.compileStructure(b, r, false)
		if err != nil {
			t.Fatal(e.Operation, err)
		}
		if e.Operation == "link" {
			edge := got.edges[len(got.edges)-1]
			if edge.Predicate != "corresponds_to" || len(edge.Sources) != 2 {
				t.Fatal(edge)
			}
		} else if got.edits["a"] != e.ID {
			t.Fatal("missing change id")
		}
	}
	e := approvedChange("reparent", "a", "c")
	e.Confidence = "low"
	for _, invalid := range []StructuralEdit{e, approvedChange("retype", "a", "c", other), approvedChange("split", "f", "d", other), approvedChange("link", "c", "e"), approvedChange("reparent", "a", "e"), approvedChange("reparent", "a", "b"), approvedChange("reparent", "a", "c", level)} {
		r.Global.Changes = []StructuralEdit{invalid}
		if _, err := v.compileStructure(b, r, false); err == nil {
			t.Fatal("accepted invalid change", invalid)
		}
	}
	r.Global.Changes = []StructuralEdit{approvedChange("reparent", "a", "c"), approvedChange("reparent", "a", "d")}
	if _, err := v.compileStructure(b, r, false); err == nil {
		t.Fatal("conflict accepted")
	}
	got, err := v.compileStructure(b, r, true)
	if err != nil || current(r.Global.Changes[1].History).Decision != "ambiguous" || got.paths["a"][1].ID != "c" {
		t.Fatal("conflict unreported", err)
	}
}

func TestVisualRequestBounds(t *testing.T) {
	for _, s := range []string{"[]", "[1,1]", "[0]", "[2]", "[1,2,3,4,5,6,7]"} {
		calls := 0
		_, err := generateWithPages(t.Context(), nil, func(context.Context, Task) (json.RawMessage, error) {
			calls++
			return []byte(`{"request_pages":` + s + `}`), nil
		}, Task{Pages: []PageRef{{Page: 1}}})
		if err == nil || calls != 1 {
			t.Fatal(s, calls, err)
		}
	}
}

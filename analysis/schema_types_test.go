package analysis

import "testing"

func TestSchemaInheritanceAliasesAndValidation(t *testing.T) {
	b, err := domainBundle([]string{"grants", "legal", "technical", "scientific", "literature"})
	if err != nil || b.check() != nil {
		t.Fatal(err)
	}
	orig := b.fingerprint()
	d := SchemaType{Name: "SpecialistRequirement", Profile: "grants.staff", Extends: "Requirement", Description: "Kwalifikacje", Fields: []SchemaField{{Name: "experience", Kind: "duration", Description: "Staż"}}}
	next, err := b.add(d, "")
	if err != nil {
		t.Fatal(err)
	}
	d.Name = "StaffCondition"
	active, err := next.add(d, "SpecialistRequirement")
	if err != nil || b.fingerprint() != orig || next.Aliases[d.Name] != "" {
		t.Fatal("modified frozen bundle", err)
	}
	draft := delta{Artifacts: []artifact{{ID: "a", Type: "StaffCondition"}}, Assertions: []assertion{{Subject: "a", Predicate: "experience", Value: "5 years"}, {Subject: "a", Predicate: "modality", Value: "required"}}}
	if err = active.validateFacts(&draft, nil); err != nil || draft.Artifacts[0].Type != "SpecialistRequirement" {
		t.Fatal(err, draft)
	}
	draft.Assertions[1].Value = "maybe"
	if active.validateFacts(&draft, nil) == nil {
		t.Fatal("invalid inherited enum")
	}
	draft.Assertions = []assertion{{Subject: "a", Predicate: "applies_to", Value: "x"}}
	if active.validateFacts(&draft, nil) == nil {
		t.Fatal("relation as value")
	}
	draft.Assertions = nil
	draft.Relations = []relation{{Subject: "a", Predicate: "experience"}}
	if active.validateFacts(&draft, nil) == nil {
		t.Fatal("value as relation")
	}
}
func TestSchemaProtectedDefinitionsAndConflicts(t *testing.T) {
	b, _ := domainBundle([]string{"grants"})
	for _, d := range []SchemaType{
		{Name: "Artifact"}, {Name: "../File"}, {Name: "Rule", Extends: "Missing"}, {Name: "Requirement", Extends: "EligibilityCriterion"},
		{Name: "Rule", Relations: []string{"id"}}, {Name: "Rule", Fields: []SchemaField{{"label", "text", "Protected", nil}}},
		{Name: "Rule", Fields: []SchemaField{{"x", "shell", "Ignored", nil}}},
		{Name: "Rule", Fields: []SchemaField{{"x", "enum", "Missing options", nil}}},
		{Name: "Rule", Extends: "Requirement", Relations: []string{"modality"}},
		{Name: "Requirement", Fields: []SchemaField{{"modality", "text", "Remove enum", nil}}},
	} {
		d.Profile = "grants"
		d.Description = "Proposed"
		if _, err := b.add(d, ""); err == nil {
			t.Errorf("accepted %+v", d)
		}
	}
	p := SchemaProposal{Definition: SchemaType{Name: "Deadline", Profile: "grants", Description: "Change", Fields: []SchemaField{{"due_date", "number", "Epoch", nil}}}}
	j := schemaJob{state: SchemaState{Active: b, Proposals: []SchemaProposal{p}}, pending: []int{0}, decisions: []SchemaDecision{{Actor: "ai", Decision: "accept"}}}
	j.reconcile(&inventory{})
	h := j.state.Proposals[0].History
	if len(h) != 2 || h[0].Actor != "ai" || h[1].Decision != "ambiguous" || h[1].Actor != "genesis" {
		t.Fatalf("lost review history %+v", h)
	}
}
func TestProfileFieldFormats(t *testing.T) {
	for _, c := range []struct{ kind, good, bad string }{
		{"count", "2", "-1"}, {"integer", "-1", "1.2"}, {"number", "3.5", "NaN"}, {"date", "2024-02-29", "2025-02-29"}, {"boolean", "false", "no"}, {"duration", "5 years", "5"}, {"text", "abc", "  "},
	} {
		f := SchemaField{Kind: c.kind}
		if !f.valid(c.good) || f.valid(c.bad) {
			t.Error(c.kind)
		}
	}
}

func TestSchemaAutoAndDraftCompatibility(t *testing.T) {
	b, _ := domainBundle([]string{"auto"})
	d := SchemaType{Name: "ProjectRole", Profile: "grants.staff", Description: "Rola", Fields: []SchemaField{{"projects", "count", "Liczba projektów", nil}}}
	if _, err := b.add(d, d.Name); err == nil {
		t.Fatal("merge to self")
	}
	next, err := b.add(d, "")
	if err != nil || next.Profiles["grants"] == "" || b.Profiles["grants"] != "" {
		t.Fatal(err)
	}
	inv := &inventory{pending: map[string]delta{"x": {Artifacts: []artifact{{ID: "a", Type: d.Name}}, Assertions: []assertion{{Subject: "a", Predicate: "projects", Value: "two"}}}}}
	j := schemaJob{state: SchemaState{Active: b, Proposals: []SchemaProposal{{Definition: d}}}, pending: []int{0}, decisions: []SchemaDecision{{Actor: "ai", Decision: "accept"}}}
	j.reconcile(inv)
	if h := j.state.Proposals[0].History; len(h) != 2 || h[1].Decision != "ambiguous" {
		t.Fatalf("invalidated draft %+v", h)
	}
}

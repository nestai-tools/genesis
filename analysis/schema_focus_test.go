package analysis

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestSchemaOccurrenceScope(t *testing.T) {
	blocks := []InputBlock{{ID: 2}, {ID: 5}}
	got := scanOccurrences(blocks, []TypeOccurrence{
		{"Person", []int{5, 3, 5}}, {"Person", []int{2}}, {"bad.name", []int{2}},
		{"Deadline", []int{1, 3, 6}},
	}, []schemaCandidate{{Block: 5, Definition: SchemaType{Name: "DueDate"}}})
	want := []TypeOccurrence{{"DueDate", []int{5}}, {"Person", []int{2, 5}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	b, _ := domainBundle([]string{"grants"})
	b.Aliases["DueDate"] = "Deadline"
	r := run{DocumentID: "doc", Revision: 3, SourceSHA: "src"}
	state := SchemaState{Active: b, Scanned: map[string]string{"doc": "st"},
		Occurrences: map[string][]TypeOccurrence{"doc": got},
		Proposals: []SchemaProposal{{Definition: SchemaType{Name: "Organization"}, Proofs: []SchemaProof{
			{Document: "doc", Revision: 3, SHA: "src", Structure: "st", Block: 2},
			{Document: "doc", Revision: 2, SHA: "old", Structure: "st", Block: 5},
		}}},
	}
	hints := state.blockTypes(r, "st")
	if len(hints) != 2 || !slices.Equal(hints[5], []string{"Deadline", "Person"}) || !slices.Equal(hints[2], []string{"Organization", "Person"}) {
		t.Fatal(hints)
	}
	if len(state.blockTypes(r, "new")) != 0 {
		t.Fatal("stale block map")
	}
	state.Occurrences = nil
	if hints := state.blockTypes(r, "st"); len(hints) != 1 || hints[2][0] != "Organization" {
		t.Fatal("legacy proofs", hints)
	}
}

func TestFocusedVocabulary(t *testing.T) {
	b, _ := domainBundle([]string{"grants", "scientific", "technical"})
	b.Types["Child"] = SchemaType{Name: "Child", Description: "selected by block", Profile: "generic", Extends: "Parameter", Relations: []string{"part_of"}}
	b.Hierarchy = map[string]HierarchyRule{"Child": {Predicate: "part_of", Parents: []string{"Formula"}}}
	b.Types["Cold"] = SchemaType{Name: "Cold", Profile: "generic", Description: strings.Repeat("x", 1200),
		Fields: []SchemaField{
			{Name: "amount", Kind: "count", Description: "units"},
			{Name: "unit", Kind: "enum", Description: "measure", Values: []string{"kg", "g"}},
		}, Relations: []string{"owns"}}
	if err := b.check(); err != nil {
		t.Fatal(err)
	}
	raw := b.instructions()
	s := session{source: &source{domain: b}, vocabulary: raw, instructions: "prefix" + raw + "suffix", blockHints: map[int][]string{1: {"Child"}, 2: {"Cold"}}}
	in := input{Blocks: []InputBlock{{ID: 1, Text: "Budżet"}}, Known: []artifact{{Type: "Hypothesis"}}}
	got := s.knowledgeInstructions(in, nil)
	if len(got) >= len(raw) || !strings.HasPrefix(got, "prefix") || !strings.HasSuffix(got, "suffix") || strings.Contains(got, "xxxx") {
		t.Fatal("no savings or corrupted instructions")
	}
	_, data, _ := strings.Cut(got, vocabularyInstructions)
	var view struct {
		SchemaBundle
		Other map[string]typeSignature `json:"other_types"`
		Hints []TypeOccurrence         `json:"block_hints"`
	}
	if err := json.NewDecoder(strings.NewReader(data)).Decode(&view); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Child", "Parameter", "Formula", "Hypothesis", "BudgetRule", "Requirement"} {
		if view.Types[name].Name == "" {
			t.Error("missing dependency or local match", name)
		}
	}
	cold := view.Other["Cold"]
	if len(view.Hints) != 1 || len(view.Types)+len(view.Other) != len(b.Types) {
		t.Fatal("missing vocabulary or leaked hints", view.Hints)
	}
	if cold.Fields["amount"] != "count" || !slices.Equal(cold.Relations, []string{"owns"}) || !slices.Equal(cold.Enums["unit"], []string{"kg", "g"}) {
		t.Fatal("incomplete type signature", cold)
	}
	if s.knowledgeInstructions(in, nil) != got || b.instructions() != raw {
		t.Fatal("unstable prompt or mutated profile")
	}
	if s.knowledgeInstructions(input{Blocks: []InputBlock{{ID: 3, Text: "unknown"}}}, nil) != s.instructions {
		t.Fatal("missing full fallback for unrecognized batch")
	}
	d := delta{Artifacts: []artifact{{ID: "a", Type: "Cold"}}, Assertions: []assertion{{Subject: "a", Predicate: "amount", Value: "NaN"}}}
	if s.domain.validateFacts(&d, nil) == nil {
		t.Fatal("missing full validation")
	}
}

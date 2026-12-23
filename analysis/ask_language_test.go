package analysis

import (
	"slices"
	"strings"
	"testing"
)

func TestAskSourceLanguages(t *testing.T) {
	english := strings.Repeat("When the river rises above the gate, the operator closes both valves and checks the level of water in the reservoir. ", 12)
	polish := strings.Repeat("Przegląd instalacji wykonuje się po zamknięciu wszystkich zaworów. Należy sprawdzić ciśnienie oraz stan przewodów i połączeń. ", 12)
	scope := questionScope{}
	for _, text := range []string{polish, english, polish, "A-032"} {
		v := &View{Sections: []TopicSection{{Path: "section"}}, passages: map[string][]passage{"section": {{Document: "manual", Text: text}}}}
		scope = append(scope, linkedView{view: v})
	}
	if got := scope.sourceLanguages(); !slices.Equal(got, []string{"en", "pl"}) {
		t.Fatal(got)
	}
	if got := scope[3:].sourceLanguages(); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestAskSourceExpansion(t *testing.T) {
	// Two installations share a procedure. Only the pump has an annotation
	// for the procedure and the valve appears in an unannotated section.
	fact := func(subject, quote, path string) Fact {
		return Fact{Subject: subject, Kind: "assertion", Predicate: "po odłączeniu zasilania", Source: &Citation{Path: path, Block: 1, evidence: evidence{Quote: quote}}}
	}
	pump := fact("a", "Restart after disconnecting power.", "a")
	valve := fact("b", "The shut-off valve is closed.", "b")
	old := fact("b", "The tap is open.", "old")
	old.Source.Archived = true
	v := &View{
		Entities: []Entity{{ID: "a", Label: "Pompa"}, {ID: "b", Label: "Zawór", Aliases: []string{"Shut-off valve", "tap", "invented", "SHUT-OFF VALVE"}}},
		Rows:     map[string][]Fact{"a": {pump}, "b": {valve, old}},
		Sections: []TopicSection{{Path: "a"}, {Path: "b"}, {Path: "c"}},
		passages: map[string][]passage{
			"a": {{path: "a", Block: 1, Text: pump.Source.Quote}},
			"b": {{path: "b", Block: 1, Text: valve.Source.Quote}},
			"c": {{path: "c", Block: 2, Text: "Inspect the shut-off valve after disconnecting\npower."}, {path: "c", Block: 3, Text: "Shut-off valves must not match."}},
		},
	}
	const q = "Co sprawdzić po odłączeniu zasilania?"
	queries := []string{"Zawór"}
	selection := passageSelection{queues: [][]passage{v.passages["b"]}}
	got := v.supplementPlan(q, queries, &selection)
	if !slices.Equal(got, []string{"shut-off valve", "after disconnecting power"}) || queries[0] != "Zawór" {
		t.Fatal(got, queries)
	}
	blocks, _, omitted := selection.selectPassages(600)
	if len(blocks) != 2 || blocks[1].Block != 2 || omitted != 0 {
		t.Fatal(blocks, omitted)
	}
	if got := v.supplementPlan(q, []string{"Zawór", "SHUT-OFF  valve", "after disconnecting power"}, &passageSelection{}); len(got) > 0 {
		t.Fatal(got)
	}
	if got := v.supplementPlan(q, []string{"unknown"}, &passageSelection{}); len(got) > 0 {
		t.Fatal(got)
	}
	for _, tc := range []struct {
		name     string
		citation Citation
	}{
		{"archived", Citation{Archived: true}},
		{"same block", Citation{Path: "c", Block: 2}},
		{"ambiguous", Citation{Path: "a", Block: 1, evidence: evidence{Quote: "valve after disconnecting power"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.citation
			if c.Quote == "" {
				c.Quote = pump.Source.Quote
			}
			v.Rows["a"][0].Source = &c
			if got := v.supplementPlan(q, queries, &passageSelection{}); !slices.Equal(got, []string{"shut-off valve"}) {
				t.Fatal(got)
			}
		})
	}
}

func TestAskLiteralSourceWithoutCatalogHit(t *testing.T) {
	v := &View{Sections: []TopicSection{{Path: "p"}}, passages: map[string][]passage{"p": {
		{path: "p", Block: 1, Text: "prepaid deposits"},
		{path: "p", Block: 2, Text: "A prepaid deposit or a paid deposit."},
	}}}
	s := passageSelection{}
	if extra := v.supplementPlan("Zaliczka", []string{"paid deposit"}, &s); len(extra) != 0 {
		t.Fatal(extra)
	}
	b, _, omitted := s.selectPassages(200)
	if len(b) != 1 || b[0].Block != 2 || omitted != 0 {
		t.Fatal(b, omitted)
	}
	if b, _, omitted := s.selectPassages(1); len(b) != 0 || omitted != 1 {
		t.Fatal(b, omitted)
	}
}

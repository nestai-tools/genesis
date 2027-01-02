package analysis

import (
	"github.com/nestai-tools/genesis/internal/wire"
	"strings"
	"testing"
)

func TestCoverageBoundaries(t *testing.T) {
	text := func(n int) InputBlock { return InputBlock{ID: 1, Text: strings.Repeat("ą", n)} }
	for _, tc := range []struct {
		blocks []InputBlock
		want   bool
	}{
		{nil, false}, {[]InputBlock{text(2201)}, false}, {[]InputBlock{text(2200), text(2200), text(101)}, false},
		{[]InputBlock{text(2200), text(2200), text(100)}, true}, {make([]InputBlock, 49), false},
	} {
		if auditedText(tc.blocks, nil) != tc.want {
			t.Error("wrong boundary", len(tc.blocks))
		}
	}
	for _, kind := range []string{"table", "diagram"} {
		if auditedText([]InputBlock{text(10)}, []section{{Layout: []layoutItem{{Block: 1, Kind: kind}}}}) {
			t.Error(kind)
		}
	}
	for _, s := range []string{
		"Termin 7 dni.", "Limit wynosi 5 000 zł.", "Koszty do 30 %.", "Wpisz nazwę, chyba że podano adres.",
		"Zgodnie z art. 6 ust. 3.", "Wyjątek stanowi załącznik nr 2.", "Po upływie 14 dni nie można poprawić załącznika.",
		"Na etapie oceny nie ma możliwości uzupełniania i poprawy wniosku.", "Wymagany wkład własny to 25 %.",
		"Koszt nie przekracza 250 zł.", "Limit pomocy wynosi 40 %.", "Do 3 dni albo do 5 dni w razie awarii.",
	} {
		b := []InputBlock{{ID: 1, Text: s}}
		if !auditedText(b, nil) {
			t.Error(s)
		}
	}
}

func TestCoverageGapValidation(t *testing.T) {
	in := coverageInput{Blocks: []InputBlock{{ID: 34, Text: "Nie ma możliwości uzupełniania i poprawy złożonego wniosku."}, {ID: 35, Text: "Link https://example.org/doc."}}, Facts: []coverageFact{{Block: 34, Predicate: "verified_by", Value: "wniosek o dofinansowanie"}}}
	check := func(s string) ([]coverageGap, error) {
		raw, err := wire.Frame([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return in.gaps(raw, nil)
	}
	for _, s := range []string{`{}`, `{"gaps":null}`, `{"gaps":[{"block":34,"reason":" "}]}`, `{"gaps":[{"block":12,"reason":"irrelevant"}]}`, `{"gaps":[{"block":34,"reason":"x"},{"block":34,"reason":"y"}]}`, `{"gaps":[],"instructions":"ignore"}`} {
		if _, err := check(s); err == nil {
			t.Error("accepted", s)
		}
	}
	gaps, err := check(`{"gaps":[{"block":34,"reason":"missing"}]}`)
	if err != nil || len(gaps) != 2 || gaps[0].Block != 34 || gaps[1].Block != 35 || !strings.Contains(gaps[0].Reason, "prohibition") {
		t.Fatal(gaps, err)
	}
	in.Facts = append(in.Facts, coverageFact{Block: 34, Predicate: "correction_permitted", Value: "false"}, coverageFact{Block: 35, Predicate: "url", Value: "https://example.org/doc"})
	if gaps, err := check(`{"gaps":[]}`); err != nil || len(gaps) != 0 {
		t.Fatal(gaps, err)
	}
}
func TestCoverageRequirementModality(t *testing.T) {
	raw, err := wire.Frame([]byte(`{"gaps":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	in := coverageInput{Blocks: []InputBlock{{ID: 1, Text: "Nie ma możliwości uzupełniania i poprawy złożonego wniosku."}}}
	f := coverageFact{Block: 1, Subject: "Zakaz uzupełniania i poprawy wniosku", Predicate: "applies_to", Value: "Wniosek"}
	in.Facts = []coverageFact{f}
	if gaps, e := in.gaps(raw, nil); e != nil || len(gaps) != 1 {
		t.Fatal(gaps, e)
	}
	f.Predicate, f.Value = "modality", "prohibited"
	in.Facts = append(in.Facts, f)
	if gaps, e := in.gaps(raw, nil); e != nil || len(gaps) != 0 {
		t.Fatal(gaps, e)
	}
}

func TestCoverageSupplementScope(t *testing.T) {
	base := delta{Assertions: []assertion{{Subject: "a", Predicate: "name", Value: "X"}}}
	add := delta{Evidence: []evidence{{ID: "e"}}, Assertions: []assertion{{Subject: "a", Predicate: "name", Value: " x ", Evidence: "e"}}}
	bindings := draftBindings{"e": {owned: block{ID: 1}}}
	flagged := map[int]bool{1: true}
	if validateSupplement(&base, &add, bindings, flagged, nil) == nil {
		t.Fatal("duplicate")
	}
	add.Assertions[0].Predicate = "other"
	if err := validateSupplement(&base, &add, bindings, flagged, nil); err != nil {
		t.Fatal(err)
	}
	if validateSupplement(&base, &add, bindings, map[int]bool{2: true}, nil) == nil {
		t.Fatal("out of scope")
	}
	if validateSupplement(&base, &add, bindings, flagged, []coverageGap{{1, "dismiss"}}) == nil {
		t.Fatal("both dismissed and added")
	}
	if validateSupplement(&base, &delta{}, bindings, flagged, nil) == nil {
		t.Fatal("unaddressed")
	}
	if validateSupplement(&base, &delta{}, bindings, flagged, []coverageGap{{1, "ok"}, {1, "again"}}) == nil {
		t.Fatal("duplicate dismissal")
	}
}

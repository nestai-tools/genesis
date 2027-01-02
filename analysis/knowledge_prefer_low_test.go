package analysis

import "testing"

func TestPreferLowRules(t *testing.T) {
	for _, tc := range []struct {
		text, title string
		want        bool
	}{
		{"Jeżeli dane się zmieniły, należy podać nowy adres.", "", true},
		{"W polu należy podać koszt projektu.", "Formularz", true},
		{"Nazwa, jeśli dotyczy", "", true},
		{"Koszty do 30 %", "", false},
		{"Limit wynosi 5 000 zł.", "", false},
		{"Termin 7 dni.", "", false},
		{"Zgodnie z art. 6 ust. 3.", "", false},
		{"Nazwa", "Wyjątek od zasady", false},
		{"Wpisz nazwę, chyba że podano adres.", "", false},
	} {
		blocks := []InputBlock{{ID: 1, Text: tc.text}}
		values := findLiterals(blocks)
		if got := lowCandidate(blocks, []section{{Title: tc.title}}, values, false); got != tc.want {
			t.Errorf("%q %q: got %t", tc.text, tc.title, got)
		}
		if lowCandidate(blocks, nil, values, true) || lowCandidate(blocks, []section{{Layout: []layoutItem{{Kind: "diagram", Block: 1}}}}, values, false) {
			t.Error("table or diagram")
		}
	}
}
func TestPreferLowCoverage(t *testing.T) {
	blocks := []InputBlock{{ID: 1, Text: "Jeżeli dotyczy, podaj adres."}, {ID: 2, Text: "Imię"}, {ID: 3, Text: "Zobacz https://example.org/doc."}}
	sections := []section{{Layout: []layoutItem{{Block: 2, Kind: "field"}}}}
	d := &delta{Evidence: []evidence{{ID: "a"}, {ID: "b"}}}
	bindings := draftBindings{"a": {owned: block{ID: 1}}, "b": {owned: block{ID: 2}}}
	if lowCoverage(blocks, sections, d, bindings) == nil {
		t.Fatal("missing URL")
	}
	d.Assertions = []assertion{{Value: "https://example.org/doc"}}
	if err := lowCoverage(blocks, sections, d, bindings); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b"} {
		saved := bindings[id]
		delete(bindings, id)
		if lowCoverage(blocks, sections, d, bindings) == nil {
			t.Error("uncovered", id)
		}
		bindings[id] = saved
	}
}

package analysis

import "testing"

func TestVerifyKnowledgeLocalChecks(t *testing.T) {
	for _, test := range []struct{ source, want, match string }{
		{"Załącznik do wniosku o dofinansowanie", "wniosek o dofinansowanie", "wniosku o dofinansowanie"},
		{"Fundacja Tryton i Fundacji Tryton", "Fundacja Tryton", ""},
		{"liczba 40%", "liczba 50%", ""},
		{"jedno   słowo – test", "jedno słowo - test", "jedno   słowo – test"},
	} {
		if got := matchOccurrence(test.source, test.want, true); got != test.match {
			t.Errorf("%v got %q", test, got)
		}
	}
	for _, test := range []struct {
		value, quote string
		ok           bool
	}{
		{"40%", "do 40%", true}, {"40%", "do 50%", false}, {"40%", "40 PLN", false},
		{"2 EUR", "2 PLN", false}, {"2 zł", "2 PLN", true}, {"2026-02-01", "1.02.2026", true},
		{"musi", "Może wystąpić.", false}, {"musi", "nie musi", false}, {"wydatki kwalifikowalne", "wydatki niekwalifikowalne", false},
		{"do 40%", "maksymalnie 40%", true}, {"dokładnie 40%", "maksymalnie 40%", false},
	} {
		if got := compatibleAssertion(test.value, test.quote); got != test.ok {
			t.Errorf("%q vs %q: %v", test.value, test.quote, got)
		}
	}
}

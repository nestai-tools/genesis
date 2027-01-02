package analysis

import (
	"context"
	"encoding/json"
	"github.com/nestai-tools/genesis/internal/wire"
	"strings"
	"sync"
	"testing"
)

func syntheticPlanner() extractor {
	s := extractor{session: &session{source: &source{}}, learning: new(extractionLearning), efforts: map[string]StageProvider{"rescue": {Generate: func(context.Context, Task) (json.RawMessage, error) { panic("prediction should never call AI") }}}}
	s.domain.Profiles = map[string]string{"grants": "synthetic"}
	return s
}

func TestAdaptiveContentRouting(t *testing.T) {
	s := syntheticPlanner()
	for _, tc := range []struct {
		text, class string
		answer      int
	}{
		{"# Dokumentacja", "fast", 1500},
		{"Termin do 15.04.2027, kwota 120 000 PLN.", "low", 1500},
		{"Kontakt biuro@example.org", "low", 1500},
		{"Definicja dokumentu elektronicznego", "low", 1500},
		{"Opis przygotowania dokumentów przez zespół.", "normal", 4000},
		{"Jeżeli projekt spełni warunki, może otrzymać wsparcie.", "hard", 4000},
		{"Koszt do 50% wartości, maksymalnie 2000 PLN.", "hard", 4000},
		{"Kwota 12 PLN z wyjątkiem pozycji dodatkowych.", "hard", 4000},
		{"W razie sprzeczności decyduje nowa wersja.", "rescue", 4000},
		{strings.Repeat("- kolejna pozycja\n", 18), "low", 8000},
	} {
		got := s.predict([]InputBlock{{ID: 1, Text: tc.text}}, []section{{Last: 1}}, nil, false)
		if got.class != tc.class || got.answer != tc.answer {
			t.Errorf("%q => %+v", tc.text, got)
		}
	}
	s.guidance = map[int]groupHint{2: {Kind: "list", Difficulty: "low", Facts: 90, Relations: 20, Citations: 90, firstBlock: 1, lastBlock: 2}}
	blocks := []InputBlock{{ID: 1, Text: "A"}, {ID: 2, Text: "B"}}
	sec := []section{{First: 1, Last: 2}}
	if p := s.predict(blocks, sec, nil, false); !p.split {
		t.Fatal(p)
	}
	if p := s.predict(blocks[:1], sec, nil, false); p.split || p.answer != 8000 || p.class != "low" {
		t.Fatal(p)
	}
	if p := s.predict(blocks[:1], sec, &tablePart{FirstRow: 1, LastRow: 3, TotalRows: 30}, false); p.answer != 10000 || p.split || p.class != "normal" {
		t.Fatal(p)
	}
}

func TestAdaptiveLearningIsScopedAndAudited(t *testing.T) {
	s := syntheticPlanner()
	predict := func() extractionPlan {
		return s.predict([]InputBlock{{ID: 1, Text: "Kontakt mail@example.org"}}, []section{{Last: 1}}, nil, false)
	}
	orig := predict()
	s.learning.observe("contact", true, false, true)
	s.learning.observe("contact", true, true, false)
	if p := predict(); p.class != "normal" || !p.promoted || p.answer <= orig.answer {
		t.Fatal(p)
	}
	if h := s.learning.history("rule"); h != (kindHistory{}) {
		t.Fatal(h)
	}
	for range 4 {
		s.learning.observe("contact", false, false, false)
	}
	if !predict().promoted {
		t.Fatal("unreviewed answers erased signal")
	}
	for range 3 {
		s.learning.observe("contact", false, false, true)
	}
	if p := predict(); p != orig {
		t.Fatal(p)
	}
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() { s.learning.observe("contact", true, false, false); _ = predict() })
	}
	wg.Wait()
	if predict().class != "hard" || syntheticPlanner().learning.history("contact").boost != 0 {
		t.Fatal("unbounded or shared learning")
	}
	samples := 0
	for i := range 1000 {
		if sampleDraft(digest([]byte{byte(i), byte(i >> 8)})) {
			samples++
		}
	}
	if samples < 60 || samples > 145 {
		t.Fatal(samples)
	}
}

func TestAdaptiveOutlineValidation(t *testing.T) {
	const valid = `{"groups":[{"end":2,"kind":"list","difficulty":"low","facts":35,"relations":1,"citations":18}]}`
	for i, raw := range []string{valid, strings.Replace(valid, "35", "-1", 1), strings.Replace(valid, "35", "5000", 1), strings.Replace(valid, "low", "missing", 1), strings.Replace(valid, "list", "other", 1), strings.Replace(valid, "2", "1", 1)} {
		b, e := wire.FromJSON([]byte(raw))
		if e != nil {
			t.Fatal(e)
		}
		var p outlineResult
		if e = wire.UnmarshalStrict(b, &p); e != nil {
			t.Fatal(e)
		}
		if p.validPlan(2, 2, true) != (i == 0) {
			t.Fatal(i)
		}
	}
}
func TestAdaptiveFactChecks(t *testing.T) {
	in := coverageInput{Blocks: []InputBlock{{ID: 1, Text: "Do 15.04.2027. Kwota 120 000 PLN."}, {ID: 2, Text: "Kontakt biuro@example.org"}}, Facts: []coverageFact{{Block: 1, Value: "2027-04-15"}, {Block: 1, Value: "120000"}}}
	if g := in.supplementGaps(nil, nil); len(g) != 1 || g[0].Block != 2 {
		t.Fatal(g)
	}
	in.Facts = append(in.Facts, coverageFact{Block: 2, Value: "biuro@example.org"})
	if g := in.supplementGaps(nil, nil); len(g) != 0 {
		t.Fatal(g)
	}
	in.Facts[1].Value = "1200000"
	if g := in.supplementGaps(nil, nil); len(g) != 1 || g[0].Block != 1 {
		t.Fatal(g)
	}
}

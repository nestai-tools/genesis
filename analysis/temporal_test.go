package analysis

import "testing"

func TestEventBounds(t *testing.T) {
	for _, tt := range []struct {
		start, end string
		lo, hi     int
	}{
		{"", "", 0, unknownEnd},
		{"", "1750", 0, 17501231},
		{"1780-02", "", 17800201, unknownEnd},
		{"2000-02", "2000-02", 20000201, 20000229},
		{"1900", "1900-02", 19000101, 19000228},
		{"0001", "9999", 10101, 99991231},
		{"2004-02-29", "2004-02-29", 20040229, 20040229},
	} {
		a, b, err := (EventTime{Start: tt.start, End: tt.end, Approximate: true}).bounds()
		if err != nil || a != tt.lo || b != tt.hi {
			t.Errorf("%v: %d..%d %v", tt, a, b, err)
		}
	}
	for _, e := range []EventTime{{Start: "1900-02-29"}, {End: "1800-13"}, {Start: "0000"}, {Start: "1"}, {End: "2026-2"}, {Start: "2026-06-02", End: "2026-06-01"}} {
		if _, _, err := e.bounds(); err == nil {
			t.Errorf("accepted invalid date %s", e)
		}
	}
}

func TestTemporalConstraints(t *testing.T) {
	ok := []Judgment{judgment("ai", "accept", "source")}
	ev := func(id, start, end string) Event {
		return Event{ID: id, Source: &Citation{}, EventTime: EventTime{Start: start, End: end}, History: ok}
	}
	events := []Event{ev("a", "1750", "1755"), ev("b", "1751", "1753"), ev("c", "1785", "1785"), ev("d", "", "")}
	link := func(from, kind, to string) TemporalLink {
		return TemporalLink{From: from, Kind: kind, To: to, History: ok}
	}
	out, active, err := chronology(events, []TemporalLink{link("b", "during", "a"), link("b", "overlaps", "a"), link("a", "after", "d"), link("b", "before", "c")}, true)
	if err != nil || len(out) != 4 || out[0].ID != "d" || out[0].Start != "" || len(active) != 4 {
		t.Fatal(out, active, err)
	}
	for _, links := range [][]TemporalLink{
		{link("a", "during", "b")}, {link("c", "overlaps", "a")}, {link("a", "after", "c")},
		{link("a", "before", "d"), link("d", "before", "a")},
		{link("c", "before", "d"), link("d", "before", "a")},
		{link("a", "before", "missing")},
	} {
		if _, _, err := chronology(events, links, true); err == nil {
			t.Errorf("accepted invalid links %+v", links)
		}
	}
	g := temporalGroup{Events: events[:1]}
	g.Events[0].Confidence = "medium"
	if err := g.review([]byte(`{"verdicts":[{"id":"a","decision":"accept","reason":"guess"}]}`)); err == nil {
		t.Error("automatically accepted uncertain event")
	}
}

func TestReconcileGuards(t *testing.T) {
	g := reconcileGroup{Subject: "shared", Left: []ReconcileFact{{ID: "a"}}, Right: []ReconcileFact{{ID: "b"}}}
	for _, reply := range []string{
		`{"assessments":[]}`,
		`{"assessments":[{"id":"a","matches":[]},{"id":"a","matches":[]}]}`,
		`{"assessments":[{"id":"a","matches":[{"other":"unknown","kind":"compatible","confidence":"high","reason":"outside"}]}]}`,
		`{"assessments":[{"id":"a","matches":[{"other":"b","kind":"conflict","confidence":"medium","reason":"unclear"}]}]}`,
		`{"assessments":[{"id":"a","matches":[{"other":"b","kind":"changed","confidence":"high","reason":"x"},{"other":"b","kind":"conflict","confidence":"high","reason":"y"}]}]}`,
	} {
		if err := g.assess([]byte(reply)); err == nil {
			t.Errorf("accepted invalid assessment %s", reply)
		}
	}
	if err := g.assess([]byte(`{"assessments":[{"id":"a","matches":[{"other":"b","kind":"changed","confidence":"high","reason":"new period"}]}]}`)); err != nil || len(g.cases) != 1 {
		t.Fatal(err)
	}
}

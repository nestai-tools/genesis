package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestTemporalDiscoveryParallelGroups(t *testing.T) {
	v := &View{base: "source", timeProfiles: []string{"grants"}}
	for i := range 40 {
		c := &Citation{Block: i + 1}
		c.DocumentID = fmt.Sprint(i / 20)
		c.Quote = "deadline in the rules"
		id := fmt.Sprint(i)
		year := ""
		if i%2 == 1 {
			year = "2026"
		}
		v.Events = append(v.Events, Event{ID: id, EventTime: EventTime{Artifact: "item" + id, Axis: "valid", Start: year, End: year}, Source: c, History: []Judgment{judgment("ai", "accept", "excerpt")}})
	}
	in := timeDiscoveryInput{v.timeProfiles, v.eventMap(), nil, v.timeGroups()}
	run := func(_ context.Context, task Task) (json.RawMessage, error) {
		_, input, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var g timeGroup
		if err := json.Unmarshal([]byte(input), &g); err != nil {
			return nil, err
		}
		if !slices.Equal(g.Profiles, []string{"grants"}) {
			return nil, fmt.Errorf("missing active profiles")
		}
		if g.Stage == "temporal-discovery-review" {
			return json.Marshal(map[string]any{"verdicts": []any{map[string]string{"id": g.Findings[0].ID, "decision": "accept", "reason": "Grounded"}}})
		}
		return json.Marshal(map[string]any{"findings": []any{map[string]any{"kind": "narrower", "events": []string{g.Events[0].ID, g.Events[1].ID}, "label": "Window", "start": "", "end": "2026", "confidence": "high", "reason": "Deadline"}}})
	}
	res, task, err := in.run(t.Context(), t.TempDir(), SynthesisHeader{Snapshot: v.timeDiscoveryKey()}, WorkflowOptions{Workers: 4}, run)
	if err != nil || task != nil {
		t.Fatal(task, err)
	}
	r := res.(*TemporalDiscoveryReport)
	if len(in.groups) < 2 || len(r.Findings) != len(in.groups) {
		t.Fatal(in.groups, r.Findings)
	}
	if err := v.checkTimeDiscovery(r); err != nil {
		t.Fatal(err)
	}
	v.TemporalDiscovery = r
	v.prepareReviewHints()
	hint := v.reviewHints[len(v.Events)]
	if len(hint.artifacts) != 2 || len(hint.sources) != 2 || v.Events[0].End != "" {
		t.Fatal(hint)
	}
}

func TestDiscoveryDateProofAndGlobalConstraints(t *testing.T) {
	ok := []Judgment{judgment("ai", "accept", "excerpt")}
	events := map[string]Event{}
	for i, year := range []string{"", "1999", "2004", "2004", ""} {
		id := string(rune('a' + i))
		events[id] = Event{ID: id, EventTime: EventTime{Artifact: "entity-" + id, Start: year, End: year, Axis: "event"}, Source: &Citation{}, History: ok}
	}
	finding := func(kind string, ids ...string) TemporalFinding {
		return TemporalFinding{Kind: kind, Events: ids, Label: "Conclusion", Reason: "Quotes", Confidence: "high", History: ok}
	}
	narrower := finding("narrower", "a", "b", "c")
	narrower.Start, narrower.End = "1999", "2004"
	a, err := narrower.check(events)
	if err != nil || !slices.Equal(a, []string{"entity-a", "entity-b", "entity-c"}) {
		t.Fatal(a, err)
	}
	for _, bad := range []TemporalFinding{finding("before", "a", "a"), finding("same_event", "b", "missing"), finding("thread", "b"), finding("before", "a", "b", "c")} {
		if _, err := bad.check(events); err == nil {
			t.Fatal(bad)
		}
	}
	for _, year := range []string{"2001", "1999-01-01", "1998", "2005", "0"} {
		bad := narrower
		bad.Start = year
		if _, err := bad.check(events); err == nil {
			t.Fatal("unjustified narrowing", year)
		}
	}
	bad := narrower
	bad.Events = []string{"b", "c"}
	if _, err := bad.check(events); err == nil {
		t.Fatal("widened a source interval")
	}
	link := TemporalLink{From: "a", Kind: "before", To: "e", History: ok}
	check := func(want bool, fs ...TemporalFinding) {
		t.Helper()
		if err := consistentFindings(events, []TemporalLink{link}, fs); (err == nil) != want {
			t.Fatal(fs, err)
		}
	}
	check(true, narrower, finding("before", "b", "a"), finding("same_event", "c", "d"), finding("thread", "a", "b", "d"))
	check(false, finding("same_event", "b", "c"))
	check(false, finding("before", "e", "a"))
	check(false, finding("same_event", "e", "a"))
	check(false, finding("before", "c", "a"), finding("after", "b", "e"))
	check(false, finding("same_event", "c", "d"), finding("before", "c", "d"))
	if events["a"].Start != "" {
		t.Fatal("base date changed")
	}
	if finding("before", "a", "c").key() != finding("after", "c", "a").key() || finding("conflict", "b", "c").key() != finding("conflict", "c", "b").key() {
		t.Fatal("duplicate inference identities")
	}
}

func TestTemporalDiscoveryGroups(t *testing.T) {
	v := &View{base: "source", timeProfiles: []string{"legal", "literature"}}
	for i := range 80 {
		c := &Citation{Block: i + 1}
		c.DocumentID = fmt.Sprint(i / 40)
		a, label := fmt.Sprint(i), ""
		if i%2 == 0 {
			a = "character"
		}
		if i == 3 || i == 75 {
			label = "testament"
		}
		v.Events = append(v.Events, Event{ID: fmt.Sprint(i), EventTime: EventTime{Artifact: a, Label: label}, Source: c})
	}
	groups := v.timeGroups()
	slices.Reverse(v.Events)
	if !reflect.DeepEqual(groups, v.timeGroups()) {
		t.Fatal("unstable order")
	}
	byArtifact, byWord := false, false
	for _, g := range groups {
		if len(g.Events) > timeWindow || len(g.Events) < 2 || !slices.Equal(g.Profiles, v.timeProfiles) {
			t.Fatal(g)
		}
		var same, word int
		for _, c := range g.Events {
			if c.Artifact == "character" && (c.ID == "0" || c.ID == "40") {
				same++
			}
			if c.Label == "testament" {
				word++
			}
		}
		byArtifact = byArtifact || same == 2
		byWord = byWord || word == 2
	}
	if !byWord || !byArtifact {
		t.Fatal(byWord, byArtifact)
	}
	key := v.timeDiscoveryKey()
	v.TimeLinks = []TemporalLink{{ID: "order"}}
	if key == v.timeDiscoveryKey() {
		t.Fatal("stale temporal links reused")
	}
	key = v.timeDiscoveryKey()
	v.timeProfiles = []string{"grants"}
	if key == v.timeDiscoveryKey() {
		t.Fatal("stale profile reused")
	}
}

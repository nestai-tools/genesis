package analysis

import (
	"fmt"
	"testing"
)

func TestComparisonMeanings(t *testing.T) {
	old := &DeltaClaim{ID: "old", claimKey: claimKey{Subject: "a", Predicate: "mieszka", Value: "Toruń"}}
	next := &DeltaClaim{ID: "next", claimKey: claimKey{Subject: "a", Predicate: "miejsce zamieszkania", Value: "Toruń"}}
	for _, tc := range []struct {
		after        []*DeltaClaim
		answer, want string
	}{
		{nil, "", "AssertionInvalidated"},
		{[]*DeltaClaim{next}, "equivalent", "Reworded"},
		{[]*DeltaClaim{next}, "uncertain", "ReviewRequired"},
		{[]*DeltaClaim{old}, "", ""},
	} {
		c := comparison{Before: []*DeltaClaim{old}, After: tc.after}
		jobs := c.jobs()
		if tc.answer != "" {
			if len(jobs) != 1 {
				t.Fatal(jobs)
			}
			if err := jobs[0].apply([]byte(fmt.Sprintf(`{"reviews":[{"id":"old","matches":[{"other":"next","kind":"%s","reason":"Sens wypowiedzi."}]}]}`, tc.answer))); err != nil {
				t.Fatal(err)
			}
		} else if len(jobs) > 0 {
			t.Fatal("unnecessary model calls")
		}
		ops := c.operations(jobs)
		if tc.want == "" && len(ops) != 0 || tc.want != "" && (len(ops) != 1 || ops[0].Kind != tc.want) {
			t.Fatalf("expected %q, got %+v", tc.want, ops)
		}
	}
}

func TestDeltaIndependentOfOtherDocuments(t *testing.T) {
	inv := inventory{
		current:  map[string]*DocumentStatus{"a": {Revision: 4, KnowledgeRevision: 4}, "b": {Revision: 1, KnowledgeRevision: 1, SHA: "other"}},
		editions: map[string]map[int]string{"a": {1: "first", 2: "old", 4: "new"}, "b": {1: "other"}},
	}
	add := func(id, doc, sha, value string, rev int) {
		inv.graph.Evidence = append(inv.graph.Evidence, evidence{ID: id, DocumentID: doc, Revision: rev, SourceSHA: sha})
		inv.graph.Assertions = append(inv.graph.Assertions, assertion{ID: "a" + id, Subject: "shared", Predicate: "name", Value: value, Evidence: id})
	}
	add("1", "a", "first", "original", 1)
	add("2", "a", "old", "before", 2)
	add("3", "a", "new", "after", 4)
	c, err := inv.comparison("a", 0, 0)
	if err != nil || c.From != 2 || c.To != 4 || len(c.jobs()) != 1 {
		t.Fatal(c, err)
	}
	add("4", "b", "other", "before", 1)
	add("5", "b", "other", "conflicting", 1)
	again, err := inv.comparison("a", 0, 0)
	if err != nil || again.key() != c.key() || again.estimate() != c.estimate() || len(again.jobs()) != 1 {
		t.Fatal(again, err)
	}
	earlier, err := inv.comparison("a", 0, 2)
	if err != nil || earlier.From != 1 || earlier.To != 2 || len(earlier.Before) != 1 || earlier.Before[0].ID != "a1" {
		t.Fatal(earlier, err)
	}
}

func TestComparisonRejectsUnsupportedMatches(t *testing.T) {
	j := comparisonJob{Mode: "revisions",
		Left:  []*DeltaClaim{{ID: "a", claimKey: claimKey{Subject: "1", Target: "2"}}},
		Right: []*DeltaClaim{{ID: "b", claimKey: claimKey{Subject: "1", Target: "3"}}}}
	for _, kind := range []string{"changed", "equivalent", "conflict"} {
		if err := j.apply([]byte(fmt.Sprintf(`{"reviews":[{"id":"a","matches":[{"other":"b","kind":"%s","reason":"test"}]}]}`, kind))); err == nil {
			t.Fatal(kind)
		}
	}
}

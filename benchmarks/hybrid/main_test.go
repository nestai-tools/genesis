package main

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

func TestPlansMatchQuestionSet(t *testing.T) {
	raw, err := os.ReadFile("../markdown/grieg.json")
	if err != nil {
		t.Fatal(err)
	}
	var questions []question
	if err := json.Unmarshal(raw, &questions); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile("results/grieg-plans.gfb")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []replayCase
	if err := wire.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	if len(fixtures) != len(questions) || len(fixtures) != 20 {
		t.Fatal("replay inputs must cover all 20 questions")
	}
	for i, f := range fixtures {
		if f.Question != questions[i].Q {
			t.Fatalf("plan %d does not match question", i+1)
		}
		plan, err := wire.Marshal(f.Plan)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = analysis.ParseHybridPlan(plan); err != nil {
			t.Fatalf("plan %d: %v", i+1, err)
		}
		for _, a := range f.Cited {
			if a.Doc == "" || a.Block < 1 {
				t.Fatalf("bad address for question %d", i+1)
			}
		}
	}
}

func TestEvidenceScoring(t *testing.T) {
	q := question{Evidence: []map[string][]int{{"abc": {2, 5}, "def": {4}}, {"xyz": {5}}}}
	a := address{"SRC-abcde", 2}
	b := address{"SRC-xyzab", 5}
	c := address{"SRC-def", 4}
	if coverage(q, []address{a, c, c}) != 1 || coverage(q, []address{a, b}) != 2 || coverage(q, []address{{"SRC-abcde", 3}}) != 0 {
		t.Fatal("count independent groups, not matching rows")
	}
	if missing([]address{a, a, b}, []address{b}) != 2 {
		t.Fatal("two distinct quotes can have the same source address")
	}
	if addressesDigest([]address{a, b}) == addressesDigest([]address{b, a}) {
		t.Fatal("rank must affect digest")
	}
}

package analysis

import (
	"testing"
)

func TestCheckCoverageAndDistinctRelations(t *testing.T) {
	tracker := startProgress(WithProgress(t.Context(), func(Progress) {}), t.TempDir(), false)
	tracker.stage([]Step{{Action: "knowledge.crosscheck"}})
	ctx := tracker.task(t.Context(), 0)
	plan := CheckPlan{
		Documents:      []CheckDocument{{Blocks: []InputBlock{{Text: "abc"}}}, {Blocks: []InputBlock{{Text: "defg"}}}},
		Groups:         [][]artifact{{{ID: "a"}, {ID: "b"}}, {{ID: "c"}}},
		knownRelations: map[relationKey]bool{{"a", "knows", "b"}: true},
	}
	report := plan.reporter(ctx)
	check := func() CheckProgress { return tracker.snapshot.Tasks[0].Check }
	rel := Finding{Kind: "relation", Artifact: "b", Predicate: "knows", Target: "a"}
	report(1, plan.Documents[0].Blocks, []Finding{{Kind: "relation", Artifact: "a", Predicate: "knows", Target: "b"}, rel})
	report(1, []InputBlock{{Text: "def"}}, []Finding{rel, {Kind: "conflict"}})
	if check().Checked != 0 {
		t.Fatal("missing last part", check())
	}
	report(2, plan.Documents[1].Blocks, nil)
	report(2, plan.Documents[0].Blocks, nil)
	if check().Checked != 1 {
		t.Fatal(check())
	}
	report(1, []InputBlock{{Text: "g"}}, []Finding{{Kind: "ambiguous"}})
	if check() != (CheckProgress{Artifacts: 3, Checked: 3, NewRelations: 1, Findings: 5, Conflicts: 1, Ambiguous: 1}) {
		t.Fatal(check())
	}
}

func TestSnapshotDoesNotAccumulateOrCrossRevisions(t *testing.T) {
	base := WorkspaceStatus{Documents: []DocumentStatus{
		{ID: "book", Revision: 2, StructureSHA: "v2"},
		{ID: "ready", Revision: 1, KnowledgeRevision: 1, Extracted: Counts{Artifacts: 5}},
	}}
	p := &Progress{Stage: "analyze.knowledge", Tasks: []TaskProgress{
		{ID: "book", Revision: 2, StructureSHA: "v2", Extracted: Counts{Artifacts: 3}},
		{ID: "ready", Revision: 1, Extracted: Counts{Artifacts: 5}},
	}}
	live := base.WithProgress(p).WithProgress(p)
	if live.Extracted.Artifacts != 8 || base.Documents[0].Extracted.Artifacts != 0 {
		t.Fatal(live, base)
	}
	p.Tasks[0].StructureSHA = "old"
	if live.WithProgress(p).Extracted.Artifacts != 5 {
		t.Fatal("stale structure counted")
	}
	p.Tasks[0].StructureSHA = "v2"
	p.Tasks[0].Revision = 1
	if live.WithProgress(p).Extracted.Artifacts != 5 {
		t.Fatal("stale revision counted")
	}
}

func TestReviewCorrectionReplacesPreviousCounts(t *testing.T) {
	r := ReviewProgress{Candidates: 1}
	first := Decision{Incoming: "a", Target: "b", Confidence: "high"}
	r.count(first, 1)
	r.count(first, -1)
	r.count(Decision{Incoming: "a", Target: "a", Confidence: "medium"}, 1)
	if r != (ReviewProgress{Candidates: 1, Reviewed: 1, Uncertain: 1}) {
		t.Fatal(r)
	}
}

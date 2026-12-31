package analysis

import (
	"testing"
)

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

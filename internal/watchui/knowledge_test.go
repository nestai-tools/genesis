package watchui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/nestai-tools/genesis/analysis"
)

func TestLiveKnowledgeRows(t *testing.T) {
	s := fixture(1)
	s.Progress.Stage = "analyze.knowledge"
	s.Progress.Tasks[0].Revision = 2
	s.Progress.Tasks[0].Extracted = analysis.Counts{Artifacts: 5305, Mentions: 13233, Assertions: 8624, Relations: 8264, Evidence: 8981}
	s.Counts = analysis.Counts{Artifacts: 999, Mentions: 100, Assertions: 24, Relations: 90, Evidence: 100}
	s = s.WithProgress(s.Progress)
	for _, width := range []int{32, 46, 73, 74, 78, 100, 120} {
		plain := strings.Join(KnowledgeRows(s, width, false), "\n")
		if strings.Contains(plain, "\x1b") {
			t.Fatal(plain)
		}
		rows := KnowledgeRows(s, width, true)
		if ansi.Strip(strings.Join(rows, "\n")) != plain {
			t.Fatal("different plain and TUI numbers")
		}
		for _, row := range rows {
			if ansi.StringWidth(row) > width {
				t.Fatal(width, row)
			}
		}
		for _, want := range []string{"KNOWLEDGE", "EXTRACTED", "APPROVED", "5 305", "13 233", "8 624", "8 264", "8 981", "999", "active evidence"} {
			if !strings.Contains(plain, want) {
				t.Fatal(plain)
			}
		}
	}
	var surface Surface
	if err := surface.Apply(surface.Snapshot(s, time.Now())); err != nil {
		t.Fatal(err)
	}
	next := *s.Progress
	next.Tasks = []analysis.TaskProgress{{ID: "secret-a", Revision: 2, Extracted: analysis.Counts{Artifacts: 5310}}}
	if err := surface.Apply(surface.Snapshot(s.WithProgress(&next), time.Now())); err != nil {
		t.Fatal(err)
	}
	if surface.Data.State.Extracted.Artifacts != 5310 || !strings.Contains(surface.Data.Activity[0].Text, "+5 extracted") {
		t.Fatal(surface.Data)
	}
}

func TestHierarchyKnowledgeRows(t *testing.T) {
	s := analysis.WorkspaceStatus{Hierarchy: &analysis.HierarchyAudit{Checked: 227, Direct: 113, Inferred: 3, Missing: 111, Groups: 0}}
	lines := strings.Join(KnowledgeRows(s, 100, false), "\n")
	if !strings.Contains(lines, "116/227 linked") || !strings.Contains(lines, "111 missing") || !strings.Contains(lines, "0 pending groups") {
		t.Fatal(lines)
	}
}

func TestKnowledgeStageDetails(t *testing.T) {
	s := fixture(1)
	task := &s.Progress.Tasks[0]
	text := func() string { return strings.Join(KnowledgeRows(s, 120, false), "\n") }
	s.Progress.Stage = "knowledge.crosscheck"
	task.Check = analysis.CheckProgress{Artifacts: 30, Checked: 20, Findings: 12, NewRelations: 5, Conflicts: 4, Ambiguous: 3}
	for _, want := range []string{"20/30 checked", "5 new relations", "4 conflicts", "3 ambiguous"} {
		if !strings.Contains(text(), want) {
			t.Fatal(text())
		}
	}
	s.Progress.Stage = "knowledge.review"
	task.Review = analysis.ReviewProgress{Candidates: 12, Reviewed: 10, Merges: 8, Uncertain: 1, Automatic: 1, Reused: 3}
	for _, want := range []string{"10/12 candidates reviewed", "8 merges", "1 uncertain", "1 kept by rules", "3 reused"} {
		if !strings.Contains(text(), want) {
			t.Fatal(text())
		}
	}
	s.Progress.Stage = "knowledge.discover"
	task.Discovery = analysis.DiscoveryProgress{ReusedComparisons: 7}
	if !strings.Contains(text(), "7 comparisons reused") {
		t.Fatal(text())
	}
	s.Progress.Stage = "knowledge.temporal"
	task.Synthesis = analysis.SynthesisProgress{ReusedWindows: 2, ReusedVerdicts: 12}
	if !strings.Contains(text(), "2 windows reused") || !strings.Contains(text(), "12 verdicts reused") {
		t.Fatal(text())
	}
	s.Status = "ready"
	s.Progress = nil
	s.Counts.Artifacts = 321
	if !strings.Contains(text(), "321 unique artifacts") {
		t.Fatal(text())
	}
}

func TestGlobalHierarchyProgress(t *testing.T) {
	s := fixture(1)
	p := s.Progress
	p.Stage = "knowledge.structural-discovery"
	p.Tasks = []analysis.TaskProgress{{Synthesis: analysis.SynthesisProgress{GlobalItems: 273, PageImages: 3, ReusedPaths: 12}}}
	if !strings.Contains(progressStage(p), "273 items") {
		t.Fatal(progressStage(p))
	}
	p.Tasks[0].Synthesis.GlobalChanges = 4
	if !strings.Contains(progressStage(p), "verification · 4 changes") {
		t.Fatal(progressStage(p))
	}
	lines := strings.Join(KnowledgeRows(s, 120, false), "\n")
	if !strings.Contains(lines, "4 proposed changes") || !strings.Contains(lines, "3 page images") || !strings.Contains(lines, "12 paths reused") {
		t.Fatal(lines)
	}
}

package analysis_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nestai-tools/genesis/analysis"
)

func TestReadProgress(t *testing.T) {
	root := t.TempDir()
	if p, err := analysis.ReadProgress(root); err != nil || p != nil {
		t.Fatal(p, err)
	}
	dir := filepath.Join(root, ".genesis", "runs", "old")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(dir, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "progress.json"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(dir, fmt.Sprintf(`{"phase":"running","updated":%q,"cache_by_response":{"sections":4},"validated_batches":4,"structure_batches_total":12}`, time.Now().Format(time.RFC3339)))
	p, err := analysis.ReadProgress(root)
	if err != nil || p == nil || p.RunID != "old" || p.Phase != "running" || p.Stage != "analyze.structure" || p.Tasks[0].Done != 4 || p.Tasks[0].Total != 12 {
		t.Fatal(p, err)
	}
	write(filepath.Join(root, ".genesis"), `{"phase":"running","run_id":"new","updated_at":"2000-01-01T10:00:00Z"}`)
	p, err = analysis.ReadProgress(root)
	if err != nil || p == nil || p.RunID != "new" || p.Phase != "stale" {
		t.Fatal(p, err)
	}
}

func TestSupervisedStageTransition(t *testing.T) {
	root := sample(t, example)
	if _, err := analysis.Analyze(t.Context(), root, analysis.Options{ID: "book", Stage: "structure", Settings: analysis.Settings{Provider: "host"}}, workflowModel); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".genesis", "runs", "one")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(n int) {
		body := fmt.Sprintf(`{"phase":"running","updated":%q,"cache_by_response":{"sections":1,"artifacts":%d},"structure_published":1,"validated_batches":%d,"structure_batches_total":1}`, time.Now().Format(time.RFC3339), n, n+1)
		if err := os.WriteFile(filepath.Join(dir, "progress.json"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(0)
	start := time.Now().UTC().Truncate(time.Second).Add(-5 * time.Minute)
	log := fmt.Sprintf("%s irrelevant line\n", start.Format(time.RFC3339))
	for i, n := range []int{0, 1, 1} {
		log += fmt.Sprintf(`%s {"cache_by_response":{"sections":1,"artifacts":%d},"structure_published":1,"structure_batches_total":1}`+"\n", start.Add(time.Duration(i)*time.Minute).Format(time.RFC3339), n)
	}
	if err := os.WriteFile(filepath.Join(dir, "run.log"), []byte(log), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := analysis.Status(t.Context(), root)
	if err != nil || s.Progress == nil || s.Progress.Stage != "analyze.knowledge" || s.Progress.Tasks[0].Done != 0 || s.Progress.Tasks[0].Total != 1 {
		t.Fatal(s.Progress, err)
	}
	write(1)
	p, err := s.LiveProgress(root)
	if err != nil || p == nil || p.Tasks[0].Done != 1 || p.Tasks[0].Total != 1 {
		t.Fatal(p, err)
	}
	if !p.StageStarted.Equal(start) || !p.LastBatchAt.Equal(start.Add(time.Minute)) {
		t.Fatalf("incorrect supervised timestamps: %+v", p)
	}
}

func TestReadLegacyMergeChecks(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".genesis"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, stage, review, cells       string
		retries, wantRetries, wantChecks int
		wantCells                        string
	}{
		{"old active", "knowledge.review", `"candidates":25,"reviewed":25`, "dcdd!", 3, 1, 2, "dcddr"},
		{"old cached", "knowledge.review", `"candidates":25,"reviewed":25`, "dcccb", 4, 2, 2, "dcccb"},
		{"all first choices reused", "knowledge.review", `"candidates":25,"reviewed":25,"reused_decisions":25,"rechecks":2`, "cr", 0, 0, 2, "cr"},
		{"new genuine retry", "knowledge.review", `"candidates":25,"reviewed":25,"rechecks":2`, "dcdd!", 3, 3, 2, "dcdd!"},
		{"first pass", "knowledge.review", `"candidates":25,"reviewed":24`, "dc!", 2, 2, 0, "dc!"},
		{"unrelated", "knowledge.discover", `"candidates":25,"reviewed":25`, "dcdd!", 3, 3, 0, "dcdd!"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := len(tc.cells)
			data := fmt.Sprintf(`{"stage":%q,"tasks":[{"total_batches":%d,"validated_batches":%d,"batches":%q,"active":[{"batch":%d}],"retries":%d,"review":{%s}}]}`, tc.stage, n, n-1, tc.cells, n, tc.retries, tc.review)
			if err := os.WriteFile(filepath.Join(root, ".genesis", "progress.json"), []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			p, err := analysis.ReadProgress(root)
			if err != nil {
				t.Fatal(err)
			}
			task := p.Tasks[0]
			if task.Retries != tc.wantRetries || task.Review.Rechecks != tc.wantChecks || task.Cells != tc.wantCells || (p.MergeReview() != nil) != (tc.wantChecks > 0) || task.Rechecked() != max(0, tc.wantChecks-1) {
				t.Fatal(task)
			}
		})
	}
}

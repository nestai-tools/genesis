package analysis_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/projection/indexes"
)

func TestOfflineProcessingNeverSchedulesExternalIndexes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // independent of the installed full-mode configuration
	ctx := t.Context()
	t.Setenv("GENESIS_INDEX_ENV", filepath.Join(t.TempDir(), "absent"))
	root := sample(t, example)
	space, err := indexes.Space(root)
	if err != nil {
		t.Fatal(err)
	}
	old := indexes.State{Generation: "published", Space: space, Backend: "neo4j", Format: indexes.Format, Phase: "accepted"}
	raw, _ := wire.Marshal(old)
	path := filepath.Join(root, indexes.Receipt)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	plan, err := analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil || plan.IndexPhase != "" {
		t.Fatal(plan.IndexPhase, err)
	}
	if _, pending, err := analysis.IndexTarget(root); err != nil || pending {
		t.Fatal("plan must not enqueue work", err)
	}
	for _, step := range plan.Steps {
		if step.Action == "project.indexes" {
			t.Fatal("scheduled external indexes")
		}
	}
	r, err := analysis.Process(ctx, root, analysis.ProcessOptions{}, workflowModel)
	if err != nil || r.Status != "complete" || r.State.IndexPhase != "" {
		t.Fatal(r.Status, r.State.IndexPhase, err)
	}
	if _, p, err := analysis.IndexTarget(root); err != nil || p {
		t.Fatal("process must not enqueue external indexes", err)
	}
	if got, err := analysis.RetrieveMarkdown(ctx, root, "Alicja", 10); err != nil || len(got.Hits) == 0 || got.Hits[0].Draft {
		t.Fatal(got, err)
	}
	if err := analysis.RefreshIndexes(ctx, root); err != nil {
		t.Fatal(err)
	}
	if b, p, err := analysis.IndexTarget(root); err != nil || !p || b != "neo4j" {
		t.Fatal(b, p, err)
	}
	if _, err := analysis.ExploreGraph(ctx, root, indexes.GraphOptions{Query: "Kot"}, false); err == nil {
		t.Fatal("graph silently fell back")
	}
	if q, err := analysis.Retrieve(ctx, root, "Alicja", 10, false); err != nil || len(q.Hits) == 0 {
		t.Fatal(q, err)
	}
	if r, err := genesis.Services(ctx, "sync", "", 0); err != nil || len(r.Pending) != 1 || len(r.Synced) != 0 {
		t.Fatal(r, err)
	}
	if r, err := analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{Status: true}); err != nil || r.Status != "deferred" {
		t.Fatal(r, err)
	}
	if _, err = analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{}); err == nil {
		t.Fatal("explicit build must fail offline")
	}
	if string(read(t, path)) != string(raw) {
		t.Fatal("receipt changed while offline")
	}
	if _, err = analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{Disable: true}); err != nil {
		t.Fatal(err)
	}
	if b, p, err := analysis.IndexTarget(root); err != nil || p || b != "" {
		t.Fatal(b, p, err)
	}
}

func TestPendingIndexesRespectBindingAndCancellation(t *testing.T) {
	root := sample(t, example)
	t.Setenv("GENESIS_INDEX_ENV", filepath.Join(t.TempDir(), "absent"))
	if err := os.WriteFile(filepath.Join(root, ".genesis/index-pending.json"), []byte(`{"workspace_id":"foreign","backend":"neo4j"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if b, p, err := analysis.IndexTarget(root); err != nil || p || b != "" {
		t.Fatal("foreign binding", b, p, err)
	}
	if err := analysis.QueueIndexes(root, "neo4j"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := analysis.RefreshIndexes(ctx, root); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/projection"
	"github.com/nestai-tools/genesis/projection/indexes"
)

func releaseFixture(t *testing.T) string {
	t.Helper()
	root := sample(t, example)
	modelRun(t, root, "book", "structure", sections)
	proposal := modelRun(t, root, "book", "knowledge", knowledge)
	if _, err := analysis.ReviewChange(t.Context(), root, proposalID(proposal), true, nil); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestProjectionActionsAndConcurrentCommit(t *testing.T) {
	ctx := t.Context()
	root := releaseFixture(t)
	in := genesis.Input{Root: root, Name: "knowledge", Plan: true}
	run := func(action string) any {
		t.Helper()
		value, err := genesis.Invoke(ctx, "project."+action, in, nil)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	if len(run("list").([]projection.Descriptor)) != 3 {
		t.Fatal("missing definitions")
	}
	if run("status").(projection.Report).Status != "unpublished" {
		t.Fatal("unexpected initial release")
	}
	if run("build").(projection.Report).Status != "plan" {
		t.Fatal("plan")
	}
	if _, err := os.Stat(filepath.Join(root, "projections/runtime")); !os.IsNotExist(err) {
		t.Fatal("plan wrote files", err)
	}
	in.Plan = false
	first := run("build").(projection.Report)
	if first.Status != "published" || run("build").(projection.Report).Status != "current" {
		t.Fatal(first)
	}
	in.Path = "relations.json"
	read := run("read").(analysis.ProjectionRead)
	var links []analysis.Fact
	if json.Unmarshal([]byte(read.Content), &links) != nil || len(links) != 1 || links[0].Source == nil || links[0].Source.Quote == "" {
		t.Fatal(read)
	}
	if read.Origin.Definition.ID != "relations" || read.Generation != first.Published.Generation {
		t.Fatal(read)
	}
	defs := analysis.BuiltinProjections()
	original := defs[2].Build
	defs[2].Build = func(ctx context.Context, in projection.Input) (projection.Files, error) {
		_, err := genesis.Invoke(ctx, "add", genesis.Input{Root: root, ID: "book2", Path: filepath.Join(root, "extra.txt")}, nil)
		if err != nil {
			return nil, err
		}
		return original(ctx, in)
	}
	if err := os.WriteFile(filepath.Join(root, "extra.txt"), []byte("Another book"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := analysis.BuildProjections(ctx, root, projection.Runtime{Definitions: defs}, projection.Options{Target: "knowledge", Rebuild: true}, "none")
	if err == nil || !strings.Contains(err.Error(), "workspace changed") {
		t.Fatalf("expected stale publication error: %v", err)
	}
	status := run("status").(projection.Report)
	if status.Status != "stale" || status.Head == status.Published.Commit || run("read").(analysis.ProjectionRead).Generation != first.Published.Generation {
		t.Fatal(status)
	}
	if got := run("build").(projection.Report); got.Status != "published" || got.Published.Generation == first.Published.Generation {
		t.Fatal(got)
	}
}

func TestProjectionReleaseDatabases(t *testing.T) {
	if os.Getenv("GENESIS_TEST_INDEXES") != "1" {
		t.Skip("requires local deployment")
	}
	ctx := t.Context()
	root := releaseFixture(t)
	r := projection.Runtime{Definitions: analysis.BuiltinProjections()}
	opts := projection.Options{Target: "knowledge"}
	base, err := analysis.BuildProjections(ctx, root, r, opts, "none")
	if err != nil {
		t.Fatal(err)
	}
	// Each test workspace owns its own temporary namespace. Interruption
	// after both real adapters have validated must not change the active set.
	fail := true
	sentinel := errors.New("final adapter failed")
	checked := 0
	r.Materializers = []projection.Materializer{{
		ID: "test", Version: "1", Key: "test",
		Prepare: func(context.Context, projection.Files) (json.RawMessage, error) { return []byte("{}"), nil },
		Validate: func(context.Context, json.RawMessage) error {
			checked++
			if fail && checked == 2 {
				return sentinel
			}
			return nil
		},
		Discard: func(context.Context, json.RawMessage) error { return nil },
	}}
	if _, err = analysis.BuildProjections(ctx, root, r, opts, "both"); !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	if old, err := projection.OpenRelease(root, "knowledge"); err != nil || old.Generation != base.Published.Generation || len(old.Adapters) > 0 {
		t.Fatal(old.Generation, err)
	}
	fail = false
	next, err := analysis.BuildProjections(ctx, root, r, opts, "both")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"pgvector", "neo4j"} {
		var s indexes.State
		if err = json.Unmarshal(next.Published.Adapters[id].Data, &s); err != nil {
			t.Fatal(err)
		}
		db, err := indexes.Open(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		defer func() {
			if err := db.Drop(ctx, s); err != nil {
				t.Error(err)
			}
		}()
		if next.Actions["adapter:"+id] != "resume" {
			t.Fatal(next.Actions)
		}
	}
	got, err := analysis.ReadProjection(ctx, root, "knowledge", "", "Alicja", 4)
	if err != nil || len(got.Hits["pgvector"]) == 0 || len(got.Hits["neo4j"]) == 0 || got.Generation != next.Published.Generation {
		t.Fatal(err, got)
	}
	if _, err := os.Stat(filepath.Join(root, indexes.Receipt)); !os.IsNotExist(err) {
		t.Fatal("altered navigation generation", err)
	}
	again, err := analysis.BuildProjections(ctx, root, r, opts, "")
	if err != nil || again.Status != "current" {
		t.Fatal(again, err)
	}
}

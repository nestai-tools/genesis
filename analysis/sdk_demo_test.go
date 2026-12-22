package analysis_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/instance"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
	"github.com/nestai-tools/genesis/projection/indexes"
)

// Optional regression on the three-source Alice workspace. Only a temporary
// Git clone and its independent local database namespace are ever written.
func TestAliceProjectionSDK(t *testing.T) {
	source := os.Getenv("GENESIS_TEST_ALICE")
	if source == "" || os.Getenv("GENESIS_TEST_INDEXES") != "1" {
		t.Skip("requires a local Alice workspace and local indexes")
	}
	ctx := t.Context()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := filepath.Join(t.TempDir(), "alice")
	if msg, err := exec.CommandContext(ctx, "git", "clone", "--quiet", "--no-hardlinks", "--single-branch", "--", source, root).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, msg)
	}
	b, err := workspace.EnsureBinding(root)
	if err != nil || b.Space == "" || b.Space != b.InstanceID {
		t.Fatal("expected a fresh local space", err)
	}
	db, err := indexes.Open(ctx, "both")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	defer func() {
		clean, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		used, err := db.Inventory(clean)
		if err != nil {
			t.Error(err)
			return
		}
		for _, u := range used {
			if u.Space == b.Space && u.Generation != "" {
				if err := db.Retire(clean, u); err != nil {
					t.Error(err)
				}
			}
		}
	}()
	recipe, err := projection.ParseRecipe(read(t, "../docs/examples/projections/alicja.atlas.json"))
	if err != nil {
		t.Fatal(err)
	}
	// The clone may already contain the source workspace's published SDK atlas.
	recipe.ID = "test.locations"
	install := func() {
		raw, err := json.Marshal(recipe)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := analysis.ImportProjection(root, raw, analysis.InstallOptions{Migrate: true}); err != nil {
			t.Fatal(err)
		}
	}
	build := func(target string, rebuild bool) (projection.Report, indexes.State) {
		start := time.Now()
		r, err := analysis.BuildNamedProjection(ctx, root, projection.Options{Target: target, Rebuild: rebuild}, "neo4j", analysis.Settings{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var s indexes.State
		if err := json.Unmarshal(r.Published.Adapters["neo4j"].Data, &s); err != nil || s.Space != b.Space {
			t.Fatal(err, s)
		}
		t.Logf("%s %.3fs %v, %d/%d nodes and %d/%d edges reused, Markdown rendered %d reused %d, shared files %d", target, time.Since(start).Seconds(), r.Actions, r.Metrics["adapter:neo4j"].ReusedNodes, s.Nodes, r.Metrics["adapter:neo4j"].ReusedEdges, s.Edges, r.Metrics[target].MarkdownRendered, r.Metrics[target].MarkdownReused, r.SharedFiles)
		return r, s
	}
	install()
	_, full := build("knowledge", false)
	first, part := build(recipe.ID, false)
	if part.Nodes != 74 || part.Edges != 21 || full.Nodes <= part.Nodes || first.Metrics[recipe.ID].MarkdownRendered != 44 {
		t.Fatal(part)
	}
	tree, err := db.Explore(ctx, part, indexes.GraphOptions{Query: "Sala z drzwiami", Depth: 1, Branches: 10, Limit: 10, Direction: "both", Kind: "all"})
	if err != nil || tree.Root == nil || tree.Edges != 3 {
		t.Fatal(err, tree)
	}
	for _, child := range tree.Root.Children {
		if len(child.Sources) == 0 || child.Sources[0].Block == 0 || child.Sources[0].Path == "" {
			t.Fatal("missing proof")
		}
	}
	// Build the private view from the exact published tables. Evidence
	// appears on edges rather than as additional navigable objects.
	engine := instance.Engine{Root: root}
	if _, err := engine.Run(ctx, "create", instance.Request{ID: "sample", Name: recipe.ID}); err != nil {
		t.Fatal(err)
	}
	base, err := engine.Run(ctx, "graph.read", instance.Request{ID: "sample", Options: instance.Options{View: "base"}})
	if err != nil || len(base.Graph.Nodes) != 55 || len(base.Graph.Edges) != part.Edges {
		t.Fatal(err, base.Graph)
	}
	for _, edge := range base.Graph.Edges {
		if edge.Source == nil || edge.Source.Quote == "" {
			t.Fatal("missing instance proof", edge.ID)
		}
	}
	again, same := build(recipe.ID, false)
	if !again.InputReused || again.Status != "current" || same.Generation != part.Generation || again.Metrics[recipe.ID].MarkdownRendered != 0 {
		t.Fatal(again.Actions)
	}
	recipe.Version = "1.0.1"
	recipe.Outputs[0].Markdown = "atlas.md"
	install()
	layout, state := build(recipe.ID, false)
	if state.Generation != part.Generation || layout.SharedFiles != 3 || layout.Metrics[recipe.ID].MarkdownRendered != 0 {
		t.Fatal("layout invalidated graph or JSON", layout.Actions)
	}
	readRoom, err := analysis.ReadProjection(ctx, root, recipe.ID, "", "Sala z drzwiami", 5)
	if err != nil || len(readRoom.Hits["neo4j"]) == 0 || readRoom.Generation != layout.Published.Generation {
		t.Fatal(err, readRoom)
	}
	for i, neighbors := range [][]string{nil, {"Object", "Character"}, {"Object"}} {
		recipe.Version = fmt.Sprintf("1.0.%d", i+2)
		recipe.Graph.Neighbors = neighbors
		install()
		_, state = build(recipe.ID, false)
		if i > 0 && state.ReusedNodes == 0 {
			t.Fatal("no graph reuse", state)
		}
	}
	pinned, err := engine.Run(ctx, "graph.read", instance.Request{ID: "sample"})
	if err != nil || pinned.Generation != first.Published.Generation || len(pinned.Graph.Nodes) != len(base.Graph.Nodes) {
		t.Fatal("changed instance publication", err)
	}
	before, err := projection.OpenRelease(root, recipe.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, fresh := build(recipe.ID, true)
	after, err := projection.OpenRelease(root, recipe.ID)
	if err != nil || !maps.Equal(before.Files, after.Files) || state.Snapshot != fresh.Snapshot || state.Nodes != fresh.Nodes || state.Edges != fresh.Edges || fresh.ReusedNodes != 0 {
		t.Fatal("incremental results differ from rebuild", err)
	}
}

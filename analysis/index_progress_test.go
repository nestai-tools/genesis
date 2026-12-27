package analysis

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/nestai-tools/genesis/projection/indexes"
)

func TestIndexBuildProgress(t *testing.T) {
	for _, nested := range []bool{false, true} {
		root := t.TempDir()
		if err := os.Mkdir(filepath.Join(root, ".genesis"), 0700); err != nil {
			t.Fatal(err)
		}
		var frames []Progress
		ctx := WithProgress(t.Context(), func(p Progress) { frames = append(frames, p) })
		if nested {
			parent := startProgress(ctx, root, true)
			defer parent.close("complete")
			parent.stage([]Step{{Action: "project.indexes"}})
			ctx = parent.task(ctx, 0)
		}
		s := &indexes.State{Backend: "neo4j"}
		d := &indexes.Dataset{Nodes: make([]indexes.Node, 11), Edges: make([]indexes.Edge, 15)}
		ctx, finish, err := trackIndexBuild(ctx, root, s, d)
		if err != nil {
			t.Fatal(err)
		}
		p, err := ReadProgress(root)
		if err != nil || p.IndexBuild() == nil || p.IndexBuild().Phase != "preparing" || p.IndexBuild().TotalNodes != 11 || p.IndexBuild().TotalEdges != 15 {
			t.Fatal(p, err)
		}
		s.ReusedNodes, s.ReusedEdges = 5, 8
		d.GraphProgress(11, 10)
		p, err = ReadProgress(root)
		if err != nil || p.IndexBuild() == nil || p.IndexBuild().Nodes != 11 || p.IndexBuild().Edges != 10 || p.IndexBuild().TotalEdges != 15 || p.Tasks[0].Cells != "" || p.IndexBuild().ReusedNodes != 5 || p.IndexBuild().ReusedEdges != 8 {
			t.Fatal(p, err)
		}
		d.GraphProgress(11, 15)
		d.Validating()
		if frames[len(frames)-1].IndexBuild().Phase != "validating" {
			t.Fatal(frames)
		}
		reportTask(ctx, func(p *TaskProgress) { p.Indexing.Phase = "publishing" })
		finish(true)
		p, err = ReadProgress(root)
		want := "complete"
		if nested {
			want = "running"
		}
		if err != nil || p.IndexBuild() == nil || p.Phase != want || p.IndexBuild().Phase != "published" || !p.Tasks[0].Finished {
			t.Fatal(p, err)
		}
		for _, frame := range frames {
			if frame.RunID != p.RunID {
				t.Fatal("nested build replaced run")
			}
		}
	}
}

func TestIndexBuildInterrupted(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		root := t.TempDir()
		if err := os.Mkdir(filepath.Join(root, ".genesis"), 0700); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		d := new(indexes.Dataset)
		_, finish, err := trackIndexBuild(ctx, root, &indexes.State{Backend: "neo4j"}, d)
		if err != nil {
			t.Fatal(err)
		}
		d.GraphProgress(0, 0)
		want := "failed"
		if cancelled {
			cancel()
			want = "stopped"
		}
		finish(false)
		cancel()
		p, err := ReadProgress(root)
		if err != nil || p.IndexBuild() == nil || p.Phase != want || p.IndexBuild().Phase != "graph" || p.Tasks[0].Cells != "" || p.Tasks[0].Finished {
			t.Fatal(p, err)
		}
	}
}

func TestReadProgressIgnoresRetiredPublication(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".genesis"), 0700); err != nil {
		t.Fatal(err)
	}
	raw := `{"stage":"project.indexes","phase":"complete","tasks":[{"indexing":{"backend":"both","phase":"published","entries":47}}]}`
	if err := os.WriteFile(filepath.Join(root, ".genesis", "progress.json"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	if progress, err := ReadProgress(root); err != nil || progress != nil {
		t.Fatal(progress, err)
	}
}

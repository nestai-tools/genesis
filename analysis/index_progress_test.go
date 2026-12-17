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
		s := &indexes.State{Backend: "both", Entries: 7, Reused: 2}
		d := &indexes.Dataset{Nodes: make([]indexes.Node, 11), Edges: make([]indexes.Edge, 15)}
		ctx, finish, err := trackIndexBuild(ctx, root, s, d)
		if err != nil {
			t.Fatal(err)
		}
		d.Progress(0, 2)
		s.Embedded = 3
		d.Progress(1, 2)
		p, err := ReadProgress(root)
		if err != nil || p.IndexBuild() == nil || p.IndexBuild().Phase != "embedding" || p.Tasks[0].Cells != "dr" || p.IndexBuild().Embedded != 3 || p.IndexBuild().Reused != 2 || p.Tasks[0].Reused != 0 {
			t.Fatal(p, err)
		}
		s.Embedded = 5
		d.Progress(2, 2)
		d.GraphProgress(11, 10)
		p, err = ReadProgress(root)
		if err != nil || p.IndexBuild() == nil || p.IndexBuild().Nodes != 11 || p.IndexBuild().Edges != 10 || p.IndexBuild().TotalEdges != 15 || p.Tasks[0].Cells != "dd" {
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
		_, finish, err := trackIndexBuild(ctx, root, &indexes.State{Backend: "pgvector", Entries: 4}, d)
		if err != nil {
			t.Fatal(err)
		}
		d.Progress(0, 2)
		want := "failed"
		if cancelled {
			cancel()
			want = "stopped"
		}
		finish(false)
		cancel()
		p, err := ReadProgress(root)
		if err != nil || p.IndexBuild() == nil || p.Phase != want || p.Tasks[0].Cells != "qq" || p.Tasks[0].Finished {
			t.Fatal(p, err)
		}
	}
}

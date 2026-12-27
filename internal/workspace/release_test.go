package workspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/projection"
)

func TestGCRetainsPublishedSDKAdapters(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	a := registered(t, filepath.Join(t.TempDir(), "library"))
	db := ProjectionUsage{Space: a.Space, Generation: uuid.NewString(), Nodes: 42}
	store := &fakeProjections{items: []ProjectionUsage{db}}
	p := filepath.Join(a.Path, "projections/runtime/knowledge/current.gfb")
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	receipt, err := wire.Marshal(receiptInfo{Space: a.Space, Generation: db.Generation})
	if err != nil {
		t.Fatal(err)
	}
	r := projection.Runtime{Root: a.Path, Definitions: []projection.Definition{{
		Descriptor: projection.Descriptor{ID: "knowledge", Version: "1", Outputs: []string{"test.md"}},
		Build: func(context.Context, projection.Input) (projection.Files, error) {
			return projection.Files{"test.md": "test"}, nil
		},
		Validate: func(context.Context, projection.Input, projection.Files) error { return nil },
	}}, Materializers: []projection.Materializer{{
		ID: "neo4j", Key: "db", Version: "1",
		Prepare:  func(context.Context, projection.Files) ([]byte, error) { return receipt, nil },
		Validate: func(context.Context, []byte) error { return nil },
		Discard:  func(context.Context, []byte) error { return nil },
	}}}
	if _, err := r.Run(t.Context(), projection.Snapshot{Commit: "head", ID: "test"}, projection.Options{Target: "knowledge"}); err != nil {
		t.Fatal(err)
	}
	if err := RecordPublication(a.Path, a.Space, db.Generation, func() error { t.Fatal("retired published release"); return nil }); err != nil {
		t.Fatal(err)
	}
	if got, err := Collect(t.Context(), store, false); err != nil || got.Retained != 1 {
		t.Fatal(got, err)
	}
	if err := os.WriteFile(p, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := Collect(t.Context(), store, false); err != nil || len(got.Items) != 1 || got.Items[0].Reason != "CONFLICT" {
		t.Fatal(got, err)
	}
}

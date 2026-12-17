package indexes

import (
	"os"
	"strings"
	"testing"
)

func TestValidationTrialIsolation(t *testing.T) {
	if os.Getenv("GENESIS_TEST_INDEXES") != "1" {
		t.Skip("requires initialized local indexes")
	}
	ctx := t.Context()
	newLane := func() *Trial {
		trial, err := NewTrial(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := trial.Close(); err != nil {
				t.Error(err)
			}
		})
		return trial
	}
	a, b := newLane(), newLane()
	if !strings.HasPrefix(a.space, "validation-") || a.space == b.space {
		t.Fatal("trial must use its own temporary namespace")
	}
	data := Dataset{Nodes: []Node{{ID: "one", Kind: "artifact", Text: "Zegarek", Label: "Zegarek"}, {ID: "two", Kind: "block"}}, Edges: []Edge{{From: "one", To: "two", Kind: "mentions", Evidence: "a"}}}
	if _, err := a.Build(ctx, &data); err != nil {
		t.Fatal(err)
	}
	s, err := a.Build(ctx, &data)
	if err != nil || s.Reused != 1 {
		t.Fatal(err, s)
	}
	data.Edges[0].Evidence = "b"
	if _, err := b.Build(ctx, &data); err != nil {
		t.Fatal(err)
	}
	left, err := a.Fingerprint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	right, err := b.Fingerprint(ctx)
	if err != nil || left.Edges == right.Edges || left.Nodes != right.Nodes || left.Entries != right.Entries {
		t.Fatal("fingerprint mismatch", err, left, right)
	}
	if n, outside, d, err := a.CompareVectors(ctx, b); err != nil || n != 1 || outside != 0 || d > VectorTolerance {
		t.Fatal(err, n, outside, d)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Search(ctx, "Zegarek", 2, true); err != nil {
		t.Fatal(err)
	}
	usage, err := b.runtime.Inventory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range usage {
		if item.Space == a.space {
			t.Fatal("trial did not clean up")
		}
	}
}

func TestUnbuiltTrialCannotReadOrDropActiveIndexes(t *testing.T) {
	ctx := t.Context()
	var trial Trial
	if _, err := trial.Fingerprint(ctx); err != errNoTrial {
		t.Fatal(err)
	}
	if _, _, _, err := trial.CompareVectors(ctx, nil); err != errNoTrial {
		t.Fatal(err)
	}
	if _, err := trial.Search(ctx, "test", 1, false); err != errNoTrial {
		t.Fatal(err)
	}
	if err := trial.Close(); err != nil {
		t.Fatal(err)
	}
}

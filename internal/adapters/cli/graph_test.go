package cli

import (
	"io"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/projection/indexes"
)

func TestGraphCommand(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // independent of the installed full-mode configuration
	for _, args := range [][]string{{}, {"x", "y"}, {" "}, {"x", "--depth", "0"}, {"x", "--depth", "6"}, {"x", "--branches", "-1"}, {"x", "--limit", "201"}, {"x", "--kind", "draft"}, {"x", "--direction", "left"}} {
		if code := Run(append([]string{"graph"}, args...), io.Discard, io.Discard); code != 2 {
			t.Fatal(args, code)
		}
	}
	var errout strings.Builder
	if code := Run([]string{"graph", "--help"}, io.Discard, &errout); code != 0 || !strings.Contains(errout.String(), "-quotes") {
		t.Fatal(code, errout.String())
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "library")
	errout.Reset()
	if code := Run([]string{"graph", "--workspace", "library", "A", "--quotes", "--depth", "2"}, io.Discard, &errout); code != 1 || !strings.Contains(errout.String(), "genesis project indexes") {
		t.Fatal(code, errout.String())
	}
}

func TestGraphTreeOutput(t *testing.T) {
	var out strings.Builder
	root := &indexes.Branch{GraphCard: indexes.GraphCard{Label: "A\x1b", ID: "id-A", Type: "Person"}}
	src := indexes.GraphSource{ID: "q", Quote: "A\nB\x1b", Revision: 2, Block: 8, Path: "chapter.md"}
	b := &indexes.Branch{GraphCard: indexes.GraphCard{Label: "B"}, Predicate: "met", Direction: "in", Sources: []indexes.GraphSource{src}}
	c := &indexes.Branch{GraphCard: root.GraphCard, Direction: "out", Predicate: "knows", Reference: true, Kind: "inferred", Sources: []indexes.GraphSource{src}}
	root.Children = []*indexes.Branch{b}
	b.Children = []*indexes.Branch{c}
	printGraph(&out, indexes.GraphResult{Root: root, Edges: 2, Truncated: true})
	for _, part := range []string{"└── ← met ← B [1]", "    └── → knows → A", "[inferred] ↩ [1]", "Tree limited.", "[1] chapter.md · r2 · block 8", "\n    A\n    B"} {
		if !strings.Contains(out.String(), part) {
			t.Fatalf("missing %q in %s", part, out.String())
		}
	}
	if strings.Contains(out.String(), "\x1b") || strings.Count(out.String(), "chapter.md") != 1 {
		t.Fatal(out.String())
	}
}

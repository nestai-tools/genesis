package indexes

import (
	"os"
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestHybridNeo4jScope(t *testing.T) {
	if os.Getenv("GENESIS_TEST_INDEXES") != "1" {
		t.Skip("requires isolated Neo4j")
	}
	ctx := t.Context()
	rt, err := Open(ctx, Backend)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	s := State{Space: "validation-" + uuid.NewString(), Backend: Backend, Format: Format, Phase: "accepted"}
	defer func() {
		if err := rt.Drop(ctx, s); err != nil {
			t.Error(err)
		}
	}()
	a, b, c, d := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	first := BlockRef{"call", 1, 4}
	second := BlockRef{"annex", 2, 3}
	third := BlockRef{"faq", 1, 6}
	source := func(id, kind string, p BlockRef) Node {
		return Node{ID: id, Kind: kind, Doc: p.Document, Block: p.Number, Revision: p.Revision}
	}
	dset := Dataset{validation: true, Nodes: []Node{
		{ID: a, Kind: "artifact", Label: "Project owner", Names: []string{"Promoter"}},
		{ID: b, Kind: "artifact", Label: "Coordinator"},
		{ID: c, Kind: "artifact", Label: "Research partner"},
		{ID: d, Kind: "artifact", Label: "Unapproved partner", Draft: true},
		source(first.ID(), "block", first), source(second.ID(), "block", second), source(third.ID(), "block", third),
		source("b-proof", "evidence", second), source("c-proof", "evidence", third),
		{ID: "draft-proof", Kind: "evidence", Doc: "draft", Revision: 1, Block: 8, Draft: true},
	}, Edges: []Edge{
		{a, first.ID(), "assertion_source", "", ""},
		{b, second.ID(), "mention_source", "", ""},
		{c, third.ID(), "target_source", "", ""},
		{a, b, "relation", "appoints", "b-proof"},
		{c, b, "relation", "assists", "c-proof"},
		{a, c, "inferred", "skip inference", "c-proof"},
		{a, d, "relation", "skip drafts", "c-proof"},
		{a, c, "relation", "skip draft evidence", "draft-proof"},
	}}
	if err := rt.Build(ctx, &s, &dset); err != nil {
		t.Fatal(err)
	}
	check := func(blocks []BlockRef, names []string, depth int, want ...BlockRef) {
		t.Helper()
		got, err := rt.Related(ctx, s, blocks, names, depth)
		if err != nil || !slices.Equal(got.Blocks, want) {
			t.Fatalf("depth=%d got=%+v want=%+v error=%v", depth, got, want, err)
		}
		if len(want) > 0 && !slices.Equal(got.Cards, []string{a}) {
			t.Fatalf("unexpected roots %v", got.Cards)
		}
	}
	check(nil, []string{"Promoter"}, 1, second, first)
	check([]BlockRef{first}, nil, 2, second, first, third)
	check([]BlockRef{{"call", 2, 4}}, nil, 1)
	check(nil, []string{"Unapproved partner"}, 2)
	check(nil, []string{"Promoter' MATCH (n) RETURN n"}, 1)
	s.Phase = "draft"
	if _, err := rt.Related(ctx, s, []BlockRef{first}, nil, 1); err == nil {
		t.Fatal("draft generation accepted")
	}
}

package indexes

import (
	"os"
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestGraphTraversal(t *testing.T) {
	link := func(from, to, key string) graphLink {
		return graphLink{from, key, &Branch{GraphCard: GraphCard{ID: to}}}
	}
	r := GraphResult{Root: &Branch{GraphCard: GraphCard{ID: "a"}}}
	calls := 0
	err := r.walk(t.Context(), GraphOptions{Depth: 5, Branches: 2, Limit: 5}, func(ids, used []string, n int) ([]graphLink, error) {
		calls++
		switch calls {
		case 1:
			if n != 3 || !slices.Equal(ids, []string{"a"}) || len(used) != 0 {
				t.Fatal(ids, used, n)
			}
			return []graphLink{link("a", "b", "ab"), link("a", "c", "ac"), link("a", "d", "ad")}, nil
		case 2:
			if !slices.Equal(ids, []string{"b", "c"}) || !slices.Equal(used, []string{"ab", "ac"}) {
				t.Fatal(ids, used)
			}
			return []graphLink{link("b", "c", "bc"), link("c", "b", "bc"), link("b", "a", "ba"), link("c", "e", "ce"), link("c", "f", "cf")}, nil
		default:
			t.Fatal("continued past edge budget")
			return nil, nil
		}
	})
	if err != nil || calls != 2 || r.Edges != 5 || !r.Truncated || len(r.Root.Children) != 2 {
		t.Fatal(r, err)
	}
	b, c := r.Root.Children[0], r.Root.Children[1]
	if len(b.Children) != 2 || !b.Children[0].Reference || !b.Children[1].Reference || len(c.Children) != 1 || c.Children[0].ID != "e" || c.Children[0].Reference {
		t.Fatal(b, c)
	}
}

func TestGraphNeo4j(t *testing.T) {
	if os.Getenv("GENESIS_TEST_INDEXES") != "1" {
		t.Skip("requires local Neo4j")
	}
	ctx := t.Context()
	r, err := Open(ctx, "neo4j")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	s := State{Space: "validation-" + uuid.NewString(), Backend: "neo4j"}
	defer func() {
		if err := r.Drop(ctx, s); err != nil {
			t.Error(err)
		}
	}()
	d := Dataset{validation: true, Nodes: []Node{
		{ID: "a", Kind: "artifact", Label: "Królowa", Names: []string{"Queen", "Red Queen"}},
		{ID: "b", Kind: "artifact", Label: "Alicja"},
		{ID: "c", Kind: "artifact", Label: "Figura", Names: []string{"Queen"}},
		{ID: "d", Kind: "artifact", Label: "Królowa", Draft: true},
		{ID: "e1", Kind: "evidence", Doc: "first", Block: 1, Revision: 1},
		{ID: "e2", Kind: "evidence", Doc: "second", Block: 9, Revision: 2},
		{ID: "e3", Kind: "evidence", Doc: "first", Draft: true},
		{ID: "i", Kind: "inferred"},
	}, Edges: []Edge{
		{"b", "a", "relation", "Zaprasza na obiad", "e1"},
		{"a", "c", "inferred", "przypomina", "i"},
		{"i", "e1", "supported", "", ""}, {"i", "e2", "supported", "", ""},
		{"a", "b", "relation", "pending", "e3"}, {"a", "d", "relation", "pending", "e1"},
		{"b", "c", "relation", "widzi", "e2"},
	}}
	if err := r.Build(ctx, &s, &d); err != nil {
		t.Fatal(err)
	}
	explore := func(o GraphOptions) GraphResult {
		t.Helper()
		o.Defaults()
		out, err := r.Explore(ctx, s, o)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := explore(GraphOptions{Query: "Queen"}); got.Root != nil || len(got.Matches) != 2 {
		t.Fatal(got)
	}
	if got := explore(GraphOptions{Query: "a", Depth: 2}); got.Edges != 3 || got.Truncated {
		t.Fatal(got)
	}
	got := explore(GraphOptions{Query: "RED QUEEN", Relation: "ZAPRASZA", Kind: "relation", Direction: "in", Document: "first"})
	if got.Edges != 1 || got.Root.Children[0].ID != "b" || got.Root.Children[0].Direction != "in" {
		t.Fatal(got)
	}
	got = explore(GraphOptions{Query: "KRÓLOWA", Kind: "inferred", Document: "second", Direction: "out"})
	if got.Edges != 1 || len(got.Root.Children[0].Sources) != 2 || got.Root.Children[0].Sources[0].Document != "first" {
		t.Fatal(got)
	}
	for _, o := range []GraphOptions{{Query: "a", Direction: "in", Document: "second"}, {Query: "a", Relation: "' OR true"}, {Query: "a", Kind: "relation", Direction: "out"}} {
		if got := explore(o); got.Root == nil || got.Edges != 0 {
			t.Fatal(o, got)
		}
	}
	if got := explore(GraphOptions{Query: "a", Branches: 1}); got.Edges != 1 || !got.Truncated {
		t.Fatal(got)
	}
	for _, state := range []State{{Space: s.Space, Generation: uuid.NewString()}, {Space: uuid.NewString(), Generation: s.Generation}} {
		o := GraphOptions{Query: "a"}
		o.Defaults()
		if got, err := r.Explore(ctx, state, o); err != nil || got.Root != nil || len(got.Matches) > 0 {
			t.Fatal(got, err)
		}
	}
}

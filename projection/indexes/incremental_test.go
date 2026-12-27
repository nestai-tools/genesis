package indexes

import (
	"context"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

func patchExample() (*Dataset, *Dataset) {
	a := &Dataset{Nodes: []Node{{ID: "a", Kind: "artifact", Label: "Alpha", Draft: true}, {ID: "b", Kind: "artifact", Label: "Beta"}, {ID: "c", Kind: "block", Block: 2}, {ID: "d", Kind: "block", Block: 3}},
		Edges: []Edge{{"a", "b", "relation", "owns", "e1"}, {"b", "c", "mention", "", "e2"}, {"a", "d", "source", "", "e3"}, {"d", "b", "rel", "", "e4"}}}
	b := &Dataset{Nodes: slices.Clone(a.Nodes[:3]), Edges: slices.Clone(a.Edges[:2])}
	b.Nodes[0].Draft = false
	b.Nodes[1].Label = "Beta2"
	b.Nodes = append(b.Nodes, Node{ID: "e", Kind: "schema_type", Label: "Foo"})
	b.Edges[0].Evidence = "new"
	b.Edges = append(b.Edges, Edge{"a", "e", "type_hint", "", ""}, b.Edges[0])
	return a, b
}
func TestIncrementalDiff(t *testing.T) {
	a, b := patchExample()
	key := func(d *Dataset) map[string]graphStamp {
		t.Helper()
		v, err := stamps(d)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	diff := changes(b, key(a), key(b))
	if len(diff.nodes) != 3 || len(diff.edges) != 3 || !slices.Equal(diff.remove, []string{"d"}) || !slices.Equal(diff.unlink, []string{"a"}) {
		t.Fatal(diff)
	}
	before := key(b)
	slices.Reverse(b.Edges)
	if !reflect.DeepEqual(before, key(b)) {
		t.Fatal("unstable order")
	}
	b.Edges = b.Edges[1:]
	if len(changes(b, before, key(b)).edges) == 0 {
		t.Fatal("lost multiplicity")
	}
}
func TestIncrementalNeo4j(t *testing.T) {
	if os.Getenv("GENESIS_TEST_INDEXES") != "1" {
		t.Skip("requires local services")
	}
	ctx := t.Context()
	r, err := Open(ctx, "neo4j")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	space := uuid.NewString()
	defer func() {
		scope, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		for _, label := range []string{"Genesis", "GenesisSlot"} {
			if _, err := r.graph.rawQuery(scope, State{Space: space}, "MATCH (n:"+label+" {space:$space}) DETACH DELETE n", nil); err != nil {
				t.Error(err)
			}
		}
	}()
	build := func(data *Dataset) State {
		s := State{Space: space, Backend: "neo4j", Format: Format}
		if err := r.Build(ctx, &s, data); err != nil {
			t.Fatal(err)
		}
		return s
	}
	a, b := patchExample()
	first := build(a)
	// The first update has no retired slot yet. Preserve the active graph
	// and copy unchanged properties/links entirely inside Neo4j.
	b.Base = &first
	seeded := build(b)
	if seeded.ReusedNodes != 1 || seeded.ReusedEdges != 1 || seeded.Generation == first.Generation {
		t.Fatal("first update did not reuse the previous graph", seeded)
	}
	if err := r.Validate(ctx, first); err != nil {
		t.Fatal(err)
	}
	b.Base = nil
	live := build(a)
	if err := r.Recycle(ctx, first); err != nil {
		t.Fatal(err)
	}
	patched := build(b)
	if patched.Generation == first.Generation || patched.ReusedNodes != 1 || patched.ReusedEdges != 1 {
		t.Fatal(patched)
	}
	if err := r.Validate(ctx, live); err != nil {
		t.Fatal(err)
	}
	if err := r.Validate(ctx, first); err == nil {
		t.Fatal("retired generation unexpectedly readable")
	}
	b.Rebuild = true
	full := build(b)
	read := func(s State) [][]any {
		var vals [][]any
		for _, q := range []string{
			"MATCH (a:Genesis {space:$space,generation:$gen}) RETURN a.id,a.kind,a.label,a.type,a.draft,a.doc,a.names,a.block,a.keys,a.path,a.tokens,a.revision ORDER BY a.id",
			"MATCH (a:Genesis {space:$space,generation:$gen})-[r:LINK]->(b) RETURN a.id,b.id,r.kind,r.predicate,r.evidence ORDER BY a.id,b.id,r.kind,r.predicate,r.evidence",
		} {
			rows, err := r.graph.query(ctx, s, q, nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range rows {
				vals = append(vals, row.Values)
			}
		}
		return vals
	}
	if !reflect.DeepEqual(read(patched), read(full)) || !reflect.DeepEqual(read(seeded), read(full)) {
		t.Fatal("incremental/full mismatch")
	}
	if err := r.Recycle(ctx, live); err != nil {
		t.Fatal(err)
	}
	data := *b
	data.Rebuild = false
	data.Checkpoint = func(context.Context) error { return context.Canceled }
	stopped := State{Space: space, Backend: "neo4j", Format: Format}
	if err := r.Build(ctx, &stopped, &data); err != context.Canceled {
		t.Fatal(err)
	}
	if err := r.Drop(ctx, stopped); err != nil {
		t.Fatal(err)
	}
	if err := r.Validate(ctx, patched); err != nil {
		t.Fatal(err)
	}
	if err := r.Recycle(ctx, full); err != nil {
		t.Fatal(err)
	}
	// Two concurrent writers must never receive the same spare slot.
	type claim struct {
		slot   State
		reused bool
		err    error
	}
	claims := make(chan claim, 2)
	for range 2 {
		go func() {
			slot, reused, err := r.graph.reserve(ctx, State{Space: space, Generation: uuid.NewString()}, false)
			claims <- claim{slot, reused, err}
		}()
	}
	x, y := <-claims, <-claims
	if x.err != nil || y.err != nil || x.reused == y.reused || x.slot.Generation == y.slot.Generation {
		t.Fatal("slot collision", x, y)
	}
}

package analysis

import (
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/projection"
)

func TestScopedGraphDirectionProofsAndSelection(t *testing.T) {
	proof := &Citation{evidence: evidence{ID: "p", DocumentID: "book", Revision: 2}, Path: "source.md", Block: 4}
	link := func(from, to string) Fact { return Fact{Kind: "relation", Subject: from, Target: to, Source: proof} }
	v := &View{
		Entities: []Entity{{ID: "a", Type: "Location", Label: "Room"}, {ID: "b", Type: "Object", Label: "Key"}, {ID: "c", Type: "Object"}, {ID: "d", Type: "Location"}},
		Rows:     map[string][]Fact{"b": {link("b", "a"), link("b", "c")}, "a": {link("b", "a")}},
		Inferred: map[string][]Fact{"a": {{ID: "inferred", Kind: "inferred", Subject: "a", Target: "d", Sources: []*Citation{proof}}}},
	}
	scope := projection.GraphScope{Types: []string{"Location"}, Neighbors: []string{"Object"}, Inferred: true}
	d, err := scopedData(t.Context(), v, scope)
	if err != nil || len(d.Nodes) != 5 || len(d.Edges) != 3 {
		t.Fatal(d, err)
	}
	for _, n := range d.Nodes {
		if n.ID == "c" {
			t.Fatal("followed two hops")
		}
	}
	links := map[string]string{}
	for _, e := range d.Edges {
		links[e.Kind] = e.From + "/" + e.To + "/" + e.Evidence
	}
	if links["inferred"] != "a/d/inferred" || links["supported"] != "inferred/p/" || links["relation"] != "b/a/p" {
		t.Fatal(d.Edges)
	}
	key := func() string {
		t.Helper()
		k, err := datasetKey(d)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	graphs := key()
	d.Nodes[0].Text = "different full text"
	if key() != graphs {
		t.Fatal("changing source text alone invalidated graph metadata")
	}
	d.Edges[0].Predicate = "moved"
	if key() == graphs {
		t.Fatal("edge change did not invalidate graph")
	}
	filters := map[string][]projection.Filter{"cards": {{Types: scope.Types, Fields: []string{"label"}}}}
	selected, err := v.projectionValues([]string{"cards"}, filters)
	if err != nil || strings.Contains(selected["cards"], "facts") || strings.Contains(selected["cards"], "Key") || !strings.Contains(selected["cards"], "Room") {
		t.Fatal(err, selected)
	}
}

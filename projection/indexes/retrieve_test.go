package indexes

import "testing"

func TestLookupRoutesToCardAndSource(t *testing.T) {
	d := Dataset{
		Nodes: []Node{
			{Kind: "block", ID: "b"},
			{Kind: "artifact", ID: "a", Label: "Marcowy Zając", Names: []string{"March Hare"}},
			{Kind: "artifact", ID: "d", Label: "Zajączek", Draft: true},
			{Kind: "section", ID: "s", Label: "Rozdział", Names: []string{"Herbata"}},
			{Kind: "assertion", ID: "c", Label: "Zajączek"},
		},
		Edges: []Edge{{From: "a", To: "b"}, {From: "a", To: "b"}},
	}
	for _, q := range []string{"a", "MARCH HARE", "zajączek", "Marcowego Zająca", "Z kim rozmawiał Marcowy Zając?"} {
		hits := d.Lookup(q, 12, false)
		if len(hits) != 2 || hits[0].ID != "a" || hits[1].ID != "b" || hits[0].Via != "markdown" {
			t.Fatal(q, hits)
		}
	}
	if hits := d.Lookup("zajączek", 1, true); len(hits) != 1 || hits[0].ID != "d" {
		t.Fatal(hits)
	}
	if hits := d.Lookup("herbata", 12, false); len(hits) != 1 || hits[0].ID != "s" {
		t.Fatal(hits)
	}
	for _, n := range d.Nodes {
		if n.Entry() != (n.Kind == "artifact" || n.Kind == "section") {
			t.Fatal(n.Kind)
		}
	}
}

func TestSemanticCandidatesKeepGraphMatches(t *testing.T) {
	graph := []Hit{{Kind: "artifact", ID: "rabbit", Via: "graph"}, {Kind: "section", ID: "chapter", Via: "graph"}}
	semantic := []Hit{{ID: "trial", Via: "hybrid"}, {ID: "chapter", Via: "hybrid"}, {ID: "rabbit", Via: "hybrid"}}
	hits := uniqueHits(combineCandidates(graph, semantic), 3)
	if len(hits) != 3 || hits[0].ID != "rabbit" || hits[0].Via != "graph" || hits[1].ID != "trial" || hits[2].ID != "chapter" {
		t.Fatal(hits)
	}
	hits = uniqueHits(combineCandidates(graph[1:], semantic), 2)
	if len(hits) != 2 || hits[0].ID != "trial" || hits[1].ID != "chapter" {
		t.Fatal(hits)
	}
}

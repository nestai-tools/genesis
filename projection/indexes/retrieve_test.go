package indexes

import (
	"context"
	"testing"
)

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

type testProvider struct {
	t    *testing.T
	data Candidates
}

func (p testProvider) Candidates(_ context.Context, s State, q string, limit int, draft bool) (Candidates, error) {
	if s.Space != "local" || s.Generation != "active" || q != "opłata roczna" || limit != 50 || draft {
		p.t.Fatal("wrong search scope", s, q, limit, draft)
	}
	return p.data, nil
}

func TestHybridRankingAndEvidence(t *testing.T) {
	claim := Hit{ID: "claim", Doc: "rates", Block: 2, Kind: "assertion", Text: "opłata roczna 15 zł", Via: "bm25", Score: 95}
	list := Candidates{
		Lexical: []Hit{
			{ID: "partial", Kind: "artifact", Text: "opłata", Via: "bm25", Score: 100},
			claim,
			{ID: "block:rates:2", Doc: "rates", Block: 2, Kind: "block", Via: "bm25", Score: 60},
			{ID: "last", Kind: "section", Via: "bm25", Score: 10},
		},
		Vector: []Hit{
			{ID: "claim", Kind: "assertion", Via: "vector", Score: 0.92},
			{ID: "neighbor", Kind: "section", Via: "vector", Score: 0.88},
			{ID: "partial", Kind: "artifact", Via: "vector", Score: 0.7},
		},
	}
	r := Retriever{Index: testProvider{t, list}}
	hits, err := r.Search(t.Context(), State{Space: "local", Generation: "active"}, "opłata roczna", 5, false)
	if err != nil || len(hits) != 4 || hits[0].ID != "block:rates:2" || hits[0].AssertionID != "claim" || hits[0].Kind != "block" || hits[0].Text != "" || hits[0].Via != "hybrid" || hits[1].ID != "partial" || hits[2].ID != "neighbor" {
		t.Fatal(hits, err)
	}
	// A second independent graph match promotes the named card.
	graph := []Hit{{Kind: "artifact", ID: "partial", Via: "graph", rank: 2}}
	ranked := rerank("opłata roczna", list, graph, false)
	if ranked[0].ID != "partial" || ranked[0].Via != "hybrid" || list.Lexical[0].Score != 100 {
		t.Fatal(ranked)
	}
}

func TestRankingTiesAndDrafts(t *testing.T) {
	hits := rerank("query", Candidates{Lexical: []Hit{
		{ID: "z", Score: 12}, {ID: "b", Score: 12}, {ID: "a", Score: 12, Draft: true},
	}}, nil, false)
	if len(hits) != 2 || hits[0].ID != "b" || hits[0].Score != 1 || hits[1].Score != 1 {
		t.Fatal(hits)
	}
}

func TestGranularEntriesAndLiteralLookup(t *testing.T) {
	d := Dataset{Nodes: []Node{
		{Kind: "block", Doc: "doc", ID: "block:doc:2", Block: 2, Text: "przewóz krajowy"},
		{Kind: "assertion", Doc: "doc", ID: "claim", Block: 2, Text: "opłata 123"},
		{Kind: "inferred", ID: "inferred", Text: "opłata 123"},
		{Kind: "mention", ID: "mention", Text: "opłata 123"},
		{Kind: "block", Doc: "draft", ID: "draft", Block: 1, Text: "opłata 123", Draft: true},
	}}
	for _, q := range []string{"przewóz", "opłata"} {
		hits := d.Lookup(q, 4, false)
		if len(hits) != 1 || hits[0].ID != "block:doc:2" || hits[0].Kind != "block" || (q == "opłata") != (hits[0].AssertionID == "claim") {
			t.Fatal(q, hits)
		}
	}
	for i, n := range d.Nodes {
		if n.Entry() != (i == 0 || i == 1 || i == 4) || len(entryKeys(n)) > 0 {
			t.Fatal(n)
		}
	}
}

func TestPreviousGenerationCanStillBeRead(t *testing.T) {
	s := State{Format: "genesis-navigation-v4", Model: Model}
	if !s.Readable() || s.Format == Format {
		t.Fatal(s)
	}
	s.Model = "previous"
	if s.Readable() {
		t.Fatal(s)
	}
}

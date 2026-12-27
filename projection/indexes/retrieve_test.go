package indexes

import (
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
	s := State{Format: "genesis-navigation-v4", Backend: Backend}
	if !s.Readable() || s.Format == Format {
		t.Fatal(s)
	}
	s.Backend = "unknown"
	if s.Readable() {
		t.Fatal(s)
	}
}

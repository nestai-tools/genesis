package analysis

import "testing"

func TestDiscoveryEvidenceAndDirectRelations(t *testing.T) {
	citation := func(id, doc string) *Citation { return &Citation{evidence: evidence{ID: id, DocumentID: doc}} }
	g := discoveryGroup{Via: "shared", Premises: []Fact{
		{Kind: "relation", Subject: "a", Target: "shared", Source: citation("1", "book")},
		{Kind: "relation", Subject: "shared", Target: "b", Source: citation("2", "second")},
		{Kind: "relation", Subject: "b", Target: "shared", Source: citation("3", "book")},
		{Kind: "relation", Subject: "c", Target: "shared", Source: citation("4", "second")},
		{Kind: "mention", Subject: "shared", Source: citation("5", "second")},
	}}
	p := PremiseRelation{Subject: "a", Predicate: "precedes", Target: "b", Reason: "Date comparison", Confidence: "high"}
	for _, ids := range [][]string{{"1", "3"}, {"1", "4"}, {"2", "3"}, {"1", "5"}, {"1", "2", "2"}, {"1", "2", "4"}, {"1", "unknown"}} {
		p.Evidence = ids
		if _, err := p.support(g.Via, g.Premises); err == nil {
			t.Fatalf("accepted %v", ids)
		}
	}
	p.Evidence = []string{"1", "2"}
	if _, err := p.support(g.Via, g.Premises); err != nil {
		t.Fatal(err)
	}
	g.Proposals = []Inference{{PremiseRelation: p, ID: "edge"}}
	accept := []byte(`{"verdicts":[{"id":"edge","decision":"accept","reason":"verified"}]}`)
	g.Findings = []discoveryFinding{{Finding: Finding{Kind: "relation", Artifact: "a", Predicate: " PRECEDES ", Target: "b"}}}
	if err := g.review(accept); err == nil {
		t.Fatal("promoted an explicit cross-check finding")
	}
	if err := g.review([]byte(`{"verdicts":[{"id":"edge","decision":"explicit","reason":"Direct statement"}]}`)); err != nil {
		t.Fatal(err)
	}
	g.Findings = nil
	g.Existing = []Fact{{Kind: "relation", Subject: "a", Target: "b", Predicate: "precedes", Source: citation("6", "third")}}
	if err := g.review(accept); err == nil {
		t.Fatal("duplicated an accepted relation")
	}
	g.Existing = nil
	g.Proposals[0].Confidence = "medium"
	if err := g.review(accept); err == nil {
		t.Fatal("automatic acceptance needs high confidence")
	}
}

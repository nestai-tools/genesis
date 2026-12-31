package analysis

import (
	"os"
	"testing"

	"github.com/nestai-tools/genesis/internal/wire"
)

func TestArchivedDiscoveryReferences(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	data, err := wire.Marshal(map[string]any{
		"schema": "genesis.crosscheck/v1",
		"answers": []any{map[string]any{"findings": []any{
			map[string]any{"kind": "relation", "artifact": "a", "predicate": "Precedes", "target": "b"},
			map[string]any{"kind": "ambiguous", "artifact": "b", "predicate": "follows", "target": "a"},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	id := digest(data)
	path := "knowledge/crosschecks/" + id
	if err := dir.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := dir.WriteFile(path+"/report.gfb", data, 0600); err != nil {
		t.Fatal(err)
	}
	v := View{Entities: []Entity{{Reviews: []IdentityNote{{Incoming: "a", Target: "first"}, {Incoming: "b", Target: "second"}}}}}
	direct, err := v.archivedRelations(dir, id)
	if err != nil || len(direct) != 1 || !direct[relationKey{"first", "precedes", "second"}] {
		t.Fatal(direct, err)
	}
	report := DiscoveryReport{LegacyReport: id}
	if report.result().Report.LegacyReport != "" || report.LegacyReport != id {
		t.Fatal("archive reference must stay private to the stored report")
	}
	if err := dir.WriteFile(path+"/report.gfb", []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := v.archivedRelations(dir, id); err == nil {
		t.Fatal("accepted a modified report")
	}
}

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
	if err := g.review([]byte(`{"verdicts":[{"id":"edge","decision":"explicit","reason":"Direct statement"}]}`)); err != nil {
		t.Fatal(err)
	}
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

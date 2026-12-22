package instance

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/projection"
)

const sampleGraph = `{"nodes":[{"id":"hall","type":"Location","label":"Original hall","description":"Original description"},{"id":"garden","label":"Garden"}],"edges":[{"id":"path","subject":"hall","predicate":"leads to","target":"garden"}]}`

func graphInstance(t *testing.T) Engine {
	t.Helper()
	e := setup(t)
	publish(t, e, "2", projection.Files{"graph.json": sampleGraph})
	run(t, e, "create", Request{Name: "form"})
	return e
}

func TestInstanceGraphDefinition(t *testing.T) {
	if _, err := ParseDefinition([]byte(`{"schema":"genesis.instance/v1","fields":{},"graph_only":true}`)); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{
		`{"schema":"genesis.instance/v1","fields":{}}`,
		`{"schema":"genesis.instance/v1","fields":{},"graph_only":true,"extraction":"background"}`,
		`{"schema":"genesis.instance/v1","fields":{"name":{"type":"string","label":"Name"}},"graph_only":true}`,
	} {
		if _, err := ParseDefinition([]byte(invalid)); err == nil {
			t.Fatal("accepted invalid schema", invalid)
		}
	}
}

func TestInstanceGraphViewsAndHistory(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	e := graphInstance(t)
	run(t, e, "create", Request{Name: "form", ID: "two"})
	if !run(t, e, "read", Request{}).Definition.GraphOnly {
		t.Fatal("missing automatic graph-only schema")
	}
	read := func(id, view string) *Graph {
		t.Helper()
		return run(t, e, "graph.read", Request{ID: id, Options: Options{View: view}}).Graph
	}
	base := read("one", "base")
	if len(base.Nodes) != 2 || len(base.Edges) != 1 || base.Edges[0].Origin != "base" || base.Edges[0].From != "hall" {
		t.Fatal(base)
	}
	initial := read("two", "extension")
	if len(initial.Nodes)+len(initial.Edges)+len(initial.Annotations)+len(initial.BaseRefs) != 0 {
		t.Fatal("initial extension")
	}
	req := Request{ID: "one", Revision: 1, Options: Options{Actor: "ai", Node: &Node{ID: "compass", Label: "Compass", Type: "Object", Properties: map[string]string{"weight": "2"}}, Neo4j: true}}
	added := run(t, e, "graph.add-node", req)
	if added.Revision != 2 || added.ElementID != "compass" || added.Index == nil || added.Index.Status != "pending" {
		t.Fatal(added)
	}
	if _, err := e.Run(t.Context(), "graph.add-node", req); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	run(t, e, "graph.add-edge", Request{Revision: 2, Options: Options{Edge: &Edge{ID: "link", From: "hall", To: "compass", Predicate: "contains"}}})
	const note = `</script><script>alert("author")</script>`
	a := run(t, e, "graph.annotate", Request{Revision: 3, Options: Options{Annotation: &Annotation{Target: "hall", Key: "description", Value: note}}})
	if a.ElementID == "" || a.Revision != 4 {
		t.Fatal(a)
	}
	merged := read("one", "")
	if merged.View != "merged" || len(merged.Nodes) != 3 || len(merged.Edges) != 2 || len(merged.Annotations) != 1 || merged.Nodes[1].Description != "Original description" || merged.Annotations[0].CreatedBy != "user" {
		t.Fatal(merged)
	}
	ext := read("one", "extension")
	if len(ext.Nodes) != 1 || ext.Nodes[0].Origin != "instance" || ext.Nodes[0].CreatedBy != "ai" || ext.Nodes[0].Revision != 2 || len(ext.Edges) != 1 || len(ext.Annotations) != 1 || !slices.Equal(ext.BaseRefs, []string{"hall"}) {
		t.Fatal(ext)
	}
	if !reflect.DeepEqual(base, read("one", "base")) || !reflect.DeepEqual(read("two", "extension"), initial) || len(read("two", "merged").Nodes) != 2 {
		t.Fatal("leak across graphs")
	}
	raw, err := os.ReadFile(filepath.Join(e.Root, "instances", "one", "instance.json"))
	if err != nil || strings.Contains(string(raw), "Original description") {
		t.Fatal("copied pinned content", err)
	}
	export := func(view string) string {
		return run(t, e, "graph.export", Request{Options: Options{View: view, Format: "html"}}).HTML
	}
	if h := export("merged"); strings.Contains(h, note) || !strings.Contains(h, `\u003c/script\u003e`) || !strings.Contains(h, "Original hall") || !strings.Contains(h, "Compass") {
		t.Fatal("unsafe or incomplete HTML")
	}
	if strings.Contains(export("extension"), "Original hall") || strings.Contains(export("base"), "Compass") {
		t.Fatal("mixed export")
	}
	for i, id := range []string{"link", "compass", a.ElementID} {
		run(t, e, "graph.remove", Request{Revision: 4 + i, Options: Options{ElementID: id}})
	}
	h := run(t, e, "history", Request{})
	if h.Total != 7 || h.Events[1].Graph.Node.Properties["weight"] != "2" || h.Events[2].Graph.Edge.ID != "link" || h.Events[3].Graph.Annotation.ID != a.ElementID || h.Events[6].Graph.Removed != a.ElementID {
		t.Fatal(h)
	}
	if !reflect.DeepEqual(read("one", ""), read("two", "")) {
		t.Fatal("removal changed the projection")
	}
}

func TestInstanceGraphRejectsInvalidEdits(t *testing.T) {
	e := graphInstance(t)
	run(t, e, "graph.add-node", Request{Revision: 1, Options: Options{Node: &Node{ID: "a", Type: "Object", Label: "A"}}})
	run(t, e, "graph.annotate", Request{Revision: 2, Options: Options{Annotation: &Annotation{ID: "b", Target: "a", Key: "k", Value: "v"}}})
	run(t, e, "graph.add-node", Request{Revision: 3, Options: Options{Node: &Node{ID: "c", Type: "Object", Label: "C"}}})
	run(t, e, "graph.add-edge", Request{Revision: 4, Options: Options{Edge: &Edge{ID: "d", From: "a", To: "c", Predicate: "has"}}})
	for _, tc := range []struct {
		action string
		opts   Options
	}{
		{"remove", Options{ElementID: "hall"}}, {"remove", Options{ElementID: "path"}},
		{"remove", Options{ElementID: "a"}}, {"remove", Options{ElementID: "c"}}, {"remove", Options{ElementID: "unknown"}},
		{"add-node", Options{Node: &Node{ID: "path", Type: "Item", Label: "Duplicate"}}},
		{"add-node", Options{Node: &Node{Type: "Item", Label: "Forged", Provenance: Provenance{Origin: "base"}}}},
		{"add-edge", Options{Edge: &Edge{From: "a", To: "other", Predicate: "cross"}}},
		{"add-edge", Options{Edge: &Edge{From: "a", To: "hall", Predicate: "test", Kind: "inferred"}}},
		{"annotate", Options{Annotation: &Annotation{Target: "d", Key: "k", Value: "v"}}},
		{"annotate", Options{Annotation: &Annotation{ID: "b", Target: "hall", Key: "k", Value: "v"}}},
		{"read", Options{View: "all"}}, {"export", Options{Format: "unknown"}},
	} {
		if _, err := e.Run(t.Context(), "graph."+tc.action, Request{ID: "one", Revision: 5, Options: tc.opts}); err == nil {
			t.Errorf("%s unexpectedly accepted: %+v", tc.action, tc.opts)
		}
	}
	if _, err := e.Run(t.Context(), "graph.remove", Request{ID: "one", Options: Options{ElementID: "d"}}); err == nil {
		t.Fatal("no revision")
	}
	if r := run(t, e, "history", Request{}); r.Total != 5 {
		t.Fatal("invalid edit committed")
	}
}

func TestInstanceGraphMigration(t *testing.T) {
	e := graphInstance(t)
	run(t, e, "graph.add-node", Request{Revision: 1, Options: Options{Node: &Node{ID: "book", Type: "Object", Label: "Book"}}})
	run(t, e, "graph.add-edge", Request{Revision: 2, Options: Options{Edge: &Edge{ID: "contains", From: "hall", To: "book", Predicate: "contains"}}})
	run(t, e, "graph.annotate", Request{Revision: 3, Options: Options{Annotation: &Annotation{ID: "note", Target: "hall", Key: "key", Value: "value"}}})
	old := run(t, e, "graph.read", Request{})
	publish(t, e, "3", projection.Files{"graph.json": `{"nodes":[]}`})
	if r := run(t, e, "migrate", Request{}); r.Status != "blocked" || !slices.Equal(r.Migration.Blocked, []string{"graph/contains", "graph/note"}) {
		t.Fatal(r.Migration)
	}
	publish(t, e, "4", projection.Files{"graph.json": strings.Replace(sampleGraph, "garden", "book", 2)})
	r := run(t, e, "migrate", Request{})
	if r.Status != "blocked" || !slices.Equal(r.Migration.Blocked, []string{"graph/book"}) {
		t.Fatal(r.Migration)
	}
	if _, err := e.Run(t.Context(), "migrate", Request{ID: "one", Revision: 4, Apply: true, Options: Options{Migration: r.Migration.Token}}); err == nil {
		t.Fatal("applied conflicting plan")
	}
	publish(t, e, "5", projection.Files{"graph.json": strings.Replace(sampleGraph, "Original hall", "Revised hall", 1)})
	if !reflect.DeepEqual(old, run(t, e, "graph.read", Request{})) {
		t.Fatal("new publication changed pinned data")
	}
	r = run(t, e, "migrate", Request{})
	if r.Status != "planned" {
		t.Fatal(r)
	}
	run(t, e, "migrate", Request{Revision: 4, Apply: true, Options: Options{Migration: r.Migration.Token}})
	g := run(t, e, "graph.read", Request{}).Graph
	if g.Nodes[1].Label != "Revised hall" || len(g.Annotations) != 1 || len(g.Edges) != 2 || g.Nodes[2].ID != "book" {
		t.Fatal(g)
	}
}

func TestPublishedGraphTables(t *testing.T) {
	const fact = `{"id":"link","subject":"item","predicate":"in","target":"hall","kind":"relation","source":{"quote":"In the hall"}}`
	p := projection.Published{Release: projection.Release{Target: "example", Steps: map[string]projection.Step{"example": {
		Scope:   &projection.GraphScope{Types: []string{"Location"}, Neighbors: []string{"Object"}},
		Outputs: map[string]string{"rooms.json": "", "items.json": "", "relations.json": "", "events.json": ""},
		Tables:  map[string]projection.SourceTable{"rooms.json": {Source: "cards", Type: "Location"}, "items.json": {Source: "entities", Type: "Object"}, "relations.json": {Source: "relations"}, "events.json": {Source: "events"}},
	}}}, Files: projection.Files{
		"rooms.json":     `[{"id":"hall","label":"Hall","facts":[` + fact + `],"inferred":[{"id":"guess","kind":"inferred","subject":"hall","predicate":"near","target":"hidden"}]}]`,
		"items.json":     `[{"id":"item","label":"Item"},{"id":"hidden","label":"Hidden"}]`,
		"events.json":    `[{"id":"noise","type":"Location","label":"Event"}]`,
		"relations.json": `[` + fact + `,{"id":"dead","subject":"hall","predicate":"near","target":"hidden","source":{"archived":true}}]`,
	}}
	g, err := PublishedGraph(p)
	if err != nil || len(g.Nodes) != 2 || g.Nodes[1].Type != "Object" || len(g.Edges) != 1 || g.Edges[0].Source == nil || g.Edges[0].Source.Quote != "In the hall" {
		t.Fatal(g, err)
	}
	p.Steps["example"].Scope.Inferred = true
	if g, err := PublishedGraph(p); err != nil || len(g.Nodes) != 3 || len(g.Edges) != 2 {
		t.Fatal(g, err)
	}
	p.Files["graf.json"] = `{"nodes":[],"edges":[{"from":"a","to":"b","predicate":"broken"}]}`
	if _, err := PublishedGraph(p); err == nil {
		t.Fatal("unresolved explicit edge")
	}
}

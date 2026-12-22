package instance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/projection"
)

// Graph is a view of one immutable projection and/or the additions belonging
// to one instance. Only the extension is persisted with the instance.
type Graph struct {
	View        string       `json:"view"`
	Nodes       []Node       `json:"nodes"`
	Edges       []Edge       `json:"edges"`
	Annotations []Annotation `json:"annotations"`
	BaseRefs    []string     `json:"base_refs,omitempty"`
}

type Provenance struct {
	Origin    string `json:"origin,omitempty"`
	CreatedBy string `json:"created_by,omitempty"`
	Revision  int    `json:"revision,omitempty"`
}

type Node struct {
	Aliases     []string          `json:"aliases,omitempty"`
	Metadata    json.RawMessage   `json:"metadata,omitempty"`
	ID          string            `json:"id"`
	Type        string            `json:"type"`
	Label       string            `json:"label"`
	Description string            `json:"description,omitempty"`
	Properties  map[string]string `json:"properties,omitempty"`
	Card        string            `json:"card,omitempty"`
	Provenance
}

type Edge struct {
	ID         string               `json:"id"`
	From       string               `json:"from"`
	To         string               `json:"to"`
	Predicate  string               `json:"predicate"`
	Kind       string               `json:"kind,omitempty"`
	Properties map[string]string    `json:"properties,omitempty"`
	Source     *analysis.Citation   `json:"source,omitempty"`
	Sources    []*analysis.Citation `json:"sources,omitempty"`
	Provenance
}

type Annotation struct {
	ID     string `json:"id"`
	Target string `json:"target"`
	Key    string `json:"key"`
	Value  string `json:"value"`
	Provenance
}

// GraphChange is appended to the same history and revision as form edits.
type GraphChange struct {
	Node       *Node       `json:"node,omitempty"`
	Edge       *Edge       `json:"edge,omitempty"`
	Annotation *Annotation `json:"annotation,omitempty"`
	Removed    string      `json:"removed,omitempty"`
}

func emptyGraph(view string) Graph {
	return Graph{View: view, Nodes: []Node{}, Edges: []Edge{}, Annotations: []Annotation{}}
}

func (g Graph) ids() map[string]string {
	ids := map[string]string{}
	for _, v := range g.Nodes {
		ids[v.ID] = "node"
	}
	for _, v := range g.Edges {
		ids[v.ID] = "edge"
	}
	for _, v := range g.Annotations {
		ids[v.ID] = "annotation"
	}
	return ids
}

// A migration must not turn a private node into a public one, or silently
// detach an annotation or relationship from the originally named object.
func (g Graph) conflicts(base Graph) []string {
	ids := base.ids()
	blocked := map[string]bool{}
	for id, kind := range g.ids() {
		if ids[id] != "" {
			blocked[id] = true
		}
		ids[id] = kind
	}
	for _, e := range g.Edges {
		if ids[e.From] != "node" || ids[e.To] != "node" {
			blocked[e.ID] = true
		}
	}
	for _, a := range g.Annotations {
		if ids[a.Target] != "node" {
			blocked[a.ID] = true
		}
	}
	return sortedKeys(blocked)
}

func graphView(base, extra Graph, view string) (Graph, error) {
	switch view {
	case "base":
		return base, nil
	case "extension":
		local := extra.ids()
		refs := map[string]bool{}
		for _, e := range extra.Edges {
			for _, id := range []string{e.From, e.To} {
				if local[id] == "" {
					refs[id] = true
				}
			}
		}
		for _, a := range extra.Annotations {
			if local[a.Target] == "" {
				refs[a.Target] = true
			}
		}
		extra.BaseRefs = sortedKeys(refs)
		return extra, nil
	case "", "merged":
		base.View = "merged"
		base.Nodes = append(base.Nodes, extra.Nodes...)
		base.Edges = append(base.Edges, extra.Edges...)
		base.Annotations = append(base.Annotations, extra.Annotations...)
		return base, nil
	default:
		return Graph{}, errors.New("view must be base, extension or merged")
	}
}

func validText(s string, max int) bool {
	return strings.TrimSpace(s) != "" && len(s) <= max && !strings.ContainsRune(s, 0)
}

func validProperties(m map[string]string) bool {
	if len(m) > 128 {
		return false
	}
	for k, v := range m {
		if !validText(k, 128) || len(v) > 65536 {
			return false
		}
	}
	return true
}

func (g *Graph) edit(base Graph, action string, q Request) (GraphChange, string, error) {
	var change GraphChange
	if q.Revision <= 0 {
		return change, "", errors.New("supply the current revision before editing a graph")
	}
	if (q.Node != nil) != (action == "graph.add-node") || (q.Edge != nil) != (action == "graph.add-edge") || (q.Annotation != nil) != (action == "graph.annotate") || (q.ElementID != "") != (action == "graph.remove") {
		return change, "", errors.New("expected exactly the graph element for this operation")
	}
	src, local := base.ids(), g.ids()
	newID := func(id string) (string, error) {
		if id == "" {
			id = uuid.NewString()
		}
		if !identifier.MatchString(id) || src[id] != "" || local[id] != "" {
			return "", fmt.Errorf("invalid or occupied graph ID %q", id)
		}
		return id, nil
	}
	exists := func(id string) bool { return src[id] == "node" || local[id] == "node" }
	by := Provenance{Origin: "instance", CreatedBy: q.Actor, Revision: q.Revision + 1}
	var id string
	var err error
	switch action {
	case "graph.add-node":
		n := *q.Node
		if !validText(n.Label, 1024) || !validText(n.Type, 128) || len(n.Description) > 65536 || !validProperties(n.Properties) || n.Card != "" || n.Metadata != nil || n.Aliases != nil || n.Provenance != (Provenance{}) {
			return change, "", errors.New("expected a node type, label and optional description or properties, without source metadata")
		}
		id, err = newID(n.ID)
		if err != nil {
			return change, "", err
		}
		n.ID, n.Provenance = id, by
		change.Node = &n
		g.Nodes = append(g.Nodes, n)
	case "graph.add-edge":
		e := *q.Edge
		if !exists(e.From) || !exists(e.To) {
			return change, "", errors.New("both edge endpoints must be nodes in this instance or its pinned projection")
		}
		if !validText(e.Predicate, 512) || !validProperties(e.Properties) || e.Source != nil || len(e.Sources) > 0 || e.Kind != "" || e.Provenance != (Provenance{}) {
			return change, "", errors.New("expected a predicate and optional properties, without source metadata")
		}
		id, err = newID(e.ID)
		if err != nil {
			return change, "", err
		}
		e.ID, e.Provenance, e.Kind = id, by, "relation"
		change.Edge = &e
		g.Edges = append(g.Edges, e)
	case "graph.annotate":
		a := *q.Annotation
		if !exists(a.Target) || !validText(a.Key, 128) || !validText(a.Value, 65536) || a.Provenance != (Provenance{}) {
			return change, "", errors.New("expected an existing target node, key and text value, without source metadata")
		}
		id, err = newID(a.ID)
		if err != nil {
			return change, "", err
		}
		a.ID, a.Provenance = id, by
		change.Annotation = &a
		g.Annotations = append(g.Annotations, a)
	case "graph.remove":
		id = q.ElementID
		if src[id] != "" {
			return change, "", errors.New("the projection graph is immutable")
		}
		switch local[id] {
		case "node":
			for _, e := range g.Edges {
				if id == e.From || id == e.To {
					return change, "", fmt.Errorf("remove dependent edge %q first", e.ID)
				}
			}
			for _, a := range g.Annotations {
				if a.Target == id {
					return change, "", fmt.Errorf("remove annotation %q first", a.ID)
				}
			}
			g.Nodes = slices.DeleteFunc(g.Nodes, func(n Node) bool { return n.ID == id })
		case "edge":
			g.Edges = slices.DeleteFunc(g.Edges, func(e Edge) bool { return e.ID == id })
		case "annotation":
			g.Annotations = slices.DeleteFunc(g.Annotations, func(a Annotation) bool { return a.ID == id })
		default:
			return change, "", fmt.Errorf("%w: unknown graph element %q", ErrNotFound, id)
		}
		change.Removed = id
	default:
		return change, "", fmt.Errorf("unknown graph operation %q", action)
	}
	return change, id, nil
}

func (e Engine) runGraph(ctx context.Context, s *State, action string, q Request, out Result) (Result, error) {
	p, err := projection.OpenPinned(e.publicationRoot(), s.Release)
	if err != nil {
		return out, err
	}
	base, err := PublishedGraph(p)
	if err != nil {
		return out, err
	}
	extra := emptyGraph("extension")
	if s.Extension != nil {
		extra = *s.Extension
	}
	if blocked := extra.conflicts(base); len(blocked) > 0 {
		return out, fmt.Errorf("invalid instance graph references: %v", blocked)
	}
	switch action {
	case "graph.read", "graph.export":
		view, err := graphView(base, extra, q.View)
		if err != nil {
			return out, err
		}
		switch q.Format {
		case "", "json":
			out.Graph = &view
		case "html":
			if action != "graph.export" {
				return out, errors.New("use graph.export to render HTML")
			}
			out.HTML, err = graphHTML(s.Info, view)
		default:
			return out, errors.New("format must be json or html")
		}
		return out, err
	case "graph.sync":
		out.Index, err = e.syncGraph(ctx, s, extra)
		return out, err
	}
	change, id, err := extra.edit(base, action, q)
	if err != nil {
		return out, err
	}
	s.Extension = &extra
	out.ElementID = id
	out, err = e.commit(ctx, s, Event{Kind: action, Actor: q.Actor, Graph: &change, Generation: s.Generation}, out)
	if err == nil && q.Neo4j {
		// A committed revision must never be reported as a failed write if an
		// optional, disposable mirror is unavailable. graph.sync retries it.
		out.Index, err = e.syncGraph(ctx, s, extra)
		if err != nil {
			out.Index = &IndexStatus{Status: "pending", Error: err.Error()}
			err = nil
		}
	}
	return out, err
}

func graphHTML(info Info, g Graph) (string, error) {
	raw, err := json.Marshal(struct {
		Info  Info  `json:"info"`
		Graph Graph `json:"graph"`
	}{info, g})
	if err != nil {
		return "", err
	}
	return strings.Replace(viewerHTML, "__GRAPH_DATA__", string(raw), 1), nil
}

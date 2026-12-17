package indexes

import (
	"context"
	"errors"
	"strings"
)

// GraphOptions controls a bounded traversal of accepted artifact links.
type GraphOptions struct {
	Query, Kind, Relation, Document, Direction string
	Depth, Limit, Branches                     int
}

func (o *GraphOptions) Defaults() {
	if o.Depth == 0 {
		o.Depth = 1
	}
	if o.Limit == 0 {
		o.Limit = 30
	}
	if o.Branches == 0 {
		o.Branches = 5
	}
	if o.Kind == "" {
		o.Kind = "all"
	}
	if o.Direction == "" {
		o.Direction = "both"
	}
}

func (o GraphOptions) Validate() error {
	switch {
	case strings.TrimSpace(o.Query) == "":
		return errors.New("provide an artifact name, alias or UUID")
	case o.Depth < 1 || o.Depth > 5:
		return errors.New("--depth must be 1..5")
	case o.Limit < 1 || o.Limit > 200:
		return errors.New("--limit must be 1..200")
	case o.Branches < 1 || o.Branches > 200:
		return errors.New("--branches must be 1..200")
	case o.Kind != "all" && o.Kind != "relation" && o.Kind != "inferred":
		return errors.New("--kind must be all, relation or inferred")
	case o.Direction != "both" && o.Direction != "in" && o.Direction != "out":
		return errors.New("--direction must be both, in or out")
	}
	return nil
}

type GraphResult struct {
	Snapshot  string      `json:"snapshot_sha256"`
	Matches   []GraphCard `json:"matches,omitempty"`
	Root      *Branch     `json:"root,omitempty"`
	Edges     int         `json:"edges"`
	Truncated bool        `json:"truncated"`
}

type GraphCard struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Type  string `json:"type"`
	Path  string `json:"path"`
}

// Direction is relative to the parent. A reference never expands twice.
type Branch struct {
	GraphCard
	Kind      string        `json:"kind,omitempty"`
	Predicate string        `json:"predicate,omitempty"`
	Direction string        `json:"direction,omitempty"`
	Sources   []GraphSource `json:"sources,omitempty"`
	Reference bool          `json:"reference,omitempty"`
	Children  []*Branch     `json:"children,omitempty"`
}

type GraphSource struct {
	ID       string `json:"id"`
	Document string `json:"document_id"`
	Revision int    `json:"revision"`
	Path     string `json:"path"`
	Block    int    `json:"block"`
	Quote    string `json:"quote,omitempty"`
}

// Use exact indexed keys only. A partial match is a search hint, not an
// identity decision. Return namesakes to the caller instead of picking one.
func (r *Runtime) Explore(ctx context.Context, s State, o GraphOptions) (GraphResult, error) {
	out := GraphResult{Snapshot: s.Snapshot}
	if err := o.Validate(); err != nil {
		return out, err
	}
	if r.graph == nil {
		return out, errors.New("graph requires Neo4j")
	}
	q := strings.TrimSpace(o.Query)
	rows, err := r.graph.query(ctx, s, `MATCH (a:Genesis {space:$space,generation:$gen,kind:'artifact',draft:false})
 WHERE a.id=$id OR ($key<>'' AND $key IN a.keys)
 RETURN a.id,a.label,a.type,a.path,a.id=$id AS exact
 ORDER BY exact DESC,a.label,a.id LIMIT 21`, params{"id": strings.ToLower(q), "key": norm(q)})
	if err != nil {
		return out, err
	}
	for _, row := range rows {
		x := row.Values
		if len(out.Matches) == 20 {
			out.Truncated = true
			break
		}
		out.Matches = append(out.Matches, GraphCard{x[0].(string), x[1].(string), x[2].(string), x[3].(string)})
		if x[4].(bool) {
			break
		}
	}
	if len(out.Matches) != 1 {
		return out, nil
	}
	out.Root = &Branch{GraphCard: out.Matches[0]}
	out.Matches = nil
	err = out.walk(ctx, o, func(ids, used []string, n int) ([]graphLink, error) {
		return r.graph.neighbors(ctx, s, o, ids, used, n)
	})
	return out, err
}

type graphLink struct {
	parent, key string
	child       *Branch
}

// One query per depth. Do not fetch paths of arbitrary length. A previously
// seen artifact may have a different incoming assertion worth displaying.
func (out *GraphResult) walk(ctx context.Context, o GraphOptions, expand func([]string, []string, int) ([]graphLink, error)) error {
	seen := map[string]*Branch{out.Root.ID: out.Root}
	used := []string{}
	keys := map[string]bool{}
	level := []string{out.Root.ID}
	for depth := 0; depth < o.Depth && len(level) > 0; depth++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := min(o.Branches, o.Limit-out.Edges)
		links, err := expand(level, used, n+1)
		if err != nil {
			return err
		}
		level = nil
		for _, l := range links {
			if keys[l.key] {
				continue
			}
			parent := seen[l.parent]
			if out.Edges >= o.Limit || len(parent.Children) >= o.Branches {
				out.Truncated = true
				continue
			}
			b := l.child
			b.Reference = seen[b.ID] != nil
			if !b.Reference {
				seen[b.ID] = b
				level = append(level, b.ID)
			}
			parent.Children = append(parent.Children, b)
			keys[l.key] = true
			used = append(used, l.key)
			out.Edges++
		}
		if out.Edges >= o.Limit && depth+1 < o.Depth && len(level) > 0 {
			out.Truncated = true
			break
		}
	}
	return nil
}

// LINK.evidence identifies the proof directly for an explicit relation,
// and the inference node for an inferred one. Filter by document AFTER
// collecting all premises so that a cross-document inference stays intact.
const graphNeighbors = `UNWIND $ids AS parent
 MATCH (a:Genesis {space:$space,generation:$gen,id:parent,kind:'artifact',draft:false})
 CALL (a) {
   MATCH (a)-[r:LINK]-(b:Genesis {space:$space,generation:$gen,kind:'artifact',draft:false})
   WHERE r.kind IN ['relation','inferred'] AND ($kind='all' OR r.kind=$kind)
     AND NOT elementId(r) IN $used
     AND ($rel='' OR toLower(r.predicate) CONTAINS $rel)
     AND ($dir='both' OR ($dir='out' AND startNode(r)=a) OR ($dir='in' AND endNode(r)=a))
   MATCH (p:Genesis {space:$space,generation:$gen,id:r.evidence,draft:false})
   WHERE (r.kind='relation' AND p.kind='evidence') OR (r.kind='inferred' AND p.kind='inferred')
   OPTIONAL MATCH (p)-[:LINK {kind:'supported'}]->(src:Genesis {space:$space,generation:$gen,kind:'evidence'})
   WITH a,b,r,CASE WHEN r.kind='relation' THEN p ELSE src END AS e
   ORDER BY e.doc,e.revision,e.block,e.id
   WITH a,b,r,collect(DISTINCT e) AS proofs
   WHERE size(proofs)>0 AND all(e IN proofs WHERE NOT e.draft)
     AND ($doc='' OR any(e IN proofs WHERE e.doc=$doc))
   WITH b,r,startNode(r)=a AS outgoing,
        [e IN proofs | [e.id,e.doc,e.revision,e.path,e.block]] AS sources
   ORDER BY r.kind DESC,r.predicate,r.evidence
   WITH b,collect({r:r,outgoing:outgoing,sources:sources}) AS links
   UNWIND range(0,size(links)-1) AS i
   WITH b,i,links[i] AS l ORDER BY i,toLower(b.label),b.id LIMIT $n
   RETURN b,l,i
 }
 RETURN a.id,b.id,b.label,b.type,b.path,l.r.kind,l.r.predicate,l.outgoing,elementId(l.r),l.sources
 ORDER BY i,toLower(b.label),b.id,a.id`

func (g *Graph) neighbors(ctx context.Context, s State, o GraphOptions, ids, used []string, n int) ([]graphLink, error) {
	rows, err := g.query(ctx, s, graphNeighbors, params{
		"ids": ids, "used": used, "n": n, "kind": o.Kind, "rel": strings.ToLower(strings.TrimSpace(o.Relation)),
		"doc": o.Document, "dir": o.Direction,
	})
	if err != nil {
		return nil, err
	}
	links := make([]graphLink, 0, len(rows))
	for _, row := range rows {
		x := row.Values
		b := &Branch{
			GraphCard: GraphCard{x[1].(string), x[2].(string), x[3].(string), x[4].(string)},
			Kind:      x[5].(string), Predicate: x[6].(string), Direction: "in",
		}
		if x[7].(bool) {
			b.Direction = "out"
		}
		for _, v := range x[9].([]any) {
			p := v.([]any)
			b.Sources = append(b.Sources, GraphSource{ID: p[0].(string), Document: p[1].(string), Revision: int(p[2].(int64)), Path: p[3].(string), Block: int(p[4].(int64))})
		}
		links = append(links, graphLink{x[0].(string), x[8].(string), b})
	}
	return links, nil
}

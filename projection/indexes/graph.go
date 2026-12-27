package indexes

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

type Graph struct{ driver neo4j.DriverWithContext }

func openGraph(ctx context.Context, password string) (*Graph, error) {
	if password == "" {
		return nil, errors.New("missing local Neo4j credentials")
	}
	d, err := neo4j.NewDriverWithContext("bolt://127.0.0.1:17687", neo4j.BasicAuth("neo4j", password, ""), func(c *neo4j.Config) {
		c.MaxTransactionRetryTime = 5 * time.Second
		c.SocketConnectTimeout = 5 * time.Second
	})
	if err != nil {
		return nil, err
	}
	if err = d.VerifyConnectivity(ctx); err != nil {
		d.Close(ctx)
		return nil, fmt.Errorf("connect local Neo4j: %w", err)
	}
	return &Graph{d}, nil
}
func (g *Graph) Close() { g.driver.Close(context.Background()) }

type params = map[string]any

func (g *Graph) query(ctx context.Context, s State, q string, p params) ([]*neo4j.Record, error) {
	if s.Readable() && s.Generation != "" {
		var err error
		s, err = g.physical(ctx, s)
		if err != nil {
			return nil, err
		}
	}
	return g.rawQuery(ctx, s, q, p)
}
func (g *Graph) rawQuery(ctx context.Context, s State, q string, p params) ([]*neo4j.Record, error) {
	if p == nil {
		p = params{}
	}
	p["space"], p["gen"] = s.Space, s.Generation
	res, err := neo4j.ExecuteQuery(ctx, g.driver, q, p, neo4j.EagerResultTransformer, neo4j.ExecuteQueryWithDatabase("neo4j"))
	if err != nil {
		if neo4j.IsConnectivityError(err) {
			return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		return nil, err
	}
	return res.Records, nil
}
func (g *Graph) Build(ctx context.Context, s *State, d *Dataset) error {
	nodes, edges := 0, 0
	if d.GraphProgress != nil {
		d.GraphProgress(nodes, edges)
	}
	if !d.validation {
		_, err := g.query(ctx, *s, "CREATE CONSTRAINT genesis_node_v1 IF NOT EXISTS FOR (n:Genesis) REQUIRE (n.space,n.generation,n.id) IS UNIQUE", nil)
		if err != nil {
			return err
		}
		if _, err = g.query(ctx, *s, "CREATE INDEX genesis_routes_v2 IF NOT EXISTS FOR (n:Genesis) ON (n.space,n.generation,n.kind)", nil); err != nil {
			return err
		}
	}
	slot := *s
	reuse := false
	if !d.validation && s.Format == Format {
		var err error
		slot, reuse, err = g.reserve(ctx, *s, d.Rebuild)
		if err != nil {
			return err
		}
	}
	next, err := stamps(d)
	if err != nil {
		return err
	}
	delta := graphChanges{nodes: d.Nodes, edges: d.Edges}
	var seed graphSeed
	if reuse {
		delta, err = g.patch(ctx, slot, d, next)
		if err != nil {
			return err
		}
		nodes, edges = len(d.Nodes)-len(delta.nodes), len(d.Edges)-len(delta.edges)
		s.ReusedNodes, s.ReusedEdges = nodes, edges
		if d.GraphProgress != nil {
			d.GraphProgress(nodes, edges)
		}
	} else if d.Base != nil && !d.Rebuild && !d.validation && s.Format == Format {
		seed, delta, err = g.seed(ctx, slot, d, next)
		if err != nil {
			return err
		}
		if err := g.copyBatches(ctx, slot, d, seed.base, seed.nodes, copyNodes, func(n int) {
			nodes += n
			s.ReusedNodes += n
			if d.GraphProgress != nil {
				d.GraphProgress(nodes, edges)
			}
		}); err != nil {
			return err
		}
	}
	for batch := range slices.Chunk(delta.nodes, 1000) {
		if err := d.checkpoint(ctx); err != nil {
			return err
		}
		rows := make([]params, len(batch))
		for i, n := range batch {
			rows[i] = params{"fingerprint": next[n.ID].node, "outgoing": next[n.ID].links, "id": n.ID, "kind": n.Kind, "doc": n.Doc, "block": n.Block, "revision": n.Revision, "label": n.Label, "names": n.Names, "keys": entryKeys(n), "tokens": n.Tokens, "type": n.Type, "path": n.Path, "draft": n.Draft}
		}
		verb := "CREATE"
		if reuse {
			verb = "MERGE"
		}
		if _, err := g.rawQuery(ctx, slot, `UNWIND $rows AS row `+verb+` (n:Genesis {space:$space,generation:$gen,id:row.id}) SET n+=row`, params{"rows": rows}); err != nil {
			return err
		}
		nodes += len(batch)
		if d.GraphProgress != nil {
			d.GraphProgress(nodes, edges)
		}
	}
	if err := g.copyBatches(ctx, slot, d, seed.base, seed.links, copyLinks, func(n int) {
		edges += n
		s.ReusedEdges += n
		if d.GraphProgress != nil {
			d.GraphProgress(nodes, edges)
		}
	}); err != nil {
		return err
	}
	for batch := range slices.Chunk(delta.edges, 1500) {
		if err := d.checkpoint(ctx); err != nil {
			return err
		}
		rows := make([]params, len(batch))
		for i, e := range batch {
			rows[i] = params{"src": e.From, "dst": e.To, "kind": e.Kind, "predicate": e.Predicate, "evidence": e.Evidence}
		}
		_, err := g.rawQuery(ctx, slot, `UNWIND $rows AS row
  MATCH (a:Genesis {space:$space,generation:$gen,id:row.src})
  MATCH (b:Genesis {space:$space,generation:$gen,id:row.dst})
  CREATE (a)-[:LINK {kind:row.kind,predicate:row.predicate,evidence:row.evidence}]->(b)`, params{"rows": rows})
		if err != nil {
			return err
		}
		edges += len(batch)
		if d.GraphProgress != nil {
			d.GraphProgress(nodes, edges)
		}
	}
	return nil
}
func (g *Graph) Validate(ctx context.Context, s State) error {
	rows, err := g.query(ctx, s, `MATCH (a:Genesis {space:$space,generation:$gen}) RETURN count(a),sum(COUNT { (a)-[:LINK]->() })`, nil)
	if err != nil {
		return err
	}
	if len(rows) != 1 || rows[0].Values[0] != int64(s.Nodes) || rows[0].Values[1] != int64(s.Edges) {
		return errors.New("Neo4j generation is incomplete")
	}
	return nil
}
func (g *Graph) Drop(ctx context.Context, s State) error {
	slot, err := g.physical(ctx, s)
	if err != nil {
		return err
	}
	for {
		rows, err := g.rawQuery(ctx, slot, "MATCH (n:Genesis {space:$space,generation:$gen}) WITH n LIMIT 2000 DETACH DELETE n RETURN count(*)", nil)
		if err != nil {
			return err
		}
		if rows[0].Values[0].(int64) == 0 {
			_, err = g.rawQuery(ctx, s, "MATCH (m:GenesisSlot {space:$space,generation:$gen}) DELETE m", nil)
			return err
		}
	}
}

// Match whole labels and aliases separately from names inside a question.
func (g *Graph) lookup(ctx context.Context, s State, q string, limit int, draft bool) ([]Hit, error) {
	rows, err := g.query(ctx, s, `MATCH (a:Genesis {space:$space,generation:$gen})
 WHERE a.kind IN ['artifact','section'] AND ($draft OR NOT a.draft)
 WITH a, CASE WHEN a.id=$id THEN 5 WHEN a.keys[0] IN $keys THEN 4
 WHEN any(k IN a.keys WHERE k IN $keys) THEN CASE WHEN a.kind="artifact" THEN 3 ELSE 1 END
 WHEN a.kind='artifact' AND any(k IN a.keys WHERE size(k)>=4 AND (' '+$q+' ') CONTAINS (' '+k+' ')) THEN 2
 WHEN any(w IN $words WHERE any(k IN a.keys WHERE (' '+k+' ') CONTAINS (' '+w+' '))) THEN 1 ELSE 0 END AS rank
 WHERE rank>0
 RETURN a.id,a.kind,a.doc,a.block,a.revision,a.path,a.label,a.draft,rank
 ORDER BY rank DESC, a.kind, size(a.label), a.id LIMIT $n`, params{"keys": Variants(q), "q": norm(q), "id": q, "words": words(q), "draft": draft, "n": limit})
	if err != nil {
		return nil, err
	}
	hits := []Hit{}
	for _, row := range rows {
		x := row.Values
		hits = append(hits, Hit{ID: x[0].(string), Kind: x[1].(string), Doc: x[2].(string), Block: int(x[3].(int64)), Revision: int(x[4].(int64)), Path: x[5].(string), Label: x[6].(string), Draft: x[7].(bool), Via: "graph", rank: int(x[8].(int64))})
	}
	return hits, nil
}

// Interleave addressed blocks across seeds. No body or quote is stored here.
func (g *Graph) expand(ctx context.Context, s State, seeds []Hit, limit int, draft bool) ([]Hit, error) {
	ids := []string{}
	for _, h := range seeds {
		ids = append(ids, h.ID)
	}
	rows, err := g.query(ctx, s, `UNWIND range(0,size($ids)-1) AS i
 MATCH (a:Genesis {space:$space,generation:$gen,id:$ids[i]})
 WHERE $draft OR NOT a.draft
 CALL (a) {
 MATCH (a)-[r:LINK]->(b:Genesis {space:$space,generation:$gen,kind:'block'})
 WHERE ($draft OR NOT b.draft)
 WITH b,min(CASE r.kind WHEN 'relation_source' THEN 0 WHEN 'assertion_source' THEN 1 ELSE 2 END) AS priority
 ORDER BY priority,b.block,b.doc LIMIT $n
 RETURN collect(b) AS blocks
 }
 UNWIND range(0,size(blocks)-1) AS j
 WITH i,j,blocks[j] AS b
 RETURN b.id,b.doc,b.block,b.revision,b.path,b.draft,i,j ORDER BY j,i LIMIT $max`, params{"ids": ids, "draft": draft, "n": limit, "max": limit * 4})
	if err != nil {
		return nil, err
	}
	var hits []Hit
	for _, row := range rows {
		x := row.Values
		hits = append(hits, Hit{ID: x[0].(string), Kind: "block", Doc: x[1].(string), Block: int(x[2].(int64)), Revision: int(x[3].(int64)), Path: x[4].(string), Draft: x[5].(bool), Label: seeds[x[6].(int64)].Label, Via: "graph"})
	}
	return hits, nil
}

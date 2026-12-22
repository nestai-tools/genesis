package indexes

import (
	"context"
	"encoding/json"
	"errors"

	"slices"
	"strings"

	"github.com/google/uuid"
)

// The receipt always identifies a fresh logical generation. A slot contains
// exactly one graph. Only a retired slot can be claimed by another writer.
// A published graph (including a generation shared by copies) is immutable.
func (g *Graph) physical(ctx context.Context, s State) (State, error) {
	rows, err := g.rawQuery(ctx, s, `MATCH (m:GenesisSlot {space:$space,generation:$gen}) RETURN m.slot`, nil)
	if err != nil {
		return s, err
	}
	if len(rows) > 1 {
		return s, errors.New("duplicate Neo4j generation")
	}
	if len(rows) == 1 {
		slot, ok := rows[0].Values[0].(string)
		if !ok || uuid.Validate(slot) != nil {
			return s, errors.New("invalid Neo4j slot")
		}
		s.Generation = slot
	}
	// Trials and older indexes use their logical generation directly.
	return s, nil
}

func (g *Graph) reserve(ctx context.Context, s State, rebuild bool) (State, bool, error) {
	if !rebuild {
		// Lock the record before rechecking eligibility. Two builds may run
		// concurrently when two checkouts share a space.
		rows, err := g.rawQuery(ctx, s, `MATCH (m:GenesisSlot {space:$space})
  WHERE m.available = true AND coalesce(m.pool,'')=$pool WITH m.slot AS candidate LIMIT 1
  MATCH (writer:GenesisSlot {space:$space,slot:candidate})
  SET writer.lease = coalesce(writer.lease,0)+1
  WITH writer WHERE writer.available = true
  SET writer.available=false,writer.generation=$gen RETURN writer.slot`, params{"pool": s.Pool})
		if err != nil {
			return s, false, err
		}
		if len(rows) > 0 {
			slot, ok := rows[0].Values[0].(string)
			if !ok || uuid.Validate(slot) != nil {
				return s, false, errors.New("invalid Neo4j slot")
			}
			s.Generation = slot
			return s, true, nil
		}
	}
	slot := uuid.NewString()
	_, err := g.rawQuery(ctx, s, `CREATE (:GenesisSlot {space:$space,slot:$slot,generation:$gen,pool:$pool,available:false})`, params{"slot": slot, "pool": s.Pool})
	s.Generation = slot
	return s, false, err
}

// Recycle is invoked only by RecordPublication after verifying that no
// checkout references the superseded generation. Keep one spare during a
// series of reviews. Its temporary ID is visible to normal garbage collection.
func (r *Runtime) Recycle(ctx context.Context, s State) error {
	if s.Generation == "" {
		return nil
	}
	if r.graph == nil {
		return r.Drop(ctx, s)
	}
	rows, err := r.graph.rawQuery(ctx, s, `MATCH (m:GenesisSlot {space:$space,generation:$gen})
 WHERE NOT EXISTS { MATCH (other:GenesisSlot {space:$space,available:true}) WHERE coalesce(other.pool,'')=coalesce(m.pool,'') }
 SET m.available=true,m.generation=$spare RETURN m.slot`, params{"spare": uuid.NewString()})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return r.Drop(ctx, s)
	}
	if r.vectors != nil {
		return r.vectors.Drop(ctx, s)
	}
	return nil
}

// Store one fingerprint for node properties and another for the entire
// outgoing multiset. Removing or changing one edge only rewrites its source's
// adjacency list. The edge hash includes direction, evidence and duplicates.
type graphStamp struct{ node, links string }

func stamps(d *Dataset) map[string]graphStamp {
	out := make(map[string]graphStamp, len(d.Nodes))
	adjacency := map[string][]string{}
	for _, e := range d.Edges {
		raw, _ := json.Marshal(e)
		adjacency[e.From] = append(adjacency[e.From], string(raw))
	}
	for _, n := range d.Nodes {
		n.Text = "" // text is not stored in Neo4j
		raw, _ := json.Marshal(n)
		edges := adjacency[n.ID]
		slices.Sort(edges)
		out[n.ID] = graphStamp{Hash(string(raw)), Hash(strings.Join(edges, "\n"))}
	}
	return out
}

type graphChanges struct {
	nodes          []Node
	edges          []Edge
	remove, unlink []string
}

func changes(d *Dataset, old, next map[string]graphStamp) graphChanges {
	var delta graphChanges
	for id, prev := range old {
		if item, ok := next[id]; !ok {
			delta.remove = append(delta.remove, id)
		} else if prev.links != item.links {
			delta.unlink = append(delta.unlink, id)
		}
	}
	for _, n := range d.Nodes {
		if old[n.ID] != next[n.ID] {
			delta.nodes = append(delta.nodes, n)
		}
	}
	for _, e := range d.Edges {
		if old[e.From].links != next[e.From].links {
			delta.edges = append(delta.edges, e)
		}
	}
	return delta
}

func (g *Graph) patch(ctx context.Context, slot State, d *Dataset, next map[string]graphStamp) (graphChanges, error) {
	rows, err := g.rawQuery(ctx, slot, `MATCH (n:Genesis {space:$space,generation:$gen})
 RETURN n.id,n.fingerprint,n.outgoing`, nil)
	if err != nil {
		return graphChanges{}, err
	}
	old := make(map[string]graphStamp, len(rows))
	for _, r := range rows {
		id, ok := r.Values[0].(string)
		if !ok {
			return graphChanges{}, errors.New("invalid recycled Neo4j node")
		}
		node, _ := r.Values[1].(string)
		links, _ := r.Values[2].(string)
		old[id] = graphStamp{node, links}
	}
	delta := changes(d, old, next)
	for _, op := range []struct {
		ids   []string
		query string
	}{
		{delta.remove, `DETACH DELETE n`},
		{delta.unlink, `MATCH (n)-[r:LINK]->() DELETE r`},
	} {
		for ids := range slices.Chunk(op.ids, 1000) {
			if err := d.checkpoint(ctx); err != nil {
				return graphChanges{}, err
			}
			if _, err := g.rawQuery(ctx, slot, `UNWIND $ids AS id MATCH (n:Genesis {space:$space,generation:$gen,id:id}) `+op.query, params{"ids": ids}); err != nil {
				return graphChanges{}, err
			}
		}
	}
	return delta, nil
}

package indexes

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
)

// BlockRef is the common key of FTS5, Neo4j and the Markdown source reader.
// Neither prose nor paths returned by the graph may reach the answer model.
type BlockRef struct {
	Document         string
	Revision, Number int
}

func (b BlockRef) ID() string { return fmt.Sprintf("block:%s:%d", b.Document, b.Number) }

type Neighborhood struct {
	Cards  []string
	Blocks []BlockRef
}

// Match exact names and aliases independently of the block matches. In the
// reverse direction an FTS hit can identify both sides of a documented relation.
const hybridRoots = `CALL () {
  UNWIND $blocks AS x
  MATCH (b:Genesis {space:$space,generation:$gen,id:x.id})<-[r:LINK]-(a:Genesis {space:$space,generation:$gen})
  WHERE b.kind='block' AND b.doc=x.doc AND b.revision=x.rev AND b.block=x.num
    AND NOT b.draft AND a.kind='artifact' AND NOT a.draft
    AND r.kind IN ['assertion_source','relation_source','target_source','mention_source']
  RETURN a.id AS id,x.rank AS priority
  UNION ALL
  MATCH (a:Genesis {space:$space,generation:$gen,kind:'artifact'})
  WHERE NOT a.draft AND any(k IN a.keys WHERE k IN $terms)
  RETURN a.id AS id,-1 AS priority
}
WITH id,min(priority) AS priority,count(*) AS hits
RETURN id ORDER BY priority,hits DESC,id LIMIT 16`

// A hop is a direct, accepted card-to-card relationship. Bound the fan-out
// per card before iterating the next level. Never follow a path via a shared
// topic, an inferred conclusion or a document containing thousands of blocks.
const hybridLinks = `UNWIND range(0,size($ids)-1) AS i
MATCH (a:Genesis {space:$space,generation:$gen,id:$ids[i]})
WHERE a.kind='artifact' AND NOT a.draft
CALL (a) {
  MATCH (a)-[r:LINK]-(b:Genesis {space:$space,generation:$gen,kind:'artifact'})
  WHERE r.kind='relation' AND NOT b.draft
  MATCH (e:Genesis {space:$space,generation:$gen,id:r.evidence})
  WHERE e.kind='evidence' AND NOT e.draft
  WITH b,e,CASE WHEN any(k IN b.keys WHERE k IN $terms) THEN 0 ELSE 1 END AS rank
  ORDER BY rank,b.id,e.id LIMIT 8
  RETURN collect([b.id,e.doc,e.revision,e.block]) AS hits
}
UNWIND range(0,size(hits)-1) AS j
RETURN hits[j] AS hit ORDER BY j,i`

const hybridFacts = `UNWIND range(0,size($ids)-1) AS i
MATCH (a:Genesis {space:$space,generation:$gen,id:$ids[i]})
WHERE a.kind='artifact' AND NOT a.draft
CALL (a) {
  MATCH (a)-[r:LINK]->(b:Genesis {space:$space,generation:$gen})
  WHERE NOT b.draft AND ((b.kind='block' AND r.kind IN ['assertion_source','relation_source','target_source','mention_source'])
     OR (b.kind='event' AND r.kind='event'))
  WITH b,min(CASE r.kind WHEN 'assertion_source' THEN 0 WHEN 'event' THEN 1 WHEN 'mention_source' THEN 3 ELSE 2 END) AS rank
  ORDER BY rank,b.doc,b.block,b.id LIMIT 6
  RETURN collect([a.id,b.doc,b.revision,b.block]) AS hits
}
UNWIND range(0,size(hits)-1) AS j
RETURN hits[j] AS hit ORDER BY j,i`

// Related returns only addresses. The caller must verify the live receipt,
// source revisions and every selected address before passing any text to AI.
func (r *Runtime) Related(ctx context.Context, s State, blocks []BlockRef, names []string, depth int) (Neighborhood, error) {
	var out Neighborhood
	if !s.Readable() || s.Phase != "accepted" || s.Space == "" || s.Generation == "" || depth < 1 || depth > 2 || len(blocks) > 24 || len(names) > 6 {
		return out, errors.New("invalid graph scope or search bounds")
	}
	inputs := make([]params, 0, len(blocks))
	for i, b := range blocks {
		inputs = append(inputs, params{"id": b.ID(), "rank": i, "doc": b.Document, "rev": b.Revision, "num": b.Number})
	}
	terms := []string{}
	for _, q := range names {
		terms = append(terms, Variants(q)...)
	}
	if len(terms)+len(inputs) == 0 {
		return out, nil
	}
	// All hops must refer to the same physical graph. The caller checks
	// that the publication did not change before using these addresses.
	slot, err := r.graph.physical(ctx, s)
	if err != nil {
		return out, err
	}
	rows, err := r.graph.rawQuery(ctx, slot, hybridRoots, params{"blocks": inputs, "terms": terms})
	if err != nil {
		return out, err
	}
	invalid := errors.New("invalid graph response")
	for _, row := range rows {
		id, ok := row.Values[0].(string)
		if !ok || uuid.Validate(id) != nil {
			return Neighborhood{}, invalid
		}
		out.Cards = append(out.Cards, id)
	}
	frontier := slices.Clone(out.Cards)
	visited := map[string]bool{}
	for _, id := range frontier {
		visited[id] = true
	}
	seen := map[BlockRef]bool{}
	for level := 0; level <= depth && len(frontier) > 0; level++ {
		var next []string
		var sources [2][]BlockRef
		for k, query := range []string{hybridLinks, hybridFacts} {
			if k == 0 && level == depth {
				continue
			}
			rows, err := r.graph.rawQuery(ctx, slot, query, params{"ids": frontier, "terms": terms})
			if err != nil {
				return Neighborhood{}, err
			}
			for _, row := range rows {
				hit, ok := row.Values[0].([]any)
				if !ok || len(hit) != 4 {
					return Neighborhood{}, invalid
				}
				id, _ := hit[0].(string)
				doc, _ := hit[1].(string)
				rev, _ := hit[2].(int64)
				n, _ := hit[3].(int64)
				if uuid.Validate(id) != nil || strings.TrimSpace(doc) == "" || rev < 1 || n < 1 {
					return Neighborhood{}, invalid
				}
				if k == 0 && !visited[id] && len(next) < 16 {
					next = append(next, id)
					visited[id] = true
				}
				sources[k] = append(sources[k], BlockRef{doc, int(rev), int(n)})
			}
		}
		// Reserve room for evidence reached on later hops.
		end := len(out.Blocks) + 16
		for i := 0; i < max(len(sources[0]), len(sources[1])) && len(out.Blocks) < end; i++ {
			for _, list := range sources {
				if i < len(list) && !seen[list[i]] && len(out.Blocks) < end {
					out.Blocks = append(out.Blocks, list[i])
					seen[list[i]] = true
				}
			}
		}
		frontier = next
	}
	return out, ctx.Err()
}

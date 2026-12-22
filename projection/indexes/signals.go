package indexes

import (
	"context"
	"slices"
)

// Signals are read once per generation for large offline selection jobs.
// Dot products are computed over the normalized local Qwen3 embeddings, avoiding
// one database round trip per artifact and per document.
type Block struct {
	Doc    string
	Number int
}
type Signals struct {
	Artifacts map[string][]float32
	Sections  map[Block][]float32
	Anchors   map[string][]Block
	Neighbors map[string][]string
	Labels    map[string]string
	Types     map[string]string
}

func (r *Runtime) Signals(ctx context.Context, s State) (*Signals, error) {
	m := &Signals{map[string][]float32{}, map[Block][]float32{}, map[string][]Block{}, map[string][]string{}, map[string]string{}, map[string]string{}}
	if r.vectors != nil {
		rows, err := r.vectors.db.Query(ctx, `SELECT id,kind,doc,block,label,embedding::real[] FROM genesis_nodes JOIN genesis_vectors USING(space,hash)
   WHERE space=$1 AND generation=$2 AND kind in ('section','artifact') ORDER BY id`, s.Space, s.Generation)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id, kind, doc, label string
			var b int
			var vec []float32
			if err := rows.Scan(&id, &kind, &doc, &b, &label, &vec); err != nil {
				return nil, err
			}
			if err := validateVector(vec); err != nil {
				rows.Close()
				return nil, err
			}
			if kind == "artifact" {
				m.Artifacts[id] = vec
				m.Labels[id] = label
			} else {
				m.Sections[Block{doc, b}] = vec
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	if r.graph != nil {
		rows, err := r.graph.query(ctx, s, `MATCH (a:Genesis {space:$space,generation:$gen})-[:LINK]->(b:Genesis {space:$space,generation:$gen})
    WHERE a.kind='artifact' AND b.kind IN ['artifact','block']
    RETURN DISTINCT a.id,a.label,b.kind,b.id,b.label,b.doc,b.block,a.type,b.type ORDER BY a.id,b.id`, nil)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			x := row.Values
			id := x[0].(string)
			m.Labels[id] = x[1].(string)
			if x[2] == "block" {
				m.Anchors[id] = append(m.Anchors[id], Block{x[5].(string), int(x[6].(int64))})
				continue
			}
			other := x[3].(string)
			m.Types[id], _ = x[7].(string)
			m.Types[other], _ = x[8].(string)
			m.Labels[other] = x[4].(string)
			m.Neighbors[id] = append(m.Neighbors[id], other)
			m.Neighbors[other] = append(m.Neighbors[other], id)
		}
		for k, list := range m.Neighbors {
			slices.Sort(list)
			m.Neighbors[k] = slices.Compact(list)
		}
	}
	return m, nil
}
func Similarity(a, b []float32) float32 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot float32
	for i, x := range a {
		dot += x * b[i]
	}
	return dot
}

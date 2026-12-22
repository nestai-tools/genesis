package indexes

import (
	"context"
	"errors"
	"fmt"

	"github.com/nestai-tools/genesis/internal/workspace"
)

// Inventory counts generations without loading text, vectors or names.
func (r *Runtime) Inventory(ctx context.Context) ([]workspace.ProjectionUsage, error) {
	if r.graph == nil || r.vectors == nil {
		return nil, errors.New("gc requires both database adapters")
	}
	type key struct{ space, gen string }
	rows, err := r.graph.query(ctx, State{}, `MATCH (n:Genesis) WHERE n.space IS NOT NULL AND n.generation IS NOT NULL
	 WITH n.space AS space,n.generation AS slot,count(n) AS nodes
 OPTIONAL MATCH (m:GenesisSlot {space:space,slot:slot})
 RETURN space,coalesce(m.generation,slot),nodes`, nil)
	if err != nil {
		return nil, err
	}
	out := []workspace.ProjectionUsage{}
	locations := map[key]int{}
	for _, row := range rows {
		space, ok := row.Values[0].(string)
		gen, valid := row.Values[1].(string)
		if !ok || !valid || space == "" || gen == "" {
			return nil, fmt.Errorf("invalid Neo4j generation properties")
		}
		locations[key{space, gen}] = len(out)
		out = append(out, workspace.ProjectionUsage{Space: space, Generation: gen, Nodes: row.Values[2].(int64)})
	}
	var nodes, vectors bool
	if err := r.vectors.db.QueryRow(ctx, `SELECT to_regclass('genesis_nodes') IS NOT NULL,to_regclass('genesis_vectors') IS NOT NULL`).Scan(&nodes, &vectors); err != nil {
		return nil, err
	}
	if !nodes && !vectors {
		return out, nil
	}
	if !nodes || !vectors {
		return nil, errors.New("incomplete pgvector schema")
	}
	results, err := r.vectors.db.Query(ctx, `SELECT space,generation,count(*),0::bigint,sum(pg_column_size(n))
	FROM genesis_nodes n GROUP BY space,generation
	UNION ALL SELECT space,'',0::bigint,count(*),sum(pg_column_size(v.embedding)) FROM genesis_vectors v
	WHERE NOT EXISTS (SELECT FROM genesis_nodes n WHERE n.space=v.space AND n.hash=v.hash) GROUP BY space`)
	if err != nil {
		return nil, err
	}
	defer results.Close()
	for results.Next() {
		var v workspace.ProjectionUsage
		if err := results.Scan(&v.Space, &v.Generation, &v.Entries, &v.Unused, &v.Bytes); err != nil {
			return nil, err
		}
		if i, ok := locations[key{v.Space, v.Generation}]; ok {
			out[i].Entries, out[i].Bytes = v.Entries, v.Bytes
		} else {
			out = append(out, v)
		}
	}
	return out, results.Err()
}

// Keep vector pruning separate from generation removal. Recheck references
// inside PostgreSQL while holding the same advisory lock as publishers.
func (r *Runtime) Retire(ctx context.Context, item workspace.ProjectionUsage) error {
	if item.Space == "" {
		return errors.New("empty projection namespace")
	}
	if item.Generation != "" && item.Nodes > 0 {
		if err := r.graph.Drop(ctx, State{Space: item.Space, Generation: item.Generation}); err != nil {
			return err
		}
	}
	if item.Entries == 0 && item.Unused == 0 {
		return nil
	}
	unlock, err := r.vectors.lock(ctx, item.Space)
	if err != nil {
		return err
	}
	defer unlock()
	if item.Generation != "" {
		// Only hashes retired here can be collected immediately. Unrelated
		// orphan vectors must pass the independent observation window.
		tx, err := r.vectors.db.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		rows, err := tx.Query(ctx, "DELETE FROM genesis_nodes WHERE space=$1 AND generation=$2 RETURNING hash", item.Space, item.Generation)
		if err != nil {
			return err
		}
		var hashes []string
		for rows.Next() {
			var hash string
			if err := rows.Scan(&hash); err != nil {
				rows.Close()
				return err
			}
			hashes = append(hashes, hash)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM genesis_vectors v WHERE v.space=$1 AND v.hash=ANY($2::text[])
		 AND NOT EXISTS(SELECT FROM genesis_nodes n WHERE n.space=v.space AND n.hash=v.hash)`, item.Space, hashes); err != nil {
			return err
		}
		return tx.Commit(ctx)
	} else if item.Unused > 0 {
		_, err = r.vectors.db.Exec(ctx, `DELETE FROM genesis_vectors v WHERE v.space=$1
		 AND NOT EXISTS(SELECT FROM genesis_nodes n WHERE n.space=v.space AND n.hash=v.hash)`, item.Space)
	}
	return err
}

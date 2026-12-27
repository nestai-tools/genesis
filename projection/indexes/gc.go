package indexes

import (
	"context"
	"errors"
	"fmt"

	"github.com/nestai-tools/genesis/internal/workspace"
)

// Inventory counts Neo4j generations without loading source content.
func (r *Runtime) Inventory(ctx context.Context) ([]workspace.ProjectionUsage, error) {
	rows, err := r.graph.query(ctx, State{}, `MATCH (n:Genesis) WHERE n.space IS NOT NULL AND n.generation IS NOT NULL
	 WITH n.space AS space,n.generation AS slot,count(n) AS nodes
 OPTIONAL MATCH (m:GenesisSlot {space:space,slot:slot})
 RETURN space,coalesce(m.generation,slot),nodes`, nil)
	if err != nil {
		return nil, err
	}
	out := []workspace.ProjectionUsage{}
	for _, row := range rows {
		space, ok := row.Values[0].(string)
		gen, valid := row.Values[1].(string)
		if !ok || !valid || space == "" || gen == "" {
			return nil, fmt.Errorf("invalid Neo4j generation properties")
		}
		out = append(out, workspace.ProjectionUsage{Space: space, Generation: gen, Nodes: row.Values[2].(int64)})
	}
	return out, nil
}

func (r *Runtime) Retire(ctx context.Context, item workspace.ProjectionUsage) error {
	if item.Space == "" || item.Generation == "" {
		return errors.New("empty graph namespace or generation")
	}
	return r.Drop(ctx, State{Space: item.Space, Generation: item.Generation})
}

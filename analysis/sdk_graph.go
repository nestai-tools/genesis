package analysis

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/projection"
	"github.com/nestai-tools/genesis/projection/indexes"
)

// Filter before encoding cards. In particular a request for titles should
// never have to serialize the evidence or inferred facts for those cards.
func (v *View) selectedEntities(cards bool, filters []projection.Filter) []map[string]any {
	rows := make([]map[string]any, 0)
	for _, e := range v.Entities {
		row := map[string]any{}
		for _, filter := range filters {
			if len(filter.Types) > 0 && !slices.Contains(filter.Types, e.Type) {
				continue
			}
			row["type"] = e.Type
			for _, name := range filter.Fields {
				switch name {
				case "id":
					row[name] = e.ID
				case "label":
					row[name] = e.Label
				case "description":
					row[name] = e.Description
				case "aliases":
					row[name] = e.Aliases
				case "card":
					row[name] = e.Card
				case "counts":
					row[name] = e.Counts
				case "reviews":
					if len(e.Reviews) > 0 {
						row[name] = e.Reviews
					}
				case "facts":
					if cards {
						row[name] = v.Rows[e.ID]
					}
				case "inferred":
					if cards {
						row[name] = v.Inferred[e.ID]
					}
				}
			}
			if len(filter.Fields) == 0 {
				row["id"], row["label"], row["description"], row["aliases"], row["card"], row["counts"] = e.ID, e.Label, e.Description, e.Aliases, e.Card, e.Counts
				if len(e.Reviews) > 0 {
					row["reviews"] = e.Reviews
				}
				if cards {
					row["facts"], row["inferred"] = v.Rows[e.ID], v.Inferred[e.ID]
				}
			}
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	return rows
}

// Build only the approved induced graph. Never follow a neighbor to another
// neighbor during selection. Keep the evidence IDs required by Explore.
func scopedData(ctx context.Context, v *View, scope projection.GraphScope) (*indexes.Dataset, error) {
	seeds := map[string]bool{}
	keep := map[string]bool{}
	types := map[string]string{}
	for _, e := range v.Entities {
		types[e.ID] = e.Type
		if slices.Contains(scope.Types, e.Type) {
			seeds[e.ID] = true
			keep[e.ID] = true
		}
	}
	var relations []Fact
	consider := func(f Fact) {
		if seeds[f.Subject] && slices.Contains(scope.Neighbors, types[f.Target]) {
			keep[f.Target] = true
		}
		if seeds[f.Target] && slices.Contains(scope.Neighbors, types[f.Subject]) {
			keep[f.Subject] = true
		}
		relations = append(relations, f)
	}
	for _, e := range v.Entities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !seeds[e.ID] && !slices.Contains(scope.Neighbors, e.Type) {
			continue
		}
		for _, f := range v.Rows[e.ID] {
			if f.Kind == "relation" && f.Subject == e.ID && f.Source != nil && !f.Source.Archived {
				consider(f)
			}
		}
		if scope.Inferred {
			for _, f := range v.Inferred[e.ID] {
				if f.Subject == e.ID && slices.ContainsFunc(f.Sources, func(c *Citation) bool { return c != nil && !c.Archived }) {
					consider(f)
				}
			}
		}
	}
	d := &indexes.Dataset{}
	for _, e := range v.Entities {
		if !keep[e.ID] {
			continue
		}
		text := strings.Join([]string{e.Label, e.Type, strings.Join(e.Aliases, ", "), e.Description}, "\n")
		d.Nodes = append(d.Nodes, indexes.Node{ID: e.ID, Kind: "artifact", Label: e.Label, Type: e.Type, Names: e.Aliases, Text: text, Path: e.Card, Tokens: projection.Tokens(text)})
	}
	cited := map[string]bool{}
	cite := func(c *Citation) {
		if !cited[c.ID] {
			cited[c.ID] = true
			d.Nodes = append(d.Nodes, indexes.Node{ID: c.ID, Kind: "evidence", Doc: c.DocumentID, Block: c.Block, Revision: c.Revision, Path: c.Path})
		}
	}
	for _, f := range relations {
		if !keep[f.Subject] || !keep[f.Target] {
			continue
		}
		e := indexes.Edge{From: f.Subject, To: f.Target, Kind: f.Kind, Predicate: f.Predicate}
		if f.Kind == "inferred" {
			e.Evidence = f.ID
			d.Nodes = append(d.Nodes, indexes.Node{ID: f.ID, Kind: "inferred", Label: f.Predicate})
			for _, c := range f.Sources {
				if c == nil || c.Archived {
					continue
				}
				cite(c)
				d.Edges = append(d.Edges, indexes.Edge{From: f.ID, To: c.ID, Kind: "supported"})
			}
		} else {
			cite(f.Source)
			e.Evidence = f.Source.ID
		}
		d.Edges = append(d.Edges, e)
	}
	return d, nil
}

// Backend identities describe stored data, independently of recipe layout,
// the current Git commit and unrelated changes to approved knowledge.
func datasetKey(id string, d *indexes.Dataset) string {
	nodes := make([]indexes.Node, 0, len(d.Nodes))
	edges := d.Edges
	if id == "pgvector" {
		edges = nil
	}
	for _, n := range d.Nodes {
		if id == "pgvector" {
			if !n.Entry() {
				continue
			}
		} else {
			n.Text = ""
		}
		nodes = append(nodes, n)
	}
	raw, _ := json.Marshal([]any{indexes.Format, indexes.Model, id, nodes, edges})
	return projection.Hash(raw)
}

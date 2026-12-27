package instance

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/projection"
)

// GraphFromFiles builds a graph from the validated intermediate results
// of one SDK definition without having to publish its working tables.
func GraphFromFiles(d projection.Definition, files projection.Files) (Graph, error) {
	return graphFromFiles(files, d.Graph, d.SourceTables())
}

// PublishedGraph resolves only data from pinned files. A published card
// does not grant access to endpoints in today's workspace.
func PublishedGraph(p projection.Published) (Graph, error) {
	tables := make(map[string]projection.SourceTable)
	for _, step := range p.Steps {
		for file := range step.Outputs {
			tables[file] = step.Tables[file]
		}
	}
	return graphFromFiles(p.Files, p.Steps[p.Target].Scope, tables)
}

func graphFromFiles(files projection.Files, scope *projection.GraphScope, tables map[string]projection.SourceTable) (Graph, error) {
	g := emptyGraph("base")
	nodes := map[string]Node{}
	edges := map[string]Edge{}
	addNode := func(n Node) error {
		if !identifier.MatchString(n.ID) || strings.TrimSpace(n.Label) == "" {
			return fmt.Errorf("invalid projection node %q", n.ID)
		}
		n.Provenance = Provenance{Origin: "base"}
		if old, ok := nodes[n.ID]; ok {
			if old.Label != n.Label || old.Type != "" && n.Type != "" && old.Type != n.Type {
				return fmt.Errorf("conflicting projection node %q", n.ID)
			}
			if n.Type == "" {
				n.Type = old.Type
			}
			if len(n.Aliases) == 0 {
				n.Aliases = old.Aliases
			}
			if n.Description == "" {
				n.Description = old.Description
			}
			if n.Card == "" {
				n.Card = old.Card
			}
			if n.Properties == nil {
				n.Properties = old.Properties
			}
		}
		nodes[n.ID] = n
		return nil
	}
	addEdge := func(e Edge) error {
		if e.Kind == "" {
			e.Kind = "relation"
		}
		if e.Kind == "inferred" && scope != nil && !scope.Full && !scope.Inferred {
			return nil
		}
		if e.Source != nil && e.Source.Archived {
			return nil
		}
		if len(e.Sources) > 0 {
			e.Sources = slices.DeleteFunc(e.Sources, func(c *analysis.Citation) bool {
				return c == nil || c.Archived
			})
			if e.Source == nil && len(e.Sources) == 0 {
				return nil
			}
		}
		e.Provenance = Provenance{Origin: "base"}
		if e.ID == "" {
			e.ID = "link-" + legacyHash(e)
		}
		if !identifier.MatchString(e.ID) || e.From == "" || e.To == "" || e.Predicate == "" {
			return fmt.Errorf("invalid projection edge %q", e.ID)
		}
		if old, ok := edges[e.ID]; ok {
			if old.From != e.From || old.To != e.To || old.Predicate != e.Predicate || old.Kind != e.Kind {
				return fmt.Errorf("conflicting projection edge %q", e.ID)
			}
			if old.Source != nil || len(old.Sources) > 0 {
				return nil
			}
		}
		edges[e.ID] = e
		return nil
	}
	addFact := func(f analysis.Fact) error {
		if f.Target == "" || f.Subject == "" || f.Predicate == "" || f.Kind != "" && f.Kind != "relation" && f.Kind != "inferred" {
			return nil
		}
		return addEdge(Edge{ID: f.ID, Kind: f.Kind, From: f.Subject, To: f.Target, Predicate: f.Predicate, Source: f.Source, Sources: f.Sources})
	}
	// A Go projection can explicitly publish its graph. This takes precedence
	// over unrelated helper tables such as a complete dictionary of objects.
	explicit := ""
	for _, file := range []string{"graph.gfb", "graf.gfb", "graph.json", "graf.json"} {
		if wire.IsFrame([]byte(files[file])) || strings.HasPrefix(strings.TrimSpace(files[file]), "{") {
			explicit = file
			break
		}
	}
	if explicit != "" {
		var data struct {
			Nodes []Node `json:"nodes"`
			Edges []struct {
				Edge
				Subject string `json:"subject"`
				Target  string `json:"target"`
			} `json:"edges"`
		}
		if err := wire.Decode([]byte(files[explicit]), &data); err != nil {
			return g, err
		}
		for _, n := range data.Nodes {
			if err := addNode(n); err != nil {
				return g, err
			}
		}
		for _, r := range data.Edges {
			e := r.Edge
			if e.From == "" {
				e.From = r.Subject
			}
			if e.To == "" {
				e.To = r.Target
			}
			if err := addEdge(e); err != nil {
				return g, err
			}
		}
	} else {
		for _, file := range sortedKeys(files) {
			raw := files[file]
			if !strings.HasSuffix(file, wire.Extension) && (!strings.HasSuffix(file, ".json") || !strings.HasPrefix(strings.TrimSpace(raw), "[")) {
				continue
			}
			table := tables[file]
			switch table.Source {
			case "sections", "assertions", "mentions", "events", "time_links":
				continue
			}
			rows, err := wire.Rows([]byte(raw))
			if err != nil {
				if file == "instance.gfb" {
					continue
				}
				return g, err
			}
			for _, record := range rows {
				var row struct {
					Aliases     []string        `json:"aliases"`
					ID          string          `json:"id"`
					Label       string          `json:"label"`
					Type        string          `json:"type"`
					Description string          `json:"description"`
					Card        string          `json:"card"`
					Facts       []analysis.Fact `json:"facts"`
					Inferred    []analysis.Fact `json:"inferred"`
				}
				if record.Decode(&row) != nil {
					continue
				}
				if row.ID != "" && row.Label != "" && table.Source != "relations" {
					if row.Type == "" {
						row.Type = table.Type
					}
					if err := addNode(Node{ID: row.ID, Label: row.Label, Type: row.Type, Card: row.Card, Description: row.Description, Aliases: row.Aliases}); err != nil {
						return g, err
					}
				} else {
					var f analysis.Fact
					if record.Decode(&f) == nil {
						if err := addFact(f); err != nil {
							return g, err
						}
					}
				}
				for _, f := range row.Facts {
					if err := addFact(f); err != nil {
						return g, err
					}
				}
				for _, f := range row.Inferred {
					f.Kind = "inferred"
					if err := addFact(f); err != nil {
						return g, err
					}
				}
			}
		}
	}
	keep := map[string]bool{}
	for id, n := range nodes {
		if scope == nil || scope.Full || slices.Contains(scope.Types, n.Type) {
			keep[id] = true
		}
	}
	if scope != nil && !scope.Full {
		for _, e := range edges {
			a, b := nodes[e.From], nodes[e.To]
			if slices.Contains(scope.Types, a.Type) && slices.Contains(scope.Neighbors, b.Type) {
				keep[b.ID] = true
			}
			if slices.Contains(scope.Types, b.Type) && slices.Contains(scope.Neighbors, a.Type) {
				keep[a.ID] = true
			}
		}
	}
	for _, id := range sortedKeys(nodes) {
		if keep[id] {
			g.Nodes = append(g.Nodes, nodes[id])
		}
	}
	for _, id := range sortedKeys(edges) {
		e := edges[id]
		if explicit != "" && (nodes[e.From].ID == "" || nodes[e.To].ID == "") {
			return g, fmt.Errorf("unresolved projection edge %q", id)
		}
		if keep[e.From] && keep[e.To] {
			if keep[id] {
				return g, fmt.Errorf("duplicate projection ID %q", id)
			}
			g.Edges = append(g.Edges, e)
		}
	}
	return g, nil
}

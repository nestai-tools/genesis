package watchui

import (
	"fmt"

	"github.com/nestai-tools/genesis/analysis"
)

// IndexPhase and IndexDetails are shared by the dashboard and text status.
func IndexPhase(phase string) string {
	switch phase {
	case "preparing":
		return "Preparing indexes"
	case "embedding":
		return "Qwen3 embeddings"
	case "writing_entries":
		return "Writing pgvector entries"
	case "graph":
		return "Writing Neo4j graph"
	case "validating":
		return "Validating indexes"
	case "publishing":
		return "Publishing indexes"
	case "published":
		return "Indexes published"
	default:
		return clean(phase)
	}
}

func IndexDetails(x analysis.IndexProgress) []string {
	var rows []string
	if x.Backend != "neo4j" && x.Entries > 0 {
		rows = append(rows, fmt.Sprintf("pgvector  %s/%s embedded · %s reused · %s entries", number(x.Embedded), number(max(0, x.Entries-x.Reused)), number(x.Reused), number(x.Entries)))
	}
	if x.Backend != "pgvector" && x.TotalNodes > 0 {
		rows = append(rows, fmt.Sprintf("Neo4j  %s/%s nodes · %s/%s edges", number(x.Nodes), number(x.TotalNodes), number(x.Edges), number(x.TotalEdges)))
	}
	if x.ReusedNodes > 0 || x.ReusedEdges > 0 {
		rows = append(rows, fmt.Sprintf("Neo4j reused %s nodes · %s edges", number(x.ReusedNodes), number(x.ReusedEdges)))
	}
	return rows
}

package watchui

import (
	"fmt"

	"github.com/nestai-tools/genesis/analysis"
)

// IndexPhase and IndexDetails are shared by the dashboard and text status.
func IndexPhase(phase string) string {
	switch phase {
	case "preparing":
		return "Preparing Neo4j graph"
	case "graph":
		return "Writing Neo4j graph"
	case "validating":
		return "Validating Neo4j graph"
	case "publishing":
		return "Publishing Neo4j graph"
	case "published":
		return "Neo4j graph published"
	default:
		return "Neo4j graph"
	}
}

func IndexDetails(x analysis.IndexProgress) []string {
	var rows []string
	if x.TotalNodes > 0 {
		rows = append(rows, fmt.Sprintf("Neo4j  %s/%s nodes · %s/%s edges", number(x.Nodes), number(x.TotalNodes), number(x.Edges), number(x.TotalEdges)))
	}
	if x.ReusedNodes > 0 || x.ReusedEdges > 0 {
		rows = append(rows, fmt.Sprintf("Neo4j reused %s nodes · %s edges", number(x.ReusedNodes), number(x.ReusedEdges)))
	}
	return rows
}

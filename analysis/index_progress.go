package analysis

import (
	"context"

	"github.com/nestai-tools/genesis/projection/indexes"
)

// IndexProgress records the visible steps of Neo4j publication.
type IndexProgress struct {
	Backend     string `json:"backend"`
	Phase       string `json:"phase"`
	Nodes       int    `json:"nodes"`
	TotalNodes  int    `json:"total_nodes"`
	Edges       int    `json:"edges"`
	ReusedNodes int    `json:"reused_nodes,omitempty"`
	ReusedEdges int    `json:"reused_edges,omitempty"`
	TotalEdges  int    `json:"total_edges"`
}

func (p *Progress) IndexBuild() *IndexProgress {
	if p == nil || p.Stage != "project.indexes" || len(p.Tasks) != 1 || p.Tasks[0].Indexing.Phase == "" {
		return nil
	}
	return &p.Tasks[0].Indexing
}

// A standalone build owns its tracker. A process step borrows the existing
// task so it cannot overwrite the process run ID or finish its parent.
func trackIndexBuild(ctx context.Context, root string, s *indexes.State, data *indexes.Dataset) (context.Context, func(bool), error) {
	var own *progressTracker
	if _, nested := ctx.Value(taskKey{}).(taskReporter); !nested {
		var err error
		own, err = beginProgress(ctx, root, "step")
		if err != nil {
			return ctx, nil, err
		}
		own.stage([]Step{{Action: "project.indexes"}})
		ctx = own.task(ctx, 0)
	}
	reportTask(ctx, func(p *TaskProgress) {
		p.Indexing = IndexProgress{Backend: s.Backend, Phase: "preparing"}
		p.Indexing.TotalNodes = len(data.Nodes)
		p.Indexing.TotalEdges = len(data.Edges)
	})
	data.Checkpoint = checkpoint
	data.GraphProgress = func(nodes, edges int) {
		reportTask(ctx, func(p *TaskProgress) {
			p.Indexing.Phase = "graph"
			p.Indexing.Nodes, p.Indexing.Edges = nodes, edges
			p.Indexing.ReusedNodes, p.Indexing.ReusedEdges = s.ReusedNodes, s.ReusedEdges
		})
	}
	data.Validating = func() {
		reportTask(ctx, func(p *TaskProgress) { p.Indexing.Phase = "validating" })
	}
	return ctx, func(success bool) {
		if success {
			reportTask(ctx, func(p *TaskProgress) {
				p.Indexing.Phase = "published"
				p.Finished = true
			})
		}
		if own != nil {
			phase := "failed"
			if success {
				phase = "complete"
			} else if ctx.Err() != nil {
				phase = "stopped"
			}
			own.close(phase)
		}
	}, nil
}

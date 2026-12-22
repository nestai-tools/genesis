package analysis

import (
	"context"

	"github.com/nestai-tools/genesis/projection"
)

func runProjection(ctx context.Context, root string, r projection.Runtime, snap projection.Snapshot, opt projection.Options, inputMS float64, inputReused bool) (report projection.Report, err error) {
	if !opt.Plan && ctx.Value(taskKey{}) == nil {
		// Independent SDK targets may run concurrently. Only the owner of the
		// progress lock writes the dashboard; other builds still return reports.
		if t, e := beginProgress(ctx, root, "step"); e == nil {
			t.stage([]Step{{Action: "project.build", ID: opt.Target}})
			ctx = t.task(ctx, 0)
			defer func() {
				if err != nil {
					t.close("failed")
				} else {
					t.close("complete")
				}
			}()
		}
	}
	if current, ok := ctx.Value(taskKey{}).(taskReporter); ok && current.tracker.snapshot.Stage == "project.build" {
		observe := r.Observe
		r.Observe = func(name, action string, m projection.Metrics, done, total int) {
			if observe != nil {
				observe(name, action, m, done, total)
			}
			reportTask(ctx, func(t *TaskProgress) {
				t.Total, t.Done = total, done
				if action == "reuse" || action == "shared" || action == "resume" {
					t.Reused++
				}
				p := &t.Projection
				p.Stage, p.Action, p.ElapsedMS = name, action, m.ElapsedMS
				p.Calls += m.Calls
				p.PromptBytes += m.PromptBytes
				p.ResponseBytes += m.ResponseBytes
				p.Rendered += m.MarkdownRendered
				p.Reused += m.MarkdownReused
				p.Nodes += m.Nodes
				p.Edges += m.Edges
				p.ReusedNodes += m.ReusedNodes
				p.ReusedEdges += m.ReusedEdges
			})
		}
	}
	report, err = r.Run(ctx, snap, opt)
	report.InputReused, report.InputMS = inputReused, inputMS
	if !opt.Plan && report.Status != "" {
		reportTask(ctx, func(t *TaskProgress) {
			if t.Projection.Stage != "" {
				t.Projection.SharedFiles = report.SharedFiles
				t.Projection.InputReused = inputReused
				t.Projection.InputMS = inputMS
				t.Finished = err == nil
			}
		})
	}
	return report, err
}

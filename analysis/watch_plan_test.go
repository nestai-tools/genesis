package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/nestai-tools/genesis/analysis"
)

func TestWatchPlanBoundToActiveStage(t *testing.T) {
	root := sample(t, example)
	checked := false
	_, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{Until: "structure"}, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		p, err := analysis.ReadProgress(root)
		if err != nil || !p.Active() {
			return nil, errors.New("missing progress")
		}
		s, ok := analysis.WatchPlan(root, p)
		if !ok || !p.StageStarted.Equal(s.PlanAt) || s.Progress != p || s.Until != "structure" || len(s.Documents) != 1 || s.Documents[0].ID != "book" || s.Next == nil || s.Next.Action != "analyze.structure" {
			return nil, errors.New("watch did not receive the structure plan")
		}
		for _, change := range []func(*analysis.Progress){
			func(p *analysis.Progress) { p.RunID += "other" },
			func(p *analysis.Progress) { p.StageStarted = p.StageStarted.Add(time.Second) },
			func(p *analysis.Progress) { p.Phase = "stopped" },
			func(p *analysis.Progress) { p.Stage = "knowledge.review" },
		} {
			other := *p
			change(&other)
			if _, ok := analysis.WatchPlan(root, &other); ok {
				return nil, errors.New("stale watch plan")
			}
		}
		checked = true
		return workflowModel(ctx, task)
	})
	if err != nil || !checked {
		t.Fatal(err)
	}
	p, err := analysis.ReadProgress(root)
	if err != nil || p.Active() {
		t.Fatal(p, err)
	}
	if _, ok := analysis.WatchPlan(root, p); ok {
		t.Fatal("plan survived completion")
	}
	s, err := analysis.Status(t.Context(), root)
	if err != nil || !s.PlanAt.IsZero() || !s.Documents[0].Markdown {
		t.Fatal(s, err)
	}
}

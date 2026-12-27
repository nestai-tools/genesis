package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func TestProcessPlansAllDocumentsBeforeProviderWork(t *testing.T) {
	root := sample(t, example)
	const documents = 6
	want := map[string]int{"book": 1}
	for i := 2; i <= documents; i++ {
		id := fmt.Sprintf("source-%02d", i)
		addText(t, root, id, strings.TrimSpace(strings.Repeat(example+"\n\n", i)))
		want[id] = (i + 1) / 2
	}
	// More documents than workers: the first provider call must already
	// have all the tiles, even for documents outside the worker window.
	ready := map[string]*atomic.Bool{"analyze.structure": {}, "analyze.knowledge": {}}
	ctx := analysis.WithProgress(t.Context(), func(p analysis.Progress) {
		if p.Stage != "analyze.structure" && p.Stage != "analyze.knowledge" {
			return
		}
		if len(p.Tasks) != documents {
			t.Errorf("%s: got %d tasks", p.Stage, len(p.Tasks))
			return
		}
		for _, task := range p.Tasks {
			total := 1
			if p.Stage == "analyze.knowledge" {
				total = want[task.ID]
			}
			if !p.PlanningBatches && (task.Total != total || len(task.Cells) != total) {
				t.Errorf("%s %s: got %q, want %d cells", p.Stage, task.ID, task.Cells, total)
			}
			if !ready[p.Stage].Load() && (task.Done != 0 || task.Finished || len(task.Active) != 0 || strings.Trim(task.Cells, "q") != "") {
				t.Errorf("work started before full plan: %s %+v", p.Stage, task)
			}
		}
		if !p.PlanningBatches {
			ready[p.Stage].Store(true)
		}
	})
	opt := analysis.ProcessOptions{Until: "knowledge", BatchSections: 2, WorkflowOptions: analysis.WorkflowOptions{Workers: 2}}
	r, err := analysis.Process(ctx, root, opt, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(string(task.Schema), "document_type") {
			if !ready["analyze.structure"].Load() {
				return nil, errors.New("structure call before full plan")
			}
			return onePerBlock(ctx, task)
		}
		if !ready["analyze.knowledge"].Load() {
			return nil, errors.New("knowledge call before full plan")
		}
		return []byte(emptyGrouped), nil
	})
	if err != nil || len(r.Completed) != 2*documents || !ready["analyze.structure"].Load() || !ready["analyze.knowledge"].Load() {
		t.Fatal(err, len(r.Completed))
	}
}

func TestDocumentPlanIncludesResumedBatches(t *testing.T) {
	root := sample(t, strings.TrimSpace(strings.Repeat(example+"\n\n", 4)))
	addText(t, root, "second", example)
	if _, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{Until: "structure"}, onePerBlock); err != nil {
		t.Fatal(err)
	}
	// Leave a single validated section in the old sequential cache.
	opt := analysis.Options{ID: "book", Stage: "knowledge", Settings: analysis.Settings{Provider: "host"}}
	stop := errors.New("stop")
	calls := 0
	_, err := analysis.Analyze(t.Context(), root, opt, func(context.Context, analysis.Task) (json.RawMessage, error) {
		calls++
		if calls == 1 {
			return []byte(knowledge), nil
		}
		return nil, stop
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
	var plan []analysis.TaskProgress
	ctx := analysis.WithProgress(t.Context(), func(p analysis.Progress) {
		if p.Stage == "analyze.knowledge" && !p.PlanningBatches && plan == nil {
			plan = p.Tasks
		}
	})
	calls = 0
	_, err = analysis.Process(ctx, root, analysis.ProcessOptions{Until: "knowledge"}, func(context.Context, analysis.Task) (json.RawMessage, error) {
		calls++
		return []byte(emptyGrouped), nil
	})
	if err != nil || calls != 2 || len(plan) != 2 || plan[0].ID != "book" || plan[0].Cells != "cq" || plan[0].Reused != 1 || plan[0].Done != 1 || plan[1].Cells != "q" {
		t.Fatal(err, calls, plan)
	}
}

func TestCancelDuringDocumentPlanningDoesNotCallProvider(t *testing.T) {
	root := sample(t, example)
	addText(t, root, "second", example)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx = analysis.WithProgress(ctx, func(p analysis.Progress) {
		if n, _ := p.BatchPlanCounts(); p.PlanningBatches && n == 1 {
			cancel()
		}
	})
	opt := analysis.ProcessOptions{Until: "structure"}
	_, err := analysis.Process(ctx, root, opt, func(context.Context, analysis.Task) (json.RawMessage, error) {
		return nil, errors.New("unexpected model call")
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	p, err := analysis.ReadProgress(root)
	if err != nil || p == nil || p.Phase != "stopped" || p.PlanningBatches || p.Tasks[1].Total != 0 {
		t.Fatal(p, err)
	}
}

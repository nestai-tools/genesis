package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/projection/indexes"
)

func reviewSeriesFixture(t *testing.T) string {
	t.Helper()
	root := sample(t, example)
	addText(t, root, "second", example)
	if _, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{Until: "knowledge"}, workflowModel); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestReviewSeriesInOrder(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		name := "files"
		if enabled {
			name = "indexes"
		}
		t.Run(name, func(t *testing.T) {
			if enabled && os.Getenv("GENESIS_TEST_INDEXES") != "1" {
				t.Skip("requires local services")
			}
			root := reviewSeriesFixture(t)
			ctx := t.Context()
			var initial string
			if enabled {
				pub, err := analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{})
				if err != nil {
					t.Fatal(err)
				}
				initial = pub.Index.Generation
				defer func() {
					var state indexes.State
					if err := json.Unmarshal(read(t, filepath.Join(root, indexes.Receipt)), &state); err != nil {
						t.Error(err)
						return
					}
					rt, err := indexes.Open(ctx, "both")
					if err != nil {
						t.Error(err)
						return
					}
					defer rt.Close()
					if err = rt.Drop(ctx, state); err != nil {
						t.Error(err)
					}
				}()
			}
			status, err := analysis.Status(ctx, root)
			if err != nil || status.ReviewCount != 2 || status.Next == nil || status.Next.Action != "knowledge.review" {
				t.Fatal(status.Next, status.ReviewCount, err)
			}
			var stages []string
			var firstRefresh string
			monitored := analysis.WithProgress(ctx, func(p analysis.Progress) {
				if p.ReviewTotal != 2 || p.ReviewNumber < 1 || p.ReviewNumber > 2 {
					t.Errorf("series progress %d/%d", p.ReviewNumber, p.ReviewTotal)
				}
				if len(stages) == 0 || stages[len(stages)-1] != p.Stage || (p.Stage == "knowledge.review" && len(stages) == 1 && p.ReviewNumber == 2) {
					stages = append(stages, p.Stage)
					if enabled && p.ReviewNumber == 2 && p.Stage == "knowledge.review" {
						var s indexes.State
						if err := json.Unmarshal(read(t, filepath.Join(root, indexes.Receipt)), &s); err != nil {
							t.Error(err)
						}
						firstRefresh = s.Generation
					}
				}
			})
			raw, err := genesis.Invoke(monitored, "process", genesis.Input{Root: root, NextOnly: true, ReviewSeries: true, ExpectedStep: status.NextToken(), AdaptiveBatching: true, Workers: 2}, workflowModel)
			if err != nil {
				t.Fatal(err)
			}
			r := raw.(analysis.ProcessResult)
			var steps []string
			for _, s := range r.Completed {
				steps = append(steps, s.Action)
			}
			want := "knowledge.review knowledge.review"
			if enabled {
				want = "knowledge.review project.indexes knowledge.review project.indexes"
			}
			if strings.Join(steps, " ") != want || strings.Join(stages, " ") != want || r.State.ReviewCount != 0 || r.Next == nil || r.Next.Action != "knowledge.temporal" || r.State.Counts.Artifacts != 2 {
				t.Fatal(steps, stages, r.State.ReviewCount, r.Next, r.State.Counts)
			}
			if enabled {
				state, err := analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{Status: true})
				if err != nil || state.Status != "current" || state.Index.Phase != "accepted" || firstRefresh == "" || firstRefresh == initial || firstRefresh == state.Index.Generation {
					t.Fatal(state, firstRefresh, err)
				}
			}
		})
	}
}

func TestReviewSeriesResumeAndSelection(t *testing.T) {
	root := reviewSeriesFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx = analysis.WithProgress(ctx, func(p analysis.Progress) {
		if p.Stage == "knowledge.review" && p.ReviewNumber == 2 {
			cancel()
		}
	})
	plan, err := analysis.Status(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	opt := analysis.ProcessOptions{NextOnly: true, ReviewSeries: true, ExpectedStep: plan.NextToken()}
	r, err := analysis.Process(ctx, root, opt, workflowModel)
	if !errors.Is(err, context.Canceled) || len(r.Completed) != 1 || r.Completed[0].ID != "book" {
		t.Fatal(r.Completed, err)
	}
	if _, err := analysis.Process(t.Context(), root, opt, workflowModel); err == nil || !strings.Contains(err.Error(), "queue changed") {
		t.Fatal("stale series selection", err)
	}
	now, err := analysis.Status(t.Context(), root)
	if err != nil || now.ReviewCount != 1 || now.Next.ID != "second" {
		t.Fatal(now.Next, err)
	}
	opt.ExpectedStep = now.NextToken()
	r, err = analysis.Process(t.Context(), root, opt, workflowModel)
	if err != nil || len(r.Completed) != 1 || r.Completed[0].ID != "second" {
		t.Fatal(r.Completed, err)
	}
	opt.ExpectedStep = ""
	if _, err := analysis.Process(t.Context(), root, opt, workflowModel); err == nil || !strings.Contains(err.Error(), "requires knowledge.review") {
		t.Fatal(err)
	}
}

func TestNextOnlyStillReviewsOneDocument(t *testing.T) {
	root := reviewSeriesFixture(t)
	r, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{NextOnly: true}, workflowModel)
	if err != nil || len(r.Completed) != 1 || r.State.ReviewCount != 1 || r.Next == nil || r.Next.ID != "second" {
		t.Fatal(r.Completed, r.Next, err)
	}
}

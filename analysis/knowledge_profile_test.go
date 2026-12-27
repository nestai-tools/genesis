package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

func TestKnowledgeProfileHandoff(t *testing.T) {
	first := analysis.Settings{Provider: "host", Model: "first", Effort: "medium", Language: "pl"}
	second := first
	second.Model = "second"
	for _, mode := range []string{"resume", "current only", "different effort", "damaged", "split", "same model new effort"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			root := sample(t, strings.TrimSpace(strings.Repeat(example+"\n\n", 3)))
			if _, err := analysis.Process(ctx, root, analysis.ProcessOptions{Until: "structure"}, onePerBlock); err != nil {
				t.Fatal(err)
			}
			opts := analysis.ProcessOptions{Until: "knowledge", BatchSections: 1,
				WorkflowOptions: analysis.WorkflowOptions{Settings: first, Workers: 1}}
			if mode == "split" {
				opts.BatchSections = 2
			}
			stop := errors.New("stop after checkpoint")
			var ticket string
			_, err := analysis.Process(ctx, root, opts, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
				in, err := decodeInput(task)
				if err != nil {
					return nil, err
				}
				if len(in.Blocks) > 1 {
					return nil, context.DeadlineExceeded
				}
				if in.Blocks[0].ID == 1 {
					ticket = task.Ticket
					return groupedReply(1), nil
				}
				return nil, stop
			})
			if !errors.Is(err, stop) || ticket == "" {
				t.Fatalf("interruption: %v, checkpoint %q", err, ticket)
			}
			cache := filepath.Join(root, ".genesis", "analysis", ticket+".gfb")
			original := read(t, cache)
			if mode == "damaged" {
				// The old response must still pass all current citation checks.
				bad, err := wire.FromJSON(groupedReply(3))
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(cache, bad, 0600); err != nil {
					t.Fatal(err)
				}
			}
			old := first
			if mode == "different effort" {
				old.Effort = "high"
			}
			opts.Settings = second
			if mode == "same model new effort" {
				opts.Model, opts.Effort = first.Model, "high"
			}
			if mode != "current only" {
				opts.Providers = map[string]analysis.StageProvider{"analyze.knowledge.reuse": {Settings: old}}
			}
			var calls []int
			result, err := analysis.Process(ctx, root, opts, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
				in, err := decodeInput(task)
				if err != nil {
					return nil, err
				}
				if task.Ticket == ticket || len(in.Blocks) != 1 {
					return nil, errors.New("unexpected ticket or partition")
				}
				n := in.Blocks[0].ID
				calls = append(calls, n)
				return groupedReply(n), nil
			})
			if mode == "damaged" {
				if err == nil || !strings.Contains(err.Error(), "invalid cached batch") {
					t.Fatalf("did not reject damaged evidence: %v", err)
				}
				return
			}
			reuse := mode != "current only" && mode != "different effort"
			want := []int{1, 2, 3}
			if reuse {
				want = []int{2, 3}
			}
			if err != nil || result.Status != "complete" || !slices.Equal(calls, want) || !slices.Equal(read(t, cache), original) {
				t.Fatalf("got %v %v %v, want %v", result.Status, err, calls, want)
			}
			changes, err := filepath.Glob(filepath.Join(root, "knowledge", "changes", "*.gfb"))
			if err != nil || len(changes) != 1 {
				t.Fatal(changes, err)
			}
			var d struct {
				Run struct {
					analysis.Settings
					Batches    []string
					ReusedFrom *struct {
						analysis.Settings
						Batches []int
					} `json:"reused_from"`
				}
			}
			if err = wire.Unmarshal(read(t, changes[0]), &d); err != nil {
				t.Fatal(err)
			}
			r := d.Run
			if r.Settings != opts.Settings || len(r.Batches) != 3 || (r.ReusedFrom != nil) != reuse ||
				reuse && (r.ReusedFrom.Settings != first || !slices.Equal(r.ReusedFrom.Batches, []int{1})) {
				t.Fatalf("wrong provenance: %+v", r)
			}
		})
	}
}

func TestKnowledgePriorScope(t *testing.T) {
	root := sample(t, example)
	ctx := t.Context()
	if _, err := analysis.Process(ctx, root, analysis.ProcessOptions{Until: "structure"}, onePerBlock); err != nil {
		t.Fatal(err)
	}
	base := analysis.Settings{Provider: "host", Model: "new", Language: "pl"}
	other := base
	other.Model = "old"
	for _, prior := range []analysis.StageProvider{
		{Settings: base},
		{Settings: analysis.Settings{Provider: "other", Model: "old", Language: "pl"}},
		{Settings: analysis.Settings{Provider: "host", Model: "old", Language: "en"}},
		{Settings: other, Generate: onePerBlock},
	} {
		opts := analysis.ProcessOptions{Until: "knowledge", WorkflowOptions: analysis.WorkflowOptions{Settings: base},
			Providers: map[string]analysis.StageProvider{"analyze.knowledge.reuse": prior}}
		if _, err := analysis.Process(ctx, root, opts, onePerBlock); err == nil || !strings.Contains(err.Error(), "read-only profile") {
			t.Fatal(prior.Settings, err)
		}
	}
}

// An uninterrupted wave freezes the schema for every document. A full
// restart must not invalidate a partial document just because another
// document has published a novel field in the meantime.
func TestFullKnowledgeRestartKeepsPartialSchema(t *testing.T) {
	ctx := t.Context()
	root := sample(t, personnel)
	enableGrants(t, root)
	addText(t, root, "second", personnel+"\n\n"+personnel)
	before := analysis.Settings{Provider: "host", Model: "first", Effort: "medium", Language: "pl"}
	for _, id := range []string{"book", "second"} {
		if _, err := analysis.Analyze(ctx, root, analysis.Options{ID: id, Stage: "structure", Settings: before}, onePerBlock); err != nil {
			t.Fatal(err)
		}
	}
	for _, action := range []string{"schema.discover", "schema.review"} {
		if _, err := analysis.RunSchema(ctx, root, action, analysis.WorkflowOptions{}, grantsModel); err != nil {
			t.Fatal(err)
		}
	}
	hash := schemaState(t, root).Hash
	if _, err := analysis.Analyze(ctx, root, analysis.Options{ID: "book", Stage: "knowledge", Settings: before}, grantsModel); err != nil {
		t.Fatal(err)
	}
	opts := analysis.ProcessOptions{Until: "knowledge", BatchSections: 1,
		WorkflowOptions: analysis.WorkflowOptions{Settings: before, Workers: 1}}
	stop := errors.New("stop before last block")
	_, err := analysis.Process(ctx, root, opts, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		in, err := decodeInput(task)
		if err != nil {
			return nil, err
		}
		if in.Blocks[0].ID == 1 {
			return []byte(grantKnowledge), nil
		}
		return nil, stop
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
	plan, err := analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil || plan.Next == nil || plan.Next.Action != "analyze.knowledge" || plan.Next.ID != "second" {
		t.Fatal(plan.Next, err)
	}
	// Treat progress as a scheduling hint only when the document matches.
	path := filepath.Join(root, ".genesis", "progress.gfb")
	raw := read(t, path)
	var progress analysis.Progress
	if err = wire.Unmarshal(raw, &progress); err != nil {
		t.Fatal(err)
	}
	progress.Tasks[0].Revision++
	stale, _ := wire.Marshal(progress)
	if err = os.WriteFile(path, stale, 0600); err != nil {
		t.Fatal(err)
	}
	plan, err = analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil || plan.Next == nil || plan.Next.Action != "schema.discover" {
		t.Fatal("stale progress affected plan", plan.Next, err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	opts.Until, opts.NextOnly, opts.Model = "", true, "second"
	opts.Providers = map[string]analysis.StageProvider{"analyze.knowledge.reuse": {Settings: before}}
	calls := 0
	got, err := analysis.Process(ctx, root, opts, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		calls++
		in, err := decodeInput(task)
		if err != nil || len(in.Blocks) != 1 || in.Blocks[0].ID != 2 {
			return nil, errors.New("unexpectedly reprocessed first block")
		}
		return []byte(strings.ReplaceAll(grantKnowledge, `"block":1`, `"block":2`)), nil
	})
	if err != nil || calls != 1 || got.State.Next == nil || got.State.Next.Action != "schema.discover" || schemaState(t, root).Hash != hash {
		t.Fatal(err, calls, got.State.Next)
	}
}

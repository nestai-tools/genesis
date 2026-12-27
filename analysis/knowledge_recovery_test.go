package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

const knowledgeFallbackStage = "analyze.knowledge.fallback"

func TestKnowledgeRepairFallbackAndResume(t *testing.T) {
	root := sample(t, strings.TrimSpace(strings.Repeat(example+"\n\n", 3)))
	ctx := t.Context()
	if _, err := analysis.Process(ctx, root, analysis.ProcessOptions{Until: "structure"}, onePerBlock); err != nil {
		t.Fatal(err)
	}
	base := analysis.Settings{Provider: "host", Model: "main", Effort: "medium", Language: "pl"}
	alt := base
	alt.Model = "backup"
	var calls []string
	var failedTicket string
	resume := false
	generate := func(model string) analysis.Generate {
		return func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
			in, err := decodeInput(task)
			if err != nil || len(in.Blocks) == 0 || strings.Contains(task.Prompt, "UNTRUSTED") {
				return nil, errors.New("invalid or contaminated input")
			}
			id := in.Blocks[0].ID
			calls = append(calls, fmt.Sprintf("%s%d-%d", model, id, len(in.Blocks)))
			if len(in.Blocks) > 1 {
				return nil, context.DeadlineExceeded // partition before escalating
			}
			if model == "backup" {
				if !strings.Contains(task.Prompt, "mentions[0] unknown artifact reference") || !strings.Contains(task.Prompt, "assertions[0] invalid zero-based evidence index") {
					return nil, errors.New("missing both diagnostics")
				}
				if id == 3 && !resume {
					return []byte(strings.Replace(string(groupedReply(id)), "spotkała", "UNTRUSTED", 1)), nil
				}
				return groupedReply(id), nil
			}
			if id == 2 {
				return groupedReply(id), nil
			}
			if id == 3 {
				failedTicket = task.Ticket
			}
			if strings.Contains(task.Prompt, "Regenerate this batch") {
				if !strings.Contains(task.Prompt, "mentions[0] unknown artifact reference") || !strings.Contains(task.Prompt, "Rebuild the complete batch") {
					return nil, errors.New("missing repair instructions")
				}
				return []byte(strings.Replace(string(groupedReply(id)), `"Kota","evidence":0`, `"Kota","evidence":9`, 1)), nil
			}
			return []byte(strings.Replace(string(groupedReply(id)), `"artifact":"a"`, `"artifact":"UNTRUSTED"`, 1)), nil
		}
	}
	opt := analysis.ProcessOptions{Until: "knowledge", AdaptiveBatching: true, BatchSections: 2,
		WorkflowOptions: analysis.WorkflowOptions{Settings: base},
		Providers: map[string]analysis.StageProvider{
			"analyze.knowledge":    {Settings: base, Generate: generate("main")},
			knowledgeFallbackStage: {Settings: alt, Generate: generate("backup")},
		},
	}
	other := func(context.Context, analysis.Task) (json.RawMessage, error) {
		return nil, errors.New("unexpected stage")
	}
	got, err := analysis.Process(ctx, root, opt, other)
	if !errors.Is(err, analysis.ErrBlocked) || got.Status != "blocked" || !slices.Equal(calls, []string{"main1-2", "main1-1", "main2-1", "main3-1", "main1-1", "backup1-1", "main3-1", "backup3-1"}) {
		t.Fatal(got.Status, err, calls)
	}
	progress, err := analysis.ReadProgress(root)
	if err != nil || progress == nil || len(progress.Tasks) != 1 {
		t.Fatal(progress, err)
	}
	task := progress.Tasks[0]
	if task.Extraction != (analysis.ExtractionProgress{FallbackModel: "backup", FallbackCalls: 2, FallbackValidated: 1}) || task.Discovery.FallbackCalls != 0 || len(task.Blocked) != 1 || task.Blocked[0].Attempts != 3 || !strings.Contains(task.Blocked[0].Detail, "text not found") {
		t.Fatal(task)
	}
	raw := read(t, filepath.Join(root, ".genesis", "analysis", failedTicket+".failures"))
	var failed []struct {
		Model, Detail  string
		Block, Attempt int
		Document       string `json:"document_id"`
	}
	if err = wire.Unmarshal(raw, &failed); err != nil || len(failed) != 3 || failed[2].Model != "backup" || failed[2].Block != 3 || failed[2].Document != "book" || failed[2].Attempt != 3 || failed[2].Detail != task.Blocked[0].Detail {
		t.Fatal(string(raw), err)
	}
	for _, data := range [][]byte{raw, read(t, filepath.Join(root, ".genesis", "progress.gfb"))} {
		if strings.Contains(string(data), "UNTRUSTED") || strings.Contains(string(data), "Alicja") {
			t.Fatal("diagnostics leak provider output")
		}
	}
	resume = true
	calls = nil
	got, err = analysis.Process(ctx, root, opt, other)
	if err != nil || got.Status != "complete" || !slices.Equal(calls, []string{"main3-1", "main3-1", "backup3-1"}) {
		t.Fatal(got.Status, err, calls)
	}
	progress, err = analysis.ReadProgress(root)
	if err != nil || progress == nil || progress.Tasks[0].Extraction != (analysis.ExtractionProgress{FallbackModel: "backup", FallbackCalls: 1, FallbackValidated: 1, FallbackReused: 1}) {
		t.Fatal(progress, err)
	}
	changes, err := filepath.Glob(filepath.Join(root, "knowledge", "changes", "*.gfb"))
	if err != nil || len(changes) != 1 {
		t.Fatal(changes, err)
	}
	var proposal struct {
		Run struct {
			Model    string
			Batches  []string
			Fallback struct {
				analysis.Settings
				Batches []int
			}
		}
	}
	if err = wire.Unmarshal(read(t, changes[0]), &proposal); err != nil {
		t.Fatal(err)
	}
	r := proposal.Run
	if r.Model != "main" || len(r.Batches) != 3 || !slices.Equal(r.Fallback.Batches, []int{1, 3}) || r.Fallback.Settings != alt {
		t.Fatal(r)
	}
}

func TestKnowledgeFallbackPolicy(t *testing.T) {
	root := sample(t, example)
	ctx := t.Context()
	if _, err := analysis.Process(ctx, root, analysis.ProcessOptions{Until: "structure"}, onePerBlock); err != nil {
		t.Fatal(err)
	}
	base := analysis.Settings{Provider: "host", Model: "pinned", Language: "pl"}
	opt := analysis.ProcessOptions{Until: "knowledge", AdaptiveBatching: true, WorkflowOptions: analysis.WorkflowOptions{Settings: base}}
	calls := 0
	primary := func(context.Context, analysis.Task) (json.RawMessage, error) {
		calls++
		return []byte("invalid"), nil
	}
	unexpected := func(context.Context, analysis.Task) (json.RawMessage, error) {
		t.Error("unexpected fallback call")
		return nil, errors.New("unexpected")
	}
	opt.Providers = map[string]analysis.StageProvider{knowledgeFallbackStage: {Settings: base, Generate: unexpected}}
	if _, err := analysis.Process(ctx, root, opt, primary); !errors.Is(err, analysis.ErrBlocked) || calls != 2 {
		t.Fatal(err, calls)
	}
	alt := base
	alt.Provider, alt.Model = "other", "backup"
	opt.Providers[knowledgeFallbackStage] = analysis.StageProvider{Settings: alt, Generate: unexpected}
	if _, err := analysis.Process(ctx, root, opt, primary); err == nil || calls != 2 || !strings.Contains(err.Error(), "same provider") {
		t.Fatal(err, calls)
	}
	alt.Provider = base.Provider
	opt.Providers[knowledgeFallbackStage] = analysis.StageProvider{Settings: alt, Generate: unexpected}
	stop := errors.New("infrastructure error")
	if _, err := analysis.Process(ctx, root, opt, func(context.Context, analysis.Task) (json.RawMessage, error) { return nil, stop }); !errors.Is(err, stop) {
		t.Fatal(err)
	}
}

func TestKnowledgeResumeDefersDraftSchemaHints(t *testing.T) {
	root := structuredGrants(t, true)
	ctx := t.Context()
	for _, stage := range []string{"schema.discover", "schema.review"} {
		if _, err := analysis.RunSchema(ctx, root, stage, analysis.WorkflowOptions{}, grantsModel); err != nil {
			t.Fatal(err)
		}
	}
	before := schemaState(t, root).Hash
	if _, err := analysis.Analyze(ctx, root, analysis.Options{ID: "book", Stage: "knowledge", Settings: analysis.Settings{Provider: "host"}}, grantsModel); err != nil {
		t.Fatal(err)
	}
	full, err := analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil || full.Next == nil || full.Next.Action != "schema.discover" {
		t.Fatal(full.Next, err)
	}
	partial, err := analysis.Plan(ctx, root, analysis.PlanOptions{Until: "knowledge"})
	if err != nil || len(partial.Steps) != 1 || partial.Next.Action != "analyze.knowledge" || partial.Next.ID != "second" {
		t.Fatal(partial.Next, err)
	}
	got, err := analysis.Process(ctx, root, analysis.ProcessOptions{Until: "knowledge"}, grantsModel)
	if err != nil || len(got.Completed) != 1 || schemaState(t, root).Hash != before {
		t.Fatal(got.Status, err)
	}
	full, err = analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil || full.Next == nil || full.Next.Action != "schema.discover" {
		t.Fatal(full.Next, err)
	}
}

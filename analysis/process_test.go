package analysis_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

func workflowModel(_ context.Context, t analysis.Task) (json.RawMessage, error) {
	_, input, ok := strings.Cut(t.Prompt, "Input JSON\n")
	if !ok {
		return nil, fmt.Errorf("missing input")
	}
	switch {
	case strings.Contains(string(t.Schema), `"events"`):
		return []byte(`{"events":[],"links":[]}`), nil
	case strings.Contains(string(t.Schema), `"assessments"`):
		var g struct{ Left []analysis.ReconcileFact }
		if err := json.Unmarshal([]byte(input), &g); err != nil {
			return nil, err
		}
		var answers []map[string]any
		for _, f := range g.Left {
			answers = append(answers, map[string]any{"id": f.ID, "matches": []any{}})
		}
		return json.Marshal(map[string]any{"assessments": answers})
	case strings.Contains(string(t.Schema), `"document_type"`):
		return []byte(sections), nil
	case strings.Contains(string(t.Schema), `"findings"`):
		return []byte(`{"findings":[]}`), nil
	case strings.Contains(string(t.Schema), `"decisions"`):
		var log analysis.DecisionLog
		if err := json.Unmarshal([]byte(input), &log); err != nil {
			return nil, err
		}
		var decisions []analysis.Decision
		for _, m := range log.Matches {
			decisions = append(decisions, analysis.Decision{Incoming: m.Incoming, Target: m.Candidate, Confidence: "high", Reason: "Te same postacie."})
		}
		return json.Marshal(map[string]any{"decisions": decisions})
	case strings.Contains(string(t.Schema), `"reviews"`):
		var batch struct {
			Mode        string
			Left, Right []analysis.DeltaClaim
		}
		if err := json.Unmarshal([]byte(input), &batch); err != nil {
			return nil, err
		}
		if batch.Mode != "revisions" || len(batch.Left) != 1 || len(batch.Right) != 1 {
			return nil, fmt.Errorf("unexpected comparison %s", input)
		}
		return []byte(fmt.Sprintf(`{"reviews":[{"id":"%s","matches":[{"other":"%s","kind":"changed","reason":"Inna wartość."}]}]}`, batch.Left[0].ID, batch.Right[0].ID)), nil
	case strings.Contains(string(t.Schema), `"assertions"`):
		if strings.Contains(input, "nie spotkała") {
			text := strings.ReplaceAll(knowledge, "spotkała", "nie spotkała")
			return []byte(strings.Split(text, `"relations":`)[0] + `"relations":[]}`), nil
		}
		return []byte(knowledge), nil
	}
	return nil, fmt.Errorf("unexpected prompt %s", input)
}

func TestProcessParallelRevisionsOnly(t *testing.T) {
	var snapshots []analysis.Progress
	ctx := analysis.WithProgress(t.Context(), func(p analysis.Progress) { snapshots = append(snapshots, p) })
	root := sample(t, example)
	addText(t, root, "second", example)
	opt := analysis.ProcessOptions{WorkflowOptions: analysis.WorkflowOptions{Workers: 3}, GroupSize: 2, Crosscheck: "strict"}
	v, err := genesis.Invoke(ctx, "plan", genesis.Input{Root: root, GroupSize: 2, Crosscheck: "strict"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan := v.(analysis.WorkPlan)
	if plan.Pending != 8 || plan.Tokens == 0 || plan.Steps[4].Action != "knowledge.crosscheck" {
		t.Fatalf("bad plan %+v", plan)
	}
	var checks atomic.Int32
	opt.Providers = map[string]analysis.StageProvider{"knowledge.crosscheck": {
		Settings: analysis.Settings{Provider: "host", Model: "small", Effort: "low", Language: "pl"},
		Generate: func(ctx context.Context, t analysis.Task) (json.RawMessage, error) {
			if !strings.Contains(string(t.Schema), `"findings"`) {
				return nil, fmt.Errorf("stage override leaked")
			}
			checks.Add(1)
			return workflowModel(ctx, t)
		},
	}}
	r, err := analysis.Process(ctx, root, opt, workflowModel)
	if err != nil {
		t.Fatal(err)
	}
	if r.State.Counts.Artifacts != 2 || r.Status != "complete" || r.State.Pending != 0 || r.State.Crosscheck == "" || r.State.Reconcile != "" || checks.Load() != 4 {
		t.Fatalf("bad result %+v, checks %d", r, checks.Load())
	}
	last := map[string]analysis.Progress{}
	for _, s := range snapshots {
		last[s.Stage] = s
	}
	if snapshots[0].Tasks[0].Done != 0 || snapshots[0].Tasks[0].Finished || snapshots[len(snapshots)-1].Phase != "complete" {
		t.Fatal("progress snapshots must be independent and end with the process phase")
	}
	structure := last["analyze.structure"]
	if len(structure.Tasks) != 2 || structure.Tasks[0].ID == structure.Tasks[1].ID {
		t.Fatal(structure)
	}
	for _, task := range structure.Tasks {
		if !task.Finished || task.Total != 1 || task.Done != 1 || task.Sections != 1 || task.Reused != 0 {
			t.Fatal(task)
		}
	}
	if got := last["knowledge.crosscheck"].ModelLabel(); got != "host / small · low" {
		t.Fatal(got)
	}
	if tasks := last["knowledge.crosscheck"].Tasks; len(tasks) != 1 || tasks[0].Done != 4 || tasks[0].Total != 4 || !tasks[0].Finished {
		t.Fatal(tasks)
	}
	if r.State.Extracted.Artifacts != 4 || r.State.Extracted.Evidence != 6 || last["knowledge.crosscheck"].Tasks[0].Check != (analysis.CheckProgress{Artifacts: 4, Checked: 4}) || last["analyze.knowledge"].Tasks[0].Extracted.Artifacts != 2 {
		t.Fatal(r.State.Extracted, last["knowledge.crosscheck"], last["analyze.knowledge"])
	}
	if _, ok := last["knowledge.delta"]; ok {
		t.Fatal("first approvals must not trigger delta")
	}
	for _, d := range r.State.Documents {
		if d.Status != "ready" || d.Delta != "" {
			t.Fatal(d)
		}
	}
	addText(t, root, "book", "Łąka. Alicja nie spotkała Kota.")
	p, err := analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if p.Extracted.Artifacts != 2 || p.Documents[0].Extracted.Artifacts != 0 {
		t.Fatal("stale proposal", p.Extracted)
	}
	if p.Documents[0].Revision != 2 || p.Documents[0].KnowledgeRevision != 1 || p.Documents[0].Status != "needs_structure" || len(p.Candidates["book"]) != 2 || p.ActiveEvidence != p.Counts.Evidence/2 {
		t.Fatalf("bad edition state %+v", p)
	}
	if _, err := analysis.KnowledgeDelta(ctx, root, analysis.DeltaOptions{ID: "book"}, nil); err == nil {
		t.Fatal("unapproved revision compared")
	}
	r, err = analysis.Process(ctx, root, opt, workflowModel)
	if err != nil {
		t.Fatal(err)
	}
	if r.State.Pending != 0 || r.State.Crosscheck == "" || r.State.Crosscheck == p.Crosscheck {
		t.Fatalf("unexpected state %+v", r.State)
	}
	v, err = genesis.Invoke(ctx, "knowledge.delta", genesis.Input{Root: root, ID: "book", From: 1, To: 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	delta := v.(analysis.DeltaResult)
	if delta.Task != nil || delta.Batches != 1 || len(delta.Operations) != 2 || delta.Counts["AssertionChanged"] != 1 || delta.Counts["RelationRemoved"] != 1 {
		t.Fatalf("%+v", delta)
	}
	for _, op := range delta.Operations {
		if len(op.Support) != 0 {
			t.Fatal("included evidence from another document")
		}
	}
	if !strings.Contains(string(read(t, filepath.Join(root, "knowledge/index.md"))), strings.TrimPrefix(delta.Index, "knowledge/")) {
		t.Fatal("missing delta link")
	}
	again, err := analysis.Process(ctx, root, opt, nil)
	if err != nil || len(again.Completed) != 0 || again.Task != nil {
		t.Fatal(again, err)
	}
}

func TestFirstAcceptedRevisionCanBeR2(t *testing.T) {
	ctx := t.Context()
	root := sample(t, "Unprocessed first version")
	addText(t, root, "book", example)
	plan, err := analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil || plan.Documents[0].Revision != 2 {
		t.Fatal(err, plan)
	}
	for _, step := range plan.Steps {
		if step.Action == "knowledge.delta" {
			t.Fatal(step)
		}
	}
	r, err := analysis.Process(ctx, root, analysis.ProcessOptions{}, workflowModel)
	if err != nil || r.State.Pending != 0 || r.State.Documents[0].Delta != "" {
		t.Fatal(err, r.State)
	}
	opts := analysis.DeltaOptions{ID: "book"}
	result, err := analysis.KnowledgeDelta(ctx, root, opts, func(context.Context, analysis.Task) (json.RawMessage, error) {
		t.Fatal("unexpected AI call for first accepted revision")
		return nil, nil
	})
	if err != nil || result.Status != "no_previous_revision" || result.To != 2 || result.Task != nil || result.Path != "" || len(result.Operations) > 0 {
		t.Fatal(result, err)
	}
	opts.From = 1
	if _, err := analysis.KnowledgeDelta(ctx, root, opts, nil); err == nil {
		t.Fatal("unapproved baseline accepted")
	}
	opts.From = 0
	opts.Ticket = "old"
	opts.Answer = []byte(`{"reviews":[]}`)
	if _, err := analysis.KnowledgeDelta(ctx, root, opts, nil); err == nil {
		t.Fatal("accepted obsolete first-revision ticket")
	}
	files, err := filepath.Glob(filepath.Join(root, "knowledge/deltas/*/report.json"))
	if err != nil || len(files) > 0 {
		t.Fatal(files, err)
	}
}

func TestProcessResumeAndRefuseStaleReply(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	p, err := analysis.Process(ctx, root, analysis.ProcessOptions{}, nil)
	if err != nil || p.Next == nil || p.Next.Action != "analyze.structure" {
		t.Fatal(p, err)
	}
	old := analysis.ProcessOptions{WorkflowOptions: analysis.WorkflowOptions{Ticket: p.Task.Ticket, Answer: []byte(sections)}}
	addText(t, root, "another", example)
	if _, err := analysis.Process(ctx, root, old, nil); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatal(err)
	}
	var checks int
	interrupt := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(string(task.Schema), `"findings"`) {
			checks++
			if checks == 2 {
				return []byte(`{"findings":[{"kind":"mention","artifact":"bad","quote":"absent","note":"?","block":1,"name":"x","predicate":"","target":"","value":""}]}`), nil
			}
		}
		return workflowModel(ctx, task)
	}
	if _, err := analysis.Process(ctx, root, analysis.ProcessOptions{Crosscheck: "strict"}, interrupt); err == nil || !strings.Contains(err.Error(), "invalid or duplicate finding") {
		t.Fatal(err)
	}
	failed, err := analysis.Status(ctx, root)
	if err != nil || failed.Progress == nil || failed.Progress.Phase != "failed" || failed.Progress.Stage != "knowledge.crosscheck" || failed.Progress.Tasks[0].Done != 1 || failed.Progress.Tasks[0].Finished {
		t.Fatal(failed.Progress, err)
	}
	var resumed analysis.Progress
	watched := analysis.WithProgress(ctx, func(s analysis.Progress) {
		if s.Stage == "knowledge.crosscheck" {
			resumed = s
		}
	})
	p, err = analysis.Process(watched, root, analysis.ProcessOptions{Crosscheck: "strict"}, interrupt)
	if err != nil || checks != 3 || p.Status != "complete" {
		t.Fatal(p, checks, err)
	}
	if resumed.RunID == failed.Progress.RunID || len(resumed.Tasks) != 1 || resumed.Tasks[0].Reused != 1 || resumed.Tasks[0].Done != 2 || resumed.Tasks[0].Total != 2 {
		t.Fatal(resumed)
	}
	dir := filepath.Join(root, "documents/book")
	if err = os.Remove(filepath.Join(dir, "index.md")); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(root, "projections/index.md")); err != nil {
		t.Fatal(err)
	}
	p, err = analysis.Process(ctx, root, analysis.ProcessOptions{}, nil)
	if err != nil || p.Task != nil || len(p.Completed) == 0 || p.State.Pending != 0 {
		t.Fatal(p, err)
	}
	if err = os.WriteFile(filepath.Join(dir, "index.md"), []byte("my notes"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = analysis.Process(ctx, root, analysis.ProcessOptions{}, nil); err == nil || !strings.Contains(err.Error(), "preserving") {
		t.Fatal(err)
	}
}

func TestKnowledgeDeltaValidationAndAgentResume(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	if _, err := analysis.Process(ctx, root, analysis.ProcessOptions{}, workflowModel); err != nil {
		t.Fatal(err)
	}
	addText(t, root, "book", "Alicja nie spotkała Kota.")
	r, err := analysis.Process(ctx, root, analysis.ProcessOptions{}, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(string(task.Schema), `"reviews"`) {
			return nil, fmt.Errorf("interrupted")
		}
		return workflowModel(ctx, task)
	})
	if err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatal(r, err)
	}
	r, err = analysis.Process(ctx, root, analysis.ProcessOptions{}, nil)
	if err != nil || r.Task == nil || r.Next.Action != "knowledge.delta" {
		t.Fatal(r, err)
	}
	in := genesis.Input{Root: root, Ticket: r.Task.Ticket, Answer: []byte(`{"reviews":[]}`)}
	if _, err := genesis.Invoke(ctx, "process", in, nil); err == nil {
		t.Fatal("accepted incomplete comparison")
	}
	in.Answer, err = workflowModel(ctx, *r.Task)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = genesis.Invoke(ctx, "process", in, nil); err != nil {
		t.Fatal(err)
	}
	delta, err := analysis.KnowledgeDelta(ctx, root, analysis.DeltaOptions{ID: "book"}, nil)
	if err != nil || delta.Counts["RelationRemoved"] != 1 || delta.Counts["AssertionChanged"] != 1 {
		t.Fatal(delta, err)
	}
	if _, err := genesis.Invoke(ctx, "process", in, nil); err == nil {
		t.Fatal("replayed process ticket")
	}
}

func TestProcessUntilStructure(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	addText(t, root, "second", example)
	enableGrants(t, root)
	var calls atomic.Int32
	model := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		calls.Add(1)
		if !strings.Contains(string(task.Schema), `"document_type"`) {
			return nil, fmt.Errorf("executed a later stage")
		}
		return workflowModel(ctx, task)
	}
	opt := analysis.ProcessOptions{Until: "structure", WorkflowOptions: analysis.WorkflowOptions{Workers: 8}}
	if _, err := analysis.Process(ctx, root, analysis.ProcessOptions{Until: "typo"}, model); err == nil || calls.Load() != 0 {
		t.Fatal("invalid boundary allowed")
	}
	for _, want := range []int{2, 0} {
		got, err := analysis.Process(ctx, root, opt, model)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != "complete" || got.State.Until != "structure" || got.State.Pending != 0 || len(got.Completed) != want || calls.Load() != 2 {
			t.Fatal(got, calls.Load())
		}
		for _, doc := range got.State.Documents {
			if doc.Sections != 1 || !doc.Markdown || doc.KnowledgeRevision != 0 || len(doc.Changes) != 0 {
				t.Fatal(doc)
			}
			read(t, filepath.Join(root, "documents", doc.ID, "index.md"))
		}
	}
	if s := schemaState(t, root); s.Version != 1 || len(s.Scanned) > 0 {
		t.Fatal("profile processed beyond boundary")
	}
	full, err := analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil || full.Next == nil || full.Next.Action != "schema.discover" {
		t.Fatal(full.Next, err)
	}
}

func TestProcessUntilKnowledge(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	addText(t, root, "second", example)
	opt := analysis.ProcessOptions{Until: "knowledge", WorkflowOptions: analysis.WorkflowOptions{Workers: 2}, Crosscheck: "strict", Reconcile: true}
	for _, steps := range []int{4, 0} {
		result, err := analysis.Process(ctx, root, opt, workflowModel)
		if err != nil {
			t.Fatal(err)
		}
		if result.Status != "complete" || len(result.Completed) != steps || result.State.Pending != 0 {
			t.Fatal(result)
		}
		for _, doc := range result.State.Documents {
			if len(doc.Changes) != 1 || doc.KnowledgeRevision != 0 || !doc.Markdown {
				t.Fatal(doc)
			}
		}
	}
	plan, err := analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil || plan.Next == nil || plan.Next.Action != "knowledge.review" {
		t.Fatal(plan.Next, err)
	}
}

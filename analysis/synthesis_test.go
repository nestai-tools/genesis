package analysis_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

const lateSource = example + " Alicja opublikowała książkę w 1787 roku. Wcześniej, w latach 1761–1780, przygotowała notatki."
const earlySource = example + " Alicja opublikowała tę książkę w 1785 roku."

func synthesisModel(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
	_, input, _ := strings.Cut(task.Prompt, "Input JSON\n")
	var header struct{ Stage string }
	if err := json.Unmarshal([]byte(input), &header); err != nil {
		return nil, err
	}
	switch header.Stage {
	case "temporal":
		var g struct {
			Document string
			Blocks   []struct {
				Artifacts map[string]string
				Text      string
			}
		}
		if err := json.Unmarshal([]byte(input), &g); err != nil {
			return nil, err
		}
		id := ""
		for key, name := range g.Blocks[0].Artifacts {
			if name == "Alicja" {
				id = key
			}
		}
		year, quote := "1785", "Alicja opublikowała tę książkę w 1785 roku."
		if g.Document == "book" {
			year, quote = "1787", "Alicja opublikowała książkę w 1787 roku."
		}
		event := func(key, label, axis, start, end, q string) map[string]any {
			return map[string]any{"key": key, "artifact": id, "label": label, "axis": axis, "start": start, "end": end, "approximate": false, "confidence": "high", "reason": "Podane w źródle.", "block": 1, "quote": q}
		}
		events := []any{event("work", "Publikacja", "document", year, year, quote)}
		links := []any{}
		if g.Document == "book" {
			sentence := "Wcześniej, w latach 1761–1780, przygotowała notatki."
			events = append(events, event("notes", "Notatki", "event", "1761", "1780", sentence))
			links = append(links, map[string]any{"from": "notes", "to": "work", "kind": "before", "reason": "Wcześniej", "block": 1, "quote": quote + " " + sentence})
		}
		return json.Marshal(map[string]any{"events": events, "links": links})
	case "temporal-review":
		var g struct {
			Events []analysis.Event
			Links  []analysis.TemporalLink
		}
		if err := json.Unmarshal([]byte(input), &g); err != nil {
			return nil, err
		}
		var decisions []map[string]string
		check := func(id string) {
			decisions = append(decisions, map[string]string{"id": id, "decision": "accept", "reason": "Źródło potwierdza."})
		}
		for _, e := range g.Events {
			check(e.ID)
		}
		for _, l := range g.Links {
			check(l.ID)
		}
		return json.Marshal(map[string]any{"verdicts": decisions})
	case "reconcile":
		var group struct{ Left, Right []analysis.ReconcileFact }
		if err := json.Unmarshal([]byte(input), &group); err != nil {
			return nil, err
		}
		var assessments []map[string]any
		for _, a := range group.Left {
			matches := []map[string]string{}
			for _, b := range group.Right {
				if strings.Contains(a.Statement, "Publikacja") && strings.Contains(b.Statement, "Publikacja") {
					matches = append(matches, map[string]string{"other": b.ID, "kind": "conflict", "confidence": "high", "reason": "Dwa lata wydania tej samej książki."})
				}
			}
			assessments = append(assessments, map[string]any{"id": a.ID, "matches": matches})
		}
		return json.Marshal(map[string]any{"assessments": assessments})
	}
	if strings.Contains(string(task.Schema), `"assertions"`) {
		return []byte(strings.Replace(knowledge, `"quote":"Alicja"`, `"quote":"Alicja spotkała"`, 1)), nil
	}
	return workflowModel(ctx, task)
}

func TestTemporalReconcileProcess(t *testing.T) {
	ctx := t.Context()
	root := sample(t, lateSource)
	addText(t, root, "second", earlySource)
	opt := analysis.ProcessOptions{WorkflowOptions: analysis.WorkflowOptions{Workers: 3}}
	r, err := analysis.Process(ctx, root, opt, synthesisModel)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "complete" || r.State.Events != 3 || r.State.TimeLinks != 1 || r.State.ReconcileEnabled || r.State.Reconcile != "" || r.State.Pending != 0 {
		t.Fatal(r.State)
	}
	for _, step := range r.Completed {
		if step.Action == "knowledge.reconcile" {
			t.Fatal("default process ran a full comparison")
		}
	}
	plan, err := analysis.Plan(ctx, root, analysis.PlanOptions{Reconcile: true})
	if err != nil || !plan.ReconcileEnabled || len(plan.Steps) != 1 || plan.Steps[0].Action != "knowledge.reconcile" || plan.Tokens == 0 {
		t.Fatal(plan, err)
	}
	opt.Reconcile = true
	r, err = analysis.Process(ctx, root, opt, synthesisModel)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != "complete" || !r.State.ReconcileEnabled || r.State.Conflicts != 1 || r.State.Unresolved != 0 {
		t.Fatal(r.State)
	}
	state, err := analysis.Status(ctx, root)
	if err != nil || state.ReconcileEnabled || state.Reconcile == "" || state.Reconcile != r.State.Reconcile || state.Conflicts != 1 || state.Pending != 0 {
		t.Fatal("default status must retain the current report", state, err)
	}
	view, err := analysis.KnowledgeView(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	first := view.Events[0]
	if first.Start != "1761" || view.Events[1].Start != "1785" || view.Events[2].Start != "1787" || first.Source.DocumentID != "book" {
		t.Fatal(view.Events)
	}
	for _, name := range []string{"projections/chronology/index.md", "projections/chronology/" + first.Artifact + ".md", "projections/reconcile/index.md", r.State.Temporal, r.State.Reconcile} {
		if !strings.Contains(string(read(t, filepath.Join(root, name))), "1787") {
			t.Fatal(name)
		}
	}
	contextPage := read(t, filepath.Join(root, "projections/context", first.Artifact+".md"))
	if !strings.Contains(string(contextPage), "../chronology/"+first.Artifact+".md") {
		t.Fatal("artifact context missing chronology link")
	}
	timeline, err := genesis.Invoke(ctx, "timeline", genesis.Input{Root: root, ID: first.Artifact, From: 1775, To: 1785}, nil)
	if err != nil {
		t.Fatal(err)
	}
	nav := timeline.(analysis.Navigation)
	if len(nav.Events) != 2 || nav.Events[0].ID != first.ID || len(nav.TimeLinks) != 1 {
		t.Fatal(nav)
	}
	occurrences, err := analysis.Navigate(ctx, root, "timeline", analysis.NavigationOptions{ID: first.Artifact})
	if err != nil || len(occurrences.Items) == 0 || len(occurrences.Events) != 0 {
		t.Fatal(occurrences, err)
	}
	c := view.Reconcile.Cases[0]
	reviewID := c.ID
	model := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(string(task.Schema), `"queries"`) {
			return []byte(`{"queries":["Publikacja"]}`), nil
		}
		if !strings.Contains(task.Prompt, c.ID) {
			return nil, fmt.Errorf("missing reconciliation context")
		}
		return []byte(fmt.Sprintf(`{"status":"answered","claims":[],"inference_ids":[],"review_ids":["%s"]}`, reviewID)), nil
	}
	ask := analysis.AskOptions{Query: "Kiedy opublikowano książkę?"}
	a, err := analysis.Ask(ctx, root, ask, model)
	if err != nil || len(a.Sources) != 2 || a.Claims[0].Kind != "conflict" || !strings.Contains(a.Answer, "[conflict]") || a.Sources[0].Document == a.Sources[1].Document {
		t.Fatal(a, err)
	}
	reviewID = "unknown"
	if _, err = analysis.Ask(ctx, root, ask, model); err == nil {
		t.Fatal("accepted foreign judgment")
	}
	again, err := analysis.Process(ctx, root, opt, func(context.Context, analysis.Task) (json.RawMessage, error) {
		return nil, fmt.Errorf("unexpected model call")
	})
	if err != nil || len(again.Completed) != 0 {
		t.Fatal(again, err)
	}
	res, err := analysis.Reconcile(ctx, root, analysis.SynthesisOptions{Override: map[string]string{c.ID: "ambiguous"}, Reason: "Sprawdzić wydanie."}, nil)
	if err != nil || res.Counts["ambiguous"] != 1 || len(res.Reconcile.Cases[0].History) != 2 {
		t.Fatal(err, res)
	}
	z, err := analysis.Temporal(ctx, root, analysis.SynthesisOptions{Override: map[string]string{first.ID: "reject"}, Reason: "Wyłączono do kontroli."}, nil)
	if err != nil || z.Counts["events"] != 2 || z.Counts["links"] != 0 {
		t.Fatal(err, z)
	}
	if _, err := analysis.Temporal(ctx, root, analysis.SynthesisOptions{Override: map[string]string{view.TimeLinks[0].ID: "accept"}, Reason: "Próba przywrócenia."}, nil); err == nil {
		t.Fatal("accepted a link with a rejected event")
	}
	state, err = analysis.Status(ctx, root)
	if err != nil || state.Reconcile != "" || state.Next != nil || state.Status != "ready" {
		t.Fatal(err, state)
	}
	plan, err = analysis.Plan(ctx, root, analysis.PlanOptions{Reconcile: true})
	if err != nil || plan.Next == nil || plan.Next.Action != "knowledge.reconcile" {
		t.Fatal(err, plan)
	}
	addText(t, root, "book", "Nowy tekst")
	view, err = analysis.KnowledgeView(ctx, root)
	if err != nil || view.Temporal != nil || view.Reconcile != nil {
		t.Fatal("stale views", err)
	}
	if _, err = os.Stat(filepath.Join(root, "projections/chronology/index.md")); !os.IsNotExist(err) {
		t.Fatal("stale timeline", err)
	}
}

func TestSynthesisTickets(t *testing.T) {
	ctx := t.Context()
	root := sample(t, lateSource)
	addText(t, root, "second", earlySource)
	o := analysis.ProcessOptions{Reconcile: true}
	stages := map[string]bool{}
	for range 24 {
		r, err := analysis.Process(ctx, root, o, nil)
		if err != nil {
			t.Fatal(err)
		}
		if r.Task == nil {
			if r.State.Conflicts != 1 || len(stages) != 3 {
				t.Fatal(r.State, stages)
			}
			return
		}
		o.Ticket = r.Task.Ticket
		o.Answer, err = synthesisModel(ctx, *r.Task)
		if err != nil {
			t.Fatal(err)
		}
		_, input, _ := strings.Cut(r.Task.Prompt, "Input JSON\n")
		var header struct{ Stage string }
		if err = json.Unmarshal([]byte(input), &header); err != nil {
			t.Fatal(err)
		}
		if stages[header.Stage] {
			continue
		}
		bad := o
		switch header.Stage {
		case "temporal":
			bad.Answer = []byte(strings.Replace(string(o.Answer), "Alicja", "unrelated", 1))
		case "temporal-review":
			bad.Answer = []byte(`{"verdicts":[]}`)
		case "reconcile":
			without := o
			without.Reconcile = false
			if _, err := analysis.Process(ctx, root, without, nil); err == nil {
				t.Fatal("accepted a reconciliation ticket without opting in")
			}
			bad.Answer = []byte(`{"assessments":[]}`)
		default:
			continue
		}
		stages[header.Stage] = true
		if _, err = analysis.Process(ctx, root, bad, nil); err == nil {
			t.Fatalf("invalid %s accepted", header.Stage)
		}
	}
	t.Fatal("workflow did not converge")
}

func TestProcessContinuesAfterTemporalRepair(t *testing.T) {
	root := sample(t, lateSource+"\n\n"+lateSource)
	var progress analysis.TaskProgress
	ctx := analysis.WithProgress(t.Context(), func(p analysis.Progress) {
		if p.Stage == "knowledge.temporal" {
			progress = p.Tasks[0]
		}
	})
	var attempts, children, reviews int
	gen := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		switch {
		case strings.Contains(string(task.Schema), `"document_type"`):
			return onePerBlock(ctx, task)
		case strings.Contains(string(task.Schema), `"assertions"`):
			in, err := decodeInput(task)
			if err != nil {
				return nil, err
			}
			return groupedReply(in.Blocks[0].ID), nil
		case strings.Contains(string(task.Schema), `"events"`):
			_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
			var in struct{ Blocks []struct{ Block int } }
			if err := json.Unmarshal([]byte(raw), &in); err != nil {
				return nil, err
			}
			if len(in.Blocks) > 1 {
				attempts++
				return []byte(`{"events":[]}`), nil
			}
			children++
			answer, err := synthesisModel(ctx, task)
			return []byte(strings.ReplaceAll(string(answer), `"block":1`, fmt.Sprintf(`"block":%d`, in.Blocks[0].Block))), err
		case strings.Contains(string(task.Schema), `"verdicts"`):
			reviews++
		}
		return synthesisModel(ctx, task)
	}
	opt := analysis.ProcessOptions{AdaptiveBatching: true, BatchSections: 1}
	result, err := analysis.Process(ctx, root, opt, gen)
	if err != nil || result.Status != "complete" || result.State.Pending != 0 || result.State.Events != 4 || result.State.TimeLinks != 2 || result.State.Temporal == "" {
		t.Fatal(err, result.State)
	}
	if attempts != 2 || children != 2 || reviews != 1 || !progress.Finished || progress.Done != 2 || progress.Splits != 1 || progress.Synthesis.Reviewed != 6 {
		t.Fatal(attempts, children, reviews, progress)
	}
}

func TestTemporalReviewRecoveryPublishesAudit(t *testing.T) {
	ctx := t.Context()
	root := sample(t, lateSource)
	reviews := 0
	model := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		_, input, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var group struct {
			Stage  string
			Events []analysis.Event
		}
		if err := json.Unmarshal([]byte(input), &group); err != nil {
			return nil, err
		}
		if group.Stage == "temporal-review" {
			reviews++
			if strings.Contains(string(task.Schema), `"accept"`) || !strings.Contains(task.Prompt, "BOTH endpoint events") {
				return nil, fmt.Errorf("unrestricted review")
			}
			// The provider consistently omits the second event and link.
			return json.Marshal(map[string]any{"verdicts": []any{map[string]string{
				"id": group.Events[0].ID, "decision": "ambiguous", "reason": "Niepewne.",
			}}})
		}
		raw, err := synthesisModel(ctx, task)
		if group.Stage == "temporal" {
			raw = []byte(strings.ReplaceAll(string(raw), `"high"`, `"medium"`))
		}
		return raw, err
	}
	run, err := analysis.Process(ctx, root, analysis.ProcessOptions{}, model)
	if err != nil || run.Status != "complete" || run.State.Pending != 0 || run.State.Temporal == "" || reviews != 2 || run.State.TimeLinks != 0 || run.State.Events != 0 {
		t.Fatal(err, run.Status, run.State.Pending, reviews)
	}
	v, err := analysis.KnowledgeView(ctx, root)
	if err != nil || v.Temporal == nil || len(v.Temporal.Events) != 2 || len(v.Temporal.Links) != 1 {
		t.Fatal(err)
	}
	e, l := v.Temporal.Events, v.Temporal.Links[0]
	if e[0].History[0].Actor != "ai" || e[1].History[0].Actor != "validator" || l.History[0].Actor != "validator" ||
		!strings.Contains(string(read(t, filepath.Join(root, run.State.Temporal))), "validator · ambiguous") {
		t.Fatal(e, l)
	}
	// The validator never promotes a claim, but a manual correction remains possible.
	decisions := map[string]string{e[0].ID: "accept", e[1].ID: "accept", l.ID: "accept"}
	updated, err := analysis.Temporal(ctx, root, analysis.SynthesisOptions{Override: decisions, Reason: "Zweryfikowano źródło."}, nil)
	if err != nil || updated.Counts["events"] != 2 || updated.Counts["links"] != 1 || updated.Temporal.Links[0].History[1].Actor != "manual" {
		t.Fatal(err, updated.Counts)
	}
}

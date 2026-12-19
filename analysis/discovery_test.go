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

// Exact excerpts of the two demo2 TeX sources. Tests import them into an
// isolated repository and never depend on the state of the ongoing full run.
const volumeOne = `miscellaneous investigations between the years 1761 and 1780.
The first three of Laplace's memoirs relating to our subject were
published during this period` // Todhunter I, Art. 685, lines 20387–20389.
const volumeTwo = `\textsc{Laplace's} fourth memoir on our subject is contained in
the Paris \textit{Mémoires} for 1782, published in 1785` // Todhunter II, Art. 848, lines 2594–2595.

func todhunterKnowledge(first bool) json.RawMessage {
	text, name := volumeTwo, "fourth memoir"
	if first {
		text, name = volumeOne, "first three"
	}
	data, _ := json.Marshal(map[string]any{
		"artifacts": []any{
			map[string]any{"key": "laplace", "label": "Laplace", "type": "Person", "aliases": []string{}, "description": "Author"},
			map[string]any{"key": "work", "label": name, "type": "Work", "aliases": []string{}, "description": name},
		},
		"mentions": []any{
			map[string]any{"artifact": "laplace", "name": "Laplace", "quote": "Laplace", "block": 1},
			map[string]any{"artifact": "work", "name": name, "quote": name, "block": 1},
		},
		"assertions": []any{},
		"relations":  []any{map[string]any{"subject": "work", "target": "laplace", "predicate": "author", "quote": text, "block": 1}},
	})
	return data
}

func todhunterModel(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
	return todhunterReply(ctx, task, false)
}

func todhunterReply(ctx context.Context, task analysis.Task, audit bool) (json.RawMessage, error) {
	_, input, _ := strings.Cut(task.Prompt, "Input JSON\n")
	switch {
	case strings.Contains(string(task.Schema), `"findings"`):
		if !audit {
			return nil, fmt.Errorf("unexpected cross-check")
		}
		var batch struct {
			Document  string
			Artifacts []struct{ ID, Label string }
		}
		if err := json.Unmarshal([]byte(input), &batch); err != nil {
			return nil, err
		}
		for _, a := range batch.Artifacts {
			if batch.Document == "second" && a.Label == "fourth memoir" {
				return []byte(fmt.Sprintf(`{"findings":[{"kind":"assertion","artifact":"%s","block":1,"quote":"published in 1785","note":"Use publication date","name":"","predicate":"publication","value":"1785","target":""}]}`, a.ID)), nil
			}
		}
	case strings.Contains(string(task.Schema), `"assertions"`):
		return todhunterKnowledge(strings.Contains(input, "1761")), nil
	case strings.Contains(string(task.Schema), `"proposals"`):
		var group struct {
			Via        string
			Premises   []analysis.Fact
			Crosscheck []analysis.Finding
		}
		if err := json.Unmarshal([]byte(input), &group); err != nil {
			return nil, err
		}
		if len(group.Premises) != 2 || (!audit && len(group.Crosscheck) != 0) ||
			(audit && (len(group.Crosscheck) != 1 || group.Crosscheck[0].Value != "1785")) {
			return nil, fmt.Errorf("unexpected discovery context %s", input)
		}
		a, b := group.Premises[0], group.Premises[1]
		if a.Target != b.Target || a.Target != group.Via || a.Source.Quote != volumeOne || b.Source.Quote != volumeTwo {
			return nil, fmt.Errorf("identity or source mismatch")
		}
		p := analysis.PremiseRelation{Subject: a.Subject, Target: b.Subject, Predicate: "published before", Evidence: []string{a.Source.ID, b.Source.ID}, Reason: "The first three were published by 1780, the fourth in 1785.", Confidence: "high"}
		bad := p
		bad.Predicate = "influenced"
		bad.Reason = "Same author."
		uncertain := p
		uncertain.Predicate = "same series"
		uncertain.Confidence = "medium"
		uncertain.Reason = "Series unspecified."
		return json.Marshal(map[string]any{"proposals": []analysis.PremiseRelation{p, bad, uncertain, p}})
	case strings.Contains(input, `"stage":"crosscheck-review"`):
		var in struct{ Items []struct{ Number int } }
		if err := json.Unmarshal([]byte(input), &in); err != nil {
			return nil, err
		}
		var verdicts []map[string]any
		for _, it := range in.Items {
			verdicts = append(verdicts, map[string]any{"number": it.Number, "decision": "reject", "confidence": "high", "reason": "Retain as a discovery hint only."})
		}
		return json.Marshal(map[string]any{"verdicts": verdicts})
	case strings.Contains(string(task.Schema), `"verdicts"`):
		var group struct{ Proposals []analysis.Inference }
		if err := json.Unmarshal([]byte(input), &group); err != nil {
			return nil, err
		}
		if len(group.Proposals) != 3 {
			return nil, fmt.Errorf("duplicate proposal")
		}
		var verdicts []map[string]string
		for i, p := range group.Proposals {
			verdicts = append(verdicts, map[string]string{"id": p.ID, "decision": []string{"accept", "reject", "ambiguous"}[i], "reason": []string{"1780 < 1785", "No evidence of influence", "Insufficient series information"}[i]})
		}
		return json.Marshal(map[string]any{"verdicts": verdicts})
	}
	return workflowModel(ctx, task)
}

func TestDiscoveryTodhunter(t *testing.T) {
	t.Run("default", func(t *testing.T) { testDiscoveryTodhunter(t, "") })
	t.Run("with audit", func(t *testing.T) { testDiscoveryTodhunter(t, "strict") })
}

func testDiscoveryTodhunter(t *testing.T, mode string) {
	ctx := t.Context()
	root := sample(t, volumeOne)
	addText(t, root, "second", volumeTwo)
	opt := analysis.ProcessOptions{WorkflowOptions: analysis.WorkflowOptions{Workers: 3}, Crosscheck: mode}
	audit := mode == "strict"
	r, err := analysis.Process(ctx, root, opt, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		return todhunterReply(ctx, task, audit)
	})
	if err != nil {
		t.Fatal(err)
	}
	if r.State.Inferred != 1 || r.State.AmbiguousRelations != 1 || r.State.Counts.Relations != 2 || r.State.Discovery == "" || r.Status != "complete" {
		t.Fatal(r.State)
	}
	result, err := genesis.Invoke(ctx, "knowledge.discover", genesis.Input{Root: root}, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := result.(analysis.DiscoveryResult)
	if out.Report == nil || len(out.Report.Proposals) != 3 || out.Index != r.State.Discovery {
		t.Fatal(out)
	}
	md := string(read(t, filepath.Join(root, out.Index)))
	if (out.Report.Crosscheck != "") != audit || strings.Contains(md, "../../crosschecks/") != audit {
		t.Fatal("unexpected audit reference", out.Report.Crosscheck, md)
	}
	plan, err := analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil || plan.CrosscheckMode != "off" || (plan.Crosscheck != "") != audit || plan.Pending != 0 || plan.Pairs != 0 || len(plan.CheckDocuments) != 0 {
		t.Fatal(plan, err)
	}
	if !audit {
		strict, err := analysis.Plan(ctx, root, analysis.PlanOptions{Crosscheck: "strict"})
		if err != nil || strict.Next == nil || strict.Next.Action != "knowledge.crosscheck" || strict.Pairs == 0 {
			t.Fatal("explicit audit should still be available", strict, err)
		}
	}
	p := out.Report.Proposals[0]
	if !strings.Contains(md, "No evidence of influence") {
		t.Fatal("missing audit")
	}
	card := filepath.Join(root, "knowledge/artifacts", p.Subject+".md")
	for _, file := range []string{card, filepath.Join(root, "projections/relationships", p.Target+".md")} {
		data := string(read(t, file))
		for _, want := range []string{"[inferred]", "documents/book/", "documents/second/", "1785", "1761"} {
			if !strings.Contains(data, want) || strings.Contains(data, "influenced") {
				t.Fatal(data)
			}
		}
	}
	nav, err := analysis.Navigate(ctx, root, "relations", analysis.NavigationOptions{ID: p.Target})
	if err != nil || len(nav.Items) != 2 || len(nav.Items[1].Sources) != 2 || nav.Items[1].Kind != "inferred" {
		t.Fatal(nav, err)
	}
	ask := analysis.AskOptions{Query: "When?"}
	selectID := p.ID
	reply := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(string(task.Schema), `"queries"`) {
			return []byte(`{"queries":["fourth memoir"]}`), nil
		}
		if !strings.Contains(task.Prompt, p.ID) || strings.Contains(task.Prompt, "influenced") {
			return nil, fmt.Errorf("unexpected conclusions")
		}
		return []byte(fmt.Sprintf(`{"status":"answered","claims":[],"inference_ids":["%s"]}`, selectID)), nil
	}
	answer, err := analysis.Ask(ctx, root, ask, reply)
	if err != nil || len(answer.Sources) != 2 || answer.Sources[0].Document == answer.Sources[1].Document || !strings.Contains(answer.Answer, "[inferred]") || answer.Claims[0].InferenceID != p.ID {
		t.Fatal(answer, err)
	}
	selectID = out.Report.Proposals[1].ID
	if _, err = analysis.Ask(ctx, root, ask, reply); err == nil {
		t.Fatal("rejected relation was allowed")
	}
	again, err := analysis.Process(ctx, root, opt, func(context.Context, analysis.Task) (json.RawMessage, error) {
		return nil, fmt.Errorf("unexpected model call")
	})
	if err != nil || len(again.Completed) != 0 || again.State.Inferred != 1 {
		t.Fatal(again, err)
	}
	override := analysis.DiscoveryOptions{Override: map[string]string{p.ID: "reject"}, Reason: "Needs a closer look"}
	changed, err := analysis.Discover(ctx, root, override, nil)
	if err != nil || changed.Inferred != 0 || len(changed.Report.Proposals[0].History) != 2 || strings.Contains(string(read(t, card)), "[inferred]") {
		t.Fatal(changed, err)
	}
	override.Override[p.ID] = "accept"
	override.Reason = "Checked the dates"
	if _, err = analysis.Discover(ctx, root, override, nil); err != nil {
		t.Fatal(err)
	}
	addText(t, root, "second", "New edition")
	view, err := analysis.KnowledgeView(ctx, root)
	if err != nil || len(view.Inferred) != 0 || strings.Contains(string(read(t, card)), "[inferred]") {
		t.Fatal("stale inference", err)
	}
}

func TestDiscoveryTicketAndValidation(t *testing.T) {
	ctx := t.Context()
	root := sample(t, volumeOne)
	addText(t, root, "second", volumeTwo)
	var options analysis.ProcessOptions
	for i := 0; i < 16; i++ {
		run, err := analysis.Process(ctx, root, options, nil)
		if err != nil {
			t.Fatal(err)
		}
		if run.Task == nil {
			if run.Status != "complete" || run.State.Inferred != 1 {
				t.Fatal(run.State)
			}
			return
		}
		task := *run.Task
		options.Ticket = task.Ticket
		options.Answer, err = todhunterModel(ctx, task)
		if err != nil {
			t.Fatal(err)
		}
		if run.Next.Action == "knowledge.discover" {
			bad := options
			if strings.Contains(string(task.Schema), `"proposals"`) {
				var data struct {
					Proposals []analysis.PremiseRelation `json:"proposals"`
				}
				if err = json.Unmarshal(options.Answer, &data); err != nil {
					t.Fatal(err)
				}
				data.Proposals[0].Evidence[1] = data.Proposals[0].Evidence[0]
				bad.Answer, _ = json.Marshal(data)
			} else {
				bad.Answer = []byte(`{"verdicts":[]}`)
			}
			if _, err := analysis.Process(ctx, root, bad, nil); err == nil {
				t.Fatal("accepted invalid discovery reply")
			}
			view, err := analysis.KnowledgeView(ctx, root)
			if err != nil || len(view.Inferred) > 0 {
				t.Fatal("premature publication", err)
			}
		}
	}
	t.Fatal("process did not converge")
}

func TestDiscoveryBlockedReviewAndStaleSnapshot(t *testing.T) {
	ctx := t.Context()
	root := sample(t, volumeOne)
	addText(t, root, "second", volumeTwo)
	attempts, proposalCalls := 0, 0
	broken := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(string(task.Schema), `"verdicts"`) {
			attempts++
			return []byte(`{"verdicts":[]}`), nil
		}
		if strings.Contains(string(task.Schema), `"proposals"`) {
			proposalCalls++
		}
		return todhunterModel(ctx, task)
	}
	run, err := analysis.Process(ctx, root, analysis.ProcessOptions{}, broken)
	if err == nil || run.Status != "blocked" || attempts != 2 || proposalCalls != 1 {
		t.Fatal(run.Status, err, attempts, proposalCalls)
	}
	status, err := analysis.Status(ctx, root)
	if err != nil || status.Discovery != "" || status.Next == nil || status.Next.Action != "knowledge.discover" || status.Progress.Tasks[0].Cells != "db" || status.Progress.Tasks[0].Discovery.Proposed != 3 {
		t.Fatal(status, err)
	}
	next := filepath.Join(t.TempDir(), "edition.txt")
	if err := os.WriteFile(next, []byte("Different edition"), 0600); err != nil {
		t.Fatal(err)
	}
	retry := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if !strings.Contains(string(task.Schema), `"verdicts"`) {
			return nil, fmt.Errorf("proposal should be cached")
		}
		if _, err := genesis.Add(root, next, "second", nil); err != nil {
			return nil, err
		}
		return todhunterModel(ctx, task)
	}
	if _, err := analysis.Discover(ctx, root, analysis.DiscoveryOptions{}, retry); err == nil || !strings.Contains(err.Error(), "finish extraction") {
		t.Fatal("failed to prevent stale publication", err)
	}
	files, _ := filepath.Glob(filepath.Join(root, "knowledge/discoveries/*/*.json"))
	if len(files) != 0 {
		t.Fatal(files)
	}
}

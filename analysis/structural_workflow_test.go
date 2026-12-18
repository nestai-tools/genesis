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

func structuralFixture(t *testing.T) string {
	t.Helper()
	root := sample(t, formText)
	enableGrants(t, root)
	modelRun(t, root, "book", "structure", sections)
	if _, err := analysis.RunSchema(t.Context(), root, "schema.discover", analysis.WorkflowOptions{}, func(context.Context, analysis.Task) (json.RawMessage, error) { return []byte(`{"proposals":[]}`), nil }); err != nil {
		t.Fatal(err)
	}
	d := modelRun(t, root, "book", "knowledge", formDraft)
	if _, err := analysis.ReviewChange(t.Context(), root, proposalID(d), true, nil); err != nil {
		t.Fatal(err)
	}
	// The first pass finds no acceptable relationship between the two quotations.
	_, err := analysis.Discover(t.Context(), root, analysis.DiscoveryOptions{}, func(context.Context, analysis.Task) (json.RawMessage, error) {
		return []byte(`{"proposals":[]}`), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func structuralModel(_ context.Context, task analysis.Task) (json.RawMessage, error) {
	_, input, _ := strings.Cut(task.Prompt, "Input JSON\n")
	var g struct {
		Stage   string
		Outline []struct{ Title string }
		Blocks  []struct{ Text string }
		Cases   []struct {
			Child   hierItem
			Parents []hierItem
		}
		Findings []analysis.StructuralFinding
	}
	if err := json.Unmarshal([]byte(input), &g); err != nil {
		return nil, err
	}
	if g.Stage == "structural-global-review" {
		return []byte(`{"summary":"Hierarchy is consistent.","changes":[]}`), nil
	}
	if len(g.Outline) != 1 || len(g.Blocks) != 1 || g.Blocks[0].Text != formText || len(g.Cases) != 1 || len(g.Cases[0].Parents) != 1 {
		return nil, fmt.Errorf("unexpected structure input %s", input)
	}
	if g.Stage == "structural-discovery-review" {
		if len(g.Findings) != 1 || len(g.Findings[0].History) != 0 {
			return nil, fmt.Errorf("expected independent review")
		}
		return json.Marshal(map[string]any{"verdicts": []map[string]string{{"id": g.Findings[0].ID, "decision": "accept", "reason": "The field is under this heading."}}})
	}
	if g.Stage != "structural-discovery" {
		return nil, fmt.Errorf("unexpected stage %q", g.Stage)
	}
	proposal := analysis.StructuralProposal{Subject: g.Cases[0].Child.ID, Parent: g.Cases[0].Parents[0].ID, Confidence: "high", Reason: "The form explicitly names its section.", Containers: []analysis.StructuralContainer{{Type: "FormSection", Label: "Sekcja danych", Block: 1, Quote: "Sekcja danych"}}}
	return json.Marshal(map[string]any{"proposals": []analysis.StructuralProposal{proposal}})
}

func TestStructuralPublicationAndOverrides(t *testing.T) {
	ctx := t.Context()
	root := structuralFixture(t)
	invoke := func(in genesis.Input, generate analysis.Generate) analysis.SynthesisResult {
		t.Helper()
		in.Root = root
		value, err := genesis.Invoke(ctx, "knowledge.structural-discovery", in, generate)
		if err != nil {
			t.Fatal(err)
		}
		return value.(analysis.SynthesisResult)
	}
	preview := invoke(genesis.Input{Plan: true}, nil)
	if preview.Counts["groups"] != 1 || preview.Counts["subjects"] != 1 || preview.Counts["documents"] != 1 {
		t.Fatal(preview)
	}
	status, err := analysis.Status(ctx, root)
	if err != nil || status.Next == nil || status.Next.Action != "knowledge.structural-discovery" {
		t.Fatal(status.Next, err)
	}
	before, err := analysis.KnowledgeView(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	res := invoke(genesis.Input{Workers: 4}, structuralModel)
	if res.Status != "complete" || res.Counts["accept"] != 1 || res.Counts["containers"] != 1 || res.Counts["links"] != 2 {
		t.Fatal(res)
	}
	f := res.Structural.Findings[0]
	v, err := analysis.KnowledgeView(ctx, root)
	if err != nil || len(v.Entities) != 3 || len(v.Rows[f.Subject]) != 1 || v.Snapshot == before.Snapshot || len(v.Inferred[f.Subject]) != 1 {
		t.Fatal("unexpected graph", err)
	}
	section := v.ByID[v.Inferred[f.Subject][0].Target]
	if section.Type != "FormSection" || len(v.Inferred[section.ID]) != 2 || len(v.Inferred[f.Parent]) != 1 || v.Rows[section.ID][0].Source.Quote != "Sekcja danych" {
		t.Fatal(section)
	}
	for _, name := range []string{res.Index, section.Card, v.ByID[f.Subject].Card, "projections/relationships/" + f.Subject + ".md", "knowledge/index.md"} {
		if !strings.Contains(string(read(t, filepath.Join(root, name))), "Structural Discovery") {
			t.Fatal("missing audit link", name)
		}
	}
	values, err := v.ProjectionValues([]string{"entities", "relations", "structural_discovery"})
	if err != nil || !strings.Contains(values["structural_discovery"], f.ID) || !strings.Contains(values["entities"], section.ID) || strings.Count(values["relations"], "part_of_form") != 2 {
		t.Fatal(values, err)
	}
	if p := invoke(genesis.Input{Plan: true}, nil); p.Counts["groups"] != 0 || p.Index != res.Index {
		t.Fatal(p)
	}
	invoke(genesis.Input{}, func(context.Context, analysis.Task) (json.RawMessage, error) {
		return nil, fmt.Errorf("repeated analysis")
	})
	a, err := analysis.Discover(ctx, root, analysis.DiscoveryOptions{Plan: true}, nil)
	if err != nil || a.Hierarchy.Missing != 0 || a.Hierarchy.Inferred != 2 || a.PendingGroups != 0 {
		t.Fatal(a.Hierarchy, err)
	}
	change := func(decision string) analysis.SynthesisResult {
		return invoke(genesis.Input{Override: map[string]string{f.ID: decision}, Reason: "Correction"}, nil)
	}
	rejected := change("reject")
	if rejected.Counts["links"] != 0 || rejected.Counts["containers"] != 0 || len(rejected.Structural.Findings[0].History) != 2 {
		t.Fatal(rejected)
	}
	if _, err := os.Stat(filepath.Join(root, section.Card)); !os.IsNotExist(err) {
		t.Fatal("obsolete container still published")
	}
	corrected, err := analysis.KnowledgeView(ctx, root)
	if err != nil || len(corrected.Entities) != 2 || len(corrected.Inferred[f.Subject]) != 0 || strings.Contains(string(read(t, filepath.Join(root, v.ByID[f.Subject].Card))), "Structural Discovery") {
		t.Fatal("stale hierarchy", err)
	}
	restored := change("accept")
	if restored.Counts["links"] != 2 || len(restored.Structural.Findings[0].History) != 3 {
		t.Fatal(restored)
	}
	status, err = analysis.Status(ctx, root)
	if err != nil || status.StructuralDiscovery != res.Index || status.StructuralFindings["containers"] != 1 || status.Hierarchy.Missing != 0 {
		t.Fatal(status, err)
	}
	addText(t, root, "book", formText+" Zmienione.")
	changed, err := analysis.KnowledgeView(ctx, root)
	if err != nil || changed.Structural != nil || len(changed.Inferred[f.Subject]) > 0 {
		t.Fatal("prior edition leaked", err)
	}
}

func TestStructuralAgentTickets(t *testing.T) {
	root := structuralFixture(t)
	ctx := t.Context()
	var opt analysis.SynthesisOptions
	for i := 0; i <= 3; i++ {
		result, err := analysis.StructuralDiscovery(ctx, root, opt, nil)
		if err != nil {
			t.Fatal(err)
		}
		if i == 3 {
			if result.Status != "complete" || result.Counts["links"] != 2 {
				t.Fatal(result)
			}
			return
		}
		if result.Task == nil || result.Status != "pending" {
			t.Fatal(result)
		}
		opt.Ticket = result.Task.Ticket
		opt.Answer, err = structuralModel(ctx, *result.Task)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestStructuralGlobalVerificationAndRollback(t *testing.T) {
	root := structuralFixture(t)
	ctx := t.Context()
	phases := 0
	generate := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var g struct {
			Stage   string
			Items   []struct{ ID, Status string }
			Changes []analysis.StructuralEdit
		}
		if err := json.Unmarshal([]byte(raw), &g); err != nil {
			return nil, err
		}
		switch g.Stage {
		case "structural-global-review":
			phases++
			var field, form string
			for _, item := range g.Items {
				switch item.Status {
				case "accept":
					field = item.ID
				case "root":
					form = item.ID
				}
			}
			if field == "" || form == "" {
				return nil, fmt.Errorf("no field or form in global pass")
			}
			return json.Marshal(map[string]any{"summary": "Field belongs directly to the form.", "changes": []analysis.StructuralEdit{{Operation: "reparent", Subjects: []string{field}, Target: form, Containers: []analysis.StructuralContainer{}, Confidence: "high", Reason: "Verified against the heading."}}})
		case "structural-global-verify":
			phases++
			if len(g.Changes) != 1 || g.Changes[0].ID == "" || len(g.Changes[0].History) > 0 {
				return nil, fmt.Errorf("expected independent verification")
			}
			return json.Marshal(map[string]any{"verdicts": []map[string]string{{"id": g.Changes[0].ID, "decision": "accept", "reason": "Confirmed in original."}}})
		}
		return structuralModel(ctx, task)
	}
	res, err := analysis.StructuralDiscovery(ctx, root, analysis.SynthesisOptions{}, generate)
	if err != nil || phases != 2 || res.Counts["global_accept"] != 1 || res.Counts["containers"] != 0 || res.Counts["links"] != 1 {
		t.Fatal(res, phases, err)
	}
	id := res.Structural.Global.Changes[0].ID
	if !strings.Contains(string(read(t, filepath.Join(root, res.Index))), id) {
		t.Fatal("missing editable ID")
	}
	_, err = analysis.StructuralDiscovery(ctx, root, analysis.SynthesisOptions{}, generate)
	if err != nil || phases != 2 {
		t.Fatal("repeated global review", err)
	}
	restored, err := analysis.StructuralDiscovery(ctx, root, analysis.SynthesisOptions{Override: map[string]string{id: "reject"}, Reason: "Preserve original heading."}, nil)
	if err != nil || restored.Counts["containers"] != 1 || restored.Counts["links"] != 2 || len(restored.Structural.Global.Changes[0].History) != 2 {
		t.Fatal(restored, err)
	}
}

func TestStructuralLegacyReportOnlyRunsGlobalReview(t *testing.T) {
	ctx := t.Context()
	root := structuralFixture(t)
	res, err := analysis.StructuralDiscovery(ctx, root, analysis.SynthesisOptions{}, structuralModel)
	if err != nil {
		t.Fatal(err)
	}
	// Reproduce the report from an installation without a global pass.
	report := filepath.Join(root, filepath.Dir(res.Index), "report.json")
	res.Structural.Global = nil
	raw, err := json.Marshal(res.Structural)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(report, raw, 0600); err != nil {
		t.Fatal(err)
	}
	validationGit(t, root, "add", report)
	validationGit(t, root, "commit", "-m", "fixture: pre-global report")
	preview, err := analysis.StructuralDiscovery(ctx, root, analysis.SynthesisOptions{Plan: true}, nil)
	if err != nil || preview.Counts["groups"] != 0 || preview.Counts["global"] != 1 || preview.Counts["items"] != 3 {
		t.Fatal(preview, err)
	}
	status, err := analysis.Status(ctx, root)
	if err != nil || status.Next == nil || status.Next.Action != "knowledge.structural-discovery" || status.StructuralFindings["global_pending"] != 1 {
		t.Fatal(status.Next, err)
	}
	calls := 0
	gen := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		calls++
		if !strings.Contains(task.Prompt, `"stage":"structural-global-review"`) {
			return nil, fmt.Errorf("local work repeated")
		}
		return structuralModel(ctx, task)
	}
	opt := analysis.SynthesisOptions{WorkflowOptions: analysis.WorkflowOptions{Settings: analysis.Settings{Provider: "fixture", Model: "new-model"}}}
	next, err := analysis.StructuralDiscovery(ctx, root, opt, gen)
	if err != nil || calls != 1 || next.Structural.Global == nil || next.Structural.Global.Model.Model != "new-model" || next.Structural.Findings[0].ID != res.Structural.Findings[0].ID {
		t.Fatal(next, err, calls)
	}
}

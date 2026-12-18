package analysis_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

const formText = "Formularz zgłoszenia projektu. Sekcja danych zawiera pole Tytuł projektu."
const formDraft = `{"artifacts":[{"key":"form","type":"GrantApplication","label":"Formularz zgłoszenia projektu","description":"Formularz","aliases":[]},{"key":"field","type":"ApplicationField","label":"Tytuł projektu","description":"Tytuł","aliases":[]}],"mentions":[{"artifact":"form","name":"Formularz zgłoszenia projektu","block":1,"quote":"Formularz zgłoszenia projektu."},{"artifact":"field","name":"Tytuł projektu","block":1,"quote":"Sekcja danych zawiera pole Tytuł projektu."}],"assertions":[],"relations":[]}`

type hierItem struct {
	ID       string
	Evidence struct{ ID, Quote string }
}

func answerHierarchy(_ context.Context, t analysis.Task) (json.RawMessage, error) {
	_, input, _ := strings.Cut(t.Prompt, "Input JSON\n")
	var batch struct {
		Stage     string
		Hierarchy []struct {
			Child     hierItem
			Predicate string
			Parents   []hierItem
		}
		Proposals []analysis.Inference
	}
	if err := json.Unmarshal([]byte(input), &batch); err != nil {
		return nil, err
	}
	if len(batch.Hierarchy) == 0 || len(batch.Hierarchy[0].Parents) != 1 {
		return nil, fmt.Errorf("unexpected group %s", input)
	}
	if batch.Stage == "discovery-review" {
		if len(batch.Proposals) != 1 || batch.Proposals[0].Kind != "hierarchy" {
			return nil, fmt.Errorf("expected a single proposed parent")
		}
		return json.Marshal(map[string]any{"verdicts": []map[string]string{{"id": batch.Proposals[0].ID, "decision": "accept", "reason": "Confirmed within this form."}}})
	}
	h := batch.Hierarchy[0]
	p := h.Parents[0]
	if p.Evidence.Quote == "" || h.Child.Evidence.Quote == "" {
		return nil, fmt.Errorf("missing quotes")
	}
	return json.Marshal(map[string]any{"proposals": []analysis.PremiseRelation{{Subject: h.Child.ID, Target: p.ID, Predicate: h.Predicate, Evidence: []string{h.Child.Evidence.ID, p.Evidence.ID}, Reason: "The field belongs to this form.", Confidence: "high"}}})
}

func TestHierarchySingleDocumentDiscovery(t *testing.T) {
	ctx := t.Context()
	root := sample(t, formText)
	enableGrants(t, root)
	modelRun(t, root, "book", "structure", sections)
	d, err := analysis.Analyze(ctx, root, analysis.Options{ID: "book", Stage: "knowledge", Settings: analysis.Settings{Provider: "test"}}, func(_ context.Context, t analysis.Task) (json.RawMessage, error) {
		if !strings.Contains(t.Prompt, "part_of_form") || !strings.Contains(t.Prompt, "FormSection") {
			return nil, fmt.Errorf("missing containment rules")
		}
		return []byte(formDraft), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = analysis.ReviewChange(ctx, root, proposalID(d), true, nil); err != nil {
		t.Fatal(err)
	}
	plan := func() analysis.DiscoveryResult {
		v, err := genesis.Invoke(ctx, "knowledge.discover", genesis.Input{Root: root, Plan: true}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return v.(analysis.DiscoveryResult)
	}
	start := plan()
	if start.PendingGroups != 1 || start.Hierarchy.Missing != 1 || start.Hierarchy.Checked != 1 || len(start.Hierarchy.Gaps[0].Candidates) != 1 {
		t.Fatal(start)
	}
	before, _ := analysis.KnowledgeView(ctx, root)
	result, err := analysis.Discover(ctx, root, analysis.DiscoveryOptions{}, answerHierarchy)
	if err != nil {
		t.Fatal(err)
	}
	if result.Inferred != 1 || result.Hierarchy.Inferred != 1 || result.Hierarchy.Missing != 0 {
		t.Fatal(result)
	}
	p := result.Report.Proposals[0]
	view, err := analysis.KnowledgeView(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if view.Snapshot == before.Snapshot || len(view.Inferred[p.Subject]) != 1 || len(view.Inferred[p.Target]) != 1 || len(view.Inferred[p.Subject][0].Sources) != 2 || len(view.Rows[p.Subject]) != 1 {
		t.Fatal("missing inferred link or changed the source facts")
	}
	if again := plan(); again.PendingGroups != 0 || again.Hierarchy.Inferred != 1 {
		t.Fatal(again)
	}
	if _, err := analysis.Discover(ctx, root, analysis.DiscoveryOptions{Override: map[string]string{p.ID: "reject"}, Reason: "Needs clarification"}, nil); err != nil {
		t.Fatal(err)
	}
	if after := plan(); after.PendingGroups != 0 || after.Hierarchy.Missing != 1 {
		t.Fatal(after)
	}
}

func TestHierarchyExtendsExistingDiscovery(t *testing.T) {
	ctx := t.Context()
	root := sample(t, volumeOne)
	addText(t, root, "second", volumeTwo)
	if _, err := analysis.Process(ctx, root, analysis.ProcessOptions{}, todhunterModel); err != nil {
		t.Fatal(err)
	}
	prev, err := analysis.Discover(ctx, root, analysis.DiscoveryOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	profile := []byte(`{"schema":"genesis.profile/v1","profiles":{"library":"Works"},"types":{"Work":{"name":"Work","description":"A work","profile":"library","extends":"","relations":["in_collection"],"terms":[],"fields":[]},"Person":{"name":"Person","description":"Author","profile":"library","extends":"","relations":[],"fields":[],"terms":[]}},"aliases":{},"hierarchy":{"Work":{"predicate":"in_collection","parents":["Person"]}}}`)
	if _, err := analysis.ConfigureSchema(ctx, root, nil, profile); err != nil {
		t.Fatal(err)
	}
	plan, err := analysis.Discover(ctx, root, analysis.DiscoveryOptions{Plan: true}, nil)
	if err != nil || plan.Hierarchy.Missing != 2 || plan.PendingGroups != 2 {
		t.Fatal(plan, err)
	}
	result, err := analysis.Discover(ctx, root, analysis.DiscoveryOptions{}, answerHierarchy)
	if err != nil {
		t.Fatal(err)
	}
	if result.Report.Groups != prev.Report.Groups+2 || result.Inferred != prev.Inferred+2 || result.Report.Proposals[0].ID != prev.Report.Proposals[0].ID {
		t.Fatal(result)
	}
	again, err := analysis.Discover(ctx, root, analysis.DiscoveryOptions{}, nil)
	if err != nil || again.Status != "complete" || again.Inferred != result.Inferred {
		t.Fatal(again, err)
	}
}

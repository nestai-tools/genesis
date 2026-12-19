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

func noHierarchyCalls(context.Context, analysis.Task) (json.RawMessage, error) {
	return nil, fmt.Errorf("duplicate hierarchy AI pass in Relation Discovery")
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
	if start.PendingGroups != 0 || start.Hierarchy.Missing != 1 || start.Hierarchy.Checked != 1 || len(start.Hierarchy.Gaps[0].Candidates) != 1 {
		t.Fatal(start)
	}
	result, err := analysis.Discover(ctx, root, analysis.DiscoveryOptions{}, noHierarchyCalls)
	if err != nil || result.Status != "no_candidates" || result.Hierarchy.Missing != 1 {
		t.Fatal(result, err)
	}
	next, err := analysis.StructuralDiscovery(ctx, root, analysis.SynthesisOptions{Plan: true}, nil)
	if err != nil || next.Counts["subjects"] != 1 {
		t.Fatal(next, err)
	}
}

func TestHierarchyPreservesExistingDiscovery(t *testing.T) {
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
	if err != nil || plan.Hierarchy.Missing != 2 || plan.PendingGroups != 0 {
		t.Fatal(plan, err)
	}
	result, err := analysis.Discover(ctx, root, analysis.DiscoveryOptions{}, noHierarchyCalls)
	if err != nil {
		t.Fatal(err)
	}
	if result.Report.Groups != prev.Report.Groups || result.Inferred != prev.Inferred || result.Report.Proposals[0].ID != prev.Report.Proposals[0].ID {
		t.Fatal(result)
	}
	again, err := analysis.Discover(ctx, root, analysis.DiscoveryOptions{}, nil)
	if err != nil || again.Status != "complete" || again.Inferred != result.Inferred {
		t.Fatal(again, err)
	}
}

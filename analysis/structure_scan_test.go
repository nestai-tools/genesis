package analysis_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func structureWithScan(complete bool, quote string) json.RawMessage {
	proposals := proposeField("SpecialistRequirement", "Requirement", "minimum_experience", "duration", "specjalist", quote)
	if quote == "" {
		proposals = []byte(`{"proposals":[]}`)
	}
	return []byte(fmt.Sprintf(`%s,"schema_scan":{"complete":%t,"candidates":%s}}`, sections[:len(sections)-1], complete, strings.TrimSuffix(strings.TrimPrefix(string(proposals), `{"proposals":`), "}")))
}
func TestCombinedStructureScan(t *testing.T) {
	for _, test := range []struct {
		name, quote     string
		complete, local bool
	}{
		{"valid", personnel, true, true}, {"negative", "", true, true}, {"deferred", personnel, false, false}, {"unsupported", "Invented", true, false}, {"malformed", "", true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := sample(t, personnel)
			enableGrants(t, root)
			var calls int
			gen := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
				calls++
				if !strings.Contains(string(task.Schema), `"schema_scan"`) || !strings.Contains(task.Prompt, "GrantApplication") {
					return nil, fmt.Errorf("expected structure and grants in the same request")
				}
				if test.name == "malformed" {
					return []byte(strings.Replace(string(structureWithScan(true, "")), `"candidates":[]`, `"candidates":[{}]`, 1)), nil
				}
				return structureWithScan(test.complete, test.quote), nil
			}
			r, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{NextOnly: true}, gen)
			if err != nil || calls != 1 {
				t.Fatal(err, calls)
			}
			state := schemaState(t, root)
			if test.local {
				if len(r.Completed) != 2 || !r.Completed[1].Local || r.Completed[1].Action != "schema.discover" || state.Scanned["book"] == "" {
					t.Fatal(r.Completed, state.Scanned)
				}
				if test.quote != "" && (len(state.Proposals) != 1 || state.Proposals[0].Proofs[0].Quote != test.quote || len(state.Proposals[0].History) != 0) {
					t.Fatal(state.Proposals)
				}
				if test.quote == "" && len(state.Proposals) > 0 {
					t.Fatal(state.Proposals)
				}
			} else {
				if len(r.Completed) != 1 || r.Next == nil || r.Next.Action != "schema.discover" || r.Next.Local || len(state.Proposals) != 0 {
					t.Fatal(r.Completed, r.Next)
				}
				if _, err := analysis.RunSchema(t.Context(), root, "schema.discover", analysis.WorkflowOptions{}, grantsModel); err != nil {
					t.Fatal(err)
				}
				if len(schemaState(t, root).Proposals) != 1 {
					t.Fatal("missing separate scan")
				}
			}
		})
	}
}
func TestCombinedStructureRespectsSettings(t *testing.T) {
	for _, until := range []string{"structure", ""} {
		root := sample(t, personnel)
		enableGrants(t, root)
		opt := analysis.ProcessOptions{Until: until, NextOnly: until == ""}
		if until == "" {
			opt.Providers = map[string]analysis.StageProvider{"schema.discover": {Settings: analysis.Settings{Provider: "host", Model: "different", Language: "pl"}, Generate: grantsModel}}
		}
		r, err := analysis.Process(t.Context(), root, opt, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
			if strings.Contains(string(task.Schema), "schema_scan") {
				return nil, fmt.Errorf("unexpected scan")
			}
			return workflowModel(ctx, task)
		})
		if err != nil || len(r.Completed) != 1 || len(schemaState(t, root).Scanned) != 0 {
			t.Fatal(err, r.Completed)
		}
	}
}

func TestCombinedSchemaReview(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		t.Run(fmt.Sprintf("fallback=%t", fallback), func(t *testing.T) {
			root := sample(t, personnel)
			enableGrants(t, root)
			var structure, combined, global, late int
			gen := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
				schema := string(task.Schema)
				_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
				switch {
				case strings.Contains(schema, `"schema_scan"`):
					structure++
					return structureWithScan(true, "Specjalista musi mieć 5 lat doświadczenia."), nil
				case strings.Contains(schema, `"global"`):
					combined++
					var in struct {
						Active    analysis.SchemaBundle
						Proposals []analysis.SchemaProposal
					}
					if err := json.Unmarshal([]byte(raw), &in); err != nil || len(in.Proposals) != 1 || len(in.Active.Types) == 0 {
						return nil, fmt.Errorf("missing proposals or active types")
					}
					names := slices.Sorted(maps.Keys(in.Active.Types))
					if !fallback {
						names = append(names, "SpecialistRequirement")
					}
					return json.Marshal(map[string]any{"decisions": []any{map[string]string{"id": in.Proposals[0].ID, "decision": "accept", "target": "", "reason": "Regulamin."}}, "global": map[string]any{"reviewed_types": names, "summary": "OK", "operations": []any{}}})
				case strings.Contains(schema, `"reviewed_types"`):
					global++
				case strings.Contains(schema, `"proposals"`):
					if !strings.Contains(raw, "draft_hints") {
						return nil, fmt.Errorf("unexpected second scan")
					}
					late++
				}
				return grantsModel(ctx, task)
			}
			opt := analysis.ProcessOptions{WorkflowOptions: analysis.WorkflowOptions{Settings: analysis.Settings{Provider: "codex", Model: "fixture"}}, Until: "knowledge"}
			r, err := analysis.Process(t.Context(), root, opt, gen)
			if err != nil {
				t.Fatal(err)
			}
			s := schemaState(t, root)
			if len(s.GlobalReviews) != 1 || len(s.Active.Types["SpecialistRequirement"].Fields) != 1 || structure != 1 || combined != 1 || global != map[bool]int{false: 0, true: 1}[fallback] || late != 0 {
				t.Fatal(r.Completed, structure, combined, global, late)
			}
			opt.Until = ""
			_, err = analysis.Process(t.Context(), root, opt, gen)
			if err != nil || len(schemaState(t, root).GlobalReviews) != 2 || combined != 1 || late != 1 {
				t.Fatal(err, combined, late)
			}
		})
	}
}

func TestCombinedRescanOnlyUncoveredWindow(t *testing.T) {
	root := sample(t, strings.Repeat("Long text. ", 2200))
	enableGrants(t, root)
	var windows int
	var deferred, actual []int
	gen := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var in struct{ Blocks []analysis.InputBlock }
		if err := json.Unmarshal([]byte(raw), &in); err != nil || len(in.Blocks) == 0 {
			return nil, fmt.Errorf("missing blocks")
		}
		if strings.Contains(string(task.Schema), "schema_scan") {
			windows++
			if windows == 2 {
				for _, b := range in.Blocks {
					deferred = append(deferred, b.ID)
				}
			}
			answer := strings.Replace(string(structureWithScan(windows != 2, "")), `"first":1,"last":1`, fmt.Sprintf(`"first":%d,"last":%d`, in.Blocks[0].ID, in.Blocks[len(in.Blocks)-1].ID), 1)
			return []byte(answer), nil
		}
		for _, b := range in.Blocks {
			actual = append(actual, b.ID)
		}
		return []byte(`{"proposals":[]}`), nil
	}
	r, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{NextOnly: true}, gen)
	if err != nil || windows < 2 || r.Next == nil || r.Next.Local || r.Next.Action != "schema.discover" {
		t.Fatal(err, r.Next, windows)
	}
	if _, err := analysis.RunSchema(t.Context(), root, "schema.discover", analysis.WorkflowOptions{}, gen); err != nil || !slices.Equal(deferred, actual) || len(actual) == 0 {
		t.Fatal(err, deferred, actual)
	}
}

func TestCombinedAgentStructureAndProfileChange(t *testing.T) {
	root := sample(t, personnel)
	enableGrants(t, root)
	opt := analysis.ProcessOptions{Until: "knowledge", Parallel: true}
	r, err := analysis.Process(t.Context(), root, opt, nil)
	if err != nil || r.Task == nil || len(r.Task.Parts) != 1 || !strings.Contains(string(r.Task.Schema), "schema_scan") {
		t.Fatal(r.Task, err)
	}
	opt.Ticket = r.Task.Ticket
	opt.Answer = []byte("[" + string(structureWithScan(true, personnel)) + "]")
	r, err = analysis.Process(t.Context(), root, opt, nil)
	if err != nil || r.Next == nil || r.Next.Action != "schema.review" || len(schemaState(t, root).Proposals) != 1 {
		t.Fatal(err, r.Next)
	}
	other := sample(t, personnel)
	enableGrants(t, other)
	opt.Ticket = ""
	opt.Answer = nil
	r, err = analysis.Process(t.Context(), other, opt, nil)
	if err != nil || r.Task == nil {
		t.Fatal(err)
	}
	opt.Ticket = r.Task.Ticket
	opt.Answer = []byte("[" + string(structureWithScan(true, "")) + "]")
	if _, err := analysis.ConfigureSchema(t.Context(), other, []string{"technical"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := analysis.Process(t.Context(), other, opt, nil); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatal(err)
	}
}

package analysis_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

const personnel = "Specjalista musi mieć 5 lat doświadczenia. Limit to 2 projekty."
const grantKnowledge = `{"artifacts":[{"key":"r","type":"SpecialistRequirement","label":"Kwalifikacje specjalisty","aliases":[],"description":"Warunki udziału"}],"mentions":[{"artifact":"r","name":"Specjalista","block":1,"quote":"Specjalista musi mieć 5 lat doświadczenia."}],"assertions":[{"subject":"r","predicate":"minimum_experience","value":"5 years","block":1,"quote":"Specjalista musi mieć 5 lat doświadczenia."},{"subject":"r","predicate":"maximum_concurrent_projects","value":"2","block":1,"quote":"Limit to 2 projekty."}],"relations":[]}`

func proposeField(name, parent, field, kind, term, quote string) json.RawMessage {
	return []byte(fmt.Sprintf(`{"proposals":[{"definition":{"name":%q,"extends":%q,"profile":"grants.personnel","description":"Wymagania","fields":[{"name":%q,"kind":%q,"description":"Parametr","values":[]}],"relations":[],"terms":[%q]},"block":1,"quote":%q,"reason":"Warunek w regulaminie"}]}`, name, parent, field, kind, term, quote))
}
func grantsModel(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
	_, input, _ := strings.Cut(task.Prompt, "Input JSON\n")
	switch {
	case strings.Contains(string(task.Schema), `"reviewed_types"`):
		var in struct{ Active analysis.SchemaBundle }
		if err := json.Unmarshal([]byte(input), &in); err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"reviewed_types": slices.Sorted(maps.Keys(in.Active.Types)), "summary": "Brak zmian.", "operations": []any{}})
	case strings.Contains(string(task.Schema), `"proposals"`):
		if strings.Contains(input, `"draft_hints"`) {
			if !strings.Contains(input, "SpecialistRequirement.maximum_concurrent_projects") {
				return nil, fmt.Errorf("missing draft hint")
			}
			return proposeField("SpecialistRequirement", "Requirement", "maximum_concurrent_projects", "count", "projekt", "Limit to 2 projekty."), nil
		}
		return proposeField("SpecialistRequirement", "Requirement", "minimum_experience", "duration", "specjalist", "Specjalista musi mieć 5 lat doświadczenia."), nil
	case strings.Contains(string(task.Schema), `"decisions"`) && strings.Contains(input, `"proposals"`):
		var in struct{ Proposals []analysis.SchemaProposal }
		if err := json.Unmarshal([]byte(input), &in); err != nil {
			return nil, err
		}
		var ds []map[string]string
		for _, p := range in.Proposals {
			ds = append(ds, map[string]string{"id": p.ID, "decision": "accept", "target": "", "reason": "Reguła potwierdzona w źródle."})
		}
		return json.Marshal(map[string]any{"decisions": ds})
	case strings.Contains(string(task.Schema), `"assertions"`):
		if !strings.Contains(task.Prompt, "minimum_experience") || !strings.Contains(task.Prompt, "grants.personnel") {
			return nil, fmt.Errorf("missing active schema")
		}
		return []byte(grantKnowledge), nil
	}
	return workflowModel(ctx, task)
}
func schemaState(t *testing.T, root string) *analysis.SchemaState {
	t.Helper()
	v, err := analysis.ShowSchema(root)
	if err != nil || v.State == nil {
		t.Fatalf("%v %v", v, err)
	}
	return v.State
}
func enableGrants(t *testing.T, root string) analysis.SchemaResult {
	t.Helper()
	v, err := analysis.ConfigureSchema(t.Context(), root, []string{"grants"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func TestSchemaGrantProcessAndLateField(t *testing.T) {
	ctx := t.Context()
	root := sample(t, personnel)
	first := enableGrants(t, root)
	if first.Version != 1 || enableGrants(t, root).Hash != first.Hash {
		t.Fatal("non-idempotent configuration")
	}
	opt := analysis.ProcessOptions{WorkflowOptions: analysis.WorkflowOptions{Workers: 3}}
	r, err := analysis.Process(ctx, root, opt, grantsModel)
	if err != nil {
		t.Fatal(err)
	}
	if r.State.Pending != 0 || r.State.Counts.Assertions != 2 || r.State.SchemaVersion != 3 {
		t.Fatal(r.State)
	}
	s := schemaState(t, root)
	if len(s.Proposals) != 2 || len(s.Active.Types["SpecialistRequirement"].Fields) != 2 || s.Proposals[1].Base == first.Hash {
		t.Fatal(s.Proposals)
	}
	for _, p := range s.Proposals {
		if len(p.History) != 1 || p.History[0].Actor != "ai" || len(p.Proofs) != 1 || p.Proofs[0].Document != "book" {
			t.Fatal(p)
		}
		read(t, filepath.Join(root, "schemas", "versions", p.Base+".json"))
		read(t, filepath.Join(root, "schemas", "decisions", p.ID+".json"))
	}
	read(t, filepath.Join(root, "schemas", "extensions", "SpecialistRequirement.json"))
	if _, err = analysis.Process(ctx, root, opt, func(context.Context, analysis.Task) (json.RawMessage, error) {
		return nil, fmt.Errorf("unnecessary AI call")
	}); err != nil {
		t.Fatal(err)
	}
	bundle, _ := json.Marshal(s.Active)
	if strings.Contains(string(bundle), "5 lat") || strings.Contains(string(bundle), s.Proposals[0].ID) {
		t.Fatal("export contains private history")
	}
	fresh := sample(t, example)
	imported, err := analysis.ConfigureSchema(ctx, fresh, nil, bundle)
	if err != nil || imported.Hash != s.Hash || imported.Version != 1 {
		t.Fatalf("%v %v", imported, err)
	}
}
func structuredGrants(t *testing.T, multiple bool) string {
	t.Helper()
	root := sample(t, personnel)
	enableGrants(t, root)
	ids := []string{"book"}
	if multiple {
		addText(t, root, "second", personnel)
		ids = append(ids, "second")
	}
	for _, id := range ids {
		if _, err := analysis.Analyze(t.Context(), root, analysis.Options{ID: id, Stage: "structure", Settings: analysis.Settings{Provider: "host"}}, workflowModel); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
func TestSchemaParallelReviewOverrideAndStaleTicket(t *testing.T) {
	ctx := t.Context()
	root := structuredGrants(t, true)
	opt := analysis.WorkflowOptions{Workers: 2}
	res, err := analysis.RunSchema(ctx, root, "schema.discover", opt, grantsModel)
	if err != nil || res.Pending != 1 || res.Version != 1 {
		t.Fatalf("%v %v", res, err)
	}
	s := schemaState(t, root)
	p := s.Proposals[0]
	if len(p.Proofs) != 2 || p.Proofs[0].Document == p.Proofs[1].Document || s.Active.Types[p.Definition.Name].Name != "" {
		t.Fatal(p)
	}
	pending, err := analysis.RunSchema(ctx, root, "schema.review", opt, nil)
	if err != nil || pending.Task == nil {
		t.Fatal(err)
	}
	opt.Answer, err = grantsModel(ctx, *pending.Task)
	if err != nil {
		t.Fatal(err)
	}
	opt.Ticket = pending.Task.Ticket
	if _, err = analysis.CorrectSchema(ctx, root, p.ID, "reject", "ręczna korekta"); err != nil {
		t.Fatal(err)
	}
	if _, err = analysis.ConfigureSchema(ctx, root, []string{"legal"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = analysis.RunSchema(ctx, root, "schema.discover", opt, nil); err == nil {
		t.Fatal("accepted stale ticket")
	}
	if _, err = analysis.CorrectSchema(ctx, root, p.ID, "accept", "sprawdzono ponownie"); err != nil {
		t.Fatal(err)
	}
	s = schemaState(t, root)
	if len(s.Proposals[0].History) != 2 || s.Active.Types[p.Definition.Name].Name == "" {
		t.Fatal(s.Proposals)
	}
	if _, err = analysis.CorrectSchema(ctx, root, p.ID, "reject", "wycofanie"); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(root, "schemas", "extensions", p.Definition.Name+".json")); !os.IsNotExist(err) {
		t.Fatal("extension survived rollback", err)
	}
	read(t, filepath.Join(root, "schemas", "versions", s.Hash+".json"))
}
func TestSchemaBadQuoteAndChangingSnapshot(t *testing.T) {
	root := structuredGrants(t, false)
	ctx := t.Context()
	opt := analysis.WorkflowOptions{}
	pending, err := analysis.RunSchema(ctx, root, "schema.discover", opt, nil)
	if err != nil || pending.Task == nil {
		t.Fatal(err)
	}
	opt.Ticket = pending.Task.Ticket
	opt.Answer = proposeField("SpecialistRequirement", "Requirement", "minimum_experience", "duration", "specjalist", "Niewystępujący cytat")
	if _, err = analysis.RunSchema(ctx, root, "schema.discover", opt, nil); err == nil {
		t.Fatal("accepted fabricated quote")
	}
	if _, err = analysis.RunSchema(ctx, root, "schema.discover", analysis.WorkflowOptions{}, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if _, err := analysis.ConfigureSchema(ctx, root, []string{"legal"}, nil); err != nil {
			return nil, err
		}
		return grantsModel(ctx, task)
	}); err == nil || !strings.Contains(err.Error(), "changed during analysis") {
		t.Fatalf("expected snapshot change, got %v", err)
	}
	s := schemaState(t, root)
	if len(s.Proposals) != 0 || len(s.Scanned) != 0 {
		t.Fatal("published partial or stale scan")
	}
}
func TestSchemaEnrichApprovedDocument(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	opt := analysis.ProcessOptions{}
	before, err := analysis.Process(ctx, root, opt, workflowModel)
	if err != nil {
		t.Fatal(err)
	}
	enableGrants(t, root)
	var calls atomic.Int32
	model := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		_, input, _ := strings.Cut(task.Prompt, "Input JSON\n")
		switch {
		case strings.Contains(string(task.Schema), `"proposals"`):
			return proposeField("Person", "", "companion", "text", "Alicja", "Alicja spotkała Kota."), nil
		case strings.Contains(string(task.Schema), `"assertions"`):
			calls.Add(1)
			var in struct{ Known []struct{ ID, Label string } }
			if err := json.Unmarshal([]byte(input), &in); err != nil {
				return nil, err
			}
			for _, a := range in.Known {
				if a.Label == "Alicja" {
					return []byte(fmt.Sprintf(`{"artifacts":[],"mentions":[],"assertions":[{"subject":%q,"predicate":"companion","value":"Kot","block":1,"quote":"Alicja spotkała Kota."}],"relations":[]}`, a.ID)), nil
				}
			}
			return nil, fmt.Errorf("missing known artifact")
		}
		return grantsModel(ctx, task)
	}
	for _, stage := range []string{"schema.discover", "schema.review", "schema.enrich"} {
		if _, err = analysis.RunSchema(ctx, root, stage, opt.WorkflowOptions, model); err != nil {
			t.Fatal(stage, err)
		}
	}
	if calls.Load() != 1 || len(schemaState(t, root).Backfill) != 0 {
		t.Fatal("expected selective enrichment")
	}
	after, err := analysis.Process(ctx, root, opt, workflowModel)
	if err != nil {
		t.Fatal(err)
	}
	if after.State.Counts.Artifacts != before.State.Counts.Artifacts || after.State.Counts.Assertions != before.State.Counts.Assertions+1 || after.State.Pending != 0 {
		t.Fatalf("%+v", after.State)
	}
}

func TestSchemaPreservesUserFilesAndVerifiesArchive(t *testing.T) {
	root := sample(t, example)
	first := enableGrants(t, root)
	page := filepath.Join(root, "schemas", "index.md")
	if err := os.WriteFile(page, []byte("moja notatka"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := analysis.ConfigureSchema(t.Context(), root, []string{"technical"}, nil); err == nil {
		t.Fatal("replaced user-edited file")
	}
	if string(read(t, page)) != "moja notatka" || schemaState(t, root).Hash != first.Hash {
		t.Fatal("partial transaction")
	}
	path := filepath.Join(root, "schemas", "versions", first.Hash+".json")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := analysis.ShowSchema(root); err == nil {
		t.Fatal("accepted corrupt version")
	}
}
func TestSchemaInvalidatesPreparedKnowledge(t *testing.T) {
	root := structuredGrants(t, false)
	ctx := t.Context()
	o := analysis.Options{ID: "book", Stage: "knowledge"}
	task, err := analysis.Analyze(ctx, root, o, nil)
	if err != nil || task.Task == nil {
		t.Fatal(err)
	}
	if _, err = analysis.ConfigureSchema(ctx, root, []string{"legal"}, nil); err != nil {
		t.Fatal(err)
	}
	o.Answer = []byte(grantKnowledge)
	o.Ticket = task.Task.Ticket
	if _, err = analysis.Analyze(ctx, root, o, nil); err == nil {
		t.Fatal("replayed knowledge for a previous profile")
	}
}

func TestSchemaImportAdditiveFieldsOnly(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	first := enableGrants(t, root)
	bundle := schemaState(t, root).Active
	req := bundle.Types["Requirement"]
	field := analysis.SchemaField{Name: "headcount", Kind: "count", Description: "Osoby", Values: []string{}}
	req.Fields = append(req.Fields, field)
	bundle.Types[req.Name] = req
	raw, _ := json.Marshal(bundle)
	extended, err := analysis.ConfigureSchema(ctx, root, nil, raw)
	if err != nil || extended.Version != 2 || extended.Hash == first.Hash {
		t.Fatal(extended, err)
	}
	if got := enableGrants(t, root); got.Hash != extended.Hash {
		t.Fatal("base selection dropped extension")
	}
	req.Fields[len(req.Fields)-1].Kind = "text"
	raw, _ = json.Marshal(bundle)
	if _, err = analysis.ConfigureSchema(ctx, root, nil, raw); err == nil {
		t.Fatal("overrode validated count")
	}
	if schemaState(t, root).Hash != extended.Hash {
		t.Fatal("incompatible import changed active state")
	}
}

func TestSchemaGlobalAgentResume(t *testing.T) {
	ctx := t.Context()
	root := structuredGrants(t, false)
	initial, err := analysis.RunSchema(ctx, root, "schema.discover", analysis.WorkflowOptions{}, grantsModel)
	if err != nil || initial.Pending != 1 {
		t.Fatal(initial, err)
	}
	review := func(opt analysis.WorkflowOptions) (analysis.SchemaResult, error) {
		return analysis.RunSchema(ctx, root, "schema.review", opt, nil)
	}
	local, err := review(analysis.WorkflowOptions{})
	if err != nil || local.Task == nil {
		t.Fatal(local, err)
	}
	decision, err := grantsModel(ctx, *local.Task)
	if err != nil {
		t.Fatal(err)
	}
	global, err := review(analysis.WorkflowOptions{Ticket: local.Task.Ticket, Answer: decision})
	if err != nil || global.Task == nil || !strings.Contains(global.Task.Prompt, "schema-global-review") || strings.Contains(global.Task.Prompt, personnel) {
		t.Fatal(global, err)
	}
	if _, err = review(analysis.WorkflowOptions{Ticket: global.Task.Ticket, Answer: []byte(`{"reviewed_types":[],"summary":"Incomplete","operations":[]}`)}); err == nil {
		t.Fatal("missing types accepted")
	}
	if current := schemaState(t, root); current.Hash != initial.Hash || len(current.Proposals[0].History) != 0 || len(current.GlobalReviews) != 0 {
		t.Fatal("published partial review")
	}
	resumed, err := review(analysis.WorkflowOptions{})
	if err != nil || resumed.Task == nil || resumed.Task.Ticket != global.Task.Ticket {
		t.Fatal("lost cache", resumed, err)
	}
	answer, err := grantsModel(ctx, *resumed.Task)
	if err != nil {
		t.Fatal(err)
	}
	done, err := review(analysis.WorkflowOptions{Ticket: global.Task.Ticket, Answer: answer})
	if err != nil || done.Status != "complete" || done.Version != initial.Version+1 || done.GlobalReviews != 1 || done.Pending != 0 {
		t.Fatal(done, err)
	}
	if _, err = review(analysis.WorkflowOptions{Ticket: global.Task.Ticket, Answer: answer}); err == nil {
		t.Fatal("replayed consumed global ticket")
	}
}

func TestSchemaGlobalRejectsStalePublication(t *testing.T) {
	ctx := t.Context()
	root := structuredGrants(t, false)
	if _, err := analysis.RunSchema(ctx, root, "schema.discover", analysis.WorkflowOptions{}, grantsModel); err != nil {
		t.Fatal(err)
	}
	id := schemaState(t, root).Proposals[0].ID
	_, err := analysis.RunSchema(ctx, root, "schema.review", analysis.WorkflowOptions{}, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(string(task.Schema), "reviewed_types") {
			if _, err := analysis.CorrectSchema(ctx, root, id, "reject", "Manual choice"); err != nil {
				return nil, err
			}
		}
		return grantsModel(ctx, task)
	})
	if err == nil || !strings.Contains(err.Error(), "changed during analysis") {
		t.Fatal(err)
	}
	s := schemaState(t, root)
	if len(s.GlobalReviews) != 0 || len(s.Proposals[0].History) != 1 || s.Proposals[0].History[0].Actor != "manual" {
		t.Fatal("stale review overwrote manual decision")
	}
}

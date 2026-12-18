package analysis_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/evolution"
	"github.com/nestai-tools/genesis/projection"
)

func refineFixture(t *testing.T) (string, analysis.Refinement) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("APPDATA", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GENESIS_INDEX_ENV", filepath.Join(home, "missing"))
	root := sample(t, example)
	modelRun(t, root, "book", "structure", sections)
	k := modelRun(t, root, "book", "knowledge", knowledge)
	if _, err := analysis.ReviewChange(t.Context(), root, proposalID(k), true, nil); err != nil {
		t.Fatal(err)
	}
	v, err := analysis.KnowledgeView(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	return root, analysis.Refinement{Kind: "navigation", Subject: v.Entities[0].ID, Value: "Łąka", Reason: "Location in text.", Sources: []analysis.RefinementSource{{Document: "book", Block: 1, Quote: "Łąka."}}}
}

func refineOK(t *testing.T, root, action string, opt analysis.RefineOptions, model analysis.Generate) analysis.RefineResult {
	t.Helper()
	r, err := analysis.Refine(t.Context(), root, action, opt, model)
	if err != nil {
		t.Fatal(action, err)
	}
	return r
}

func TestRefinePublishAndWithdrawal(t *testing.T) {
	root, c := refineFixture(t)
	ctx := t.Context()
	first := validationGit(t, root, "rev-parse", "HEAD")
	v, err := analysis.KnowledgeView(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	opt := analysis.RefineOptions{Proposal: &c}
	correct := c.Sources[0].Quote
	c.Sources[0].Quote = "Łąka. Invented"
	if _, err := analysis.Refine(ctx, root, "propose", opt, nil); err == nil {
		t.Fatal("unsupported quote")
	}
	c.Sources[0].Quote = correct
	p := refineOK(t, root, "propose", opt, nil).Proposals[0]
	if p.Evidence[0].Start != 0 || p.Evidence[0].End != len(correct) {
		t.Fatal(p)
	}
	if r := refineOK(t, root, "propose", opt, nil); r.Status != "unchanged" {
		t.Fatal(r)
	}
	if validationGit(t, root, "rev-parse", "HEAD") != first {
		t.Fatal("proposal changed HEAD")
	}
	decision := analysis.RefineOptions{ID: p.ID, Reason: "Verified against current page."}
	if r := refineOK(t, root, "accept", decision, nil); r.Published != 1 {
		t.Fatal(r)
	}
	after := validationGit(t, root, "rev-parse", "HEAD")
	if after == first {
		t.Fatal("publication missing")
	}
	readView := func() *analysis.View {
		t.Helper()
		v, err := analysis.KnowledgeView(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	next := readView()
	if next.Snapshot == v.Snapshot || !strings.Contains(next.ByID[c.Subject].Description, "Łąka") || len(next.Rows[c.Subject]) != len(v.Rows[c.Subject])+1 {
		t.Fatal("missing published annotation")
	}
	if !strings.Contains(string(read(t, filepath.Join(root, "projections", "context", c.Subject+".md"))), "Łąka") {
		t.Fatal("no Markdown")
	}
	if !strings.Contains(string(read(t, filepath.Join(root, "knowledge", "index.md"))), "refinements/index.md") {
		t.Fatal("no link")
	}
	if _, err := analysis.Refine(ctx, root, "accept", decision, nil); err == nil {
		t.Fatal("double approval")
	}
	if _, err := analysis.ValidateProjections(ctx, root, analysis.ValidateOptions{Commits: []string{first, after}, Queries: []string{"Łąka"}}); err != nil {
		t.Fatal(err)
	}
	// Model a lost local queue immediately after the Git commit.
	if err = os.Remove(filepath.Join(root, ".genesis", "refinements.json")); err != nil {
		t.Fatal(err)
	}
	if r := refineOK(t, root, "list", decision, nil); len(r.Proposals) != 1 {
		t.Fatal(r)
	}
	refineOK(t, root, "withdraw", decision, nil)
	if got := readView().Snapshot; got != v.Snapshot {
		t.Fatal("withdraw did not restore original view", got)
	}
	if r := refineOK(t, root, "propose", opt, nil); r.Status != "unchanged" {
		t.Fatal("cycle", r)
	}
}

func refineAnswers(t *testing.T, root string, enabled bool) analysis.AskResult {
	t.Helper()
	n := 0
	result, err := analysis.Ask(t.Context(), root, analysis.AskOptions{Query: "PRIVATE QUERY", Refine: enabled}, func(context.Context, analysis.Task) (json.RawMessage, error) {
		n++
		if n == 1 {
			return []byte(`{"queries":["Kota","Alicja"]}`), nil
		}
		return []byte(`{"status":"answered","claims":[{"text":"PRIVATE ANSWER","citations":[{"source":1,"quote":"spotkała Kota."}]}]}`), nil
	})
	if err != nil || result.Status != "answered" {
		t.Fatal(result, err)
	}
	return result
}

func reviewReplyFor(t *testing.T, task analysis.Task, verdict string) json.RawMessage {
	t.Helper()
	_, data, ok := strings.Cut(task.Prompt, "\nInput JSON\n")
	var req struct {
		ID      string `json:"request_id"`
		Payload struct {
			Evidence []analysis.Citation `json:"evidence"`
		} `json:"payload"`
	}
	if !ok || json.Unmarshal([]byte(data), &req) != nil || len(req.Payload.Evidence) == 0 {
		t.Fatal(task.Prompt)
	}
	var refs []string
	for _, c := range req.Payload.Evidence {
		refs = append(refs, c.ID)
	}
	raw, err := json.Marshal(evolution.Decision{ID: req.ID, Verdict: verdict, Reason: "Checked public passage.", Evidence: refs})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func setupRatings(t *testing.T) {
	t.Helper()
	_, file, err := analysis.RefinementRegistry()
	if err != nil {
		t.Fatal(err)
	}
	rating := evolution.Rating{Provider: "test", Model: "reviewer", Revision: "pinned", Profile: "navigation", Benchmark: "fixture", Version: "1", Source: "local fixture", Retrieved: time.Now().UTC(), SHA: strings.Repeat("a", 64), Score: 95, Uncertainty: 1, ApprovedBy: "test"}
	snapshot := []byte("fixture v1, reviewer = 95")
	rating.SHA = projection.Hash(snapshot)
	dir := filepath.Join(filepath.Dir(file), "benchmarks")
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, rating.SHA), snapshot, 0600); err != nil {
		t.Fatal(err)
	}
	reg := evolution.Registry{Schema: evolution.Policy, Revision: "1", Minimum: 90, Margin: 2, Models: []evolution.Rating{rating}}
	raw, err := json.Marshal(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestRefineBoundedQueue(t *testing.T) {
	root, c := refineFixture(t)
	if refineAnswers(t, root, false).RefinementLeads != 0 || refineAnswers(t, root, true).RefinementLeads != 1 || refineAnswers(t, root, true).RefinementLeads != 0 {
		t.Fatal("opt-in dedup")
	}
	raw := read(t, filepath.Join(root, ".genesis", "refinements.json"))
	if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), "Kota") {
		t.Fatal("sensitive content in leads")
	}
	discovery := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(task.Prompt, "PRIVATE") {
			t.Fatal("leaked private data")
		}
		return json.Marshal(map[string]any{"proposals": []analysis.Refinement{c}})
	}
	review := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		return reviewReplyFor(t, task, "accept"), nil
	}
	opt := analysis.RefineOptions{Mode: "auto-apply", Limit: 2, Budget: 1, Settings: analysis.Settings{Provider: "test", Model: "discoverer"}, Reviewer: analysis.StageProvider{Settings: analysis.Settings{Provider: "test", Model: "reviewer"}, Generate: review}}
	if r := refineOK(t, root, "run", opt, discovery); r.Calls != 0 || r.Stop != "budget" {
		t.Fatal(r)
	}
	opt.Budget = 8000
	r := refineOK(t, root, "run", opt, discovery)
	if r.Calls != 2 || r.Published != 0 || len(r.Proposals) != 1 || r.Proposals[0].History[2].Status != "deferred" {
		t.Fatal(r)
	}
	setupRatings(t)
	id := r.Proposals[0].ID
	refineOK(t, root, "reopen", analysis.RefineOptions{ID: id, Reason: "verified policy"}, nil)
	if r = refineOK(t, root, "run", opt, discovery); r.Calls != 1 || r.Published != 1 {
		t.Fatal(r)
	}
	if refineAnswers(t, root, true).RefinementLeads != 0 {
		t.Fatal("repeat discovery")
	}
	if r = refineOK(t, root, "run", opt, discovery); r.Calls != 0 || r.Stop != "no_work" {
		t.Fatal(r)
	}
}

func TestRefineAgentAndLateReview(t *testing.T) {
	root, c := refineFixture(t)
	opt := analysis.RefineOptions{Document: "book", Block: 1}
	r := refineOK(t, root, "discover", opt, nil)
	opt.Ticket = r.Task.Ticket
	opt.Answer, _ = json.Marshal(map[string]any{"proposals": []analysis.Refinement{c}})
	p := refineOK(t, root, "discover", opt, nil).Proposals[0]
	opt = analysis.RefineOptions{ID: p.ID}
	task := refineOK(t, root, "review", opt, nil).Task
	opt.Answer = reviewReplyFor(t, *task, "ambiguous")
	opt.Ticket = task.Ticket
	if r := refineOK(t, root, "review", opt, nil); r.Status != "ambiguous" {
		t.Fatal(r)
	}
	if _, err := analysis.Refine(t.Context(), root, "review", opt, nil); err == nil {
		t.Fatal("replay")
	}
	_, err := analysis.Refine(t.Context(), root, "review", analysis.RefineOptions{ID: p.ID}, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		refineOK(t, root, "reject", analysis.RefineOptions{ID: p.ID, Reason: "independent decision"}, nil)
		return reviewReplyFor(t, task, "accept"), nil
	})
	if err == nil {
		t.Fatal("stale decision accepted")
	}
	if r := refineOK(t, root, "propose", analysis.RefineOptions{Proposal: &c}, nil); r.Status != "unchanged" {
		t.Fatal(r)
	}
	if _, err := analysis.Refine(t.Context(), root, "accept", analysis.RefineOptions{ID: p.ID, Reason: "do not override rejection"}, nil); err == nil {
		t.Fatal("rejection bypass")
	}
}

func TestInstanceRefinementPrivacy(t *testing.T) {
	root, c := refineFixture(t)
	if _, err := analysis.BuildNamedProjection(t.Context(), root, projection.Options{Target: "knowledge"}, "none", analysis.Settings{}, nil); err != nil {
		t.Fatal(err)
	}
	invoke := func(action, raw string) any {
		t.Helper()
		var in genesis.Input
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			t.Fatal(err)
		}
		in.Root = root
		r, err := genesis.Invoke(t.Context(), action, in, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	invoke("instance.create", `{"id":"private-id","name":"knowledge","definition":{"schema":"genesis.instance/v1","fields":{"name":{"type":"string","label":"PRIVATE LABEL","sources":["catalog.json#`+c.Subject+`"]}}}}`)
	invoke("instance.update", `{"id":"private-id","revision":1,"values":{"name":"PRIVATE ANSWER"}}`)
	r := invoke("refine.discover", `{"instance_id":"private-id","path":"name"}`).(analysis.RefineResult)
	if r.Task == nil || strings.Contains(strings.ToLower(r.Task.Prompt), "private") {
		t.Fatal(r)
	}
}

func TestRefineReviewThenAutomaticPolicy(t *testing.T) {
	root, c := refineFixture(t)
	setupRatings(t)
	propose := func() { t.Helper(); refineOK(t, root, "propose", analysis.RefineOptions{Proposal: &c}, nil) }
	propose()
	model := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		return reviewReplyFor(t, task, "accept"), nil
	}
	runner := analysis.RefineOptions{Mode: "auto-review", Limit: 1, Reviewer: analysis.StageProvider{Settings: analysis.Settings{Provider: "test", Model: "reviewer"}, Generate: model}}
	run := func() analysis.RefineResult { t.Helper(); return refineOK(t, root, "run", runner, model) }
	if r := run(); r.Published != 0 || r.Proposals[0].History[1].Status != "reviewed" {
		t.Fatal(r)
	}
	runner.Mode = "auto-apply"
	if r := run(); r.Published != 1 {
		t.Fatal(r)
	}
	c.Value = "Łąka."
	propose()
	r := run()
	if r.Published != 0 || r.Proposals[0].History[2].Reason != "quality_watermark" {
		t.Fatal(r)
	}
	c.Kind = "summary"
	c.Value = "Wydarzenie na łące"
	propose()
	r = run()
	if r.Published != 0 || r.Proposals[0].History[2].Reason != "manual_only" {
		t.Fatal(r)
	}
	reg, file, err := analysis.RefinementRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(filepath.Dir(file), "benchmarks", reg.Models[0].SHA), []byte("different"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err = analysis.RefinementRegistry(); err == nil {
		t.Fatal("unverified benchmark accepted")
	}
}

func TestRefineAutonomousAndStaleEdition(t *testing.T) {
	root, c := refineFixture(t)
	empty := func(context.Context, analysis.Task) (json.RawMessage, error) { return []byte(`{"proposals":[]}`), nil }
	opt := analysis.RefineOptions{Mode: "autonomous", Reviewer: analysis.StageProvider{Generate: empty}}
	if r := refineOK(t, root, "run", opt, empty); r.Calls != 1 || r.Scanned != 1 || r.Stop != "no_work" {
		t.Fatal(r)
	}
	if r := refineOK(t, root, "run", opt, empty); r.Calls != 0 {
		t.Fatal("repeated scan", r)
	}
	submit := func() string {
		return refineOK(t, root, "propose", analysis.RefineOptions{Proposal: &c}, nil).Proposals[0].ID
	}
	id := submit()
	refineOK(t, root, "accept", analysis.RefineOptions{ID: id, Reason: "selected"}, nil)
	c.Kind = "summary"
	pending := submit()
	source := filepath.Join(t.TempDir(), "book.txt")
	if err := os.WriteFile(source, []byte("Different edition."), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := genesis.Add(root, source, "book", nil); err != nil {
		t.Fatal(err)
	}
	v, err := analysis.KnowledgeView(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(v.ByID[c.Subject].Description, "Łąka") {
		t.Fatal("obsolete annotation visible")
	}
	if _, err = analysis.Refine(t.Context(), root, "accept", analysis.RefineOptions{ID: pending, Reason: "check stale"}, nil); err == nil {
		t.Fatal("stale acceptance")
	}
}

func TestRefineResearchAndAdvisory(t *testing.T) {
	root, c := refineFixture(t)
	replies := []string{researchPlan, researchAnswer, researchReview}
	r, err := analysis.Research(t.Context(), root, analysis.ResearchOptions{Refine: true, Query: "PRIVATE", Rounds: 1}, func(context.Context, analysis.Task) (json.RawMessage, error) {
		raw := replies[0]
		replies = replies[1:]
		return []byte(raw), nil
	})
	if err != nil || !r.Verified || r.RefinementLeads != 1 || r.Status != "partial" {
		t.Fatal(r, err)
	}
	c.Kind = "contradiction"
	if _, err = analysis.Refine(t.Context(), root, "propose", analysis.RefineOptions{Proposal: &c}, nil); err == nil {
		t.Fatal("single-source conflict")
	}
	c.Sources = append(c.Sources, analysis.RefinementSource{Document: "book", Block: 1, Quote: "Kota"})
	p := refineOK(t, root, "propose", analysis.RefineOptions{Proposal: &c}, nil).Proposals[0]
	if _, err = analysis.Refine(t.Context(), root, "accept", analysis.RefineOptions{ID: p.ID, Reason: "advisory"}, nil); err == nil {
		t.Fatal("advisory changed the published graph")
	}
}

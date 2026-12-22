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
	"github.com/nestai-tools/genesis/projection"
)

const sampleRecipe = `{"schema":"genesis.projection/v1","id":"people","version":"1.0.0","description":"Names","auto":true,"outputs":[{"source":"entities","path":"names.json","types":["Person"],"fields":["id","label"],"required":["id"],"unique_by":"id"}]}`
const designAnswer = `{"description":"Names","rationale":"Select characters.","depends_on":[],"outputs":[{"source":"entities","path":"names.json","markdown":"names.md","types":["Person"],"fields":["id","label"],"required":["id"],"unique_by":"id","min_rows":1,"enrich":[],"instructions":""}]}`

func TestProjectionDesignerReviewAndMigration(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := releaseFixture(t)
	ctx := t.Context()
	in := genesis.Input{Root: root, Name: "people", Prompt: "Who?", Auto: true}
	action := func(stage string, in genesis.Input, generate analysis.Generate) analysis.ProjectionAdvice {
		t.Helper()
		got, err := genesis.Invoke(ctx, "project."+stage, in, generate)
		if err != nil {
			t.Fatal(stage, err)
		}
		return got.(analysis.ProjectionAdvice)
	}
	start := action("design", in, nil)
	if start.Task == nil || !strings.Contains(start.Task.Prompt, "Alicja") || !json.Valid(start.Task.Schema) {
		t.Fatal(start)
	}
	in.Ticket = start.Task.Ticket
	in.Answer = []byte(designAnswer)
	in.Apply = true
	bad := in
	bad.Prompt = "Unrelated task"
	if _, err := genesis.Invoke(ctx, "project.design", bad, nil); err == nil {
		t.Fatal("stale answer")
	}
	d := action("design", in, nil)
	if d.Status != "installed" || d.Proposal.Root().Version != "1.0.0" {
		t.Fatal(d)
	}
	arg := genesis.Input{Root: root, Name: "people"}
	build := func() projection.Report {
		res, err := genesis.Invoke(ctx, "project.build", arg, nil)
		if err != nil {
			t.Fatal(err)
		}
		return res.(projection.Report)
	}
	live := build()
	review := action("review", arg, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		if !strings.Contains(task.Prompt, "Alicja") || !strings.Contains(task.Prompt, "evidence_sample") {
			return nil, fmt.Errorf("missing rows or sources")
		}
		return []byte(`{"summary":"Check fields","findings":[{"row":0,"severity":"warning","issue":"No source link","suggestion":"Include card"}]}`), nil
	})
	if review.Review.Findings != 1 || review.Review.Generation != live.Published.Generation || review.Review.Parts[0].Count != 1 {
		t.Fatal(review)
	}
	arg.Version = "1.1.0"
	improved := action("enhance", arg, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		if !strings.Contains(task.Prompt, "Include card") {
			return nil, fmt.Errorf("missing review")
		}
		return []byte(strings.Replace(designAnswer, `"id","label"`, `"id","label","card"`, 1)), nil
	})
	if improved.Proposal.Root().Extends != "people@1.0.0" || improved.Status != "proposed" || len(improved.Proposal.Definitions) != 2 {
		t.Fatal(improved)
	}
	if build().Status != "current" {
		t.Fatal("enhance changed live data")
	}
	bundle := read(t, filepath.Join(root, improved.Path))
	if _, err := analysis.ImportProjection(root, bundle, analysis.InstallOptions{}); err == nil {
		t.Fatal("implicit replacement")
	}
	if _, err := analysis.ImportProjection(root, bundle, analysis.InstallOptions{Migrate: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := genesis.Invoke(ctx, "project.review", arg, nil); err == nil {
		t.Fatal("stale release reviewed")
	}
	if build().Published.Generation == live.Published.Generation {
		t.Fatal("missing migration")
	}
	current, err := projection.OpenRelease(root, "people")
	if err != nil || !strings.Contains(current.Files["names.json"], "card") {
		t.Fatal(err, current)
	}
	arg.Version = "1.2.0"
	if _, err := genesis.Invoke(ctx, "project.enhance", arg, nil); err == nil {
		t.Fatal("reused old review")
	}
}

func TestAutomaticRecipeProcessingAndGrants(t *testing.T) {
	root := sample(t, example)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ctx := t.Context()
	if _, err := analysis.ImportProjection(root, []byte(sampleRecipe), analysis.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	semantic := strings.Replace(strings.Replace(sampleRecipe, `"people"`, `"notes"`, 1), `"unique_by":"id"`, `"unique_by":"id","enrich":["note"],"instructions":"summarize"`, 1)
	if _, err := analysis.ImportProjection(root, []byte(semantic), analysis.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := analysis.BuildNamedProjection(ctx, root, projection.Options{Target: "notes"}, "", analysis.Settings{}, nil); err == nil {
		t.Fatal("implicit AI")
	}
	result, err := analysis.Process(ctx, root, analysis.ProcessOptions{}, workflowModel)
	if err != nil || result.State.Pending != 0 || len(result.Completed) == 0 || result.Completed[len(result.Completed)-1].Action != "project.build" {
		t.Fatal(err, result.Completed)
	}
	live, err := projection.OpenRelease(root, "people")
	if err != nil || !strings.Contains(live.Files["names.json"], "Alicja") {
		t.Fatal(live, err)
	}
	if _, err := projection.OpenRelease(root, "notes"); err == nil {
		t.Fatal("sent semantic task without permission")
	}
	if _, err := analysis.UseProjection(root, "notes", analysis.InstallOptions{AllowAI: true}); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if _, err := genesis.Init(other, "other"); err != nil {
		t.Fatal(err)
	}
	bundle, err := analysis.ExportProjection(root, "notes")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(bundle)
	if _, err := analysis.ImportProjection(other, raw, analysis.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	entries, err := analysis.ProjectionRegistry(other)
	if err != nil || len(entries) != 1 || entries[0].AutoAI {
		t.Fatal("permission transferred with recipe", entries, err)
	}
	if _, err := analysis.UseProjection(root, "notes", analysis.InstallOptions{DisableAI: true}); err != nil {
		t.Fatal(err)
	}
	pending, err := analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil || pending.Pending != 0 {
		t.Fatal("revocation failed", pending.Steps, err)
	}
	if _, err := analysis.UseProjection(root, "notes", analysis.InstallOptions{AllowAI: true}); err != nil {
		t.Fatal(err)
	}
	plan, err := analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil || plan.Pending != 1 || plan.Next.ID != "notes" {
		t.Fatal(err, plan.Steps)
	}
	r, err := analysis.Process(ctx, root, analysis.ProcessOptions{}, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		if !strings.Contains(task.Prompt, "Alicja") {
			return nil, fmt.Errorf("wrong input")
		}
		return []byte(`{"items":[{"row":0,"note":"example"}]}`), nil
	})
	if err != nil || r.State.Pending != 0 {
		t.Fatal(err, r.Completed)
	}
	newer := strings.Replace(semantic, "1.0.0", "1.1.0", 1)
	if _, err := analysis.ImportProjection(root, []byte(newer), analysis.InstallOptions{Migrate: true}); err != nil {
		t.Fatal(err)
	}
	p, err := analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range p.Steps {
		if s.ID == "notes" {
			t.Fatal("AI grant survived a version change")
		}
	}
}
func TestStandaloneApprovalRefresh(t *testing.T) {
	root := sample(t, example)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := analysis.ImportProjection(root, []byte(sampleRecipe), analysis.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	modelRun(t, root, "book", "structure", sections)
	proposal := modelRun(t, root, "book", "knowledge", knowledge)
	if _, err := genesis.Invoke(t.Context(), "knowledge.accept", genesis.Input{Root: root, Change: proposalID(proposal)}, nil); err != nil {
		t.Fatal(err)
	}
	live, err := projection.OpenRelease(root, "people")
	if err != nil || !strings.Contains(live.Files["names.json"], "Alicja") {
		t.Fatal(err, live)
	}
	dir := filepath.Join(root, "projections", "definitions", "evil")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "genesis.init.json"), filepath.Join(dir, "projection.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := analysis.ProjectionRegistry(root); err == nil {
		t.Fatal("followed symlink")
	}
}

func TestRecipeRebuildAfterRevision(t *testing.T) {
	root := sample(t, example)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	raw := []byte(`{"schema":"genesis.projection/v1","id":"claims","version":"1.0.0","description":"Accepted claims","auto":true,"outputs":[{"source":"assertions","path":"claims.json","fields":["id","predicate","value","source"],"min_rows":1}]}`)
	if _, err := analysis.ImportProjection(root, raw, analysis.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	run := func() projection.Published {
		t.Helper()
		r, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{}, workflowModel)
		if err != nil || r.Status != "complete" || r.State.Pending != 0 {
			t.Fatal(err, r.Completed)
		}
		p, err := projection.OpenRelease(root, "claims")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	first := run()
	addText(t, root, "book", "Łąka. Alicja nie spotkała Kota.")
	until, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{Until: "structure"}, workflowModel)
	if err != nil || until.Status != "complete" {
		t.Fatal(err, until.Completed)
	}
	still, err := projection.OpenRelease(root, "claims")
	if err != nil || still.Generation != first.Generation {
		t.Fatal("unreviewed data entered projection", err)
	}
	next := run()
	if next.Generation == first.Generation || !strings.Contains(next.Files["claims.json"], "nie spotkała") || next.Files["claims.json"] == first.Files["claims.json"] {
		t.Fatal("missing updated claim", next)
	}
	if run().Generation != next.Generation {
		t.Fatal("unstable automatic publication")
	}
}

func TestScopedProjectionInputsAndProgress(t *testing.T) {
	root := releaseFixture(t)
	ctx := t.Context()
	spec := strings.Replace(strings.Replace(sampleRecipe, `"auto":true`, `"auto":false`, 1), `"path":"names.json"`, `"path":"names.json","markdown":"names.md"`, 1)
	if _, err := analysis.ImportProjection(root, []byte(spec), analysis.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	build := func(rebuild bool) projection.Report {
		t.Helper()
		rep, err := analysis.BuildNamedProjection(ctx, root, projection.Options{Target: "people", Rebuild: rebuild}, "none", analysis.Settings{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	first := build(false)
	if first.InputReused || first.Metrics["people"].MarkdownRendered != 1 {
		t.Fatal(first)
	}
	cached := build(false)
	if !cached.InputReused || cached.Status != "current" {
		t.Fatal(cached)
	}
	progress, err := analysis.ReadProgress(root)
	if err != nil || progress == nil || progress.Stage != "project.build" || progress.Phase != "complete" || len(progress.Tasks) != 1 {
		t.Fatal(progress, err)
	}
	task := progress.Tasks[0]
	if task.Total != 1 || task.Reused != 1 || !task.Projection.InputReused || task.Projection.Reused != 1 || !task.Finished {
		t.Fatal(task)
	}
	cache, err := filepath.Glob(filepath.Join(root, ".genesis/projection-*.json"))
	if err != nil || len(cache) != 1 {
		t.Fatal(err, cache)
	}
	if err := os.WriteFile(cache[0], []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if repaired := build(false); repaired.InputReused || repaired.Status != "current" || !build(false).InputReused {
		t.Fatal(repaired)
	}
	if rebuilt := build(true); rebuilt.InputReused || rebuilt.Metrics["people"].MarkdownRendered != 1 {
		t.Fatal(rebuilt)
	}
	extra := filepath.Join(t.TempDir(), "extra.txt")
	if err := os.WriteFile(extra, []byte("More text"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := genesis.Add(root, extra, "extra", nil); err != nil {
		t.Fatal(err)
	}
	if changed := build(false); changed.InputReused || changed.Actions["people"] != "reuse" {
		t.Fatal(changed)
	}
}

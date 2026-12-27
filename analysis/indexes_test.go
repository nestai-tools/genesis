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
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/projection/indexes"
)

func TestPreviousGraphFormatIsStaleOffline(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // independent of the installed full-mode configuration
	root := sample(t, example)
	t.Setenv("GENESIS_INDEX_ENV", filepath.Join(t.TempDir(), "absent"))
	space, err := indexes.Space(root)
	if err != nil {
		t.Fatal(err)
	}
	old := indexes.State{
		Format: "genesis-navigation-v4", Backend: "neo4j", Space: space, Generation: "previous",
	}
	raw, err := wire.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, indexes.Receipt)
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	result, err := analysis.ProjectIndexes(t.Context(), root, analysis.IndexOptions{Status: true})
	if err != nil || result.Status != "stale" || result.Index == nil || result.Index.Generation != old.Generation {
		t.Fatal(result, err)
	}
	if _, err := analysis.ProjectIndexes(t.Context(), root, analysis.IndexOptions{}); err == nil {
		t.Fatal("unexpected success with offline databases")
	}
	if string(read(t, path)) != string(raw) {
		t.Fatal("offline upgrade changed the published receipt")
	}
}

func TestLocalIndexesWorkflow(t *testing.T) {
	if os.Getenv("GENESIS_TEST_INDEXES") != "1" {
		t.Skip("requires genesis services start")
	}
	ctx := t.Context()
	root := sample(t, example+" Alicja miała sześć lat.")
	addText(t, root, "second", strings.ReplaceAll(example, "Alicja", "Dorota"))
	defer func() {
		raw, err := os.ReadFile(filepath.Join(root, indexes.Receipt))
		if err != nil {
			return
		}
		var s indexes.State
		if wire.Unmarshal(raw, &s) != nil {
			return
		}
		r, err := indexes.Open(ctx, s.Backend)
		if err != nil {
			t.Error(err)
			return
		}
		defer r.Close()
		if err = r.Drop(ctx, s); err != nil {
			t.Error(err)
		}
	}()
	calls := 0
	gen := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var g struct {
			Stage, Document string
			Artifacts       []struct{ ID, Label string }
			Items           []struct{ Number int }
		}
		if err := json.Unmarshal([]byte(raw), &g); err != nil {
			return nil, err
		}
		if strings.Contains(string(task.Schema), `"reviews"`) {
			var batch struct{ Left []analysis.DeltaClaim }
			if err := json.Unmarshal([]byte(raw), &batch); err != nil {
				return nil, err
			}
			var reviews []map[string]any
			for _, f := range batch.Left {
				reviews = append(reviews, map[string]any{"id": f.ID, "matches": []any{}})
			}
			return json.Marshal(map[string]any{"reviews": reviews})
		}
		if g.Stage == "discovery" {
			return []byte(`{"proposals":[]}`), nil
		}
		if strings.Contains(string(task.Schema), `"assertions"`) {
			if g.Document == "second" {
				return []byte(strings.ReplaceAll(knowledge, "Alicja", "Dorota")), nil
			}
			return []byte(strings.Replace(knowledge, `"quote":"Alicja"`, `"quote":"Alicja spotkała"`, 1)), nil
		}
		if g.Stage == "crosscheck-review" {
			// A saved audit must not cause another process to apply its suggestions by default.
			plain, err := analysis.Plan(ctx, root, analysis.PlanOptions{})
			if err != nil {
				return nil, err
			}
			if plain.Crosscheck == "" || plain.CrosscheckMode != "off" || plain.Next == nil || plain.Next.Action != "knowledge.review" {
				return nil, fmt.Errorf("unexpected default after audit: %+v", plain.Next)
			}
			if len(g.Items) != 1 {
				return nil, fmt.Errorf("expected a single addition")
			}
			return []byte(fmt.Sprintf(`{"verdicts":[{"number":%d,"decision":"accept","confidence":"high","reason":"Direct quotation."}]}`, g.Items[0].Number)), nil
		}
		if strings.Contains(string(task.Schema), `"findings"`) {
			calls++
			if g.Document == "book" {
				for _, a := range g.Artifacts {
					if a.Label == "Alicja" {
						return []byte(fmt.Sprintf(`{"findings":[{"kind":"assertion","artifact":"%s","predicate":"wiek","value":"6","name":"","target":"","block":1,"quote":"Alicja miała sześć lat.","note":"Podano wiek."}]}`, a.ID)), nil
					}
				}
			}
		}
		return workflowModel(ctx, task)
	}
	opt := analysis.ProcessOptions{Crosscheck: "adaptive"}
	res, err := analysis.Process(ctx, root, opt, gen)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || res.State.Counts.Assertions != 3 || res.Status != "complete" || res.State.IndexPhase != "accepted" || res.Graph == nil || res.Graph.Status != "published" {
		t.Fatal(calls, res.State)
	}
	for _, step := range res.Completed {
		if step.Action == "project.indexes" {
			t.Fatal("graph publication must be a finalizer, never an intermediate analysis step")
		}
	}
	if same, err := analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{AfterAnalysis: true}); err != nil || same.Status != "current" || same.Index.Generation != res.Graph.Index.Generation {
		t.Fatal(same, err)
	}
	status, err := analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{Status: true})
	if err != nil || status.Status != "current" {
		t.Fatal(status, err)
	}
	if idx := status.Index; idx == nil || idx.Backend != "neo4j" || idx.Nodes <= res.State.Counts.Artifacts || idx.Edges == 0 {
		t.Fatal("missing graph records", idx)
	}
	for _, offline := range []bool{false, true} {
		t.Run(fmt.Sprintf("offline=%v", offline), func(t *testing.T) {
			want := "graph"
			if offline {
				want = "markdown"
				t.Setenv("GENESIS_INDEX_ENV", filepath.Join(t.TempDir(), "absent"))
			}
			hs, err := analysis.Retrieve(ctx, root, "Alicja", 10, false)
			if err != nil || len(hs.Hits) < 2 || hs.Hits[0].Via != want || !strings.Contains(hs.Hits[0].Text, "Bohaterka") || !strings.Contains(hs.Hits[1].Text, "Alicja spotkała") {
				t.Fatal(hs, err)
			}
			ctxResult, err := analysis.Navigate(ctx, root, "context", analysis.NavigationOptions{Query: "Alicja", Budget: 500})
			p := ctxResult.Context
			if err != nil || p == nil || p.Tokens > 500 || p.Included != 1 || p.Evidence == 0 || !strings.Contains(p.Content, "Alicja spotkała") || !strings.Contains(p.Content, "spotkała") {
				t.Fatal(p, err)
			}
			if !offline && !strings.Contains(p.Content, "**spotkała**") {
				t.Fatal(p.Content)
			}
		})
	}
	research := analysis.ResearchOptions{Query: "Kogo spotkała Alicja?", Rounds: 1}
	request, err := analysis.Research(ctx, root, research, nil)
	if err != nil || request.Task == nil {
		t.Fatal(request, err)
	}
	research.Ticket = request.Task.Ticket
	research.Answer = []byte(`{"actions":[{"tool":"retrieve","query":"Alicja"},{"tool":"compare","query":"Alicja"},{"tool":"timeline","query":"Dorota"}]}`)
	ready, err := analysis.Research(ctx, root, research, nil)
	if err != nil || ready.Task == nil || len(ready.Trace) != 3 || ready.Trace[0].Via != "neo4j" || len(ready.Trace[0].Sources) == 0 || !strings.Contains(ready.Task.Prompt, "Alicja spotkała") || !strings.Contains(ready.Task.Prompt, "Dorota spotkała") {
		t.Fatal(ready, err)
	}
	probe, err := indexes.Open(ctx, "neo4j")
	if err != nil {
		t.Fatal(err)
	}
	_, err = probe.Search(ctx, *status.Index, "wiek Alicji", 10, false)
	probe.Close()
	if err != nil {
		t.Fatal(err)
	}
	hs, err := analysis.Retrieve(ctx, root, "wiek", 10, false)
	if err != nil || len(hs.Hits) == 0 {
		t.Fatal(hs, err)
	}
	foundClaim := false
	for _, h := range hs.Hits {
		if h.Draft {
			t.Fatal("draft in public results")
		}
		if h.AssertionID != "" && h.Kind == "block" && h.Doc == "book" && h.Block == 1 && strings.Contains(h.Text, "Alicja miała sześć lat.") {
			foundClaim = true
		}
	}
	if !foundClaim {
		t.Fatal("assertion did not resolve to the original Markdown block", hs)
	}
	again, err := analysis.Process(ctx, root, opt, gen)
	if err != nil || len(again.Completed) != 0 {
		t.Fatal(again, err)
	}
	// A standalone check can run after Process is satisfied, without changing
	// accepted knowledge or executing another stage.
	preview, err := analysis.Crosscheck(ctx, root, analysis.CheckOptions{Mode: "adaptive"})
	if err != nil {
		t.Fatal(err)
	}
	generateChecks := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		if !strings.Contains(string(task.Schema), `"findings"`) {
			return nil, fmt.Errorf("unexpected workflow stage")
		}
		return []byte(`{"findings":[]}`), nil
	}
	check, err := analysis.AutoCrosscheck(ctx, root, analysis.CheckOptions{Mode: "adaptive", Workers: 2}, analysis.Settings{Model: "sample"}, generateChecks)
	if err != nil || check.Status != "reviewed" || check.Index == "" || check.Plan != nil || check.Ticket != preview.Ticket || check.Batches == 0 || check.Batches != preview.Batches || check.Selected != preview.Selected {
		t.Fatal(check, err)
	}
	after, err := analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{Status: true})
	if err != nil || after.Status != "current" || after.Index.Generation != status.Index.Generation {
		t.Fatal(after, err)
	}
	auto, err := analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil || auto.CrosscheckMode != "off" || auto.ReconcileEnabled || auto.Reconcile != "" || auto.Crosscheck == "" || auto.Pending != 0 {
		t.Fatal(auto, err)
	}
	auto, err = analysis.Plan(ctx, root, analysis.PlanOptions{Crosscheck: "adaptive"})
	if err != nil || auto.GroupSize != 80 || auto.CrosscheckMode != "adaptive" || auto.Pending != 0 {
		t.Fatal(auto, err)
	}
	plan, err := analysis.Plan(ctx, root, analysis.PlanOptions{Crosscheck: "strict"})
	if err != nil || plan.GroupSize != 12 || plan.Next == nil || plan.Next.Action != "knowledge.crosscheck" {
		t.Fatal("adaptive must not satisfy strict", plan, err)
	}
	ask, err := analysis.Ask(ctx, root, analysis.AskOptions{Query: "Ile lat miała Alicja?"}, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(string(task.Schema), `"queries"`) {
			return []byte(`{"queries":["qqq-no-literal-hit"]}`), nil
		}
		if !strings.Contains(task.Prompt, "sześć lat") {
			return nil, fmt.Errorf("missing retrieved text")
		}
		return []byte(`{"status":"insufficient","claims":[]}`), nil
	})
	if err != nil || ask.Retrieval != "neo4j" {
		t.Fatal(ask, err)
	}
	var phases []string
	watched := analysis.WithProgress(ctx, func(p analysis.Progress) {
		if x := p.IndexBuild(); x != nil && (len(phases) == 0 || phases[len(phases)-1] != x.Phase) {
			phases = append(phases, x.Phase)
		}
	})
	old, err := analysis.ProjectIndexes(watched, root, analysis.IndexOptions{Rebuild: true})
	if err != nil || old.Index.ReusedNodes != 0 || old.Index.ReusedEdges != 0 {
		t.Fatal(old, err)
	}
	if strings.Join(phases, ",") != "preparing,graph,validating,publishing,published" {
		t.Fatal("index progress for full rebuild", phases)
	}
	last, err := analysis.ReadProgress(root)
	if err != nil || last.IndexBuild() == nil || last.Phase != "complete" || last.IndexBuild().Nodes != old.Index.Nodes || last.IndexBuild().Edges != old.Index.Edges {
		t.Fatal(last, err)
	}
	if _, err = analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{Status: true}); err != nil {
		t.Fatal(err)
	}
	if p, err := analysis.ReadProgress(root); err != nil || p == nil || p.RunID != last.RunID {
		t.Fatal("status replaced last progress", p, err)
	}
	{
		const backend = "neo4j"
		adapter, err := indexes.Open(ctx, backend)
		if err != nil {
			t.Fatal(err)
		}
		results, err := adapter.Search(ctx, *old.Index, "Alicja", 8, false)
		adapter.Close()
		if err != nil || len(results) == 0 {
			t.Fatal(backend, err, results)
		}
	}
	t.Run("offline update", func(t *testing.T) {
		t.Setenv("GENESIS_INDEX_ENV", filepath.Join(t.TempDir(), "missing"))
		addText(t, root, "book", "Nowy dokument")
		if _, pending, err := analysis.IndexTarget(root); err != nil || pending {
			t.Fatal(pending, err)
		}
		if err := analysis.QueueIndexes(root, "neo4j"); err != nil {
			t.Fatal(err)
		}
	})
	if report, err := genesis.Services(ctx, "sync", "", 0); err != nil || len(report.Synced) != 1 || len(report.Pending) != 0 {
		t.Fatal(report, err)
	}
	if _, pending, err := analysis.IndexTarget(root); err != nil || pending {
		t.Fatal(pending, err)
	}
	fresh, err := analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{Status: true})
	if err != nil || fresh.Status != "current" || fresh.Index.Generation == old.Index.Generation || fresh.Index.Phase != "source" {
		t.Fatal("explicit sync did not refresh", fresh, err)
	}
	if fresh.Index.Backend != "neo4j" {
		t.Fatal("unexpected graph adapter", fresh.Index.Backend)
	}
	// Even a new revision in an indexed workspace must not request an audit by default.
	without, err := analysis.Plan(ctx, root, analysis.PlanOptions{})
	if err != nil || without.IndexBackend != "" || without.CrosscheckMode != "off" || without.Pairs != 0 {
		t.Fatal(without, err)
	}
	for _, s := range without.Steps {
		if s.Action == "knowledge.crosscheck" || s.Action == "knowledge.verify" {
			t.Fatal("automatic cross-check after add", s)
		}
	}
	// Only an explicit command may publish a fresh external generation.
	if _, err = analysis.Analyze(ctx, root, analysis.Options{ID: "book", Stage: "structure", Settings: analysis.Settings{Provider: "test"}}, workflowModel); err != nil {
		t.Fatal(err)
	}
	if _, err = analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{}); err != nil {
		t.Fatal(err)
	}
	cur, err := analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{Status: true})
	if err != nil || cur.Status != "current" || cur.Index.Phase != "source" {
		t.Fatal(cur, err)
	}
	for _, draft := range []bool{false, true} {
		hits, err := analysis.Retrieve(ctx, root, "Nowy dokument", 100, draft)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, h := range hits.Hits {
			if h.Kind == "block" && h.Doc == "book" && h.Draft {
				found = true
			}
		}
		if found != draft {
			t.Fatalf("new source visibility %v, draft=%v", found, draft)
		}
	}

	t.Run("copy then change one checkout", func(t *testing.T) {
		checkout := filepath.Join(t.TempDir(), "copy")
		if err := os.CopyFS(checkout, os.DirFS(root)); err != nil {
			t.Fatal(err)
		}
		cp, err := genesis.Register(checkout, "copy")
		if err != nil || cp.Space != cur.Index.Space {
			t.Fatal(cp, err)
		}
		initial, err := analysis.ProjectIndexes(ctx, checkout, analysis.IndexOptions{Status: true})
		if err != nil || initial.Status != "current" || initial.Index.Generation != cur.Index.Generation {
			t.Fatal(initial, err)
		}
		addText(t, checkout, "isolated", "Copy-only text")
		if _, err = analysis.ProjectIndexes(ctx, checkout, analysis.IndexOptions{}); err != nil {
			t.Fatal(err)
		}
		next, err := analysis.ProjectIndexes(ctx, checkout, analysis.IndexOptions{Status: true})
		if err != nil || next.Status != "current" || next.Index.Generation == cur.Index.Generation {
			t.Fatal(next, err)
		}
		service, err := indexes.Open(ctx, "neo4j")
		if err != nil {
			t.Fatal(err)
		}
		defer service.Close()
		defer service.Drop(ctx, *next.Index)
		if err := service.Validate(ctx, *cur.Index); err != nil {
			t.Fatal("original generation lost", err)
		}
		fixed, err := analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{Status: true})
		if err != nil || fixed.Status != "current" || fixed.Index.Generation != cur.Index.Generation {
			t.Fatal(fixed, err)
		}
		report, err := genesis.GC(ctx, false)
		if err != nil || report.Retained != 2 {
			t.Fatal("expected both generations protected", report.Retained, err)
		}
		for _, v := range report.Items {
			if v.Space == cp.Space && v.Eligible {
				t.Fatal("gc would retire a live generation", v)
			}
		}
		if _, err := analysis.ProjectIndexes(ctx, checkout, analysis.IndexOptions{Disable: true}); err != nil {
			t.Fatal(err)
		}
		inventory, err := service.Inventory(ctx)
		if err != nil {
			t.Fatal(err)
		}
		retired := false
		for _, item := range inventory {
			if item.Space == cp.Space && item.Generation == next.Index.Generation {
				if err := service.Retire(ctx, item); err != nil {
					t.Fatal(err)
				}
				retired = true
			}
		}
		if !retired || service.Validate(ctx, *next.Index) == nil || service.Validate(ctx, *cur.Index) != nil {
			t.Fatal("cleanup failed to isolate the detached generation")
		}
	})
}

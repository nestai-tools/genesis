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

const hybridPlan = `{"queries":["Kota"],"graph_terms":["Kot"],"markdown_terms":["Alicja"],"depth":2,"neighbors":1}`
const hybridReply = `{"status":"answered","claims":[{"text":"Kota.","citations":[{"source":1,"quote":"spotkała Kota."}]}]}`

func TestHybridPlanAndCitationReplay(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	modelRun(t, root, "book", "structure", sections)
	state, err := analysis.SQLiteState(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	in := genesis.Input{Root: root, Query: "What happened in the meadow?", Hybrid: true, ExpectedSources: state.SourceSet}
	invoke := func(in genesis.Input) analysis.AskResult {
		t.Helper()
		a, err := genesis.Invoke(ctx, "ask", in, nil)
		if err != nil {
			t.Fatal(err)
		}
		return a.(analysis.AskResult)
	}
	plan := invoke(in)
	if plan.Stage != "ask-plan" || plan.Task == nil || !strings.Contains(plan.Task.Prompt, in.Query) || strings.Contains(plan.Task.Prompt, example) || !strings.Contains(string(plan.Task.Schema), "graph_terms") {
		t.Fatal("expected a planning task without source text", plan)
	}
	data, err := wire.Frame([]byte(hybridPlan))
	if err != nil {
		t.Fatal(err)
	}
	in.Answer, in.Ticket = data, plan.Task.Ticket
	answer := invoke(in)
	if answer.Stage != "ask" || answer.GraphStatus != "disabled" || answer.Retrieval != "markdown" || answer.Included != 1 || !answer.Draft || !strings.Contains(answer.Task.Prompt, example) {
		t.Fatal("missing verified draft passage", answer)
	}
	in.HybridPlan = answer.HybridPlan
	in.Ticket = answer.Task.Ticket
	in.Answer = []byte(hybridReply)
	v := invoke(in)
	if v.Status != "answered" || len(v.Sources) != 1 || v.Sources[0].Document != "book" || v.Sources[0].Quote != "spotkała Kota." || !v.Sources[0].Draft {
		t.Fatal(v)
	}
	changed := *answer.HybridPlan
	changed.Depth = 1
	bad := in
	bad.HybridPlan = &changed
	if _, err := genesis.Invoke(ctx, "ask", bad, nil); err == nil {
		t.Fatal("plan changed after the answer ticket was issued")
	}
	bad = in
	bad.Answer = []byte(strings.Replace(hybridReply, "spotkała Kota.", "spotkała Psa.", 1))
	if _, err := genesis.Invoke(ctx, "ask", bad, nil); err == nil {
		t.Fatal("ungrounded answer")
	}
	bad = in
	bad.ExpectedSources = strings.Repeat("a", 64)
	if _, err := genesis.Invoke(ctx, "ask", bad, nil); err == nil {
		t.Fatal("ignored source pin")
	}
	for _, raw := range []string{
		strings.Replace(hybridPlan, `"depth":2`, `"depth":3`, 1),
		strings.Replace(hybridPlan, `"neighbors":1`, `"neighbors":-1`, 1),
		strings.Replace(hybridPlan, `"Kota"`, `"abc\n"`, 1),
		strings.Replace(hybridPlan, `"Kota"`, `"Kot","kot"`, 1),
		strings.Replace(hybridPlan, `"queries"`, `"sql":"select *","queries"`, 1),
		strings.Replace(hybridPlan, `"Kota"`, `"a","b","c","d","e","f","g","h","i"`, 1),
	} {
		if _, err := analysis.ParseHybridPlan([]byte(raw)); err == nil {
			t.Fatalf("invalid hybrid plan %s", raw)
		}
	}
}

func TestHybridProviderReadsOnlyPinnedText(t *testing.T) {
	ctx := t.Context()
	for _, changeAt := range []int{0, 1, 2} {
		root := sample(t, example)
		modelRun(t, root, "book", "structure", sections)
		state, err := analysis.SQLiteState(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		opt := analysis.AskOptions{Hybrid: true, Query: "Who was in the meadow?", ExpectedSources: state.SourceSet}
		v, err := analysis.Ask(ctx, root, opt, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
			calls++
			if calls == changeAt {
				addText(t, root, "other", "Nowe źródło.")
			}
			if calls == 1 {
				if !strings.Contains(task.Prompt, opt.Query) || strings.Contains(task.Prompt, example) {
					t.Fatal(task.Prompt)
				}
				return []byte(hybridPlan), nil
			}
			if !strings.Contains(task.Prompt, example) {
				t.Fatal("answering without verified sources")
			}
			return []byte(hybridReply), nil
		})
		if changeAt == 0 {
			if calls != 2 || err != nil || v.Status != "answered" {
				t.Fatal(calls, v, err)
			}
		} else if err == nil || calls != changeAt || len(v.Sources) != 0 {
			t.Fatal("source changed", calls, v, err)
		}
	}
}

func TestHybridNoMatchDoesNotAskForAnswer(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	modelRun(t, root, "book", "structure", sections)
	for _, q := range []string{"Kota TEST-99887", "Co znalazł?"} {
		calls := 0
		result, err := analysis.Ask(ctx, root, analysis.AskOptions{Hybrid: true, Query: q}, func(context.Context, analysis.Task) (json.RawMessage, error) {
			calls++
			if q == "Kota TEST-99887" {
				return []byte(hybridPlan), nil
			}
			return []byte(`{"queries":["fffffff"],"graph_terms":[],"markdown_terms":["\" ) OR x=1 --"],"depth":1,"neighbors":1}`), nil
		})
		if err != nil || calls != 1 || result.Reason != "no_matching_blocks" {
			t.Fatal(result, calls, err)
		}
	}
}

func TestFinalGraphOfflineAndBoundaries(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	env := filepath.Join(t.TempDir(), "index.env")
	if err := os.WriteFile(env, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GENESIS_INDEX_ENV", env)
	for _, until := range []string{"structure", "knowledge"} {
		r, err := analysis.Process(ctx, root, analysis.ProcessOptions{Until: until}, workflowModel)
		if err != nil || r.Graph != nil {
			t.Fatal(until, r.Graph, err)
		}
		if _, err = analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{AfterAnalysis: true}); err == nil {
			t.Fatal("premature publication")
		}
		if _, pending, err := analysis.IndexTarget(root); err != nil || pending {
			t.Fatal(until, err)
		}
	}
	r, err := analysis.Process(ctx, root, analysis.ProcessOptions{NoGraph: true}, workflowModel)
	if err != nil || r.Graph != nil || r.State.Status != "ready" {
		t.Fatal(r.Graph, err)
	}
	if _, err = analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{AfterAnalysis: true, ExpectedSources: strings.Repeat("1", 64)}); err == nil {
		t.Fatal("allowed foreign source set")
	}
	r, err = analysis.Process(ctx, root, analysis.ProcessOptions{}, workflowModel)
	if err != nil || r.Graph == nil || r.Graph.Status != "deferred" || r.Status != "complete" || len(r.Completed) != 0 {
		t.Fatal(r.Graph, err)
	}
	if backend, pending, err := analysis.IndexTarget(root); err != nil || !pending || backend != "neo4j" {
		t.Fatal(backend, pending, err)
	}
	addText(t, root, "second", example)
	if _, err = analysis.SyncIndexes(ctx, root, indexes.Backend); err == nil || !strings.Contains(err.Error(), "completed analysis") {
		t.Fatal("stale sync should refuse pending source", err)
	}
	if _, err = analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{Disable: true}); err != nil {
		t.Fatal(err)
	}
	r, err = analysis.Process(ctx, root, analysis.ProcessOptions{}, workflowModel)
	if err != nil || r.Graph == nil || r.Graph.Status != "disabled" || r.Status != "complete" {
		t.Fatal(r.Graph, err)
	}
	if _, pending, err := analysis.IndexTarget(root); err != nil || pending {
		t.Fatal("disable lost", err)
	}
}

func TestFinalGraphDocumentUpdates(t *testing.T) {
	if os.Getenv("GENESIS_TEST_INDEXES") != "1" {
		t.Skip("requires isolated Neo4j")
	}
	ctx := t.Context()
	root := sample(t, example)
	var live indexes.State
	defer func() {
		if live.Generation != "" {
			r, err := indexes.Open(ctx, "neo4j")
			if err != nil {
				t.Error(err)
				return
			}
			defer r.Close()
			list, err := r.Inventory(ctx)
			if err != nil {
				t.Error(err)
				return
			}
			for _, x := range list {
				if x.Space == live.Space {
					if err := r.Retire(ctx, x); err != nil {
						t.Error(err)
					}
				}
			}
		}
	}()
	for i, id := range []string{"book", "second", "third"} {
		if i > 0 {
			addText(t, root, id, example)
			r, err := analysis.Process(ctx, root, analysis.ProcessOptions{Until: "structure"}, workflowModel)
			if err != nil || r.Graph != nil {
				t.Fatal(r.Graph, err)
			}
			stale, err := analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{Status: true})
			if err != nil || stale.Status != "stale" || stale.Index.Generation != live.Generation {
				t.Fatal("premature update", stale, err)
			}
		}
		stages := []string{}
		monitored := analysis.WithProgress(ctx, func(p analysis.Progress) {
			if len(stages) == 0 || p.Stage != stages[len(stages)-1] {
				stages = append(stages, p.Stage)
			}
		})
		r, err := analysis.Process(monitored, root, analysis.ProcessOptions{}, workflowModel)
		if err != nil || r.Status != "complete" || r.Graph == nil || r.Graph.Status != "published" || r.Graph.Index == nil {
			t.Fatal(r.Graph, err)
		}
		if stages[len(stages)-1] != "project.indexes" || strings.Count(strings.Join(stages, " "), "project.indexes") != 1 {
			t.Fatal(stages)
		}
		for _, s := range r.Completed {
			if (s.Action == "analyze.knowledge" || s.Action == "analyze.structure") && s.ID != id {
				t.Fatal("repeated extraction", s)
			}
		}
		g := *r.Graph.Index
		if g.Phase != "accepted" || g.Generation == live.Generation || g.Nodes <= live.Nodes || i > 0 && (g.ReusedNodes == 0 || g.ReusedEdges == 0) {
			t.Fatal("incremental publication", i, g)
		}
		live = g
		t.Logf("%s: %d nodes, %d links, reused %d / %d", id, g.Nodes, g.Edges, g.ReusedNodes, g.ReusedEdges)
	}
	// A name can reach a block without a single FTS match. Verify both
	// directions independently of graph lookup by name.
	for _, plan := range []string{
		`{"queries":["xxxxxxxxxx"],"graph_terms":["Kot"],"markdown_terms":[],"depth":2,"neighbors":0}`,
		`{"queries":["Alicja"],"graph_terms":[],"markdown_terms":[],"depth":1,"neighbors":0}`,
	} {
		got, err := analysis.Ask(ctx, root, analysis.AskOptions{Hybrid: true, Query: "Who met whom?"}, func(_ context.Context, t analysis.Task) (json.RawMessage, error) {
			if strings.Contains(string(t.Schema), "graph_terms") {
				return []byte(plan), nil
			}
			if !strings.Contains(t.Prompt, "spotkała Kota.") {
				return nil, fmt.Errorf("no original text")
			}
			return []byte(hybridReply), nil
		})
		if err != nil || got.Status != "answered" || got.GraphStatus != "used" || got.Retrieval != "hybrid" || got.GraphBlocks < 1 || len(got.GraphCards) < 1 {
			t.Fatal(got, err)
		}
	}
	t.Run("uncommitted edits discard graph addresses", func(t *testing.T) {
		file := filepath.Join(root, "knowledge", "artifacts", "pending.txt")
		if err := os.WriteFile(file, []byte("Unpublished"), 0600); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(file)
		got, err := analysis.Ask(ctx, root, analysis.AskOptions{Hybrid: true, Query: "Kogo spotkała?"}, func(_ context.Context, t analysis.Task) (json.RawMessage, error) {
			if strings.Contains(string(t.Schema), "graph_terms") {
				return []byte(hybridPlan), nil
			}
			return []byte(hybridReply), nil
		})
		if err != nil || got.Status != "answered" || got.GraphStatus != "stale" || got.Retrieval != "markdown" || len(got.GraphCards) != 0 || got.GraphBlocks != 0 {
			t.Fatal(got, err)
		}
	})
	t.Run("offline fallback", func(t *testing.T) {
		t.Setenv("GENESIS_INDEX_ENV", filepath.Join(t.TempDir(), "missing"))
		got, err := analysis.Ask(ctx, root, analysis.AskOptions{Hybrid: true, Query: "Kogo spotkała?"}, func(_ context.Context, t analysis.Task) (json.RawMessage, error) {
			if strings.Contains(string(t.Schema), "graph_terms") {
				return []byte(hybridPlan), nil
			}
			return []byte(hybridReply), nil
		})
		if err != nil || got.Status != "answered" || got.GraphStatus != "offline" || got.Retrieval != "markdown" {
			t.Fatal(got, err)
		}
	})
}

func TestHybridReviewDuringPlanning(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	modelRun(t, root, "book", "structure", sections)
	state, err := analysis.SQLiteState(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	opt := analysis.AskOptions{Hybrid: true, Query: "Who was in the meadow?", ExpectedSources: state.SourceSet}
	got, err := analysis.Ask(ctx, root, opt, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		calls++
		if calls == 1 {
			r, err := analysis.Process(ctx, root, analysis.ProcessOptions{NoGraph: true}, workflowModel)
			if err != nil || r.Status != "complete" {
				t.Fatal(r.Status, err)
			}
			return []byte(hybridPlan), nil
		}
		return []byte(hybridReply), nil
	})
	if err != nil || got.Status != "answered" || got.Draft || calls != 2 || len(got.Sources) != 1 || got.Sources[0].Draft {
		t.Fatal(err, got.Status, got.Draft, calls, got.Sources)
	}
}

func TestHybridTableDoesNotCrossSection(t *testing.T) {
	ctx := t.Context()
	root := sample(t, "Czas trwania projektów\n\nMinimalny\n\nMaksymalny\n\n36 miesięcy\n\n36 miesięcy\n\n99 miesięcy")
	structure := `{"document_type":"regulamin","sections":[{"first":1,"last":5,"title":"Okres","kind":"tabela","summary":"Terminy realizacji.","topics":["okres"],"continues":false},{"first":6,"last":6,"title":"Inne","kind":"tabela","summary":"Inny program.","topics":["inne"],"continues":false}]}`
	modelRun(t, root, "book", "structure", structure)
	opt := analysis.AskOptions{Hybrid: true, Query: "What is the duration?"}
	plan, err := analysis.Ask(ctx, root, opt, nil)
	if err != nil || plan.Task == nil {
		t.Fatal(err)
	}
	opt.Ticket = plan.Task.Ticket
	opt.Answer = []byte(`{"queries":["Czas trwania projektów"],"graph_terms":[],"markdown_terms":[],"depth":1,"neighbors":0}`)
	answer, err := analysis.Ask(ctx, root, opt, nil)
	if err != nil || answer.Task == nil {
		t.Fatal(err)
	}
	if answer.Included != 5 || strings.Count(answer.Task.Prompt, "36 miesięcy") != 2 || strings.Contains(answer.Task.Prompt, "99 miesięcy") {
		t.Fatal(answer.Included, answer.Task.Prompt)
	}
}

func TestGraphSyncRequiresRequest(t *testing.T) {
	root := sample(t, example)
	if _, err := analysis.SyncIndexes(t.Context(), root, indexes.Backend); err == nil || !strings.Contains(err.Error(), "pending graph request changed") {
		t.Fatal(err)
	}
}

package watchui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/projection"
)

const answer = `{"version":"1.0","updateComponents":{"surfaceId":"genesis-watch","components":[{"id":"root","component":"Dashboard","density":"compact","highlight":{"@path":"/metrics/remaining"},"children":["progress","queue","documents"]}]}}`

func fixture(n int) analysis.WorkspaceStatus {
	return analysis.WorkspaceStatus{
		Workspace: "hidden-title", Status: "pending", Pending: 10,
		Progress: &analysis.Progress{RunID: "hidden-run", Stage: "analyze.structure", Phase: "running", Updated: time.Now(), Tasks: []analysis.TaskProgress{
			{ID: "secret-a", Done: n, Total: 6, Reused: 1, Sections: 2},
			{ID: "secret-b", Done: 1, Total: 4, Finished: false},
		}},
		Documents: []analysis.DocumentStatus{
			{ID: "secret-a", Status: "needs_structure", Revision: 2, Blocks: 20, Tags: []string{"hidden-tag"}},
			{ID: "secret-b", Status: "needs_structure", Revision: 2, Blocks: 50, Tags: []string{"hidden-second"}},
		},
	}
}

func TestIndexBuildPanel(t *testing.T) {
	s := fixture(1)
	now := time.Now()
	s.Progress = &analysis.Progress{Stage: "project.indexes", Workers: 16, Phase: "running", StageStarted: now.Add(-time.Minute), Updated: now, LastBatchAt: now, Tasks: []analysis.TaskProgress{
		{Total: 5, Done: 3, Cells: "dddrq", Indexing: analysis.IndexProgress{Backend: "both", Phase: "embedding", Entries: 200, Embedded: 100, Reused: 20, TotalNodes: 500, TotalEdges: 800}},
	}}
	m := &model{now: now, height: 28}
	m.surface.Root = defaultRoot()
	render := func() string {
		m.surface.Data = newData(s, Data{}, now)
		return ansi.Strip(strings.Join(m.progress(118), "\n"))
	}
	text := render()
	for _, want := range []string{"Qwen3 embeddings", "100/180 embedded", "20 reused", "Embedding ETA", "3 / 5 batches"} {
		if !strings.Contains(text, want) {
			t.Fatal(want, text)
		}
	}
	if strings.Contains(text, "WORKERS") {
		t.Fatal(text)
	}
	x := s.Progress.IndexBuild()
	x.Phase, x.Nodes, x.Edges = "graph", 500, 340
	text = render()
	if !strings.Contains(text, "Writing Neo4j graph") || !strings.Contains(text, "340/800 edges") || strings.Contains(text, "Embedding ETA") || strings.Contains(text, "3 / 5 batches") {
		t.Fatal(text)
	}
	x.Backend = "neo4j"
	if strings.Contains(render(), "pgvector") {
		t.Fatal(render())
	}
	x.Backend = "pgvector"
	x.Phase = "validating"
	if strings.Contains(render(), "Neo4j") || !strings.Contains(render(), "Validating indexes") {
		t.Fatal(render())
	}
}

func fake(_ context.Context, t analysis.Task) (json.RawMessage, error) {
	if strings.Contains(t.Prompt, "hidden") || strings.Contains(t.Prompt, "secret") || !json.Valid(t.Schema) {
		return nil, fmt.Errorf("unexpected model input")
	}
	return []byte(answer), nil
}

func TestSynthesisCounters(t *testing.T) {
	s := fixture(1)
	s.Progress.Stage = "knowledge.temporal"
	s.Progress.Tasks[0].Synthesis = analysis.SynthesisProgress{Events: 24, Links: 8, Reviewed: 19, Ambiguous: 3}
	check := func(parts ...string) {
		t.Helper()
		for _, width := range []int{55, 100} {
			rows := strings.Join(strings.Fields(ansi.Strip(strings.Join(KnowledgeRows(s, width, true), " "))), " ")
			for _, text := range parts {
				if !strings.Contains(rows, text) {
					t.Fatalf("missing %q in %s", text, rows)
				}
			}
		}
	}
	check("TEMPORAL", "24 events", "8 links", "19 reviewed", "3 ambiguous")
	s.Progress.Stage = "knowledge.reconcile"
	s.Progress.Tasks[0].Synthesis = analysis.SynthesisProgress{Cases: 18, Conflicts: 3, Ambiguous: 2}
	check("RECONCILE", "18 comparisons", "3 conflicts", "2 ambiguous")
	s.Progress = nil
	s.Temporal, s.Events, s.TimeLinks = "temporal/index.md", 21, 6
	s.Reconcile, s.Comparisons, s.Conflicts, s.Unresolved = "reconcile/index.md", 18, 3, 2
	check("CHRONOLOGY", "21 events", "6 links", "SOURCES", "18 comparisons", "3 conflicts", "2 ambiguous")
}

func TestAgentLayoutAndLiveBindings(t *testing.T) {
	var s Surface
	apply := func(m Message) {
		t.Helper()
		wire, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		var received Message
		if err = json.Unmarshal(wire, &received); err != nil {
			t.Fatal(err)
		}
		if err = s.Apply(received); err != nil {
			t.Fatal(err)
		}
	}
	create := s.Snapshot(fixture(1), time.Now())
	apply(create)
	if err := s.Apply(create); err == nil {
		t.Fatal("duplicate creation")
	}
	msg, err := Compose(t.Context(), fake, s.Data, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	apply(msg)
	if s.Highlight() != "8 batches left" || len(s.Root.Children) != 3 {
		t.Fatal(s.Root)
	}
	apply(s.Snapshot(fixture(2), time.Now()))
	if s.Highlight() != "7 batches left" || s.Root.Density != "compact" || len(s.Data.Activity) != 2 {
		t.Fatal(s)
	}
	before := s.Root
	for _, bad := range []string{
		strings.Replace(answer, "progress", "root", 1),
		strings.Replace(answer, "documents", "queue", 1),
		strings.Replace(answer, "queue", "terminal.exec", 1),
		strings.Replace(answer, "genesis-watch", "other", 1),
		strings.Replace(answer, "/metrics/remaining", "/state/documents", 1),
		strings.Replace(answer, `"compact"`, `"compact","data":{"@call":"shell"}`, 1),
		`{"version":"1.0","updateDataModel":{"value":true,"surfaceId":"genesis-watch"}}`,
		strings.Repeat("x", 8193),
	} {
		got, err := Compose(t.Context(), func(context.Context, analysis.Task) (json.RawMessage, error) { return []byte(bad), nil }, s.Data, 80, 24)
		if err == nil && s.Apply(got) == nil {
			t.Fatalf("accepted %s", bad)
		}
		if !reflect.DeepEqual(before, s.Root) {
			t.Fatal("invalid layout changed view")
		}
	}
	apply(Local())
	apply(Close())
	if s.Root.ID != "" || s.Apply(msg) == nil {
		t.Fatal("closed surface accepted a patch")
	}
}

func TestReadyWorkspaceKeepsStoppedRunInHistory(t *testing.T) {
	m := &model{ctx: t.Context(), width: 110, height: 32, detail: true}
	now := time.Now()
	s := analysis.WorkspaceStatus{
		Workspace: "demo2", Status: "ready", IndexPhase: "accepted",
		Documents: []analysis.DocumentStatus{
			{ID: "todhunter-1", Status: "ready", Revision: 2, KnowledgeRevision: 2},
			{ID: "todhunter-2", Status: "ready", Revision: 2, KnowledgeRevision: 2},
		},
		Projections: &projection.Plan{Snapshot: "current", Reused: 25244},
		Progress: &analysis.Progress{
			Stage: "knowledge.delta", Phase: "stopped", Workers: 16,
			StageStarted: now.Add(-time.Hour), Updated: now,
			Tasks: []analysis.TaskProgress{{ID: "todhunter-1", Done: 118, Total: 1038, Sections: 42, Reused: 4}},
		},
	}
	m.Update(snapshot{state: s, changed: true})
	plain := func() string { return ansi.Strip(m.screen()) }
	got := plain()
	for _, want := range []string{"Workspace ready", "● READY", "2 documents · 0 pending steps", "All projections up to date", "Last run · Revision comparison · stopped", "b last run"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
	for _, obsolete := range []string{"● STOPPED", "1038", "WORKERS", "ETA", "42 drafts", "knowledge.delta · stopped", "Updated "} {
		if strings.Contains(got, obsolete) {
			t.Fatalf("historical data %q on dashboard\n%s", obsolete, got)
		}
	}
	data := m.surface.Data
	if data.Batches != (Totals{}) || data.Timing != (Timing{}) || data.Metrics["remaining"] != "0 batches left" || data.State.Progress.Tasks[0].Done != 118 {
		t.Fatal(data)
	}
	m.Update(tea.KeyPressMsg{Code: 'b'})
	if got = plain(); !strings.Contains(got, "118 / 1038 batches") || !strings.Contains(got, "● STOPPED") || !strings.Contains(got, "Stage 01:00:00") {
		t.Fatal(got)
	}
	m.Update(tea.KeyPressMsg{Code: 'b'})
	if got = plain(); !strings.Contains(got, "● READY") || strings.Contains(got, "1038") {
		t.Fatal(got)
	}
}

func TestReadyDashboardTransitions(t *testing.T) {
	m := &model{ctx: t.Context(), width: 100, height: 30}
	s := analysis.WorkspaceStatus{Status: "ready", Documents: []analysis.DocumentStatus{{ID: "book", Status: "ready"}}}
	render := func() string {
		m.Update(snapshot{state: s, changed: true})
		return ansi.Strip(m.screen())
	}
	if got := render(); !strings.Contains(got, "1 document · 0 pending steps") || strings.Contains(got, "Last run") || strings.Contains(got, "up to date") {
		t.Fatal(got)
	}
	for _, phase := range []string{"checking", "stale", "blocked", "failed", "running", "complete"} {
		s.Progress = &analysis.Progress{Phase: phase, Stage: "knowledge.temporal", Updated: time.Now(), Tasks: []analysis.TaskProgress{{Synthesis: analysis.SynthesisProgress{Events: 24}}}}
		got := render()
		if phase == "complete" {
			if !strings.Contains(got, "● READY") || strings.Contains(got, "24 events") || !strings.Contains(m.surface.Data.Activity[0].Text, "Workspace ready") {
				t.Fatal(got)
			}
		} else if !strings.Contains(got, "● "+strings.ToUpper(phase)) || !strings.Contains(got, "24 events") {
			t.Fatal(got)
		}
	}
	s.Progress = &analysis.Progress{Phase: "stopped", Stage: "knowledge.delta", Updated: time.Now()}
	s.Status, s.Pending, s.Next = "pending", 1, &analysis.Step{Action: "knowledge.delta"}
	if got := render(); !strings.Contains(got, "● STOPPED") || strings.Contains(got, "● READY") {
		t.Fatal(got)
	}
	s.Status, s.Pending, s.Next = "ready", 0, nil
	s.Projections = &projection.Plan{Snapshot: "old", Changed: []string{"index.md"}}
	m.width = 34
	if got := render(); !strings.Contains(got, "● READY") || !strings.Contains(got, "stopped") || strings.Contains(got, "up to date") {
		t.Fatal(got)
	}
}

func TestDashboardKeysSizeAndFallback(t *testing.T) {
	m := &model{ctx: t.Context(), width: 88, height: 24, opts: Options{Interval: time.Second, Generate: fake, Provider: "codex"}}
	s := fixture(2)
	s.Workspace += "\x1b]0;title\a\n\r"
	m.Update(snapshot{state: s, changed: true})
	key := func(r rune) tea.Cmd {
		_, cmd := m.Update(tea.KeyPressMsg{Code: r})
		return cmd
	}
	plain := func() string { return ansi.Strip(m.View().Content) }
	if !strings.Contains(plain(), "30.0%") || !m.View().AltScreen || strings.Contains(m.screen(), "\x1b]0;") {
		t.Fatal(plain())
	}
	key('j')
	key(tea.KeyEnter)
	if !strings.Contains(plain(), "hidden-second") || !strings.Contains(plain(), "50 blocks") {
		t.Fatal(plain())
	}
	cmd := key('a')
	if cmd == nil || !m.busy || key('a') != nil {
		t.Fatal("duplicate layout call")
	}
	m.Update(cmd())
	if !m.ai || !strings.Contains(plain(), "7 batches left") || strings.Contains(plain(), "ACTIVITY") {
		t.Fatal(plain())
	}
	m.Update(snapshot{state: fixture(3), changed: true})
	if !strings.Contains(plain(), "6 batches left") {
		t.Fatal(plain())
	}
	key('l')
	if m.ai || !strings.Contains(plain(), "ACTIVITY") {
		t.Fatal(plain())
	}
	cmd = key('a')
	key('l')
	m.Update(cmd())
	if m.ai {
		t.Fatal("cancelled layout applied")
	}
	m.opts.Generate = nil
	m.Update(key('a')())
	if m.busy || !strings.Contains(plain(), "view unchanged") {
		t.Fatal(plain())
	}
	for _, size := range [][2]int{{120, 32}, {80, 24}, {48, 17}, {35, 10}, {12, 4}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		lines := strings.Split(m.screen(), "\n")
		if len(lines) > size[1] {
			t.Fatal(size, len(lines))
		}
		for _, l := range lines {
			if ansi.StringWidth(l) > size[0] {
				t.Fatalf("line overflows %d: %s", size[0], l)
			}
		}
	}
	m.Update(tea.WindowSizeMsg{Width: 46, Height: 12})
	key(tea.KeyEnd)
	if m.offset == 0 {
		t.Fatal("no scroll")
	}
	key(tea.KeyHome)
	if m.offset != 0 || key('q') == nil {
		t.Fatal("home or quit failed")
	}
}

type writer func([]byte) (int, error)

func (f writer) Write(p []byte) (int, error) { return f(p) }

func TestStreamKeepsUpdatingWhileAIComposes(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var kinds []string
	var surface Surface
	var reads int
	gate := make(chan struct{})
	o := Options{Auto: true, Interval: time.Millisecond,
		Read: func(context.Context) (analysis.WorkspaceStatus, bool, error) {
			reads++
			return fixture(min(2, reads)), reads <= 2, nil
		},
		Generate: func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
			select {
			case <-gate:
				return fake(ctx, task)
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	}
	var diagnostics bytes.Buffer
	out := writer(func(raw []byte) (int, error) {
		if bytes.Count(raw, []byte("\n")) != 1 {
			t.Fatal(string(raw))
		}
		var m Message
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		if err := surface.Apply(m); err != nil {
			t.Fatal(err)
		}
		switch {
		case m.Create != nil:
			kinds = append(kinds, "create")
		case m.Data != nil:
			kinds = append(kinds, "data")
			close(gate)
		case m.Layout != nil:
			kinds = append(kinds, "layout")
			cancel()
		case m.Delete != nil:
			kinds = append(kinds, "delete")
		}
		return len(raw), nil
	})
	if err := o.Stream(ctx, out, &diagnostics); err != nil {
		t.Fatal(err)
	}
	if strings.Join(kinds, ",") != "create,data,layout,delete" || diagnostics.Len() != 0 {
		t.Fatal(kinds, diagnostics.String())
	}
}

func TestLocalStreamNeverCallsProvider(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	o := Options{Read: func(context.Context) (analysis.WorkspaceStatus, bool, error) {
		cancel()
		return fixture(1), true, nil
	}, Interval: time.Second, Generate: func(context.Context, analysis.Task) (json.RawMessage, error) {
		t.Error("unexpected model call")
		return nil, nil
	}}
	var out bytes.Buffer
	if err := o.Stream(ctx, &out, io.Discard); err != nil || !strings.Contains(out.String(), `"createSurface"`) || !strings.Contains(out.String(), `"deleteSurface"`) {
		t.Fatal(err, out.String())
	}
}

func TestProjectionPanel(t *testing.T) {
	now := time.Now()
	s := fixture(1)
	s.Progress = &analysis.Progress{Stage: "project.build", Phase: "complete", Updated: now, Tasks: []analysis.TaskProgress{
		{Total: 2, Done: 2, Reused: 1, Finished: true, Projection: analysis.ProjectionProgress{Stage: "adapter:neo4j", Action: "reuse", InputMS: 4, InputReused: true, ElapsedMS: 12.4, Rendered: 1, Reused: 43, SharedFiles: 2, Nodes: 74, Edges: 21, ReusedNodes: 74, ReusedEdges: 21, Calls: 1, PromptBytes: 900, ResponseBytes: 40}},
	}}
	m := &model{now: now, height: 28}
	m.surface.Root = defaultRoot()
	m.surface.Data = newData(s, Data{}, now)
	text := ansi.Strip(strings.Join(m.progress(118), "\n"))
	for _, want := range []string{"12.4 ms", "900 B in", "Inputs reused", "1 rendered", "43 reused", "2 files shared", "74/74 nodes reused", "21/21 edges reused"} {
		if !strings.Contains(text, want) {
			t.Fatal(want, text)
		}
	}
}

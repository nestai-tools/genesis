package watchui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/nestai-tools/genesis/analysis"
)

func TestOfflinePanelAndFlow(t *testing.T) {
	for _, phase := range []string{"offline", "deferred"} {
		s := fixture(1)
		s.IndexPhase = phase
		s.Progress = &analysis.Progress{Stage: "project.indexes", Phase: "complete"}
		m := &model{ctx: t.Context(), width: 120, height: 32}
		m.Update(snapshot{state: s, changed: true})
		if rows := strings.Join(m.panel("progress", 116), "\n"); !strings.Contains(rows, phase) || !strings.Contains(rows, "genesis services start") {
			t.Fatal(rows)
		}
		for _, step := range pipeline(s) {
			if step.action == "project.indexes" && step.state == "done" {
				t.Fatal(step)
			}
		}
	}
}

func TestRecipeFollowsKnowledgePublication(t *testing.T) {
	s := fixture(1)
	s.Progress = nil
	s.Next = &analysis.Step{Action: "knowledge.review"}
	s.Queue = []string{"knowledge.review", "project.knowledge", "project.build"}
	got := pipeline(s)
	if len(got) < 2 || got[len(got)-2].action != "project.knowledge" || got[len(got)-1].action != "project.build" {
		t.Fatal(got)
	}
	s.Next = &analysis.Step{Action: "project.build", ID: "grants.form"}
	s.Queue = []string{"project.build"}
	for _, m := range pipeline(s) {
		if m.action == "project.build" && m.state == "next" && m.label == "Projections" {
			return
		}
	}
	t.Fatal("missing next projection stage")
}
func TestFlowKeyboardAndSelection(t *testing.T) {
	s := fixture(1)
	s.Progress = &analysis.Progress{Stage: "project.indexes", Phase: "complete"}
	s.IndexPhase = "draft"
	for i := range s.Documents {
		s.Documents[i].StructureSHA = "sha"
		s.Documents[i].Changes = []string{"draft"}
	}
	s.SchemaVersion = 1
	s.Next = &analysis.Step{Action: "schema.discover"}
	s.Queue = []string{s.Next.Action, "knowledge.review", "project.knowledge"}
	var launches int
	m := &model{ctx: t.Context(), width: 122, height: 24}
	m.opts.Controls = Controls{Provider: "codex", Workers: 16, RunNext: func(token string, workers int) error {
		if workers != 16 {
			t.Errorf("workers %d", workers)
		}
		launches++
		if token != s.NextToken() {
			t.Error(token)
		}
		return nil
	}}
	m.Update(snapshot{state: s, changed: true})
	key := func(k rune) tea.Cmd { _, cmd := m.Update(tea.KeyPressMsg{Code: k}); return cmd }
	screen := func() string { return ansi.Strip(m.screen()) }
	body := screen()
	for _, part := range []string{"FLOW", "✓ Extract", "› Fields", "○ Review", "codex ×16"} {
		if !strings.Contains(body, part) {
			t.Fatal(part, body)
		}
	}
	if strings.Index(body, "FLOW") >= strings.Index(body, "←→ steps") {
		t.Fatal(body)
	}
	key(tea.KeyEnter)
	if !m.detail || m.focus != "" {
		t.Fatal("lost document details")
	}
	key(tea.KeyRight)
	if m.focus != s.Next.Action || !strings.Contains(screen(), "Enter run once") {
		t.Fatal(screen())
	}
	key(tea.KeyRight)
	if m.focus != "knowledge.review" || key(tea.KeyEnter) != nil {
		t.Fatal("bypassed dependency")
	}
	key(tea.KeyLeft)
	cmd := key(tea.KeyEnter)
	if cmd == nil || !m.launching {
		t.Fatal("no launch")
	}
	key(tea.KeyRight)
	if key(tea.KeyEnter) != nil {
		t.Fatal("duplicate launch")
	}
	m.Update(cmd())
	if launches != 1 || m.launching {
		t.Fatal(launches)
	}
	s.Next = &analysis.Step{Action: "knowledge.review", ID: "other"}
	m.Update(snapshot{state: s, changed: true})
	if m.focus != "" {
		t.Fatal("kept changed selection")
	}
	key(tea.KeyRight)
	key(tea.KeyDown)
	if m.focus != "" || m.selected != 1 {
		t.Fatal(m.focus, m.selected)
	}
	m.width, m.height = 41, 13
	key(tea.KeyLeft)
	if !strings.Contains(screen(), "› Review") || len(strings.Split(screen(), "\n")) != 13 {
		t.Fatal(screen())
	}
}

func TestFlowReviewSeries(t *testing.T) {
	s := fixture(1)
	s.Progress = &analysis.Progress{Stage: "project.indexes", Phase: "complete"}
	s.Next = &analysis.Step{Action: "knowledge.review", ID: "one", Change: "a"}
	s.Queue = []string{"knowledge.review", "project.knowledge"}
	s.Pending, s.ReviewCount, s.IndexBackend = 15, 14, "neo4j"
	m := &model{ctx: t.Context(), width: 120, height: 24}
	calls := 0
	m.opts.Controls = Controls{Provider: "codex", Workers: 4,
		RunNext: func(string, int) error { t.Fatal("launched a single step"); return nil },
		RunReviews: func(token string, workers int) error {
			if token != s.NextToken() || workers != 4 {
				t.Error(token, workers)
			}
			calls++
			return nil
		},
	}
	m.Update(snapshot{state: s, changed: true})
	key := func(k rune) tea.Cmd { _, cmd := m.Update(tea.KeyPressMsg{Code: k}); return cmd }
	key(tea.KeyRight)
	screen := ansi.Strip(m.screen())
	if !strings.Contains(screen, "Review ×14") || !strings.Contains(screen, "Enter approve 14") || strings.Contains(screen, "refresh indexes") {
		t.Fatal(screen)
	}
	m.height = 10
	if key(tea.KeyEnter) != nil || calls != 0 {
		t.Fatal("approved hidden scope")
	}
	m.height = 24
	s.ReviewCount = 13
	m.Update(snapshot{state: s, changed: true})
	if m.focus != "" {
		t.Fatal("stale series selection")
	}
	key(tea.KeyRight)
	cmd := key(tea.KeyEnter)
	if cmd == nil {
		t.Fatal("series not launched")
	}
	m.Update(cmd())
	if calls != 1 {
		t.Fatal("launch count", calls)
	}
	p := &analysis.Progress{Phase: "running", Stage: "project.indexes", ReviewNumber: 2, ReviewTotal: 13, Tasks: []analysis.TaskProgress{{Indexing: analysis.IndexProgress{Phase: "graph"}}}}
	if !strings.Contains(progressStage(p), "Review 2/13 · Graph") {
		t.Fatal(progressStage(p))
	}
	s.Progress = p
	p.Phase = "stopped"
	m.Update(snapshot{state: s, changed: true})
	if !m.currentStep() {
		t.Fatal("cannot restart remaining reviews")
	}
}

func TestFlowRetryOptionalBlocked(t *testing.T) {
	s := fixture(1)
	s.Next, s.Queue, s.Pending, s.Status = nil, nil, 0, "ready"
	s.Progress = &analysis.Progress{RunID: "first", Phase: "blocked", Stage: "knowledge.temporal-discovery", Model: &analysis.Settings{Provider: "codex", Model: "example"}, Tasks: []analysis.TaskProgress{{Total: 733, Done: 732, Blocked: []analysis.BlockedBatch{{Batch: 451, Attempts: 2}}}}}
	calls := 0
	m := &model{ctx: t.Context(), width: 108, height: 24}
	m.opts.Controls = Controls{RetryBlocked: func(id string, workers int) error {
		if id != "second" {
			t.Error(id)
		}
		calls++
		return nil
	}}
	m.Update(snapshot{state: s, changed: true})
	key := func(k rune) tea.Cmd { _, cmd := m.Update(tea.KeyPressMsg{Code: k}); return cmd }
	if !strings.Contains(ansi.Strip(m.screen()), "r retry blocked") {
		t.Fatal(m.screen())
	}
	key('b')
	if key('r') != nil || m.batchView || !strings.Contains(ansi.Strip(m.screen()), "Enter retry blocked") {
		t.Fatal(m.screen())
	}
	changed := *s.Progress
	changed.RunID = "second"
	s.Progress = &changed
	m.Update(snapshot{state: s, changed: true})
	if m.focus != "" || key(tea.KeyEnter) != nil {
		t.Fatal("retried a replaced run")
	}
	key(tea.KeyLeft)
	cmd := key(tea.KeyEnter)
	if cmd == nil || key('r') != nil || key(tea.KeyEnter) != nil {
		t.Fatal(m.screen())
	}
	m.Update(cmd())
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestFlowControlsActiveRun(t *testing.T) {
	s := fixture(1)
	s.Progress.Mode = "continuous"
	s.Next = &analysis.Step{Action: "analyze.structure"}
	var actions []bool
	m := &model{ctx: t.Context(), width: 106, height: 24}
	m.opts.Controls = Controls{RunNext: func(string, int) error { t.Fatal("concurrent launch"); return nil }, Pause: func(id string, paused bool) error {
		if id != s.Progress.RunID {
			t.Error(id)
		}
		actions = append(actions, paused)
		return nil
	}}
	m.Update(snapshot{state: s, changed: true})
	key := func(k rune) tea.Cmd { _, cmd := m.Update(tea.KeyPressMsg{Code: k}); return cmd }
	key(tea.KeyLeft)
	if key(tea.KeyEnter) != nil || key('r') != nil || !strings.Contains(ansi.Strip(m.screen()), "Continuous") {
		t.Fatal(m.screen())
	}
	cmd := key('p')
	if cmd == nil || key('p') != nil {
		t.Fatal("pause key")
	}
	m.Update(cmd())
	paused := *s.Progress
	paused.Phase = "paused"
	s.Progress = &paused
	m.Update(snapshot{state: s, changed: true})
	if key(tea.KeyEnter) != nil || key('p') != nil || !strings.Contains(ansi.Strip(m.screen()), "r resume") {
		t.Fatal(m.screen())
	}
	cmd = key('r')
	if cmd == nil {
		t.Fatal("resume key")
	}
	m.Update(cmd())
	if len(actions) != 2 || !actions[0] || actions[1] {
		t.Fatal(actions)
	}
}

func TestGraphIsFinalMilestone(t *testing.T) {
	for _, state := range []string{"running", "complete"} {
		s := fixture(1)
		s.Next = nil
		s.Queue = []string{"project.knowledge", "project.build"}
		s.IndexPhase = "accepted"
		s.Progress = &analysis.Progress{Stage: "project.indexes", Phase: state}
		got := pipeline(s)
		if len(got) < 3 || got[len(got)-1].action != "project.indexes" || got[len(got)-2].action != "project.build" {
			t.Fatal(got)
		}
	}
}

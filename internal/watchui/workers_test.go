package watchui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/nestai-tools/genesis/analysis"
)

func TestWorkerSelector(t *testing.T) {
	s := fixture(1)
	s.Progress = nil
	s.Next = &analysis.Step{Action: "analyze.structure"}
	m := &model{ctx: t.Context(), width: 110, height: 24}
	var launched int
	m.opts.Controls = Controls{Workers: 1, Provider: "codex",
		SetWorkers: func(string, int) error { t.Error("idle selection changed a run"); return nil },
		RunNext:    func(_ string, n int) error { launched = n; return nil },
	}
	m.Update(snapshot{state: s, changed: true})
	key := func(k rune) tea.Cmd { _, cmd := m.Update(tea.KeyPressMsg{Code: k}); return cmd }
	plain := func() string { return ansi.Strip(m.screen()) }
	body := plain()
	if !strings.Contains(body, "[1]") || !strings.Contains(body, "NEXT") || strings.Index(body, "WORKERS") < 0 || strings.Index(body, "WORKERS") > strings.Index(body, "FLOW") {
		t.Fatal(body)
	}
	key('-')
	for _, n := range []int{2, 4, 6, 8, 10, 12, 16, 24, 32, 32} {
		if key('+') != nil || m.workerLimit() != n {
			t.Fatal(n, plain())
		}
	}
	key(tea.KeyRight)
	key('-')
	if m.focus != s.Next.Action || !strings.Contains(plain(), "codex ×24") {
		t.Fatal(plain())
	}
	cmd := key(tea.KeyEnter)
	if cmd == nil {
		t.Fatal(plain())
	}
	m.Update(cmd())
	if launched != 24 {
		t.Fatal(launched)
	}
	s.Progress = &analysis.Progress{RunID: "blocked", Stage: "knowledge.temporal-discovery", Phase: "blocked", Model: &analysis.Settings{Provider: "codex"}, Tasks: []analysis.TaskProgress{{Blocked: []analysis.BlockedBatch{{Batch: 2}}}}}
	s.Next = nil
	m.opts.Controls.RetryBlocked = func(_ string, n int) error { launched = n; return nil }
	m.Update(snapshot{state: s, changed: true})
	key('r')
	key('-')
	cmd = key(tea.KeyEnter)
	if cmd == nil {
		t.Fatal(plain())
	}
	m.Update(cmd())
	if launched != 16 {
		t.Fatal(launched)
	}
}

func TestWorkerLimitSyncAndRapidChanges(t *testing.T) {
	s := fixture(2)
	s.Progress.WorkerControl = true
	s.Progress.Model = &analysis.Settings{Provider: "codex"}
	s.Progress.Workers = 3
	m := &model{ctx: t.Context(), width: 102, height: 25}
	var calls []int
	m.opts.Controls = Controls{Workers: 16, SetWorkers: func(id string, n int) error {
		if id != "hidden-run" {
			t.Error(id)
		}
		calls = append(calls, n)
		return nil
	}}
	refresh := func(n int, phase string) {
		p := *s.Progress
		p.Workers, p.Phase = n, phase
		s.Progress = &p
		m.Update(snapshot{state: s, changed: true})
	}
	key := func(k rune) tea.Cmd { _, cmd := m.Update(tea.KeyPressMsg{Code: k}); return cmd }
	plain := func() string { return ansi.Strip(m.screen()) }
	refresh(3, "running")
	if !strings.Contains(plain(), "[3]") || len(calls) != 0 || !strings.Contains(plain(), "LIVE") {
		t.Fatal(plain())
	}
	first := key('+')
	if first == nil || key('=') != nil || key('+') != nil || m.workerLimit() != 8 || !strings.Contains(plain(), "APPLYING") {
		t.Fatal(plain())
	}
	_, last := m.Update(first())
	if last == nil {
		t.Fatal("lost worker selection")
	}
	m.Update(last())
	if !slices.Equal(calls, []int{4, 8}) {
		t.Fatal(calls)
	}
	refresh(8, "paused")
	if strings.Contains(plain(), "APPLYING") || !strings.Contains(plain(), "[8]") {
		t.Fatal(plain())
	}
	refresh(24, "running")
	if m.workerLimit() != 24 {
		t.Fatal(plain())
	}
	for _, width := range []int{34, 44, 55, 80, 108} {
		m.width = width
		row := ansi.Strip(m.workerRow(width - 2))
		if !strings.Contains(row, "[24]") || !strings.Contains(row, "+") || ansi.StringWidth(row) > width-2 {
			t.Fatal(row)
		}
	}
	m.width = 110
	m.opts.Controls.SetWorkers = func(string, int) error { return errors.New("run changed") }
	m.Update(key('-')())
	if m.workerLimit() != 24 || !strings.Contains(plain(), "run changed") {
		t.Fatal(plain())
	}
	refresh(24, "complete")
	if m.workerLimit() != 8 {
		t.Fatal("lost local step preference")
	}
}

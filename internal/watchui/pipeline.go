package watchui

import (
	"fmt"
	"slices"
	"strings"

	lg "charm.land/lipgloss/v2"
	"github.com/nestai-tools/genesis/analysis"
)

// Execution controls belong to the terminal, outside the agent-composed
// component tree. The only runnable action comes from the current plan.
type Controls struct {
	RunNext      func(token string, workers int) error
	RunReviews   func(token string, workers int) error
	RetryBlocked func(runID string, workers int) error
	SetWorkers   func(runID string, workers int) error
	Pause        func(runID string, paused bool) error
	Provider     string
	Workers      int
}

type milestone struct {
	action, label, state string
}

func stageLabel(action string) string {
	switch action {
	case "sources":
		return "Files"
	case "analyze.structure":
		return "Structure"
	case "analyze.media":
		return "Media"
	case "project.markdown":
		return "Markdown"
	case "schema.discover":
		return "Scan"
	case "schema.review":
		return "Schema"
	case "schema.enrich":
		return "Enrich"
	case "analyze.knowledge":
		return "Extract"
	case "knowledge.review":
		return "Review"
	case "knowledge.discover":
		return "Relations"
	case "knowledge.structural-discovery":
		return "Hierarchy"
	case "knowledge.temporal":
		return "Temporal"
	case "knowledge.temporal-discovery":
		return "Time links"
	case "knowledge.crosscheck":
		return "Cross-check"
	case "knowledge.verify":
		return "Verify"
	case "knowledge.reconcile":
		return "Reconcile"
	case "knowledge.delta":
		return "Delta"
	case "project.indexes":
		return "Graph"
	case "project.knowledge":
		return "Publish"
	case "project.build":
		return "Projections"
	}
	return stageName(action)
}

// Rebuild from published milestones and the live queue, not the last run's
// percentage. A second schema scan can legitimately follow extraction.
func pipeline(s analysis.WorkspaceStatus) []milestone {
	p := s.Progress
	next, active := "", ""
	if s.Next != nil {
		next = s.Next.Action
	}
	if p.Active() || p != nil && !workspaceReady(s) && (p.Phase == "blocked" || p.Phase == "failed" || p.Phase == "stopped" || p.Phase == "stale") {
		active = p.Stage
	}
	var out []milestone
	seen := map[string]bool{}
	add := func(a, state string) {
		if a == "" || seen[a] {
			return
		}
		seen[a] = true
		label := stageLabel(a)
		if a == "schema.discover" && seen["analyze.knowledge"] {
			label = "Fields"
		}
		if a == next {
			state = "next"
		}
		if a == active {
			state = p.Phase
		}
		out = append(out, milestone{a, label, state})
	}
	if len(s.Documents) > 0 {
		add("sources", "done")
	}
	text, structured, extracted, accepted := 0, 0, 0, 0
	for _, d := range s.Documents {
		if d.Blocks == 0 {
			continue
		}
		text++
		if d.StructureSHA != "" {
			structured++
		}
		if d.KnowledgeRevision == d.Revision && d.Revision > 0 {
			accepted++
		}
		if len(d.Changes) > 0 || d.KnowledgeRevision == d.Revision && d.Revision > 0 {
			extracted++
		}
	}
	if text > 0 && structured == text {
		add("analyze.structure", "done")
	}
	if s.SchemaVersion > 0 && extracted > 0 && s.SchemaPending == 0 && !s.SchemaGlobalPending && next != "schema.review" && active != "schema.review" {
		add("schema.review", "done")
	}
	if text > 0 && extracted == text {
		add("analyze.knowledge", "done")
	}
	if text > 0 && accepted == text && extracted == accepted && !slices.Contains(s.Queue, "knowledge.review") {
		add("knowledge.review", "done")
	}
	if s.Discovery != "" {
		add("knowledge.discover", "done")
	}
	if s.StructuralDiscovery != "" && s.StructuralFindings["global_pending"] == 0 {
		add("knowledge.structural-discovery", "done")
	}
	if s.Temporal != "" {
		add("knowledge.temporal", "done")
	}
	if s.TemporalDiscovery != "" {
		add("knowledge.temporal-discovery", "done")
	}
	if s.Reconcile != "" {
		add("knowledge.reconcile", "done")
	}
	if p != nil && p.Stage != "project.indexes" && p.Phase == "complete" && p.Stage != "" && p.Stage != next && !slices.Contains(s.Queue, p.Stage) {
		add(p.Stage, "done")
	}
	if active != "project.indexes" {
		add(active, "running")
	}
	if next != "project.indexes" {
		add(next, "next")
	}
	for _, a := range s.Queue {
		if a != "project.knowledge" && a != "project.build" && a != "project.indexes" {
			add(a, "waiting")
		}
	}
	// Discovery and temporal groups can only be planned once review finishes.
	if text > 0 && accepted < text && next != "" {
		add("knowledge.discover", "later")
		add("knowledge.temporal", "later")
	}
	if slices.Contains(s.Queue, "project.knowledge") {
		add("project.knowledge", "waiting")
	} else if s.Projections != nil && s.Pending == 0 {
		add("project.knowledge", "done")
	}
	if slices.Contains(s.Queue, "project.build") {
		add("project.build", "waiting")
	}
	switch {
	case active == "project.indexes", next == "project.indexes", slices.Contains(s.Queue, "project.indexes"):
		add("project.indexes", "waiting")
	case s.IndexPhase != "" && s.IndexPhase != "pending" && s.IndexPhase != "deferred" && s.IndexPhase != "offline":
		add("project.indexes", "done")
	}
	return out
}

func (m *model) position(stages []milestone) int {
	if m.focus != "" {
		for i, s := range stages {
			if s.action == m.focus {
				return i
			}
		}
	}
	p := m.surface.Data.State.Progress
	if p.Active() {
		for i, s := range stages {
			if s.action == p.Stage {
				return i
			}
		}
	}
	for i, s := range stages {
		if s.state == "next" || s.state == "blocked" || s.state == "failed" || s.state == "stopped" {
			return i
		}
	}
	return max(0, len(stages)-1)
}

func (m *model) selectStage(delta int) {
	if m.height < 10 || m.width < 34 {
		return
	}
	stages := pipeline(m.surface.Data.State)
	if len(stages) == 0 {
		return
	}
	i := m.position(stages)
	if m.focus != "" {
		i = max(0, min(i+delta, len(stages)-1))
	}
	m.focus = stages[i].action
	m.note = ""
}

func (m *model) currentStep() bool {
	s := m.surface.Data.State
	p := s.Progress
	if m.height < 10 || m.width < 34 || s.Next == nil || p.Active() || m.launching || m.opts.Controls.RunNext == nil {
		return false
	}
	// A series must show its scope before Enter can approve multiple documents.
	if m.reviewSeries() && m.height < 12 {
		return false
	}
	if p == nil || p.Phase == "complete" || p.Phase == "partial" {
		return true
	}
	return p.ReviewTotal > 0 && (p.Phase == "stopped" || p.Phase == "failed") &&
		(s.Next.Action == "knowledge.review" || s.Next.Action == "project.indexes")
}

func (m *model) reviewSeries() bool {
	s := m.surface.Data.State
	return s.Next != nil && s.Next.Action == "knowledge.review" && s.ReviewCount > 0 && m.opts.Controls.RunReviews != nil
}

func (m *model) canRetry() bool {
	return m.height >= 12 && m.width >= 34 && !m.launching && m.opts.Controls.RetryBlocked != nil && m.surface.Data.State.Progress.CanRetryTimeDiscovery()
}

func (m *model) pipelineRows(width int) []string {
	var rows []string
	if m.showWorkerLimit() {
		rows = append(rows, m.workerRow(width))
	}
	return append(rows, m.flowRows(width)...)
}

func (m *model) flowRows(width int) []string {
	if m.height < 10 || m.batchView {
		return nil
	}
	s := m.surface.Data.State
	stages := pipeline(s)
	if len(stages) == 0 {
		return nil
	}
	selected := m.position(stages)
	tiles := make([]string, len(stages))
	for i, x := range stages {
		icon, style := "○", muted
		switch x.state {
		case "done":
			icon, style = "✓", mint
		case "running", "checking":
			icon, style = "▶", mint
		case "paused", "pausing":
			icon, style = "Ⅱ", amber
		case "failed", "blocked", "stale", "stopped":
			icon, style = "!", amber
		case "next":
			icon, style = "›", blue
		case "later":
			icon = "·"
		}
		if i == selected && m.focus != "" {
			style = style.Reverse(true).Bold(true)
		}
		tiles[i] = style.Render(" " + icon + " " + x.label + " ")
	}
	header := blue.Render("FLOW") + "  "
	sep := faint.Render("─")
	lo, hi := selected, selected+1
	// Keep the selected step visible even on narrow terminals.
	budget := width - lg.Width(header) - lg.Width(tiles[selected]) - 4
	for left, right := true, true; left || right; {
		if lo > 0 && left && lg.Width(tiles[lo-1])+1 <= budget {
			lo--
			budget -= lg.Width(tiles[lo]) + 1
		} else {
			left = false
		}
		if hi < len(tiles) && right && lg.Width(tiles[hi])+1 <= budget {
			budget -= lg.Width(tiles[hi]) + 1
			hi++
		} else {
			right = false
		}
	}
	if lo > 0 {
		header += muted.Render("‹ ")
	}
	bar := header + strings.Join(tiles[lo:hi], sep)
	if hi < len(stages) {
		bar += muted.Render(" ›")
	}
	rows := []string{cut(bar, width)}
	if m.height < 12 {
		return rows
	}
	x := stages[selected]
	title := stageName(x.action)
	if x.action == "sources" {
		title = "Source documents"
	}
	hint := muted.Render("←/→ inspect")
	desc := clean(x.state) + " · " + title
	switch {
	case m.launching && !s.Progress.Active():
		desc = "Starting step…"
	case m.canRetry() && x.action == s.Progress.Stage:
		task := s.Progress.Tasks[0]
		desc = fmt.Sprintf("%d blocked · %d/%d validated · %s", len(task.Blocked), task.Done, task.Total, clean(s.Progress.ModelLabel()))
		hint = amber.Render("r select retry")
		if m.focus == x.action {
			hint = amber.Render("Enter retry blocked")
		}
	case s.Progress.Active() && x.action == s.Progress.Stage:
		mode := "Single step"
		if s.Progress.Mode == "continuous" {
			mode = "Continuous"
		} else if s.Progress.Mode == "until" {
			mode = "Limited run"
		} else if s.Progress.ReviewTotal > 0 {
			mode = fmt.Sprintf("Review %d/%d", s.Progress.ReviewNumber, s.Progress.ReviewTotal)
		}
		desc = mode + " · " + title
		if s.Progress.Phase == "pausing" {
			desc = "Pausing · finishing active work"
		}
		if s.Progress.Phase == "paused" {
			desc = "Paused · " + title
		}
		if m.canPause() {
			hint = m.pauseHint()
		}
	case s.Next != nil && x.action == s.Next.Action && m.currentStep():
		desc = "Next · " + title
		if m.reviewSeries() {
			desc = fmt.Sprintf("Review ×%d · Auto-approve", s.ReviewCount)
		} else if x.action == "knowledge.review" {
			desc = "Next · Auto-review and approve"
		}
		if !m.reviewSeries() && s.Next.ID != "" && x.action != "analyze.structure" && x.action != "analyze.knowledge" {
			desc += " · " + clean(s.Next.ID)
		}
		if !strings.HasPrefix(x.action, "project.") && m.opts.Controls.Provider != "" {
			desc += fmt.Sprintf(" · %s ×%d", clean(m.opts.Controls.Provider), max(1, m.opts.Controls.Workers))
		}
		if m.focus != "" && m.reviewSeries() {
			hint = mint.Render(fmt.Sprintf("Enter approve %d", s.ReviewCount))
		} else if m.focus != "" {
			hint = mint.Render("Enter run once")
		} else {
			hint = blue.Render("←/→ select step")
		}
	case x.state == "later":
		desc = "After review · " + title + " if applicable"
	case x.state == "waiting" || x.state == "next":
		desc = "Queued · " + title
	case x.state == "done":
		desc = "Completed · " + title
	}
	return append(rows, pair(cut(desc, max(1, width-lg.Width(hint)-2)), hint, width))
}

func (m *model) canPause() bool {
	p := m.surface.Data.State.Progress
	return p.Active() && p.Mode != "" && m.opts.Controls.Pause != nil
}
func (m *model) pauseHint() string {
	p := m.surface.Data.State.Progress
	if p != nil && (p.Phase == "paused" || p.Phase == "pausing") {
		return mint.Render("r resume")
	}
	return amber.Render("p pause")
}

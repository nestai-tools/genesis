package watchui

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	lg "charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/nestai-tools/genesis/analysis"
)

var (
	mint  = lg.NewStyle().Foreground(lg.Color("#38CCAF")).Bold(true)
	blue  = lg.NewStyle().Foreground(lg.Color("#76A9FF")).Bold(true)
	muted = lg.NewStyle().Foreground(lg.Color("#8595AC"))
	faint = lg.NewStyle().Foreground(lg.Color("#495C76"))
	amber = lg.NewStyle().Foreground(lg.Color("#EFB05B")).Bold(true)
	bold  = lg.NewStyle().Bold(true)
)

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, s)
}
func cut(s string, n int) string {
	if n <= 0 {
		return ""
	}
	return ansi.Truncate(s, n, "…")
}
func pad(s string, n int) string {
	s = cut(s, n)
	return s + strings.Repeat(" ", max(0, n-lg.Width(s)))
}
func pair(l, r string, w int) string {
	if w < lg.Width(r)+8 {
		return cut(l, w)
	}
	return pad(l, w-lg.Width(r)-1) + " " + r
}
func stageName(action string) string {
	switch action {
	case "analyze.structure":
		return "Structure analysis"
	case "analyze.media":
		return "Media analysis"
	case "analyze.knowledge":
		return "Knowledge extraction"
	case "knowledge.verify":
		return "Verify cross-check additions"
	case "knowledge.crosscheck":
		return "Cross-check"
	case "project.indexes":
		return "Neo4j graph"
	case "knowledge.structural-discovery":
		return "Structural discovery + review"
	case "knowledge.temporal-discovery":
		return "Temporal discovery + review"
	case "knowledge.temporal":
		return "Temporal analysis + review"
	case "knowledge.reconcile":
		return "Reconcile sources"
	case "schema.discover":
		return "Schema discovery"
	case "schema.review":
		return "Schema review"
	case "schema.enrich":
		return "Schema enrichment"
	case "knowledge.discover":
		return "Relation discovery + review"
	case "knowledge.delta":
		return "Revision comparison"
	case "knowledge.review":
		return "Identity review"
	case "project.markdown":
		return "Markdown publication"
	case "project.knowledge":
		return "Knowledge publication"
	case "project.build":
		return "Projection build"
	case "process":
		return "Processing"
	default:
		return clean(action)
	}
}

func progressStage(p *analysis.Progress) string {
	if p.ReviewTotal > 0 {
		label := fmt.Sprintf("Review %d/%d", p.ReviewNumber, p.ReviewTotal)
		if x := p.IndexBuild(); x != nil {
			return label + " · Graph · " + IndexPhase(x.Phase)
		}
		if p.MergeReview() != nil {
			return label + " · Merge checks"
		}
		if len(p.Tasks) == 1 && p.Tasks[0].ID != "" {
			return label + " · " + clean(p.Tasks[0].ID)
		}
		return label
	}
	if x := p.IndexBuild(); x != nil {
		return IndexPhase(x.Phase)
	}
	if p.Stage == "knowledge.structural-discovery" && len(p.Tasks) == 1 {
		d := p.Tasks[0].Synthesis
		if d.GlobalChanges > 0 {
			return fmt.Sprintf("Hierarchy verification · %d changes", d.GlobalChanges)
		}
		if d.GlobalItems > 0 {
			return fmt.Sprintf("Global hierarchy review · %d items", d.GlobalItems)
		}
	}
	if len(p.Tasks) == 1 && p.Tasks[0].GlobalTypes > 0 {
		return fmt.Sprintf("Global schema review · %d types", p.Tasks[0].GlobalTypes)
	}
	if p.MergeReview() != nil {
		return "Identity review · merge checks"
	}
	return stageName(p.Stage)
}

func progressBox(width int, rows []string) []string {
	border := lg.NewStyle().Border(lg.RoundedBorder()).BorderForeground(lg.Color("#489F9E")).Padding(0, 1).Width(width)
	return strings.Split(border.Render(strings.Join(rows, "\n")), "\n")
}

func readyRows(s analysis.WorkspaceStatus, w int) []string {
	docs := fmt.Sprintf("%d documents", len(s.Documents))
	if len(s.Documents) == 1 {
		docs = "1 document"
	}
	rows := []string{
		pair(bold.Render("Workspace ready"), mint.Render("● READY"), w),
		ansi.Wrap(docs+muted.Render(" · ")+"0 pending steps", w, ""),
	}
	plan := s.Projections
	if plan != nil && plan.Snapshot != "" && len(plan.Changed) == 0 && len(plan.Removed) == 0 &&
		(s.IndexPhase == "" || s.IndexPhase == "accepted") {
		rows = append(rows, mint.Render("All projections up to date"))
	}
	if p := s.Progress; p != nil {
		last := "Last run · " + progressStage(p) + " · " + clean(p.Phase)
		rows = append(rows, muted.Render(ansi.Wrap(last, w, "")))
	}
	return rows
}

func (m *model) progress(width int) []string {
	s := m.surface.Data.State
	t := m.surface.Data.Batches
	p := s.Progress
	w := width - 4
	if workspaceReady(s) {
		if p == nil || !m.batchView && p.Stage != "project.build" {
			return progressBox(width, readyRows(s, w))
		}
		t = totals(p)
	}
	phase, stage := s.Status, "Workspace"
	if s.Next != nil {
		stage = "Next · " + stageName(s.Next.Action)
	}
	if p != nil {
		phase, stage = p.Phase, progressStage(p)
		if !p.Active() {
			stage = "Last run · " + stage
		}
	}
	color := mint
	switch phase {
	case "failed", "blocked", "stale", "stopped", "partial", "paused", "pausing":
		color = amber
	}
	heading := bold.Render(stage)
	if p != nil && p.Model != nil {
		model := "  ·  " + clean(p.ModelLabel())
		if lg.Width(heading)+lg.Width(model)+len(phase)+5 <= w {
			heading += muted.Render(model)
		}
	}
	title := pair(heading, color.Render("● "+strings.ToUpper(clean(phase))), w)
	rows := []string{title}
	summary := fmt.Sprintf("%d documents", len(s.Documents))
	if p != nil {
		summary = fmt.Sprintf("%d validated batches", t.Done)
		if p.PlanningBatches {
			summary = "Batch plan · " + BatchPlanSummary(p)
		} else if p.Stage == "project.build" {
			summary = fmt.Sprintf("%d / %d stages", t.Done, t.Total)
		} else if x := p.IndexBuild(); x != nil {
			summary = "Neo4j"
			if x.Phase == "graph" {
				done, total := x.Nodes+x.Edges, x.TotalNodes+x.TotalEdges
				if total > 0 {
					summary = mint.Render(fmt.Sprintf("%.1f%%", 100*float64(done)/float64(total))) + "  graph records"
				}
			}
		} else if task := p.MergeReview(); task != nil {
			if r := task.Review; r.RecheckWorkers > 0 && r.Candidates > 0 {
				summary = mint.Render(fmt.Sprintf("%.1f%%", 100*float64(r.Resolved)/float64(r.Candidates))) + fmt.Sprintf("  %d/%d identities resolved · %d rechecked", r.Resolved, r.Candidates, task.Rechecked())
			} else {
				summary = mint.Render(fmt.Sprintf("%d rechecked", task.Rechecked())) + fmt.Sprintf(" · %d initial batches done", task.Total-task.Review.Rechecks)
			}
		} else if t.Total > 0 {
			summary = mint.Render(fmt.Sprintf("%.1f%%", 100*float64(t.Done)/float64(t.Total))) + fmt.Sprintf("  %d / %d batches", t.Done, t.Total)
		}
		if t.Reused > 0 {
			summary += muted.Render(fmt.Sprintf(" · %d reused", t.Reused))
		}
		if t.Drafts > 0 {
			summary += muted.Render(fmt.Sprintf(" · %d drafts", t.Drafts))
		}
	}
	rows = append(rows, pair(summary, blue.Render(m.surface.Highlight()), w))
	if x := p.IndexBuild(); x != nil {
		for _, line := range IndexDetails(*x) {
			rows = append(rows, strings.Split(ansi.Wrap(line, w, ""), "\n")...)
		}
	}
	if p != nil && p.Stage == "project.build" {
		for _, task := range p.Tasks {
			for _, line := range ProjectionDetails(task.Projection) {
				rows = append(rows, strings.Split(ansi.Wrap(line, w, ""), "\n")...)
			}
		}
	}
	rows = append(rows, m.timingRows(w)...)
	updatedRow := len(rows) - 1
	showBatches := (p == nil || p.Stage != "project.build") && (p.IndexBuild() == nil || m.batchView)
	if p != nil && showBatches && (t.Total > 0 || p.MergeReview() != nil) {
		batches := m.batchMap(p, w)
		if p.Workers > 0 && p.IndexBuild() == nil && len(batches) > 0 {
			updatedRow = len(rows)
		}
		rows = append(rows, batches...)
	} else if m.batchView && p.IndexBuild() == nil && (p == nil || !p.PlanningBatches) {
		rows = append(rows, muted.Render("Waiting for a batch plan…"))
	}
	if p != nil && m.surface.Root.Density != "compact" && !m.batchView {
		age := max(time.Duration(0), m.now.Sub(p.Updated).Truncate(time.Second))
		stamp := muted.Render("Updated " + p.Updated.Local().Format("15:04:05") + " · " + age.String() + " ago")
		if lg.Width(rows[updatedRow])+lg.Width(stamp)+4 <= w {
			rows[updatedRow] = pair(rows[updatedRow], stamp, w)
		} else {
			rows = append(rows, cut(stamp, w))
		}
	}
	return progressBox(width, rows)
}

func (m *model) documents(w int) []string {
	s := m.surface.Data.State
	rows := []string{}
	count := len(s.Documents)
	if count == 0 {
		return []string{blue.Render("DOCUMENTS") + "  " + muted.Render("No sources yet")}
	}
	window := min(count, max(2, min(8, m.height/4)))
	start := max(0, min(m.selected-window/2, count-window))
	name := w - 51
	header := fmt.Sprintf("DOCUMENTS  %d", count)
	if count > window {
		header = fmt.Sprintf("DOCS  %d–%d / %d", start+1, start+window, count)
	}
	if w >= 64 {
		header = pad(blue.Render(header), name+2) + muted.Render("SOURCE   SECTIONS   KNOWLEDGE   STATUS")
	} else {
		header = blue.Render(header)
	}
	rows = append(rows, header)
	tasks := map[string]analysis.TaskProgress{}
	if p := dashboardProgress(s); p != nil {
		for _, t := range p.Tasks {
			if t.ID != "" {
				tasks[t.ID] = t
			}
		}
	}
	for i := start; i < start+window; i++ {
		doc := s.Documents[i]
		marker, id := "  ", clean(doc.ID)
		if i == m.selected {
			marker = mint.Render("› ")
			id = bold.Render(id)
		}
		rev := fmt.Sprintf("r%d", doc.Revision)
		knowledge := "–"
		if doc.KnowledgeRevision > 0 {
			knowledge = fmt.Sprintf("r%d", doc.KnowledgeRevision)
		}
		label := strings.ReplaceAll(clean(doc.Status), "_", " ")
		task, tracked := tasks[doc.ID]
		if tracked && s.Progress.PlanningBatches && task.Total == 0 {
			label = "awaiting plan"
		} else if tracked && !task.Finished && s.Progress.MergeReview() != nil {
			label = "checking merges"
		} else if tracked && task.Total > 0 && !task.Finished {
			label = fmt.Sprintf("%d/%d batches", task.Done, task.Total)
		}
		if doc.Status == "ready" || tracked && task.Finished {
			label = mint.Render(label)
		} else {
			label = muted.Render(label)
		}
		if w >= 64 {
			rows = append(rows, marker+pad(id, name)+pad(rev, 9)+pad(fmt.Sprint(doc.Sections), 11)+pad(knowledge, 12)+label)
		} else {
			rows = append(rows, pair(marker+id, rev+"  "+label, w))
		}
		if i == m.selected && m.detail {
			details := fmt.Sprintf("%d blocks · %d sections · knowledge %s", doc.Blocks, doc.Sections, knowledge)
			rows = append(rows, muted.Render("  "+details))
			if tracked {
				rows = append(rows, mint.Render(fmt.Sprintf("  %d drafts · %d reused batches", task.Sections, task.Reused)))
			}
			if c := doc.Extracted; c != (analysis.Counts{}) {
				rows = append(rows, metricsLine("  EXTRACTED", w, number(c.Artifacts)+" artifacts", number(c.Mentions)+" mentions", number(c.Assertions)+" assertions", number(c.Relations)+" relations", number(c.Evidence)+" evidence")...)
			}
			if len(doc.Tags) > 0 {
				rows = append(rows, muted.Render("  Tags  "+clean(strings.Join(doc.Tags, ", "))))
			}
		}
	}
	return rows
}

func metricsLine(title string, width int, values ...string) []string {
	line := blue.Render(title) + "  "
	indent := strings.Repeat(" ", len(title)+2)
	var rows []string
	for i, value := range values {
		if i > 0 {
			if lg.Width(line)+3+lg.Width(value) > width {
				rows = append(rows, line)
				line = indent
			} else {
				line += muted.Render(" · ")
			}
		}
		line += value
	}
	return append(rows, line)
}

func (m *model) panel(id string, w int) []string {
	s := m.surface.Data.State
	switch id {
	case "progress":
		rows := m.progress(w)
		if s.IndexPhase == "deferred" || s.IndexPhase == "offline" {
			rows = append(rows, amber.Render(cut("Neo4j "+s.IndexPhase+" · Markdown available · genesis services start", w)))
		}
		return rows
	case "documents":
		return m.documents(w)
	case "knowledge":
		s.Progress = dashboardProgress(s)
		if s.Extracted == (analysis.Counts{}) && s.Counts == (analysis.Counts{}) && (s.Progress == nil || s.Progress.Stage == "analyze.structure") {
			return []string{blue.Render("KNOWLEDGE") + "  " + muted.Render("Awaiting extraction")}
		}
		return KnowledgeRows(s, w, true)
	case "queue":
		return metricsLine("QUEUE", w, fmt.Sprintf("%d pending", s.Pending), fmt.Sprintf("%d skipped", s.Skipped), fmt.Sprintf("%d stale", len(s.Stale)), fmt.Sprintf("%d findings", s.Findings))
	case "activity":
		rows := []string{}
		limit := min(3, len(m.surface.Data.Activity))
		if m.surface.Root.Density == "compact" {
			limit = min(1, limit)
		}
		for i, e := range m.surface.Data.Activity[:limit] {
			title := "          "
			if i == 0 {
				title = blue.Render("ACTIVITY") + "  "
			}
			rows = append(rows, title+muted.Render(e.Time.Local().Format("15:04:05")+"  ")+clean(e.Text))
		}
		return rows
	}
	return nil
}

func (m *model) footer(w int) string {
	keys := []string{"b batches"}
	if slices.Contains(m.surface.Root.Children, "documents") && len(m.surface.Data.State.Documents) > 0 {
		keys = append(keys, "↑↓ select", "enter details")
	}
	keys = append(keys, "a AI layout")
	if m.busy || m.ai || m.note != "" {
		keys = append(keys, "l local")
	}
	keys = append(keys, "pgup/dn scroll", "q quit")
	if w < 86 {
		keys = []string{"b batches", "↑↓", "enter", "a AI", "l local", "pgup/dn", "q quit"}
	}
	if w < 55 {
		keys = []string{"b map", "↑↓", "enter", "a AI", "l", "q quit"}
	}
	if s := m.surface.Data.State; workspaceReady(s) && s.Progress != nil {
		keys[0] = "b last run"
	}
	if m.batchView {
		keys = []string{"b dashboard", "pgup/dn scroll", "q quit"}
		if w >= 66 {
			keys = []string{"b dashboard", "home map", "end details", "pgup/dn scroll", "q quit"}
		}
		if w < 38 {
			keys = []string{"b back", "pgup/dn", "q quit"}
		}
	}
	if !m.batchView && m.height >= 10 && len(m.surface.Data.State.Documents) > 0 {
		keys = append([]string{"←→ steps"}, keys...)
		if m.focus != "" {
			keys = []string{"←→ steps", "tab docs", "b batches", "a AI layout", "l local", "pgup/dn scroll", "q quit"}
			if w < 86 {
				keys = []string{"←→ steps", "tab docs", "b batches", "a AI", "l local", "pgup/dn", "q quit"}
			}
			if m.currentStep() && m.surface.Data.State.Next.Action == m.focus {
				keys = append([]string{"enter run"}, keys...)
			}
		}
	}
	if m.canRetry() {
		key := "r retry blocked"
		if m.focus == m.surface.Data.State.Progress.Stage {
			key = "enter retry blocked"
		}
		keys = append([]string{key}, keys...)
	}
	if m.canPause() {
		key := "p pause"
		if m.surface.Data.State.Progress.Phase != "running" {
			key = "r resume"
		}
		keys = append([]string{key}, keys...)
	}
	if w < 86 || lg.Width(strings.Join(keys, "  ")) > w {
		keys = append([]string{"q quit"}, slices.DeleteFunc(keys, func(k string) bool { return k == "q quit" })...)
	}
	// Keep shortcuts intact when the terminal is too narrow for the full menu.
	for len(keys) > 1 && lg.Width(strings.Join(keys, "  ")) > w {
		keys = keys[:len(keys)-1]
	}
	for i, k := range keys {
		key, label, _ := strings.Cut(k, " ")
		keys[i] = mint.Render(key)
		if label != "" {
			keys[i] += " " + muted.Render(label)
		}
	}
	return strings.Join(keys, "  ")
}

func (m *model) content(width int) ([]string, int) {
	var body []string
	panels := m.surface.Root.Children
	if m.batchView {
		panels = []string{"progress"}
	}
	for i, id := range panels {
		if i > 0 && m.height >= 26 && m.surface.Root.Density == "normal" {
			body = append(body, "")
		}
		body = append(body, m.panel(id, width)...)
	}
	available := m.height - 3 - len(m.pipelineRows(width))
	if m.note != "" {
		available--
	}
	return body, available
}

func (m *model) scroll(delta int) {
	if m.width < 34 || m.height < 7 || m.surface.Root.ID == "" {
		return
	}
	body, available := m.content(min(120, m.width-2))
	last := max(0, len(body)-available)
	m.offset = max(0, min(last, min(m.offset, last)+delta))
}

func (m *model) screen() string {
	width := min(120, max(1, m.width-2))
	height := m.height
	if width < 32 || height < 7 {
		return cut("Genesis · enlarge window · q quit", m.width)
	}
	if m.surface.Root.ID == "" {
		return mint.Render("  GENESIS") + "  Reading workspace…"
	}
	tag := "LOCAL"
	if m.ai {
		tag = "AI · " + clean(m.opts.Provider)
	}
	if m.busy {
		tag = "COMPOSING…"
	}
	left := mint.Render("◆ GENESIS") + muted.Render("  /  ") + bold.Render(clean(m.surface.Data.State.Workspace))
	right := muted.Render("A2UI 1.0  ") + blue.Render(tag)
	if width >= 64 {
		right += "   " + m.now.Local().Format("15:04:05")
	}
	body, available := m.content(width)
	offset := min(m.offset, max(0, len(body)-available))
	end := min(len(body), offset+available)
	rows := []string{pair(left, right, width)}
	rows = append(rows, body[offset:end]...)
	for len(rows) < available+1 {
		rows = append(rows, "")
	}
	if m.note != "" {
		rows = append(rows, amber.Render(m.note))
	}
	divider := faint.Render(strings.Repeat("─", width))
	if available < len(body) {
		pos := fmt.Sprintf(" %d–%d / %d ", offset+1, end, len(body))
		divider = faint.Render(strings.Repeat("─", max(0, width-lg.Width(pos)))) + muted.Render(pos)
	}
	rows = append(rows, m.pipelineRows(width)...)
	rows = append(rows, divider, m.footer(width))
	margin := strings.Repeat(" ", (m.width-width)/2)
	for i, line := range rows {
		rows[i] = margin + cut(line, width)
	}
	return strings.Join(rows, "\n")
}

func (m *model) View() tea.View {
	v := tea.NewView(m.screen())
	v.AltScreen = true
	return v
}

// ProjectionDetails is shared by the terminal dashboard and stream output.
func ProjectionDetails(x analysis.ProjectionProgress) []string {
	if x.Stage == "" {
		return nil
	}
	lines := []string{fmt.Sprintf("%s · %s · %.1f ms · %d AI calls · %d B in / %d B out", clean(x.Stage), clean(x.Action), x.ElapsedMS, x.Calls, x.PromptBytes, x.ResponseBytes)}
	if x.InputMS > 0 {
		action := "selected"
		if x.InputReused {
			action = "reused"
		}
		lines = append(lines, fmt.Sprintf("Inputs %s · %.1f ms · %d files shared", action, x.InputMS, x.SharedFiles))
	}
	if x.Rendered+x.Reused > 0 {
		lines = append(lines, fmt.Sprintf("Markdown · %d rendered · %d reused", x.Rendered, x.Reused))
	}
	if x.Nodes+x.Edges > 0 {
		lines = append(lines, fmt.Sprintf("Neo4j · %d/%d nodes reused · %d/%d edges reused", x.ReusedNodes, x.Nodes, x.ReusedEdges, x.Edges))
	}
	return lines
}

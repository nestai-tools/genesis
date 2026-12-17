package watchui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	lg "charm.land/lipgloss/v2"
	"github.com/nestai-tools/genesis/analysis"
)

var workerLimits = []int{1, 2, 4, 6, 8, 10, 12, 16, 24, 32}

type workerRequest struct {
	run     string
	target  int
	writing bool
	sent    time.Time
}
type workerReply struct {
	run   string
	limit int
	err   error
}

func (m *model) showWorkerLimit() bool {
	return m.width >= 34 && m.height >= 12 && m.opts.Controls.SetWorkers != nil
}

func (m *model) workerLimit() int {
	p := m.surface.Data.State.Progress
	if p.Active() && p.WorkerControl {
		if m.resize.run == p.RunID && m.resize.target != 0 {
			return m.resize.target
		}
		return max(1, p.Workers)
	}
	return max(1, m.opts.Controls.Workers)
}

func (m *model) adjustWorkers(direction int) tea.Cmd {
	p := m.surface.Data.State.Progress
	if !m.showWorkerLimit() || (m.launching && !p.Active()) {
		return nil
	}
	current := m.workerLimit()
	i, found := slices.BinarySearch(workerLimits, current)
	if direction < 0 {
		i--
	} else if found {
		i++
	}
	if i < 0 || i >= len(workerLimits) {
		return nil
	}
	n := workerLimits[i]
	m.note = ""
	if !p.Active() || !p.WorkerControl {
		m.opts.Controls.Workers = n
		return nil
	}
	m.resize.run = p.RunID
	m.resize.target = n
	if m.resize.writing {
		return nil
	}
	return m.sendWorkers()
}

// Serialize writes and coalesce repeated keys, so a slower earlier command
// cannot overwrite a later selection. The progress snapshot acknowledges it.
func (m *model) sendWorkers() tea.Cmd {
	m.resize.writing = true
	run, n, send := m.resize.run, m.resize.target, m.opts.Controls.SetWorkers
	return func() tea.Msg { return workerReply{run, n, send(run, n)} }
}

func (m *model) workerResult(v workerReply) tea.Cmd {
	if m.resize.run != v.run {
		return nil
	}
	if v.err != nil {
		m.note = clean(v.err.Error())
		m.resize = workerRequest{}
		return nil
	}
	if m.resize.target != v.limit {
		return m.sendWorkers()
	}
	m.resize.writing = false
	m.resize.sent = time.Now()
	m.opts.Controls.Workers = v.limit
	return nil
}

func (m *model) observeWorkers(p *analysis.Progress) {
	r := m.resize
	if r.run == "" {
		return
	}
	if !p.Active() || !p.WorkerControl || p.RunID != r.run {
		m.resize = workerRequest{}
		return
	}
	// A second dashboard may have changed the same run in the meantime.
	if !r.writing && (p.Workers == r.target || time.Since(r.sent) > 3*time.Second) {
		m.resize = workerRequest{}
	}
}

func (m *model) workerRow(width int) string {
	p := m.surface.Data.State.Progress
	n := m.workerLimit()
	label := muted.Render("NEXT")
	if p.Active() && p.WorkerControl {
		label = mint.Render("LIVE")
		if m.resize.target != 0 {
			label = amber.Render("APPLYING")
		} else if p.Phase == "paused" || p.Phase == "pausing" {
			label = amber.Render("PAUSED")
		} else if p.Model == nil {
			label = muted.Render("NEXT AI")
		}
	}
	heading := blue.Render("WORKERS") + "  "
	hint := label + "  " + mint.Render("− / +")
	if width >= 74 {
		hint += " " + muted.Render("adjust")
	}
	choices := workerLimits
	// A CLI can start at any integer between 1 and 32. Show it until the
	// operator picks a neighboring preset.
	if i, ok := slices.BinarySearch(choices, n); !ok {
		choices = slices.Insert(slices.Clone(choices), i, n)
	}
	selected := mint.Render(fmt.Sprintf("[%d]", n))
	items := make([]string, len(choices))
	for i, value := range choices {
		items[i] = muted.Render(" " + strconv.Itoa(value) + " ")
		if value == n {
			items[i] = selected
		}
	}
	gap := ""
	if width >= 78 {
		gap = " "
	}
	left := heading + strings.Join(items, gap)
	if lg.Width(left)+lg.Width(hint)+1 > width {
		left = heading + selected
	}
	if lg.Width(left)+lg.Width(hint)+1 > width {
		hint = label + " " + mint.Render("−/+")
	}
	return pair(left, hint, width)
}

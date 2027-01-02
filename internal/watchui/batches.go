package watchui

import (
	"fmt"
	"slices"
	"strings"

	lg "charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/nestai-tools/genesis/analysis"
)

// A retry waiting for a worker stays lit. Only a live retry blinks.
const liveRetry = 'R'

// The upper half of the glyph and a blank column between tiles let the
// terminal background show through, even for long runs of the same state.
const tileWidth = 2

func (m *model) tiles(dim bool) map[byte]string {
	if !m.colorTiles {
		t := map[byte]string{
			'q': "▁▁", 'c': "▃▃", 'd': "▅▅", 'r': "▇▇",
			'!': "↻ ", liveRetry: "↻ ", 'x': "××", 'b': "!!", 'm': "▂▂",
		}
		if dim {
			t['r'], t[liveRetry] = "  ", "  "
		}
		return t
	}
	fill := func(hex string) string {
		return lg.NewStyle().Foreground(lg.Color(hex)).Render("▄▄")
	}
	active, retry := "#FFD068", "#FF986B"
	if dim {
		active, retry = "#AC743E", "#AD5846"
	}
	return map[byte]string{
		'q': fill("#57556D"), 'c': fill("#9294ED"), 'd': fill("#3DDAB0"),
		'r': fill(active), '!': fill("#FF986B"), liveRetry: fill(retry),
		'x': fill("#FF5477"), 'b': fill("#EE7BDB"), 'm': fill("#68BBEB"),
	}
}

// Older supervisors expose only aggregate counts. Never invent individual
// worker positions for these runs.
func batchCells(t analysis.TaskProgress) string {
	if t.Total <= 0 || t.Total > 1_000_000 {
		return ""
	}
	if len(t.Cells) == t.Total && strings.Trim(t.Cells, "qrcd!xb") == "" {
		if len(t.Active) > 0 && strings.ContainsRune(t.Cells, '!') {
			cells := []byte(t.Cells)
			for _, worker := range t.Active {
				if i := worker.Batch - 1; i >= 0 && i < len(cells) && cells[i] == '!' {
					cells[i] = liveRetry
				}
			}
			return string(cells)
		}
		return t.Cells
	}
	done := max(0, min(t.Total, t.Done))
	reused := max(0, min(done, t.Reused))
	return strings.Repeat("c", reused) + strings.Repeat("d", done-reused) + strings.Repeat("q", t.Total-done)
}

func tileState(run string) byte {
	for _, c := range []byte{'x', 'b', liveRetry, '!', 'r'} {
		if strings.IndexByte(run, c) >= 0 {
			return c
		}
	}
	if strings.ContainsRune(run, 'q') {
		if strings.ContainsAny(run, "dc") {
			return 'm'
		}
		return 'q'
	}
	if strings.ContainsRune(run, 'd') {
		return 'd'
	}
	return 'c'
}

func tileColumns(width int) int {
	return max(1, (width+1)/(tileWidth+1))
}

func grid(cells string, tiles map[byte]string, columns, scale int, numbered bool) []string {
	var rows []string
	for start := 0; start < len(cells); start += columns * scale {
		var row strings.Builder
		if numbered {
			row.WriteString(muted.Render(fmt.Sprintf("%5d  ", start+1)))
		}
		end := min(len(cells), start+columns*scale)
		for i := start; i < end; i += scale {
			if i > start {
				row.WriteByte(' ')
			}
			row.WriteString(tiles[tileState(cells[i:min(end, i+scale)])])
		}
		rows = append(rows, row.String())
	}
	return rows
}

func batchHeading(t analysis.TaskProgress, label string, width int) string {
	counts := fmt.Sprintf("%d / %d", t.Done, t.Total)
	if t.Total > 0 && width >= 34 {
		counts += "  " + mint.Render(fmt.Sprintf("%.1f%%", 100*float64(t.Done)/float64(t.Total)))
	}
	if len(t.Cells) != t.Total {
		label += " · aggregate"
	}
	return pair(bold.Render(clean(label)), counts, width)
}

// Side-by-side documents share the same scale. Size each panel to whole
// tiles so its counts align with the last column.
func (m *model) overview(tasks []analysis.TaskProgress, cells string, tiles map[byte]string, w int) ([]string, int) {
	rows := max(2, min(12, m.height-19))
	compact := m.surface.Root.Density == "compact"
	if compact {
		rows = 2
	}
	if !compact && len(cells) > tileColumns(w) && len(tasks) == 2 && w >= 74 && tasks[0].ID != "" && tasks[1].ID != "" {
		columns := tileColumns((w - 4) / 2)
		width := columns*(tileWidth+1) - 1
		total := max(tasks[0].Total, tasks[1].Total)
		scale := max(1, (total+columns*rows-1)/(columns*rows))
		panel := func(task analysis.TaskProgress) []string {
			header := batchHeading(task, task.ID, width)
			return append([]string{header}, grid(batchCells(task), tiles, columns, scale, false)...)
		}
		left, right := panel(tasks[0]), panel(tasks[1])
		lines := make([]string, max(len(left), len(right)))
		for i := range lines {
			if i < len(left) {
				lines[i] = left[i]
			}
			if i < len(right) {
				lines[i] = pad(lines[i], w-width) + right[i]
			}
		}
		return lines, scale
	}
	columns := tileColumns(w)
	scale := (len(cells) + columns*rows - 1) / (columns * rows)
	return grid(cells, tiles, columns, scale, false), scale
}

func (m *model) legend(scale, w int, blocked bool) []string {
	tiles := m.tiles(false)
	labels := []struct {
		key   byte
		label string
	}{
		{'r', "active"}, {'d', "done"}, {'c', "cached"}, {'q', "queued"}, {'!', "retry"}, {'x', "failed"}, {'b', "blocked"}, {'m', "partial"},
	}
	var rows []string
	line := blue.Render(fmt.Sprintf("1:%d", scale))
	gap := "   "
	if w < 73 || scale > 1 && w < 86 {
		gap = " "
	}
	for _, item := range labels {
		if item.key == 'm' && scale == 1 || item.key == 'b' && !blocked {
			continue
		}
		tag := tiles[item.key] + " " + muted.Render(item.label)
		if lg.Width(line)+len(gap)+lg.Width(tag) > w {
			rows = append(rows, line)
			line = tag
		} else {
			line += gap + tag
		}
	}
	return append(rows, line)
}

func (m *model) batchMap(p *analysis.Progress, w int) []string {
	dim := p.Phase == "running" && m.now.UnixMilli()/blinkInterval.Milliseconds()%2 != 0
	tiles := m.tiles(dim)
	var all strings.Builder
	var workers []analysis.WorkerProgress
	names := map[int]string{}
	retries, splits := 0, 0
	for _, task := range p.Tasks {
		all.WriteString(batchCells(task))
		retries += task.Retries
		splits += task.Splits
		for _, worker := range task.Active {
			names[worker.ID] = clean(task.ID)
			workers = append(workers, worker)
		}
	}
	cells := all.String()
	if cells == "" {
		return nil
	}
	// Keep the first pass fixed. Each active merge check lights its own
	// worker slot rather than adding tiles for an unknown number of calls.
	review := p.MergeReview()
	primary := 0
	if review != nil {
		primary = review.Total - review.Review.Rechecks
	}
	var out []string
	if p.Workers > 0 && p.IndexBuild() == nil {
		values := []string{fmt.Sprintf("%d/%d busy", len(workers), p.Workers), fmt.Sprintf("%d queued", strings.Count(cells, "q"))}
		if len(workers) > p.Workers {
			values[0] = fmt.Sprintf("%d busy · reducing to %d", len(workers), p.Workers)
		}
		if review != nil && review.Review.RecheckWorkers > 0 {
			values = append(values, fmt.Sprintf("%d waiting on dependencies", review.Review.Waiting))
		} else if review != nil {
			values = values[:1]
			if review.Done < review.Total {
				values = append(values, fmt.Sprintf("%s recheck #%d", tiles[cells[len(cells)-1]], review.Review.Rechecks))
			}
		}
		for _, task := range p.Tasks {
			if d := task.Discovery; d.FallbackCalls > 0 {
				values = append(values, fmt.Sprintf("%d fallback · %s", d.FallbackCalls, d.FallbackModel))
			}
		}
		if retries == 1 {
			values = append(values, "1 retry")
		} else if retries > 1 {
			values = append(values, fmt.Sprintf("%d retries", retries))
		}
		if splits == 1 {
			values = append(values, "1 split")
		} else if splits > 1 {
			values = append(values, fmt.Sprintf("%d splits", splits))
		}
		out = append(out, metricsLine("WORKERS", w, values...)...)
		e := p.ExtractionTotals()
		if levels := e.EffortSummary(); levels != "" {
			out = append(out, metricsLine("EFFORT", w, clean(levels))...)
		}
		if p.Stage == "knowledge.verify" {
			out = append(out, metricsLine("VERIFY", w, fmt.Sprintf("%d verified · %d corrected · %d withheld", e.Verified, e.Corrected, e.Unsupported+e.Contradicted+e.Ambiguous), fmt.Sprintf("%d System One · %d low · %d primary · %d fallback · %d cached", e.DecisionCalls, e.LowCalls, e.VerifyCalls, e.Escalations, e.VerifyReused))...)
		}
		if e.SimpleCalls > 0 {
			out = append(out, metricsLine("SIMPLE", w, clean(e.SimpleModel), fmt.Sprintf("%d calls", e.SimpleCalls))...)
		}
		if e.RevisionReused > 0 {
			out = append(out, metricsLine("REVISION", w, fmt.Sprintf("%d reused", e.RevisionReused))...)
		}
		if e.FallbackModel != "" {
			items := []string{clean(e.FallbackModel)}
			if e.FallbackCalls > 0 {
				items = append(items, fmt.Sprintf("%d/%d validated", e.FallbackValidated, e.FallbackCalls))
			}
			if e.FallbackReused > 0 {
				items = append(items, fmt.Sprintf("%d reused", e.FallbackReused))
			}
			out = append(out, metricsLine("FALLBACK", w, items...)...)
		}
		if review != nil && review.Review.RecheckWorkers > 0 {
			// Active calls keep their original numbers while the limit shrinks.
			slotCount := p.Workers
			for _, worker := range workers {
				slotCount = max(slotCount, worker.ID)
			}
			slots := make([]string, min(32, slotCount))
			for i := range slots {
				slots[i] = muted.Render(fmt.Sprintf("%02d", i+1)) + " " + tiles['q']
			}
			for _, worker := range workers {
				if worker.ID > 0 && worker.ID <= len(slots) && worker.Batch > primary && worker.Batch <= len(cells) {
					slots[worker.ID-1] = bold.Render(fmt.Sprintf("%02d", worker.ID)) + " " + tiles[cells[worker.Batch-1]]
				}
			}
			out = append(out, metricsLine("RECHECKS", w, slots...)...)
		}
	}
	blocked := strings.ContainsRune(cells, 'b')
	if review != nil {
		cells = cells[:primary]
	}
	var issues []string
	for _, task := range p.Tasks {
		for _, issue := range task.Blocked {
			line := strings.TrimSpace(clean(task.ID) + " " + clean(issue.String()))
			issues = append(issues, line)
		}
	}
	for i, line := range issues {
		if !m.batchView && i > 0 {
			out = append(out, cut(muted.Render(fmt.Sprintf("+%d more · b for details", len(issues)-1)), w))
			break
		}
		out = append(out, strings.Split(ansi.Wrap(amber.Render("BLOCKED")+"  "+line, w, ""), "\n")...)
	}
	spacious := m.height >= 22 && m.surface.Root.Density != "compact" && len(cells) > tileColumns(w)
	if m.batchView {
		spacious = spacious && m.height >= 28
		out = append(out, m.legend(1, w, blocked)...)
	}
	if spacious {
		out = append(out, "")
	}
	if !m.batchView {
		rows, scale := m.overview(p.Tasks, cells, tiles, w)
		out = append(out, rows...)
		if spacious {
			out = append(out, "")
		}
		return append(out, m.legend(scale, w, blocked)...)
	}
	for i, task := range p.Tasks {
		label := task.ID
		if label == "" {
			label = stageName(p.Stage)
		}
		if i > 0 && spacious {
			out = append(out, "")
		}
		if review != nil {
			out = append(out, pair(bold.Render(clean(label)), fmt.Sprintf("%d initial batches done", primary), w))
			out = append(out, grid(cells, tiles, tileColumns(w-7), 1, true)...)
		} else {
			out = append(out, batchHeading(task, label, w))
			out = append(out, grid(batchCells(task), tiles, tileColumns(w-7), 1, true)...)
		}
	}
	if spacious {
		out = append(out, "")
	}
	slices.SortFunc(workers, func(a, b analysis.WorkerProgress) int { return a.ID - b.ID })
	var labels []string
	for _, a := range workers {
		age := clockDuration(m.now.Sub(a.Started))
		if a.FirstRow > 0 {
			age += fmt.Sprintf(" · block %d rows %d–%d/%d", a.Block, a.FirstRow, a.LastRow, a.TotalRows)
		}
		batch := fmt.Sprintf("#%d", a.Batch)
		if review != nil {
			batch = fmt.Sprintf("recheck #%d", a.Batch-primary)
		}
		labels = append(labels, amber.Render(fmt.Sprintf("W%02d", a.ID))+" "+cut(names[a.ID], min(16, max(0, w-23)))+" "+batch+" "+age)
	}
	if len(labels) > 0 {
		for _, line := range metricsLine("LIVE", w, labels...) {
			out = append(out, strings.Split(ansi.Wrap(line, w, ""), "\n")...)
		}
	}
	return out
}

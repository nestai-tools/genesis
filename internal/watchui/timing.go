package watchui

import (
	"fmt"
	"math"
	"time"

	lg "charm.land/lipgloss/v2"
	"github.com/nestai-tools/genesis/analysis"
)

// Anchor the estimate to a completed batch. Display ticks count down to that
// time without continually moving the finish line between model replies.
type Timing struct {
	From     time.Time `json:"from,omitzero"`
	Baseline int       `json:"baseline,omitempty"`
	Last     time.Time `json:"last_advance,omitzero"`
	PerHour  float64   `json:"batches_per_hour,omitempty"`
	Finish   time.Time `json:"stage_eta,omitzero"`
}

func stageTiming(p *analysis.Progress, t Totals, prev Data, now time.Time) Timing {
	if p == nil {
		return Timing{}
	}
	fresh := t.Done - t.Reused
	old := prev.State.Progress
	same := old != nil && old.RunID == p.RunID && old.Stage == p.Stage && old.StageStarted.Equal(p.StageStarted) && fresh >= prev.Batches.Done-prev.Batches.Reused
	tm := Timing{From: p.StageStarted, Last: p.LastBatchAt, Baseline: p.RateBaseline}
	// Advance the estimate across a pause without changing the recorded time
	// of the last validated response.
	if !tm.Last.IsZero() {
		tm.Last = tm.Last.Add(p.PausedSinceBatch)
	}
	if tm.From.IsZero() {
		// With no recorded start, measure only work observed since attaching.
		if same && !prev.Timing.From.IsZero() {
			tm.From, tm.Baseline = prev.Timing.From, prev.Timing.Baseline
		} else if p.Phase == "running" {
			tm.From, tm.Baseline = now, fresh
		}
	}
	if tm.Last.IsZero() {
		tm.Last = p.Updated
		if same && fresh == prev.Batches.Done-prev.Batches.Reused {
			tm.Last = prev.Timing.Last
		}
	}
	samples := fresh - tm.Baseline
	span := tm.Last.Sub(tm.From) - p.PausedFor - p.RateElapsed
	if p.MergeReview() != nil || p.Phase != "running" || tm.From.IsZero() || samples < 3 || span <= 0 || tm.Last.After(now) {
		return tm
	}
	tm.PerHour = float64(samples) / span.Hours()
	for _, task := range p.Tasks {
		if len(task.Blocked) > 0 {
			return tm
		}
	}
	if t.Total > t.Done {
		remaining := float64(span) * float64(t.Total-t.Done) / float64(samples)
		if remaining < math.MaxInt64 {
			tm.Finish = tm.Last.Add(time.Duration(remaining))
		}
	}
	return tm
}

func clockDuration(d time.Duration) string {
	seconds := int64(max(d, 0) / time.Second)
	return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
}

func (m *model) timingRows(width int) []string {
	data := m.surface.Data
	p, tm := data.State.Progress, data.Timing
	if p == nil {
		return nil
	}
	if m.batchView && workspaceReady(data.State) {
		tm.From = p.StageStarted
	}
	end := p.Updated
	if p.Phase == "running" || p.Phase == "pausing" {
		end = m.now
	} else if !p.PausedAt.IsZero() {
		end = p.PausedAt
	}
	var fields []string
	if !tm.From.IsZero() {
		label := "Stage"
		if p.StageStarted.IsZero() {
			label = "Watching"
		}
		fields = append(fields, label+" "+bold.Render(clockDuration(end.Sub(tm.From)-p.PausedFor)))
	}
	if !p.Started.IsZero() && !p.Started.Equal(tm.From) {
		fields = append(fields, "Run "+bold.Render(clockDuration(end.Sub(p.Started))))
	}
	estimating := p.IndexBuild() == nil || p.IndexBuild().Phase == "embedding"
	if p.Phase == "running" && estimating {
		blocked := false
		for _, task := range p.Tasks {
			blocked = blocked || len(task.Blocked) > 0
		}
		switch {
		case blocked:
			fields = append(fields, amber.Render("ETA blocked"))
		case p.MergeReview() != nil && p.Tasks[0].Review.RecheckWorkers > 0 && p.Tasks[0].Review.Resolved == p.Tasks[0].Review.Candidates:
			fields = append(fields, muted.Render("Finalizing"))
		case p.MergeReview() != nil && !p.Tasks[0].Finished:
			fields = append(fields, muted.Render("ETA unknown · dependent checks"))
		case p.MergeReview() != nil:
			fields = append(fields, muted.Render("Finalizing"))
		case data.Batches.Total == 0:
			fields = append(fields, muted.Render("ETA unavailable"))
		case data.Batches.Done >= data.Batches.Total:
			fields = append(fields, muted.Render("Finalizing"))
		case tm.Finish.IsZero():
			fields = append(fields, muted.Render("ETA sampling…"))
		case !tm.Finish.After(end):
			fields = append(fields, muted.Render("ETA updating…"))
		default:
			left := tm.Finish.Sub(end)
			fields = append(fields, "Left ~"+mint.Render(clockDuration(left.Round(time.Second))))
			layout := "15:04"
			if tm.Finish.Local().Format("2006-01-02") != end.Local().Format("2006-01-02") {
				layout = "02 Jan 15:04"
			}
			label := "Stage ETA ~"
			if p.Stage == "knowledge.review" {
				label = "First pass ETA ~"
			} else if p.IndexBuild() != nil {
				label = "Embedding ETA ~"
			}
			fields = append(fields, label+mint.Render(tm.Finish.Local().Format(layout)))
		}
	}
	if estimating && tm.PerHour > 0 {
		fields = append(fields, muted.Render(fmt.Sprintf("%.1f batches/h", tm.PerHour)))
	}
	// Wrap whole labels on small terminals. Compact AI layouts retain the clock.
	var rows []string
	for _, field := range fields {
		if len(rows) == 0 || lg.Width(rows[len(rows)-1])+3+lg.Width(field) > width {
			rows = append(rows, field)
		} else {
			rows[len(rows)-1] += muted.Render(" · ") + field
		}
	}
	return rows
}

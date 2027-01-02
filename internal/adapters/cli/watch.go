package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/x/term"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/watchui"
)

func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, s)
}

func batches(done, total int) string {
	if total <= 0 {
		return fmt.Sprintf("%d validated batches", done)
	}
	return fmt.Sprintf("%d/%d batches (%.1f%%)", done, total, 100*float64(done)/float64(total))
}

func progressLine(p *analysis.Progress) string {
	parts := []string{printable(p.Phase), printable(p.Stage)}
	if !p.ResumeAt.IsZero() {
		parts = append(parts, fmt.Sprintf("auto-resume #%d at %s", p.ResumeAttempt, p.ResumeAt.Local().Format(time.RFC3339)))
	}
	if p.AutoResumes > 0 {
		parts = append(parts, fmt.Sprintf("%d automatic resumes", p.AutoResumes))
	}
	if p.WorkerReductions > 0 || p.WorkerIncreases > 0 {
		parts = append(parts, fmt.Sprintf("%d/%d workers · %d reductions · %d increases", p.Workers, p.WorkerCeiling, p.WorkerReductions, p.WorkerIncreases))
	}
	if p.PlanningBatches {
		parts = append(parts, "batch plan · "+watchui.BatchPlanSummary(p))
		return strings.Join(parts, " · ")
	}
	if p.ReviewTotal > 0 {
		parts = append(parts, fmt.Sprintf("review %d/%d", p.ReviewNumber, p.ReviewTotal))
	}
	if p.Stage == "project.build" {
		for _, t := range p.Tasks {
			parts = append(parts, fmt.Sprintf("%d/%d stages · %d reused", t.Done, t.Total, t.Reused))
			parts = append(parts, watchui.ProjectionDetails(t.Projection)...)
		}
		return strings.Join(parts, " · ")
	}
	if x := p.IndexBuild(); x != nil {
		parts = append(parts, watchui.IndexPhase(x.Phase))
		parts = append(parts, watchui.IndexDetails(*x)...)
		return strings.Join(parts, " · ")
	}
	if len(p.Tasks) == 1 && p.Tasks[0].GlobalTypes > 0 {
		parts = append(parts, fmt.Sprintf("global review · %d types", p.Tasks[0].GlobalTypes))
	}
	done, total, reused, finished, drafts, blocked := 0, 0, 0, 0, 0, 0
	known := true
	for _, task := range p.Tasks {
		if task.Total == 0 {
			known = false
		}
		done += task.Done
		total += task.Total
		reused += task.Reused
		blocked += strings.Count(task.Cells, "b")
		if task.Finished {
			finished++
		} else {
			drafts += task.Sections
		}
	}
	if !known {
		total = 0
	}
	if task := p.MergeReview(); task != nil {
		if r := task.Review; r.RecheckWorkers > 0 {
			parts = append(parts, fmt.Sprintf("merge checks · %d/%d identities resolved · %d rechecked", r.Resolved, r.Candidates, task.Rechecked()))
		} else {
			parts = append(parts, fmt.Sprintf("merge checks · %d rechecked · %d initial batches done", task.Rechecked(), task.Total-task.Review.Rechecks))
		}
	} else if done > 0 || total > 0 {
		parts = append(parts, batches(done, total))
	}
	if reused > 0 {
		parts = append(parts, fmt.Sprintf("%d reused", reused))
	}
	if levels := p.ExtractionTotals().EffortSummary(); levels != "" {
		parts = append(parts, printable(levels))
	}
	if e := p.ExtractionTotals(); e.FallbackModel != "" {
		parts = append(parts, "fallback "+printable(e.FallbackModel))
		if e.FallbackCalls > 0 {
			parts = append(parts, fmt.Sprintf("%d/%d validated", e.FallbackValidated, e.FallbackCalls))
		}
		if e.FallbackReused > 0 {
			parts = append(parts, fmt.Sprintf("%d reused", e.FallbackReused))
		}
	}
	if blocked > 0 {
		parts = append(parts, fmt.Sprintf("%d blocked", blocked))
	}
	if drafts > 0 {
		parts = append(parts, fmt.Sprintf("%d draft sections", drafts))
	}
	if len(p.Tasks) == 1 && p.Tasks[0].ID != "" {
		parts = append(parts, printable(p.Tasks[0].ID))
	} else if len(p.Tasks) > 1 {
		parts = append(parts, fmt.Sprintf("%d/%d documents finished", finished, len(p.Tasks)))
	}
	return strings.Join(parts, " · ")
}

func showProgress(out io.Writer, p *analysis.Progress) {
	label := "Last process"
	if p.Active() {
		label = "Process"
	}
	fmt.Fprintf(out, "%s · %s\n", label, progressLine(p))
	if name := p.ModelLabel(); name != "" {
		fmt.Fprintf(out, "Model · %s\n", printable(name))
	}
	if p.Stage == "knowledge.verify" {
		v := p.ExtractionTotals()
		fmt.Fprintf(out, "Verification · %d verified · %d corrected · %d ambiguous · %d contradicted · %d unsupported · calls %d System One / %d low / %d primary / %d fallback\n", v.Verified, v.Corrected, v.Ambiguous, v.Contradicted, v.Unsupported, v.DecisionCalls, v.LowCalls, v.VerifyCalls, v.Escalations)
	}
	if p.Workers > 0 && p.Phase == "running" {
		active, queued, retries, splits := 0, 0, 0, 0
		for _, t := range p.Tasks {
			active += len(t.Active)
			queued += strings.Count(t.Cells, "q")
			retries += t.Retries
			splits += t.Splits
		}
		limit := fmt.Sprintf("%d/%d busy", active, p.Workers)
		if active > p.Workers {
			limit = fmt.Sprintf("%d busy · reducing to %d", active, p.Workers)
		}
		fmt.Fprintf(out, "Workers %s · %d queued · %d retries · %d splits\n", limit, queued, retries, splits)
	}
	for _, task := range p.Tasks {
		for _, worker := range task.Active {
			if worker.FirstRow > 0 {
				fmt.Fprintf(out, "  W%02d %s #%d · block %d rows %d–%d/%d\n", worker.ID, printable(task.ID), worker.Batch, worker.Block, worker.FirstRow, worker.LastRow, worker.TotalRows)
			}
		}
		for _, b := range task.Blocked {
			fmt.Fprintf(out, "  BLOCKED · %s\n", printable(strings.TrimSpace(task.ID+" "+b.String())))
		}
		if task.ID == "" || len(p.Tasks) == 1 {
			continue
		}
		label := "waiting"
		if task.Total > 0 || task.Done > 0 {
			label = batches(task.Done, task.Total)
		}
		if task.Sections > 0 {
			label += fmt.Sprintf(" · %d draft sections", task.Sections)
		}
		if task.Finished {
			label = "published"
		}
		fmt.Fprintf(out, "  %s · %s\n", printable(task.ID), label)
	}
	fmt.Fprintf(out, "Last update · %s", p.Updated.Local().Format("2006-01-02 15:04:05"))
	if !p.StageStarted.IsZero() {
		end := p.Updated
		if p.Phase == "running" || p.Phase == "pausing" {
			end = time.Now()
		}
		fmt.Fprintf(out, " · Stage time %s", p.StageElapsed(end).Truncate(time.Second))
	}
	fmt.Fprintln(out)
}

// Refresh the published inventory at stage boundaries and after publication.
// Between batches, reading the small progress file avoids taking the Git lock.
func refreshInventory(a, b *analysis.Progress, age time.Duration) bool {
	periodic := age >= 30*time.Second
	if a == nil || b == nil {
		return a != b || periodic
	}
	if a.RunID != b.RunID || a.Stage != b.Stage || !a.StageStarted.Equal(b.StageStarted) || a.Phase != b.Phase || len(a.Tasks) != len(b.Tasks) {
		return true
	}
	for i, t := range a.Tasks {
		if t.ID != b.Tasks[i].ID || t.Finished != b.Tasks[i].Finished {
			return true
		}
	}
	// Review publishes the entire document at once. Until then a full
	// Status would hold the publication lock and stall live worker updates.
	reviewing := b.Phase == "running" && b.Stage == "knowledge.review" && len(b.Tasks) == 1 && !b.Tasks[0].Finished
	return periodic && !reviewing
}

type watchOptions struct {
	workers        int
	json, ai, a2ui bool
	provider       string
}

func watchReader(root string) watchui.Reader {
	var state analysis.WorkspaceStatus
	var refreshed time.Time
	return func(ctx context.Context) (analysis.WorkspaceStatus, bool, error) {
		p, err := state.LiveProgress(root)
		if err != nil {
			p = state.Progress
		}
		if refreshed.IsZero() || refreshInventory(state.Progress, p, time.Since(refreshed)) {
			next, ok := analysis.WatchPlan(root, p)
			if !ok {
				next, err = analysis.Status(ctx, root)
				if err != nil {
					return state, false, err
				}
			}
			changed := refreshed.IsZero() || !reflect.DeepEqual(state, next)
			state = next
			refreshed = time.Now()
			return state, changed, nil
		}
		changed := !reflect.DeepEqual(state.Progress, p)
		if changed {
			state = state.WithProgress(p)
		}
		return state, changed, nil
	}
}

func watchStatus(ctx context.Context, root string, out, stderr io.Writer, view watchOptions, interval time.Duration) error {
	read := watchReader(root)
	f, ok := out.(*os.File)
	interactive := ok && term.IsTerminal(f.Fd()) && term.IsTerminal(os.Stdin.Fd()) && os.Getenv("TERM") != "dumb"
	if view.ai && !interactive && !view.a2ui {
		return fmt.Errorf("--watch --ai needs an interactive terminal or --a2ui for streaming")
	}
	if view.a2ui || interactive && !view.json {
		opts := watchui.Options{Read: read, Interval: interval, Auto: view.ai}
		// Do not invoke a provider or inspect login state when opening a local view.
		defaults, err := analysis.Defaults(root)
		if err != nil {
			return err
		}
		settings := analysis.Settings{Provider: view.provider}
		opts.Generate, err = localModel(root, "status.watch", &settings, defaults)
		if err != nil && (view.provider != "" || view.ai) {
			return err
		}
		opts.Provider = settings.Provider
		if view.a2ui {
			return opts.Stream(ctx, out, stderr)
		}
		opts.Controls = watchControls(root, defaults.Provider, view.workers)
		return opts.Run(ctx, out)
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		state, changed, err := read(ctx)
		if err != nil {
			return err
		}
		if changed {
			if view.json {
				if err := writeValue(out, state, false); err != nil {
					return err
				}
			} else {
				var frame strings.Builder
				showStatus(&frame, state)
				if _, err := io.WriteString(out, frame.String()); err != nil {
					return err
				}
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

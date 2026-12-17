package analysis_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nestai-tools/genesis/analysis"
)

func TestNextOnlyReplansAndChecksSelection(t *testing.T) {
	root := sample(t, example)
	addText(t, root, "other", "Other. "+example)
	s, err := analysis.Status(t.Context(), root)
	if err != nil || s.NextToken() == "" || s.Next.Action != "analyze.structure" {
		t.Fatal(s.Next, err)
	}
	opt := analysis.ProcessOptions{NextOnly: true, ExpectedStep: s.NextToken()}
	opt.Workers = 2
	r, err := analysis.Process(t.Context(), root, opt, onePerBlock)
	if err != nil || r.Status != "complete" || len(r.Completed) != 2 || r.Next == nil || r.Next.Action != "analyze.knowledge" || r.State.Queue[0] != r.Next.Action {
		t.Fatal(r.Next, r.Completed, err)
	}
	p, err := analysis.ReadProgress(root)
	if err != nil || p == nil || p.Phase != "complete" || p.Mode != "step" {
		t.Fatal(p, err)
	}
	_, err = analysis.Process(t.Context(), root, opt, func(context.Context, analysis.Task) (json.RawMessage, error) {
		t.Error("ran a step from a stale selection")
		return nil, context.Canceled
	})
	if err == nil || !strings.Contains(err.Error(), "queue changed") {
		t.Fatal(err)
	}
}

func TestCancelPausedStep(t *testing.T) {
	root := sample(t, example)
	addText(t, root, "other", "Other. "+example)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ctx = analysis.WithProgress(ctx, func(p analysis.Progress) {
		if p.Phase == "paused" {
			cancel()
		}
	})
	_, err := analysis.Process(ctx, root, analysis.ProcessOptions{NextOnly: true}, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		p, err := analysis.ReadProgress(root)
		if err != nil {
			return nil, err
		}
		if err = analysis.SetPaused(root, p.RunID, true); err != nil {
			return nil, err
		}
		return onePerBlock(ctx, task)
	})
	if err == nil || ctx.Err() != context.Canceled {
		t.Fatal(err)
	}
	p, err := analysis.ReadProgress(root)
	if err != nil || p == nil || p.Phase != "stopped" || p.Active() {
		t.Fatal(p, err)
	}
	// A paused run that was terminated must not leave the workspace locked.
	if _, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{NextOnly: true}, onePerBlock); err != nil {
		t.Fatal(err)
	}
}

func TestPauseResumeAndExclusiveRun(t *testing.T) {
	root := sample(t, example)
	addText(t, root, "other", "Other. "+example)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	var calls atomic.Int32
	go func() {
		_, err := analysis.Process(ctx, root, analysis.ProcessOptions{Until: "structure"}, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
			if calls.Add(1) == 1 {
				close(started)
				select {
				case <-release:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			return onePerBlock(ctx, task)
		})
		done <- err
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatal("no provider call", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	read := func() *analysis.Progress {
		t.Helper()
		p, err := analysis.ReadProgress(root)
		if err != nil || p == nil || p.Mode != "until" {
			t.Fatal(p, err)
		}
		return p
	}
	id := read().RunID
	if err := analysis.SetPaused(root, "previous", true); err == nil {
		t.Fatal("paused wrong run")
	}
	if err := analysis.SetPaused(root, id, true); err != nil || read().Phase != "pausing" {
		t.Fatal(read(), err)
	}
	_, err := analysis.Process(ctx, root, analysis.ProcessOptions{NextOnly: true}, onePerBlock)
	if err == nil || !strings.Contains(err.Error(), "another run") {
		t.Fatal(err)
	}
	close(release)
	for read().Phase != "paused" {
		select {
		case err := <-done:
			t.Fatal("did not pause", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	if calls.Load() != 1 || read().PausedAt.IsZero() {
		t.Fatal(calls.Load(), read())
	}
	if err := analysis.SetPaused(root, id, false); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	p := read()
	if calls.Load() != 2 || p.Phase != "complete" || p.PausedFor <= 0 || !p.PausedAt.IsZero() {
		t.Fatal(p, calls.Load())
	}
	if err := analysis.SetPaused(root, id, true); err == nil {
		t.Fatal("paused a finished run")
	}
}

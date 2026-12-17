package watchui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/nestai-tools/genesis/analysis"
)

func TestWorkerChangeRebasesETA(t *testing.T) {
	start := time.Now().UTC()
	p := &analysis.Progress{Phase: "running", StageStarted: start, RateBaseline: 12, RateElapsed: time.Hour, LastBatchAt: start.Add(time.Hour + 30*time.Second)}
	tm := stageTiming(p, Totals{Done: 14, Total: 18}, Data{}, p.LastBatchAt)
	if !tm.Finish.IsZero() {
		t.Fatal(tm)
	}
	tm = stageTiming(p, Totals{Done: 15, Total: 18}, Data{}, p.LastBatchAt)
	if !tm.From.Equal(start) || !tm.Finish.Equal(start.Add(time.Hour+time.Minute)) || tm.PerHour != 360 {
		t.Fatal(tm)
	}
}

func TestPausedClock(t *testing.T) {
	start := time.Now()
	last := start.Add(3 * time.Minute)
	p := &analysis.Progress{Phase: "paused", StageStarted: start, LastBatchAt: last, PausedAt: last, Updated: last}
	totals := Totals{Done: 3, Total: 6}
	now := last.Add(time.Hour)
	if tm := stageTiming(p, totals, Data{}, now); !tm.Finish.IsZero() {
		t.Fatal(tm)
	}
	p.Phase = "running"
	p.PausedFor, p.PausedSinceBatch = time.Hour, time.Hour
	tm := stageTiming(p, totals, Data{}, now)
	if !tm.Finish.Equal(now.Add(3*time.Minute)) || tm.PerHour != 60 || !p.LastBatchAt.Equal(last) {
		t.Fatal(tm)
	}
}

func TestStageClock(t *testing.T) {
	start := time.Date(2026, 12, 15, 23, 55, 0, 0, time.Local)
	state := fixture(3) // 4 of 10 validated, including one cached batch
	p := state.Progress
	p.Started = start.Add(-time.Hour)
	p.StageStarted = start
	p.LastBatchAt = start.Add(3 * time.Minute)
	p.Updated = p.LastBatchAt.Add(10 * time.Second)
	m := model{now: p.Updated}
	if err := m.surface.Apply(m.surface.Snapshot(state, m.now)); err != nil {
		t.Fatal(err)
	}
	msg := Local()
	msg.Layout.Components[0].Density = "compact"
	if err := m.surface.Apply(msg); err != nil {
		t.Fatal(err)
	}
	check := func(expected ...string) {
		t.Helper()
		text := ansi.Strip(strings.Join(m.progress(46), "\n"))
		for _, want := range expected {
			if !strings.Contains(text, want) {
				t.Fatalf("missing %q in %s", want, text)
			}
		}
	}
	check("Run 01:03:10", "Stage 00:03:10", "Left ~00:05:50", "Stage ETA ~16 Dec 00:04", "60.0 batches/h")
	m.now = m.now.Add(time.Second)
	check("Stage 00:03:11", "Left ~00:05:49", "Stage ETA ~16 Dec 00:04")
	// A heartbeat leaves the projected finish unchanged.
	heartbeat := *p
	heartbeat.Updated = m.now.Add(10 * time.Second)
	m.now = heartbeat.Updated
	state.Progress = &heartbeat
	if err := m.surface.Apply(m.surface.Snapshot(state, m.now)); err != nil {
		t.Fatal(err)
	}
	check("Left ~00:05:39", "Stage ETA ~16 Dec 00:04")
	m.now = start.Add(time.Hour)
	check("ETA updating")
}

func TestTimingWithoutHistoryAndStageReset(t *testing.T) {
	start := time.Now().Truncate(time.Second)
	s := fixture(1)
	s.Progress.Updated = start
	first := newData(s, Data{}, start)
	if !first.Timing.Finish.IsZero() {
		t.Fatal("estimated old batches without timestamps")
	}
	next := fixture(4)
	next.Progress.Updated = start.Add(time.Minute)
	data := newData(next, first, next.Progress.Updated)
	if data.Timing.PerHour != 180 || !data.Timing.Finish.Equal(start.Add(160*time.Second)) {
		t.Fatal(data.Timing)
	}
	next = fixture(4)
	next.Progress.Stage = "analyze.knowledge"
	next.Progress.Updated = start.Add(time.Hour)
	data = newData(next, data, next.Progress.Updated)
	if !data.Timing.From.Equal(next.Progress.Updated) || !data.Timing.Finish.IsZero() {
		t.Fatal("carried timing across stages", data.Timing)
	}
}

func TestNoMisleadingETA(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		phase               string
		done, reused, total int
	}{{"running", 5, 0, 0}, {"running", 8, 8, 10}, {"running", 2, 0, 10}, {"running", 10, 0, 10}, {"failed", 5, 0, 10}, {"stale", 5, 0, 10}, {"complete", 5, 0, 10}} {
		p := &analysis.Progress{Phase: tc.phase, StageStarted: now.Add(-time.Minute), Updated: now}
		tm := stageTiming(p, Totals{Done: tc.done, Total: tc.total, Reused: tc.reused}, Data{}, now)
		if !tm.Finish.IsZero() {
			t.Error(tc, tm)
		}
	}
	if clockDuration(28*time.Hour+2*time.Second) != "28:00:02" || clockDuration(-time.Second) != "00:00:00" {
		t.Fatal("invalid duration")
	}
}

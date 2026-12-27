package watchui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/nestai-tools/genesis/analysis"
)

func TestBatchMap(t *testing.T) {
	for states, want := range map[string]string{"qq": "q", "ccc": "c", "dc": "d", "cq": "m", "dqr": "r", "r!d": "!", "x!r": "x"} {
		if got := tileState(states); got != want[0] {
			t.Fatal(states, got)
		}
	}
	m := &model{ctx: t.Context(), width: 96, height: 24}
	s := fixture(2)
	s.Progress.Workers = 8
	s.Progress.Tasks[0].Cells = "crdq!x"
	s.Progress.Tasks[0].Active = []analysis.WorkerProgress{{ID: 5, Batch: 2, Started: time.Now().Add(-65 * time.Second)}}
	s.Progress.Tasks[0].Retries = 2
	s.Progress.Tasks[1].Cells = "dqqq"
	m.Update(snapshot{state: s, changed: true})
	m.now = time.Unix(2, 0)
	plain := func() string { return ansi.Strip(m.screen()) }
	if !strings.Contains(plain(), "▃▃ ▇▇ ▅▅ ▁▁ ↻  ×× ▅▅") || !strings.Contains(plain(), "1/8 busy") || !strings.Contains(plain(), "2 retries") {
		t.Fatal(plain())
	}
	m.now = m.now.Add(blinkInterval)
	if !strings.Contains(plain(), "▃▃    ▅▅ ▁▁ ↻  ×× ▅▅") || !strings.Contains(plain(), "▇▇ active") {
		t.Fatal(plain())
	}
	m.Update(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	if !strings.Contains(plain(), "▄▄ ▄▄ ▄▄ ▄▄ ▄▄ ▄▄ ▄▄") || strings.Contains(m.screen(), "48;2;") {
		t.Fatal(plain())
	}
	m.Update(tea.ColorProfileMsg{Profile: colorprofile.ASCII})
	if !strings.Contains(plain(), "▃▃    ▅▅ ▁▁ ↻  ×× ▅▅") {
		t.Fatal(plain())
	}
	m.Update(tea.KeyPressMsg{Code: 'b'})
	if !strings.Contains(plain(), "W05 secret-a #2") || !strings.Contains(plain(), "1:1") || strings.Contains(plain(), "DOCUMENTS") {
		t.Fatal(plain())
	}
	s.Progress.Tasks[0].Total = 1067
	s.Progress.Tasks[0].Cells = "cd" + strings.Repeat("q", 1064) + "x"
	m.Update(snapshot{state: s, changed: true})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	if m.offset == 0 || !strings.Contains(plain(), "secret-b") {
		t.Fatal(plain())
	}
	m.Update(tea.KeyPressMsg{Code: 'b'})
	if m.offset != 0 || !strings.Contains(plain(), "DOCUMENTS") {
		t.Fatal(plain())
	}
}

func TestTilesStayInPlace(t *testing.T) {
	p := &analysis.Progress{Phase: "running", Tasks: []analysis.TaskProgress{
		{ID: "book", Total: 6, Cells: "qrcd!x"},
	}}
	for _, profile := range []colorprofile.Profile{colorprofile.ASCII, colorprofile.ANSI, colorprofile.TrueColor} {
		for _, detail := range []bool{false, true} {
			m := &model{batchView: detail, height: 24, now: time.Unix(2, 0)}
			m.Update(tea.ColorProfileMsg{Profile: profile})
			on, off := m.tiles(false), m.tiles(true)
			for state, tile := range on {
				if ansi.StringWidth(tile) != tileWidth || ansi.StringWidth(off[state]) != tileWidth {
					t.Fatalf("state %c changed size", state)
				}
				active := state == 'r' || state == liveRetry
				if (tile != off[state]) != active {
					t.Fatalf("wrong blink state for %c", state)
				}
				if m.colorTiles && (ansi.Strip(tile) != "▄▄" || ansi.Strip(off[state]) != "▄▄") {
					t.Fatalf("color tile %c changed shape", state)
				}
			}
			frame := func() string { return strings.Join(m.batchMap(p, 90), "\n") }
			a := frame()
			m.now = m.now.Add(blinkInterval)
			b := frame()
			start := on['q'] + " " + on['r'] + " " + on['c']
			end := on['q'] + " " + off['r'] + " " + on['c']
			if !strings.Contains(a, start) || b != strings.Replace(a, start, end, 1) {
				t.Fatalf("only the active tile should blink, profile %v, detail %v", profile, detail)
			}
			m.now = m.now.Add(blinkInterval)
			if frame() != a {
				t.Fatal("active tile did not brighten")
			}
		}
	}
}

func TestResponsiveBatchGrids(t *testing.T) {
	m := &model{height: 28, colorTiles: true}
	a := analysis.TaskProgress{ID: "first", Total: 154, Cells: strings.Repeat("q", 154)}
	b := analysis.TaskProgress{ID: "second", Total: 160, Cells: strings.Repeat("c", 160)}
	p := &analysis.Progress{Phase: "running", Tasks: []analysis.TaskProgress{a, b}}
	text := func(w int) string {
		rows := m.batchMap(p, w)
		for _, row := range rows {
			if ansi.StringWidth(row) > w {
				t.Fatalf("overflow at width %d: %s", w, row)
			}
		}
		return ansi.Strip(strings.Join(rows, "\n"))
	}
	wide := text(116)
	if !strings.Contains(wide, "1:1") || strings.Count(wide, "▄▄") != 314+6 || strings.Contains(wide, "▄▄▄") {
		t.Fatal(wide)
	}
	if !strings.Contains(strings.Split(wide, "\n")[1], "first") || !strings.Contains(strings.Split(wide, "\n")[1], "second") {
		t.Fatal(wide)
	}
	m.height = 24
	if compact := text(116); !strings.Contains(compact, "1:2") {
		t.Fatal(compact)
	}
	if small := text(74); !strings.Contains(small, "first") || !strings.Contains(small, "second") || !strings.Contains(small, "1:3") {
		t.Fatal(small)
	}
	for w := 28; w <= 116; w++ {
		text(w)
	}
	m.batchView = true
	for _, w := range []int{28, 45, 76, 96, 116} {
		detail := text(w)
		if !strings.Contains(detail, "1:1") || strings.Count(detail, "▄▄") != 314+6 || strings.Contains(detail, "▄▄▄") {
			t.Fatal(detail)
		}
	}
}

func TestOnlyLiveRetryBlinks(t *testing.T) {
	m := &model{height: 24, now: time.Unix(2, 0).Add(blinkInterval)}
	p := &analysis.Progress{Phase: "running", Tasks: []analysis.TaskProgress{
		{Total: 4, Cells: "c!!d", Active: []analysis.WorkerProgress{{ID: 1, Batch: 2}}},
	}}
	if got := ansi.Strip(m.batchMap(p, 90)[0]); got != "▃▃    ↻  ▅▅" {
		t.Fatal(got)
	}
	p.Phase = "stale"
	if got := ansi.Strip(m.batchMap(p, 90)[0]); got != "▃▃ ↻  ↻  ▅▅" {
		t.Fatal(got)
	}
}

func TestBlockedTiles(t *testing.T) {
	m := &model{height: 28}
	p := &analysis.Progress{Phase: "blocked", Workers: 2, Tasks: []analysis.TaskProgress{
		{ID: "first", Total: 3, Done: 2, Cells: "cbd", Blocked: []analysis.BlockedBatch{{Batch: 2, Block: 113, FirstRow: 5, LastRow: 5, Attempts: 2, Reason: "provider timeout"}}},
	}}
	if tileState("q!db") != 'b' {
		t.Fatal("blocked tile missing")
	}
	for _, w := range []int{28, 64, 104} {
		for _, detail := range []bool{false, true} {
			m.batchView = detail
			out := m.batchMap(p, w)
			for _, row := range out {
				if ansi.StringWidth(row) > w {
					t.Errorf("overflow %d %q", w, row)
				}
			}
			got := ansi.Strip(strings.Join(out, "\n"))
			for _, want := range []string{"!! blocked", "▃▃ !! ▅▅", "first #2", "timeout"} {
				if !strings.Contains(got, want) {
					t.Fatal(w, got)
				}
			}
		}
	}
}

func TestExtractionFallbackProgress(t *testing.T) {
	m := &model{height: 28}
	p := &analysis.Progress{Stage: "analyze.knowledge", Workers: 2, Phase: "running", Tasks: []analysis.TaskProgress{
		{ID: "one", Total: 2, Cells: "c!", Extraction: analysis.ExtractionProgress{SimpleModel: "light", SimpleCalls: 2, RevisionReused: 3, FallbackModel: "backup", FallbackCalls: 1, FallbackReused: 1}},
		{ID: "two", Total: 1, Cells: "d", Extraction: analysis.ExtractionProgress{FallbackModel: "backup", FallbackCalls: 1, FallbackValidated: 1}},
	}}
	for _, w := range []int{32, 96} {
		rows := m.batchMap(p, w)
		for _, row := range rows {
			if ansi.StringWidth(row) > w {
				t.Errorf("overflow %d %q", w, row)
			}
		}
		got := ansi.Strip(strings.Join(rows, " "))
		for _, want := range []string{"SIMPLE", "light", "2 calls", "REVISION", "3 reused", "FALLBACK", "backup", "1/2 validated", "1 reused"} {
			if !strings.Contains(got, want) {
				t.Fatal(got)
			}
		}
	}
}

func TestTableRowProgress(t *testing.T) {
	m := &model{batchView: true, height: 28, now: time.Unix(2, 0)}
	p := &analysis.Progress{Workers: 1, Phase: "running", Tasks: []analysis.TaskProgress{
		{ID: "book", Total: 1, Cells: "r", Active: []analysis.WorkerProgress{{ID: 1, Batch: 1, Started: m.now, Block: 113, FirstRow: 25, LastRow: 48, TotalRows: 338}}},
	}}
	for _, w := range []int{32, 88} {
		out := m.batchMap(p, w)
		for _, row := range out {
			if ansi.StringWidth(row) > w {
				t.Errorf("overflow %d %q", w, row)
			}
		}
		if !strings.Contains(ansi.Strip(strings.Join(out, " ")), "25–48/338") {
			t.Fatal(out)
		}
	}
}

func TestMergeChecksKeepInitialMapAndHideUnknownETA(t *testing.T) {
	now := time.Unix(60, 0)
	m := model{ctx: t.Context(), width: 108, height: 36, now: now}
	for _, n := range []int{1, 2, 18} {
		s := fixture(1)
		p := s.Progress
		p.Stage, p.Workers = "knowledge.review", 8
		p.StageStarted, p.Updated, p.LastBatchAt = now.Add(-time.Minute), now, now
		p.Tasks = []analysis.TaskProgress{{
			ID: "secret-a", Done: 3 + n - 1, Total: 3 + n, Cells: strings.Repeat("d", 3+n-1) + "r",
			Retries: 2, Active: []analysis.WorkerProgress{{ID: 1, Batch: 3 + n, Started: now}},
			Review: analysis.ReviewProgress{Candidates: 36, Reviewed: 36, Rechecks: n, Resolved: n + 2},
		}}
		if err := m.surface.Apply(m.surface.Snapshot(s, now)); err != nil {
			t.Fatal(err)
		}
		d := m.surface.Data
		if d.Batches.Total != 0 || !d.Timing.Finish.IsZero() || d.Timing.PerHour != 0 || strings.Contains(d.Metrics["remaining"], "batches left") {
			t.Fatal(d)
		}
		for _, detail := range []bool{false, true} {
			m.batchView = detail
			out := ansi.Strip(strings.Join(m.progress(108), "\n"))
			if !strings.Contains(out, "3 initial batches done") || !strings.Contains(out, "recheck #") || !strings.Contains(out, "2 retries") || !strings.Contains(out, "ETA unknown") || strings.Contains(out, "Left ~") || strings.Contains(out, "%") || strings.Count(out, "▅▅") != 4 {
				t.Fatalf("detail=%v rechecks=%d\n%s", detail, n, out)
			}
		}
	}
}

func TestParallelMergeStatus(t *testing.T) {
	now := time.Unix(60, 0)
	m := model{ctx: t.Context(), width: 120, height: 42, now: now}
	s := fixture(1)
	p := s.Progress
	p.Stage, p.Workers = "knowledge.review", 3
	p.StageStarted, p.Updated, p.LastBatchAt = now.Add(-time.Minute), now, now
	p.Tasks = []analysis.TaskProgress{{
		ID: "secret-a", Done: 6, Total: 9, Cells: "dddcddr!q", Retries: 1,
		Active: []analysis.WorkerProgress{{ID: 3, Batch: 7, Started: now}, {ID: 1, Batch: 8, Started: now}},
		Review: analysis.ReviewProgress{Candidates: 36, Reviewed: 36, Rechecks: 6, Resolved: 27, RecheckWorkers: 3, Waiting: 6, Confirmed: 1, Separate: 1, Redirected: 1},
	}}
	if err := m.surface.Apply(m.surface.Snapshot(s, now)); err != nil {
		t.Fatal(err)
	}
	body := ansi.Strip(strings.Join(m.progress(120), "\n"))
	for _, needle := range []string{"75.0%", "27/36 identities resolved", "3 rechecked", "2/3 busy", "1 queued", "6 waiting on dependencies", "01 ↻", "02 ▁▁", "03 ▇▇"} {
		if !strings.Contains(body, needle) {
			t.Fatalf("missing %q\n%s", needle, body)
		}
	}
	if strings.Contains(body, "Left ~") || m.surface.Data.Metrics["remaining"] != "9 candidates left" {
		t.Fatal(body)
	}
	m.batchView = true
	detail := ansi.Strip(strings.Join(m.progress(120), "\n"))
	for _, needle := range []string{"W01 secret-a recheck #5", "W03 secret-a recheck #4", "3 initial batches done"} {
		if !strings.Contains(detail, needle) {
			t.Fatal(detail)
		}
	}
	plain := strings.Join(KnowledgeRows(s, 96, false), "\n")
	for _, needle := range []string{"1 confirmed", "1 kept separate", "1 redirected"} {
		if !strings.Contains(plain, needle) {
			t.Fatal(plain)
		}
	}
}

func TestBatchPlanningProgress(t *testing.T) {
	s := fixture(0)
	s.Progress.Stage = "analyze.knowledge"
	s.Progress.Workers = 2
	s.Progress.PlanningBatches = true
	s.Progress.Tasks = []analysis.TaskProgress{
		{ID: "secret-a", Total: 35, Cells: strings.Repeat("q", 35)},
		{ID: "secret-b"},
	}
	m := &model{ctx: t.Context(), width: 108, height: 36}
	m.Update(snapshot{state: s, changed: true})
	view := func() string { return ansi.Strip(m.screen()) }
	if got := view(); !strings.Contains(got, "Batch plan · 1/2 documents · 35 batches") || !strings.Contains(got, "awaiting plan") || strings.Contains(got, "0.0%") {
		t.Fatal(got)
	}
	m.Update(tea.KeyPressMsg{Code: 'b'})
	if got := view(); !strings.Contains(got, "1/2 documents") || strings.Contains(got, "Waiting for a batch plan") {
		t.Fatal(got)
	}
	s.Progress.PlanningBatches = false
	s.Progress.Tasks[1] = analysis.TaskProgress{ID: "secret-b", Total: 5, Cells: "qqqqq"}
	m.Update(snapshot{state: s, changed: true})
	if got := view(); !strings.Contains(got, "0 / 40 batches") || !strings.Contains(got, "40 queued") || !strings.Contains(got, "▁▁ ▁▁") {
		t.Fatal(got)
	}
}

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nestai-tools/genesis/analysis"
)

type liveWriter func([]byte) (int, error)

func (w liveWriter) Write(b []byte) (int, error) { return w(b) }

func TestWatchOptions(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "demo")
	for _, args := range [][]string{{"--ai"}, {"--a2ui"}, {"--watch", "--json", "--a2ui"}, {"--watch", "--json", "--ai"}, {"--watch", "--provider", "codex"}, {"--watch", "--ai", "--a2ui", "--provider", "other"}, {"--watch", "--ai"}} {
		var out, diagnostics bytes.Buffer
		if code := Run(append([]string{"status", "--workspace", "demo"}, args...), &out, &diagnostics); code == 0 || out.Len() != 0 || diagnostics.Len() == 0 {
			t.Fatal(args, code, out.String(), diagnostics.String())
		}
	}
	for _, stream := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		var out, diagnostics bytes.Buffer
		writer := liveWriter(func(p []byte) (int, error) { cancel(); return out.Write(p) })
		err := watchStatus(ctx, "demo", writer, &diagnostics, watchOptions{a2ui: stream}, time.Second)
		cancel()
		if err != nil || diagnostics.Len() != 0 || strings.Contains(out.String(), "\x1b") || out.Len() == 0 {
			t.Fatal(stream, err, out.String(), diagnostics.String())
		}
		if stream != strings.Contains(out.String(), `"createSurface"`) || stream != strings.Contains(out.String(), `"deleteSurface"`) {
			t.Fatal(out.String())
		}
	}
}

func TestReviewWatchRefresh(t *testing.T) {
	now := time.Now()
	review := func(id string) *analysis.Progress {
		return &analysis.Progress{RunID: "run", Stage: "knowledge.review", Phase: "running",
			StageStarted: now, Tasks: []analysis.TaskProgress{{ID: id}}}
	}
	a, b := review("first"), review("first")
	b.Tasks[0].Review.Rechecks = 12
	if refreshInventory(a, b, time.Minute) {
		t.Fatal("live review should only read progress")
	}
	if !refreshInventory(a, review("second"), time.Second) {
		t.Fatal("missed document change")
	}
	b.StageStarted = now.Add(time.Second)
	if !refreshInventory(a, b, time.Second) {
		t.Fatal("missed another review of the same document")
	}
	b = review("first")
	b.Tasks[0].Finished = true
	if !refreshInventory(a, b, time.Second) {
		t.Fatal("missed publication")
	}
	b = review("first")
	b.Phase = "failed"
	if !refreshInventory(a, b, time.Second) {
		t.Fatal("missed failure")
	}
	if !refreshInventory(nil, nil, time.Minute) || !refreshInventory(b, b, time.Minute) || refreshInventory(b, b, time.Second) {
		t.Fatal("idle refresh period")
	}
}

func TestStatusWatchJSON(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "demo")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	p := analysis.Progress{RunID: "current", Phase: "running", Stage: "analyze.structure", Updated: time.Now(), Tasks: []analysis.TaskProgress{{ID: "book", Total: 3}}}
	publish := func() {
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("demo/.genesis/progress.json", raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	publish()
	frames := 0
	out := liveWriter(func(b []byte) (int, error) {
		var snapshot analysis.WorkspaceStatus
		if bytes.Count(b, []byte("\n")) != 1 || json.Unmarshal(b, &snapshot) != nil || snapshot.Progress == nil || snapshot.Progress.Tasks[0].Done != frames {
			t.Fatalf("unexpected frame %q", b)
		}
		frames++
		switch frames {
		case 1:
			p.Tasks[0].Done = 1
			publish()
		case 2:
			p.Phase = "failed"
			p.Tasks[0].Done = 2
			publish()
		case 3:
			if snapshot.Progress.Phase != "failed" {
				t.Fatal(snapshot.Progress)
			}
			cancel()
		}
		return len(b), nil
	})
	if err := watchStatus(ctx, "demo", out, &bytes.Buffer{}, watchOptions{json: true}, time.Millisecond); err != nil || frames != 3 {
		t.Fatal(frames, err)
	}
	if got := runJSON[analysis.WorkspaceStatus](t, "status", "--workspace", "demo", "--json"); got.Progress == nil || got.Progress.Phase != "failed" {
		t.Fatal(got)
	}
}

func TestProgressOutput(t *testing.T) {
	p := &analysis.Progress{Phase: "running", Stage: "analyze.structure", Tasks: []analysis.TaskProgress{
		{ID: "first", Total: 4, Done: 2, Reused: 1, Sections: 5},
		{ID: "second\u001b[0m", Total: 6, Done: 1},
	}}
	var out bytes.Buffer
	showStatus(&out, analysis.WorkspaceStatus{Progress: p, Next: &analysis.Step{Action: "analyze.structure"}})
	text := out.String()
	if !strings.Contains(text, "3/10 batches (30.0%)") || !strings.Contains(text, "1 reused") || !strings.Contains(text, "5 draft sections") || strings.ContainsAny(text, "\x1b") || strings.Contains(text, "Next ·") {
		t.Fatal(text)
	}
	p.Tasks[1].Total = 0
	if s := progressLine(p); strings.Contains(s, "%") {
		t.Fatal(s)
	}
	p.PlanningBatches = true
	if s := progressLine(p); !strings.Contains(s, "batch plan · 1/2 documents · 4 batches") || strings.Contains(s, "%") {
		t.Fatal(s)
	}
}

func TestProcessProgressStreams(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const provider = `#!/bin/sh
set -eu
cat >/dev/null
if grep -q '"document_type"' schema.json; then
  echo '{"document_type":"note","sections":[{"first":1,"last":1,"kind":"scene","title":"Boat","summary":"A boat","topics":[],"continues":false}]}' >answer.json
elif grep -q '"contradicted"' schema.json; then
  echo '{"decisions":[{"id":1,"status":"verified","name":"","quote":""}]}' >answer.json
elif grep -q '"events"' schema.json; then
  echo '{"events":[],"links":[]}' >answer.json
else
  echo '{"artifacts":[{"key":"a","label":"boat","type":"Thing","aliases":[],"description":"A boat"}],"mentions":[{"artifact":"a","block":1,"quote":"boat","name":"boat"}],"assertions":[],"relations":[]}' >answer.json
fi
`
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(provider), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("input.txt", []byte("A boat."), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"human", "machine"} {
		runInitOK(t, name)
		runJSON[map[string]any](t, "add", "input.txt", "--workspace", name, "--id", "note", "--json")
		args := []string{"process", "--workspace", name, "--provider", "codex", "--auto-resume", "0"}
		if name == "machine" {
			args = append(args, "--json")
		}
		var out, diagnostics bytes.Buffer
		if code := Run(args, &out, &diagnostics); code != 0 {
			t.Fatal(code, diagnostics.String())
		}
		if name == "machine" {
			if !json.Valid(out.Bytes()) || diagnostics.Len() != 0 {
				t.Fatal(out.String(), diagnostics.String())
			}
		} else if !strings.Contains(diagnostics.String(), "analyze.structure · 1/1 batches") || !strings.Contains(diagnostics.String(), "knowledge.verify") || strings.Contains(out.String(), "running ·") {
			t.Fatal(out.String(), diagnostics.String())
		}
		p, err := analysis.ReadProgress(name)
		if err != nil || p == nil || p.Phase != "complete" {
			t.Fatal(p, err)
		}
	}
}

func TestStatusExplainsBlockedBatch(t *testing.T) {
	var out bytes.Buffer
	showProgress(&out, &analysis.Progress{Phase: "blocked", Tasks: []analysis.TaskProgress{{ID: "book", Total: 1, Cells: "b", Blocked: []analysis.BlockedBatch{{Batch: 1, Block: 113, Attempts: 2, Reason: "provider timeout"}}}}})
	for _, s := range []string{"1 blocked", "book #1 block 113", "provider timeout", "2 attempts"} {
		if !strings.Contains(out.String(), s) {
			t.Fatal(out.String())
		}
	}
}

func TestProgressLineForMergeChecks(t *testing.T) {
	p := &analysis.Progress{Stage: "knowledge.review", Phase: "running", Tasks: []analysis.TaskProgress{{
		Total: 132, Done: 131, Review: analysis.ReviewProgress{Candidates: 928, Reviewed: 928, Rechecks: 54},
	}}}
	line := progressLine(p)
	if !strings.Contains(line, "53 rechecked") || !strings.Contains(line, "78 initial batches done") || strings.Contains(line, "99.2%") {
		t.Fatal(line)
	}
}

func TestParallelReviewSummary(t *testing.T) {
	p := &analysis.Progress{Stage: "knowledge.review", Phase: "running", Workers: 3, Tasks: []analysis.TaskProgress{{
		Total: 9, Done: 6, Cells: "dddcddrrq", Active: []analysis.WorkerProgress{{ID: 1, Batch: 7}, {ID: 3, Batch: 8}},
		Review: analysis.ReviewProgress{Candidates: 36, Reviewed: 36, Rechecks: 6, Resolved: 27, RecheckWorkers: 3, Waiting: 6},
	}}}
	var out bytes.Buffer
	showProgress(&out, p)
	if !strings.Contains(out.String(), "27/36 identities resolved · 3 rechecked") || !strings.Contains(out.String(), "2/3 busy · 1 queued") {
		t.Fatal(out.String())
	}
}

package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

func TestStructureRepairIsAtomic(t *testing.T) {
	root := sample(t, "Head\n\nRow")
	enableGrants(t, root)
	var last analysis.Progress
	ctx := analysis.WithProgress(t.Context(), func(p analysis.Progress) { last = p })
	opt := analysis.ProcessOptions{NextOnly: true, WorkflowOptions: analysis.WorkflowOptions{Settings: analysis.Settings{Provider: "codex", Model: "fixture"}}}
	var calls int
	var ticket string
	gen := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		calls++
		const bad = `{"document_type":"discard","sections":[{"first":1,"last":1,"title":"rejected-secret","kind":"x","summary":"x","topics":[],"continues":false,"layout":[]},{"first":2,"last":2,"title":"B","kind":"x","summary":"x","topics":[],"continues":false,"layout":[{"block":2,"kind":"field","label":"Row","depth":1}]}],"schema_scan":{"complete":true,"candidates":[]}}`
		if calls == 1 {
			ticket = task.Ticket
			return []byte(bad), nil
		}
		if task.Ticket != ticket || !strings.Contains(task.Prompt, "layout depth 1 at block 2 must be in 0..0") || strings.Contains(task.Prompt, "rejected-secret") {
			return nil, errors.New("bad diagnostic")
		}
		return []byte(strings.NewReplacer("discard", "correct", "rejected-secret", "Head", `"depth":1`, `"depth":0`).Replace(bad)), nil
	}
	r, err := analysis.Process(ctx, root, opt, gen)
	if err != nil || len(r.Completed) != 2 || calls != 2 || last.Phase != "complete" {
		t.Fatal(err, calls, last.Phase)
	}
	path := filepath.Join(root, "projection-inputs", "enhanced-document", "book", "r1", "structure.gfb")
	var st struct {
		DocumentType string `json:"document_type"`
		Sections     []any
		Scans        []any `json:"schema_scans"`
	}
	if err := wire.Unmarshal(read(t, path), &st); err != nil || st.DocumentType != "correct" || len(st.Sections) != 2 || len(st.Scans) != 1 {
		t.Fatal(err, st)
	}
	diag := string(read(t, filepath.Join(root, ".genesis", "analysis", ticket+".failures")))
	if strings.Contains(diag, "rejected-secret") || !strings.Contains(diag, "layout depth 1 at block 2") {
		t.Fatal(diag)
	}
}

func TestStructureBlockDoesNotCancelOtherDocuments(t *testing.T) {
	root := sample(t, "First")
	addText(t, root, "second", "Other")
	addText(t, root, "third", "Remainder")
	var last analysis.Progress
	ctx := analysis.WithProgress(t.Context(), func(p analysis.Progress) { last = p })
	opt := analysis.ProcessOptions{Until: "structure", WorkflowOptions: analysis.WorkflowOptions{Workers: 2}}
	var failed, ok atomic.Int32
	gen := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(task.Prompt, `"document":"book"`) {
			failed.Add(1)
			return []byte(strings.Replace(sections, `"continues":false`, `"continues":false,"layout":[{"block":1,"kind":"field","depth":0,"label":"bad label"}]`, 1)), nil
		}
		ok.Add(1)
		return []byte(sections), nil
	}
	r, err := analysis.Process(ctx, root, opt, gen)
	if !errors.Is(err, analysis.ErrBlocked) || r.Status != "blocked" || failed.Load() != 2 || ok.Load() != 2 || last.Phase != "blocked" {
		t.Fatal(err, r.Status, failed.Load(), ok.Load(), last.Phase)
	}
	task := last.Tasks[0]
	if task.ID != "book" || task.Cells != "b" || task.Retries != 1 || len(task.Blocked) != 1 || task.Blocked[0].Attempts != 2 || !strings.Contains(task.Blocked[0].Detail, "literally") {
		t.Fatal(task)
	}
	r, err = analysis.Process(ctx, root, opt, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		if !strings.Contains(task.Prompt, `"document":"book"`) {
			return nil, fmt.Errorf("already validated document sent again")
		}
		return []byte(sections), nil
	})
	if err != nil || r.Status != "complete" || len(r.Completed) != 1 || r.Completed[0].ID != "book" {
		t.Fatal(err, r.Status, r.Completed)
	}
}

package analysis_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func TestHybridRejectsRelativeInterpreter(t *testing.T) {
	t.Setenv("GENESIS_DOCLING_PYTHON", "workspace/python")
	root := sample(t, example)
	_, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{Until: "structure"}, workflowModel)
	if err == nil || !strings.Contains(err.Error(), "must be absolute") {
		t.Fatalf("untrusted interpreter: %v", err)
	}
}

// Enable with the isolated runtime, never an ambient Python or a remote model.
func TestDoclingHybridStructure(t *testing.T) {
	python := os.Getenv("GENESIS_TEST_DOCLING_PYTHON")
	if python == "" {
		t.Skip("set GENESIS_TEST_DOCLING_PYTHON for the offline integration test")
	}
	t.Setenv("GENESIS_DOCLING_PYTHON", python)
	t.Setenv("GENESIS_DOCLING_TOKENIZER", "")
	body := "# Warunki\n\nLimit 18000 PLN.\n\n**Wniosek**\n\n" + strings.Repeat("Wymagany załącznik. ", 800) + "\n\n# Wynik\n\nKoniec."
	root := sample(t, body)
	enableGrants(t, root)
	calls := 0
	model := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		calls++
		if !strings.Contains(task.Prompt, "**Wniosek**") || strings.Contains(task.Prompt, "18000") || strings.Contains(task.Prompt, "Wymagany załącznik") {
			return nil, fmt.Errorf("sent a source outside the ambiguous range")
		}
		return json.RawMessage(`{"document_type":"Regulamin","sections":[{"first":3,"last":3,"kind":"prose","title":"Wniosek","summary":"Nagłówek","topics":["Wniosek"],"continues":false,"layout":[{"block":3,"kind":"heading","label":"Wniosek","depth":0}]}]}`), nil
	}
	opts := analysis.ProcessOptions{Until: "structure"}
	for i := 0; i < 2; i++ {
		got, err := analysis.Process(t.Context(), root, opts, model)
		if err != nil || got.Status != "complete" || calls != 1 || len(got.Completed) != 1-i {
			t.Fatal(got.Status, calls, err)
		}
	}
	if md := read(t, filepath.Join(root, "documents/book/content.md")); string(md) != body+"\n" {
		t.Fatal("source text changed")
	}
	paths, _ := filepath.Glob(filepath.Join(root, ".genesis/docling/book/r1/*/chunks.json"))
	if len(paths) != 1 {
		t.Fatal(paths)
	}
	var saved struct {
		Chunks []struct{ Tokens, First, Last int }
	}
	if err := json.Unmarshal(read(t, paths[0]), &saved); err != nil || len(saved.Chunks) < 3 {
		t.Fatal(err, len(saved.Chunks))
	}
	for _, c := range saved.Chunks {
		if c.First < 1 || c.Last < c.First || c.Tokens < 1 || c.Tokens > 2048 {
			t.Fatal(c)
		}
	}
	full, err := analysis.Plan(t.Context(), root, analysis.PlanOptions{})
	if err != nil || full.Next == nil || full.Next.Action != "schema.discover" {
		t.Fatal(err, full.Next)
	}
}

func TestDoclingHybridGroupedPublication(t *testing.T) {
	python := os.Getenv("GENESIS_TEST_DOCLING_PYTHON")
	if python == "" {
		t.Skip("requires offline Docling")
	}
	t.Setenv("GENESIS_DOCLING_PYTHON", python)
	t.Setenv("GENESIS_DOCLING_TOKENIZER", "")
	var body strings.Builder
	for i := 1; i <= 27; i++ {
		fmt.Fprintf(&body, "**Nagłówek %d**\n\nTreść lokalna %d.\n\n", i, i)
	}
	text := strings.TrimSpace(body.String())
	root := sample(t, text)
	var calls atomic.Int32
	model := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		calls.Add(1)
		_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var in struct{ Blocks []analysis.InputBlock }
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			return nil, err
		}
		var sections []map[string]any
		for _, b := range in.Blocks {
			if b.ID%2 == 0 || strings.Contains(b.Text, "Treść lokalna") {
				return nil, fmt.Errorf("non-review block %d", b.ID)
			}
			label := strings.Trim(strings.TrimSpace(b.Text), "*")
			sections = append(sections, map[string]any{"first": b.ID, "last": b.ID, "continues": false, "kind": "prose", "title": label, "summary": label, "topics": []string{},
				"layout": []map[string]any{{"block": b.ID, "kind": "heading", "label": label, "depth": 0}}})
		}
		return json.Marshal(map[string]any{"document_type": "Test", "sections": sections})
	}
	opts := analysis.ProcessOptions{Until: "structure"}
	opts.Workers = 3
	for i := 0; i < 2; i++ {
		got, err := analysis.Process(t.Context(), root, opts, model)
		if err != nil || got.Status != "complete" || len(got.Completed) != 1-i || calls.Load() != 3 {
			t.Fatalf("pass %d: status %s, calls %d, error %v", i, got.Status, calls.Load(), err)
		}
	}
	if md := read(t, filepath.Join(root, "documents/book/content.md")); string(md) != text+"\n" {
		t.Fatal("Markdown changed")
	}
}

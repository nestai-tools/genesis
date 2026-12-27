package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

func TestMarkdownDuringAnotherRun(t *testing.T) {
	root := t.TempDir()
	s := fixture(t, Options{Root: root, Write: true, AllowAI: true, Prepare: func(_ string, in *genesis.Input) (analysis.Generate, error) {
		in.Settings = analysis.Settings{Provider: "mock", Language: "pl"}
		return func(context.Context, analysis.Task) (json.RawMessage, error) {
			return []byte(`{"document_type":"story","sections":[{"first":1,"last":1,"title":"Na łące","kind":"scene","summary":"Spotkanie.","topics":["łąka"],"continues":false}]}`), nil
		}, nil
	}})
	setupBook(t, s)
	const route = "workspaces/books/actions"
	hit(t, s, 200, "POST", route, `{"action":"process","ai":true,"input":{"until":"structure"}}`)
	got := hit(t, s, 200, "POST", route, `{"action":"project.sqlite","input":{"index_status":true}}`)
	if !strings.Contains(got, `"documents":1`) {
		t.Fatal(got)
	}
	path := filepath.Join(root, "books")
	if !s.claim(path) {
		t.Fatal("cannot simulate active process")
	}
	defer s.release(path)
	hit(t, s, 409, "POST", route, `{"action":"project.sqlite"}`)
	hit(t, s, 409, "POST", route, `{"action":"ask","input":{"query":"Alicja"}}`)
	got = hit(t, s, 200, "POST", route, `{"action":"ask","input":{"query":"Alicja","markdown":true}}`)
	if !strings.Contains(got, `"stage":"ask"`) || !strings.Contains(got, `"draft":true`) || !strings.Contains(got, `"ticket"`) {
		t.Fatal(got)
	}
	got = hit(t, s, 200, "POST", route, `{"action":"ask","input":{"query":"Who is in the meadow?","hybrid":true}}`)
	if !strings.Contains(got, `"stage":"ask-plan"`) || !strings.Contains(got, "graph_terms") || strings.Contains(got, "spotkała Kota.") {
		t.Fatal(got)
	}
	// The same two tickets and typed hybrid plan must survive the native
	// v2 action API while a different run owns the analysis slot.
	t.Run("hybrid GNS1 round trip", func(t *testing.T) {
		data := map[string]any{"query": "Who is in the meadow?", "hybrid": true}
		submit := func() analysis.AskResult {
			t.Helper()
			w := binaryRequest(t, s, 200, "POST", route, map[string]any{"action": "ask", "input": data})
			var got analysis.AskResult
			if err := wire.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			return got
		}
		plan := submit()
		if plan.Stage != "ask-plan" || plan.Task == nil {
			t.Fatal(plan.Status)
		}
		data["ticket"] = plan.Task.Ticket
		data["answer"] = map[string]any{"queries": []string{"Alicja"}, "graph_terms": []string{"Kot"}, "markdown_terms": []string{}, "depth": 1, "neighbors": 1}
		question := submit()
		if question.Stage != "ask" || question.Task == nil || question.HybridPlan == nil || question.Included != 1 {
			t.Fatal(question.Status, question.Included)
		}
		data["ticket"], data["hybrid_plan"] = question.Task.Ticket, question.HybridPlan
		data["answer"] = map[string]any{"status": "answered", "claims": []any{map[string]any{"text": "Kota.", "citations": []any{map[string]any{"source": 1, "quote": "spotkała Kota."}}}}}
		reply := submit()
		if reply.Status != "answered" || len(reply.Sources) != 1 || reply.Sources[0].Quote != "spotkała Kota." || !reply.Sources[0].Draft {
			t.Fatal(reply)
		}
	})
	for _, action := range []string{"retrieve", "context"} {
		body := `{"action":"` + action + `","input":{"query":"Alicja","markdown":true}}`
		if got := hit(t, s, 200, "POST", route, body); !strings.Contains(got, "spotkała Kota.") {
			t.Fatal(got)
		}
	}
	hit(t, s, 202, "POST", "workspaces/books/runs", `{"action":"ask","input":{"query":"Alicja","markdown":true}}`)
	hit(t, s, 409, "POST", route, `{"action":"process"}`)
}

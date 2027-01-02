package instance

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

const sampleExtraction = `{"fields":[{"path":"x","facts":[{"subject":"team","predicate":"size","value":"3","quote":"three people","related":["other"]}]}]}`

func TestQueuedExtractionAndProvenance(t *testing.T) {
	e := setup(t)
	d := basic()
	d.Extraction = "on-complete"
	d.Fields["other"] = Field{Type: "string", Label: "Team"}
	create(t, e, d)
	r := run(t, e, "update", patch(t, 1, `{"x":"I have three people.","y":"test","private":"NEVER"}`))
	if len(r.Pending) != 0 {
		t.Fatal(r)
	}
	q := Request{ID: "one", Limit: 1, Options: Options{PendingOnly: true}}
	if got := run(t, e, "extract", q); got.Status != "unchanged" {
		t.Fatal(got)
	}
	r = run(t, e, "update", Request{Revision: 2, Options: Options{Complete: true}})
	if len(r.Pending) != 2 || r.Pending["x"] != 2 {
		t.Fatal(r)
	}
	task := run(t, e, "extract", q).Task
	if task == nil || !json.Valid(task.Schema) || strings.Contains(task.Prompt, "NEVER") || strings.Contains(task.Prompt, "Contact") {
		t.Fatal(task)
	}
	q.Ticket = task.Ticket
	for _, answer := range []string{`{"fields":[]}`, `{"extra":"oops","fields":[]}`, strings.Replace(sampleExtraction, "three people", "four people", 1), strings.Replace(sampleExtraction, "other", "private", 1)} {
		q.Answer = json.RawMessage(answer)
		if _, err := e.Run(t.Context(), "extract", q); err == nil {
			t.Fatal("unverified extraction", answer)
		}
	}
	q.Answer = json.RawMessage(sampleExtraction)
	r = run(t, e, "extract", q)
	if r.Status != "partial" || r.Revision != 4 || len(r.Pending) != 1 || !slices.Contains(r.Impact, "other") || r.Derived["x"].Status != "declared" || r.Derived["x"].Revision != 2 {
		t.Fatal(r)
	}
	if _, err := e.Run(t.Context(), "extract", q); !errors.Is(err, ErrConflict) {
		t.Fatal("replayed agent ticket", err)
	}
	e.Generate = func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(task.Prompt, "three people") {
			t.Fatal("resent unchanged field")
		}
		return json.RawMessage(`{"fields":[{"path":"y","facts":[]}]}`), nil
	}
	r = run(t, e, "extract", Request{})
	if r.Status != "complete" || len(r.Pending) != 0 || len(r.Derived) != 1 {
		t.Fatal(r)
	}
	if got := run(t, e, "extract", Request{}); got.Status != "unchanged" {
		t.Fatal(got)
	}
	p := run(t, e, "context", Request{Path: "other"}).Context
	if !strings.Contains(compact(p), "declared") {
		t.Fatal(p)
	}
	run(t, e, "update", patch(t, 5, `{"x":"different"}`))
	r = run(t, e, "read", Request{})
	if len(r.Derived) != 1 || r.Derived["y"].Revision != 2 {
		t.Fatal(r)
	}
	h := run(t, e, "history", Request{Offset: 5})
	if h.Events[0].Superseded["x"].Revision != 2 {
		t.Fatal(h)
	}
}

func TestSemanticScopeAndLateAnswers(t *testing.T) {
	e := setup(t)
	d := basic()
	d.Extraction = "background"
	create(t, e, d)
	r := run(t, e, "update", patch(t, 1, `{"x":"four members","y":"two people","private":"NEVER"}`))
	if len(r.Pending) != 2 {
		t.Fatal(r)
	}
	q := Request{ID: "one", Path: "y", Options: Options{Semantic: true}}
	w := run(t, e, "validate", q)
	if w.Task == nil || strings.Contains(w.Task.Prompt, "NEVER") || !json.Valid(w.Task.Schema) {
		t.Fatal(w)
	}
	q.Ticket = w.Task.Ticket
	for _, raw := range []string{`{"findings":[]}`, `{"findings":[{"paths":["x","y","private"],"status":"consistent","reason":"ok"}]}`, `{"findings":[{"paths":["x","y"],"status":"maybe","reason":"ok"}]}`} {
		q.Answer = json.RawMessage(raw)
		if _, err := e.Run(t.Context(), "validate", q); err == nil {
			t.Fatal(raw)
		}
	}
	q.Answer = json.RawMessage(`{"findings":[{"paths":["x","y"],"status":"ambiguous","reason":"Check whether both counts refer to the same team."}]}`)
	r = run(t, e, "validate", q)
	if r.Status != "issues" || r.Revision != 3 || r.Findings[0].Status != "ambiguous" {
		t.Fatal(r)
	}
	run(t, e, "update", patch(t, 3, `{"z":"test"}`))
	if v := run(t, e, "read", Request{}).Reviews["y"]; v.Status != "issues" || v.Inputs["x"] != 2 {
		t.Fatal(v)
	}
	run(t, e, "update", patch(t, 4, `{"x":"two members"}`))
	if v := run(t, e, "read", Request{}).Reviews["y"]; v.Status != "stale" {
		t.Fatal(v)
	}
	if _, err := e.Run(t.Context(), "validate", q); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	model := e
	model.Generate = func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(task.Prompt, "NEVER") {
			t.Fatal("private answer sent")
		}
		run(t, e, "update", patch(t, 5, `{"z":"new"}`))
		return json.RawMessage(`{"findings":[{"paths":["x","y","z"],"status":"consistent","reason":"same count"}]}`), nil
	}
	if _, err := model.Run(t.Context(), "validate", Request{ID: "one"}); !errors.Is(err, ErrConflict) {
		t.Fatal("late review", err)
	}
	if r := run(t, e, "read", Request{}); r.Revision != 6 || r.Pending["x"] != 5 || len(r.Reviews) != 1 {
		t.Fatal(r)
	}
}

func TestExtractionDisabled(t *testing.T) {
	e := setup(t)
	d := basic()
	d.Extraction = "off"
	create(t, e, d)
	if _, err := e.Run(t.Context(), "extract", Request{ID: "one"}); err == nil {
		t.Fatal("disabled extraction")
	}
	if _, err := e.Run(t.Context(), "context", Request{ID: "one", Path: "private"}); err == nil {
		t.Fatal("private target")
	}
}
func TestHistorySensitiveReviewAndBudget(t *testing.T) {
	e := setup(t)
	d := Definition{Schema: Schema, Fields: map[string]Field{
		"scene": {Label: "Chosen scene", Type: "string", Enum: []string{"tea", "trial"}, Sources: []string{"guide.md"}},
		"notes": {Label: "Reader notes", Type: "string", Private: true},
	}}
	create(t, e, d)
	run(t, e, "update", patch(t, 1, `{"scene":"tea","notes":"secret"}`))
	run(t, e, "record", Request{Revision: 2, Options: Options{Event: "character.chosen", Note: "Cat"}})
	calls := 0
	e.Generate = func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		calls++
		if strings.Contains(task.Prompt, "secret") || !strings.Contains(task.Prompt, "Cat") || !strings.Contains(task.Prompt, "Original requirements") {
			t.Fatal(task)
		}
		return json.RawMessage(`{"findings":[{"paths":["scene"],"status":"consistent","reason":"Compatible scene selection."}]}`), nil
	}
	q := Request{ID: "one", Budget: 1, Options: Options{IncludeHistory: true, Semantic: true}}
	if _, err := e.Run(t.Context(), "validate", q); err == nil || calls != 0 {
		t.Fatal("incomplete review sent")
	}
	q.Budget = 3000
	if r := run(t, e, "validate", q); r.Status != "consistent" || calls != 1 || r.Reviews["*"].Inputs["scene"] != 2 {
		t.Fatal(r)
	}
	run(t, e, "record", Request{Revision: 4, Options: Options{Event: "scene.finished"}})
	if r := run(t, e, "read", Request{}); r.Reviews["*"].Status != "stale" {
		t.Fatal(r.Reviews)
	}
}

func TestAgentResponseIsBoundToInstance(t *testing.T) {
	e := setup(t)
	d := basic()
	for _, id := range []string{"one", "two"} {
		run(t, e, "create", Request{ID: id, Name: "form", Options: Options{Definition: &d}})
		q := patch(t, 1, `{"x":"same"}`)
		q.ID = id
		run(t, e, "update", q)
	}
	task := run(t, e, "extract", Request{}).Task
	if _, err := e.Run(t.Context(), "extract", Request{ID: "two", Ticket: task.Ticket, Answer: json.RawMessage(`{"fields":[{"path":"x","facts":[]}]}`)}); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
}

func TestInstanceLimitsKeepContextAndPaths(t *testing.T) {
	e := setup(t)
	d := basic()
	d.Extraction = "background"
	create(t, e, d)
	run(t, e, "update", patch(t, 1, `{"x":"alpha","y":"beta","private":"hidden"}`))
	var batches []int
	e.Generate = func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		_, body, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var in struct {
			Batch []candidate `json:"batch"`
			Paths []string    `json:"review_paths"`
		}
		if err := json.Unmarshal([]byte(body), &in); err != nil || strings.Contains(body, "hidden") {
			return nil, errors.New("bad payload")
		}
		if len(in.Batch) > 0 {
			batches = append(batches, len(in.Batch))
			if len(in.Batch) > 1 {
				return nil, analysis.ErrOutputLength
			}
			return json.Marshal(map[string]any{"fields": []any{map[string]any{"path": in.Batch[0].Path, "facts": []any{}}}})
		}
		if !strings.Contains(body, "alpha") || !strings.Contains(body, "beta") {
			return nil, errors.New("lost comparison context")
		}
		batches = append(batches, len(in.Paths))
		if len(in.Paths) > 1 {
			return nil, analysis.ErrOutputLength
		}
		return json.Marshal(map[string]any{"findings": []any{map[string]any{"paths": in.Paths, "status": "consistent", "reason": "ok"}}})
	}
	run(t, e, "extract", Request{ID: "one", Options: Options{PendingOnly: true}})
	r := run(t, e, "validate", Request{ID: "one", Path: "y", Options: Options{Semantic: true}})
	if !slices.Equal(batches, []int{2, 1, 1, 2, 1, 1}) || len(r.Findings) != 2 {
		t.Fatal(batches, r.Findings)
	}
}

func TestInstanceLegacySuggestionReadOnly(t *testing.T) {
	e := setup(t)
	create(t, e, basic())
	q := Request{ID: "one", Path: "x", Options: Options{Intent: "Draft text"}}
	task := run(t, e, "generate", q).Task
	if task == nil || !strings.Contains(string(task.Schema), `"value":{"type":"string"}`) || strings.Contains(task.Prompt, "value_json") {
		t.Fatal(task)
	}
	q.Ticket = task.Ticket
	q.Answer = []byte(`{"value_json":"\"Old\""}`)
	if _, err := e.Run(t.Context(), "generate", q); err == nil {
		t.Fatal("new response accepted a nested JSON string")
	}
	var plan GenerationPlan
	if err := json.Unmarshal([]byte(`{"revision":1,"path":"x","intent":"Draft text","budget":24000,"draft":{"value_json":"\"Old\""}}`), &plan); err != nil {
		t.Fatal(err)
	}
	e.Generate = scripted(t, `{"findings":[{"paths":["x"],"status":"consistent","reason":"accepted"}]}`)
	checked := run(t, e, "generate", Request{ID: "one", Options: Options{GenerationPlan: &plan}})
	if checked.Status != "planned" {
		t.Fatal(checked)
	}
}

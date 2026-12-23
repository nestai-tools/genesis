package instance

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/projection"
)

const additions = `{"nodes":[{"id":"clock","type":"Object","label":"Magic clock","description":"An invented clock."}],"edges":[{"id":"holds","from":"hall","predicate":"contains","to":"clock"}],"annotations":[{"id":"paint","target":"hall","key":"description","value":"Painted blue."}]}`
const approveAdditions = `{"findings":[{"paths":["clock","holds","paint"],"status":"consistent","reason":"Compatible."}]}`

func scripted(t *testing.T, answers ...string) analysis.Generate {
	t.Helper()
	return func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		if len(answers) == 0 || task.Ticket == "" || len(task.Schema) == 0 {
			t.Fatal("unexpected model call")
		}
		reply := answers[0]
		answers = answers[1:]
		return []byte(reply), nil
	}
}

func TestGenerateReviewApplyAndAsk(t *testing.T) {
	e := graphInstance(t)
	run(t, e, "create", Request{ID: "two", Name: "form"})
	q := Request{ID: "one", Options: Options{Targets: []string{"hall"}, Intent: "Decorate the hall"}}
	first := run(t, e, "generate", q)
	if first.Status != "pending" || !strings.Contains(first.Task.Prompt, "Original hall") {
		t.Fatal(first)
	}
	q.Ticket, q.Answer = first.Task.Ticket, []byte(additions)
	second := run(t, e, "generate", q)
	if second.GenerationPlan == nil || second.Task == nil || !strings.Contains(second.Task.Prompt, "Magic clock") {
		t.Fatal(second)
	}
	r := run(t, e, "generate", Request{Options: Options{GenerationPlan: second.GenerationPlan}, Ticket: second.Task.Ticket, Answer: []byte(approveAdditions)})
	if r.Status != "planned" || r.GenerationPlan.Token == "" || run(t, e, "read", Request{}).Revision != 1 {
		t.Fatal(r)
	}
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	var preview Result
	if err = json.Unmarshal(raw, &preview); err != nil {
		t.Fatal(err)
	}
	apply := Request{ID: "one", Revision: 1, Apply: true, Options: Options{GenerationPlan: preview.GenerationPlan}}
	apply.GenerationPlan.Draft = []byte(strings.Replace(additions, "Magic clock", "Trick", 1))
	if _, err = e.Run(t.Context(), "generate", apply); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	apply.GenerationPlan = r.GenerationPlan
	if got := run(t, e, "generate", apply); got.Revision != 2 || got.Status != "applied" {
		t.Fatal(got)
	}
	if _, err = e.Run(t.Context(), "generate", apply); !errors.Is(err, ErrConflict) {
		t.Fatal("replay", err)
	}
	history := run(t, e, "history", Request{}).Events
	if len(history) != 2 || len(history[1].Additions) != 3 || len(history[1].GenerationReview) != 1 {
		t.Fatal(history)
	}
	if len(run(t, e, "graph.read", Request{ID: "two"}).Graph.Nodes) != 2 {
		t.Fatal("cross-instance write")
	}
	for _, view := range []string{"base", "extension", "merged"} {
		question := Request{ID: "one", Query: "What is in the hall?", Options: Options{View: view}}
		pending := run(t, e, "ask", question)
		raw := pending.Task.Prompt
		if strings.Contains(raw, "Magic clock") != (view != "base") || strings.Contains(raw, "Original hall") != (view != "extension") {
			t.Fatal("wrong layer", view)
		}
		question.Ticket = pending.Task.Ticket
		question.Answer = []byte(`{"status":"answered","claims":[{"text":"Clock","citations":[{"id":"clock","quote":"Magic clock"}]}]}`)
		reply, err := e.Run(t.Context(), "ask", question)
		if view == "base" {
			if err == nil {
				t.Fatal("accepted out-of-view evidence")
			}
			continue
		}
		if err != nil || reply.Claims[0].Citations[0].CreatedBy != "ai" || reply.Claims[0].Citations[0].Origin != "instance" || reply.Claims[0].Citations[0].Revision != 2 {
			t.Fatal(reply, err)
		}
		question.Answer = []byte(strings.Replace(string(question.Answer), "Magic clock", "No such text", 1))
		if _, err = e.Run(t.Context(), "ask", question); err == nil {
			t.Fatal("accepted invented quote")
		}
	}
}

func TestGenerateRejectsInvalidOrConflictingAdditions(t *testing.T) {
	e := graphInstance(t)
	q := Request{ID: "one", Options: Options{Intent: "Create a clock", Targets: []string{"hall"}}}
	for _, bad := range []string{
		strings.Replace(additions, "Magic clock", "Original hall", 1),
		strings.Replace(additions, `"to":"clock"`, `"to":"missing"`, 1),
		strings.Replace(additions, `"id":"holds"`, `"id":"clock"`, 1),
		strings.Replace(additions, `"id":"clock"`, `"id":"clock","origin":"base"`, 1),
		strings.Replace(additions, `"from":"hall"`, `"from":"garden"`, 1),
		strings.Replace(additions, `"id":"paint"`, `"id":"hall"`, 1),
	} {
		bad = strings.Replace(bad, `"type":"Object"`, `"type":"Location"`, 1)
		e.Generate = scripted(t, bad)
		if _, err := e.Run(t.Context(), "generate", q); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	e.Generate = scripted(t, additions, strings.Replace(approveAdditions, `,"paint"`, "", 1))
	if _, err := e.Run(t.Context(), "generate", q); err == nil {
		t.Fatal("review missed an item")
	}
	e.Generate = scripted(t, additions, strings.Replace(approveAdditions, "consistent", "conflict", 1))
	r := run(t, e, "generate", q)
	if r.Status != "issues" || r.GenerationPlan.Token != "" {
		t.Fatal(r)
	}
	e.Generate = nil
	if _, err := e.Run(t.Context(), "generate", Request{ID: "one", Apply: true, Revision: 1, Options: Options{GenerationPlan: r.GenerationPlan}}); err == nil {
		t.Fatal("applied rejected plan")
	}
	if got := run(t, e, "graph.read", Request{}); got.Revision != 1 || len(got.Graph.Nodes) != 2 {
		t.Fatal(got)
	}
	q.Budget = 1
	if _, err := e.Run(t.Context(), "generate", q); err == nil {
		t.Fatal("silently omitted target")
	}
	q.Budget = 0
	e.Generate = scripted(t, additions, approveAdditions)
	plan := run(t, e, "generate", q).GenerationPlan
	e.Generate = nil
	run(t, e, "record", Request{Revision: 1, Options: Options{Event: "visited"}})
	if _, err := e.Run(t.Context(), "generate", Request{ID: "one", Apply: true, Revision: 2, Options: Options{GenerationPlan: plan}}); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
}

func TestGenerateFormPreservesPrivacyAndValidates(t *testing.T) {
	e := setup(t)
	d := basic()
	x := d.Fields["x"]
	x.MaxLength = 10
	d.Fields["x"] = x
	create(t, e, d)
	run(t, e, "update", patch(t, 1, `{"private":"hidden","x":"Old"}`))
	q := Request{ID: "one", Path: "x", Options: Options{Intent: "Draft text"}}
	if task := run(t, e, "generate", q).Task; strings.Contains(task.Prompt, "hidden") || !strings.Contains(task.Prompt, "Original requirements") {
		t.Fatal(task)
	}
	if _, err := e.Run(t.Context(), "generate", Request{ID: "one", Path: "private", Options: q.Options}); err == nil {
		t.Fatal("private field")
	}
	e.Generate = scripted(t, `{"value_json":"\"Too long for this\""}`)
	if _, err := e.Run(t.Context(), "generate", q); err == nil {
		t.Fatal("limit")
	}
	e.Generate = scripted(t, `{"value_json":"\"New\""}`, `{"findings":[{"paths":["x"],"status":"consistent","reason":"OK"}]}`)
	planned := run(t, e, "generate", q)
	e.Generate = nil
	r := run(t, e, "generate", Request{Revision: 2, Apply: true, Options: Options{GenerationPlan: planned.GenerationPlan}})
	if r.Revision != 3 || !slices.Contains(r.Impact, "z") || string(run(t, e, "read", Request{}).Values["x"].Data) != `"New"` {
		t.Fatal(r)
	}
}

func TestPublicationImpactBatchAndGraph(t *testing.T) {
	e := graphInstance(t)
	run(t, e, "create", Request{ID: "two", Name: "form"})
	run(t, e, "graph.annotate", Request{Revision: 1, Options: Options{Annotation: &Annotation{ID: "note", Target: "hall", Key: "notes", Value: "private text"}}})
	publish(t, e, "3", projection.Files{"graph.json": strings.Replace(sampleGraph, "Original description", "Changed", 1)})
	result, err := e.Run(t.Context(), "impact", Request{Name: "form"})
	if err != nil || len(result.Reports) != 2 || result.Reports[0].Status != "review" || result.Reports[1].Status != "unaffected" || !slices.Contains(result.Reports[0].Affected, "graph/note") || strings.Contains(compact(result), "private text") {
		t.Fatal(result, err)
	}
	publish(t, e, "4", projection.Files{"graph.json": `{"nodes":[{"id":"garden","label":"Garden"}]}`})
	r := run(t, e, "impact", Request{}).Reports[0]
	if r.Status != "blocked" || !slices.Contains(r.Blocked, "graph/note") || run(t, e, "read", Request{}).Revision != 2 {
		t.Fatal(r)
	}
}

func TestPublicationImpactSourceAndLimit(t *testing.T) {
	e := setup(t)
	d := basic()
	create(t, e, d)
	run(t, e, "update", patch(t, 1, `{"x":"Private plan","y":"Summary","z":"Intro"}`))
	publish(t, e, "2", projection.Files{"guide.md": "Changed requirement"})
	r := run(t, e, "impact", Request{}).Reports[0]
	if r.Status != "review" || !slices.Contains(r.Changes, "source/guide.md") || !slices.Equal(r.Affected, []string{"field/x", "field/y", "field/z"}) || strings.Contains(compact(r), "Private plan") {
		t.Fatal(r)
	}
	x := d.Fields["x"]
	x.MaxLength = 2
	d.Fields["x"] = x
	r = run(t, e, "impact", Request{Options: Options{Definition: &d}}).Reports[0]
	if r.Status != "blocked" || !slices.Contains(r.Blocked, "x") {
		t.Fatal(r)
	}
}

func TestImpactReviewNewGraphWithoutMigration(t *testing.T) {
	e := graphInstance(t)
	run(t, e, "graph.annotate", Request{Revision: 1, Options: Options{Annotation: &Annotation{ID: "blue", Target: "hall", Key: "color", Value: "blue"}}})
	publish(t, e, "3", projection.Files{"graph.json": strings.Replace(sampleGraph, "Original description", "Red walls", 1)})
	q := Request{ID: "one", Options: Options{Semantic: true}}
	plan := run(t, e, "impact", q)
	if plan.Task == nil || !strings.Contains(plan.Task.Prompt, "Red walls") || !strings.Contains(plan.Task.Prompt, "blue") {
		t.Fatal(plan)
	}
	q.Ticket = plan.Task.Ticket
	q.Answer = []byte(`{"findings":[{"paths":["graph/blue"],"status":"conflict","reason":"The wall is red."}]}`)
	result := run(t, e, "impact", q)
	if result.Status != "issues" || result.Findings[0].Status != "conflict" || run(t, e, "read", Request{}).Revision != 2 {
		t.Fatal(result)
	}
	publish(t, e, "4", projection.Files{"graph.json": sampleGraph})
	if _, err := e.Run(t.Context(), "impact", q); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
}

func TestImpactPrivateFieldsAndChangedRules(t *testing.T) {
	e := setup(t)
	d := basic()
	create(t, e, d)
	run(t, e, "update", patch(t, 1, `{"x":"Old","y":"Updated","private":"do-not-send"}`))
	secret := d.Fields["private"]
	secret.Private = false
	d.Fields["private"] = secret
	d.Rules = []Rule{{Kind: "equal", Target: "y", Inputs: []string{"x"}}}
	publish(t, e, "2", projection.Files{"guide.md": "Use the new regulation"})
	q := Request{ID: "one", Options: Options{Semantic: true, Definition: &d}}
	r := run(t, e, "impact", q)
	if r.Task == nil || strings.Contains(r.Task.Prompt, "do-not-send") || !strings.Contains(r.Task.Prompt, "Use the new regulation") || !slices.Contains(r.Reports[0].Changes, "rules/y") || len(r.Reports[0].Findings) != 1 {
		t.Fatal(r)
	}
}

func TestGenerateTypeBatches(t *testing.T) {
	e := graphInstance(t)
	e.Generate = scripted(t, additions, approveAdditions)
	q := Request{ID: "one", Options: Options{Intent: "Create items"}, TargetType: "Location", Limit: 1}
	r := run(t, e, "generate", q)
	if r.Status != "planned" || r.Total != 1 || !slices.Equal(r.GenerationPlan.Targets, []string{"hall"}) {
		t.Fatal(r)
	}
	q.Offset = 1
	if _, err := e.Run(t.Context(), "generate", q); err == nil {
		t.Fatal("empty page accepted")
	}
	q.TargetType = ""
	q.Offset = 0
	q.Limit = 0
	q.Targets = []string{"hall", "garden"}
	e.Generate = scripted(t, additions)
	if _, err := e.Run(t.Context(), "generate", q); err == nil {
		t.Fatal("missing second target")
	}
}

func TestGenerateFormRuleBeforeReview(t *testing.T) {
	e := setup(t)
	d := basic()
	d.Rules = []Rule{{Kind: "equal", Target: "y", Inputs: []string{"x"}}}
	create(t, e, d)
	run(t, e, "update", patch(t, 1, `{"x":"old","y":"old"}`))
	e.Generate = scripted(t, `{"value_json":"\"new\""}`)
	q := Request{ID: "one", Path: "x", Options: Options{Intent: "Draft text"}}
	if _, err := e.Run(t.Context(), "generate", q); err == nil || !strings.Contains(err.Error(), "local form rule") {
		t.Fatal(err)
	}
}

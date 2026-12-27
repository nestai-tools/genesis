package analysis_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/projection"
)

func TestAsk(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	modelRun(t, root, "book", "structure", sections)
	proposal := modelRun(t, root, "book", "knowledge", knowledge)
	input := genesis.Input{Root: root, Query: "Kogo spotkała Alicja?"}
	invoke := func(in genesis.Input) analysis.AskResult {
		t.Helper()
		a, err := genesis.Invoke(ctx, "ask", in, nil)
		if err != nil {
			t.Fatal(err)
		}
		return a.(analysis.AskResult)
	}
	if p := invoke(input); p.Reason != "no_current_knowledge" || p.Task != nil {
		t.Fatal(p)
	}
	if _, err := analysis.ReviewChange(ctx, root, proposalID(proposal), true, nil); err != nil {
		t.Fatal(err)
	}
	plan := invoke(input)
	if plan.Stage != "ask-plan" || !strings.Contains(plan.Task.Prompt, "Alicja") || strings.Contains(plan.Task.Prompt, example) {
		t.Fatal(plan)
	}
	const terms = `{"queries":["Kota","Alicja"]}`
	const response = `{"status":"answered","claims":[{"text":"Kota.","citations":[{"source":1,"quote":"spotkała Kota."}]}]}`
	input.Answer = []byte(terms)
	input.Ticket = plan.Task.Ticket
	pending := invoke(input)
	if pending.Stage != "ask" || pending.Included != 1 || pending.Omitted != 0 || !strings.Contains(pending.Task.Prompt, example) {
		t.Fatal(pending)
	}
	_, payload, _ := strings.Cut(pending.Task.Prompt, "\nInput JSON\n")
	var task struct{ Sources json.RawMessage }
	if err := json.Unmarshal([]byte(payload), &task); err != nil || projection.Tokens(string(task.Sources)) != pending.Tokens {
		t.Fatal(pending, err)
	}
	input.Queries = pending.Queries
	input.Answer = []byte(response)
	input.Ticket = pending.Task.Ticket
	final := invoke(input)
	if final.Status != "answered" || len(final.Sources) != 1 || !strings.Contains(final.Answer, "Kota. [1]") {
		t.Fatal(final)
	}
	s := final.Sources[0]
	if s.Start != len("Łąka. Alicja ") || example[s.Start:s.End] != s.Quote || s.Document != "book" || s.Path != "documents/book/sections/0001.md" || s.Fragment != 1 || s.Revision != 1 || len(s.SHA) != 64 {
		t.Fatal(s)
	}
	reject := func(bad genesis.Input) {
		t.Helper()
		if _, err := genesis.Invoke(ctx, "ask", bad, nil); err == nil {
			t.Fatal("accepted invalid answer", bad)
		}
	}
	for _, raw := range []string{
		strings.Replace(response, "spotkała Kota.", "Psa", 1),
		strings.Replace(response, "spotkała Kota.", "a", 1),
		strings.Replace(response, `"source":1`, `"source":2`, 1),
		`{"status":"answered","claims":[{"text":"Kot","citations":[]}]}`,
		`{"status":"answered","claims":[]}`,
		strings.Replace(response, "answered", "insufficient", 1),
	} {
		bad := input
		bad.Answer = []byte(raw)
		reject(bad)
	}
	bad := input
	bad.Budget = 500
	reject(bad)
	bad = input
	bad.Query = "Kto?"
	reject(bad)
	bad = input
	bad.Queries = []string{"Alicja"}
	reject(bad)
	calls := 0
	direct := func(budget int, queries string) analysis.AskResult {
		t.Helper()
		calls = 0
		res, err := analysis.Ask(ctx, root, analysis.AskOptions{Query: input.Query, Budget: budget}, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
			calls++
			if calls == 1 {
				return []byte(queries), nil
			}
			if task.Ticket != pending.Task.Ticket {
				t.Fatal("different context")
			}
			return []byte(response), nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if p := direct(0, terms); calls != 2 || p.Answer != final.Answer {
		t.Fatal(p)
	}
	if p := direct(1, terms); calls != 1 || p.Reason != "budget_too_small" || p.Omitted != 1 {
		t.Fatal(p)
	}
	if p := direct(0, `{"queries":["Marsjanin"]}`); calls != 1 || p.Reason != "no_matching_blocks" {
		t.Fatal(p)
	}
	for _, raw := range []string{`{}`, `{"queries":[]}`, `{"queries":[" "]}`, `{"queries":["A"," a"]}`} {
		if _, err := analysis.ParseQueries([]byte(raw)); err == nil {
			t.Fatal(raw)
		}
	}
	_, err := analysis.Ask(ctx, root, analysis.AskOptions{Query: input.Query}, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		if task.Ticket == plan.Task.Ticket {
			return []byte(terms), nil
		}
		addText(t, root, "book", "Nowy tekst.")
		return []byte(response), nil
	})
	if err == nil || !strings.Contains(err.Error(), "changed during generation") {
		t.Fatal("returned obsolete quotations", err)
	}
	reject(input)
	if p := invoke(genesis.Input{Root: root, Query: input.Query}); p.Reason != "no_current_knowledge" {
		t.Fatal("archived source included")
	}
}

func TestAskAcrossDocuments(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example+"\n\nKot odpoczywa.")
	modelRun(t, root, "book", "structure", strings.Replace(sections, `"last":1`, `"last":2`, 1))
	accept := func(id, raw string) {
		t.Helper()
		result := modelRun(t, root, id, "knowledge", raw)
		if _, err := analysis.ReviewChange(ctx, root, proposalID(result), true, nil); err != nil {
			t.Fatal(err)
		}
	}
	accept("book", knowledge)
	n, err := analysis.Navigate(ctx, root, "search", analysis.NavigationOptions{Query: "Kot", Type: "Animal"})
	if err != nil || len(n.Matches) != 1 {
		t.Fatal(n, err)
	}
	addText(t, root, "song", "Kot śpiewa.")
	modelRun(t, root, "song", "structure", sections)
	accept("song", `{"artifacts":[],"mentions":[{"artifact":"`+n.Matches[0].ID+`","name":"Kot","quote":"Kot śpiewa.","block":1}],"assertions":[],"relations":[]}`)
	opt := analysis.AskOptions{Query: "Co robi kot w obu tekstach?"}
	plan, err := analysis.Ask(ctx, root, opt, nil)
	if err != nil {
		t.Fatal(err)
	}
	opt.Ticket = plan.Task.Ticket
	opt.Answer = []byte(`{"queries":["Kot","Kota"]}`)
	packet, err := analysis.Ask(ctx, root, opt, nil)
	if err != nil || packet.Included != 3 || packet.Omitted != 0 {
		t.Fatal(packet, err)
	}
	// Both documents receive a turn before expanding to surrounding verses.
	// The third source is part of the same section without its own fact.
	opt.Queries = packet.Queries
	opt.Ticket = packet.Task.Ticket
	opt.Answer = []byte(`{"status":"answered","claims":[{"text":"W opowiadaniu odpoczywa, a w piosence śpiewa.","citations":[{"source":3,"quote":"Kot odpoczywa."},{"source":2,"quote":"Kot śpiewa."}]}]}`)
	final, err := analysis.Ask(ctx, root, opt, nil)
	if err != nil || len(final.Sources) != 2 || final.Sources[0].Block != 2 || final.Sources[0].Document != "book" || final.Sources[1].Document != "song" {
		t.Fatal(final, err)
	}
}

func TestIndentedVerseBreaks(t *testing.T) {
	const text = "    Piosenka.\n    \n    \n    Następna."
	root := sample(t, text)
	result := modelRun(t, root, "book", "structure", strings.Replace(sections, `"last":1`, `"last":2`, 1))
	if result.Validation.Blocks != 2 || result.Validation.CoveredBytes != len(text) {
		t.Fatal(result)
	}
	// A revision published before indented gaps were recognized stays readable.
	path := filepath.Join(root, result.Path)
	var st map[string]any
	if err := wire.Unmarshal(read(t, path), &st); err != nil {
		t.Fatal(err)
	}
	st["blocks"] = []any{map[string]int{"id": 1, "fragment": 1, "start_byte": 0, "end_byte": len(text)}}
	st["sections"].([]any)[0].(map[string]any)["last"] = 1
	data, _ := wire.Marshal(st)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	saved, err := analysis.Analyze(t.Context(), root, analysis.Options{ID: "book", Stage: "structure", ValidateOnly: true}, nil)
	if err != nil || saved.Validation.Blocks != 1 {
		t.Fatal(saved, err)
	}
}

func TestAskSourcePlanReplay(t *testing.T) {
	ctx := t.Context()
	const text = "The pressure valve must be inspected after the water is drained. Mark the date of inspection on the service sheet and report any damage to the operator before restoring power."
	root := sample(t, text)
	modelRun(t, root, "book", "structure", `{"document_type":"instrukcja","sections":[{"first":1,"last":1,"title":"Konserwacja","kind":"opis","summary":"Przegląd instalacji.","topics":["serwis"],"continues":false}]}`)
	proposal := modelRun(t, root, "book", "knowledge", `{"artifacts":[{"key":"v","label":"Zawór","type":"Device","aliases":["pressure valve"],"description":"Reguluje ciśnienie."}],"mentions":[{"artifact":"v","block":1,"quote":"pressure valve","name":"pressure valve"}],"assertions":[],"relations":[]}`)
	if _, err := analysis.ReviewChange(ctx, root, proposalID(proposal), true, nil); err != nil {
		t.Fatal(err)
	}
	opt := analysis.AskOptions{Query: "Kiedy sprawdzić zawór?", Budget: 800}
	ask := func() analysis.AskResult {
		t.Helper()
		res, err := analysis.Ask(ctx, root, opt, nil)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	planner := ask()
	if !strings.Contains(planner.Task.Prompt, `"source_languages":["en"]`) || strings.Contains(planner.Task.Prompt, "water is drained") || ask().Task.Ticket != planner.Task.Ticket {
		t.Fatal(planner.Task.Prompt)
	}
	opt.Ticket = planner.Task.Ticket
	opt.Answer = []byte(`{"queries":["Zawór"]}`)
	packet := ask()
	if packet.Budget != opt.Budget || len(packet.Queries) != 1 || packet.Queries[0] != "Zawór" || len(packet.SourceTerms) != 1 || packet.SourceTerms[0] != "pressure valve" {
		t.Fatal(packet)
	}
	opt.Ticket = packet.Task.Ticket
	opt.Queries = packet.Queries
	opt.Answer = []byte(`{"status":"answered","claims":[{"text":"Po spuszczeniu wody.","citations":[{"source":1,"quote":"after the water is drained"}]}]}`)
	answer := ask()
	if answer.Status != "answered" || len(answer.Sources) != 1 || text[answer.Sources[0].Start:answer.Sources[0].End] != "after the water is drained" {
		t.Fatal(answer)
	}
}

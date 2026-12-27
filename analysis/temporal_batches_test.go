package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
)

func temporalFixture(n int) temporalGroup {
	g := temporalGroup{Stage: "temporal", Document: "doc", Context: []string{"neighbor"}}
	for i := 1; i <= n; i++ {
		g.Blocks = append(g.Blocks, &temporalBlock{Block: i, Text: fmt.Sprintf("Source %d", i),
			Artifacts: map[string]string{"a": "Author"}, passage: passage{Document: "doc", Block: i, fragment: i}})
	}
	return g
}

func temporalAnswer(blocks ...int) json.RawMessage {
	events := []string{}
	links := "[]"
	for _, i := range blocks {
		events = append(events, fmt.Sprintf(`{"key":"e%[1]d","artifact":"a","label":"Work %[1]d","axis":"event","start":"1750","end":"1750","confidence":"high","approximate":false,"reason":"ok","quote":"Source %[1]d","block":%[1]d}`, i))
	}
	if slices.Contains(blocks, 3) && slices.Contains(blocks, 4) {
		links = `[{"from":"e3","to":"e4","kind":"overlaps","block":4,"quote":"Source 4","reason":"ok"}]`
	}
	return []byte(`{"events":[` + strings.Join(events, ",") + `],"links":` + links + "}")
}

func temporalDecisions(g temporalGroup) json.RawMessage {
	var verdicts []string
	add := func(id string) {
		verdicts = append(verdicts, fmt.Sprintf(`{"id":%q,"decision":"accept","reason":"confirmed"}`, id))
	}
	for _, e := range g.Events {
		add(e.ID)
	}
	for _, l := range g.Links {
		add(l.ID)
	}
	return []byte(`{"verdicts":[` + strings.Join(verdicts, ",") + "]}")
}

func runTemporalFixture(t *testing.T, root string, n int, gen Generate) (*TemporalReport, TaskProgress, error) {
	t.Helper()
	var last Progress
	ctx := WithProgress(t.Context(), func(p Progress) { last = p })
	tracker := startProgress(ctx, root, false)
	tracker.stage([]Step{{Action: "knowledge.temporal"}})
	opt := WorkflowOptions{Settings: Settings{Model: "model", Provider: "host"}, Workers: 2}
	report, _, err := runSynthesis(tracker.task(ctx, 0), root, "temporal", SynthesisHeader{Snapshot: "snapshot", Groups: 1}, []temporalGroup{temporalFixture(n)}, nil, opt, gen)
	r, _ := report.(*TemporalReport)
	return r, last.Tasks[0], err
}

func TestTemporalSplitRetryReviewAndReplay(t *testing.T) {
	root := t.TempDir()
	var calls []string
	var ticket string
	retried := false
	generate := func(_ context.Context, task Task) (json.RawMessage, error) {
		if strings.Contains(task.Prompt, "SECRET") {
			return nil, errors.New("rejected output in prompt")
		}
		_, data, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var g temporalGroup
		if err := json.Unmarshal([]byte(data), &g); err != nil {
			return nil, err
		}
		if g.Document != "doc" || !slices.Equal(g.Context, []string{"neighbor"}) {
			return nil, errors.New("lost source context")
		}
		var ids []int
		for _, b := range g.Blocks {
			ids = append(ids, b.Block)
		}
		calls = append(calls, fmt.Sprint(g.Stage, ids))
		if g.Stage == "temporal-review" {
			if len(g.Events) == 4 {
				for i, e := range g.Events {
					if e.Source.Block != i+1 {
						return nil, errors.New("events out of order")
					}
				}
				return []byte(`{"verdicts":[]}`), nil
			}
			if slices.Contains(ids, 3) && (!slices.Contains(ids, 4) || len(g.Links) != 1) {
				return nil, errors.New("split linked events")
			}
			return temporalDecisions(g), nil
		}
		switch {
		case len(ids) == 4:
			if ticket != "" && (ticket != task.Ticket || !strings.Contains(task.Prompt, "invalid start date")) {
				return nil, errors.New("missing correction diagnostic")
			}
			ticket = task.Ticket
			return []byte(strings.Replace(string(temporalAnswer(1)), "1750", "SECRET", 1)), nil
		case len(ids) == 2 && ids[0] == 1:
			return nil, context.DeadlineExceeded
		case len(ids) == 1 && ids[0] == 1 && !retried:
			retried = true
			return []byte("SECRET"), nil
		}
		return temporalAnswer(ids...), nil
	}
	r, p, err := runTemporalFixture(t, root, 4, generate)
	if err != nil || p.Total != 2 || p.Done != 2 || p.Splits != 3 || p.Retries != 4 || p.Cells != "dd" || p.Synthesis != (SynthesisProgress{Events: 4, Links: 1, Reviewed: 5}) {
		t.Fatal(err, p, calls)
	}
	want := []string{"temporal[1 2 3 4]", "temporal[1 2 3 4]", "temporal[1 2]", "temporal[1 2]", "temporal[1]", "temporal[2]", "temporal[3 4]", "temporal[1]", "temporal-review[1 2 3 4]", "temporal-review[1 2 3 4]", "temporal-review[1 3 4]", "temporal-review[2]"}
	if !slices.Equal(calls, want) {
		t.Fatal(calls)
	}
	data, err := os.ReadFile(filepath.Join(root, ".genesis", "analysis", ticket+".failures"))
	var log []batchFailure
	if err != nil || wire.Unmarshal(data, &log) != nil || len(log) != 2 || log[1].Attempt != 2 || log[1].Batch != 1 || log[1].Stage != "temporal" || !strings.Contains(log[1].Detail, "events[0] invalid start date") || strings.Contains(string(data), "SECRET") || strings.Contains(string(data), "Source") {
		t.Fatal(err, string(data))
	}
	if len(r.Events) != 4 || len(r.Links) != 1 || !accepted(r.Links[0].History) {
		t.Fatal(r)
	}
	for i, e := range r.Events {
		if e.Source.Block != i+1 || !accepted(e.History) {
			t.Fatal(e)
		}
	}
	again, progress, err := runTemporalFixture(t, root, 4, generate)
	if err != nil || progress.Reused != 2 || progress.Splits != 0 || progress.Retries != 0 || progress.Synthesis != p.Synthesis || !slices.Equal(calls, want) || again.Links[0].ID != r.Links[0].ID {
		t.Fatal(err, progress, calls)
	}
}

func TestTemporalBlockedLeafResumesOnlyMissingPart(t *testing.T) {
	root := t.TempDir()
	var calls []int
	resume := false
	generate := func(_ context.Context, task Task) (json.RawMessage, error) {
		_, data, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var g temporalGroup
		if err := json.Unmarshal([]byte(data), &g); err != nil {
			return nil, err
		}
		if g.Stage == "temporal-review" {
			return temporalDecisions(g), nil
		}
		id := g.Blocks[0].Block
		if len(g.Blocks) > 1 {
			id = 0
		}
		calls = append(calls, id)
		if id == 0 || (id == 1 && !resume) {
			return []byte(strings.Replace(string(temporalAnswer(1)), "Source 1", "SECRET", 1)), nil
		}
		return temporalAnswer(id), nil
	}
	r, p, err := runTemporalFixture(t, root, 2, generate)
	if !errors.Is(err, ErrBlocked) || r != nil || p.Cells != "b" || p.Done != 0 || p.Synthesis.Events != 1 || p.Synthesis.Reviewed != 0 || len(p.Blocked) != 1 || !slices.Equal(calls, []int{0, 0, 1, 2, 1}) {
		t.Fatal(err, p, calls)
	}
	b := p.Blocked[0]
	if b.Batch != 1 || b.Part != "L" || b.Block != 1 || b.Attempts != 2 || !strings.Contains(b.Detail, "quote is not verbatim") || strings.Contains(err.Error(), "SECRET") {
		t.Fatal(err, b)
	}
	resume, calls = true, nil
	r, p, err = runTemporalFixture(t, root, 2, generate)
	if err != nil || len(r.Events) != 2 || p.Done != 2 || p.Synthesis.Reviewed != 2 || !slices.Equal(calls, []int{1}) {
		t.Fatal(err, p, calls)
	}
}

func TestTemporalReviewKeepsTransitiveComponentAndLinkEvidence(t *testing.T) {
	g := temporalFixture(5)
	if err := g.extract(temporalAnswer(1, 2, 3, 4)); err != nil {
		t.Fatal(err)
	}
	g.Links = append(g.Links, TemporalLink{From: g.Events[0].ID, To: g.Events[3].ID, Source: &Citation{Block: 5}})
	left, right, ok := g.reviewPartition()
	if !ok || len(left.Events) != 3 || len(left.Links) != 2 || len(left.Blocks) != 4 || left.Blocks[3].Block != 5 || len(right.Events) != 1 || len(right.Links) != 0 || right.Events[0].ID != g.Events[1].ID {
		t.Fatal(left, right)
	}
	if _, _, ok := left.reviewPartition(); ok {
		t.Fatal("split an inseparable chain")
	}
}

func TestTemporalReviewBlockedComponentResumesByID(t *testing.T) {
	root := t.TempDir()
	var calls []string
	resume := false
	gen := func(_ context.Context, task Task) (json.RawMessage, error) {
		_, data, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var g temporalGroup
		if err := json.Unmarshal([]byte(data), &g); err != nil {
			return nil, err
		}
		calls = append(calls, fmt.Sprintf("%s/%d", g.Stage, len(g.Events)))
		if g.Stage == "temporal" {
			return temporalAnswer(1, 3, 4), nil
		}
		decisions := temporalDecisions(g)
		if !resume && len(g.Links) > 0 {
			// Unknown IDs cannot be repaired, even if the group is indivisible.
			return []byte(strings.Replace(string(decisions), g.Links[0].ID, "unknown", 1)), nil
		}
		return decisions, nil
	}
	r, p, err := runTemporalFixture(t, root, 4, gen)
	if !errors.Is(err, ErrBlocked) || r != nil || p.Cells != "db" || p.Splits != 1 || p.Synthesis.Reviewed != 1 || len(p.Blocked) != 1 {
		t.Fatal(err, p, calls)
	}
	b := p.Blocked[0]
	if b.Batch != 2 || b.Part != "R" || b.Attempts != 2 || !strings.Contains(b.Detail, "missing temporal link verdict") {
		t.Fatal(b)
	}
	calls, resume = nil, true
	r, p, err = runTemporalFixture(t, root, 4, gen)
	if err != nil || p.Cells != "cd" || p.Synthesis.Reviewed != 4 || !slices.Equal(calls, []string{"temporal-review/2"}) || !accepted(r.Links[0].History) {
		t.Fatal(err, p, calls)
	}
}

func TestTemporalSchemaDiagnostic(t *testing.T) {
	for _, test := range []struct{ raw, want string }{
		{`{"events":[]}`, "required at links"},
		{`{"events":[],"links":[],"SECRET":1}`, "additional_property_not_allowed"},
		{strings.Replace(string(temporalAnswer(1)), `"high"`, `"SECRET"`, 1), "enum at events.0.confidence"},
		{strings.Replace(string(temporalAnswer(1)), `"block":1`, `"block":"SECRET"`, 1), "invalid_type at events.0.block"},
	} {
		err := schemas.Validate("temporal.response", []byte(test.raw))
		got := temporalSchemaIssue(err)
		if !strings.Contains(got.Error(), test.want) || strings.Contains(got.Error(), "SECRET") {
			t.Fatal(got, err)
		}
	}
}

func TestTemporalReusesOnlyUnchangedInput(t *testing.T) {
	root := t.TempDir()
	calls := 0
	gen := func(_ context.Context, task Task) (json.RawMessage, error) {
		calls++
		_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var g temporalGroup
		if err := json.Unmarshal([]byte(raw), &g); err != nil {
			return nil, err
		}
		if g.Stage == "temporal-review" {
			return temporalDecisions(g), nil
		}
		return temporalAnswer(1), nil
	}
	opt := WorkflowOptions{Settings: Settings{Model: "model", Provider: "host"}, Workers: 1}
	run := func(snapshot string, g temporalGroup, want int) {
		t.Helper()
		report, _, err := runSynthesis(t.Context(), root, "temporal", SynthesisHeader{Snapshot: snapshot, Groups: 1}, []temporalGroup{g}, nil, opt, gen)
		if err != nil || calls != want || len(report.(*TemporalReport).Events) != 1 {
			t.Fatal(err, calls, want)
		}
	}
	g := temporalFixture(1)
	run("first", g, 2)
	run("book added", g, 2)
	g.Blocks[0].passage.revision++
	run("new edition", g, 4)
	g.Blocks[0].Artifacts["a"] = "Renamed"
	run("label changed", g, 6)
	g.Context = []string{"more context"}
	run("related concepts changed", g, 8)
	opt.Model = "updated"
	run("model changed", g, 10)
}

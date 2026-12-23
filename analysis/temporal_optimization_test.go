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
	"sync/atomic"
	"testing"
	"time"
)

func temporalEdition(n, revision int) temporalGroup {
	g := temporalFixture(n)
	for _, b := range g.Blocks {
		b.passage.sha = fmt.Sprintf("edition-%d", revision)
		b.passage.revision = revision
		b.passage.start = revision * 10
		b.passage.Section = "Chronology"
	}
	return g
}

func TestTemporalProviderHintsAndBoundaries(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000001"
	v := &View{Rows: map[string][]Fact{}}
	add := func(predicate, value string, archived bool) {
		v.Rows[id] = append(v.Rows[id], Fact{Subject: id, Kind: "assertion", Predicate: predicate, Value: value, Source: &Citation{evidence: evidence{DocumentID: "doc"}, Block: 3, Archived: archived}})
	}
	add("publication_year", "1750", false)
	add("publication_year", "1750", false)
	add("due_date", "2025-02-29", false)
	add("date", "2024-02-29", true)
	add("count", "1750", false)
	g := temporalEdition(4, 1)
	for _, block := range g.Blocks {
		block.Artifacts = map[string]string{id: "Author"}
	}
	g.Blocks[2].hints = v.temporalHints()[blockID{"doc", 3}]
	a, b := g, g
	a.Blocks, b.Blocks = g.Blocks[2:3], g.Blocks[3:]
	b.Context = []string{"right"}
	joined, ok := pairTemporal(a, b)
	if !ok {
		t.Fatal("did not join")
	}
	batch := compactTemporalBatch(temporalBatch(t.Context(), &joined))
	req := batch.input.(temporalRequest)
	if req.Second.First != 4 || req.Second.Context[0] != "right" || req.Blocks[0].Artifacts["#1"] != "Author" || req.Blocks[1].Artifacts["#1"] != "" || !slices.Equal(req.Blocks[0].Hints, []temporalHint{{"#1", "publication_year", "1750"}}) {
		t.Fatal(req)
	}
	answer := strings.ReplaceAll(string(temporalAnswer(3, 4)), `"artifact":"a"`, `"artifact":"#1"`)
	if err := batch.apply([]byte(answer)); err == nil || !strings.Contains(err.Error(), "same window") || len(joined.Events) > 0 {
		t.Fatal("borrowed evidence", err)
	}
	var raw temporalAnswerData
	if err := json.Unmarshal([]byte(answer), &raw); err != nil {
		t.Fatal(err)
	}
	raw.Links = []temporalOrder{}
	valid, _ := json.Marshal(raw)
	if batch.apply([]byte(strings.ReplaceAll(string(valid), "#1", id))) == nil {
		t.Fatal("accepted foreign UUID")
	}
	if err := batch.apply(valid); err != nil || joined.Events[0].Artifact != id {
		t.Fatal(err)
	}
	joined.Stage = "temporal-review"
	check := compactTemporalBatch(temporalReviewBatch(t.Context(), &joined))
	view := check.input.(temporalRequest)
	data, _ := json.Marshal(view)
	if strings.Contains(string(data), id) || strings.Contains(string(data), "source_sha256") || view.Sections[4] != "Chronology" || view.Events[1].Source.Quote != "Source 4" || len(view.Blocks[0].Hints) != 0 {
		t.Fatal(string(data))
	}
	if err := check.apply(temporalDecisions(view.reviewGuide())); err != nil || !accepted(joined.Events[0].History) {
		t.Fatal(err)
	}
	if joined.Events[0].Source.SourceSHA != "edition-1" || joined.Events[0].ID != joined.Events[0].key() {
		t.Fatal("audit changed")
	}
}

func TestTemporalPackingLimits(t *testing.T) {
	g := temporalEdition(2, 1)
	a, b := g, g
	a.Blocks, b.Blocks = g.Blocks[:1], g.Blocks[1:]
	for _, change := range []func(*temporalGroup){
		func(g *temporalGroup) { g.Document = "other" },
		func(g *temporalGroup) { g.Blocks[0].passage.revision++ },
		func(g *temporalGroup) { g.Blocks[0].Text = strings.Repeat("x", 16000) },
		func(g *temporalGroup) { g.Blocks[0].Artifacts = map[string]string{"b": strings.Repeat("b", 40000)} },
	} {
		other := b
		block := *b.Blocks[0]
		other.Blocks = []*temporalBlock{&block}
		change(&other)
		if _, ok := pairTemporal(a, other); ok {
			t.Fatal("incompatible windows joined")
		}
	}
	a.Stage, b.Stage = "temporal-review", "temporal-review"
	a.Events = make([]Event, 24)
	b.Links = make([]TemporalLink, 1)
	if _, ok := pairTemporal(a, b); ok {
		t.Fatal("review exceeded the decision limit")
	}
}

func TestTemporalPackedRetries(t *testing.T) {
	g := temporalEdition(2, 1)
	a, b := g, g
	a.Blocks, b.Blocks = g.Blocks[:1], g.Blocks[1:]
	var calls []string
	gen := func(_ context.Context, task Task) (json.RawMessage, error) {
		_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var req temporalRequest
		if err := json.Unmarshal([]byte(raw), &req); err != nil {
			return nil, err
		}
		calls = append(calls, fmt.Sprint(req.Stage, len(req.Blocks)))
		if req.Second != nil {
			return []byte("{}"), nil
		}
		if req.Stage == "temporal" {
			return temporalAnswer(req.Blocks[0].Block), nil
		}
		return temporalDecisions(req.reviewGuide()), nil
	}
	r, _, err := runSynthesis(t.Context(), t.TempDir(), "temporal", SynthesisHeader{Groups: 2}, []temporalGroup{a, b}, nil, WorkflowOptions{Workers: 1}, gen)
	want := []string{"temporal2", "temporal2", "temporal1", "temporal1", "temporal-review2", "temporal-review2", "temporal-review1", "temporal-review1"}
	if err != nil || !slices.Equal(calls, want) {
		t.Fatal(calls, err)
	}
	events := r.(*TemporalReport).Events
	if len(events) != 2 || events[0].Source.Block != 1 || events[1].Source.Block != 2 || !accepted(events[1].History) {
		t.Fatal("missing or reordered events")
	}
}

func TestTemporalRevisionAndComponentReuse(t *testing.T) {
	root := t.TempDir()
	var calls []string
	output := temporalAnswer(1, 3, 4)
	gen := func(_ context.Context, task Task) (json.RawMessage, error) {
		_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var req temporalRequest
		if err := json.Unmarshal([]byte(raw), &req); err != nil {
			return nil, err
		}
		if req.Stage == "temporal" {
			calls = append(calls, "extract")
			return output, nil
		}
		calls = append(calls, fmt.Sprintf("review %d+%d", len(req.Events), len(req.Links)))
		return temporalDecisions(req.reviewGuide()), nil
	}
	opt := WorkflowOptions{Settings: Settings{Model: "model", Provider: "host"}, Workers: 1}
	run := func(g temporalGroup, want ...string) *TemporalReport {
		t.Helper()
		calls = nil
		r, _, err := runSynthesis(t.Context(), root, "temporal", SynthesisHeader{Groups: 1}, []temporalGroup{g}, nil, opt, gen)
		if err != nil || !slices.Equal(calls, want) {
			t.Fatal("tasks", calls, want, err)
		}
		report := r.(*TemporalReport)
		if len(report.Events) != 3 || len(report.Links) != 1 || !accepted(report.Links[0].History) || report.Links[0].From != report.Events[1].ID || report.Links[0].To != report.Events[2].ID {
			t.Fatal("lost dependency")
		}
		return report
	}
	before := run(temporalEdition(4, 1), "extract", "review 3+1")
	after := run(temporalEdition(4, 2))
	if before.Events[0].ID == after.Events[0].ID || after.Events[0].Source.Start != 20 || after.Events[0].Source.Revision != 2 || after.Links[0].Source.SourceSHA != "edition-2" || before.Links[0].ID == after.Links[0].ID {
		t.Fatal("stale address or UUID")
	}
	changed := temporalEdition(4, 3)
	changed.Blocks[0].Text += " updated"
	run(changed, "extract", "review 1+0")
	changed.Blocks[3].Text += " updated"
	run(changed, "extract", "review 2+1")
	changed.Context = []string{"new context"}
	run(changed, "extract", "review 3+1")
	opt.Model = "new model"
	run(changed, "extract", "review 3+1")
}

func TestTemporalPipelineChecksDirectoryBeforeScheduling(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".genesis"), []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	gen := func(context.Context, Task) (json.RawMessage, error) {
		calls.Add(1)
		return nil, errors.New("unexpected provider call")
	}
	jobs, err := runTemporalPipeline(t.Context(), root, "", []temporalGroup{temporalEdition(1, 1)}, WorkflowOptions{Workers: 2}, gen)
	if err == nil || jobs != 0 || calls.Load() != 0 {
		t.Fatal("expected a directory error before scheduling", jobs, err, calls.Load())
	}
}

func TestTemporalPipelineOverlapsWithinWorkerLimit(t *testing.T) {
	var groups []temporalGroup
	for _, doc := range []string{"a", "b", "c"} {
		g := temporalEdition(1, 1)
		g.Document = doc
		g.Blocks[0].passage.Document = doc
		groups = append(groups, g)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	started, reviewed := make(chan struct{}), make(chan struct{})
	var active, peak atomic.Int32
	gen := func(ctx context.Context, task Task) (json.RawMessage, error) {
		n := active.Add(1)
		defer active.Add(-1)
		for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
		}
		_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var req temporalRequest
		if err := json.Unmarshal([]byte(raw), &req); err != nil {
			return nil, err
		}
		if req.Stage == "temporal-review" {
			if req.Document == "a" {
				close(reviewed)
			}
			return temporalDecisions(req.reviewGuide()), nil
		}
		switch req.Document {
		case "a":
			select {
			case <-started:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		case "b":
			close(started)
			select {
			case <-reviewed:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return temporalAnswer(1), nil
	}
	r, _, err := runSynthesis(ctx, t.TempDir(), "temporal", SynthesisHeader{Groups: 3}, groups, nil, WorkflowOptions{Workers: 2}, gen)
	if err != nil || peak.Load() != 2 || active.Load() != 0 {
		t.Fatal("overlap or worker limit", err, peak.Load())
	}
	for i, e := range r.(*TemporalReport).Events {
		if e.Source.DocumentID != groups[i].Document || !accepted(e.History) {
			t.Fatal("out of order or incomplete")
		}
	}
}

func TestTemporalBlockedWindowDoesNotStallDocument(t *testing.T) {
	root := t.TempDir()
	g := temporalEdition(2, 1)
	g.Blocks[0].Text += strings.Repeat("x", 16000)
	a, b := g, g
	a.Blocks, b.Blocks = g.Blocks[:1], g.Blocks[1:]
	var calls []string
	resume := false
	gen := func(_ context.Context, task Task) (json.RawMessage, error) {
		_, input, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var req temporalRequest
		if err := json.Unmarshal([]byte(input), &req); err != nil {
			return nil, err
		}
		block := req.Blocks[0].Block
		calls = append(calls, fmt.Sprint(req.Stage, block))
		if req.Stage == "temporal-review" {
			return temporalDecisions(req.reviewGuide()), nil
		}
		if block == 1 && !resume {
			return []byte("{}"), nil
		}
		return temporalAnswer(block), nil
	}
	run := func() error {
		_, _, err := runSynthesis(t.Context(), root, "temporal", SynthesisHeader{Groups: 2}, []temporalGroup{a, b}, nil, WorkflowOptions{Workers: 1}, gen)
		return err
	}
	if err := run(); !errors.Is(err, ErrBlocked) || !slices.Contains(calls, "temporal-review2") {
		t.Fatal(err, calls)
	}
	calls, resume = nil, true
	if err := run(); err != nil || !slices.Equal(calls, []string{"temporal1", "temporal-review1"}) {
		t.Fatal(err, calls)
	}
}

func TestTemporalEmptyWindowReuse(t *testing.T) {
	root := t.TempDir()
	calls := 0
	gen := func(_ context.Context, _ Task) (json.RawMessage, error) {
		calls++
		return []byte(`{"events":[],"links":[]}`), nil
	}
	for rev := 1; rev <= 3; rev++ {
		g := temporalEdition(1, rev)
		if rev == 3 {
			g.Blocks[0].hints = []temporalHint{{"a", "publication_year", "1750"}}
		}
		_, _, err := runSynthesis(t.Context(), root, "temporal", SynthesisHeader{Groups: 1}, []temporalGroup{g}, nil, WorkflowOptions{Workers: 1}, gen)
		if err != nil || calls != 1+rev/3 {
			t.Fatal(err, calls)
		}
	}
}

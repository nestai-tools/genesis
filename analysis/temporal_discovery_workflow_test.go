package analysis_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

func timeDiscoveryFixture(t *testing.T) string {
	t.Helper()
	root := sample(t, lateSource)
	addText(t, root, "second", earlySource)
	done, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{}, synthesisModel)
	if err != nil || done.State.Temporal == "" || done.State.TemporalDiscovery != "" || done.State.Pending != 0 {
		t.Fatal(done.State, err)
	}
	return root
}

func timeDiscoveryModel(_ context.Context, task analysis.Task) (json.RawMessage, error) {
	_, input, _ := strings.Cut(task.Prompt, "Input JSON\n")
	var g struct {
		Stage    string
		Events   []struct{ ID, Document, Quote, Start string }
		Findings []analysis.TemporalFinding
	}
	if err := json.Unmarshal([]byte(input), &g); err != nil {
		return nil, err
	}
	if g.Stage == "temporal-discovery-review" {
		var decisions []map[string]string
		for _, f := range g.Findings {
			decisions = append(decisions, map[string]string{"id": f.ID, "decision": "accept", "reason": "Sprawdzone cytaty."})
		}
		return json.Marshal(map[string]any{"verdicts": decisions})
	}
	if g.Stage != "temporal-discovery" || len(g.Events) != 3 {
		return nil, fmt.Errorf("unexpected group %s", input)
	}
	ids := map[string]string{}
	for _, e := range g.Events {
		if e.Quote == "" {
			return nil, fmt.Errorf("missing quote")
		}
		ids[e.Start] = e.ID
	}
	finding := func(kind, a, b string) map[string]any {
		return map[string]any{"kind": kind, "events": []string{ids[a], ids[b]}, "label": "Wydanie książki", "start": "", "end": "", "confidence": "high", "reason": "Źródła opisują wydanie."}
	}
	return json.Marshal(map[string]any{"findings": []any{
		finding("conflict", "1785", "1787"), finding("thread", "1787", "1785"),
		finding("before", "1761", "1785"), finding("after", "1785", "1761"),
		finding("same_event", "1787", "1785"), finding("before", "1761", "1787"),
	}})
}

func TestTemporalDiscoveryPublicationAndCorrection(t *testing.T) {
	ctx := t.Context()
	root := timeDiscoveryFixture(t)
	invoke := func(in genesis.Input, generate analysis.Generate) analysis.SynthesisResult {
		t.Helper()
		in.Root = root
		value, err := genesis.Invoke(ctx, "knowledge.temporal-discovery", in, generate)
		if err != nil {
			t.Fatal(err)
		}
		return value.(analysis.SynthesisResult)
	}
	preview := invoke(genesis.Input{Plan: true}, nil)
	if preview.Status != "planned" || preview.Counts["cross_document_groups"] != 1 || preview.Counts["covered"] != 3 {
		t.Fatal(preview)
	}
	before, err := analysis.KnowledgeView(ctx, root)
	if err != nil || before.TemporalDiscovery != nil {
		t.Fatal(err)
	}
	res := invoke(genesis.Input{Workers: 3}, timeDiscoveryModel)
	if res.Status != "complete" || res.Counts["ambiguous"] != 1 || res.Counts["conflict"] != 1 || res.Counts["before"] != 1 || res.Counts["thread"] != 1 || len(res.TemporalDiscovery.Findings) != 4 {
		t.Fatal(res)
	}
	for _, file := range []string{res.Index, "projections/chronology/discovery.md", "knowledge/index.md"} {
		data := string(read(t, filepath.Join(root, file)))
		if !strings.Contains(data, "Temporal Discovery") {
			t.Fatalf("missing link in %s", file)
		}
	}
	nav, err := analysis.Navigate(ctx, root, "timeline", analysis.NavigationOptions{Chronological: true})
	if err != nil || len(nav.Events) != 3 || len(nav.TimeLinks) != 1 || len(nav.TemporalFindings) != 3 {
		t.Fatalf("%+v %v", nav, err)
	}
	r := invoke(genesis.Input{}, func(context.Context, analysis.Task) (json.RawMessage, error) {
		t.Fatal("repeated inference")
		return nil, nil
	})
	if r.Index != res.Index {
		t.Fatal("lost report")
	}
	cached := invoke(genesis.Input{Plan: true}, nil)
	if cached.Status != "planned" || cached.Index != r.Index || cached.Counts["groups"] != 0 || cached.TemporalDiscovery != nil {
		t.Fatal(cached)
	}
	bad := res.TemporalDiscovery.Findings[3]
	if bad.Kind != "same_event" || len(bad.History) != 2 || bad.History[1].Actor != "validator" {
		t.Fatal(bad)
	}
	if _, err := analysis.TemporalDiscovery(ctx, root, analysis.SynthesisOptions{Override: map[string]string{bad.ID: "accept"}, Reason: "Contradiction"}, nil); err == nil {
		t.Fatal("accepted inconsistent dates")
	}
	id := res.TemporalDiscovery.Findings[0].ID
	changed := invoke(genesis.Input{Override: map[string]string{id: "reject"}, Reason: "Różne wydania."}, nil)
	if changed.Counts["conflict"] != 0 || len(changed.TemporalDiscovery.Findings[0].History) != 2 {
		t.Fatal(changed)
	}
	status, err := analysis.Status(ctx, root)
	if err != nil || status.Pending != 0 || status.TemporalDiscovery != res.Index || status.TemporalFindings["thread"] != 1 {
		t.Fatal(status, err)
	}
	link := before.TimeLinks[0]
	if _, err := analysis.Temporal(ctx, root, analysis.SynthesisOptions{Override: map[string]string{link.ID: "ambiguous"}, Reason: "Check this."}, nil); err != nil {
		t.Fatal(err)
	}
	v, err := analysis.KnowledgeView(ctx, root)
	if err != nil || v.TemporalDiscovery != nil {
		t.Fatal("old findings still active", err)
	}
	if _, err := os.Stat(filepath.Join(root, "projections/chronology/discovery.md")); !os.IsNotExist(err) {
		t.Fatal("old projection", err)
	}
	read(t, filepath.Join(root, res.Index))
}

func TestTemporalDiscoveryAgentTickets(t *testing.T) {
	ctx := t.Context()
	root := timeDiscoveryFixture(t)
	opt := analysis.SynthesisOptions{}
	for i := 0; i < 2; i++ {
		res, err := analysis.TemporalDiscovery(ctx, root, opt, nil)
		if err != nil || res.Task == nil {
			t.Fatal(i, res, err)
		}
		opt.Ticket = res.Task.Ticket
		opt.Answer, err = timeDiscoveryModel(ctx, *res.Task)
		if err != nil {
			t.Fatal(err)
		}
		bad := opt
		if i == 0 {
			var proposal struct{ Findings []map[string]any }
			if err := json.Unmarshal(opt.Answer, &proposal); err != nil {
				t.Fatal(err)
			}
			proposal.Findings[0]["events"] = []string{"unknown", "forged"}
			bad.Answer, err = json.Marshal(proposal)
			if err != nil {
				t.Fatal(err)
			}
		} else {
			bad.Answer = []byte(`{"verdicts":[]}`)
		}
		if _, err := analysis.TemporalDiscovery(ctx, root, bad, nil); err == nil {
			t.Fatal("invalid reply accepted")
		}
	}
	res, err := analysis.TemporalDiscovery(ctx, root, opt, nil)
	if err != nil || res.Status != "complete" || res.Counts["accept"] != 3 {
		t.Fatal(res, err)
	}
	if _, err = analysis.TemporalDiscovery(ctx, root, opt, nil); err == nil {
		t.Fatal("stale ticket accepted")
	}
}

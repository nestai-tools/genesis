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
)

func repairGroup() discoveryGroup {
	g := discoveryGroup{Stage: "discovery", Via: "x", Labels: map[string]string{"x": "x"}, Findings: []discoveryFinding{}}
	for _, id := range []string{"a", "b", "c"} {
		doc := "one"
		if id == "c" {
			doc = "two"
		}
		g.Labels[id] = id
		g.Premises = append(g.Premises, Fact{Kind: "relation", Subject: id, Target: "x", Source: &Citation{evidence: evidence{ID: "q" + id, DocumentID: doc}}})
	}
	return g
}

func TestDiscoverySplitCoverage(t *testing.T) {
	g := repairGroup()
	g.Premises = append(g.Premises, g.Premises[0])
	left, right, ok := g.partition()
	if !ok || len(left.Premises) != 3 || len(right.Premises) != 2 || len(left.Labels) != 3 || len(right.Labels) != 3 {
		t.Fatal(left, right)
	}
	for _, a := range g.Premises {
		for _, b := range g.Premises {
			if a.Source.DocumentID == b.Source.DocumentID {
				continue
			}
			count := 0
			for _, w := range []discoveryGroup{left, right} {
				has := func(id string) bool {
					return slices.ContainsFunc(w.Premises, func(f Fact) bool { return f.Source.ID == id })
				}
				if has(a.Source.ID) && has(b.Source.ID) {
					count++
				}
			}
			if count != 1 {
				t.Fatal(a, b, count)
			}
		}
	}
	if _, _, ok := left.partition(); ok {
		t.Fatal("split inseparable endpoints")
	}
}

func TestDiscoverySplitRetryEscalationAndReplay(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".genesis", "analysis"), 0700); err != nil {
		t.Fatal(err)
	}
	bad := json.RawMessage(`{"proposals":[{"subject":"a","target":"c","predicate":"p","reason":"private text","confidence":"high","evidence":["untrusted","qc"]}]}`)
	reply := func(id string) json.RawMessage {
		return []byte(fmt.Sprintf(`{"proposals":[{"subject":"%s","target":"c","predicate":"p","reason":"ok","confidence":"high","evidence":["q%s","qc"]}]}`, id, id))
	}
	calls, alt := 0, 0
	var primaryTicket string
	gen := func(_ context.Context, task Task) (json.RawMessage, error) {
		calls++
		if strings.Contains(task.Prompt, "untrusted\"") || strings.Contains(task.Prompt, "private text") {
			return nil, errors.New("leaked rejected output")
		}
		if strings.Contains(task.Prompt, `"verdicts"`) || strings.Contains(string(task.Schema), `"verdicts"`) {
			var in struct{ Proposals []Inference }
			_, data, _ := strings.Cut(task.Prompt, "Input JSON\n")
			if err := json.Unmarshal([]byte(data), &in); err != nil {
				return nil, err
			}
			if len(in.Proposals) != 2 || in.Proposals[0].Subject != "a" || in.Proposals[1].Subject != "b" {
				return nil, errors.New("wrong proposal order")
			}
			return []byte(fmt.Sprintf(`{"verdicts":[{"id":"%s","reason":"ok","decision":"accept"},{"id":"%s","reason":"ok","decision":"accept"}]}`, in.Proposals[0].ID, in.Proposals[1].ID)), nil
		}
		if !strings.Contains(task.Prompt, `"qa"`) {
			return reply("b"), nil
		}
		primaryTicket = task.Ticket
		return bad, nil
	}
	fallback := StageProvider{Settings: Settings{Provider: "host", Model: "strong"}, Generate: func(_ context.Context, task Task) (json.RawMessage, error) {
		alt++
		if task.Ticket == primaryTicket || strings.Contains(task.Prompt, `"qb"`) {
			return nil, errors.New("wrong fallback scope")
		}
		return reply("a"), nil
	}}
	opt := WorkflowOptions{Settings: Settings{Provider: "host", Model: "base"}, Workers: 1}
	run := func() (DiscoveryReport, TaskProgress, error) {
		var latest Progress
		ctx := WithProgress(t.Context(), func(p Progress) { latest = p })
		tracker := startProgress(ctx, root, false)
		tracker.stage([]Step{{Action: "knowledge.discover"}})
		r := DiscoveryReport{Snapshot: strings.Repeat("a", 64)}
		_, err := runDiscovery(tracker.task(ctx, 0), root, &r, []discoveryGroup{repairGroup()}, opt, gen)
		return r, latest.Tasks[0], err
	}
	_, p, err := run()
	if !errors.Is(err, ErrBlocked) || len(p.Blocked) != 1 || p.Blocked[0].Part != "L" || p.Blocked[0].Detail != "unknown premise ID" || calls != 5 || p.Splits != 1 || p.Done != 0 {
		t.Fatal(p, err, calls)
	}
	data, err := os.ReadFile(filepath.Join(root, ".genesis", "analysis", primaryTicket+".failures"))
	if err != nil || !strings.Contains(string(data), "unknown premise ID") || strings.Contains(string(data), "private text") || strings.Contains(string(data), "untrusted") {
		t.Fatal(err, string(data))
	}
	opt.DiscoveryFallback = &fallback
	r, p, err := run()
	if err != nil || calls != 8 || alt != 1 || p.Discovery.FallbackCalls != 1 || len(r.Proposals) != 2 || !slices.Equal(r.FallbackGroups, []int{1}) || r.Fallback.Model != "strong" {
		t.Fatal(r, p, err, calls, alt)
	}
	r, p, err = run()
	if err != nil || calls != 8 || alt != 1 || p.Reused != 2 || r.Fallback == nil || r.Fallback.Model != "strong" {
		t.Fatal(r, p, err, calls, alt)
	}
}

func TestDiscoverySplitBudgetAndFallbackFailure(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".genesis", "analysis"), 0700); err != nil {
		t.Fatal(err)
	}
	group := repairGroup()
	for _, id := range []string{"d", "e", "f", "g"} {
		group.Labels[id] = id
		group.Premises = append(group.Premises, Fact{Kind: "relation", Subject: id, Target: "x", Source: &Citation{evidence: evidence{ID: "q" + id, DocumentID: "two"}}})
	}
	var calls, backup int
	primary := func(context.Context, Task) (json.RawMessage, error) { calls++; return []byte("not-json"), nil }
	other := StageProvider{Settings: Settings{Provider: "host", Model: "backup"}, Generate: func(context.Context, Task) (json.RawMessage, error) {
		backup++
		return []byte(`{"proposals":[{"subject":"a","target":"x","predicate":"p","reason":"private","confidence":"high","evidence":["qa","qc"]}]}`), nil
	}}
	opt := WorkflowOptions{Settings: Settings{Provider: "host", Model: "primary"}, Workers: 1, DiscoveryFallback: &other}
	var last Progress
	ctx := WithProgress(t.Context(), func(p Progress) { last = p })
	tracker := startProgress(ctx, root, false)
	tracker.stage([]Step{{Action: "knowledge.discover"}})
	report := DiscoveryReport{Snapshot: strings.Repeat("a", 64)}
	_, err := runDiscovery(tracker.task(ctx, 0), root, &report, []discoveryGroup{group}, opt, primary)
	p := last.Tasks[0]
	if !errors.Is(err, ErrBlocked) || len(p.Blocked) != 4 || p.Splits != 3 || calls != 14 || backup != 4 || p.Done != 0 || p.Cells != "b" || len(report.Proposals) > 0 {
		t.Fatal(err, p, calls, backup)
	}
	for i, part := range []string{"LL", "LR", "RL", "RR"} {
		b := p.Blocked[i]
		if b.Part != part || b.Attempts != 3 || !strings.Contains(b.Detail, "shared artifact") || strings.Contains(b.String(), "private") {
			t.Fatal(b)
		}
	}
}

func TestDiscoveryFallbackReportSchema(t *testing.T) {
	model := Settings{Provider: "codex", Model: "primary", Effort: "medium", Language: "pl"}
	fb := model
	fb.Model = "other"
	r := DiscoveryReport{Schema: "genesis.discovery/v1", Snapshot: strings.Repeat("a", 64), Groups: 2, Model: model, Fallback: &fb, FallbackGroups: []int{1, 2}, Proposals: []Inference{}}
	data, err := encode("discovery", r)
	if err != nil {
		t.Fatal(err)
	}
	var copy DiscoveryReport
	if err := validate("discovery", data, &copy); err != nil || copy.Fallback == nil || *copy.Fallback != fb || !slices.Equal(copy.FallbackGroups, r.FallbackGroups) {
		t.Fatal(err, copy)
	}
}

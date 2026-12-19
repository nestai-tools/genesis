package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func smallComparisons() (discoveryGroup, discoveryGroup) {
	a, b := repairGroup(), repairGroup()
	a.Premises = []Fact{a.Premises[0], a.Premises[2]}
	b.Premises = b.Premises[1:]
	return a, b
}
func packAnswer(id int, subject string) string {
	return fmt.Sprintf(`{"id":%d,"answer":%s}`, id, oneAnswer(subject))
}
func oneAnswer(subject string) string {
	return fmt.Sprintf(`{"proposals":[{"subject":"%s","target":"c","predicate":"p","reason":"ok","confidence":"high","evidence":["q%s","qc"]}]}`, subject, subject)
}
func TestDiscoveryPackCoverage(t *testing.T) {
	a, b := smallComparisons()
	g := packComparisons([]discoveryGroup{a, b})
	if len(g.Premises) != 3 || !slices.Equal(g.Comparisons[0].Premises, []int{1, 2}) || !slices.Equal(g.Comparisons[1].Premises, []int{3, 2}) {
		t.Fatal(g)
	}
	first, second := packAnswer(1, "a"), packAnswer(2, "b")
	for _, bad := range []string{first, first + "," + first, first + "," + packAnswer(3, "b"), first + "," + packAnswer(2, "a")} {
		if err := g.propose("snapshot", []byte(`{"comparisons":[`+bad+`]}`)); err == nil || len(g.Proposals) != 0 {
			t.Fatal(bad, g.Proposals)
		}
	}
	if err := g.propose("snapshot", []byte(`{"comparisons":[`+second+","+first+`]}`)); err != nil || len(g.Proposals) != 2 || g.Proposals[0].Subject != "a" {
		t.Fatal(err, g.Proposals)
	}
	var sizes []int
	p := discoveryPacker{yield: func(g discoveryGroup) { sizes = append(sizes, g.comparisons()) }}
	for range 5 {
		p.push(a)
	}
	b.Via = "y"
	p.push(b)
	b.Context = []string{strings.Repeat("x", 25000)}
	p.push(b)
	b.Labels["c"] = strings.Repeat("x", 25000)
	p.push(b)
	p.flush()
	if !slices.Equal(sizes, []int{4, 1, 2, 1}) {
		t.Fatal(sizes)
	}
}
func TestDiscoveryPackedWorkflow(t *testing.T) {
	for _, split := range []bool{false, true} {
		t.Run(fmt.Sprintf("split=%t", split), func(t *testing.T) {
			root := t.TempDir()
			a, b := smallComparisons()
			packs, individual, reviews := 0, 0, 0
			gen := func(_ context.Context, task Task) (json.RawMessage, error) {
				_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
				switch {
				case strings.Contains(string(task.Schema), `"verdicts"`):
					reviews++
					var in struct{ Proposals []Inference }
					if err := json.Unmarshal([]byte(raw), &in); err != nil || len(in.Proposals) != 2 || in.Proposals[0].Subject != "a" {
						return nil, fmt.Errorf("unexpected review %s", raw)
					}
					return []byte(fmt.Sprintf(`{"verdicts":[{"id":"%s","reason":"ok","decision":"accept"},{"id":"%s","reason":"ok","decision":"reject"}]}`, in.Proposals[0].ID, in.Proposals[1].ID)), nil
				case strings.Contains(string(task.Schema), `"comparisons"`):
					packs++
					if split {
						return []byte(`{"comparisons":[` + packAnswer(1, "a") + "," + packAnswer(2, "a") + `]}`), nil
					}
					return []byte(`{"comparisons":[` + packAnswer(2, "b") + "," + packAnswer(1, "a") + `]}`), nil
				default:
					individual++
					if strings.Contains(raw, `"qa"`) {
						return []byte(oneAnswer("a")), nil
					}
					return []byte(oneAnswer("b")), nil
				}
			}
			for range 2 {
				r := DiscoveryReport{Snapshot: strings.Repeat("a", 64), Groups: 1, Comparisons: 2}
				opt := WorkflowOptions{Settings: Settings{Provider: "host", Model: "fixture"}, Workers: 1}
				_, err := runDiscovery(t.Context(), root, &r, []discoveryGroup{packComparisons([]discoveryGroup{a, b})}, opt, gen)
				if err != nil || len(r.Proposals) != 2 || r.Proposals[0].verdict() != "accept" || r.Proposals[1].verdict() != "reject" {
					t.Fatal(err, r)
				}
			}
			if reviews != 1 || (!split && (packs != 1 || individual != 0)) || (split && (packs < 1 || individual != 2)) {
				t.Fatal(packs, individual, reviews)
			}
		})
	}
}

func TestDiscoveryIndexRefreshOrder(t *testing.T) {
	for _, test := range []struct {
		first      Step
		deferIndex bool
	}{
		{Step{Action: "knowledge.structural-discovery"}, true},
		{Step{Action: "schema.discover", Local: true}, true},
		{Step{Action: "knowledge.review"}, false},
		{Step{Action: "knowledge.temporal"}, false},
		{Step{Action: "knowledge.discover"}, false},
	} {
		out := scheduleIndexRefresh([]Step{test.first, {Action: "knowledge.temporal"}})
		if (out[0] == test.first) != test.deferIndex || out[2].Action != "knowledge.temporal" || len(out) != 3 {
			t.Fatal(out)
		}
	}
}

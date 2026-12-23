package analysis

import (
	"strings"
	"testing"
)

func TestAdaptiveSourceBudget(t *testing.T) {
	short := passage{Document: "first", path: "a", Block: 1, Text: "opłata"}
	other := passage{Document: "second", path: "b", Block: 1, Text: "opłata roczna"}
	big := passage{Document: "big", path: "c", Block: 2, Text: strings.Repeat("ź", 19000)}
	scope := questionScope{{}}
	plan := passageSelection{queues: [][]passage{{short}}}
	budget := func(n int) int { return scope.askBudget([]passageSelection{plan}, n) }
	if budget(1) != 2400 || budget(2) <= budget(1) || budget(1) >= maxAskBudget {
		t.Fatal(budget(1), budget(2))
	}
	plan.queues = append(plan.queues, []passage{other})
	if budget(1) != 3600 || budget(16) != maxAskBudget {
		t.Fatal(budget(1), budget(16))
	}
	plan.queues = append(plan.queues, []passage{big})
	blocks, cost, omitted := plan.selectPassages(budget(1))
	if len(blocks) != 3 || omitted != 0 || cost > budget(1) || blocks[2].Text != big.Text {
		t.Fatal(len(blocks), omitted, cost, budget(1))
	}
	blocks, cost, omitted = plan.selectPassages(1000)
	if len(blocks) != 2 || omitted != 1 || cost > 1000 {
		t.Fatal(len(blocks), omitted, cost)
	}
	ranked := rankRetrieved([]passage{short, other, short}, []string{"opłata", "roczna"})
	if len(ranked) != 2 || ranked[0].Document != "second" {
		t.Fatal(ranked)
	}
}

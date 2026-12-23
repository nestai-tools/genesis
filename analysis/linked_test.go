package analysis_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/projection"
)

func TestLinkedKnowledgeKeepsWorkspaceAndCitationIdentity(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	accept := func(dir, animal string) {
		t.Helper()
		modelRun(t, dir, "book", "structure", sections)
		k := strings.NewReplacer("Kota", animal, "Kot", animal).Replace(knowledge)
		r := modelRun(t, dir, "book", "knowledge", k)
		if _, err := analysis.ReviewChange(ctx, dir, proposalID(r), true, nil); err != nil {
			t.Fatal(err)
		}
	}
	other := t.TempDir()
	if _, err := genesis.Init(other, "rules"); err != nil {
		t.Fatal(err)
	}
	addText(t, other, "book", strings.Replace(example, "Kota", "Kruka", 1))
	accept(root, "Kota")
	accept(other, "Kruka")
	link := func(action string) {
		t.Helper()
		if _, err := genesis.WorkspaceLinks(root, action, "rules"); err != nil {
			t.Fatal(err)
		}
	}
	link("link")
	link("link")
	results, err := analysis.SearchLinked(ctx, root, analysis.NavigationOptions{Query: "Alicja", Type: "Person"})
	if err != nil || len(results.Hits) != 2 || results.Hits[0].WorkspaceID == results.Hits[1].WorkspaceID || results.Hits[1].Revision != 1 || results.Hits[1].Document != "book" {
		t.Fatal(results, err)
	}
	q := analysis.AskOptions{Query: "Kogo spotkała Alicja?"}
	local, err := analysis.Ask(ctx, root, q, nil)
	if err != nil || strings.Contains(local.Task.Prompt, "Kruka") {
		t.Fatal(local, err)
	}
	q.WithLinks = true
	request := func() analysis.AskResult {
		t.Helper()
		r, err := analysis.Ask(ctx, root, q, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	plan := request()
	if !strings.Contains(plan.Task.Prompt, "Kruka") || plan.Snapshot == local.Snapshot {
		t.Fatal(plan)
	}
	q.Ticket = plan.Task.Ticket
	q.Answer = []byte(`{"queries":["Alicja"]}`)
	task := request()
	_, input, _ := strings.Cut(task.Task.Prompt, "\nInput JSON\n")
	var payload struct{ Sources json.RawMessage }
	if err = json.Unmarshal([]byte(input), &payload); err != nil || projection.Tokens(string(payload.Sources)) != task.Tokens || task.Included != 2 || task.Tokens > task.Budget {
		t.Fatal(task, err)
	}
	q.Queries = task.Queries
	q.Ticket = task.Task.Ticket
	q.Answer = []byte(`{"status":"answered","claims":[{"text":"Kota i Kruka","citations":[{"source":1,"quote":"Kota."},{"source":2,"quote":"Kruka."}]}]}`)
	reply := request()
	if len(reply.Sources) != 2 || reply.Sources[0].Workspace != "demo" || reply.Sources[1].Workspace != "rules" || reply.Sources[0].WorkspaceID == reply.Sources[1].WorkspaceID || reply.Sources[0].Path != reply.Sources[1].Path || !strings.Contains(reply.Answer, "rules") {
		t.Fatal(reply)
	}
	link("unlink")
	if _, err = analysis.Ask(ctx, root, q, nil); err == nil {
		t.Fatal("replayed across changed permissions")
	}
	link("link")
	q = analysis.AskOptions{Query: "Alicja", WithLinks: true}
	calls := 0
	_, err = analysis.Ask(ctx, root, q, func(_ context.Context, _ analysis.Task) (json.RawMessage, error) {
		calls++
		if calls == 1 {
			return []byte(`{"queries":["Alicja"]}`), nil
		}
		link("unlink")
		return []byte(`{"status":"insufficient","claims":[]}`), nil
	})
	if err == nil || calls != 2 {
		t.Fatal("accepted changed access during inference", err)
	}
}

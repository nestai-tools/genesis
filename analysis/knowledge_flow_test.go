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
)

func modelRun(t *testing.T, root, id, stage, reply string) analysis.Result {
	t.Helper()
	opt := analysis.Options{ID: id, Stage: stage, Settings: analysis.Settings{Provider: "test"}}
	r, err := analysis.Analyze(t.Context(), root, opt, func(context.Context, analysis.Task) (json.RawMessage, error) { return []byte(reply), nil })
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func addText(t *testing.T, root, id, body string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "source.txt")
	if err := os.WriteFile(p, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := genesis.Add(root, p, id, nil); err != nil {
		t.Fatal(err)
	}
}

func proposalID(r analysis.Result) string { return strings.TrimSuffix(filepath.Base(r.Path), ".json") }

func TestParallelKnowledgeReviewAndMerge(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example+"\n\nKot wraca.")
	two := strings.Replace(sections, `}]}`, `},{"first":2,"last":2,"title":"Powrót","kind":"scena","summary":"Kot wraca","topics":[],"continues":false}]}`, 1)
	modelRun(t, root, "book", "structure", two)
	in := genesis.Input{Root: root, ID: "book", Parallel: true}
	v, err := genesis.Invoke(ctx, "analyze.knowledge", in, nil)
	if err != nil {
		t.Fatal(err)
	}
	task := v.(analysis.Result).Task
	if len(task.Parts) != 2 || task.Parts[1].Section.Title != "Powrót" {
		t.Fatal("missing semantic context")
	}
	part2 := `{"artifacts":[],"mentions":[{"artifact":"c","block":2,"name":"Kot","quote":"Kot wraca."}],"assertions":[],"relations":[]}`
	in.Ticket = task.Ticket
	in.Answer = []byte("[" + knowledge + "," + part2 + "]")
	in.ValidateOnly = true
	for _, bad := range []string{"[" + knowledge + "]", "[" + knowledge + "," + knowledge + "]", strings.Replace(string(in.Answer), `"block":2`, `"block":1`, 1), strings.Replace(string(in.Answer), `"name":"Kot"`, `"name":"X"`, 1)} {
		invalid := in
		invalid.Answer = []byte(bad)
		if _, err := genesis.Invoke(ctx, "analyze.knowledge", invalid, nil); err == nil {
			t.Fatal("accepted invalid answer", bad)
		}
	}
	v, err = genesis.Invoke(ctx, "analyze.knowledge", in, nil)
	if err != nil || v.(analysis.Result).Status != "valid" {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(filepath.Join(root, "knowledge")); len(entries) > 0 {
		t.Fatal("dry run wrote knowledge")
	}
	in.ValidateOnly = false
	v, err = genesis.Invoke(ctx, "analyze.knowledge", in, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := v.(analysis.Result)
	if r.Status != "proposed" || r.Knowledge.Mentions != 3 || r.Knowledge.Evidence != 4 || !strings.Contains(string(read(t, filepath.Join(root, r.Index))), "Alicja") {
		t.Fatalf("bad preview %+v", r)
	}
	id := proposalID(r)
	review, err := analysis.ReviewChange(ctx, root, id, false, nil)
	if err != nil || review.Status != "proposed" || len(review.Matches) != 0 {
		t.Fatal(review, err)
	}
	accepted, err := analysis.ReviewChange(ctx, root, id, true, nil)
	if err != nil || accepted.Status != "accepted" || accepted.Counts.Artifacts != 2 {
		t.Fatal(accepted, err)
	}
	if _, err = analysis.ReviewChange(ctx, root, id, true, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(read(t, filepath.Join(root, accepted.Index))), "Baza wiedzy") {
		t.Fatal("missing accepted cards")
	}
	if _, err := genesis.Invoke(ctx, "analyze.knowledge", in, nil); err == nil || !strings.Contains(err.Error(), "stale ticket") {
		t.Fatalf("replayed against new identities: %v", err)
	}
	addText(t, root, "other", example)
	modelRun(t, root, "other", "structure", sections)
	change := proposalID(modelRun(t, root, "other", "knowledge", knowledge))
	review, err = analysis.ReviewChange(ctx, root, change, false, nil)
	if err != nil || len(review.Matches) != 2 {
		t.Fatal(review, err)
	}
	if _, err := analysis.ReviewChange(ctx, root, change, true, nil); err == nil {
		t.Fatal("auto merged ambiguous names")
	}
	decision := map[string]string{}
	for _, m := range review.Matches {
		decision[m.Incoming] = m.Candidate
	}
	combined, err := analysis.ReviewChange(ctx, root, change, true, decision)
	if err != nil || combined.Counts.Artifacts != 2 || combined.Counts.Relations != 2 || combined.Counts.Mentions != 5 {
		t.Fatal(combined, err)
	}
	card := string(read(t, filepath.Join(root, "knowledge/artifacts", review.Matches[0].Candidate+".md")))
	if !strings.Contains(card, "documents/book/sections/") || !strings.Contains(card, "documents/other/sections/") {
		t.Fatal("lost distinct evidence", card)
	}
}

func TestStrictCrosscheck(t *testing.T) {
	root := sample(t, example)
	ctx := t.Context()
	modelRun(t, root, "book", "structure", sections)
	proposal := modelRun(t, root, "book", "knowledge", knowledge)
	addText(t, root, "second", "Kotlet i Alicja.")
	modelRun(t, root, "second", "structure", sections)
	addText(t, root, "raw", "Brak struktury.")
	opt := analysis.CheckOptions{GroupSize: 1, Workers: 4}
	plan, err := analysis.Crosscheck(ctx, root, opt)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Documents != 2 || plan.Artifacts != 2 || plan.Checks != 4 || plan.Pairs != 4 || plan.Sections != 4 || len(plan.Skipped) != 1 || len(plan.Plan.Changes) != 1 {
		t.Fatalf("bad plan %+v", plan)
	}
	recheck, err := analysis.Crosscheck(ctx, root, analysis.CheckOptions{GroupSize: 1, Workers: 1})
	if err != nil || recheck.Ticket != plan.Ticket {
		t.Fatal("worker count changed plan", err)
	}
	var answers []analysis.CheckAnswer
	for _, job := range plan.Plan.Jobs {
		a := plan.Plan.Groups[job.Group-1][0]
		reply := analysis.CheckAnswer{Group: job.Group, Document: job.Document, Sections: []int{1}, Artifacts: []string{a.ID}, Findings: []analysis.Finding{}}
		if job.Document == "second" {
			switch a.Label {
			case "Kot":
				if len(job.Matches) > 0 {
					t.Fatal("partial word matched Kotlet")
				}
			case "Alicja":
				if len(job.Matches[a.ID]) != 1 {
					t.Fatal("missing hit")
				}
				reply.Findings = append(reply.Findings, analysis.Finding{Artifact: a.ID, Block: 1, Kind: "mention", Quote: "Kotlet i Alicja.", Name: "Alicja", Note: "Kolejna wzmianka."})
			}
		}
		answers = append(answers, reply)
	}
	raw, _ := json.Marshal(answers)
	opt.Ticket = plan.Ticket
	for _, bad := range []string{"[]", strings.Replace(string(raw), "Kotlet", "X", 1), strings.Replace(string(raw), `"reviewed_sections":[1]`, `"reviewed_sections":[]`, 1), strings.Replace(string(raw), `"group":1`, `"group":2`, 1), strings.Replace(string(raw), `"findings":[]`, `"findings":null`, 1)} {
		opt.Answer = []byte(bad)
		if _, err := analysis.Crosscheck(ctx, root, opt); err == nil {
			t.Fatal("accepted incomplete report", bad)
		}
	}
	opt.Answer = raw
	checked, err := analysis.Crosscheck(ctx, root, opt)
	if err != nil || checked.Findings != 1 || !strings.Contains(string(read(t, filepath.Join(root, checked.Index))), "Kolejna wzmianka.") {
		t.Fatal(checked, err)
	}
	if _, err := os.Stat(filepath.Join(root, "knowledge/artifacts")); !os.IsNotExist(err) {
		t.Fatal("check accepted knowledge")
	}
	addText(t, root, "book", "New version")
	if _, err := analysis.Crosscheck(ctx, root, opt); err == nil {
		t.Fatal("submitted after source change")
	}
	if _, err := analysis.ReviewChange(ctx, root, proposalID(proposal), true, nil); err == nil {
		t.Fatal("stale acceptance")
	}
}

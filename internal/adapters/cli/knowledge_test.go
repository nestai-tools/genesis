package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/projection"
)

func TestKnowledgeCommands(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "library")
	t.Chdir("library")
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("story.txt", "Alicja spotyka Kota.")
	runJSON[genesis.AddResult](t, "add", "story.txt", "--id", "book", "--json")
	submit := func(stage, answer string) analysis.Result {
		t.Helper()
		plan := runJSON[analysis.Result](t, "analyze", "book", "--stage", stage, "--prepare", "--parallel")
		write("answer.json", "["+answer+"]")
		return runJSON[analysis.Result](t, "analyze", "book", "--stage", stage, "--parallel", "--ticket", plan.Task.Ticket, "--submit", "answer.json")
	}
	submit("structure", `{"document_type":"bajka","sections":[{"first":1,"last":1,"title":"Spotkanie","kind":"scena","summary":"Alicja i Kot","topics":[],"continues":false}]}`)
	original := submit("knowledge", `{"artifacts":[{"key":"a","label":"Alicja","aliases":[],"type":"Person","description":"Bohaterka"}],"mentions":[{"artifact":"a","name":"Alicja","quote":"Alicja","block":1}],"assertions":[{"subject":"a","predicate":"spotyka","value":"zwierzę","block":1,"quote":"Alicja spotyka Kota."}],"relations":[]}`)
	change := strings.TrimSuffix(filepath.Base(original.Path), ".gfb")
	review := runJSON[analysis.Review](t, "knowledge", "review", change)
	if review.Index != original.Index || review.Status != "proposed" {
		t.Fatalf("review %+v", review)
	}
	bookImages(t, "scan.epub", sampleJPEG(t), `<img src="../Images/x%20y.JPEG"/>`)
	runJSON[genesis.AddResult](t, "add", "scan.epub", "--id", "scan", "--json")
	scan := runJSON[analysis.CheckResult](t, "knowledge", "crosscheck", "--workers", "2", "--prepare")
	if len(scan.Skipped) != 1 || !strings.Contains(scan.Skipped[0], "scan r1 · brak tekstu") {
		t.Fatal(scan.Skipped)
	}
	a := scan.Plan.Groups[0][0]
	replies := []analysis.CheckAnswer{{Group: 1, Document: "book", Sections: []int{1}, Artifacts: []string{a.ID}, Findings: []analysis.Finding{
		{Artifact: a.ID, Block: 1, Kind: "mention", Quote: "Alicja spotyka", Name: "Alicja", Note: "Szerszy kontekst"},
		{Artifact: a.ID, Block: 1, Kind: "ambiguous", Quote: "Kota", Note: "Czy to imię?"},
	}}}
	raw, _ := json.Marshal(replies)
	write("checks.json", string(raw))
	report := runJSON[analysis.CheckResult](t, "knowledge", "crosscheck", "--ticket", scan.Ticket, "--submit", "checks.json")
	var d struct{ Assertions []struct{ ID string } }
	if err := wire.Unmarshal(readFile(t, original.Path), &d); err != nil {
		t.Fatal(err)
	}
	patch := analysis.KnowledgePatch{Report: filepath.Base(filepath.Dir(report.Path)), Corrections: map[string]string{d.Assertions[0].ID: "Kota"}, Include: []int{2}}
	if _, err := analysis.ReviseChange(t.Context(), ".", change, patch); err == nil {
		t.Fatal("imported ambiguity")
	}
	patch.Include = []int{1}
	patch.Corrections[a.ID] = "Bohaterka spotkania z Kotem"
	raw, _ = json.Marshal(patch)
	write("patch.json", string(raw))
	result := runJSON[analysis.Result](t, "knowledge", "revise", change, "--patch", "patch.json")
	revised := strings.TrimSuffix(filepath.Base(result.Path), ".gfb")
	var edited struct{ Assertions []struct{ Value string } }
	readRecord(t, result.Path, &edited)
	if change == revised || result.Knowledge.Mentions != 2 || len(edited.Assertions) == 0 || edited.Assertions[0].Value != "Kota" || !strings.Contains(string(readFile(t, result.Path)), patch.Corrections[a.ID]) {
		t.Fatal(result)
	}
	if _, err := analysis.ReviewChange(t.Context(), ".", change, true, nil); err == nil {
		t.Fatal("accepted superseded proposal")
	}
	if active := runJSON[analysis.CheckResult](t, "knowledge", "crosscheck", "--prepare"); len(active.Plan.Changes) != 1 || active.Plan.Changes[0] != revised || active.Artifacts != 1 {
		t.Fatal("old proposal still active")
	}
	accepted := runJSON[analysis.Review](t, "knowledge", "accept", revised)
	index := string(readFile(t, accepted.Index))
	if accepted.Status != "accepted" || strings.Contains(index, "Propozycje do przeglądu") || !strings.Contains(index, "crosschecks/") || !strings.Contains(index, "artifacts/"+a.ID+".md") {
		t.Fatal(index)
	}
	t.Run("question", func(t *testing.T) {
		const question = "Kogo spotyka Alicja?"
		first := runJSON[analysis.AskResult](t, "ask", question, "--prepare")
		write("queries.json", `{"queries":["Alicja"]}`)
		next := runJSON[analysis.AskResult](t, "ask", "--submit", "queries.json", question, "--ticket", first.Task.Ticket)
		write("reply.json", `{"status":"answered","claims":[{"text":"Kota.","citations":[{"source":1,"quote":"spotyka Kota"}]}]}`)
		final := runJSON[analysis.AskResult](t, "ask", question, "--queries", "queries.json", "--submit", "reply.json", "--ticket", next.Task.Ticket)
		if final.Status != "answered" || len(final.Sources) != 1 || final.Sources[0].Block != 1 || !strings.Contains(final.Answer, "documents/book/sections/0001.md") {
			t.Fatal(final)
		}
		pending := runJSON[analysis.ResearchResult](t, "research", question, "--prepare", "--rounds", "1")
		for _, reply := range []string{
			`{"actions":[{"tool":"search","query":"Alicja"}]}`,
			string(readFile(t, "reply.json")),
			`{"complete":true,"verdicts":[{"claim":1,"decision":"supported"}]}`,
		} {
			data, err := json.MarshalIndent(pending, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			write("pending.json", string(data))
			write("step.json", reply)
			pending = runJSON[analysis.ResearchResult](t, "research", question, "--rounds", "1", "--state", "pending.json", "--submit", "step.json", "--ticket", pending.Task.Ticket)
		}
		if pending.Answer != final.Answer || !pending.Verified || pending.Status != "answered" || pending.Stop != "round_limit" {
			t.Fatal(pending)
		}
		// Exercise the two provider invocations without sending test data out.
		bin := t.TempDir()
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		const script = `#!/bin/sh
set -eu
input=$(cat)
case "$input" in
 *'"document":"book","artifacts":'*) result='{"findings":[]}' ;;
 *'"stage":"research-plan"'*) result='{"actions":[{"tool":"search","query":"Alicja"}]}' ;;
 *'"stage":"research-verify"'*) result='{"complete":true,"verdicts":[{"claim":1,"decision":"supported"}]}' ;;
 *'"stage":"ask-plan"'*) result='{"queries":["Alicja"]}' ;;
 *'"Alicja spotyka Kota."'*) result='{"status":"answered","claims":[{"text":"Kota.","citations":[{"source":1,"quote":"spotyka Kota"}]}]}' ;;
 *) exit 2 ;;
esac
case "$1" in
 exec) test -s schema.json && echo "$result" >answer.json ;;
 -p) echo "{\"is_error\":false,\"structured_output\":$result}" ;;
 *) exit 3 ;;
esac
`
		for _, provider := range []string{"codex", "claude"} {
			if err := os.WriteFile(filepath.Join(bin, provider), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			check := runJSON[analysis.CheckResult](t, "knowledge", "crosscheck", "--auto", "--provider", provider, "--json")
			if check.Status != "reviewed" || check.Plan != nil || check.Index == "" || check.Findings != 0 || check.StrictBatches != 1 {
				t.Fatal(check)
			}
			progress, err := analysis.ReadProgress(".")
			if err != nil || progress == nil || progress.Model == nil || progress.Model.Provider != provider || progress.Model.Model != check.Model.Model || progress.Stage != "knowledge.crosscheck" || progress.Phase != "complete" || !progress.Tasks[0].Finished || progress.Tasks[0].Done != 1 {
				t.Fatal(progress, err)
			}
			direct := runJSON[analysis.AskResult](t, "ask", question, "--provider", provider, "--json")
			investigation := runJSON[analysis.ResearchResult](t, "research", question, "--provider", provider, "--json", "--rounds", "1")
			if !investigation.Verified || investigation.Answer != final.Answer {
				t.Fatal(investigation)
			}
			if direct.Answer != final.Answer {
				t.Fatal(direct)
			}
		}
	})
	// A second extraction declares another identity of the same name.
	again := submit("knowledge", `{"artifacts":[{"key":"a","label":"Alicja","aliases":[],"type":"Person","description":"Imienniczka"}],"mentions":[{"artifact":"a","name":"Alicja","quote":"Alicja","block":1}],"assertions":[],"relations":[]}`)
	next := strings.TrimSuffix(filepath.Base(again.Path), ".gfb")
	plan := runJSON[analysis.Review](t, "knowledge", "review", next, "--auto", "--prepare")
	if plan.Task == nil || len(plan.Matches) != 1 {
		t.Fatal(plan)
	}
	m := plan.Matches[0]
	choice := analysis.Decision{Incoming: m.Incoming, Target: m.Candidate, Confidence: "high", Reason: "Obie analizy wskazują to samo wystąpienie."}
	raw, _ = json.Marshal(map[string]any{"decisions": []analysis.Decision{choice}})
	write("review.json", string(raw))
	for _, bad := range [][]string{
		{"--prepare"}, {"--auto", "--ticket", "x"}, {"--auto", "--prepare", "--provider", "codex"},
		{"--override", m.Incoming + "=separate"}, {"--reason", "x"},
		{"--auto", "--override", m.Incoming + "=separate", "--reason", "x"},
	} {
		if code := Run(append([]string{"knowledge", "review", next}, bad...), io.Discard, io.Discard); code != 2 {
			t.Fatal(bad, code)
		}
	}
	merged := runJSON[analysis.Review](t, "knowledge", "review", next, "--auto", "--submit", "review.json", "--ticket", plan.Task.Ticket)
	if merged.Counts.Artifacts != 1 || merged.Counts.Mentions != 2 {
		t.Fatal(merged)
	}
	split := runJSON[analysis.Review](t, "knowledge", "review", next, "--override", m.Incoming+"=separate", "--reason", "Test rozdzielenia.")
	if split.Counts.Artifacts != 2 || split.Counts.Mentions != 3 || split.Counts.Evidence != merged.Counts.Evidence {
		t.Fatal(split)
	}
	restored := runJSON[analysis.Review](t, "knowledge", "review", next, "--override", m.Incoming+"="+m.Candidate, "--reason", "Ponowne scalenie.")
	if restored.Counts != merged.Counts || len(restored.History) != 3 {
		t.Fatal(restored)
	}
	if got := runJSON[analysis.Review](t, "knowledge", "review", next); got.Counts != merged.Counts || got.Decisions[m.Incoming] != m.Candidate {
		t.Fatal(got)
	}
	t.Chdir("..")
	match := runJSON[analysis.Navigation](t, "search", "--workspace", "library", "Alicja", "--type", "Person", "--json")
	if len(match.Matches) != 1 || match.Matches[0].ID != a.ID {
		t.Fatal(match)
	}
	for _, action := range []string{"artifact", "relations", "timeline"} {
		got := runJSON[analysis.Navigation](t, action, a.ID, "--workspace", "library", "--json")
		if got.Entity.ID != a.ID || got.Snapshot != match.Snapshot || len(got.Entity.Reviews) != 1 {
			t.Fatal(got)
		}
	}
	got := runJSON[analysis.Navigation](t, "context", "Alicja", "--workspace", "library", "--budget", "500", "--json")
	if got.Context.Tokens > 500 || got.Context.Evidence == 0 {
		t.Fatal(got)
	}
	viewPlan := runJSON[projection.Plan](t, "project", "knowledge", "--plan", "--workspace", "library", "--json")
	if viewPlan.Built != 0 || len(viewPlan.Changed) > 0 || viewPlan.Snapshot != match.Snapshot {
		t.Fatal(viewPlan)
	}
	for _, bad := range [][]string{{"context", "x", "--budget", "0"}, {"relations", a.ID, "--depth", "-1"}, {"search", "x", "--limit", "0"}, {"project", "knowledge", "x"}} {
		if Run(bad, io.Discard, io.Discard) != 2 {
			t.Fatal("invalid arguments accepted", bad)
		}
	}
}

func TestCrosscheckProviderFlags(t *testing.T) {
	for _, args := range [][]string{
		{}, {"--plan", "--reuse-from", "default:high"}, {"--auto", "--prepare"}, {"--auto", "--plan"}, {"--auto", "--submit", "answer", "--ticket", "abc"},
		{"--auto", "--ticket", "abc"}, {"--auto", "--workers", "33"}, {"--auto", "--mode", "fast"},
		{"--provider", "codex", "--plan"}, {"--effort", "low", "--prepare"}, {"--auto", "--group-size", "0"},
	} {
		if Run(append([]string{"knowledge", "crosscheck"}, args...), io.Discard, io.Discard) != 2 {
			t.Fatal("invalid cross-check options accepted", args)
		}
	}
}

package cli

import (
	"bytes"
	"io"
	"os"
	"reflect"
	"testing"

	"github.com/nestai-tools/genesis/ai"
	"github.com/nestai-tools/genesis/analysis"
)

func TestWorkflowCLI(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "demo")
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("demo/genesis.models.json", `{"knowledge.crosscheck":{"codex":{"model":"example","effort":"low"}}}`)
	models := runJSON[ai.Models](t, "ai", "models", "--workspace", "demo", "--provider", "codex", "--json")
	if models["knowledge.crosscheck"] != nil || models["knowledge.review"] == nil {
		t.Fatal(models)
	}
	write("input.txt", "Żółta łódź.")
	runJSON[map[string]any](t, "add", "input.txt", "--workspace", "demo", "--id", "note", "--json")
	plan := runJSON[analysis.WorkPlan](t, "plan", "--workspace", "demo", "--json")
	preview := runJSON[analysis.WorkPlan](t, "process", "--workspace", "demo", "--dry-run", "--json")
	if plan.ReconcileEnabled || !reflect.DeepEqual(plan, preview) || plan.Next == nil || plan.Next.Action != "analyze.structure" {
		t.Fatal(preview)
	}
	with := runJSON[analysis.WorkPlan](t, "plan", "--workspace", "demo", "--reconcile", "--json")
	withPreview := runJSON[analysis.WorkPlan](t, "process", "--workspace", "demo", "--dry-run", "--reconcile", "--json")
	if !with.ReconcileEnabled || !reflect.DeepEqual(with, withPreview) {
		t.Fatal(with, withPreview)
	}
	var hint bytes.Buffer
	showStatus(&hint, with.WorkspaceStatus)
	if !bytes.Contains(hint.Bytes(), []byte("genesis plan --reconcile or genesis process --reconcile")) {
		t.Fatal(hint.String())
	}
	requested := runJSON[analysis.ProcessResult](t, "process", "--workspace", "demo", "--reconcile", "--prepare")
	if !requested.State.ReconcileEnabled {
		t.Fatal(requested)
	}
	pending := runJSON[analysis.ProcessResult](t, "process", "--workspace", "demo", "--prepare")
	submit := func(body string) analysis.ProcessResult {
		t.Helper()
		if pending.Task == nil {
			t.Fatal(pending)
		}
		write("answer.json", body)
		return runJSON[analysis.ProcessResult](t, "process", "--workspace", "demo", "--submit", "answer.json", "--ticket", pending.Task.Ticket)
	}
	pending = submit(`{"document_type":"notatka","sections":[{"first":1,"last":1,"kind":"opis","title":"Łódź","summary":"Kolor łodzi","topics":[],"continues":false}]}`)
	if pending.Next == nil || pending.Next.Action != "analyze.knowledge" {
		t.Fatal(pending)
	}
	pending = submit(`{"artifacts":[{"key":"a","label":"łódź","type":"Thing","aliases":[],"description":"Pojazd"}],"mentions":[{"artifact":"a","block":1,"quote":"łódź","name":"łódź"}],"assertions":[{"subject":"a","predicate":"kolor","value":"żółty","block":1,"quote":"Żółta łódź."}],"relations":[]}`)
	if pending.Next == nil || pending.Next.Action != "knowledge.temporal" {
		t.Fatal(pending)
	}
	done := submit(`{"events":[],"links":[]}`)
	if done.Status != "complete" || done.State.Pending != 0 || done.State.Counts.Artifacts != 1 {
		t.Fatal(done)
	}
	status := runJSON[analysis.WorkspaceStatus](t, "status", "--workspace", "demo", "--json")
	if status.Status != "ready" || status.Documents[0].Delta != "" {
		t.Fatal(status)
	}
	previewRelations := runJSON[analysis.DiscoveryResult](t, "knowledge", "discover", "--workspace", "demo", "--plan", "--json")
	if previewRelations.Status != "planned" || previewRelations.PendingGroups != 0 || previewRelations.Task != nil {
		t.Fatal(previewRelations)
	}
	if Run([]string{"knowledge", "discover", "--plan", "--prepare", "--workspace", "demo"}, io.Discard, io.Discard) == 0 {
		t.Fatal("discovery plan accepted --prepare")
	}
	temporal := runJSON[analysis.SynthesisResult](t, "knowledge", "temporal", "--workspace", "demo", "--json")
	previewTime := runJSON[analysis.SynthesisResult](t, "knowledge", "temporal-discovery", "--workspace", "demo", "--plan", "--json")
	if previewTime.Status != "planned" || previewTime.Counts["groups"] != 0 || previewTime.Task != nil {
		t.Fatal(previewTime)
	}
	if Run([]string{"knowledge", "temporal-discovery", "--plan", "--prepare", "--workspace", "demo"}, io.Discard, io.Discard) == 0 {
		t.Fatal("plan accepted a prepare request")
	}
	noEvents := runJSON[analysis.SynthesisResult](t, "knowledge", "temporal-discovery", "--workspace", "demo", "--prepare")
	if noEvents.Status != "no_candidates" {
		t.Fatal(noEvents)
	}
	reconcile := runJSON[analysis.SynthesisResult](t, "knowledge", "reconcile", "--workspace", "demo", "--prepare")
	timeline := runJSON[analysis.Navigation](t, "timeline", "--workspace", "demo", "--from", "1750", "--to", "1800", "--json")
	if temporal.Status != "complete" || temporal.Index != status.Temporal || temporal.Temporal == nil || reconcile.Status != "no_candidates" || timeline.Total != 0 {
		t.Fatal(temporal, reconcile, timeline)
	}
	delta := runJSON[analysis.DeltaResult](t, "knowledge", "delta", "note", "--workspace", "demo", "--json")
	alias := runJSON[analysis.DeltaResult](t, "diff", "note", "--knowledge", "--workspace", "demo", "--json")
	if delta.Status != "no_previous_revision" || delta.Task != nil || delta.Index != "" || !reflect.DeepEqual(delta, alias) {
		t.Fatal(delta, alias)
	}
	var info bytes.Buffer
	if Run([]string{"knowledge", "delta", "note", "--workspace", "demo"}, &info, io.Discard) != 0 || !bytes.Contains(info.Bytes(), []byte("no previous accepted revision")) {
		t.Fatal(info.String())
	}
	for _, args := range [][]string{{"status"}, {"plan"}, {"process"}, {"knowledge", "delta", "note"}} {
		var out bytes.Buffer
		if code := Run(append(args, "--workspace", "demo"), &out, io.Discard); code != 0 || out.Len() == 0 {
			t.Fatal(args, code)
		}
	}
	for _, args := range [][]string{
		{"timeline", "--from", "0"}, {"timeline", "--to", "10000"}, {"timeline", "--from", "1800", "--to", "1750"},
		{"knowledge", "temporal", "--override", "id=accept"}, {"knowledge", "reconcile", "--reason", "no target"},
		{"process", "--batch-sections", "0"}, {"process", "--batch-bytes", "64001"}, {"process", "--adaptive-batching", "--prepare"},
		{"process", "--smart-grouping", "--prepare"},
		{"knowledge", "discover", "--override", "foo=accept"}, {"knowledge", "discover", "--reason", "no target"}, {"knowledge", "discover", "--override", "id=unknown", "--reason", "test"}, {"knowledge", "discover", "--prepare", "--provider", "codex"},
		{"process", "--prepare", "--provider", "codex"}, {"process", "--submit", "answer.json"}, {"process", "--workers", "0"}, {"process", "--dry-run", "--prepare"}, {"plan", "--group-size", "0"}, {"plan", "--crosscheck", "unknown"}, {"status", "note"}, {"knowledge", "delta"}} {
		if code := Run(append(args, "--workspace", "demo"), io.Discard, io.Discard); code == 0 {
			t.Fatal(args)
		}
	}
}

func TestWatchControlFlags(t *testing.T) {
	for _, args := range [][]string{
		{"knowledge", "temporal-discovery", "--retry-blocked", "--prepare"},
		{"knowledge", "temporal-discovery", "--retry-blocked", "--model", "different"},
		{"knowledge", "temporal-discovery", "--expect-run", "old"},
		{"status", "--workers", "2"},
		{"status", "--watch", "--workers", "0"},
		{"status", "--watch", "--workers", "33"},
		{"status", "--watch", "--json", "--workers", "16"},
		{"status", "--watch", "--a2ui", "--workers", "2"},
		{"process", "--next", "--until", "structure"},
		{"process", "--next", "--dry-run"},
		{"process", "--review-series"},
		{"process", "--next", "--review-series", "--prepare"},
		{"process", "--next", "--prepare"},
		{"process", "--expect-step", "stale"},
	} {
		if got := Run(args, io.Discard, io.Discard); got != 2 {
			t.Errorf("%v returned %d, want usage error", args, got)
		}
	}
}

func TestCLIUntilStructure(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "demo", "--profile", "grants")
	if err := os.WriteFile("input.txt", []byte("Łódź."), 0600); err != nil {
		t.Fatal(err)
	}
	runJSON[map[string]any](t, "add", "input.txt", "--workspace", "demo", "--id", "note", "--json")
	args := []string{"process", "--workspace", "demo", "--until", "structure", "--workers", "8"}
	preview := runJSON[analysis.WorkPlan](t, append(args, "--dry-run", "--json")...)
	plan := runJSON[analysis.WorkPlan](t, "plan", "--workspace", "demo", "--until", "structure", "--json")
	if !reflect.DeepEqual(preview, plan) || len(plan.Steps) != 1 || plan.Steps[0].Action != "analyze.structure" {
		t.Fatal(preview)
	}
	knowledge := runJSON[analysis.WorkPlan](t, "plan", "--workspace", "demo", "--until", "knowledge", "--json")
	providerPlan := runJSON[analysis.WorkPlan](t, "process", "--workspace", "demo", "--until", "knowledge", "--dry-run", "--json")
	if len(providerPlan.Steps) != 4 || providerPlan.Steps[3].Action != "knowledge.verify" {
		t.Fatal(providerPlan)
	}
	if !reflect.DeepEqual(knowledge, providerPlan) || knowledge.Steps[2].Action != "analyze.knowledge" {
		t.Fatal(knowledge)
	}
	for _, value := range []string{"", "review", "structures"} {
		if Run([]string{"process", "--workspace", "demo", "--until", value, "--dry-run"}, io.Discard, io.Discard) == 0 {
			t.Fatal(value)
		}
	}
	p := runJSON[analysis.ProcessResult](t, append(args, "--prepare")...)
	if p.Task == nil {
		t.Fatal(p)
	}
	if err := os.WriteFile("answer.json", []byte(`{"document_type":"notatka","sections":[{"first":1,"last":1,"kind":"opis","title":"Łódź","summary":"Łódź","topics":[],"continues":false}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	submit := []string{"--submit", "answer.json", "--ticket", p.Task.Ticket}
	if Run(append([]string{"process", "--workspace", "demo"}, submit...), io.Discard, io.Discard) == 0 {
		t.Fatal("scope lost on submit")
	}
	done := runJSON[analysis.ProcessResult](t, append(args, submit...)...)
	if done.Status != "complete" || done.Task != nil || !done.State.Documents[0].Markdown {
		t.Fatal(done)
	}
}

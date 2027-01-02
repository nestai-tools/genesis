package cli

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/skills"
)

func TestAnalyzeFromAnotherDirectory(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "demo")
	if err := os.WriteFile("note.txt", []byte("Żółta łódź."), 0600); err != nil {
		t.Fatal(err)
	}
	runJSON[map[string]any](t, "add", "note.txt", "--workspace", "demo", "--id", "note", "--json")
	actions := runJSON[[]skills.Action](t, "skills", "--json")
	if len(actions) != len(skills.Actions()) {
		t.Fatal("missing actions")
	}
	pending := runJSON[analysis.Result](t, "analyze", "--stage", "structure", "note", "--workspace", "demo", "--prepare")
	if pending.Task == nil || !strings.Contains(pending.Task.Prompt, "Żółta łódź") {
		t.Fatalf("%+v", pending)
	}
	if err := os.WriteFile("result.json", []byte(`{"document_type":"notatka","sections":[{"first":1,"last":1,"kind":"opis","title":"Łódź","summary":"Kolor łodzi","topics":[],"continues":false}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	done := runJSON[analysis.Result](t, "analyze", "note", "--workspace", "demo", "--submit", "result.json", "--ticket", pending.Task.Ticket)
	if done.Status != "complete" || done.Index == "" {
		t.Fatalf("%+v", done)
	}
	again := runJSON[analysis.Result](t, "project", "markdown", "note", "--workspace", "demo", "--json")
	if again.Index != done.Index {
		t.Fatal("index changed")
	}
	var stderr bytes.Buffer
	if code := Run([]string{"analyze", "note", "--workspace", "demo", "--prepare", "--provider", "codex"}, io.Discard, &stderr); code != 2 {
		t.Fatal("mixed agent and provider modes", code)
	}
}

func TestOptionalSystemOne(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := t.TempDir()
	flags := analysis.Settings{Provider: "codex", Model: "extraction", Effort: "high", Language: "pl"}
	const role = "knowledge.verify.system-one"
	choose := func() map[string]analysis.StageProvider {
		opts, err := processProviders(root, flags, analysis.Settings{})
		if err != nil {
			t.Fatal(err)
		}
		return opts
	}
	if _, ok := choose()[role]; ok {
		t.Fatal("unconfigured System One")
	}
	for _, p := range []string{"claude", "codex"} {
		config := `{"knowledge.verify.system-one":{"` + p + `":{"model":"fast","effort":"low"}}}`
		if err := os.WriteFile(root+"/genesis.models.json", []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
		got, ok := choose()[role]
		if ok != (p == "codex") || ok && (got.Settings.Model != "fast" || got.Settings.Effort != "low" || got.Generate == nil) {
			t.Fatal(p, got.Settings)
		}
	}
}

func TestKnowledgeProviderReuseSelection(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	config := `{"analyze.knowledge":{"codex":{"model":"gpt-6.3-astra","effort":"medium","reuse_from":{"model":"gpt-6.2-sol","effort":"medium"}}}}`
	if err := os.WriteFile("genesis.models.json", []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	flags := analysis.Settings{Provider: "codex", Model: "gpt-6.3-astra", Effort: "medium", Language: "pl"}
	opts, err := processProviders(root, flags, analysis.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	prior, ok := opts["analyze.knowledge.reuse"]
	if !ok || prior.Generate != nil || prior.Settings.Model != "gpt-6.2-sol" || prior.Settings.Language != flags.Language ||
		opts["analyze.knowledge"].Settings != flags || opts["analyze.knowledge"].Generate == nil {
		t.Fatal("wrong selection", prior.Settings)
	}
	flags.Effort = "high"
	opts, err = processProviders(root, flags, analysis.Settings{})
	if _, ok := opts["analyze.knowledge.reuse"]; err != nil || ok {
		t.Fatal("override activated replay", err)
	}
}

func TestDocumentHistoryAcrossWorkspaces(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "work")
	for i, body := range []string{"wydanie pierwsze", "wydanie drugie"} {
		if err := os.WriteFile("in.txt", []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		added := runJSON[genesis.AddResult](t, "add", "in.txt", "--workspace", "work", "--id", "x", "--json")
		if added.Revision != i+1 || added.Commit == "" {
			t.Fatal(added)
		}
	}
	hist := runJSON[[]genesis.HistoryEntry](t, "history", "--workspace", "work", "x", "--json")
	if len(hist) != 2 {
		t.Fatal(hist)
	}
	var out, diagnostic bytes.Buffer
	if code := Run([]string{"show", "x", "--revision", "1", "--part", "original", "--sha256", hist[1].SHA256, "--workspace", "work"}, &out, &diagnostic); code != 0 || out.String() != "wydanie pierwsze" {
		t.Fatal(code, out.String(), diagnostic.String())
	}
	diff := runJSON[genesis.Difference](t, "diff", "x", "--from", "1", "--to", "2", "--workspace", "work", "--json")
	if !strings.Contains(diff.Patch, "+wydanie drugie") {
		t.Fatal(diff)
	}
	list := runJSON[[]genesis.DocumentSummary](t, "list", "--workspace", "work", "--json")
	if len(list) != 1 || list[0].LatestRevision != 2 {
		t.Fatal(list)
	}
}

func TestParallelAgentValidation(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "demo")
	if err := os.WriteFile("note.txt", []byte("Dokument."), 0600); err != nil {
		t.Fatal(err)
	}
	runJSON[genesis.AddResult](t, "add", "note.txt", "--workspace", "demo", "--id", "note", "--json")
	for _, args := range [][]string{
		{"--parallel"},
		{"--parallel", "--validate-only", "--stage", "knowledge"},
		{"--parallel", "--prepare", "--provider", "codex"},
		{"--validate-only", "--prepare"},
		{"--validate-only", "--provider", "claude"},
		{"--validate-only", "--submit", "answer.json", "--ticket", "abc"},
		{"--parallel", "--validate-only"},
	} {
		if code := Run(append([]string{"analyze", "note", "--workspace", "demo"}, args...), io.Discard, io.Discard); code != 2 {
			t.Errorf("accepted incompatible flags %v: %d", args, code)
		}
	}
	plan := runJSON[analysis.Result](t, "analyze", "note", "--workspace", "demo", "--parallel", "--prepare")
	if plan.Task == nil || len(plan.Task.Parts) != 1 || plan.Task.Parts[0].Blocks[0].Text != "Dokument." {
		t.Fatal("missing parallel input")
	}
	if err := os.WriteFile("drafts.json", []byte(`[{"document_type":"notatka","sections":[{"first":1,"last":1,"kind":"opis","title":"Tytuł","summary":"Opis","topics":[],"continues":false}]}]`), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"analyze", "note", "--workspace", "demo", "--parallel", "--submit", "drafts.json", "--ticket", plan.Task.Ticket}
	check := runJSON[analysis.Result](t, append(args, "--validate-only")...)
	done := runJSON[analysis.Result](t, args...)
	saved := runJSON[analysis.Result](t, "analyze", "note", "--workspace", "demo", "--validate-only")
	if check.Status != "valid" || done.Status != "complete" || saved.Status != "valid" || done.Index == "" || saved.Index != "" || *check.Validation != *done.Validation || *saved.Validation != *done.Validation {
		t.Fatalf("inconsistent results %+v %+v %+v", check, done, saved)
	}
}

func TestWorkspaceCommandsBelongToGit(t *testing.T) {
	for _, name := range []string{"snapshot", "restore", "branch", "merge"} {
		var stderr bytes.Buffer
		if code := Run([]string{name, "example"}, io.Discard, &stderr); code != 2 || !strings.Contains(stderr.String(), "unknown command") {
			t.Errorf("%s still accepted: %d %s", name, code, stderr.String())
		}
	}
	var stderr bytes.Buffer
	if code := Run([]string{"history", "--json"}, io.Discard, &stderr); code != 2 || !strings.Contains(stderr.String(), "git log") {
		t.Errorf("history requires a document ID: %d %s", code, stderr.String())
	}
}

func sampleEfforts(t *testing.T, root string) {
	t.Helper()
	if err := os.WriteFile(root+"/genesis.efforts.json", []byte(`{"codex":{"demo":["low","medium","high","xhigh"],"fast":["low"]}}`), 0600); err != nil {
		t.Fatal(err)
	}
}
func TestAutomaticVerificationLow(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	if err := os.WriteFile(root+"/genesis.init.json", []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	sampleEfforts(t, root)
	for _, test := range []struct {
		effort                    string
		skip, smart, system, want bool
	}{
		{"high", false, false, false, true}, {"high", false, true, false, true}, {"high", true, true, false, false}, {"low", false, false, false, false}, {"high", false, true, true, false},
	} {
		if test.system {
			if err := os.WriteFile(root+"/genesis.models.json", []byte(`{"knowledge.verify.system-one":{"codex":{"model":"fast","effort":"low"}}}`), 0600); err != nil {
				t.Fatal(err)
			}
		}
		selected := analysis.Settings{Provider: "codex", Model: "demo", Effort: test.effort, Language: "pl"}
		in := genesis.Input{Root: root, Settings: selected, SmartGrouping: test.smart, SkipVerifyLow: test.skip}
		if _, err := prepareProvider("process", &in); err != nil {
			t.Fatal(err)
		}
		low, ok := in.Providers["knowledge.verify.low"]
		if ok != test.want || ok && (low.Settings.Effort != "low" || low.Settings.Model != "demo" || low.Generate == nil) || in.Providers["knowledge.verify"].Settings != selected {
			t.Fatal(test, low.Settings)
		}
	}
}

func TestSmartProvider(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	if err := os.WriteFile(root+"/genesis.init.json", []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	sampleEfforts(t, root)
	for _, enabled := range []bool{false, true} {
		selected := analysis.Settings{Provider: "codex", Model: "demo", Effort: "high", Language: "pl"}
		in := genesis.Input{Root: root, Settings: selected, SmartGrouping: enabled}
		if _, err := prepareProvider("process", &in); err != nil {
			t.Fatal(err)
		}
		helper, ok := in.Providers["analyze.knowledge.assistant"]
		if ok != enabled || in.Providers["analyze.knowledge"].Settings != selected {
			t.Fatal("wrong model routing")
		}
		selected.Effort = "low"
		if enabled && (helper.Settings != selected || helper.Generate == nil) {
			t.Fatal(helper.Settings)
		}
	}
}

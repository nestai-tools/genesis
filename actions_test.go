package genesis_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/skills"
)

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestAgentInstallAndRefresh(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := t.TempDir()
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	guide := filepath.Join(root, "AGENTS.md")
	write(guide, "Private instructions")
	if _, err := genesis.Init(root, "demo"); err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Version int
		Actions []skills.Action
	}
	if err := json.Unmarshal(read(t, filepath.Join(root, "genesis.skills.json")), &catalog); err != nil {
		t.Fatal(err)
	}
	if catalog.Version != 1 || !reflect.DeepEqual(catalog.Actions, skills.Actions()) {
		t.Fatal("catalog drift")
	}
	seen := map[string]bool{}
	for _, a := range catalog.Actions {
		if seen[a.ID] {
			t.Fatal("duplicate action", a.ID)
		}
		seen[a.ID] = true
		if a.ID == "history" && !reflect.DeepEqual(a.Required, []string{"root", "id"}) {
			t.Fatal("document ID must be required for history")
		}
		instructions, err := skills.Instructions(a.Skill)
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{".agents", ".claude"} {
			if string(read(t, filepath.Join(root, dir, "skills", a.Skill, "SKILL.md"))) != instructions {
				t.Fatalf("%s not installed", a.Skill)
			}
		}
	}
	for _, name := range []string{"snapshot", "restore", "branch", "merge", "knowledge.crosscheck"} {
		if seen[name] {
			t.Errorf("unexpected action %q", name)
		}
		if _, err := genesis.Invoke(t.Context(), name, genesis.Input{Root: root, Name: "test"}, nil); err == nil || !strings.Contains(err.Error(), "unknown Genesis action") {
			t.Errorf("unexpected invocation result for %q: %v", name, err)
		}
	}
	if _, err := genesis.Invoke(t.Context(), "history", genesis.Input{Root: root}, nil); err == nil {
		t.Fatal("accepted workspace history without a document ID")
	}
	gitGuide, err := skills.Instructions("genesis-versions")
	if err != nil || !strings.Contains(gitGuide, "git log") {
		t.Fatal("missing native Git guidance", err)
	}
	for _, dir := range []string{".agents", ".claude"} {
		if string(read(t, filepath.Join(root, dir, "skills", "genesis-versions", "SKILL.md"))) != gitGuide {
			t.Fatal("missing Git guidance in", dir)
		}
	}
	edited := filepath.Join(root, ".agents", "skills", "genesis-add", "SKILL.md")
	missing := filepath.Join(root, ".claude", "skills", "genesis-add", "SKILL.md")
	write(edited, "User version")
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}
	if _, err := genesis.Init(root, ""); err != nil {
		t.Fatal(err)
	}
	if string(read(t, edited)) != "User version" || string(read(t, guide)) != "Private instructions" {
		t.Fatal("customizations lost")
	}
	if !strings.Contains(string(read(t, missing)), "genesis add") {
		t.Fatal("missing add after refresh")
	}
}

func TestUIActionsWithoutGenesisExecutable(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	ctx := t.Context()
	root := t.TempDir()
	if _, err := genesis.Invoke(ctx, "init", genesis.Input{Directory: root}, nil); err != nil {
		t.Fatal(err)
	}
	tools := t.TempDir()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(git, filepath.Join(tools, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools)
	path := filepath.Join(t.TempDir(), "book.md")
	if err := os.WriteFile(path, []byte("A small sample"), 0600); err != nil {
		t.Fatal(err)
	}
	in := genesis.Input{Root: root, Path: path, ID: "book", Tags: []string{"Book", "Demo"}}
	added, err := genesis.Invoke(ctx, "add", in, nil)
	if err != nil || added.(genesis.AddResult).Revision != 1 {
		t.Fatalf("%v %v", added, err)
	}
	docs, err := genesis.Invoke(ctx, "list.documents", in, nil)
	if err != nil || len(docs.([]genesis.DocumentSummary)) != 1 {
		t.Fatalf("%v %v", docs, err)
	}
	out, err := genesis.Invoke(ctx, "analyze.structure", in, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if !strings.Contains(task.Prompt, "A small sample") {
			t.Fatal(task.Prompt)
		}
		return []byte(`{"document_type":"note","sections":[{"first":1,"last":1,"title":"Note","kind":"note","summary":"A small sample","topics":[],"continues":false}]}`), nil
	})
	if err != nil || out.(analysis.Result).Status != "complete" {
		t.Fatalf("%v %v", out, err)
	}
	next, err := genesis.Invoke(ctx, "analyze.knowledge", in, nil)
	if err != nil || next.(analysis.Result).Task == nil {
		t.Fatalf("%v %v", next, err)
	}
	in.Ticket = next.(analysis.Result).Task.Ticket
	in.Answer = []byte(`{"artifacts":[],"mentions":[],"assertions":[],"relations":[]}`)
	proposed, err := genesis.Invoke(ctx, "analyze.knowledge", in, nil)
	if err != nil || proposed.(analysis.Result).Status != "proposed" {
		t.Fatalf("%v %v", proposed, err)
	}
	if _, err := genesis.Invoke(ctx, "project.markdown", in, nil); err != nil {
		t.Fatal(err)
	}
	entries, err := genesis.Invoke(ctx, "history", in, nil)
	if err != nil {
		t.Fatal(err)
	}
	history := entries.([]genesis.HistoryEntry)
	if len(history) != 3 || !strings.HasPrefix(history[0].Message, "knowledge:") || !strings.HasPrefix(history[1].Message, "structure:") || history[2].Revision != 1 {
		t.Fatalf("unexpected document commits: %+v", history)
	}
	if _, err := genesis.Invoke(ctx, "unknown", in, nil); err == nil {
		t.Fatal("unknown action accepted")
	}
}

func TestInitRejectsEscapingSkillSymlink(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root, other := t.TempDir(), t.TempDir()
	if err := os.Symlink(other, filepath.Join(root, ".agents")); err != nil {
		t.Fatal(err)
	}
	if _, err := genesis.Init(root, "demo"); err == nil {
		t.Fatal("wrote through symlink")
	}
	entries, err := os.ReadDir(other)
	if err != nil || len(entries) != 0 {
		t.Fatal("wrote outside root")
	}
}

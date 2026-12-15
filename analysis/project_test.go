package analysis_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

func TestVisibleDocumentLifecycle(t *testing.T) {
	const text = "Pierwszy.\n\nDrugi."
	root := sample(t, text)
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	analyze := func(model, reply string) (analysis.Result, error) {
		return analysis.Analyze(t.Context(), root, analysis.Options{
			ID: "book", Settings: analysis.Settings{Provider: "test", Model: model},
		}, func(context.Context, analysis.Task) (json.RawMessage, error) { return []byte(reply), nil })
	}
	one := strings.Replace(sections, `"last":1`, `"last":2`, 1)
	two := strings.Replace(sections, `}]}`, `},{"first":2,"last":2,"title":"Drugi","kind":"scena","summary":"Koniec","topics":[],"continues":false}]}`, 1)
	first, err := analyze("first", two)
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(root, "documents", "book")
	second := filepath.Join(base, "sections", "0002.md")
	note := filepath.Join(base, "notes.md")
	if first.Index != "documents/book/index.md" || !strings.Contains(string(read(t, second)), "Drugi.") {
		t.Fatal("missing visible view")
	}
	if git("status", "--porcelain") != "" || git("show", "HEAD:documents/book/content.md") != text {
		t.Fatal("checked-out view and source differ")
	}
	changed := git("show", "--format=", "--name-only", "HEAD")
	if !strings.Contains(changed, first.Path) || !strings.Contains(changed, first.Index) {
		t.Fatal("split publication", changed)
	}
	head := git("rev-parse", "HEAD")
	if _, err := analysis.Project(root, "book"); err != nil || head != git("rev-parse", "HEAD") {
		t.Fatalf("rebuild created extra history: %v", err)
	}
	write(note, "My notes")
	write(second, "Local edits")
	before := string(read(t, filepath.Join(root, first.Path)))
	if _, err := analyze("second", one); err == nil || !strings.Contains(err.Error(), "local file") {
		t.Fatalf("expected local edit conflict: %v", err)
	}
	if string(read(t, second)) != "Local edits" || string(read(t, filepath.Join(root, first.Path))) != before || git("rev-parse", "HEAD") != head {
		t.Fatal("conflict changed previous publication")
	}
	git("restore", "--", "documents/book/sections/0002.md")
	next, err := analyze("second", one)
	if err != nil || next.Index != first.Index {
		t.Fatalf("new analysis: %+v %v", next, err)
	}
	if _, err := os.Stat(second); !os.IsNotExist(err) {
		t.Fatal("obsolete section left behind")
	}
	src := filepath.Join(t.TempDir(), "update.txt")
	write(src, text)
	if _, err := genesis.Add(root, src, "book", []string{"tag"}); err != nil {
		t.Fatal(err)
	}
	index := string(read(t, filepath.Join(root, next.Index)))
	if strings.Contains(index, "0002.md") {
		t.Fatal("stale section link")
	}
	write(src, "New edition")
	if _, err := genesis.Add(root, src, "book", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, next.Index)); !os.IsNotExist(err) {
		t.Fatal("index points to old revision")
	}
	if git("show", "HEAD^:"+next.Index) != strings.TrimSpace(index) {
		t.Fatal("lost previous view in Git")
	}
	if status := git("status", "--porcelain", "--untracked-files=all"); string(read(t, note)) != "My notes" || status != "?? documents/book/notes.md" {
		t.Fatal("unrelated file modified or staged", status)
	}
}

func TestProjectionPreservesExistingFiles(t *testing.T) {
	root := sample(t, example)
	dir := filepath.Join(root, "documents", "book")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(dir, "index.md")
	if err := os.WriteFile(index, []byte("Private"), 0600); err != nil {
		t.Fatal(err)
	}
	analyze := func() error {
		_, err := analysis.Analyze(t.Context(), root, analysis.Options{ID: "book", Settings: analysis.Settings{Provider: "test"}}, func(context.Context, analysis.Task) (json.RawMessage, error) { return []byte(sections), nil })
		return err
	}
	if err := analyze(); err == nil || !strings.Contains(err.Error(), "local file") || string(read(t, index)) != "Private" {
		t.Fatalf("did not preserve private index: %v", err)
	}
	if err := os.Rename(index, filepath.Join(dir, "notes.md")); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "sections")); err != nil {
		t.Fatal(err)
	}
	if err := analyze(); err == nil {
		t.Fatal("followed a linked section directory")
	}
	if files, err := os.ReadDir(outside); err != nil || len(files) != 0 {
		t.Fatal("escaped workspace")
	}
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); !os.IsNotExist(err) {
		t.Fatal("published partial view")
	}
}

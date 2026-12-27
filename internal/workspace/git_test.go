package workspace

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/internal/wire"
)

func testRepo(t *testing.T) repository {
	t.Helper()
	root, err := Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r, err := openRepository(root)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func mustGit(t *testing.T, r repository, args ...string) string {
	t.Helper()
	out, err := r.text(args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return out
}

func write(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func addTest(t *testing.T, r repository, id, body string, tags ...string) AddResult {
	t.Helper()
	result, err := Add(r.root, write(t, filepath.Join(t.TempDir(), "input.txt"), body), id, tags)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestPrivateIndexAndRollback(t *testing.T) {
	r := testRepo(t)
	if out := mustGit(t, r, "status", "--short"); out != "" {
		t.Fatal(out)
	}
	write(t, filepath.Join(r.root, "user.txt"), "staged")
	mustGit(t, r, "add", "user.txt")
	write(t, filepath.Join(r.root, "user.txt"), "working copy")
	before := mustGit(t, r, "status", "--porcelain")
	a := addTest(t, r, "book", "one\r\n", "a")
	b := addTest(t, r, "book", "two\n", "b")
	if a.Commit == "" || a.Commit == b.Commit {
		t.Fatalf("%v %v", a, b)
	}
	dup := addTest(t, r, "book", "one\r\n", "a")
	if dup.Status != "existing" || dup.Revision != 1 || dup.Commit != "" {
		t.Fatal(dup)
	}
	tagged := addTest(t, r, "book", "one\r\n", "more")
	if tagged.Revision != 1 || tagged.Commit == "" || mustGit(t, r, "diff", "--name-only", "HEAD^", "HEAD") != "sources/book/metadata.gfb" {
		t.Fatal(tagged)
	}
	if after := mustGit(t, r, "status", "--porcelain"); before != after || mustGit(t, r, "show", ":user.txt") != "staged" {
		t.Fatalf("changed user edits %q -> %q", before, after)
	}
	if _, err := r.git("cat-file", "-e", "HEAD:user.txt"); err == nil {
		t.Fatal("captured unrelated staged file")
	}
	history, err := History(r.root, "book")
	if err != nil || len(history) != 3 || history[0].Revision != 2 {
		t.Fatalf("%v %v", history, err)
	}
	hook := filepath.Join(r.root, ".git", "hooks", "pre-commit")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(r.root, write(t, filepath.Join(t.TempDir(), "bad.md"), "not committed"), "book", nil); err == nil {
		t.Fatal("expected hook failure")
	}
	if after := mustGit(t, r, "status", "--porcelain"); before != after {
		t.Fatalf("failed commit left worktree changes: %q", after)
	}
	if _, err := os.Stat(filepath.Join(r.root, "sources/book/original.md")); !os.IsNotExist(err) {
		t.Fatal("new format survived failed commit")
	}
	if _, err := os.Stat(filepath.Join(r.root, "sources/book/revisions")); !os.IsNotExist(err) {
		t.Fatal("legacy layout")
	}
}

func TestDocumentRevisionsAfterNativeGitOperations(t *testing.T) {
	r := testRepo(t)
	addTest(t, r, "book", "First")
	mustGit(t, r, "tag", "before")
	mustGit(t, r, "switch", "-c", "experiment")
	addTest(t, r, "book", "Second")
	mustGit(t, r, "switch", "main")
	addTest(t, r, "other", "Other")
	mustGit(t, r, append(r.identity(), "merge", "--no-edit", "experiment")...)
	diff, err := Diff(r.root, "book", 1, 2)
	if err != nil || !strings.Contains(diff.Patch, "-First") || !strings.Contains(diff.Patch, "+Second") {
		t.Fatalf("%+v %v", diff, err)
	}
	edited := filepath.Join(r.root, "sources/book/content.md")
	write(t, edited, "Unsaved edit")
	if _, err := Add(r.root, write(t, filepath.Join(t.TempDir(), "new.txt"), "new"), "book", nil); err == nil {
		t.Fatal("replaced dirty source")
	}
	write(t, edited, "Second\n")
	mustGit(t, r, "restore", "--source=before", "--staged", "--worktree", "--", ".")
	mustGit(t, r, append(r.identity(), "commit", "-m", "Restore before")...)
	second, err := Show(r.root, "book", 2, "", "original")
	if err != nil || string(second) != "Second" {
		t.Fatalf("%s %v", second, err)
	}
	if got := addTest(t, r, "book", "Third"); got.Revision != 3 {
		t.Fatal(got)
	}
	if got := addTest(t, r, "other", "Other"); got.Revision < 1 {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(r.root, "sources/other/metadata.gfb")); err != nil {
		t.Fatal(err)
	}
}

func TestImportDuringNativeGitConflict(t *testing.T) {
	r := testRepo(t)
	addTest(t, r, "book", "base")
	mustGit(t, r, "switch", "-c", "left")
	addTest(t, r, "book", "left")
	mustGit(t, r, "switch", "main")
	right := addTest(t, r, "book", "right")
	if _, err := r.git(append(r.identity(), "merge", "--no-edit", "left")...); err == nil {
		t.Fatal("expected a Git conflict")
	}
	before := mustGit(t, r, "status", "--porcelain")
	if _, err := Add(r.root, write(t, filepath.Join(t.TempDir(), "new.txt"), "new"), "other", nil); err == nil {
		t.Fatal("allowed import during a pending merge")
	}
	if mustGit(t, r, "rev-parse", "HEAD") != right.Commit || mustGit(t, r, "status", "--porcelain") != before {
		t.Fatal("Genesis changed a pending merge")
	}
}
func TestExternalRepoIsManual(t *testing.T) {
	r := repository{root: t.TempDir()}
	mustGit(t, r, "init", "--quiet")
	if _, err := Init(r.root); err != nil {
		t.Fatal(err)
	}
	a := addTest(t, r, "book", "first")
	if head, err := r.head(); err != nil || head != "" || a.Commit != "" {
		t.Fatal("auto committed in existing repo")
	}
	if _, err := Add(r.root, write(t, filepath.Join(t.TempDir(), "next.txt"), "second"), "book", nil); err == nil {
		t.Fatal("discarded an uncommitted revision")
	}
}

func TestMigrateRevisions(t *testing.T) {
	for _, tracked := range []bool{false, true} {
		t.Run(fmt.Sprintf("tracked-%t", tracked), func(t *testing.T) {
			r := testRepo(t)
			doc := Document{ID: "book", Tags: []string{"legacy"}}
			expected := []string{"first", "second"}
			for i, body := range expected {
				digest := fmt.Sprintf("%x", sha256.Sum256([]byte(body)))
				base := "sources/book/revisions/" + digest + "/"
				if err := os.MkdirAll(filepath.Join(r.root, base), 0755); err != nil {
					t.Fatal(err)
				}
				rev := DocumentRevision{Number: i + 1, SHA256: digest, OriginalName: "a.txt", Original: base + "original.txt", Format: "txt", Markdown: base + "content.md", Extraction: base + "extraction.json"}
				write(t, filepath.Join(r.root, rev.Original), body)
				write(t, filepath.Join(r.root, rev.Markdown), body+"\n")
				write(t, filepath.Join(r.root, rev.Extraction), `{"fragments":[{"text":"`+body+`"}]}`)
				doc.Revisions = append(doc.Revisions, rev)
			}
			meta := filepath.Join(r.root, "sources/book/metadata.json")
			if err := writeRecord(meta, doc); err != nil {
				t.Fatal(err)
			}
			if tracked {
				mustGit(t, r, "add", "sources")
				mustGit(t, r, append(r.identity(), "commit", "-m", "old layout")...)
			}
			if _, err := Init(r.root); err != nil {
				t.Fatal(err)
			}
			for i, body := range expected {
				got, err := Show(r.root, doc.ID, i+1, doc.Revisions[i].SHA256, "original")
				if err != nil || !bytes.Equal(got, []byte(body)) {
					t.Fatalf("r%d: %q %v", i+1, got, err)
				}
			}
			raw, err := os.ReadFile(filepath.Join(r.root, "sources/book/metadata.gfb"))
			if err != nil {
				t.Fatal(err)
			}
			var flat Document
			if err := wire.Unmarshal(raw, &flat); err != nil || len(flat.Revisions) != 0 || flat.Revision.Number != 2 || flat.Tags[0] != "legacy" {
				t.Fatal(string(raw))
			}
			if _, err := os.Stat(filepath.Join(r.root, "sources/book/revisions")); !os.IsNotExist(err) {
				t.Fatal("legacy data still in tree")
			}
			head := mustGit(t, r, "rev-parse", "HEAD")
			if _, err := Init(r.root); err != nil {
				t.Fatal(err)
			}
			if mustGit(t, r, "rev-parse", "HEAD") != head || mustGit(t, r, "status", "--porcelain") != "" {
				t.Fatal("migration not idempotent")
			}
		})
	}
}

func TestLargeLiteralPathList(t *testing.T) {
	r := testRepo(t)
	dir := filepath.Join(r.root, "knowledge")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(r.root, "user.txt"), "staged")
	mustGit(t, r, "add", "user.txt")
	write(t, filepath.Join(r.root, "user.txt"), "working")
	before := mustGit(t, r, "status", "--porcelain")
	var paths []string
	for i := range 320 {
		paths = append(paths, fmt.Sprintf("knowledge/%04d [raw] %s.md", i, strings.Repeat("x", 90)))
	}
	if pathChunk(paths) >= len(paths) {
		t.Fatal("need more than one batch")
	}
	if err := r.clean(paths...); err != nil {
		t.Fatal(err)
	}
	last := paths[len(paths)-1]
	write(t, filepath.Join(r.root, last), "original")
	if err := r.clean(paths...); err == nil || !strings.Contains(err.Error(), last) {
		t.Fatal("missed last dirty path", err)
	}
	mustGit(t, r, "add", "--", last)
	if _, err := r.checkpoint("must fail", paths); err == nil || !strings.Contains(err.Error(), "already staged") {
		t.Fatal(err)
	}
	mustGit(t, r, "restore", "--staged", "--", last)
	for _, path := range paths {
		write(t, filepath.Join(r.root, path), "generated")
	}
	excludes := filepath.Join(r.root, ".git", "info", "exclude")
	write(t, excludes, "/knowledge/0319*\n")
	if _, err := r.checkpoint("must refuse ignored", paths); err == nil || !strings.Contains(err.Error(), last) {
		t.Fatal("ignored path was not protected", err)
	}
	write(t, excludes, "")
	for _, msg := range []string{"create", "modify", "delete"} {
		if msg == "modify" {
			write(t, filepath.Join(r.root, last), "updated")
		}
		if msg == "delete" {
			for _, path := range paths {
				if err := os.Remove(filepath.Join(r.root, path)); err != nil {
					t.Fatal(err)
				}
			}
		}
		if hash, err := r.checkpoint(msg, paths); err != nil || hash == "" {
			t.Fatal(hash, err)
		}
		if after := mustGit(t, r, "status", "--porcelain"); after != before || mustGit(t, r, "show", ":user.txt") != "staged" {
			t.Fatal("unrelated changes affected", after)
		}
		if err := r.clean(paths...); err != nil {
			t.Fatal(err)
		}
	}
}

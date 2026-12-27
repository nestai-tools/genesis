package workspace

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nestai-tools/genesis/internal/wire"
)

func registered(t *testing.T, root string) Registration {
	t.Helper()
	canonical, err := Init(root)
	if err != nil {
		t.Fatal(err)
	}
	e, err := Register(canonical, "")
	if err != nil || !validUUID(e.WorkspaceID) || !validUUID(e.InstanceID) {
		t.Fatal(e, err)
	}
	return e
}

func storeReceipt(t *testing.T, root, space, generation string) {
	t.Helper()
	if err := writeRecord(filepath.Join(root, ".genesis", "indexes.json"), receiptInfo{Space: space, Generation: generation, Head: ProjectionHead(root), Nodes: 42, Backend: "neo4j"}); err != nil {
		t.Fatal(err)
	}
}

func TestInstanceCopyRenameAndClone(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	base := t.TempDir()
	orig := registered(t, filepath.Join(base, "nested", "demo"))
	if again := registered(t, orig.Path); again != orig {
		t.Fatal(again, orig)
	}
	if orig.InstanceID == orig.WorkspaceID {
		t.Fatal("expected separate instance id")
	}
	r, err := openRepository(orig.Path)
	if err != nil {
		t.Fatal(err)
	}
	addTest(t, r, "book", "Hello")
	g := uuid.NewString()
	storeReceipt(t, orig.Path, orig.Space, g)
	duplicate := filepath.Join(base, "demo")
	if err := os.CopyFS(duplicate, os.DirFS(orig.Path)); err != nil {
		t.Fatal(err)
	}
	cp := registered(t, duplicate)
	if cp.WorkspaceID != orig.WorkspaceID || cp.InstanceID == orig.InstanceID || cp.Space != orig.Space || cp.Name != "demo-copy" {
		t.Fatal(orig, cp)
	}
	if _, err := RegisterWithOptions(duplicate, "", RegisterOptions{Copy: true}); err == nil {
		t.Fatal("forked existing folder in place")
	}
	untouched, err := IndexBinding(orig.Path)
	if err != nil || untouched != orig {
		t.Fatal("affected original", err, untouched)
	}
	// Changing just the copy must never delete the original generation.
	oldDeleted := false
	drop := func() error { oldDeleted = true; return nil }
	storeReceipt(t, duplicate, cp.Space, uuid.NewString())
	if err := RecordPublication(duplicate, cp.Space, g, drop); err != nil || oldDeleted {
		t.Fatal("retired generation still referenced by original", err)
	}
	if err := Unregister("demo"); err != nil {
		t.Fatal(err)
	}
	if err := RecordPublication(duplicate, cp.Space, g, drop); err != nil || oldDeleted {
		t.Fatal("unregistration allowed delete", err)
	}
	if restored, err := Register(orig.Path, "demo"); err != nil || restored != orig {
		t.Fatal(restored, err)
	}
	renamed := filepath.Join(base, "renamed")
	if err := os.Rename(orig.Path, renamed); err != nil {
		t.Fatal(err)
	}
	moved, err := Register(renamed, "")
	if err != nil || moved.InstanceID != orig.InstanceID || moved.Space != orig.Space || moved.Name != orig.Name {
		t.Fatal(moved, err)
	}
	if path, err := Resolve(orig.Name); err != nil || path != renamed {
		t.Fatal(path, err)
	}
	if receipt, err := readReceipt(renamed); err != nil || receipt.Generation != g {
		t.Fatal(receipt, err)
	}
	storeReceipt(t, renamed, orig.Space, uuid.NewString())
	if err := RecordPublication(renamed, orig.Space, g, drop); err != nil || !oldDeleted {
		t.Fatal("unused generation was not retired", err)
	}
	clone := filepath.Join(base, "checkout")
	if out, err := exec.Command("git", "clone", "-q", "--no-hardlinks", renamed, clone).CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	e, err := Register(clone, "")
	if err != nil || e.WorkspaceID != orig.WorkspaceID || e.InstanceID == orig.InstanceID || e.Space != orig.Space {
		t.Fatal(e, err)
	}
	if receipt, err := readReceipt(clone); err != nil || receipt.Space != orig.Space || receipt.Generation == g {
		t.Fatal(receipt, err)
	}
	list, err := ListRegistered(true)
	if err != nil || len(list) != 3 {
		t.Fatal(list, err)
	}
	for _, it := range list {
		if it.Status != "READY" || it.Nodes != 42 {
			t.Fatal(it)
		}
	}
}

func TestMoveConflictAcrossFilesystems(t *testing.T) {
	for _, move := range []bool{false, true} {
		t.Setenv("XDG_DATA_HOME", t.TempDir())
		base := t.TempDir()
		orig := registered(t, filepath.Join(base, "first"))
		cp := filepath.Join(base, "second")
		if err := os.CopyFS(cp, os.DirFS(orig.Path)); err != nil {
			t.Fatal(err)
		}
		if _, err := RegisterWithOptions(cp, "", RegisterOptions{Move: true}); err == nil {
			t.Fatal("overrode live original")
		}
		if err := os.Rename(orig.Path, filepath.Join(base, "offline")); err != nil {
			t.Fatal(err)
		}
		if _, err := Register(cp, ""); err == nil || !strings.Contains(err.Error(), "--move") {
			t.Fatal(err)
		}
		e, err := RegisterWithOptions(cp, "", RegisterOptions{Move: move, Copy: !move})
		if err != nil || (e.InstanceID == orig.InstanceID) != move || e.WorkspaceID != orig.WorkspaceID {
			t.Fatal(e, err)
		}
	}
}

func TestLegacyIdentityMigration(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	r := testRepo(t)
	configPath := filepath.Join(r.root, configFile)
	write(t, configPath, "{\"version\":1,\"workspace\":{\"name\":\"legacy\",\"extra\":1234567890123456789},\"future\":true}\n")
	mustGit(t, r, "add", configFile)
	mustGit(t, r, append(r.identity(), "commit", "-qm", "legacy config")...)
	oldHead := ProjectionHead(r.root)
	write(t, filepath.Join(r.root, "user.txt"), "staged")
	mustGit(t, r, "add", "user.txt")
	g := uuid.NewString()
	storeReceipt(t, r.root, legacySpace(r.root), g)
	path, l, err := lockRegistry()
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	if err := writeRecord(path, map[string]any{"version": 1, "workspaces": map[string]string{"custom": r.root, "offline": r.root + "-missing"}}); err != nil {
		t.Fatal(err)
	}
	e, err := Register(r.root, "")
	if err != nil || e.Name != "custom" || e.Space != legacySpace(r.root) || !validUUID(e.WorkspaceID) {
		t.Fatal(e, err)
	}
	if receipt, err := readReceipt(r.root); err != nil || receipt.Generation != g {
		t.Fatal(receipt, err)
	}
	if ProjectionHead(r.root) != oldHead || mustGit(t, r, "diff", "--cached", "--name-only") != "user.txt" {
		t.Fatal("disturbed user index or input trees")
	}
	cfg := mustGit(t, r, "show", "HEAD:"+configFile)
	if !strings.Contains(cfg, "1234567890123456789") || !strings.Contains(cfg, "future") || !strings.Contains(cfg, e.WorkspaceID) {
		t.Fatal(cfg)
	}
	if again, err := Register(r.root, ""); err != nil || again != e {
		t.Fatal(again, err)
	}
	if err := os.Rename(r.root, r.root+"-moved"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Rename(r.root+"-moved", r.root) })
	moved, err := Register(r.root+"-moved", "")
	if err != nil || moved.InstanceID != e.InstanceID || moved.Space != e.Space {
		t.Fatal(moved, err)
	}
	if b, err := IndexBinding(moved.Path); err != nil || b.Space != e.Space {
		t.Fatal(b, err)
	}
}

func TestConflictAndMissingDiagnostics(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	base := t.TempDir()
	a := registered(t, filepath.Join(base, "a"))
	b := registered(t, filepath.Join(base, "b"))
	if err := os.Rename(a.Path, a.Path+"-missing"); err != nil {
		t.Fatal(err)
	}
	bad, _ := wire.Marshal(marker{a.WorkspaceID, a.InstanceID})
	write(t, filepath.Join(b.Path, markerFile), string(bad))
	for range 2 {
		all, err := ListRegistered(true)
		if err != nil || len(all) != 2 || all[0].Status != "MISSING" || all[1].Status != "CONFLICT" || all[0].LastSeen.IsZero() || all[0].MissingSince.After(time.Now()) {
			t.Fatal(all, err)
		}
	}
	if _, err := Resolve("b"); err == nil {
		t.Fatal("resolved conflicting marker")
	}
	if _, err := IndexBinding(b.Path); err == nil {
		t.Fatal("trusted another workspace's UUID")
	}
	if _, err := Resolve("a"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestAliasDoesNotTransferToReplacementProject(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	base := t.TempDir()
	path := filepath.Join(base, "library")
	a := registered(t, path)
	if err := os.Rename(path, path+"-old"); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(path); err != nil {
		t.Fatal(err)
	}
	if _, err := Register(path, "library"); err == nil {
		t.Fatal("replaced a named workspace silently")
	}
	if err := Unregister("library"); err != nil {
		t.Fatal(err)
	}
	b := registered(t, path)
	if b.WorkspaceID == a.WorkspaceID || b.Space == a.Space || b.InstanceID == a.InstanceID {
		t.Fatal(a, b)
	}
	if root, err := Resolve(b.Name); err != nil || root != path {
		t.Fatal(root, err)
	}
	restored, err := Register(path+"-old", "old")
	if err != nil || restored.InstanceID != a.InstanceID || restored.Space != a.Space {
		t.Fatal(restored, err)
	}
}

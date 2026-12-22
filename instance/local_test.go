package instance

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLocalInstanceCompatibility(t *testing.T) {
	e := setup(t)
	old := e
	old.Store = Files{Root: e.Root}
	create(t, old, basic())
	run(t, e, "update", patch(t, 1, `{"x":"existing"}`))
	if r := run(t, old, "read", Request{}); r.Revision != 2 {
		t.Fatal(r)
	}
	if _, err := os.Stat(filepath.Join(e.Root, "instances", "one")); !os.IsNotExist(err) {
		t.Fatal("legacy state duplicated", err)
	}
	// Older workspaces did not exclude /instances/ in the root file.
	if err := os.WriteFile(filepath.Join(e.Root, ".gitignore"), []byte("/.genesis/\n"), 0600); err != nil {
		t.Fatal(err)
	}
	d := basic()
	run(t, e, "create", Request{ID: "two", Name: "form", Options: Options{Definition: &d}})
	if ids := run(t, e, "list", Request{}).Instances; !slices.Equal(ids, []string{"one", "two"}) {
		t.Fatal(ids)
	}
	if _, err := os.Stat(filepath.Join(e.Root, "instances", ".gitignore")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(e.Root, "instances", "one"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(t.Context(), "read", Request{ID: "one"}); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
}

func TestLocalInstanceRejectsRedirect(t *testing.T) {
	e := setup(t)
	dst := t.TempDir()
	if err := os.Symlink(dst, filepath.Join(e.Root, "instances", "one")); err != nil {
		t.Skip(err)
	}
	if _, err := e.Run(t.Context(), "create", Request{ID: "one", Name: "form"}); err == nil {
		t.Fatal("followed symlink")
	}
	if entries, err := os.ReadDir(dst); err != nil || len(entries) > 0 {
		t.Fatal(entries, err)
	}
}

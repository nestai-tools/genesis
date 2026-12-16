package workspace

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeProjections struct {
	items, removed []ProjectionUsage
}

func (s *fakeProjections) Inventory(context.Context) ([]ProjectionUsage, error) {
	return slices.Clone(s.items), nil
}
func (s *fakeProjections) Retire(_ context.Context, v ProjectionUsage) error {
	s.removed = append(s.removed, v)
	return nil
}

func TestGCProtectsActiveMissingAndUnknown(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	base := t.TempDir()
	a := registered(t, filepath.Join(base, "a"))
	b := registered(t, filepath.Join(base, "b"))
	live := ProjectionUsage{Space: a.Space, Generation: uuid.NewString(), Nodes: 30}
	old := ProjectionUsage{Space: a.Space, Generation: uuid.NewString(), Entries: 3}
	missing := ProjectionUsage{Space: b.Space, Generation: uuid.NewString(), Nodes: 4}
	unknown := ProjectionUsage{Space: uuid.NewString(), Generation: uuid.NewString(), Nodes: 50}
	unused := ProjectionUsage{Space: a.Space, Unused: 12, Bytes: 421}
	storeReceipt(t, a.Path, a.Space, live.Generation)
	storeReceipt(t, b.Path, b.Space, missing.Generation)
	if err := os.Rename(b.Path, b.Path+"-offline"); err != nil {
		t.Fatal(err)
	}
	store := &fakeProjections{items: []ProjectionUsage{live, missing, old, unknown, unused}}
	dry, err := Collect(t.Context(), store, false)
	if err != nil || dry.Eligible != 0 || dry.Retained != 1 || dry.Orphans != 1 || dry.Unused != 12 || len(store.removed) > 0 {
		t.Fatal(dry, err)
	}
	path, err := registryPath()
	if err != nil {
		t.Fatal(err)
	}
	age := func(days int) {
		r, err := loadRegistry()
		if err != nil {
			t.Fatal(err)
		}
		when := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
		for k := range r.Unused {
			r.Unused[k] = when
		}
		e := r.Workspaces[b.Name]
		e.MissingSince = when
		r.put(e)
		if err := writeJSON(path, r); err != nil {
			t.Fatal(err)
		}
	}
	age(2)
	dry, err = Collect(t.Context(), store, false)
	if err != nil || dry.Eligible != 2 || dry.Bytes != 421 || len(store.removed) > 0 {
		t.Fatal(dry, err)
	}
	lock, err := ProjectionGuard(false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Collect(t.Context(), store, true); err == nil {
		t.Fatal("cleanup during active build")
	}
	lock.Close()
	r, err := Collect(t.Context(), store, true)
	if err != nil || r.Removed != 2 || !slices.Contains(store.removed, old) || !slices.Contains(store.removed, unused) {
		t.Fatal(r, err)
	}
	store.items = []ProjectionUsage{live, missing, unknown}
	age(29)
	if r, err = Collect(t.Context(), store, true); err != nil || r.Removed != 0 {
		t.Fatal(r, err)
	}
	age(31)
	if r, err = Collect(t.Context(), store, true); err != nil || r.Removed != 1 || store.removed[2] != missing {
		t.Fatal(r, err)
	}
	if _, err := os.Stat(filepath.Join(b.Path+"-offline", configFile)); err != nil {
		t.Fatal(err)
	}
}

func TestGCReconnectedCopyRetainsGeneration(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	base := t.TempDir()
	a := registered(t, filepath.Join(base, "primary"))
	gen := uuid.NewString()
	storeReceipt(t, a.Path, a.Space, gen)
	if err := os.CopyFS(filepath.Join(base, "clone"), os.DirFS(a.Path)); err != nil {
		t.Fatal(err)
	}
	b := registered(t, filepath.Join(base, "clone"))
	storeReceipt(t, a.Path, a.Space, uuid.NewString())
	if err := os.Rename(b.Path, b.Path+"-offline"); err != nil {
		t.Fatal(err)
	}
	store := &fakeProjections{items: []ProjectionUsage{{Space: a.Space, Generation: gen, Nodes: 1}}}
	if r, err := Collect(t.Context(), store, false); err != nil || len(r.Items) != 1 || r.Items[0].Reason != "MISSING" {
		t.Fatal(r, err)
	}
	if err := os.Rename(b.Path+"-offline", b.Path); err != nil {
		t.Fatal(err)
	}
	if r, err := Collect(t.Context(), store, true); err != nil || r.Retained != 1 || len(store.removed) > 0 {
		t.Fatal(r, err)
	}
}

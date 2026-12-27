package instance

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

// Local keeps each new instance in its own repository. Existing files in
// .genesis/instances remain readable and are updated in place.
type Local struct {
	Root  string
	NoGit bool
}

func (l Local) folder(create bool) (string, error) {
	path := filepath.Join(l.Root, "instances")
	if create {
		if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	st, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", errors.New("unsafe instances directory")
	}
	return path, nil
}

func (l Local) List(ctx context.Context) ([]string, error) {
	ids, err := (Files{Root: l.Root}).List(ctx)
	if err != nil {
		return nil, err
	}
	path, err := l.folder(false)
	if errors.Is(err, os.ErrNotExist) {
		return ids, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !validInstanceID(entry.Name()) {
			continue
		}
		file, err := os.Lstat(filepath.Join(path, entry.Name(), "instance.gfb"))
		if errors.Is(err, os.ErrNotExist) {
			file, err = os.Lstat(filepath.Join(path, entry.Name(), "instance.json"))
		}
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !file.Mode().IsRegular() {
			return nil, errors.New("unsafe instance file")
		}
		ids = append(ids, entry.Name())
	}
	slices.Sort(ids)
	for i := 1; i < len(ids); i++ {
		if ids[i-1] == ids[i] {
			return nil, duplicate(ids[i])
		}
	}
	return ids, ctx.Err()
}

func duplicate(id string) error {
	return fmt.Errorf("%w: instance %q exists in both stores, select its directory explicitly", ErrConflict, id)
}

func (l Local) store(ctx context.Context, id string, creating bool) (Store, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !validInstanceID(id) {
		return nil, errors.New("invalid instance id")
	}
	legacy := Files{Root: l.Root}
	// Test for the legacy file without decoding its whole event history
	// twice on every read.
	dir, err := legacy.open(false)
	if err == nil {
		_, err = wire.Stat(dir, id+".gfb")
		dir.Close()
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	old := err == nil
	if old && creating {
		return nil, ErrConflict
	}
	parent, err := l.folder(creating)
	if errors.Is(err, os.ErrNotExist) {
		return legacy, nil
	}
	if err != nil {
		return nil, err
	}
	path := filepath.Join(parent, id)
	st, err := os.Lstat(path)
	if err == nil {
		if !st.IsDir() {
			return nil, errors.New("unsafe instance directory")
		}
		if creating {
			return nil, ErrConflict
		}
		if old {
			return nil, duplicate(id)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	} else if !creating {
		return legacy, nil
	}
	if creating {
		if err := workspace.ProtectInstances(l.Root, id); err != nil {
			return nil, err
		}
	}
	return Directory{Root: path, NoGit: l.NoGit}, nil
}

func (l Local) Load(ctx context.Context, id string) (*State, error) {
	store, err := l.store(ctx, id, false)
	if err != nil {
		return nil, err
	}
	return store.Load(ctx, id)
}

func (l Local) CompareAndSwap(ctx context.Context, rev int, s *State) error {
	store, err := l.store(ctx, s.ID, rev == 0)
	if err != nil {
		return err
	}
	return store.CompareAndSwap(ctx, rev, s)
}

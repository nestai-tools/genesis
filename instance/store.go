package instance

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/platform"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/projection"
)

// Files uses a private directory under an existing trusted root. Use a separate
// root per application tenant if instances cannot share the same trust boundary.
type Files struct{ Root string }

var validID = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,95}$")
var reserved = regexp.MustCompile("^(con|prn|aux|nul|com[1-9]|lpt[1-9])$")

func validInstanceID(id string) bool {
	return validID.MatchString(id) && !reserved.MatchString(id)
}

func (f Files) open(write bool) (*os.Root, error) {
	d, err := os.OpenRoot(f.Root)
	if err != nil {
		return nil, err
	}
	for _, part := range []string{".genesis", "instances"} {
		if write {
			if err = d.Mkdir(part, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
				d.Close()
				return nil, err
			}
		}
		st, err := d.Lstat(part)
		if err != nil {
			d.Close()
			return nil, err
		}
		if !st.IsDir() {
			d.Close()
			return nil, errors.New("invalid instance directory")
		}
		sub, err := d.OpenRoot(part)
		d.Close()
		if err != nil {
			return nil, err
		}
		d = sub
	}
	return d, nil
}

func (f Files) List(ctx context.Context) ([]string, error) {
	dir, err := f.open(false)
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), wire.Extension)
		if !ok {
			id, ok = strings.CutSuffix(e.Name(), ".json")
		}
		if ok && validInstanceID(id) && e.Type().IsRegular() {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), ctx.Err()
}

func (f Files) Load(ctx context.Context, id string) (*State, error) {
	if !validInstanceID(id) {
		return nil, errors.New("invalid instance id")
	}
	dir, err := f.open(false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return readState(dir, id, id+".gfb")
}

type snapshot struct {
	State []byte `json:"state"`
	SHA   string `json:"sha256"`
}

func readState(dir *os.Root, id, name string) (*State, error) {
	st, err := wire.Stat(dir, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("unsafe instance file")
	}
	raw, err := wire.Read(dir, name)
	if err != nil {
		return nil, err
	}
	// Preserve the exact checksummed payload for both archive formats.
	var state []byte
	var sha string
	if wire.IsFrame(raw) {
		var saved snapshot
		if err := wire.Unmarshal(raw, &saved); err != nil || !wire.IsFrame(saved.State) {
			return nil, errors.New("corrupt instance envelope")
		}
		state, sha = saved.State, saved.SHA
	} else {
		var v struct {
			State json.RawMessage `json:"state"`
			SHA   string          `json:"sha256"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, errors.New("corrupt instance envelope")
		}
		state, sha = v.State, v.SHA
	}
	var s State
	if projection.Hash(state) != sha || wire.Decode(state, &s) != nil || !validInstanceID(s.ID) || (id != "" && s.ID != id) || s.Revision < 1 || s.Revision != len(s.History) {
		return nil, errors.New("corrupt instance file")
	}
	return &s, nil
}

func (f Files) CompareAndSwap(ctx context.Context, rev int, s *State) error {
	if !validTransition(rev, s) {
		return errors.New("invalid instance transition")
	}
	dir, err := f.open(true)
	if err != nil {
		return err
	}
	defer dir.Close()
	return writeState(ctx, dir, rev, s, false)
}

func writeState(ctx context.Context, dir *os.Root, rev int, s *State, standalone bool) error {
	name := s.ID + ".gfb"
	if standalone {
		name = "instance.gfb"
	}
	lockName := ".write.lock"
	if st, err := dir.Lstat(lockName); err == nil && !st.Mode().IsRegular() {
		return errors.New("unsafe instance lock")
	}
	lock, err := dir.OpenFile(lockName, os.O_CREATE|os.O_RDWR|platform.NoFollow, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = platform.Lock(lock, true, false); err != nil {
		return err
	}
	if !standalone {
		// Also exclude data from repositories initialized with a custom .gitignore.
		ignore, err := dir.OpenFile(".gitignore", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			_, err = ignore.WriteString("*\n")
			if err = errors.Join(err, ignore.Close()); err != nil {
				return err
			}
		} else if !errors.Is(err, fs.ErrExist) {
			return err
		} else if st, err := dir.Lstat(".gitignore"); err != nil || !st.Mode().IsRegular() {
			return errors.New("unsafe instance ignore file")
		} else if data, err := dir.ReadFile(".gitignore"); err != nil || strings.TrimSpace(string(data)) != "*" {
			return errors.New("private instance folder must be ignored by Git")
		}
	}
	old, err := readState(dir, s.ID, name)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	if old == nil && rev != 0 || old != nil && (old.Revision != rev || s.Workspace != old.Workspace) {
		return fmt.Errorf("%w: reload before writing", ErrConflict)
	}
	raw, err := wire.Marshal(s)
	if err != nil {
		return err
	}
	data, err := wire.Marshal(snapshot{raw, projection.Hash(raw)})
	if err != nil {
		return err
	}
	tmp := ".pending-" + rand.Text()
	file, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer dir.Remove(tmp)
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close(), ctx.Err()); err != nil {
		return err
	}
	if err = dir.Rename(tmp, name); err != nil {
		return err
	}
	handle, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer handle.Close()
	return platform.SyncFolder(handle)
}

func sortedKeys[T any](m map[string]T) []string {
	a := make([]string, 0, len(m))
	for k := range m {
		a = append(a, k)
	}
	slices.Sort(a)
	return a
}

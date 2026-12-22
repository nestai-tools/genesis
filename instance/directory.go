package instance

import (
	"context"
	"errors"
	"os"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
)

// Directory stores exactly one instance. The first successful creation
// initializes a private directory. Subsequent writes never run Git.
type Directory struct {
	Root  string
	NoGit bool
}

func (d Directory) instanceDirectory() string { return d.Root }

func (d Directory) List(ctx context.Context) ([]string, error) {
	dir, err := os.OpenRoot(d.Root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	s, err := readState(dir, "", "instance.json")
	if errors.Is(err, ErrNotFound) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	return []string{s.ID}, ctx.Err()
}

func (d Directory) Load(ctx context.Context, id string) (*State, error) {
	if !validInstanceID(id) {
		return nil, errors.New("invalid instance id")
	}
	dir, err := os.OpenRoot(d.Root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	s, err := readState(dir, "", "instance.json")
	if err != nil {
		return nil, err
	}
	if s.ID != id {
		return nil, ErrNotFound
	}
	return s, ctx.Err()
}

func validTransition(rev int, s *State) bool {
	return validInstanceID(s.ID) && s.Revision == rev+1 && len(s.History) == s.Revision
}

func (d Directory) CompareAndSwap(ctx context.Context, rev int, s *State) error {
	if !validTransition(rev, s) {
		return errors.New("invalid instance transition")
	}
	if rev == 0 {
		ignore := "/.write.lock\n/.pending-*\n/dist/\n"
		if d.NoGit {
			ignore += "/*\n"
		}
		if err := workspace.InitStandalone(d.Root, d.NoGit, map[string]string{".gitignore": ignore, ".gitattributes": "/instance.json -text\n"}); err != nil {
			return err
		}
	}
	dir, err := os.OpenRoot(d.Root)
	if err != nil {
		return err
	}
	defer dir.Close()
	return writeState(ctx, dir, rev, s, true)
}

func (e Engine) publicationRoot() string {
	if e.ProjectDir != "" {
		return e.ProjectDir
	}
	return e.Root
}

func (e Engine) openRelease(owner, target string) (projection.Published, error) {
	p, err := projection.OpenRelease(e.publicationRoot(), target)
	if err == nil && (p.WorkspaceID != "" || e.ProjectDir != "") && p.WorkspaceID != owner {
		return projection.Published{}, errors.New("projection workspace mismatch")
	}
	return p, err
}

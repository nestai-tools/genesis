package instance

import (
	"context"
	"errors"
	"strings"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
)

// RefinementFocus resolves a single published artifact reference. No field
// names, user answers, history or model inferences cross this boundary.
func RefinementFocus(ctx context.Context, root, id, path string) (string, string, error) {
	return (Engine{Root: root}).RefinementFocus(ctx, id, path)
}

func (e Engine) RefinementFocus(ctx context.Context, id, path string) (string, string, error) {
	if e.Store == nil {
		e.Store = Local{Root: e.Root}
	}
	s, err := e.Store.Load(ctx, id)
	if err != nil {
		return "", "", err
	}
	owner, err := workspace.ProjectID(e.Root)
	if err != nil || owner == "" || s.Workspace != owner || !s.validDefinition() {
		return "", "", errors.New("invalid instance or workspace")
	}
	f, err := s.Definition.field(path)
	if err != nil || f.Private {
		return "", "", errors.New("expected a non-private instance field")
	}
	pub, err := projection.OpenPinned(e.publicationRoot(), s.Release)
	if err != nil {
		return "", "", err
	}
	src := sources(pub)
	focus := ""
	for _, ref := range f.Sources {
		file, key, ok := strings.Cut(ref, "#")
		if !ok || file != "catalog.gfb" && file != "fields.gfb" && file != "catalog.json" && file != "fields.json" {
			continue
		}
		if _, err := src.read(ref); err != nil {
			return "", "", err
		}
		if focus != "" && focus != key {
			return "", "", errors.New("select an unambiguous artifact")
		}
		focus = key
	}
	if focus == "" {
		return "", "", errors.New("field needs a catalog.gfb#id or fields.gfb#id source")
	}
	return focus, s.Release.Snapshot, nil
}

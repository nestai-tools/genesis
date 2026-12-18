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
	s, err := (Files{Root: root}).Load(ctx, id)
	if err != nil {
		return "", "", err
	}
	owner, err := workspace.ProjectID(root)
	if err != nil || owner == "" || s.Workspace != owner || hash(s.Definition) != s.DefinitionSHA {
		return "", "", errors.New("invalid instance or workspace")
	}
	f, err := s.Definition.field(path)
	if err != nil || f.Private {
		return "", "", errors.New("expected a non-private instance field")
	}
	pub, err := projection.OpenPinned(root, s.Release)
	if err != nil {
		return "", "", err
	}
	src := sources(pub)
	focus := ""
	for _, ref := range f.Sources {
		file, key, ok := strings.Cut(ref, "#")
		if !ok || file != "catalog.json" && file != "fields.json" {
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
		return "", "", errors.New("field needs a catalog.json#id or fields.json#id source")
	}
	return focus, s.Release.Snapshot, nil
}

package analysis

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
)

// InitProject creates a standalone SDK project or copies a portable recipe
// into one. Only the source and immutable publications belong in Git.
func InitProject(dir string, recipe []byte, noGit bool) error {
	files := map[string]string{
		".gitignore":                     "/dist/\n",
		".gitattributes":                 "/projections/runtime/** -text\n",
		"projections/runtime/.gitignore": "/*/cache/\n/*/build.lock\n/*/.tmp-*\n",
	}
	if recipe != nil {
		if _, _, err := standaloneRecipe(recipe); err != nil {
			return err
		}
		files["projection.json"] = string(recipe)
	}
	return workspace.InitStandalone(dir, noGit, files)
}

func standaloneRecipe(raw []byte) (string, projection.Runtime, error) {
	var r projection.Runtime
	recipe, err := projection.ParseRecipe(raw)
	if err != nil {
		return "", r, err
	}
	for _, o := range recipe.Outputs {
		if len(o.Enrich) > 0 {
			return "", r, errors.New("standalone recipes with AI require an SDK generator")
		}
	}
	bundle, err := projection.Pack(recipe, nil)
	if err != nil {
		return "", r, err
	}
	r.Definitions, err = bundle.Compile("")
	return recipe.ID, r, err
}

// PublishProject evaluates a data-only recipe. SDK projects provide their
// own entry point and call BuildProject instead.
func PublishProject(ctx context.Context, root, dir string, opt projection.Options) (projection.Report, error) {
	var empty projection.Report
	rev, err := workspace.ProjectRevision(dir)
	if err != nil {
		return empty, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, "projection.json"))
	if err != nil {
		return empty, err
	}
	target, r, err := standaloneRecipe(raw)
	if err != nil {
		return empty, err
	}
	opt.Target = target
	r.ProjectCommit = rev
	return BuildProject(ctx, root, dir, r, opt)
}

// BuildProject snapshots a workspace but publishes into a separate directory.
// Workspace installations, indexes and the current workspace release are untouched.
func BuildProject(ctx context.Context, root, dir string, r projection.Runtime, opt projection.Options) (projection.Report, error) {
	var empty projection.Report
	src, err := os.Stat(root)
	if err != nil {
		return empty, err
	}
	dst, err := os.Stat(dir)
	if err != nil {
		return empty, err
	}
	if !dst.IsDir() || os.SameFile(src, dst) {
		return empty, errors.New("use a separate projection directory")
	}
	id, err := workspace.ProjectID(root)
	if err != nil {
		return empty, err
	}
	if id == "" {
		return empty, errors.New("workspace ID required")
	}
	rev, err := workspace.ProjectRevision(dir)
	if err != nil {
		return empty, err
	}
	if r.ProjectCommit != "" && rev != r.ProjectCommit {
		return empty, errors.New("projection sources changed, retry")
	}
	r.WorkspaceID, r.ProjectCommit = id, rev
	return buildProjections(ctx, root, r, opt, "none", nil, dir)
}

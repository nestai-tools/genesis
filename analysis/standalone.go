package analysis

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
)

// InitProject creates an SDK project or copies a portable recipe. Inside
// projections/<name> the workspace owns both code and published files.
func InitProject(dir string, recipe []byte, noGit bool) error {
	owner, err := workspace.ProjectionWorkspace(dir)
	if err != nil {
		return err
	}
	files := map[string]string{".gitignore": "/dist/\n"}
	var name string
	if owner != "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return err
		}
		name = filepath.Base(abs)
		if !localProjectName(name) {
			return errors.New("invalid or reserved workspace projection name")
		}
		if _, err := os.Lstat(filepath.Join(owner, recipePath(name))); err == nil {
			return fmt.Errorf("a library projection named %q is already installed", name)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		noGit = true
	} else {
		files[".gitattributes"] = "/projections/runtime/** -text\n"
		files["projections/runtime/.gitignore"] = "/*/cache/\n/*/build.lock\n/*/.tmp-*\n"
	}
	if recipe != nil {
		id, _, err := standaloneRecipe(recipe)
		if err != nil {
			return err
		}
		if name != "" && name != id {
			return errors.New("projection directory must match the recipe id")
		}
		// Keep a user-authored recipe exactly as supplied for editing.
		name := "projection.json"
		if wire.IsFrame(recipe) {
			name = "projection.gfb"
		}
		files[name] = string(recipe)
	}
	return workspace.InitStandalone(dir, noGit, files)
}

func localProjectName(name string) bool {
	switch name {
	case "runtime", "definitions", "knowledge", "catalog", "relations", "shared", "chronology", "entities", "relationships", "topics", "context", "timeline", "index.md", "manifest.json", "manifest.gfb":
		return false
	}
	return projection.ValidName(name)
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
	raw, err := wire.ReadFile(filepath.Join(dir, "projection.gfb"))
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

// BuildProject publishes embedded definitions in the workspace runtime.
// Independent projection directories keep their own runtime.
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
	owner, err := workspace.ProjectionWorkspace(dir)
	if err != nil {
		return empty, err
	}
	r.Root = dir
	if owner != "" {
		expected, err := os.Stat(owner)
		if err != nil {
			return empty, err
		}
		if !os.SameFile(src, expected) {
			return empty, errors.New("projection belongs to another workspace")
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			return empty, err
		}
		if !localProjectName(opt.Target) || filepath.Base(abs) != opt.Target {
			return empty, errors.New("workspace projection name must match the directory")
		}
		r.Root = root
	}
	r.WorkspaceID, r.ProjectCommit = id, rev
	return buildProjections(ctx, root, r, opt, "none", nil, dir)
}

// workspaceRecipe only discovers plain data. Code in an SDK directory is
// run by its author, never implicitly by project list/build or the API.
func workspaceRecipe(root, name string) (string, error) {
	if root == "" || !localProjectName(name) {
		return "", nil
	}
	dir := filepath.Join(root, "projections", name)
	st, err := os.Lstat(filepath.Join(dir, "projection.gfb"))
	if errors.Is(err, os.ErrNotExist) {
		st, err = os.Lstat(filepath.Join(dir, "projection.json"))
	}
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", errors.New("expected a regular projection file")
	}
	owner, err := workspace.ProjectionWorkspace(dir)
	if err != nil || owner == "" {
		return "", err
	}
	return dir, nil
}

func listEmbedded(root string, list []projection.Descriptor) ([]projection.Descriptor, error) {
	if root == "" {
		return list, nil
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := fs.ReadDir(dir.FS(), "projections")
	if errors.Is(err, os.ErrNotExist) {
		return list, nil
	}
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, d := range list {
		known[d.ID] = true
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || known[name] || !localProjectName(name) {
			continue
		}
		path, err := workspaceRecipe(root, name)
		if err != nil {
			return nil, err
		}
		if path != "" {
			raw, err := wire.Read(dir, filepath.Join("projections", name, "projection.gfb"))
			if err != nil {
				return nil, err
			}
			id, r, err := standaloneRecipe(raw)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if id != name {
				return nil, fmt.Errorf("directory %s does not match recipe %s", name, id)
			}
			list = append(list, r.Definitions[0].Descriptor)
			continue
		}
		release, err := projection.ReadRelease(dir, name)
		if errors.Is(err, projection.ErrUnpublished) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if release.WorkspaceID != "" {
			list = append(list, release.Steps[name].Definition)
		}
	}
	return list, nil
}

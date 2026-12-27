package analysis

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
)

const viewsManifest = "projections/manifest.gfb"

// Legacy rendering is restricted to byte-for-byte Git replay. Normal
// publications always emit FlatBuffers, including in an upgraded project.
type viewFormat bool

const (
	nativeViews viewFormat = false
	legacyViews viewFormat = true
)

func (f viewFormat) ext() string {
	if f == legacyViews {
		return ".json"
	}
	return wire.Extension
}

func (f viewFormat) encode(v any) ([]byte, error) {
	if f != legacyViews {
		return wire.Marshal(v)
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// ArchiveViews is the import hook invoked under the document publication lock.
func ArchiveViews(root, id string) (workspace.ProjectionFiles, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return workspace.ProjectionFiles{}, err
	}
	defer dir.Close()
	return editionViews(dir, edition{id: id})
}

func editionViews(dir *os.Root, update edition) (workspace.ProjectionFiles, error) {
	var files workspace.ProjectionFiles
	if _, err := wire.Stat(dir, viewsManifest); os.IsNotExist(err) {
		return files, nil
	} else if err != nil {
		return files, err
	}
	g, err := catalog(dir)
	if err != nil {
		return files, err
	}
	for _, e := range g.Evidence {
		if e.DocumentID != update.id {
			continue
		}
		ctx := context.Background()
		v, err := makeView(ctx, dir, g, nil, update, nil)
		if err != nil {
			return files, err
		}
		_, err = dir.Stat("knowledge/discoveries")
		if os.IsNotExist(err) {
			_, err = dir.Stat("knowledge/structural-discovery")
		}
		if err == nil {
			files.Cards, files.PriorCards = map[string][]byte{}, map[string][]byte{}
			if err := v.inferenceCards(dir, files.Cards, files.PriorCards); err != nil {
				return files, err
			}
		} else if !os.IsNotExist(err) {
			return files, err
		}
		_, files.Next, files.Previous, err = prepareViews(ctx, dir, v, false)
		return files, err
	}
	return files, nil
}

func prepareViews(ctx context.Context, dir *os.Root, v *View, rebuild bool) (projection.Plan, map[string][]byte, map[string][]byte, error) {
	return prepareViewFiles(ctx, dir, v, rebuild, nativeViews)
}

func prepareViewFiles(ctx context.Context, dir *os.Root, v *View, rebuild bool, format viewFormat) (projection.Plan, map[string][]byte, map[string][]byte, error) {
	var old projection.Generation
	var empty projection.Plan
	prev := map[string][]byte{}
	old.Files = map[string][]byte{}
	raw, err := wire.Read(dir, viewsManifest)
	if err == nil {
		if err := wire.Decode(raw, &old.Manifest); err != nil || old.Manifest.Schema != projection.Schema || old.Manifest.Resources == nil {
			return empty, nil, nil, fmt.Errorf("unrecognized %s, preserving existing contents", viewsManifest)
		}
		old.Legacy = !wire.IsFrame(raw)
		prev[wire.PriorName(viewsManifest, raw)] = raw
		names := slices.Sorted(maps.Keys(old.Manifest.Resources))
		contents := make([][]byte, len(names))
		err = readOrdered(len(names), 128, func(i int) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := names[i]
			if !projection.ValidPath(name) {
				return fmt.Errorf("invalid projection path %q", name)
			}
			key := "projections/" + name
			data, err := dir.ReadFile(key)
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			if digest(data) != old.Manifest.Resources[name].Hash || !bytes.HasPrefix(data, []byte(projection.Marker)) {
				return fmt.Errorf("preserving modified projection %s, save your edits before rebuilding", key)
			}
			contents[i] = data
			return nil
		})
		if err != nil {
			return empty, nil, nil, err
		}
		for i, name := range names {
			if data := contents[i]; data != nil {
				old.Files[name] = data
				prev["projections/"+name] = data
			}
		}
	} else if !os.IsNotExist(err) {
		return empty, nil, nil, err
	}
	render := projection.Build
	if format == legacyViews {
		render = projection.ReplayLegacy
	}
	gen, plan, err := render(ctx, v.Snapshot, v.pages(format), old, rebuild)
	if err != nil {
		return empty, nil, nil, err
	}
	next := map[string][]byte{}
	for name, data := range gen.Files {
		next["projections/"+name] = data
	}
	data, err := format.encode(gen.Manifest)
	if err != nil {
		return empty, nil, nil, err
	}
	next["projections/manifest"+format.ext()] = data
	return plan, next, prev, nil
}

// ProjectKnowledge rebuilds local indexes independently of model providers.
func ProjectKnowledge(ctx context.Context, root string, planOnly, rebuild bool) (projection.Plan, error) {
	return projectKnowledge(ctx, root, planOnly, rebuild, nativeViews)
}

func projectKnowledge(ctx context.Context, root string, planOnly, rebuild bool, format viewFormat) (projection.Plan, error) {
	var empty projection.Plan
	lock, err := workspace.LockKnowledge(root)
	if err != nil {
		return empty, err
	}
	defer lock.Close()
	dir, err := os.OpenRoot(root)
	if err != nil {
		return empty, err
	}
	defer dir.Close()
	g, err := catalog(dir)
	if err != nil {
		return empty, err
	}
	v, err := makeView(ctx, dir, g, nil, edition{}, nil)
	if err != nil {
		return empty, err
	}
	plan, files, prior, err := prepareViewFiles(ctx, dir, v, rebuild, format)
	if err != nil {
		return empty, err
	}
	if planOnly {
		for p, body := range files {
			if _, known := prior[p]; known {
				continue
			}
			old, err := dir.ReadFile(p)
			if err == nil && !bytes.Equal(old, body) {
				return empty, fmt.Errorf("unmanaged file %s", p)
			}
			if err != nil && !os.IsNotExist(err) {
				return empty, err
			}
		}
		return plan, nil
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	return plan, publishLocal(ctx, dir, lock, "project: build knowledge views", nil, nil, workspace.ProjectionFiles{Next: files, Previous: prior})
}

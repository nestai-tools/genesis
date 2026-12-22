package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
	"github.com/nestai-tools/genesis/projection/indexes"
)

// BuiltinProjections are ordinary SDK clients. Hosts can compose additional
// definitions without changing the catalog or the existing Markdown renderer.
func BuiltinProjections() []projection.Definition {
	export := func(id, selector, filename string) projection.Definition {
		return projection.Definition{
			ShareKey: "builtin-export/v1", Descriptor: projection.Descriptor{ID: id, Version: "1", Inputs: []string{selector}, Outputs: []string{filename}},
			Build: func(_ context.Context, in projection.Input) (projection.Files, error) {
				return projection.Files{filename: in.Values[selector] + "\n"}, nil
			},
			Validate: func(_ context.Context, in projection.Input, out projection.Files) error {
				if out[filename] != in.Values[selector]+"\n" {
					return errors.New("export differs from approved records")
				}
				return nil
			},
		}
	}
	return []projection.Definition{
		export("catalog", "entities", "catalog.json"),
		export("relations", "relations", "relations.json"),
		{
			ShareKey: "builtin-knowledge/v1", Descriptor: projection.Descriptor{ID: "knowledge", Version: "1", Depends: []string{"catalog", "relations"}, Outputs: []string{"index.md"}},
			Build: func(ctx context.Context, in projection.Input) (projection.Files, error) {
				var entities []Entity
				var links []Fact
				if err := json.Unmarshal([]byte(in.Dependencies["catalog"]["catalog.json"]), &entities); err != nil {
					return nil, err
				}
				if err := json.Unmarshal([]byte(in.Dependencies["relations"]["relations.json"]), &links); err != nil {
					return nil, err
				}
				types := map[string]int{}
				ids := map[string]bool{}
				for _, e := range entities {
					types[e.Type]++
					ids[e.ID] = true
				}
				inferred := 0
				for _, l := range links {
					if !ids[l.Subject] || !ids[l.Target] {
						return nil, fmt.Errorf("unresolved relation %q", l.ID)
					}
					if l.Kind == "inferred" {
						inferred++
					}
				}
				var b strings.Builder
				fmt.Fprintf(&b, "# Zatwierdzona wiedza\n\n[Artefakty](catalog.json) · %d\n\n[Relacje](relations.json) · %d bezpośrednich · %d wnioskowanych\n\n## Typy artefaktów\n\n", len(entities), len(links)-inferred, inferred)
				for _, k := range slices.Sorted(maps.Keys(types)) {
					fmt.Fprintf(&b, "- %s · %d\n", plain(k), types[k])
				}
				return projection.Files{"index.md": b.String()}, ctx.Err()
			},
			Validate: func(_ context.Context, _ projection.Input, out projection.Files) error {
				for _, p := range []string{"catalog.json", "relations.json"} {
					if !strings.Contains(out["index.md"], "]("+p+")") {
						return fmt.Errorf("missing link to %s", p)
					}
				}
				return nil
			},
		},
	}
}

// ProjectionValues returns immutable JSON inputs. Separate selectors keep
// unrelated edits from invalidating projections with narrower dependencies.
func (v *View) ProjectionValues(selectors []string) (map[string]string, error) {
	return v.refined().projectionValues(selectors, nil)
}
func (v *View) projectionValues(selectors []string, filters map[string][]projection.Filter) (map[string]string, error) {
	out := map[string]string{}
	for _, name := range selectors {
		var value any
		narrow := len(filters[name]) > 0 && !slices.ContainsFunc(filters[name], func(f projection.Filter) bool { return len(f.Fields)+len(f.Types) == 0 })
		if narrow && (name == "entities" || name == "cards") {
			value = v.selectedEntities(name == "cards", filters[name])
		} else {
			switch name {
			case "entities":
				value = append([]Entity{}, v.Entities...)
			case "cards":
				type card struct {
					Entity
					Facts    []Fact `json:"facts"`
					Inferred []Fact `json:"inferred"`
				}
				cards := make([]card, 0, len(v.Entities))
				for _, e := range v.Entities {
					cards = append(cards, card{e, v.Rows[e.ID], v.Inferred[e.ID]})
				}
				value = cards
			case "sections":
				value = v.Sections
			case "events":
				value = v.Events
			case "time_links":
				value = v.TimeLinks
			case "structural_discovery":
				value = v.Structural
			case "temporal_discovery":
				value = v.TemporalDiscovery
			case "reconcile":
				value = v.Reconcile
			case "assertions", "mentions", "relations":
				facts := []Fact{}
				for _, e := range v.Entities {
					for _, f := range v.Rows[e.ID] {
						if f.Subject == e.ID && f.Kind+"s" == name {
							facts = append(facts, f)
						}
					}
					if name == "relations" {
						for _, f := range v.Inferred[e.ID] {
							if f.Subject == e.ID {
								facts = append(facts, f)
							}
						}
					}
				}
				value = facts
			default:
				return nil, fmt.Errorf("unknown knowledge selector %q", name)
			}
		}
		data, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		out[name] = string(data)
	}
	return out, nil
}

// PublishedAdapters returns the required backend and the manifest generation
// that selected it. A file-only or unpublished target has no backend.
func PublishedAdapters(root, target string) (backend, generation string, err error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return "", "", err
	}
	defer dir.Close()
	old, err := projection.ReadRelease(dir, target)
	if err != nil && !errors.Is(err, projection.ErrUnpublished) {
		return "", "", err
	}
	for _, id := range []string{"neo4j", "pgvector"} {
		if _, ok := old.Adapters[id]; ok {
			if backend == "" {
				backend = id
			} else {
				backend = "both"
			}
		}
	}
	return backend, old.Generation, nil
}

// BuildProjections pins inputs under the workspace lock, then releases it
// before running host code. The same lock guards the final compare-and-swap.
func BuildProjections(ctx context.Context, root string, r projection.Runtime, opt projection.Options, backend string) (projection.Report, error) {
	return buildProjections(ctx, root, r, opt, backend, nil, "")
}
func buildProjections(ctx context.Context, root string, r projection.Runtime, opt projection.Options, backend string, expected *projection.Bundle, project string) (projection.Report, error) {
	var empty projection.Report
	if backend != "" && backend != "none" && backend != "neo4j" && backend != "pgvector" && backend != "both" {
		return empty, errors.New("backend must be none, neo4j, pgvector or both")
	}
	if _, err := r.Describe(); err != nil {
		return empty, err
	}
	filters, scope, err := r.SourceFilters(opt.Target)
	selectors := slices.Sorted(maps.Keys(filters))
	if err != nil {
		return empty, err
	}
	if backend == "" {
		// Preserve required adapters on an update. Removing them is explicit.
		var generation string
		backend, generation, err = PublishedAdapters(root, opt.Target)
		if err != nil {
			return empty, err
		}
		if opt.ExpectedGeneration == nil {
			opt.ExpectedGeneration = &generation
		}
	}
	external := backend != "" && backend != "none"
	var previous indexes.State
	var guard *os.File
	if external && !opt.Plan {
		guard, err = workspace.ProjectionGuard(false)
		if err != nil {
			return empty, err
		}
		defer func() {
			if guard != nil {
				guard.Close()
			}
		}()
		if _, err := workspace.EnsureBinding(root); err != nil {
			return empty, err
		}
	}
	started := time.Now()
	var inputReused bool
	var snap projection.Snapshot
	var trees, startHead string
	embedded := project != "" && r.Root == root
	var state indexes.State
	var data *indexes.Dataset
	err = inspectLocked(ctx, root, func(dir *os.Root, lock *workspace.RevisionLock) error {
		if err := checkDefinition(dir, expected); err != nil {
			return err
		}
		commit, err := lock.Head()
		if err != nil {
			return err
		}
		startHead = commit
		if embedded {
			commit, err = workspace.InputRevision(root)
			if err != nil {
				return err
			}
		}
		trees = workspace.ProjectionHead(root)
		if commit == "" || trees == "" {
			return errors.New("commit the workspace inputs before building a release")
		}
		withIndex := external && !opt.Plan
		scoped := scope != nil && !scope.Full
		var cache selectorCache
		if scoped && expected != nil {
			cache = selectorCacheFor(opt.Target, trees, filters, scope, withIndex)
			if !opt.Rebuild {
				snap, data, inputReused = cache.read(dir, commit, withIndex)
			}
		}
		if !inputReused {
			inv, err := readInventory(ctx, dir)
			if err != nil {
				return err
			}
			v, err := makeView(ctx, dir, inv.graph, nil, edition{}, nil)
			if err != nil {
				return err
			}
			v = v.refined()
			values, err := v.projectionValues(selectors, filters)
			if err != nil {
				return err
			}
			snap = projection.Snapshot{Commit: commit, ID: v.Snapshot, Values: values}
			if withIndex {
				if scoped {
					data, err = scopedData(ctx, v, *scope)
				} else {
					state, err = indexState(dir, inv, v)
					if err == nil {
						data, err = indexData(ctx, dir, inv, v)
					}
				}
				if err != nil {
					return err
				}
			}
			if !opt.Plan {
				cache.write(dir, snap, data)
			}
		}
		if withIndex {
			if scoped {
				space, err := indexes.Space(root)
				if err != nil {
					return err
				}
				state = indexes.State{Format: indexes.Format, Space: space, Accepted: snap.ID, Head: trees, Model: indexes.Model, Phase: "accepted"}
			}
			data.Rebuild = opt.Rebuild
			if old, e := projection.ReadRelease(dir, opt.Target); e == nil {
				previous, _ = releaseState(old.Adapters["neo4j"].Data, "neo4j", state.Space, old.Snapshot)
			}
		}
		return nil
	})
	if err != nil {
		return empty, err
	}
	if project == "" {
		r.Root = root
	}
	r.Materializers = slices.Clone(r.Materializers)
	for _, id := range []string{"pgvector", "neo4j"} {
		if backend == id || backend == "both" {
			adapterState := state
			if data != nil {
				adapterState.Snapshot = datasetKey(id, data)
				if id == "neo4j" {
					adapterState.Pool = "sdk/" + opt.Target
				}
			}
			adapter, closeDB := releaseIndex(id, adapterState, data)
			defer closeDB()
			r.Materializers = append(r.Materializers, adapter)
		}
	}
	if r.Guard != nil {
		return empty, errors.New("BuildProjections owns the workspace guard")
	}
	r.Guard = func() (io.Closer, error) {
		lock, err := workspace.LockKnowledge(root)
		if err != nil {
			return nil, err
		}
		head, err := lock.Head()
		if err != nil || head != startHead || workspace.ProjectionHead(root) != trees {
			lock.Close()
			return nil, errors.New("workspace changed during projection build, retry")
		}
		if project != "" {
			rev, err := workspace.ProjectRevision(project)
			if err != nil || rev != r.ProjectCommit {
				lock.Close()
				return nil, errors.New("projection sources changed during build, retry")
			}
		}
		if expected != nil {
			dir, err := os.OpenRoot(root)
			if err == nil {
				err = checkDefinition(dir, expected)
				dir.Close()
			}
			if err != nil {
				lock.Close()
				return nil, err
			}
		}
		return lock, nil
	}
	if data != nil {
		data.Checkpoint = checkpoint
	}
	inputMS := float64(time.Since(started).Microseconds()) / 1000
	if project != "" {
		if embedded && !opt.Plan {
			if err := projection.TrackRelease(root, opt.Target); err != nil {
				return empty, err
			}
		}
		report, err := r.Run(ctx, snap, opt)
		report.InputMS = inputMS
		return report, err
	}
	report, err := runProjection(ctx, root, r, snap, opt, inputMS, inputReused)
	if err == nil && report.Status == "published" && previous.Generation != "" && previous.Pool == "sdk/"+opt.Target && report.Actions["adapter:neo4j"] == "prepare" {
		guard.Close()
		guard = nil
		recycleRelease(ctx, root, previous)
	}
	return report, err
}

func ProjectionStatus(root, target string) (projection.Report, error) {
	rep := projection.Report{Target: target, Status: "unpublished"}
	lock, err := workspace.LockKnowledge(root)
	if err != nil {
		return rep, err
	}
	defer lock.Close()
	rep.Head, err = lock.Head()
	if err != nil {
		return rep, err
	}
	s, err := projection.OpenRelease(root, target)
	if errors.Is(err, projection.ErrUnpublished) {
		return rep, nil
	}
	if err != nil {
		return rep, err
	}
	rep.Published = &s.Release
	rep.Directory = s.Directory()
	rep.Status = "current"
	if s.WorkspaceID != "" {
		rep.Head, err = workspace.InputRevision(root)
		if err != nil {
			return rep, err
		}
		rev, err := workspace.ProjectRevision(filepath.Join(root, "projections", target))
		if err != nil || rev == "" || rev != s.ProjectCommit {
			rep.Status = "stale"
		}
	}
	if rep.Head != s.Commit || workspace.ProjectionHead(root) == "" {
		rep.Status = "stale"
	}
	if target != "catalog" && target != "relations" && target != "knowledge" {
		l, err := loadLibrary(root, true)
		if err != nil {
			return rep, err
		}
		if b, ok := l.selected[target]; ok {
			defs, _ := b.Compile("")
			if s.Steps[target].Definition.Config != defs[len(defs)-1].Config {
				rep.Status = "stale"
			}
		}
	}
	return rep, nil
}

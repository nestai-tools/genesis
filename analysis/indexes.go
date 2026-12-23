package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

type IndexOptions struct {
	Backend                  string
	Rebuild, Status, Disable bool
}
type IndexResult struct {
	Status string         `json:"status"`
	Index  *indexes.State `json:"index,omitempty"`
}
type Retrieval struct {
	Accepted string        `json:"-"`
	Snapshot string        `json:"snapshot_sha256"`
	Hits     []indexes.Hit `json:"hits"`
}

func readIndex(dir *os.Root) (indexes.State, error) {
	var s indexes.State
	raw, err := dir.ReadFile(indexes.Receipt)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err = json.Unmarshal(raw, &s); err != nil {
		return s, err
	}
	binding, err := workspace.IndexBinding(dir.Name())
	if err != nil {
		return s, err
	}
	if binding.Space == "" && binding.WorkspaceID != "" {
		binding, err = workspace.EnsureBinding(dir.Name())
		if err != nil {
			return s, err
		}
	}
	if s.Space == "" || s.Space != binding.Space {
		return indexes.State{}, nil
	}
	return s, nil
}
func indexState(dir *os.Root, inv *inventory, v *View) (indexes.State, error) {
	space, err := indexes.Space(dir.Name())
	if err != nil {
		return indexes.State{}, err
	}
	s := indexes.State{Format: indexes.Format, Head: workspace.ProjectionHead(dir.Name()), Space: space, Accepted: v.Snapshot, Model: indexes.Model, Phase: "accepted"}
	keys := []string{indexes.Format, s.Model, s.Accepted}
	if raw, err := dir.ReadFile("schemas/state.json"); err == nil {
		keys = append(keys, digest(raw))
	} else if !os.IsNotExist(err) {
		return s, err
	}
	for _, d := range inv.Documents {
		keys = append(keys, d.ID, d.SHA, d.StructureSHA, fmt.Sprint(d.Revision), strings.Join(d.Tags, "\x1f"))
		if raw, err := dir.ReadFile("documents/" + d.ID + "/media/manifest.json"); err == nil {
			keys = append(keys, digest(raw))
		} else if !os.IsNotExist(err) {
			return s, err
		}
		keys = append(keys, d.Changes...)
		if d.KnowledgeRevision != d.Revision {
			s.Phase = "source"
		}
	}
	if len(inv.pending) > 0 {
		s.Phase = "draft"
	}
	s.Snapshot = indexes.Hash(strings.Join(keys, "\x00"))
	return s, nil
}
func indexSnapshot(ctx context.Context, root string, materialize bool) (indexes.State, indexes.State, *indexes.Dataset, error) {
	var old, s indexes.State
	var data *indexes.Dataset
	err := inspect(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock, inv *inventory) error {
		var err error
		old, err = readIndex(dir)
		if err != nil {
			return err
		}
		v, err := makeView(ctx, dir, inv.graph, nil, edition{}, nil)
		if err != nil {
			return err
		}
		s, err = indexState(dir, inv, v)
		if err != nil {
			return err
		}
		if materialize {
			data, err = indexData(ctx, dir, inv, v)
		}
		return err
	})
	return old, s, data, err
}

// ProjectIndexes publishes a single generation pointer under the repository
// lock only after validating both databases and checking for concurrent edits.
func ProjectIndexes(ctx context.Context, root string, opt IndexOptions) (IndexResult, error) {
	return projectIndexes(ctx, root, opt, true)
}

func projectIndexes(ctx context.Context, root string, opt IndexOptions, track bool) (IndexResult, error) {
	var result IndexResult
	if !opt.Status {
		guard, err := workspace.ProjectionGuard(false)
		if err != nil {
			return result, err
		}
		defer guard.Close()
		if _, err := workspace.EnsureBinding(root); err != nil {
			return result, err
		}
	}
	if opt.Disable {
		err := inspect(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock, _ *inventory) error {
			s, err := readIndex(dir)
			if err != nil {
				return err
			}
			if err := dir.Remove(indexes.Receipt); err != nil && !os.IsNotExist(err) {
				return err
			}
			if err := clearPending(dir); err != nil {
				return err
			}
			if s.Space != "" {
				return workspace.RecordPublication(root, s.Space, "", nil)
			}
			return nil
		})
		return IndexResult{Status: "disabled"}, err
	}
	target, pending, err := IndexTarget(root)
	if err != nil {
		return result, err
	}
	old, s, data, err := indexSnapshot(ctx, root, !opt.Status)
	if err != nil {
		return result, err
	}
	s.Backend = opt.Backend
	if s.Backend == "" {
		s.Backend = target
	}
	if s.Backend == "" {
		s.Backend = "both"
	}
	if opt.Status && pending {
		if old.Generation != "" {
			return IndexResult{Status: "deferred", Index: &old}, nil
		}
		return IndexResult{Status: "deferred"}, nil
	}
	if opt.Status && old.Generation == "" {
		return IndexResult{Status: "disabled"}, nil
	}
	// A receipt from an older encoder is stale even when the databases are
	// offline. Keep the published generation until its replacement validates.
	if opt.Status && (old.Format != s.Format || old.Model != s.Model) {
		return IndexResult{Status: "stale", Index: &old}, nil
	}
	if opt.Status && !indexes.Reachable(ctx, s.Backend) {
		return IndexResult{Status: "offline", Index: &old}, ctx.Err()
	}
	runtime, err := indexes.Open(ctx, s.Backend)
	if err != nil {
		if opt.Status && unavailable(ctx, err) {
			return IndexResult{Status: "offline", Index: &old}, nil
		}
		return result, err
	}
	defer runtime.Close()
	if old.Format == s.Format && old.Model == s.Model && old.Generation != "" && old.Backend == s.Backend && !opt.Rebuild {
		if err := runtime.Validate(ctx, old); err == nil {
			if old.Snapshot == s.Snapshot && old.Head == s.Head {
				if !opt.Status {
					if err := runtime.EnsureTextIndex(ctx); err != nil {
						return result, err
					}
				}
				if pending && !opt.Status {
					err = inspect(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock, _ *inventory) error {
						if workspace.ProjectionHead(root) != s.Head {
							return errors.New("workspace changed during indexing")
						}
						return clearPending(dir)
					})
					if err != nil {
						return result, err
					}
				}
				return IndexResult{Status: "current", Index: &old}, nil
			}
			if opt.Status {
				return IndexResult{Status: "stale", Index: &old}, nil
			}
		} else if opt.Status {
			return result, err
		}
	}
	if opt.Status {
		return result, errors.New("status does not change adapters")
	}
	if len(data.Nodes) == 0 {
		return result, errNoStructure
	}
	published := false
	defer func() {
		scope, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if !published {
			_ = runtime.Drop(scope, s)
		}
	}()
	success := false
	if track {
		var finish func(bool)
		ctx, finish, err = trackIndexBuild(ctx, root, &s, data)
		if err != nil {
			return result, err
		}
		defer func() { finish(success) }()
	}
	data.Rebuild = opt.Rebuild
	if err := runtime.Build(ctx, &s, data); err != nil {
		return result, err
	}
	if track {
		reportTask(ctx, func(p *TaskProgress) { p.Indexing.Phase = "publishing" })
	}
	err = inspect(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock, inv *inventory) error {
		prev, err := readIndex(dir)
		if err != nil {
			return err
		}
		v, err := makeView(ctx, dir, inv.graph, nil, edition{}, nil)
		if err != nil {
			return err
		}
		live, err := indexState(dir, inv, v)
		if err != nil {
			return err
		}
		if prev.Generation != old.Generation || live.Space != s.Space || live.Snapshot != s.Snapshot || live.Head != s.Head {
			return errors.New("workspace changed during indexing, rerun project indexes")
		}
		raw, err := json.MarshalIndent(s, "", "  ")
		if err != nil {
			return err
		}
		if err := workspace.Publish(dir, indexes.Receipt, append(raw, '\n'), false); err != nil {
			return err
		}
		published = true
		return clearPending(dir)
	})
	if err != nil {
		return result, err
	}
	err = workspace.RecordPublication(root, s.Space, old.Generation, func() error {
		scope, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if !opt.Rebuild && s.Phase == "draft" && old.Format == s.Format && old.Backend == s.Backend && old.Space == s.Space {
			return runtime.Recycle(scope, old)
		}
		return runtime.Drop(scope, old)
	})
	if err != nil {
		return IndexResult{Status: "published", Index: &s}, fmt.Errorf("published indexes, could not retire previous generation: %w", err)
	}
	success = true
	return IndexResult{Status: "published", Index: &s}, nil
}

func Retrieve(ctx context.Context, root, q string, limit int, draft bool) (Retrieval, error) {
	if limit == 0 {
		limit = 12
	}
	if strings.TrimSpace(q) == "" || limit < 1 || limit > 200 {
		return Retrieval{}, errors.New("require a query and a limit 1..200")
	}
	if result, ok, err := fastSearch(ctx, root, q, limit, draft); ok || err != nil {
		return result, err
	}
	// Git-less or modified workspace, unavailable adapter, or missing generation.
	// Always use the current files when the projection cannot prove its scope.
	var out Retrieval
	err := inspect(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock, inv *inventory) error {
		v, err := makeView(ctx, dir, inv.graph, nil, edition{}, nil)
		if err != nil {
			return err
		}
		s, err := indexState(dir, inv, v)
		if err != nil {
			return err
		}
		var hits []indexes.Hit
		// With manual Git commits a clean tree may be unavailable. The
		// validated file snapshot can still establish a matching generation.
		if s.Head == "" {
			prev, err := readIndex(dir)
			if err != nil {
				return err
			}
			if prev.Snapshot == s.Snapshot && prev.Head == "" {
				hits, _, _ = searchGeneration(ctx, prev, q, limit, draft)
				if err := ctx.Err(); err != nil {
					return err
				}
			}
		}
		if len(hits) == 0 {
			data, err := indexData(ctx, dir, inv, v)
			if err != nil {
				return err
			}
			hits = data.Lookup(q, limit, draft)
		}
		if err := hydrate(dir, hits, draft); err != nil {
			return err
		}
		out = Retrieval{Snapshot: s.Snapshot, Hits: hits, Accepted: s.Accepted}
		return nil
	})
	return out, err
}

package analysis

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

type IndexOptions struct {
	Backend                  string
	Rebuild, Status, Disable bool
	AfterAnalysis            bool
	ExpectedSources          string
	finalHead                string
	consume                  *request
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
	return readBoundIndex(dir, true)
}

// A read-only question must not register a copied workspace as a side effect.
func readBoundIndex(dir *os.Root, register bool) (indexes.State, error) {
	var s indexes.State
	raw, err := wire.Read(dir, indexes.Receipt)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err = wire.Decode(raw, &s); err != nil {
		return s, err
	}
	binding, err := workspace.IndexBinding(dir.Name())
	if err != nil {
		return s, err
	}
	if register && binding.Space == "" && binding.WorkspaceID != "" {
		binding, err = workspace.EnsureBinding(dir.Name())
		if err != nil {
			return s, err
		}
	}
	if s.Backend != indexes.Backend || s.Space == "" || s.Space != binding.Space {
		return indexes.State{}, nil
	}
	return s, nil
}
func indexState(dir *os.Root, inv *inventory, v *View) (indexes.State, error) {
	space, err := indexes.Space(dir.Name())
	if err != nil {
		return indexes.State{}, err
	}
	s := indexes.State{Format: indexes.Format, Head: workspace.ProjectionHead(dir.Name()), Space: space, Accepted: v.Snapshot, Phase: "accepted"}
	keys := []string{indexes.Format, s.Accepted}
	if raw, err := wire.Read(dir, "schemas/state.gfb"); err == nil {
		keys = append(keys, digest(raw))
	} else if !os.IsNotExist(err) {
		return s, err
	}
	for _, d := range inv.Documents {
		keys = append(keys, d.ID, d.SHA, d.StructureSHA, fmt.Sprint(d.Revision), strings.Join(d.Tags, "\x1f"))
		if raw, err := wire.Read(dir, "documents/"+d.ID+"/media/manifest.gfb"); err == nil {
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

// Read the target and receipt under the same lock. Local-only workspaces
// can report disabled without decoding every document and knowledge card.
func indexSnapshot(ctx context.Context, root string, opt IndexOptions) (old, s indexes.State, data *indexes.Dataset, pending bool, err error) {
	err = inspectLocked(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock) error {
		target, err := pendingBackend(dir)
		if err != nil {
			return err
		}
		if err := opt.checkRequest(dir); err != nil {
			return err
		}
		pending = target != ""
		old, err = readIndex(dir)
		if err != nil || opt.Status && (pending || old.Generation == "" || old.Format != indexes.Format) {
			return err
		}
		if opt.finalHead != "" {
			if err := checkFinalTarget(dir, opt.finalHead); err != nil {
				return err
			}
		}
		inv, err := readInventory(ctx, dir)
		if err != nil {
			return err
		}
		v, err := inv.view(ctx, dir)
		if err != nil {
			return err
		}
		s, err = indexState(dir, inv, v)
		if err != nil {
			return err
		}
		s.Backend = indexes.Backend
		if opt.finalHead != "" && (s.Phase != "accepted" || s.Head != opt.finalHead) {
			return errIncompleteAnalysis
		}
		if !opt.Status {
			data, err = indexData(ctx, dir, inv, v)
		}
		return err
	})
	return
}

// ProjectIndexes publishes a single generation pointer under the repository
// lock only after validating the graph and checking for concurrent edits.
func ProjectIndexes(ctx context.Context, root string, opt IndexOptions) (IndexResult, error) {
	if opt.AfterAnalysis {
		if opt.Rebuild || opt.Status || opt.Disable || opt.Backend != "" && opt.Backend != indexes.Backend {
			return IndexResult{}, errors.New("after-analysis requires a normal Neo4j publication")
		}
		p, err := Plan(ctx, root, PlanOptions{finalGraph: true})
		if err != nil {
			return IndexResult{}, err
		}
		return publishFinalGraph(ctx, root, p, opt.ExpectedSources)
	}
	if opt.ExpectedSources != "" {
		return IndexResult{}, errors.New("expected sources requires after-analysis")
	}
	return projectIndexes(ctx, root, opt, true)
}

func projectIndexes(ctx context.Context, root string, opt IndexOptions, track bool) (IndexResult, error) {
	var result IndexResult
	if opt.Backend != "" && opt.Backend != indexes.Backend {
		return result, errors.New("backend must be neo4j")
	}
	if opt.Status && (opt.Disable || opt.Rebuild) || opt.Disable && opt.Rebuild {
		return result, errors.New("choose only one of status, disable or rebuild")
	}
	var binding workspace.Registration
	if !opt.Status {
		guard, err := workspace.ProjectionGuard(false)
		if err != nil {
			return result, err
		}
		defer guard.Close()
		if binding, err = workspace.EnsureBinding(root); err != nil {
			return result, err
		}
	}
	if opt.Disable {
		err := inspectLocked(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock) error {
			if err := disableAutoGraph(dir, binding.Space); err != nil {
				return err
			}
			if err := wire.RemoveRecord(dir, indexes.Receipt); err != nil && !os.IsNotExist(err) {
				return err
			}
			if err := clearPending(dir); err != nil {
				return err
			}
			return workspace.RecordPublication(root, binding.Space, "", nil)
		})
		return IndexResult{Status: "disabled"}, err
	}
	old, s, data, pending, err := indexSnapshot(ctx, root, opt)
	if err != nil {
		return result, err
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
	if opt.Status && old.Format != indexes.Format {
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
	if old.Format == s.Format && old.Generation != "" && old.Backend == s.Backend && !opt.Rebuild {
		if err := runtime.Validate(ctx, old); err == nil {
			if old.Snapshot == s.Snapshot && old.Head == s.Head {
				if pending && !opt.Status {
					err = inspect(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock, _ *inventory) error {
						if err := opt.checkRequest(dir); err != nil {
							return err
						}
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
			if old.Phase == "accepted" && s.Phase == "accepted" {
				data.Base = &old
			}
		} else if opt.Status {
			return result, err
		}
	}
	if opt.Status {
		return result, errors.New("unable to verify graph publication")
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
		v, err := inv.view(ctx, dir)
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
		if opt.finalHead != "" {
			if err := checkFinalTarget(dir, opt.finalHead); err != nil {
				return err
			}
		}
		if err := opt.checkRequest(dir); err != nil {
			return err
		}
		raw, err := wire.Marshal(s)
		if err != nil {
			return err
		}
		if err := workspace.Publish(dir, indexes.Receipt, raw, false); err != nil {
			return err
		}
		published = true
		if err := enableAutoGraph(dir); err != nil {
			return err
		}
		return clearPending(dir)
	})
	if err != nil {
		return result, err
	}
	err = workspace.RecordPublication(root, s.Space, old.Generation, func() error {
		scope, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if !opt.Rebuild && old.Format == s.Format && old.Backend == s.Backend && old.Space == s.Space {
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
		v, err := inv.view(ctx, dir)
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

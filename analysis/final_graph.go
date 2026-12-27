package analysis

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/nestai-tools/genesis/internal/platform"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

var errIncompleteAnalysis = errors.New("graph requires completed analysis of the current committed sources, finish genesis process first")

// --disable persists across runs, but a copied workspace never inherits a
// decision made for a different local namespace.
const graphDisabledFile = ".genesis/graph-disabled.gfb"

type graphOptOut struct {
	Space string `json:"workspace_id"`
}

func disableAutoGraph(dir *os.Root, space string) error {
	raw, err := wire.Marshal(graphOptOut{space})
	if err != nil {
		return err
	}
	return workspace.Publish(dir, graphDisabledFile, raw, false)
}
func enableAutoGraph(dir *os.Root) error {
	err := wire.RemoveRecord(dir, graphDisabledFile)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
func autoGraphDisabled(dir *os.Root) (bool, error) {
	raw, err := wire.Read(dir, graphDisabledFile)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var opt graphOptOut
	if err := wire.Decode(raw, &opt); err != nil {
		return false, err
	}
	space, err := indexes.Space(dir.Name())
	return opt.Space == space, err
}

func checkFinalTarget(dir *os.Root, head string) error {
	off, err := autoGraphDisabled(dir)
	if err != nil {
		return err
	}
	if off || head == "" || workspace.ProjectionHead(dir.Name()) != head {
		return errIncompleteAnalysis
	}
	return nil
}

// No Docker calls from plan, intermediate publications or partial runs.
// A host can place its own SQLite validation before the exact same finalizer.
func (r *ProcessResult) finishGraph(ctx context.Context, root string, p WorkPlan, opt ProcessOptions, t *progressTracker) error {
	if opt.NoGraph || p.Until != "" || p.Status != "ready" || p.Skipped > 0 || opt.ReviewSeries {
		return nil
	}
	// Plain offline installations have no service configuration. Explicit
	// --after-analysis (including Grantoza) may still enqueue a first sync.
	env, err := platform.EnvFile()
	if err != nil {
		return err
	}
	if _, err := os.Stat(env); os.IsNotExist(err) {
		return nil
	}
	if p.finalHead == "" {
		r.Graph = &IndexResult{Status: "uncommitted"}
		return nil
	}
	if t != nil {
		t.nextModel = nil
		t.stageWithPlan([]Step{{Action: "project.indexes", Local: true}}, &p.WorkspaceStatus)
	}
	g, err := publishFinalGraph(t.task(ctx, 0), root, p, "")
	if err != nil {
		return err
	}
	r.Graph = &g
	if g.Index != nil {
		r.State.IndexBackend = g.Index.Backend
		r.State.IndexPhase = g.Index.Phase
	}
	return nil
}

func publishFinalGraph(ctx context.Context, root string, p WorkPlan, expected string) (IndexResult, error) {
	var empty IndexResult
	if p.Status != "ready" || p.Skipped > 0 || p.Pending != 0 || p.Until != "" || p.finalHead == "" || len(p.Documents) == 0 {
		return empty, errIncompleteAnalysis
	}
	var signature strings.Builder
	for _, d := range p.Documents {
		if d.Revision < 1 || d.KnowledgeRevision != d.Revision || d.StructureSHA == "" || !d.Markdown || len(d.Changes) > 0 {
			return empty, errIncompleteAnalysis
		}
		fmt.Fprintf(&signature, "%s\t%s\n", d.ID, d.SHA)
	}
	if expected != "" && digest([]byte(signature.String())) != expected {
		return empty, errors.New("Markdown source set changed before graph publication")
	}
	binding, err := workspace.EnsureBinding(root)
	if err != nil {
		return empty, err
	}
	var old indexes.State
	var disabled bool
	if err = inspectLocked(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock) error {
		disabled, err = autoGraphDisabled(dir)
		if err != nil || disabled {
			return err
		}
		old, err = readIndex(dir)
		return err
	}); err != nil {
		return empty, err
	}
	if disabled {
		return IndexResult{Status: "disabled"}, nil
	}
	if indexes.Reachable(ctx, indexes.Backend) {
		// A no-op run should not materialize the complete dataset again.
		if old.Generation != "" && old.Head == p.finalHead && old.Format == indexes.Format && old.Phase == "accepted" {
			rt, err := indexes.Open(ctx, indexes.Backend)
			if err == nil {
				err = rt.Validate(ctx, old)
				rt.Close()
				if err == nil {
					err = inspectLocked(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock) error {
						if err := checkFinalTarget(dir, p.finalHead); err != nil {
							return err
						}
						live, err := readIndex(dir)
						if err != nil {
							return err
						}
						if live.Generation != old.Generation {
							return errIncompleteAnalysis
						}
						return clearPending(dir)
					})
					return IndexResult{Status: "current", Index: &old}, err
				}
			}
		}
		result, err := projectIndexes(ctx, root, IndexOptions{Backend: indexes.Backend, finalHead: p.finalHead}, true)
		if !unavailable(ctx, err) || result.Index != nil {
			return result, err
		}
	}
	// Never queue a new/changed checkout in response to an old failure.
	err = inspectLocked(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock) error {
		if err := checkFinalTarget(dir, p.finalHead); err != nil {
			return err
		}
		space, err := indexes.Space(root)
		if err != nil {
			return err
		}
		if space != binding.Space {
			return errors.New("workspace binding changed before scheduling graph")
		}
		return saveRequest(dir, request{Space: space, Backend: indexes.Backend, Head: p.finalHead})
	})
	return IndexResult{Status: "deferred"}, err
}

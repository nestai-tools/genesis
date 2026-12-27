package analysis

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

// A pending request is local to the registered instance. In particular a
// copied directory may not implicitly overwrite its parent's indexes.
const pendingFile = ".genesis/index-pending.gfb"

type request struct {
	Space   string `json:"workspace_id"`
	Backend string `json:"backend"`
	// Automatic retries are pinned to the completed analysis. A subsequent
	// add/review must not cause services sync to publish an intermediate graph.
	Head string `json:"finished_head,omitempty"`
}

func pendingBackend(dir *os.Root) (string, error) {
	req, err := pendingRequest(dir)
	return req.Backend, err
}

func pendingRequest(dir *os.Root) (request, error) {
	raw, err := wire.Read(dir, pendingFile)
	if os.IsNotExist(err) {
		return request{}, nil
	}
	if err != nil {
		return request{}, err
	}
	var req request
	if err = wire.Decode(raw, &req); err != nil {
		return request{}, err
	}
	space, err := indexes.Space(dir.Name())
	if err != nil || space == "" || req.Space != space {
		return request{}, err
	}
	if req.Backend != indexes.Backend {
		// Retired adapters cannot schedule new publications.
		return request{}, nil
	}
	return req, nil
}
func IndexTarget(root string) (backend string, pending bool, err error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return "", false, err
	}
	defer dir.Close()
	backend, err = pendingBackend(dir)
	if err != nil || backend != "" {
		return backend, backend != "", err
	}
	old, err := readIndex(dir)
	if err != nil || old.Generation == "" {
		return "", false, err
	}
	return old.Backend, false, nil
}

func QueueIndexes(root, backend string) error {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	space, err := indexes.Space(root)
	if err != nil {
		return err
	}
	if space == "" {
		return errors.New("register workspace before scheduling indexes")
	}
	if backend != indexes.Backend {
		return errors.New("unsupported index backend")
	}
	return saveRequest(dir, request{Space: space, Backend: backend})
}
func saveRequest(dir *os.Root, req request) error {
	raw, err := wire.Marshal(req)
	if err != nil {
		return err
	}
	return workspace.Publish(dir, pendingFile, raw, false)
}
func clearPending(dir *os.Root) error {
	err := wire.RemoveRecord(dir, pendingFile)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
func unavailable(ctx context.Context, err error) bool {
	var n net.Error
	return ctx.Err() == nil && (errors.Is(err, indexes.ErrUnavailable) || errors.As(err, &n))
}

// Only automatic refreshes may be deferred. Explicit indexing, graph
// traversal, adaptive audits and published SDK adapters remain strict.
func refreshOptional(ctx context.Context, root string, track bool) (IndexResult, error) {
	backend, pending, err := IndexTarget(root)
	if err != nil || backend == "" {
		return IndexResult{}, err
	}
	if indexes.Reachable(ctx, backend) {
		r, err := syncIndexes(ctx, root, backend, track, pending)
		if !unavailable(ctx, err) && !errors.Is(err, errNoStructure) {
			return r, err
		}
	}
	if ctx.Err() != nil {
		return IndexResult{}, ctx.Err()
	}
	if !pending {
		err = QueueIndexes(root, backend)
	}
	return IndexResult{Status: "deferred"}, err
}

// SyncIndexes consumes a pending request, preserving its final-analysis pin.
func SyncIndexes(ctx context.Context, root, backend string) (IndexResult, error) {
	return syncIndexes(ctx, root, backend, true, true)
}

func syncIndexes(ctx context.Context, root, backend string, track, requirePending bool) (IndexResult, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return IndexResult{}, err
	}
	req, err := pendingRequest(dir)
	dir.Close()
	if err != nil {
		return IndexResult{}, err
	}
	if requirePending && (req.Backend == "" || req.Backend != backend) {
		return IndexResult{}, errRequestChanged
	}
	opts := IndexOptions{Backend: backend, finalHead: req.Head}
	if req.Backend != "" {
		opts.consume = &req
	}
	return projectIndexes(ctx, root, opts, track)
}

var errRequestChanged = errors.New("pending graph request changed, run services sync again")

func (opt IndexOptions) checkRequest(dir *os.Root) error {
	if opt.consume == nil {
		return nil
	}
	live, err := pendingRequest(dir)
	if err != nil {
		return err
	}
	if live != *opt.consume {
		return errRequestChanged
	}
	return nil
}

var errNoStructure = errors.New("prepare the source structure first")

// RefreshIndexes keeps standalone writes in an enrolled workspace in sync.
// Call only after releasing the lock that published the canonical change.
func RefreshIndexes(ctx context.Context, root string) error {
	if _, err := refreshOptional(ctx, root, false); err != nil {
		return fmt.Errorf("change saved, local indexes need refresh with genesis project indexes: %w", err)
	}
	return nil
}

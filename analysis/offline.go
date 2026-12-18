package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

// A pending request is local to the registered instance. In particular a
// copied directory may not implicitly overwrite its parent's indexes.
const pendingFile = ".genesis/index-pending.json"

type request struct {
	Space   string `json:"workspace_id"`
	Backend string `json:"backend"`
}

func pendingBackend(dir *os.Root) (string, error) {
	raw, err := dir.ReadFile(pendingFile)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var req request
	if err = json.Unmarshal(raw, &req); err != nil {
		return "", err
	}
	space, err := indexes.Space(dir.Name())
	if err != nil || space == "" || req.Space != space {
		return "", err
	}
	if req.Backend != "both" && req.Backend != "neo4j" && req.Backend != "pgvector" {
		return "", errors.New("invalid backend in index-pending.json")
	}
	return req.Backend, nil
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
	if backend != "both" && backend != "neo4j" && backend != "pgvector" {
		return errors.New("unsupported index backend")
	}
	raw, err := json.Marshal(request{space, backend})
	if err != nil {
		return err
	}
	return workspace.Publish(dir, pendingFile, append(raw, '\n'), false)
}
func clearPending(dir *os.Root) error {
	err := dir.Remove(pendingFile)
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
		r, err := projectIndexes(ctx, root, IndexOptions{Backend: backend}, track)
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

var errNoStructure = errors.New("prepare the source structure first")

// RefreshIndexes keeps standalone writes in an enrolled workspace in sync.
// Call only after releasing the lock that published the canonical change.
func RefreshIndexes(ctx context.Context, root string) error {
	if _, err := refreshOptional(ctx, root, false); err != nil {
		return fmt.Errorf("change saved, local indexes need refresh with genesis project indexes: %w", err)
	}
	return nil
}

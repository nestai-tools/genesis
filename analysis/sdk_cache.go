package analysis

import (
	"os"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
	"github.com/nestai-tools/genesis/projection/indexes"
)

// Keep one local input per scoped recipe. Only clean, pinned Git trees
// qualify. Never restore the commit, workspace identity or an adapter receipt.
type selectorCache struct{ path, key string }
type selectorRecord struct {
	Key      string
	Snapshot string
	Values   wire.Blobs
	Nodes    []indexes.Node
	Edges    []indexes.Edge
	Checksum string `json:",omitempty"`
}

func selectorCacheFor(target, trees string, filters map[string][]projection.Filter, scope *projection.GraphScope, external bool) selectorCache {
	key, _ := wire.Marshal([]any{"scoped-selectors/v2", indexes.Format, trees, filters, scope, external})
	return selectorCache{".genesis/projection-" + indexes.Hash(target) + ".gfb", projection.Hash(key)}
}

func (c selectorCache) read(dir *os.Root, commit string, external bool) (projection.Snapshot, *indexes.Dataset, bool) {
	var r selectorRecord
	raw, err := wire.Read(dir, c.path)
	if err != nil || wire.Decode(raw, &r) != nil || r.Key != c.key || r.Snapshot == "" {
		return projection.Snapshot{}, nil, false
	}
	sum := r.Checksum
	r.Checksum = ""
	payload, err := wire.Marshal(r)
	if err != nil || projection.Hash(payload) != sum {
		return projection.Snapshot{}, nil, false
	}
	var data *indexes.Dataset
	if external {
		data = &indexes.Dataset{Nodes: r.Nodes, Edges: r.Edges}
	}
	return projection.Snapshot{Commit: commit, ID: r.Snapshot, Values: r.Values.Strings()}, data, true
}

func (c selectorCache) write(dir *os.Root, s projection.Snapshot, data *indexes.Dataset) {
	if c.path == "" {
		return
	}
	r := selectorRecord{Key: c.key, Snapshot: s.ID, Values: wire.FileBytes(s.Values)}
	if data != nil {
		r.Nodes, r.Edges = data.Nodes, data.Edges
	}
	payload, err := wire.Marshal(r)
	if err != nil {
		return
	}
	r.Checksum = projection.Hash(payload)
	raw, err := wire.Marshal(r)
	if err == nil {
		_ = workspace.Publish(dir, c.path, raw, false)
	}
}

package instance

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

type IndexStatus = indexes.InstanceIndex

func (e Engine) syncGraph(ctx context.Context, s *State, extra Graph) (*IndexStatus, error) {
	db, err := indexes.Open(ctx, "neo4j")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	binding, err := workspace.EnsureBinding(e.Root)
	if err != nil {
		return nil, err
	}
	if binding.InstanceID == "" || binding.WorkspaceID != s.Workspace {
		return nil, errors.New("invalid local instance binding")
	}
	// Copies can share a public graph while their private revisions diverge.
	namespace := legacyHash([]string{binding.InstanceID, s.Workspace, s.Projection, s.ID})
	store := e.Store
	if local, ok := store.(Local); ok {
		store, err = local.store(ctx, s.ID, false)
		if err != nil {
			return nil, err
		}
	}
	if store, ok := store.(interface{ instanceDirectory() string }); ok {
		path, err := filepath.Abs(store.instanceDirectory())
		if err != nil {
			return nil, err
		}
		namespace = legacyHash([]string{namespace, path})
	}
	extension, _ := graphView(Graph{}, extra, "extension")
	items := []indexes.InstanceItem{}
	for _, id := range extension.BaseRefs {
		items = append(items, indexes.InstanceItem{ID: id, Kind: "base"})
	}
	for _, n := range extension.Nodes {
		raw, err := wire.Marshal(n)
		if err != nil {
			return nil, err
		}
		items = append(items, indexes.InstanceItem{ID: n.ID, Kind: "node", Type: n.Type, Label: n.Label, Data: raw})
	}
	for _, a := range extension.Annotations {
		raw, err := wire.Marshal(a)
		if err != nil {
			return nil, err
		}
		items = append(items, indexes.InstanceItem{ID: a.ID, Kind: "annotation", Label: a.Key, Data: raw},
			indexes.InstanceItem{ID: "annotation/" + a.ID, Kind: "annotates", From: a.ID, To: a.Target})
	}
	for _, edge := range extension.Edges {
		raw, err := wire.Marshal(edge)
		if err != nil {
			return nil, err
		}
		items = append(items, indexes.InstanceItem{ID: edge.ID, Kind: "relation", From: edge.From, To: edge.To, Label: edge.Predicate, Data: raw})
	}
	return db.SyncInstance(ctx, namespace, s.Generation, s.Revision, items)
}

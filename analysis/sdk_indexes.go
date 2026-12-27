package analysis

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
	"github.com/nestai-tools/genesis/projection/indexes"
)

// An SDK release owns a private graph independent of the navigation receipt.
func releaseIndex(state indexes.State, d *indexes.Dataset) (projection.Materializer, func()) {
	const id = indexes.Backend
	var db *indexes.Runtime
	var owned indexes.State
	connect := func(ctx context.Context) error {
		if db != nil {
			return nil
		}
		var err error
		db, err = indexes.Open(ctx, id)
		return err
	}
	closeDB := func() {
		if db != nil {
			db.Close()
		}
	}
	drop := func(ctx context.Context, _ []byte) error {
		if db == nil || owned.Generation == "" {
			return nil
		}
		return db.Drop(ctx, owned)
	}
	return projection.Materializer{
		ID: id, Version: indexes.Format, Key: state.Space + "/" + state.Pool + "/" + state.Snapshot, Inputs: []string{},
		Refresh: func(raw []byte) ([]byte, error) {
			var old indexes.State
			if err := wire.Decode(raw, &old); err != nil {
				return nil, err
			}
			old.Accepted, old.Head, old.Phase = state.Accepted, state.Head, state.Phase
			return wire.Marshal(old)
		},
		Stats: func(raw []byte, m *projection.Metrics) {
			var s indexes.State
			if wire.Decode(raw, &s) == nil {
				m.Nodes, m.Edges = s.Nodes, s.Edges
				m.ReusedNodes, m.ReusedEdges = s.ReusedNodes, s.ReusedEdges
			}
		},
		Prepare: func(ctx context.Context, _ projection.Files) ([]byte, error) {
			if err := connect(ctx); err != nil {
				return nil, err
			}
			owned = state
			owned.Backend = id
			if err := db.Build(ctx, &owned, d); err != nil {
				clean, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				return nil, errors.Join(err, drop(clean, nil))
			}
			return wire.Marshal(owned)
		},
		Validate: func(ctx context.Context, meta []byte) error {
			s, err := releaseState(meta, id, state.Space, state.Accepted)
			if err != nil {
				return err
			}
			if s.Pool != state.Pool || s.Snapshot != state.Snapshot || s.Head != state.Head || s.Nodes != len(d.Nodes) || s.Edges != len(d.Edges) {
				return errors.New("index inputs changed")
			}
			if err := connect(ctx); err != nil {
				return err
			}
			return db.Validate(ctx, s)
		},
		Discard: drop,
	}, closeDB
}

func releaseState(raw []byte, backend, space, accepted string) (indexes.State, error) {
	var s indexes.State
	if wire.Decode(raw, &s) != nil || s.Space == "" || s.Space != space || s.Backend != backend || s.Accepted != accepted || !s.Readable() || uuid.Validate(s.Generation) != nil {
		return indexes.State{}, fmt.Errorf("invalid %s release receipt", backend)
	}
	return s, nil
}

type ProjectionRead struct {
	Generation string                   `json:"generation"`
	Commit     string                   `json:"published_commit"`
	Path       string                   `json:"path,omitempty"`
	Content    string                   `json:"content,omitempty"`
	Data       wire.Payload             `json:"data,omitempty"`
	Origin     *projection.Step         `json:"origin,omitempty"`
	Hits       map[string][]indexes.Hit `json:"hits,omitempty"`
}

// ReadProjection always reads the requested published version, even if HEAD
// has moved. Hits are addresses at published_commit, never hydrated from HEAD.
func ReadProjection(ctx context.Context, root, target, path, query string, limit int) (ProjectionRead, error) {
	var empty ProjectionRead
	if (path == "") == (query == "") {
		return empty, errors.New("choose one output path or --query")
	}
	if query != "" {
		guard, err := workspace.ProjectionGuard(false)
		if err != nil {
			return empty, err
		}
		defer guard.Close()
	}
	p, err := projection.OpenRelease(root, target)
	if err != nil {
		return empty, err
	}
	out := ProjectionRead{Generation: p.Generation, Commit: p.Commit}
	if path != "" {
		step, err := p.Explain(path)
		if err != nil {
			return empty, err
		}
		out.Origin = &step
		out.Path = path
		if strings.HasSuffix(path, wire.Extension) {
			out.Data = []byte(p.Files[path])
		} else {
			out.Content = p.Files[path]
		}
		return out, nil
	}
	if limit == 0 {
		limit = 12
	}
	space, err := indexes.Space(root)
	if err != nil {
		return empty, err
	}
	const id = indexes.Backend
	a, ok := p.Adapters[id]
	if !ok {
		return empty, errors.New("release has no graph; build with --backend neo4j")
	}
	s, err := releaseState(a.Data, id, space, p.Snapshot)
	if err != nil {
		return empty, err
	}
	db, err := indexes.Open(ctx, id)
	if err != nil {
		return empty, err
	}
	defer db.Close()
	if err := db.Validate(ctx, s); err != nil {
		return empty, err
	}
	hits, err := db.Search(ctx, s, query, limit, false)
	if err != nil {
		return empty, err
	}
	out.Hits = map[string][]indexes.Hit{id: hits}
	return out, nil
}

// Readers pin the old generation under the shared guard. Only retire it if
// no reader, build, navigation receipt or checkout can still be using it.
// Failure to reclaim a slot is harmless; normal GC can collect it later.
func recycleRelease(ctx context.Context, root string, previous indexes.State) {
	guard, err := workspace.ProjectionGuard(true)
	if err != nil {
		return
	}
	defer guard.Close()
	_ = workspace.RecordPublication(root, previous.Space, previous.Generation, func() error {
		db, err := indexes.Open(ctx, "neo4j")
		if err != nil {
			return err
		}
		defer db.Close()
		return db.Recycle(ctx, previous)
	})
}

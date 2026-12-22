package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
	"github.com/nestai-tools/genesis/projection/indexes"
)

// Release generations do not overwrite the live navigation receipt. Each
// backend owns a private generation, allowing the other to resume separately.
func releaseIndex(id string, state indexes.State, d *indexes.Dataset) (projection.Materializer, func()) {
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
	drop := func(ctx context.Context, _ json.RawMessage) error {
		if db == nil || owned.Generation == "" {
			return nil
		}
		return db.Drop(ctx, owned)
	}
	return projection.Materializer{
		ID: id, Version: indexes.Format, Key: state.Space + "/" + state.Pool + "/" + state.Snapshot, Inputs: []string{},
		Refresh: func(raw json.RawMessage) (json.RawMessage, error) {
			var old indexes.State
			if err := json.Unmarshal(raw, &old); err != nil {
				return nil, err
			}
			old.Accepted, old.Head, old.Phase = state.Accepted, state.Head, state.Phase
			if id == "pgvector" {
				old.Nodes, old.Edges = len(d.Nodes), len(d.Edges)
			}
			return json.Marshal(old)
		},
		Stats: func(raw json.RawMessage, m *projection.Metrics) {
			var s indexes.State
			if json.Unmarshal(raw, &s) == nil && id == "neo4j" {
				m.Nodes, m.Edges = s.Nodes, s.Edges
				m.ReusedNodes, m.ReusedEdges = s.ReusedNodes, s.ReusedEdges
			}
		},
		Prepare: func(ctx context.Context, _ projection.Files) (json.RawMessage, error) {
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
			return json.Marshal(owned)
		},
		Validate: func(ctx context.Context, meta json.RawMessage) error {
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

func releaseState(raw json.RawMessage, backend, space, accepted string) (indexes.State, error) {
	var s indexes.State
	if json.Unmarshal(raw, &s) != nil || s.Space == "" || s.Space != space || s.Backend != backend || s.Accepted != accepted || s.Format != indexes.Format || s.Model != indexes.Model || uuid.Validate(s.Generation) != nil {
		return indexes.State{}, fmt.Errorf("invalid %s release receipt", backend)
	}
	return s, nil
}

type ProjectionRead struct {
	Generation string                   `json:"generation"`
	Commit     string                   `json:"published_commit"`
	Path       string                   `json:"path,omitempty"`
	Content    string                   `json:"content,omitempty"`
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
		out.Content = p.Files[path]
		return out, nil
	}
	if limit == 0 {
		limit = 12
	}
	space, err := indexes.Space(root)
	if err != nil {
		return empty, err
	}
	out.Hits = map[string][]indexes.Hit{}
	for _, id := range []string{"neo4j", "pgvector"} {
		a, ok := p.Adapters[id]
		if !ok {
			continue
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
		out.Hits[id] = hits
	}
	if len(out.Hits) == 0 {
		return empty, errors.New("release has no search adapters; build with --backend neo4j, pgvector or both")
	}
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

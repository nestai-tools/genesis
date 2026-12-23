// Package indexes materializes disposable, workspace-scoped search generations.
// A generation is not visible to Genesis until both projections validate and
// the workspace publishes its receipt. No model or database owns the source.
package indexes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nestai-tools/genesis/internal/platform"
	"github.com/nestai-tools/genesis/internal/workspace"
)

const Model = "qwen3-embedding-0.6b-c25a394-u8-single-v2"
const Dimensions = 1024
const Receipt = ".genesis/indexes.json"

type Node struct {
	ID, Kind, Doc, Label, Text, Path string
	Block, Revision, Tokens          int
	Names                            []string
	Type                             string
	Draft                            bool
}

// Entry is the only subset sent to the embedding model.
func (n Node) Entry() bool {
	return n.Kind == "section" || n.Kind == "artifact" ||
		(n.Kind == "assertion" || n.Kind == "block") && n.Text != ""
}

type Edge struct{ From, To, Kind, Predicate, Evidence string }
type Dataset struct {
	// Validation builds require an existing installation and must not run DDL.
	validation bool
	Rebuild    bool
	Checkpoint func(context.Context) error
	// Progress reports finished and total batches of uncached embeddings.
	Progress func(done, total int)
	// GraphProgress counts only nodes and edges committed by Neo4j.
	GraphProgress func(nodes, edges int)
	Validating    func()
	Nodes         []Node
	Edges         []Edge
}

func (d *Dataset) checkpoint(ctx context.Context) error {
	if d.Checkpoint != nil {
		return d.Checkpoint(ctx)
	}
	return ctx.Err()
}

const Format = "genesis-navigation-v5"

// Readable also permits existing card/section generations until republished.
// Only v5 can satisfy a request to build or refresh an index.
func (s State) Readable() bool {
	return (s.Format == Format || s.Format == "genesis-navigation-v4") && s.Model == Model
}

type State struct {
	Pool        string    `json:"slot_pool,omitempty"`
	Format      string    `json:"format,omitempty"`
	Head        string    `json:"git_trees_sha256,omitempty"`
	Entries     int       `json:"search_entries"`
	Space       string    `json:"workspace_id"`
	Snapshot    string    `json:"snapshot_sha256"`
	Generation  string    `json:"generation"`
	Accepted    string    `json:"accepted_sha256"`
	Backend     string    `json:"backend"`
	Model       string    `json:"model"`
	Phase       string    `json:"phase"`
	Nodes       int       `json:"nodes"`
	ReusedNodes int       `json:"reused_nodes,omitempty"`
	ReusedEdges int       `json:"reused_edges,omitempty"`
	Edges       int       `json:"edges"`
	Embedded    int       `json:"embedded"`
	Reused      int       `json:"reused"`
	Built       time.Time `json:"built_at"`
}

func Hash(s string) string { b := sha256.Sum256([]byte(s)); return hex.EncodeToString(b[:]) }
func Space(root string) (string, error) {
	binding, err := workspace.IndexBinding(root)
	return binding.Space, err
}

type Adapter interface {
	Build(context.Context, *State, *Dataset) error
	Validate(context.Context, State) error
	Drop(context.Context, State) error
	Close()
}
type Runtime struct {
	graph    *Graph
	vectors  *Semantic
	adapters []Adapter
}

func Open(ctx context.Context, backend string) (*Runtime, error) {
	if backend != "both" && backend != "pgvector" && backend != "neo4j" {
		return nil, errors.New("backend must be both, pgvector or neo4j")
	}
	f, err := platform.EnvFile()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(f)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	cfg := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok {
			cfg[k] = v
		}
	}
	r := &Runtime{}
	if backend != "neo4j" {
		v, err := openSemantic(ctx, cfg["GENESIS_PG_PASSWORD"], cfg["GENESIS_EMBED_TOKEN"])
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		r.vectors = v
		r.adapters = append(r.adapters, v)
	}
	if backend != "pgvector" {
		g, err := openGraph(ctx, cfg["GENESIS_NEO_PASSWORD"])
		if err != nil {
			r.Close()
			return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		r.graph = g
		r.adapters = append(r.adapters, g)
	}
	return r, nil
}
func (r *Runtime) Close() {
	for _, a := range r.adapters {
		a.Close()
	}
}
func (r *Runtime) Build(ctx context.Context, s *State, data *Dataset) error {
	s.Generation = uuid.NewString()
	s.Nodes, s.Edges = len(data.Nodes), len(data.Edges)
	ids := make(map[string]bool, len(data.Nodes))
	for _, n := range data.Nodes {
		if n.ID == "" || ids[n.ID] {
			return fmt.Errorf("duplicate index node %s", n.ID)
		}
		ids[n.ID] = true
		if n.Entry() {
			s.Entries++
		}
	}
	for _, e := range data.Edges {
		if !ids[e.From] || !ids[e.To] {
			return fmt.Errorf("unresolved index edge %s -> %s", e.From, e.To)
		}
	}
	for _, a := range r.adapters {
		if err := a.Build(ctx, s, data); err != nil {
			return err
		}
	}
	if data.Validating != nil {
		data.Validating()
	}
	if err := r.Validate(ctx, *s); err != nil {
		return err
	}
	s.Built = time.Now().UTC()
	return nil
}
func (r *Runtime) Validate(ctx context.Context, s State) error {
	for _, a := range r.adapters {
		if err := a.Validate(ctx, s); err != nil {
			return err
		}
	}
	return nil
}
func (r *Runtime) Drop(ctx context.Context, s State) error {
	if s.Generation == "" {
		return nil
	}
	var err error
	for _, a := range r.adapters {
		err = errors.Join(err, a.Drop(ctx, s))
	}
	return err
}

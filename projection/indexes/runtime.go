// Package indexes materializes disposable, workspace-scoped graph generations.
// The workspace publishes its receipt only after Neo4j validates the graph.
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

const Backend = "neo4j"
const Receipt = ".genesis/indexes.gfb"

type Node struct {
	ID, Kind, Doc, Label, Text, Path string
	Block, Revision, Tokens          int
	Names                            []string
	Type                             string
	Draft                            bool
}

// Entry selects cards, sections and evidence-backed text for local lookup.
func (n Node) Entry() bool {
	return n.Kind == "section" || n.Kind == "artifact" ||
		(n.Kind == "assertion" || n.Kind == "block") && n.Text != ""
}

type Edge struct{ From, To, Kind, Predicate, Evidence string }
type Dataset struct {
	// Validation builds require an existing installation and must not run DDL.
	validation bool
	Rebuild    bool
	// A validated generation in the same workspace can seed the second
	// physical slot before a retired slot exists. Its contents stay immutable.
	Base       *State
	Checkpoint func(context.Context) error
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

// Readable permits older graph receipts for lookup until the next publication.
func (s State) Readable() bool {
	return s.Backend == Backend && (s.Format == Format || s.Format == "genesis-navigation-v4")
}

type State struct {
	Pool        string    `json:"slot_pool,omitempty"`
	Format      string    `json:"format,omitempty"`
	Head        string    `json:"git_trees_sha256,omitempty"`
	Space       string    `json:"workspace_id"`
	Snapshot    string    `json:"snapshot_sha256"`
	Generation  string    `json:"generation"`
	Accepted    string    `json:"accepted_sha256"`
	Backend     string    `json:"backend"`
	Phase       string    `json:"phase"`
	Nodes       int       `json:"nodes"`
	ReusedNodes int       `json:"reused_nodes,omitempty"`
	ReusedEdges int       `json:"reused_edges,omitempty"`
	Edges       int       `json:"edges"`
	Built       time.Time `json:"built_at"`
}

func Hash(s string) string { b := sha256.Sum256([]byte(s)); return hex.EncodeToString(b[:]) }
func Space(root string) (string, error) {
	binding, err := workspace.IndexBinding(root)
	return binding.Space, err
}

type Runtime struct{ graph *Graph }

func Open(ctx context.Context, backend string) (*Runtime, error) {
	if backend != Backend {
		return nil, errors.New("backend must be neo4j")
	}
	f, err := platform.EnvFile()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(f)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	var password string
	for _, line := range strings.Split(string(raw), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && k == "GENESIS_NEO_PASSWORD" {
			password = v
		}
	}
	g, err := openGraph(ctx, password)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return &Runtime{graph: g}, nil
}

func (r *Runtime) Close() { r.graph.Close() }

func (r *Runtime) Build(ctx context.Context, s *State, data *Dataset) error {
	s.Generation = uuid.NewString()
	s.Nodes, s.Edges = len(data.Nodes), len(data.Edges)
	ids := make(map[string]bool, len(data.Nodes))
	for _, n := range data.Nodes {
		if n.ID == "" || ids[n.ID] {
			return fmt.Errorf("duplicate index node %s", n.ID)
		}
		ids[n.ID] = true

	}
	for _, e := range data.Edges {
		if !ids[e.From] || !ids[e.To] {
			return fmt.Errorf("unresolved index edge %s -> %s", e.From, e.To)
		}
	}
	if err := r.graph.Build(ctx, s, data); err != nil {
		return err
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
	return r.graph.Validate(ctx, s)
}
func (r *Runtime) Drop(ctx context.Context, s State) error {
	if s.Generation == "" {
		return nil
	}
	if s.Space == "" {
		return errors.New("empty graph namespace")
	}
	return r.graph.Drop(ctx, s)
}

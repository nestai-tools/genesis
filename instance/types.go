// Package instance manages private, mutable uses of immutable Genesis projections.
// A host can supply its own transactional Store instead of keeping a second copy.
package instance

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/projection"
)

var ErrConflict = errors.New("instance revision conflict")
var ErrNotFound = errors.New("instance not found")

// Store is scoped to one workspace and access boundary. Load returns a detached
// snapshot. CompareAndSwap must atomically write state AND events, returning
// ErrConflict for a stale revision. Revision zero means create only.
type Store interface {
	Load(context.Context, string) (*State, error)
	List(context.Context) ([]string, error)
	CompareAndSwap(context.Context, int, *State) error
}

type Definition struct {
	GraphOnly  bool             `json:"graph_only,omitempty"`
	Schema     string           `json:"schema"`
	Fields     map[string]Field `json:"fields"`
	Rules      []Rule           `json:"rules,omitempty"`
	Extraction string           `json:"extraction,omitempty"`
}

type Field struct {
	Label     string       `json:"label"`
	Type      string       `json:"type"`
	Group     string       `json:"group,omitempty"`
	Required  bool         `json:"required,omitempty"`
	MinLength int          `json:"min_length,omitempty"`
	MaxLength int          `json:"max_length,omitempty"`
	Min       *json.Number `json:"min,omitempty"`
	Max       *json.Number `json:"max,omitempty"`
	Enum      []string     `json:"enum,omitempty"`
	DependsOn []string     `json:"depends_on,omitempty"`
	Sources   []string     `json:"sources,omitempty"`
	Private   bool         `json:"private,omitempty"`
}

type Rule struct {
	Kind   string          `json:"kind"`
	Target string          `json:"target"`
	Inputs []string        `json:"inputs"`
	Equals json.RawMessage `json:"equals,omitempty"`
}

type Value struct {
	Data     json.RawMessage `json:"value"`
	Revision int             `json:"revision"`
	SHA      string          `json:"sha256"`
}

type Event struct {
	Additions        []GraphChange              `json:"additions,omitempty"`
	GenerationReview []Finding                  `json:"generation_review,omitempty"`
	Graph            *GraphChange               `json:"graph,omitempty"`
	Revision         int                        `json:"revision"`
	At               time.Time                  `json:"at"`
	Kind             string                     `json:"kind"`
	Actor            string                     `json:"actor"`
	Note             string                     `json:"note,omitempty"`
	Changes          map[string]json.RawMessage `json:"changes,omitempty"`
	Impact           []string                   `json:"impact,omitempty"`
	Generation       string                     `json:"generation,omitempty"`
	DefinitionSHA    string                     `json:"definition_sha256,omitempty"`
	Superseded       map[string]Extraction      `json:"superseded,omitempty"`
}

type Fact struct {
	Subject   string   `json:"subject"`
	Predicate string   `json:"predicate"`
	Value     string   `json:"value"`
	Quote     string   `json:"quote"`
	Related   []string `json:"related"`
}

type Extraction struct {
	Revision int    `json:"revision"`
	SHA      string `json:"sha256"`
	Status   string `json:"status"`
	Facts    []Fact `json:"facts"`
}

type Finding struct {
	Status string   `json:"status"`
	Reason string   `json:"reason"`
	Paths  []string `json:"paths"`
}

type Review struct {
	Revision       int            `json:"revision"`
	Status         string         `json:"status"`
	Inputs         map[string]int `json:"inputs"`
	Findings       []Finding      `json:"findings"`
	Mode           string         `json:"mode"`
	IncludeHistory bool           `json:"include_history,omitempty"`
	Exclude        []string       `json:"exclude,omitempty"`
	Intent         string         `json:"intent,omitempty"`
}

type Info struct {
	ProjectCommit   string `json:"project_commit,omitempty"`
	WorkspaceCommit string `json:"workspace_commit,omitempty"`
	ID              string `json:"id"`
	Workspace       string `json:"workspace_id"`
	Projection      string `json:"projection"`
	Version         string `json:"version"`
	Generation      string `json:"generation"`
	Revision        int    `json:"revision"`
	DefinitionSHA   string `json:"definition_sha256"`
}

type State struct {
	Extension *Graph `json:"extension,omitempty"`
	Info
	Release    projection.Release    `json:"release"`
	Definition Definition            `json:"definition"`
	Values     map[string]Value      `json:"values"`
	History    []Event               `json:"history"`
	Derived    map[string]Extraction `json:"derived"`
	Reviews    map[string]Review     `json:"reviews"`
	Pending    map[string]int        `json:"pending"`
}

type Options struct {
	Targets        []string                   `json:"targets,omitempty"`
	GenerationPlan *GenerationPlan            `json:"generation_plan,omitempty"`
	View           string                     `json:"view,omitempty"`
	Format         string                     `json:"format,omitempty"`
	Node           *Node                      `json:"node,omitempty"`
	Edge           *Edge                      `json:"edge,omitempty"`
	Annotation     *Annotation                `json:"annotation,omitempty"`
	ElementID      string                     `json:"element_id,omitempty"`
	Neo4j          bool                       `json:"neo4j,omitempty"`
	Definition     *Definition                `json:"definition,omitempty"`
	Values         map[string]json.RawMessage `json:"values,omitempty"`
	Actor          string                     `json:"actor,omitempty"`
	Event          string                     `json:"event,omitempty"`
	Note           string                     `json:"note,omitempty"`
	Complete       bool                       `json:"complete,omitempty"`
	Mode           string                     `json:"mode,omitempty"`
	Intent         string                     `json:"intent,omitempty"`
	Exclude        []string                   `json:"exclude,omitempty"`
	IncludeHistory bool                       `json:"include_history,omitempty"`
	Semantic       bool                       `json:"semantic,omitempty"`
	PendingOnly    bool                       `json:"pending_only,omitempty"`
	Migration      string                     `json:"migration,omitempty"`
}

type Request struct {
	Options
	ID, Name, Path, Query, TargetType string
	Revision, Budget, Offset, Limit   int
	Apply                             bool
	Ticket                            string
	Answer                            json.RawMessage
	Language                          string
}

type Engine struct {
	// ProjectDir optionally locates a standalone projection outside Root.
	ProjectDir string
	Root       string
	Store      Store
	Generate   analysis.Generate
}

type Result struct {
	PublicationStatus string          `json:"publication_status,omitempty"`
	GraphContext      *GraphContext   `json:"graph_context,omitempty"`
	Claims            []GraphClaim    `json:"claims,omitempty"`
	GenerationPlan    *GenerationPlan `json:"generation_plan,omitempty"`
	Reports           []ImpactReport  `json:"reports,omitempty"`
	Graph             *Graph          `json:"graph,omitempty"`
	ElementID         string          `json:"element_id,omitempty"`
	HTML              string          `json:"html,omitempty"`
	Index             *IndexStatus    `json:"graph_index,omitempty"`
	Info
	Status     string                `json:"status"`
	Instances  []string              `json:"instances,omitempty"`
	Values     map[string]Value      `json:"values,omitempty"`
	Definition *Definition           `json:"definition,omitempty"`
	Events     []Event               `json:"events,omitempty"`
	Total      int                   `json:"total,omitempty"`
	Impact     []string              `json:"impact,omitempty"`
	Pending    map[string]int        `json:"pending,omitempty"`
	Findings   []Finding             `json:"findings,omitempty"`
	Derived    map[string]Extraction `json:"derived,omitempty"`
	Reviews    map[string]Review     `json:"reviews,omitempty"`
	Context    *Packet               `json:"context,omitempty"`
	Task       *analysis.Task        `json:"task,omitempty"`
	Migration  *Migration            `json:"migration,omitempty"`
}

type Migration struct {
	To      Info     `json:"to"`
	Token   string   `json:"token"`
	Added   []string `json:"added,omitempty"`
	Removed []string `json:"removed,omitempty"`
	Changed []string `json:"changed,omitempty"`
	Blocked []string `json:"blocked,omitempty"`
}

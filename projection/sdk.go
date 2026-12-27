package projection

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/nestai-tools/genesis/internal/wire"
)

// Descriptor is the serializable part of a trusted Go definition. Version
// must change when a transformation or its validation rules change.
type Descriptor struct {
	ID      string   `json:"id"`
	Version string   `json:"version"`
	Inputs  []string `json:"inputs,omitempty"`
	Depends []string `json:"depends_on,omitempty"`
	Outputs []string `json:"outputs"`
	Config  string   `json:"config,omitempty"`
	Model   string   `json:"model,omitempty"`
}

// Files contains immutable Markdown, GNS1 tables or requested text exports. Strings are immutable. Each consumer
// receives its own maps and sees only its declared inputs and dependencies.
type Files map[string]string
type Generate func(ctx context.Context, model, prompt string, schema json.RawMessage) (json.RawMessage, error)

type Input struct {
	Values       map[string]string
	Dependencies map[string]Files
	Generate     func(context.Context, string, json.RawMessage) (json.RawMessage, error)
}

type Definition struct {
	Descriptor
	// Filters narrow selected rows before hashing and passing them to Go code.
	Filters map[string]Filter
	// ShareKey opts pure definitions into workspace-local content reuse.
	// Change it when implementation details outside Descriptor change.
	ShareKey string
	// Graph limits the optional search backend, independently of file layout.
	Graph  *GraphScope
	recipe *Recipe
	Build  func(context.Context, Input) (Files, error)
	// ApplyDelta can return ErrRebuild when the previous state is incompatible.
	ApplyDelta func(context.Context, Input, Previous) (Files, error)
	Validate   func(context.Context, Input, Files) error
}

var ErrRebuild = errors.New("projection requires a full rebuild")

type Previous struct {
	Step  Step
	Files Files
}

// Materializer prepares a private generation. Only the runtime can make
// its receipt current. Prepare owns cleanup on error. Discard must only
// remove a newly prepared, invalid generation owned by this invocation.
type Materializer struct {
	// Refresh updates publication metadata for identical content. The
	// refreshed receipt is validated before it can become current.
	Refresh func([]byte) ([]byte, error)
	ID      string
	Version string
	Key     string
	// Inputs lists the only files consumed by Prepare. An explicit empty list
	// means Key describes all external data. Nil retains legacy invalidation.
	Inputs   []string
	Stats    func([]byte, *Metrics)
	Prepare  func(context.Context, Files) ([]byte, error)
	Validate func(context.Context, []byte) error
	Discard  func(context.Context, []byte) error
}

type Runtime struct {
	// Standalone publications bind to the source workspace and projection revision.
	WorkspaceID, ProjectCommit string
	Root                       string
	Definitions                []Definition
	Materializers              []Materializer
	Generate                   Generate
	// Observe is called serially after each completed stage.
	Observe func(name, action string, metrics Metrics, done, total int)
	// Guard rechecks the input revision and holds a short lease over the
	// final pointer swap. Never held while calling an AI or database.
	Guard func() (io.Closer, error)
}

type Snapshot struct {
	Commit string
	ID     string
	Values map[string]string
}

type Options struct {
	Target  string
	Workers int
	Rebuild bool
	Plan    bool
	// If supplied, reject a concurrent switch between planning and execution.
	ExpectedGeneration *string
}

// SourceTable lets readers interpret a published table even when the
// projection omitted its fixed type column. Only published data is exposed.
type SourceTable struct {
	Source string `json:"source"`
	Type   string `json:"type,omitempty"`
}

type Step struct {
	Scope      *GraphScope            `json:"graph_scope,omitempty"`
	Tables     map[string]SourceTable `json:"tables,omitempty"`
	Definition Descriptor             `json:"definition"`
	Inputs     map[string]string      `json:"input_sha256"`
	Upstream   map[string]string      `json:"upstream_sha256"`
	Outputs    map[string]string      `json:"output_sha256"`
}
type Receipt struct {
	Key  string       `json:"key"`
	Data wire.Payload `json:"data"`
}
type Release struct {
	WorkspaceID   string             `json:"workspace_id,omitempty"`
	ProjectCommit string             `json:"project_commit,omitempty"`
	Schema        string             `json:"schema"`
	Target        string             `json:"target"`
	Generation    string             `json:"generation"`
	Commit        string             `json:"published_commit"`
	Snapshot      string             `json:"snapshot_sha256"`
	Steps         map[string]Step    `json:"steps"`
	Adapters      map[string]Receipt `json:"adapters"`
	Checksum      string             `json:"manifest_sha256,omitempty"`
}

type Metrics struct {
	ElapsedMS        float64 `json:"elapsed_ms"`
	Bytes            int     `json:"output_bytes,omitempty"`
	Rows             int     `json:"rows,omitempty"`
	MarkdownRendered int     `json:"markdown_rendered,omitempty"`
	MarkdownReused   int     `json:"markdown_reused,omitempty"`
	Calls            int64   `json:"ai_calls,omitempty"`
	PromptBytes      int64   `json:"prompt_bytes,omitempty"`
	ResponseBytes    int64   `json:"response_bytes,omitempty"`
	Nodes            int     `json:"nodes,omitempty"`
	Edges            int     `json:"edges,omitempty"`
	ReusedNodes      int     `json:"reused_nodes,omitempty"`
	ReusedEdges      int     `json:"reused_edges,omitempty"`
}

type Report struct {
	InputReused bool               `json:"input_reused,omitempty"`
	InputMS     float64            `json:"input_ms,omitempty"`
	Metrics     map[string]Metrics `json:"metrics,omitempty"`
	SharedFiles int                `json:"shared_files,omitempty"`
	ElapsedMS   float64            `json:"elapsed_ms,omitempty"`

	Status    string            `json:"status"`
	Head      string            `json:"head"`
	Target    string            `json:"target"`
	Order     []string          `json:"order,omitempty"`
	Actions   map[string]string `json:"actions,omitempty"`
	Directory string            `json:"directory,omitempty"`
	Published *Release          `json:"published,omitempty"`
}

var validID = regexp.MustCompile(`^[a-z][a-z0-9_-]*(\.[a-z0-9_-]+)*$`)
var validOutput = regexp.MustCompile(`^([a-z0-9][a-z0-9_-]*/)*[a-z0-9][a-z0-9_-]*\.(md|json|gfb)$`)

func fingerprint(v any) string {
	raw, err := wire.Marshal(v)
	if err != nil {
		panic(err)
	}
	return Hash(raw)
}

func (r Runtime) Describe() ([]Descriptor, error) {
	_, _, err := r.schedule("")
	if err != nil {
		return nil, err
	}
	out := make([]Descriptor, 0, len(r.Definitions))
	for _, d := range r.Definitions {
		out = append(out, d.Descriptor)
	}
	return out, nil
}

// Selectors lists the union of input selectors for the reachable subgraph.
func (r Runtime) Selectors(target string) ([]string, error) {
	if !validID.MatchString(target) {
		return nil, fmt.Errorf("invalid projection %q", target)
	}
	defs, layers, err := r.schedule(target)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, layer := range layers {
		for _, id := range layer {
			for _, k := range defs[id].Inputs {
				names[k] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(names)), nil
}

// schedule validates the registry and returns dependency layers for the target.
func (r Runtime) schedule(target string) (map[string]Definition, [][]string, error) {
	defs := map[string]Definition{}
	for _, d := range r.Definitions {
		if !validID.MatchString(d.ID) || d.Version == "" || d.Build == nil || d.Validate == nil || len(d.Outputs) == 0 || defs[d.ID].ID != "" {
			return nil, nil, fmt.Errorf("invalid or duplicate projection %q", d.ID)
		}
		for _, names := range [][]string{d.Inputs, d.Depends, d.Outputs} {
			seen := map[string]bool{}
			for _, name := range names {
				if name == "" || seen[name] {
					return nil, nil, fmt.Errorf("%s: empty or duplicate declaration %q", d.ID, name)
				}
				seen[name] = true
			}
		}
		for _, name := range d.Outputs {
			if !validOutput.MatchString(name) {
				return nil, nil, fmt.Errorf("invalid output %q", name)
			}
		}
		for k := range d.Filters {
			if !slices.Contains(d.Inputs, k) {
				return nil, nil, fmt.Errorf("%s: filter for undeclared input %q", d.ID, k)
			}
		}
		if err := d.Graph.check(); err != nil {
			return nil, nil, err
		}
		defs[d.ID] = d
	}
	adapters := map[string]bool{}
	for _, a := range r.Materializers {
		if !validID.MatchString(a.ID) || adapters[a.ID] || a.Key == "" || a.Version == "" || a.Prepare == nil || a.Validate == nil || a.Discard == nil {
			return nil, nil, fmt.Errorf("invalid or duplicate adapter %q", a.ID)
		}
		seen := map[string]bool{}
		for _, name := range a.Inputs {
			if !validOutput.MatchString(name) || seen[name] {
				return nil, nil, fmt.Errorf("%s: invalid or repeated input %q", a.ID, name)
			}
			seen[name] = true
		}
		adapters[a.ID] = true
	}
	var layers [][]string
	depths := map[string]int{}
	paths := map[string]string{}
	var visit func(string) (int, error)
	visit = func(id string) (int, error) {
		if level, ok := depths[id]; ok {
			if level < 0 {
				return 0, fmt.Errorf("projection cycle at %s", id)
			}
			return level, nil
		}
		d, ok := defs[id]
		if !ok {
			return 0, fmt.Errorf("unknown projection %q", id)
		}
		depths[id] = -1
		depth := 0
		for _, dep := range d.Depends {
			level, err := visit(dep)
			if err != nil {
				return 0, err
			}
			depth = max(depth, level+1)
		}
		for _, p := range d.Outputs {
			if prev := paths[p]; prev != "" && target != "" {
				return 0, fmt.Errorf("output %s declared by %s and %s", p, prev, id)
			}
			paths[p] = id
		}
		depths[id] = depth
		if len(layers) == depth {
			layers = append(layers, nil)
		}
		layers[depth] = append(layers[depth], id)
		return depth, nil
	}
	if target != "" {
		if _, err := visit(target); err != nil {
			return nil, nil, err
		}
	} else {
		for _, d := range r.Definitions {
			if _, err := visit(d.ID); err != nil {
				return nil, nil, err
			}
		}
	}
	if target != "" {
		for _, a := range r.Materializers {
			for _, name := range a.Inputs {
				if paths[name] == "" {
					return nil, nil, fmt.Errorf("%s: undeclared input %q", a.ID, name)
				}
			}
		}
	}
	for _, ids := range layers {
		slices.Sort(ids)
	}
	return defs, layers, nil
}

func (s Step) check(files Files) error {
	if len(files) != len(s.Definition.Outputs) {
		return fmt.Errorf("%s: wrong output count", s.Definition.ID)
	}
	for _, name := range s.Definition.Outputs {
		body := files[name]
		valid := utf8.ValidString(body)
		switch {
		case strings.HasSuffix(name, wire.Extension):
			valid = wire.IsFrame([]byte(body)) && wire.Valid([]byte(body))
		case strings.HasSuffix(name, ".json"):
			valid = valid && json.Valid([]byte(body))
		}
		if body == "" || !valid || Hash([]byte(body)) != s.Outputs[name] {
			return fmt.Errorf("invalid or modified output %q", name)
		}
	}
	return nil
}

func (i Input) clone() Input {
	i.Values = maps.Clone(i.Values)
	i.Dependencies = maps.Clone(i.Dependencies)
	for id, files := range i.Dependencies {
		i.Dependencies[id] = maps.Clone(files)
	}
	return i
}

// SourceTables returns the output metadata of a compiled recipe.
func (d Definition) SourceTables() map[string]SourceTable {
	var tables map[string]SourceTable
	if d.recipe != nil {
		tables = map[string]SourceTable{}
		for _, o := range d.recipe.Outputs {
			t := SourceTable{Source: o.Source}
			if len(o.Types) == 1 {
				t.Type = o.Types[0]
			}
			tables[o.Path] = t
		}
	}
	return tables
}

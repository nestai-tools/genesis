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

// Files contains UTF-8 Markdown or JSON. Strings are immutable. Each consumer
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
	Build func(context.Context, Input) (Files, error)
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
	ID       string
	Version  string
	Key      string
	Prepare  func(context.Context, Files) (json.RawMessage, error)
	Validate func(context.Context, json.RawMessage) error
	Discard  func(context.Context, json.RawMessage) error
}

type Runtime struct {
	Root          string
	Definitions   []Definition
	Materializers []Materializer
	Generate      Generate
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

type Step struct {
	Definition Descriptor        `json:"definition"`
	Inputs     map[string]string `json:"input_sha256"`
	Upstream   map[string]string `json:"upstream_sha256"`
	Outputs    map[string]string `json:"output_sha256"`
}
type Receipt struct {
	Key  string          `json:"key"`
	Data json.RawMessage `json:"data"`
}
type Release struct {
	Schema     string             `json:"schema"`
	Target     string             `json:"target"`
	Generation string             `json:"generation"`
	Commit     string             `json:"published_commit"`
	Snapshot   string             `json:"snapshot_sha256"`
	Steps      map[string]Step    `json:"steps"`
	Adapters   map[string]Receipt `json:"adapters"`
	Checksum   string             `json:"manifest_sha256,omitempty"`
}

type Report struct {
	Status    string            `json:"status"`
	Head      string            `json:"head"`
	Target    string            `json:"target"`
	Order     []string          `json:"order,omitempty"`
	Actions   map[string]string `json:"actions,omitempty"`
	Directory string            `json:"directory,omitempty"`
	Published *Release          `json:"published,omitempty"`
}

var validID = regexp.MustCompile(`^[a-z][a-z0-9_-]*(\.[a-z0-9_-]+)*$`)
var validOutput = regexp.MustCompile(`^([a-z0-9][a-z0-9_-]*/)*[a-z0-9][a-z0-9_-]*\.(md|json)$`)

func fingerprint(v any) string {
	raw, err := json.Marshal(v)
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
		defs[d.ID] = d
	}
	adapters := map[string]bool{}
	for _, a := range r.Materializers {
		if !validID.MatchString(a.ID) || adapters[a.ID] || a.Key == "" || a.Version == "" || a.Prepare == nil || a.Validate == nil || a.Discard == nil {
			return nil, nil, fmt.Errorf("invalid or duplicate adapter %q", a.ID)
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
		if body == "" || !utf8.ValidString(body) || strings.HasSuffix(name, ".json") && !json.Valid([]byte(body)) || Hash([]byte(body)) != s.Outputs[name] {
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

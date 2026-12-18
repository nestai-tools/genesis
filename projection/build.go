// Package projection provides an in-memory Markdown renderer (Build) and
// a versioned projection SDK (Runtime). Definitions are registered by the
// host, never loaded as executable code from documents.
package projection

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"unicode/utf8"
)

const Schema = "genesis.projections/v1"
const Estimator = "unicode-runes-div-4/v1"
const Marker = "<!-- genesis:projection/v1 -->\n"

func Tokens(s string) int     { return (utf8.RuneCountInString(s) + 3) / 4 }
func Hash(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// Page describes one deterministic unit of work. Input must cover all
// captured values. Bump Version when changing the transformation.
type Page struct {
	Path, Version string
	Input         any
	Depends       []string
	Render        func(map[string]Output) (string, error)
}
type Output struct {
	Content string
	Resource
}
type Resource struct {
	Version string   `json:"version"`
	Input   string   `json:"input_sha256"`
	Depends []string `json:"depends_on,omitempty"`
	Hash    string   `json:"sha256"`
	Tokens  int      `json:"self_tokens"`
	Total   int      `json:"total_tokens"`
}
type Manifest struct {
	Schema      string              `json:"schema"`
	Snapshot    string              `json:"snapshot_sha256"`
	Estimator   string              `json:"estimator"`
	Measurement string              `json:"measurement"`
	Resources   map[string]Resource `json:"resources"`
}
type Generation struct {
	Manifest Manifest
	Files    map[string][]byte
}
type Plan struct {
	Index    string   `json:"index"`
	Snapshot string   `json:"snapshot_sha256"`
	Pages    int      `json:"pages"`
	Built    int      `json:"built"`
	Reused   int      `json:"reused"`
	Changed  []string `json:"changed"`
	Removed  []string `json:"removed"`
	Tokens   int      `json:"estimated_tokens"`
}

var validPath = regexp.MustCompile(`^([a-z0-9][a-z0-9_-]*/)*[a-z0-9][a-z0-9_-]*\.md$`)

func ValidPath(name string) bool { return validPath.MatchString(name) }

// Build evaluates a DAG in dependency order. A dependent only needs a new
// render when its inputs or the outputs delivered to it have changed.
func Build(ctx context.Context, snapshot string, pages []Page, previous Generation, rebuild bool) (Generation, Plan, error) {
	result := Generation{Manifest: Manifest{Schema, snapshot, Estimator, "estimated", map[string]Resource{}}, Files: map[string][]byte{}}
	plan := Plan{Index: "projections/index.md", Snapshot: snapshot, Pages: len(pages), Changed: []string{}, Removed: []string{}}
	defs := map[string]Page{}
	for _, p := range pages {
		if !ValidPath(p.Path) || p.Version == "" || p.Render == nil || defs[p.Path].Path != "" {
			return Generation{}, Plan{}, fmt.Errorf("invalid or duplicate projection %q", p.Path)
		}
		defs[p.Path] = p
	}
	active := map[string]bool{}
	closure := map[string]map[string]bool{}
	var build func(string) error
	build = func(name string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, ok := result.Files[name]; ok {
			return nil
		}
		p, ok := defs[name]
		if !ok {
			return fmt.Errorf("unknown projection dependency %q", name)
		}
		if active[name] {
			return fmt.Errorf("projection cycle at %s", name)
		}
		active[name] = true
		deps := map[string]Output{}
		meta := map[string]Resource{}
		unique := map[string]bool{}
		for _, dep := range p.Depends {
			if err := build(dep); err != nil {
				return err
			}
			meta[dep] = result.Manifest.Resources[dep]
			deps[dep] = Output{string(result.Files[dep]), meta[dep]}
			maps.Copy(unique, closure[dep])
		}
		input, err := json.Marshal([]any{p.Version, Estimator, p.Input, p.Depends, meta})
		if err != nil {
			return fmt.Errorf("%s input: %w", name, err)
		}
		key := Hash(input)
		prev := previous.Manifest.Resources[name]
		data := previous.Files[name]
		if !rebuild && previous.Manifest.Schema == Schema && prev.Input == key && len(data) > 0 && Hash(data) == prev.Hash {
			plan.Reused++
		} else {
			content, err := p.Render(deps)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if content == "" || !utf8.ValidString(content) {
				return fmt.Errorf("invalid Markdown for %s", name)
			}
			data = []byte(Marker + content)
			plan.Built++
		}
		r := Resource{Version: p.Version, Input: key, Depends: p.Depends, Hash: Hash(data), Tokens: Tokens(string(data))}
		r.Total = r.Tokens
		for dep := range unique {
			r.Total += result.Manifest.Resources[dep].Tokens
		}
		unique[name] = true
		closure[name] = unique
		result.Files[name] = data
		result.Manifest.Resources[name] = r
		plan.Tokens += r.Tokens
		if r.Hash != prev.Hash || previous.Files[name] == nil {
			plan.Changed = append(plan.Changed, name)
		}
		delete(active, name)
		return nil
	}
	for _, p := range pages {
		if err := build(p.Path); err != nil {
			return Generation{}, Plan{}, err
		}
	}
	for path := range previous.Manifest.Resources {
		if _, ok := defs[path]; !ok {
			plan.Removed = append(plan.Removed, path)
		}
	}
	slices.Sort(plan.Changed)
	slices.Sort(plan.Removed)
	return result, plan, nil
}

package projection

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
)

// Filter is a projection of a row collection. Empty lists accept all.
type Filter struct {
	Types  []string
	Fields []string
}

// GraphScope selects an induced graph, optionally extending the seed set
// with one hop of named types. Inferred relations are opt-in for explicit scopes.
type GraphScope struct {
	Types     []string `json:"types,omitempty"`
	Neighbors []string `json:"neighbors,omitempty"`
	Inferred  bool     `json:"inferred,omitempty"`
	Full      bool     `json:"full,omitempty"`
}

func (g *GraphScope) check() error {
	if g == nil {
		return nil
	}
	if g.Full && (len(g.Types)+len(g.Neighbors) > 0 || g.Inferred) || !g.Full && len(g.Types) == 0 {
		return errors.New("graph requires types or full:true")
	}
	for _, list := range [][]string{g.Types, g.Neighbors} {
		seen := map[string]bool{}
		for _, name := range list {
			if strings.TrimSpace(name) == "" || seen[name] {
				return fmt.Errorf("invalid or duplicate graph type %q", name)
			}
			seen[name] = true
		}
	}
	return nil
}

// SourceFilters exposes all consumers of each selector to the workspace.
// A host can skip records and large fields required by none of them.
// Run still applies each definition's exact selection to any supplied snapshot.
func (r Runtime) SourceFilters(target string) (map[string][]Filter, *GraphScope, error) {
	if !validID.MatchString(target) {
		return nil, nil, fmt.Errorf("invalid projection %q", target)
	}
	defs, layers, err := r.schedule(target)
	if err != nil {
		return nil, nil, err
	}
	scope := defs[target].Graph
	out := map[string][]Filter{}
	var types []string
	auto := defs[target].recipe != nil
	for _, layer := range layers {
		for _, id := range layer {
			d := defs[id]
			if d.recipe == nil {
				auto = false
				for _, k := range d.Inputs {
					out[k] = append(out[k], d.Filters[k])
				}
				continue
			}
			for _, o := range d.recipe.Outputs {
				if strings.Contains(o.Source, "/") {
					continue
				}
				out[o.Source] = append(out[o.Source], Filter{o.Types, o.Fields})
				if (o.Source != "entities" && o.Source != "cards") || len(o.Types) == 0 {
					auto = false
				}
				for _, typ := range o.Types {
					if !slices.Contains(types, typ) {
						types = append(types, typ)
					}
				}
			}
		}
	}
	if scope == nil && auto && len(types) > 0 {
		scope = &GraphScope{Types: types, Inferred: true}
	}
	return out, scope, nil
}

// recipeWork belongs to one stage. Selected rows are immutable, including
// while an enrichment writes to a copy. Validation can reuse these rows.
type recipeWork struct {
	selected map[string][]row
	rendered Files
	metrics  *Metrics
}
type workKey struct{}

func (o RecipeOutput) rows(ctx context.Context, in Input) ([]row, error) {
	if w, _ := ctx.Value(workKey{}).(*recipeWork); w != nil {
		if rows, ok := w.selected[o.Path]; ok {
			return rows, nil
		}
	}
	return o.selectRows(in)
}

func (d Definition) prepareInput(ctx context.Context, in *Input, step *Step, metrics *Metrics) (context.Context, error) {
	if d.recipe == nil {
		for k, raw := range in.Values {
			if f, ok := d.Filters[k]; ok {
				rows, err := (RecipeOutput{Source: k, Types: f.Types, Fields: f.Fields}).selectRows(*in)
				if err != nil {
					return ctx, err
				}
				encode := wire.Marshal
				if !wire.IsFrame([]byte(raw)) {
					encode = json.Marshal
				}
				data, err := encode(rows)
				if err != nil {
					return ctx, err
				}
				raw = string(data)
				in.Values[k] = raw
				metrics.Rows += len(rows)
			}
			step.Inputs[k] = Hash([]byte(raw))
		}
		return ctx, nil
	}
	w := &recipeWork{selected: map[string][]row{}, rendered: Files{}, metrics: metrics}
	hashes := map[string][]string{}
	for _, o := range d.recipe.Outputs {
		rows, err := o.selectRows(*in)
		if err != nil {
			return ctx, fmt.Errorf("%s: %w", o.Path, err)
		}
		metrics.Rows += len(rows)
		w.selected[o.Path] = rows
		source, _, dep := strings.Cut(o.Source, "/")
		if dep {
			source += "/"
		}
		hashes[source] = append(hashes[source], fingerprint(rows))
	}
	for k := range in.Values {
		step.Inputs[k] = fingerprint(hashes[k])
	}
	for k := range in.Dependencies {
		// Explicit ordering-only dependencies have no data to invalidate.
		step.Upstream[k] = fingerprint(hashes[k+"/"])
	}
	return context.WithValue(ctx, workKey{}, w), nil
}

// Output names affect only file routing and the first line of Markdown.
// Canonical names let two recipes share validated content without inheriting
// each other's paths, release metadata, backend receipts or AI permissions.
func canonicalOutput(i int, o RecipeOutput) RecipeOutput {
	base := fmt.Sprintf("output-%d", i)
	o.Path = base + path.Ext(o.Path)
	if o.Markdown != "" {
		o.Markdown = base + ".md"
	}
	return o
}

func (d Definition) cacheFiles(files Files, writing bool) Files {
	if d.recipe == nil || files == nil {
		return files
	}
	out := Files{}
	for i, o := range d.recipe.Outputs {
		src, dst := o, canonicalOutput(i, o)
		if !writing {
			src, dst = dst, src
		}
		if files[src.Path] == "" {
			return nil
		}
		out[dst.Path] = files[src.Path]
		if src.Markdown != "" {
			body, ok := strings.CutPrefix(files[src.Markdown], "# "+src.Path+"\n")
			if !ok {
				return nil
			}
			out[dst.Markdown] = "# " + dst.Path + "\n" + body
		}
	}
	return out
}

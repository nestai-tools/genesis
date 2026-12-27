package instance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/projection"
)

// Packet accounts for the complete JSON array of items, including identifiers
// and quoting. Metadata and omission diagnostics stay outside the model input.
type Packet struct {
	Mode      string   `json:"mode"`
	Intent    string   `json:"intent,omitempty"`
	Budget    int      `json:"budget"`
	Tokens    int      `json:"estimated_tokens"`
	Estimator string   `json:"estimator"`
	Items     []Item   `json:"items"`
	Omitted   []string `json:"omitted,omitempty"`
}

type Item struct {
	Kind     string `json:"kind"`
	Key      string `json:"key"`
	Revision int    `json:"revision,omitempty"`
	Text     string `json:"text"`
}

func compact(v any) string { b, _ := json.Marshal(v); return string(b) }

// A single table can supply hundreds of fields. Index it once per request.
type publishedSources struct {
	files  projection.Files
	tables map[string]map[string]string
}

func sources(p projection.Published) *publishedSources {
	return &publishedSources{p.Files, map[string]map[string]string{}}
}

func (src *publishedSources) read(ref string) (string, error) {
	file, id, filter := strings.Cut(ref, "#")
	text, ok := src.files[file]
	if !ok {
		return "", fmt.Errorf("unknown published output %q", file)
	}
	if !filter {
		if strings.HasSuffix(file, wire.Extension) {
			raw, err := wire.Payload(text).MarshalJSON()
			return string(raw), err
		}
		return text, nil
	}
	if src.tables[file] == nil {
		rows, err := wire.Rows([]byte(text))
		if err != nil {
			return "", err
		}
		table := map[string]string{}
		for _, raw := range rows {
			var row struct {
				ID string `json:"id"`
			}
			if err := raw.Decode(&row); err != nil {
				return "", err
			}
			if row.ID == "" {
				continue
			}
			if _, exists := table[row.ID]; exists {
				return "", fmt.Errorf("ambiguous row %q in %s", row.ID, file)
			}
			text, err := raw.Text()
			if err != nil {
				return "", err
			}
			table[row.ID] = text
		}
		src.tables[file] = table
	}
	match, ok := src.tables[file][id]
	if !ok {
		return "", fmt.Errorf("missing published row %q", ref)
	}
	return match, nil
}

func (q Request) visible(s *State, path string) bool {
	f, err := s.Definition.field(path)
	key, _, _ := strings.Cut(path, "/")
	return err == nil && !f.Private && !slices.Contains(q.Exclude, path) && !slices.Contains(q.Exclude, key)
}

func (s *State) packet(q Request) (*Packet, error) {
	if q.Mode == "" {
		q.Mode = "static"
	}
	if q.Mode != "static" && q.Mode != "hybrid" && q.Mode != "agentic" {
		return nil, errors.New("invalid context mode")
	}
	if q.Budget == 0 {
		q.Budget = 4000
	}
	if q.Path != "" && !q.visible(s, q.Path) {
		return nil, errors.New("target is excluded from context")
	}
	p := &Packet{Mode: q.Mode, Intent: q.Intent, Budget: q.Budget, Estimator: projection.Estimator, Items: []Item{}}
	return p, nil
}

func (p *Packet) add(item Item, required bool) error {
	// Sum of individually rounded-up estimates bounds the serialized array.
	n := projection.Tokens(compact(item)) + 1
	if p.Tokens+n > p.Budget {
		if required {
			return fmt.Errorf("budget cannot fit mandatory %s %s", item.Kind, item.Key)
		}
		p.Omitted = append(p.Omitted, item.Kind+" "+item.Key)
		return nil
	}
	p.Items = append(p.Items, item)
	p.Tokens += n
	return nil
}

func (e Engine) buildContext(ctx context.Context, s *State, q Request, out Result) (Result, error) {
	if q.Path == "" {
		return out, errors.New("context requires target path")
	}
	p, err := s.packet(q)
	if err != nil {
		return out, err
	}
	out.Context = p
	g := s.graph(q.Path)
	field := g.fields[q.Path]
	// Do not traverse through an excluded row.
	edges := map[string][]string{}
	for k, up := range g.upstream {
		for _, src := range up {
			if q.visible(s, src) {
				edges[k] = append(edges[k], src)
			}
		}
	}
	paths := append([]string{q.Path}, walk(edges, []string{q.Path})...)
	key, _, _ := strings.Cut(q.Path, "/")
	field.DependsOn = slices.DeleteFunc(slices.Clone(field.DependsOn), func(k string) bool { return s.Definition.Fields[k].Private || slices.Contains(q.Exclude, k) })
	if err := p.add(Item{Kind: "field", Key: q.Path, Text: compact(field)}, true); err != nil {
		return out, err
	}
	for _, rule := range s.Definition.Rules {
		if rule.Target != key && !slices.Contains(rule.Inputs, key) {
			continue
		}
		keys := append(slices.Clone(rule.Inputs), rule.Target)
		if slices.ContainsFunc(keys, func(k string) bool { return s.Definition.Fields[k].Private || slices.Contains(q.Exclude, k) }) {
			continue
		}
		if err := p.add(Item{Kind: "rule", Key: key, Text: compact(rule)}, true); err != nil {
			return out, err
		}
	}
	if v, ok := s.Values[q.Path]; ok {
		if err := p.add(Item{"value", q.Path, v.Revision, textOf(v)}, true); err != nil {
			return out, err
		}
	}
	if len(field.Sources) > 0 {
		pub, err := projection.OpenPinned(e.publicationRoot(), s.Release)
		if err != nil {
			return out, err
		}
		src := sources(pub)
		for _, ref := range field.Sources {
			body, err := src.read(ref)
			if err != nil {
				return out, err
			}
			p.add(Item{Kind: "source", Key: ref, Text: body}, false)
		}
	}
	for _, path := range paths[1:] {
		if v, ok := s.Values[path]; ok {
			p.add(Item{"value", path, v.Revision, compact(candidate{path, g.fields[path].Label, textOf(v)})}, false)
		} else {
			p.add(Item{Kind: "missing", Key: path, Text: g.fields[path].Label}, false)
		}
	}
	if err := p.addExtras(s, q, paths, false); err != nil {
		return out, err
	}
	if p.Mode == "static" {
		return out, nil
	}
	queries := []string{field.Label}
	if p.Mode == "agentic" {
		var plan struct {
			Queries []string `json:"queries"`
		}
		wait, err := e.exchange(ctx, s, q, &out, "context", "Plan 1-4 short search terms for the target in approved workspace sources. Never include personal data or copy user answers.", map[string]any{"intent": q.Intent, "items": p.Items}, &plan)
		if err != nil || wait {
			return out, err
		}
		if len(plan.Queries) < 1 || len(plan.Queries) > 4 {
			return out, errors.New("expected 1..4 context queries")
		}
		queries = plan.Queries
	}
	for _, term := range queries {
		if strings.TrimSpace(term) == "" || len(term) > 300 {
			return out, errors.New("invalid search term")
		}
		remaining := p.Budget - p.Tokens
		if remaining < 64 {
			p.Omitted = append(p.Omitted, "workspace search")
			break
		}
		nav, err := analysis.Navigate(ctx, e.Root, "context", analysis.NavigationOptions{Query: term, Budget: remaining - 32})
		if err != nil {
			return out, err
		}
		if nav.Snapshot != s.Release.Snapshot {
			p.Omitted = append(p.Omitted, "workspace snapshot differs from pinned publication")
			break
		}
		if nav.Context != nil && nav.Context.Content != "" {
			p.add(Item{Kind: "knowledge", Key: term, Text: nav.Context.Content}, false)
			if nav.More {
				p.Omitted = append(p.Omitted, "additional evidence for "+term)
			}
		}
	}
	return out, nil
}

func (p *Packet) addExtras(s *State, q Request, paths []string, required bool) error {
	add := func(item Item) error { return p.add(item, required) }
	for _, path := range paths {
		if x, ok := s.Derived[path]; ok && x.Revision == s.Values[path].Revision {
			for _, fact := range x.Facts {
				if !slices.ContainsFunc(fact.Related, func(k string) bool { return !q.visible(s, k) }) {
					if err := add(Item{"declared", path, x.Revision, compact(fact)}); err != nil {
						return err
					}
				}
			}
		}
	}
	if q.IncludeHistory {
		for i := len(s.History) - 1; i >= 0; i-- {
			ev := s.History[i]
			if strings.HasPrefix(ev.Kind, "interaction.") {
				if err := add(Item{"event", ev.Kind, ev.Revision, ev.Note}); err != nil {
					return err
				}
				continue
			}
			for _, path := range sortedKeys(ev.Changes) {
				if slices.Contains(paths, path) {
					if err := add(Item{"change", path, ev.Revision, ev.Kind}); err != nil {
						return err
					}
				}
			}
		}
	}

	return nil
}

// globalContext fails closed if any visible answer or its supporting material
// does not fit. The caller can then choose a narrower target or a larger budget.
func (e Engine) globalContext(s *State, q Request, p *Packet, inputs map[string]int) error {
	g := s.graph()
	var paths []string
	var src *publishedSources
	seen := map[string]bool{}
	for _, path := range sortedKeys(g.fields) {
		if !q.visible(s, path) {
			continue
		}
		paths = append(paths, path)
		f, v := g.fields[path], s.Values[path]
		inputs[path] = v.Revision
		if err := p.add(Item{"answer", path, v.Revision, compact(map[string]any{"label": f.Label, "required": f.Required, "value": v.Data})}, true); err != nil {
			return err
		}
		for _, ref := range f.Sources {
			if seen[ref] {
				continue
			}
			if src == nil {
				pub, err := projection.OpenPinned(e.publicationRoot(), s.Release)
				if err != nil {
					return err
				}
				src = sources(pub)
			}
			body, err := src.read(ref)
			if err != nil {
				return err
			}
			if err = p.add(Item{Kind: "source", Key: ref, Text: body}, true); err != nil {
				return err
			}
			seen[ref] = true
		}
	}
	for _, rule := range s.Definition.Rules {
		keys := append(slices.Clone(rule.Inputs), rule.Target)
		if slices.ContainsFunc(keys, func(k string) bool { return s.Definition.Fields[k].Private || slices.Contains(q.Exclude, k) }) {
			continue
		}
		if err := p.add(Item{Kind: "rule", Key: rule.Target, Text: compact(rule)}, true); err != nil {
			return err
		}
	}
	return p.addExtras(s, q, paths, true)
}

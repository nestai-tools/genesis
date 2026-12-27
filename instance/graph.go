package instance

import (
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
)

type graph struct {
	fields               map[string]Field
	upstream, downstream map[string][]string
	rows                 map[string][]string
}

func (s *State) groups(extra ...string) map[string]map[string]bool {
	groups := map[string]map[string]bool{}
	for _, p := range append(sortedKeys(s.Values), extra...) {
		key, row, ok := strings.Cut(p, "/")
		if !ok {
			continue
		}
		group := s.Definition.Fields[key].Group
		if groups[group] == nil {
			groups[group] = map[string]bool{}
		}
		groups[group][row] = true
	}
	return groups
}

// Bound expansion before allocating any row or joining two repeat groups.
func (s *State) checkGraphSize(extra ...string) error {
	groups := s.groups(extra...)
	count := func(key string) int64 {
		group := s.Definition.Fields[key].Group
		if group == "" {
			return 1
		}
		return int64(len(groups[group]))
	}
	edges := func(target, key string) int64 {
		if s.Definition.Fields[target].Group == s.Definition.Fields[key].Group {
			return count(target)
		}
		return count(target) * count(key)
	}
	var fields, links int64
	for k, f := range s.Definition.Fields {
		fields += count(k)
		for _, src := range f.DependsOn {
			links += edges(k, src)
		}
	}
	for _, r := range s.Definition.Rules {
		for _, src := range r.Inputs {
			links += edges(r.Target, src)
		}
	}
	for _, ex := range s.Derived {
		for _, fact := range ex.Facts {
			links += 2 * int64(len(fact.Related))
		}
	}
	if fields > 32768 || links > 262144 {
		return errors.New("too many expanded fields or dependencies")
	}
	return nil
}

func (s *State) graph(extra ...string) *graph {
	g := &graph{fields: map[string]Field{}, rows: map[string][]string{}, upstream: map[string][]string{}, downstream: map[string][]string{}}
	groups := s.groups(extra...)
	for _, key := range sortedKeys(s.Definition.Fields) {
		f := s.Definition.Fields[key]
		paths := []string{key}
		if f.Group != "" {
			paths = nil
			for _, row := range sortedKeys(groups[f.Group]) {
				paths = append(paths, key+"/"+row)
			}
		}
		g.rows[key] = paths
		for _, p := range paths {
			g.fields[p] = f
		}
	}
	for _, p := range sortedKeys(g.fields) {
		f := g.fields[p]
		for _, key := range f.DependsOn {
			for _, src := range g.resolve(p, key) {
				g.edge(src, p)
			}
		}
		// A dynamic link lets either endpoint trigger a new review. It does
		// not grant permission to copy a hidden field into a prompt.
		for _, fact := range s.Derived[p].Facts {
			for _, src := range fact.Related {
				if _, ok := g.fields[src]; ok {
					g.edge(src, p)
					g.edge(p, src)
				}
			}
		}
	}
	for _, r := range s.Definition.Rules {
		for _, p := range g.rows[r.Target] {
			for _, key := range r.Inputs {
				for _, src := range g.resolve(p, key) {
					g.edge(src, p)
				}
			}
		}
	}
	return g
}

func (g *graph) resolve(target, key string) []string {
	if _, row, ok := strings.Cut(target, "/"); ok && len(g.rows[key]) > 0 && g.fields[g.rows[key][0]].Group == g.fields[target].Group {
		return []string{key + "/" + row}
	}
	return g.rows[key]
}

func (g *graph) edge(source, target string) {
	if source == target || slices.Contains(g.upstream[target], source) {
		return
	}
	g.upstream[target] = append(g.upstream[target], source)
	g.downstream[source] = append(g.downstream[source], target)
}

func walk(edges map[string][]string, starts []string) []string {
	queue := slices.Clone(starts)
	seen := map[string]bool{}
	for _, p := range starts {
		seen[p] = true
	}
	for i := 0; i < len(queue); i++ {
		for _, p := range edges[queue[i]] {
			if !seen[p] {
				seen[p] = true
				queue = append(queue, p)
			}
		}
	}
	return queue[len(starts):]
}

func (s *State) invalidate(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	impacted := walk(s.graph(paths...).downstream, paths)
	changed := map[string]bool{}
	for _, p := range append(slices.Clone(paths), impacted...) {
		changed[p] = true
	}
	for target, r := range s.Reviews {
		stale := target == "*" || changed[target]
		for p := range r.Inputs {
			stale = stale || changed[p]
		}
		if stale {
			r.Status = "stale"
			s.Reviews[target] = r
		}
	}
	return impacted
}

func (s *State) validate(target string) []Finding {
	g := s.graph(target)
	var findings []Finding
	present := func(p string) bool { return strings.TrimSpace(textOf(s.Values[p])) != "" }
	add := func(kind, reason string, paths ...string) {
		if target == "" || slices.Contains(paths, target) {
			findings = append(findings, Finding{kind, reason, paths})
		}
	}
	for _, key := range sortedKeys(s.Definition.Fields) {
		f := s.Definition.Fields[key]
		if f.Required && len(g.rows[key]) == 0 {
			add("missing", "required repeat group is empty", key)
		}
		for _, p := range g.rows[key] {
			if f.Required && !present(p) {
				add("missing", "required field", p)
			}
			if v, ok := s.Values[p]; ok {
				if _, err := f.checkValue(v.Data); err != nil {
					add("conflict", err.Error(), p)
				}
			}
		}
	}
	for _, r := range s.Definition.Rules {
		for _, p := range g.rows[r.Target] {
			paths := []string{p}
			for _, k := range r.Inputs {
				paths = append(paths, g.resolve(p, k)...)
			}
			if r.Kind == "required_if" {
				f := g.fields[paths[1]]
				eq, _ := f.checkValue(r.Equals)
				if equal(s.Values[paths[1]].Data, eq) && !present(p) {
					add("missing", "required_if condition is true", paths...)
				}
				continue
			}
			if slices.ContainsFunc(paths, func(x string) bool { return !present(x) }) || len(paths) == 1 {
				add("missing", "incomplete "+r.Kind+" rule", paths...)
				continue
			}
			x, y := s.Values[p], s.Values[paths[1]]
			ok := false
			switch r.Kind {
			case "before":
				ok = textOf(x) < textOf(y)
			case "after":
				ok = textOf(x) > textOf(y)
			case "equal":
				ok = equal(x.Data, y.Data)
			case "sum":
				total := new(big.Rat)
				want := decimal(textOf(x))
				for _, k := range paths[1:] {
					value := decimal(textOf(s.Values[k]))
					if value == nil {
						want = nil
						break
					}
					total.Add(total, value)
				}
				ok = want != nil && total.Cmp(want) == 0
			}
			if !ok {
				add("conflict", fmt.Sprintf("%s rule failed for %s", r.Kind, p), paths...)
			}
		}
	}
	return findings
}

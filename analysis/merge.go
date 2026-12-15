package analysis

import (
	"fmt"
	"slices"
	"strings"
)

// Equal records share one ID only if both the meaning and source address
// match. Identical words in another edition remain separate evidence.
func uniqueRecords[T comparable](rows []T, withoutID func(*T)) (out []T) {
	out = make([]T, 0, len(rows))
	seen := map[T]bool{}
	for _, row := range rows {
		key := row
		withoutID(&key)
		if !seen[key] {
			seen[key] = true
			out = append(out, row)
		}
	}
	return out
}

func (d *delta) compact() {
	ids := map[string]string{}
	unique := map[evidence]string{}
	out := make([]evidence, 0, len(d.Evidence))
	for _, e := range d.Evidence {
		key := e
		key.ID = ""
		if unique[key] == "" {
			unique[key] = e.ID
			out = append(out, e)
		}
		ids[e.ID] = unique[key]
	}
	d.Evidence = out
	for i := range d.Mentions {
		m := &d.Mentions[i]
		m.Evidence = ids[m.Evidence]
	}
	for i := range d.Assertions {
		a := &d.Assertions[i]
		a.Evidence = ids[a.Evidence]
	}
	for i := range d.Relations {
		r := &d.Relations[i]
		r.Evidence = ids[r.Evidence]
	}
	d.Mentions = uniqueRecords(d.Mentions, func(m *mention) { m.ID = "" })
	d.Assertions = uniqueRecords(d.Assertions, func(a *assertion) { a.ID = "" })
	d.Relations = uniqueRecords(d.Relations, func(r *relation) { r.ID = "" })
}

func (g *delta) merge(d delta, decisions map[string]string) error {
	rewrite := func(id string) string {
		if to, ok := decisions[id]; ok {
			return to
		}
		return id
	}
	incoming := map[string]bool{}
	objects := map[string]int{}
	for i, a := range g.Artifacts {
		objects[a.ID] = i
	}
	for _, a := range d.Artifacts {
		incoming[a.ID] = true
		if rewrite(a.ID) == a.ID {
			objects[a.ID] = len(g.Artifacts)
			g.Artifacts = append(g.Artifacts, a)
		}
	}
	for id, to := range decisions {
		if _, ok := objects[to]; !ok || !incoming[id] {
			return fmt.Errorf("unknown or chained identity decision %s → %s", id, to)
		}
	}
	for _, a := range d.Artifacts {
		to := rewrite(a.ID)
		if to == a.ID {
			continue
		}
		target := &g.Artifacts[objects[to]]
		if !strings.EqualFold(a.Type, target.Type) {
			return fmt.Errorf("incompatible artifact types %s and %s", a.Type, target.Type)
		}
		target.Aliases = slices.Clone(target.Aliases)
		for _, n := range append([]string{a.Label}, a.Aliases...) {
			if n != target.Label && !slices.Contains(target.Aliases, n) {
				target.Aliases = append(target.Aliases, n)
			}
		}
	}
	for _, m := range d.Mentions {
		m.Artifact = rewrite(m.Artifact)
		g.Mentions = append(g.Mentions, m)
	}
	for _, a := range d.Assertions {
		a.Subject = rewrite(a.Subject)
		g.Assertions = append(g.Assertions, a)
	}
	for _, r := range d.Relations {
		subject, target := rewrite(r.Subject), rewrite(r.Target)
		if subject == target && r.Subject != r.Target {
			return fmt.Errorf("merge would collapse relation %s onto itself", r.ID)
		}
		r.Subject, r.Target = subject, target
		g.Relations = append(g.Relations, r)
	}
	g.Evidence = append(g.Evidence, d.Evidence...)
	g.compact()
	return g.references(nil)
}

func canonicalFiles(g delta) (map[string][]byte, error) {
	files := map[string][]byte{}
	put := func(kind, folder, id string, record any) error {
		raw, err := encode(kind, record)
		if err != nil {
			return err
		}
		files["knowledge/"+folder+"/"+id+".json"] = raw
		return nil
	}
	for _, a := range g.Artifacts {
		if err := put("artifact", "artifacts", a.ID, a); err != nil {
			return nil, err
		}
	}
	for _, m := range g.Mentions {
		if err := put("mention", "mentions", m.ID, m); err != nil {
			return nil, err
		}
	}
	for _, a := range g.Assertions {
		if err := put("assertion", "assertions", a.ID, a); err != nil {
			return nil, err
		}
	}
	for _, r := range g.Relations {
		if err := put("relation", "relations", r.ID, r); err != nil {
			return nil, err
		}
	}
	for _, e := range g.Evidence {
		if err := put("evidence", "evidence", e.ID, e); err != nil {
			return nil, err
		}
	}
	return files, nil
}

package analysis

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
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

// Build immutable rows in parallel and update the publication map only
// after every row in the collection passed its schema.
func encodeCollection[T interface{ recordID() string }](files map[string][]byte, kind, folder string, rows []T) error {
	data := make([][]byte, len(rows))
	err := readOrdered(len(rows), 256, func(i int) error {
		raw, err := encode(kind, rows[i])
		data[i] = raw
		return err
	})
	if err != nil {
		return err
	}
	for i, r := range rows {
		files["knowledge/"+folder+"/"+r.recordID()+wire.Extension] = data[i]
	}
	return nil
}
func canonicalFiles(g delta) (map[string][]byte, error) {
	files := make(map[string][]byte, len(g.Artifacts)+len(g.Mentions)+len(g.Assertions)+len(g.Relations)+len(g.Evidence))
	if err := encodeCollection(files, "artifact", "artifacts", g.Artifacts); err != nil {
		return nil, err
	}
	if err := encodeCollection(files, "mention", "mentions", g.Mentions); err != nil {
		return nil, err
	}
	if err := encodeCollection(files, "assertion", "assertions", g.Assertions); err != nil {
		return nil, err
	}
	if err := encodeCollection(files, "relation", "relations", g.Relations); err != nil {
		return nil, err
	}
	if err := encodeCollection(files, "evidence", "evidence", g.Evidence); err != nil {
		return nil, err
	}
	return files, nil
}

// priorCatalog maps only the versioned records already verified by catalog
// under this lock. The Git transaction checks the original files again and
// retires a v1 name only together with its replacement or approved removal.
func priorCatalog(dir *os.Root, g delta, next, prior map[string][]byte) (map[string][]byte, error) {
	override := prior != nil
	for _, folder := range []string{"artifacts", "mentions", "assertions", "evidence", "relations"} {
		names, err := fs.Glob(dir.FS(), "knowledge/"+folder+"/*.json")
		if err != nil {
			return nil, err
		}
		for _, old := range names {
			canonical := strings.TrimSuffix(old, ".json") + wire.Extension
			if _, managed := prior[canonical]; !managed && next[canonical] == nil {
				continue
			}
			// A second, unrelated file with the same stem is not a fallback.
			if _, err := dir.Lstat(canonical); !errors.Is(err, fs.ErrNotExist) {
				if err != nil {
					return nil, err
				}
				return nil, fmt.Errorf("two active record formats at %s", canonical)
			}
			data, err := dir.ReadFile(old)
			if err != nil {
				return nil, err
			}
			if prior == nil {
				prior = make(map[string][]byte)
			}
			delete(prior, canonical)
			prior[old] = data
		}
	}
	if prior != nil && !override {
		// Passing an ownership map disables implicit artifact-card updates.
		// Confirm their generated headers before including the old versions.
		for _, a := range g.Artifacts {
			path := "knowledge/artifacts/" + a.ID + ".md"
			card, err := dir.ReadFile(path)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if !bytes.HasPrefix(card, []byte(cardHeader(a, "Baza wiedzy"))) {
				return nil, fmt.Errorf("unrecognized artifact card %s", path)
			}
			prior[path] = card
		}
	}
	return prior, nil
}

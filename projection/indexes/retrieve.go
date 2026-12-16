package indexes

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

type Hit struct {
	rank       int
	Statements []string `json:"-"`
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Doc        string   `json:"document_id,omitempty"`
	Block      int      `json:"block,omitempty"`
	Revision   int      `json:"revision,omitempty"`
	Path       string   `json:"path,omitempty"`
	Label      string   `json:"label"`
	Text       string   `json:"text,omitempty"`
	Draft      bool     `json:"draft"`
	Score      float64  `json:"score,omitempty"`
	Via        string   `json:"via"`
}

func norm(q string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(q), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ")
}

// Variants returns search hints, never identity aliases or new assertions.
func Variants(q string) []string {
	key := norm(q)
	if key == "" {
		return nil
	}
	fields := strings.Fields(key)
	for i, w := range fields {
		for _, pair := range [][2]string{{"ączek", "ąc"}, {"ączka", "ąc"}, {"iczek", "ik"}, {"iczka", "ik"}, {"owego", "owy"}, {"owym", "owy"}, {"ego", "y"}, {"ikiem", "ik"}, {"ika", "ik"}, {"ącem", "ąc"}, {"ąca", "ąc"}} {
			if base, ok := strings.CutSuffix(w, pair[0]); ok && len(base) >= 2 {
				fields[i] = base + pair[1]
				break
			}
		}
	}
	return slices.Compact([]string{key, strings.Join(fields, " ")})
}

func words(q string) []string {
	var result []string
	for _, key := range Variants(q) {
		fields := strings.Fields(key)
		for _, w := range fields {
			if len([]rune(w)) >= 4 {
				result = append(result, w)
			}
		}
	}
	return result
}
func entryKeys(n Node) []string {
	if !n.Entry() {
		return nil
	}
	keys := []string{norm(n.Label)}
	for _, name := range n.Names {
		if k := norm(name); k != "" && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return keys
}

func (r *Runtime) Search(ctx context.Context, s State, q string, limit int, draft bool) ([]Hit, error) {
	if strings.TrimSpace(q) == "" || limit < 1 || limit > 200 {
		return nil, fmt.Errorf("require a query and a limit 1..200")
	}
	var seeds []Hit
	var err error
	if r.graph != nil {
		seeds, err = r.graph.lookup(ctx, s, q, limit, draft)
		if err != nil {
			return nil, err
		}
	}
	oneWord := len(strings.Fields(norm(q))) == 1
	precise := len(seeds) > 0 && (seeds[0].rank >= 2 || oneWord && seeds[0].Kind == "artifact")
	if precise {
		best := seeds[0].rank
		seeds = slices.DeleteFunc(seeds, func(h Hit) bool { return h.rank < best || best == 1 && h.Kind != "artifact" })
	} else if r.vectors != nil {
		extra, e := r.vectors.search(ctx, s, q, limit, draft)
		if e != nil && len(seeds) == 0 {
			return nil, e
		}
		for i := range extra {
			extra[i].Via = "hybrid"
		}
		seeds = combineCandidates(seeds, extra)
	}
	if r.graph == nil || len(seeds) == 0 {
		return uniqueHits(seeds, limit), nil
	}
	seeds = uniqueHits(seeds, limit)
	related, err := r.graph.expand(ctx, s, seeds, limit, draft)
	if err != nil {
		return nil, err
	}
	return mergeHits(seeds, related, limit), nil
}

// Both lists can already fill the result limit. Interleave them before
// truncation so semantic suggestions cannot evict every lexical match.
// Prefer a name match on a card over a weaker topic or title match.
func combineCandidates(graph, semantic []Hit) []Hit {
	if len(graph) == 0 {
		return semantic
	}
	if len(semantic) == 0 {
		return graph
	}
	first, second := graph, semantic
	if graph[0].Kind != "artifact" {
		first, second = semantic, graph
	}
	out := make([]Hit, 0, len(first)+len(second))
	for i := 0; i < max(len(first), len(second)); i++ {
		if i < len(first) {
			out = append(out, first[i])
		}
		if i < len(second) {
			out = append(out, second[i])
		}
	}
	return out
}

func uniqueHits(list []Hit, limit int) []Hit {
	out := make([]Hit, 0, limit)
	seen := map[string]bool{}
	for _, h := range list {
		if len(out) == limit {
			break
		}
		if !seen[h.ID] {
			out = append(out, h)
			seen[h.ID] = true
		}
	}
	return out
}
func mergeHits(seeds, blocks []Hit, limit int) []Hit {
	n := min(len(seeds), max(1, limit/2))
	out := slices.Clone(seeds[:n])
	out = append(out, blocks...)
	out = append(out, seeds[n:]...)
	return uniqueHits(out, limit)
}

// Lookup is the file-only equivalent of graph navigation. Search entries
// contain just names, aliases, descriptions, topics and section summaries.
func (d *Dataset) Lookup(q string, limit int, draft bool) []Hit {
	keys, want := Variants(q), words(q)
	var seeds, blocks []Hit
	byID := map[string]Node{}
	for _, n := range d.Nodes {
		if n.Draft && !draft {
			continue
		}
		if n.Kind == "block" {
			byID[n.ID] = n
		}
		if !n.Entry() {
			continue
		}
		rank := 0
		if n.ID == q {
			rank = 5
		}
		for i, k := range entryKeys(n) {
			switch {
			case slices.Contains(keys, k):
				if i > 0 && n.Kind == "section" {
					rank = max(rank, 1)
				} else {
					rank = max(rank, 4-min(i, 1))
				}
			case n.Kind == "artifact" && len([]rune(k)) >= 4 && strings.Contains(" "+norm(q)+" ", " "+k+" "):
				rank = max(rank, 2)
			default:
				for _, word := range want {
					if strings.Contains(" "+k+" ", " "+word+" ") {
						rank = max(rank, 1)
					}
				}
			}
		}
		if rank == 0 && !strings.Contains(strings.ToLower(n.Text), strings.ToLower(q)) {
			continue
		}
		seeds = append(seeds, Hit{ID: n.ID, Kind: n.Kind, Doc: n.Doc, Block: n.Block, Revision: n.Revision, Path: n.Path, Label: n.Label, Draft: n.Draft, Via: "markdown", rank: rank})
	}
	slices.SortStableFunc(seeds, func(a, b Hit) int {
		if a.rank != b.rank {
			return b.rank - a.rank
		}
		if a.Kind != b.Kind {
			return strings.Compare(a.Kind, b.Kind)
		}
		return len(a.Label) - len(b.Label)
	})
	if len(seeds) > limit {
		seeds = seeds[:limit]
	}
	selected := map[string]string{}
	for i, h := range seeds {
		if seeds[0].rank >= 2 && h.rank < seeds[0].rank {
			seeds = seeds[:i]
			break
		}
		selected[h.ID] = h.Label
	}
	for _, e := range d.Edges {
		if label, ok := selected[e.From]; ok {
			if n, ok := byID[e.To]; ok {
				blocks = append(blocks, Hit{ID: n.ID, Label: label, Kind: n.Kind, Doc: n.Doc, Block: n.Block, Revision: n.Revision, Path: n.Path, Draft: n.Draft, Via: "markdown"})
			}
		}
	}
	return mergeHits(seeds, blocks, limit)
}

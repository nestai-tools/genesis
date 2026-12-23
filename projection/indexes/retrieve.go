package indexes

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

type Hit struct {
	rank        int
	AssertionID string   `json:"assertion_id,omitempty"`
	Statements  []string `json:"-"`
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Doc         string   `json:"document_id,omitempty"`
	Block       int      `json:"block,omitempty"`
	Revision    int      `json:"revision,omitempty"`
	Path        string   `json:"path,omitempty"`
	Label       string   `json:"label"`
	Text        string   `json:"text,omitempty"`
	Draft       bool     `json:"draft"`
	Score       float64  `json:"score,omitempty"`
	Via         string   `json:"via"`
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
	if n.Kind != "artifact" && n.Kind != "section" {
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

// SearchProvider returns independent top lists, sorted by descending score.
// Implementations must scope both lists to the receipt and draft policy before
// applying the limit. The caller owns fusion, ranking and evidence resolution.
type SearchProvider interface {
	Candidates(context.Context, State, string, int, bool) (Candidates, error)
}

type Candidates struct {
	Lexical []Hit
	Vector  []Hit
}

// Retriever can be used with a different candidate provider without changing
// graph navigation, the ranking policy or the public result format.
type Retriever struct {
	Index SearchProvider
	Graph *Graph
}

func (r *Runtime) Search(ctx context.Context, s State, q string, limit int, draft bool) ([]Hit, error) {
	retriever := Retriever{Graph: r.graph}
	if r.vectors != nil {
		retriever.Index = r.vectors
	}
	return retriever.Search(ctx, s, q, limit, draft)
}

func (r Retriever) Search(ctx context.Context, s State, q string, limit int, draft bool) ([]Hit, error) {
	if strings.TrimSpace(q) == "" || limit < 1 || limit > 200 {
		return nil, fmt.Errorf("require a query and a limit 1..200")
	}
	var seeds []Hit
	var err error
	if r.Graph != nil {
		seeds, err = r.Graph.lookup(ctx, s, q, limit, draft)
		if err != nil {
			return nil, err
		}
	}
	// A full label, alias or UUID is unambiguous. A name inside a
	// question still needs evidence matching the rest of the question.
	if len(seeds) > 0 && seeds[0].rank >= 3 {
		best := seeds[0].rank
		seeds = slices.DeleteFunc(seeds, func(h Hit) bool { return h.rank < best })
	} else if r.Index != nil {
		found, e := r.Index.Candidates(ctx, s, q, max(50, limit), draft)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if e != nil && len(seeds) == 0 {
			return nil, e
		}
		seeds = rerank(q, found, seeds, draft)
	}
	seeds = uniqueHits(seeds, limit)
	if r.Graph == nil || len(seeds) == 0 {
		return seeds, nil
	}
	var anchors []Hit
	for _, h := range seeds {
		if h.Kind == "artifact" || h.Kind == "section" {
			anchors = append(anchors, h)
		}
	}
	if len(anchors) == 0 {
		return seeds, nil
	}
	related, err := r.Graph.expand(ctx, s, anchors, limit, draft)
	if err != nil {
		return nil, err
	}
	return mergeHits(seeds, related, limit), nil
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

// Lookup retains literal source and assertion matches even without databases.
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
		seeds = append(seeds, sourceHit(Hit{ID: n.ID, Kind: n.Kind, Doc: n.Doc, Block: n.Block, Revision: n.Revision, Path: n.Path, Label: n.Label, Draft: n.Draft, Via: "markdown", rank: rank}))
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
	seeds = uniqueHits(seeds, limit)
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

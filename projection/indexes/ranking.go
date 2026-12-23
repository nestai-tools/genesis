package indexes

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Collapse multiple claims about one block only after scoring them. A claim
// can locate evidence but must never become the text of that evidence.
func sourceHit(h Hit) Hit {
	if h.Kind == "assertion" {
		h.AssertionID = h.ID
		h.ID = fmt.Sprintf("block:%s:%d", h.Doc, h.Block)
		h.Kind, h.Label, h.Text = "block", "", ""
	}
	if h.Kind == "block" && h.Label == "" {
		h.Label = fmt.Sprintf("%s · %d", h.Doc, h.Block)
	}
	return h
}

// BM25 and cosine scores have different ranges. Normalize each list locally.
// Equal scores (including singleton lists) share one vote.
func relativeHits(list []Hit, weight float64) []Hit {
	if len(list) == 0 {
		return nil
	}
	top, bottom := list[0].Score, list[len(list)-1].Score
	out := slices.Clone(list)
	for i := range out {
		score := 1.0
		if top > bottom {
			score = (out[i].Score - bottom) / (top - bottom)
		}
		out[i].Score = score * weight
	}
	return out
}

func rerank(q string, c Candidates, graph []Hit, draft bool) []Hit {
	lexical, vector := 0.75, 0.25
	if len(c.Lexical) == 0 {
		vector = 1
	}
	if len(c.Vector) == 0 {
		lexical = 1
	}
	byID := make(map[string]Hit)
	for _, list := range [][]Hit{relativeHits(c.Lexical, lexical), relativeHits(c.Vector, vector), graph} {
		for _, h := range list {
			if h.Draft && !draft {
				continue
			}
			if h.Via == "graph" {
				h.Score = 0.15
				if h.Kind == "artifact" {
					h.Score = 0.35
					if h.rank >= 2 || len(strings.Fields(q)) == 1 {
						h.Score = 0.85
					}
				}
			}
			if old, ok := byID[h.ID]; ok {
				old.Score += h.Score
				old.Via = "hybrid"
				h = old
			}
			byID[h.ID] = h
		}
	}
	// Recheck the bounded candidate set for literal phrases and coverage
	// of distinct query terms. Repeating one token cannot earn extra credit.
	key := norm(q)
	terms := map[string]bool{}
	for _, w := range words(q) {
		terms[w] = true
	}
	out := make([]Hit, 0, len(byID))
	for _, h := range byID {
		if h.ID == q || key != "" && norm(h.Label) == key && (h.Kind == "artifact" || h.Kind == "section") {
			h.Score += 1
		}
		text := " " + norm(h.Label+" "+h.Text) + " "
		if key != "" && strings.Contains(text, " "+key+" ") {
			h.Score += 0.2
		}
		matches := 0
		for term := range terms {
			if strings.Contains(text, " "+term+" ") {
				matches++
			}
		}
		h.Score += 0.2 * float64(matches) / float64(max(1, len(terms)))
		out = append(out, h)
	}
	slices.SortFunc(out, func(a, b Hit) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), strings.Compare(a.ID, b.ID))
	})
	for i := range out {
		out[i] = sourceHit(out[i])
	}
	return out
}

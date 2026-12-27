package analysis

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type CheckWindow struct {
	Document  string   `json:"document_id"`
	First     int      `json:"first_block"`
	Last      int      `json:"last_block"`
	Artifacts []string `json:"artifacts"`
}

func (p *CheckPlan) Covers(doc, id string, block int) bool {
	if p.Mode != "adaptive" {
		return true
	}
	for _, w := range p.Windows {
		if w.Document == doc && block >= w.First && block <= w.Last && slices.Contains(w.Artifacts, id) {
			return true
		}
	}
	return false
}
func (p *CheckPlan) sectionCount(d CheckDocument) int {
	if p.Mode == "adaptive" {
		return 0
	}
	return len(d.Sections)
}

// A case-folded prefix tree scans the document once for all labels. A hint
// still requires Unicode letter/number boundaries on both sides.
type namesTree struct {
	children map[rune]*namesTree
	ids      []string
}

func foldRune(r rune) rune {
	if r < 128 {
		return unicode.ToUpper(r)
	}
	smallest := r
	for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
		smallest = min(smallest, next)
	}
	return smallest
}

const checkWindowBytes = 64000

func checkGroupSize(mode string, size int) int {
	if size != 0 {
		return size
	}
	if mode == "adaptive" {
		return 80
	}
	return 12
}

// Line wrapping in PDF and TeX is not part of a name. Keep the original
// text untouched for citation validation.
func flattenSpaces(s string) string { return strings.Join(strings.Fields(s), " ") }

func (p *CheckPlan) scan(ctx context.Context, n int) error {
	root := &namesTree{}
	for _, group := range p.Groups {
		for _, a := range group {
			for _, name := range append([]string{a.Label}, a.Aliases...) {
				node := root
				for _, c := range flattenSpaces(name) {
					r := foldRune(c)
					if node.children == nil {
						node.children = map[rune]*namesTree{}
					}
					if node.children[r] == nil {
						node.children[r] = &namesTree{}
					}
					node = node.children[r]
				}
				node.ids = append(node.ids, a.ID)
			}
		}
	}
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }
	return workers(ctx, len(p.Documents), n, func(ctx context.Context, i int) error {
		found := map[string][]int{}
		for _, b := range p.Documents[i].Blocks {
			if err := ctx.Err(); err != nil {
				return err
			}
			rs := []rune(flattenSpaces(b.Text))
			for start := range rs {
				if start > 0 && word(rs[start-1]) {
					continue
				}
				node := root
				for j := start; j < len(rs); j++ {
					node = node.children[foldRune(rs[j])]
					if node == nil {
						break
					}
					if j+1 < len(rs) && word(rs[j+1]) {
						continue
					}
					for _, id := range node.ids {
						hits := found[id]
						if len(hits) == 0 || hits[len(hits)-1] != b.ID {
							found[id] = append(hits, b.ID)
						}
					}
				}
			}
		}
		for g, group := range p.Groups {
			j := &p.Jobs[g*len(p.Documents)+i]
			j.Matches = map[string][]int{}
			for _, a := range group {
				if hits := found[a.ID]; len(hits) > 0 {
					j.Matches[a.ID] = hits
				}
			}
		}
		return nil
	})
}

// Source references already in the checked edition are useful even when
// the label differs from the original words. Do not query an external index.
type checkAnchor struct {
	doc   string
	block int
}

func (p *CheckPlan) rememberAnchors(g delta) {
	if p.anchors == nil {
		p.anchors = map[string][]checkAnchor{}
	}
	docs := map[string]*CheckDocument{}
	for i := range p.Documents {
		d := &p.Documents[i]
		docs[d.ID] = d
	}
	byProof := map[string]checkAnchor{}
	for _, e := range g.Evidence {
		d := docs[e.DocumentID]
		if d == nil || d.Revision != e.Revision || d.SourceSHA != e.SourceSHA {
			continue
		}
		i := sort.Search(len(d.addresses), func(i int) bool {
			b := d.addresses[i]
			return b.Fragment > e.Fragment || b.Fragment == e.Fragment && b.End > e.Start
		})
		if i >= len(d.addresses) {
			continue
		}
		b := d.addresses[i]
		if b.Fragment == e.Fragment && b.Start <= e.Start && e.End <= b.End && e.End > e.Start && e.End-b.Start <= len(d.Blocks[i].Text) && d.Blocks[i].Text[e.Start-b.Start:e.End-b.Start] == e.Quote {
			byProof[e.ID] = checkAnchor{d.ID, b.ID}
		}
	}
	remember := func(id, proof string) {
		if a, ok := byProof[proof]; ok {
			p.anchors[id] = append(p.anchors[id], a)
		}
	}
	for _, m := range g.Mentions {
		remember(m.Artifact, m.Evidence)
	}
	for _, a := range g.Assertions {
		remember(a.Subject, a.Evidence)
	}
	for _, r := range g.Relations {
		remember(r.Subject, r.Evidence)
		remember(r.Target, r.Evidence)
	}
}

// Index individual words by block to recall multiword concepts phrased
// differently in the source. Work across languages without a stop-word list.
type wordPostings map[string][]int

func terms(s string) []string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) })
	words = slices.DeleteFunc(words, func(w string) bool { return utf8.RuneCountInString(w) < 5 })
	slices.Sort(words)
	return slices.Compact(words)
}

func (posts wordPostings) include(label string, offsets []int, selected []bool) {
	words := terms(label)
	if len(words) == 0 {
		return
	}
	matches := map[int]int{}
	for _, word := range words {
		blocks := posts[word]
		if len(blocks) > max(4, (len(offsets)-1)/10) {
			continue
		}
		// Two different terms in the same block are a stronger hint than
		// terms occurring in completely different parts of a long window.
		last, count := -1, 0
		for _, id := range blocks {
			w := offsets[id]
			if selected[w] {
				continue
			}
			matches[id]++
			if w != last {
				last, count = w, 0
			}
			count++
			if matches[id] >= 2 || (count >= 3 && len(words) <= 3 && utf8.RuneCountInString(word) >= 9) {
				selected[w] = true
			}
		}
	}
}

func (p *CheckPlan) choose(ctx context.Context, n int) error {
	p.Mode = "adaptive"
	neighbors := map[string][]string{}
	for k := range p.knownRelations {
		neighbors[k.subject] = append(neighbors[k.subject], k.target)
		neighbors[k.target] = append(neighbors[k.target], k.subject)
	}
	// Route a complete contiguous passage to a group, so every submitted
	// quotation can be verified in the original text, including pronouns.
	for di, doc := range p.Documents {
		var windows []CheckWindow
		offsets := make([]int, len(doc.Blocks)+1)
		// Keep adjacent sections together up to the provider limit.
		sizes := map[int]int{}
		for _, sec := range doc.Sections {
			for _, b := range doc.Blocks[sec.First-1 : sec.Last] {
				sizes[sec.First] += len(b.Text)
			}
		}
		size := 0
		posts := wordPostings{}
		for i, b := range doc.Blocks {
			for _, word := range terms(b.Text) {
				posts[word] = append(posts[word], b.ID)
			}
			if i == 0 || size+len(b.Text) > checkWindowBytes || (sizes[b.ID] > 0 && size+sizes[b.ID] > checkWindowBytes && sizes[b.ID] <= checkWindowBytes) {
				windows = append(windows, CheckWindow{Document: doc.ID, First: b.ID})
				size = 0
			}
			size += len(b.Text)
			windows[len(windows)-1].Last = b.ID
			offsets[b.ID] = len(windows) - 1

		}
		if len(windows) == 0 {
			return fmt.Errorf("no blocks for %s", doc.ID)
		}
		type candidate struct {
			id       string
			selected []bool
		}
		var list []candidate
		for gi, group := range p.Groups {
			match := p.Jobs[gi*len(p.Documents)+di].Matches
			for _, a := range group {
				selected := make([]bool, len(windows))
				for _, b := range match[a.ID] {
					selected[offsets[b]] = true
				}
				for _, b := range p.anchors[a.ID] {
					if b.doc == doc.ID {
						if b.block < 1 || b.block >= len(offsets) {
							return fmt.Errorf("invalid citation for %s block %d", doc.ID, b.block)
						}
						selected[offsets[b.block]] = true
					}
				}
				posts.include(a.Label, offsets, selected)
				for _, alias := range a.Aliases {
					posts.include(alias, offsets, selected)
				}
				list = append(list, candidate{a.ID, selected})
			}
		}
		err := workers(ctx, len(list), n, func(ctx context.Context, i int) error {
			c := list[i]
			scores := make([]int, len(windows))
			ranks := make([]int, len(windows))
			for j := range ranks {
				ranks[j] = j
			}
			for _, other := range neighbors[c.id] {
				for _, b := range p.anchors[other] {
					if b.doc == doc.ID {
						if b.block < 1 || b.block >= len(offsets) {
							return fmt.Errorf("invalid related citation for %s block %d", doc.ID, b.block)
						}
						scores[offsets[b.block]]++
					}
				}
			}
			slices.SortStableFunc(ranks, func(a, b int) int { return cmp.Compare(scores[b], scores[a]) })
			// Widen close calls. Sample an unselected window deterministically for
			// every tenth pair to monitor the blind spots of targeted retrieval.
			keep := 2
			if len(ranks) > 2 && scores[ranks[1]] == scores[ranks[2]] {
				keep = 3
			}
			for _, j := range ranks[:min(len(ranks), keep)] {
				if scores[j] > 0 {
					c.selected[j] = true
				}
			}
			key := sha256.Sum256([]byte(doc.ID + "/" + c.id))
			if !slices.Contains(c.selected, true) || key[0] < 26 {
				start := int(binary.BigEndian.Uint32(key[1:5])) % len(ranks)
				for k := range ranks {
					w := (start + k) % len(ranks)
					if !c.selected[w] {
						c.selected[w] = true
						break
					}
				}
			}
			return ctx.Err()
		})
		if err != nil {
			return err
		}
		// With the same windows and group limit, selection can never
		// require more batches per window. If it saves no calls, include
		// every artifact for that window at the same batch count.
		// Compare with actual strict byte windows, without section padding.
		strict, used := 0, 0
		for i, b := range doc.Blocks {
			if i == 0 || used+len(b.Text) > checkWindowBytes {
				strict++
				used = 0
			}
			used += len(b.Text)
		}
		p.strictBatches += strict * len(p.Groups)
		firstBatch := len(p.Windows)
		complete := true
		for i, w := range windows {
			var ids []string
			for _, c := range list {
				if c.selected[i] {
					ids = append(ids, c.id)
				}
			}
			if len(ids) > (len(p.Groups)-1)*len(p.Groups[0]) {
				ids = ids[:0]
				for _, c := range list {
					ids = append(ids, c.id)
				}
			} else {
				complete = false
			}
			for group := range slices.Chunk(ids, len(p.Groups[0])) {
				w.Artifacts = group
				p.Windows = append(p.Windows, w)
			}
		}
		if len(p.Windows)-firstBatch >= strict*len(p.Groups) {
			// A section boundary must not make a short document more expensive.
			complete = true
			p.Windows = p.Windows[:firstBatch]
			for start := 0; start < len(doc.Blocks); {
				i, n := start, 0
				for i < len(doc.Blocks) && (i == start || n+len(doc.Blocks[i].Text) <= checkWindowBytes) {
					n += len(doc.Blocks[i].Text)
					i++
				}
				for _, group := range p.Groups {
					w := CheckWindow{Document: doc.ID, First: start + 1, Last: i}
					for _, a := range group {
						w.Artifacts = append(w.Artifacts, a.ID)
					}
					p.Windows = append(p.Windows, w)
				}
				start = i
			}
		}
		if complete {
			p.FullDocuments = append(p.FullDocuments, doc.ID)
		}
	}
	return nil
}

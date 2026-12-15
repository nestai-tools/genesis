package analysis

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/nestai-tools/genesis/projection"
)

// Only the numbered text and its context are sent to the model. The address
// used in the answer always comes from the same verified source revision.
type passage struct {
	Number                    int      `json:"number"`
	Document                  string   `json:"document_id"`
	Section                   string   `json:"section"`
	Block                     int      `json:"block"`
	Text                      string   `json:"text"`
	Facts                     []string `json:"facts,omitempty"`
	path, sha                 string
	revision, fragment, start int
}

type passageKey struct {
	path  string
	block int
}

func (v *View) catalogLabels() []string {
	var labels []string
	size := 0
	for _, n := range v.Entities {
		if !slices.ContainsFunc(v.Rows[n.ID], func(f Fact) bool { return !f.Source.Archived }) {
			continue
		}
		label := n.Type + " · " + n.Label
		size += len(label)
		if size > 32000 {
			break
		}
		labels = append(labels, label)
	}
	return labels
}

// Expand accepted hits only inside their own sections. This lets a question
// about a poem reach its other verses and the speaker's introduction.
func (v *View) passagesFor(query string, facts map[passageKey][]string) [][]passage {
	matches, sections := v.find(query, "", true)
	q := normalizeQuery(query)
	paths := map[string]bool{}
	scores := map[passageKey]int{}
	for _, s := range sections {
		paths[s.Path] = true
	}
	for _, n := range matches {
		// A phrase from one fact about a frequent character must not pull
		// in every unrelated scene involving that character.
		named := n.ID == q || strings.Contains(normalizeQuery(n.Label), q) ||
			slices.ContainsFunc(n.Aliases, func(alias string) bool { return strings.Contains(normalizeQuery(alias), q) })
		described := strings.Contains(normalizeQuery(n.Description), q)
		for _, f := range v.Rows[n.ID] {
			c := f.Source
			if c.Archived {
				continue
			}
			direct := strings.Contains(normalizeQuery(f.Predicate+" "+f.Value+" "+c.Quote), q)
			if !named && !described && !direct {
				continue
			}
			paths[c.Path] = true
			key := passageKey{c.Path, c.Block}
			statement := v.statement(f)
			if !slices.Contains(facts[key], statement) && len(facts[key]) < 4 {
				facts[key] = append(facts[key], statement)
			}
			score := 10
			if f.Kind != "mention" {
				score += 2
			}
			if direct {
				score += 5
			}
			scores[key] = max(scores[key], score)
			for _, near := range []int{c.Block - 1, c.Block + 1} {
				neighbor := passageKey{c.Path, near}
				scores[neighbor] = max(scores[neighbor], 4)
			}
		}
	}
	byDoc := map[string][]passage{}
	for path := range paths {
		for _, b := range v.passages[path] {
			if blank(b.Text) {
				continue
			}
			key := passageKey{path, b.Block}
			if strings.Contains(normalizeQuery(b.Text), q) {
				scores[key] += 6
			}
			byDoc[b.Document] = append(byDoc[b.Document], b)
		}
	}
	var docs []string
	for doc := range byDoc {
		docs = append(docs, doc)
	}
	slices.Sort(docs)
	var queues [][]passage
	for _, doc := range docs {
		blocks := byDoc[doc]
		slices.SortFunc(blocks, func(a, b passage) int {
			return cmp.Or(cmp.Compare(scores[passageKey{b.path, b.Block}], scores[passageKey{a.path, a.Block}]), cmp.Compare(a.Block, b.Block))
		})
		queues = append(queues, blocks)
	}
	return queues
}

// Round-robin across terms AND documents. Deduplicate overlapping results and
// budget the actual JSON array, skipping oversized blocks without cutting text.
func (v *View) selectPassages(queries []string, budget int) ([]passage, int, int) {
	facts := map[passageKey][]string{}
	var queues [][]passage
	for _, q := range queries {
		queues = append(queues, v.passagesFor(q, facts)...)
	}
	seen := map[passageKey]bool{}
	var out []passage
	size := 2 // brackets
	for {
		remaining := false
		for i, queue := range queues {
			for len(queue) > 0 {
				p := queue[0]
				queue = queue[1:]
				key := passageKey{p.path, p.Block}
				if seen[key] {
					continue
				}
				seen[key] = true
				p.Number = len(out) + 1
				p.Facts = facts[key]
				data, _ := json.Marshal(p)
				extra := utf8.RuneCount(data)
				if len(out) > 0 {
					extra++
				}
				if (size+extra+3)/4 > budget {
					continue
				}
				size += extra
				out = append(out, p)
				break
			}
			queues[i] = queue
			remaining = remaining || len(queue) > 0
		}
		if !remaining {
			break
		}
	}
	tokens := 0
	if len(out) > 0 {
		data, _ := json.Marshal(out)
		tokens = projection.Tokens(string(data))
	}
	return out, tokens, len(seen) - len(out)
}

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
	Workspace                 string            `json:"workspace,omitempty"`
	WorkspaceID               string            `json:"workspace_id,omitempty"`
	Number                    int               `json:"number"`
	Document                  string            `json:"document_id"`
	Section                   string            `json:"section"`
	Block                     int               `json:"block"`
	Text                      string            `json:"text"`
	Facts                     []string          `json:"facts,omitempty"`
	participants              map[string]string // approved artifact IDs and labels in this source block
	page                      int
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
	namedIDs := map[string]bool{}
	for _, n := range matches {
		// A phrase from one fact about a frequent character must not pull
		// in every unrelated scene involving that character.
		named := n.ID == q || strings.Contains(normalizeQuery(n.Label), q) ||
			slices.ContainsFunc(n.Aliases, func(alias string) bool { return strings.Contains(normalizeQuery(alias), q) })
		described := strings.Contains(normalizeQuery(n.Description), q)
		namedIDs[n.ID] = named || described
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
	for _, h := range v.reviewHints {
		hit := strings.Contains(normalizeQuery(h.statement), q)
		if !hit && !slices.ContainsFunc(h.artifacts, func(id string) bool { return namedIDs[id] }) {
			continue
		}
		score := 18
		if hit {
			score += 5
		}
		if h.kind == "conflict" || h.kind == "ambiguous" {
			score += 2
		}
		for _, c := range h.sources {
			paths[c.Path] = true
			k := passageKey{c.Path, c.Block}
			scores[k] = max(scores[k], score)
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

const maxAskBudget = 12000

type passageSelection struct {
	queues [][]passage
	facts  map[passageKey][]string
}

func (v *View) preparePassages(queries []string) passageSelection {
	s := passageSelection{facts: map[passageKey][]string{}}
	if len(v.retrieved) > 0 {
		s.queues = append(s.queues, rankRetrieved(v.retrieved, queries))
	}
	for _, q := range queries {
		s.queues = append(s.queues, v.passagesFor(q, s.facts)...)
	}
	return s
}

// A block can be reached directly, via a section and through several cards.
// Count each planned phrase once, preserving retrieval order for ties.
func rankRetrieved(blocks []passage, queries []string) []passage {
	scores := map[passageKey]int{}
	var result []passage
	for _, b := range blocks {
		key := passageKey{b.path, b.Block}
		if _, ok := scores[key]; ok {
			continue
		}
		text := normalizeQuery(b.Text)
		score := 0
		for _, q := range queries {
			if strings.Contains(text, normalizeQuery(q)) {
				score++
			}
		}
		scores[key] = score
		result = append(result, b)
	}
	slices.SortStableFunc(result, func(a, b passage) int {
		return cmp.Compare(scores[passageKey{b.path, b.Block}], scores[passageKey{a.path, a.Block}])
	})
	return result
}

// Estimate a useful ceiling from the plan and the documents it matched.
// Reserve room for the first complete result in each queue, including its
// metadata. A large block that could fit the old ceiling should still fit.
func (scope questionScope) askBudget(plans []passageSelection, terms int) int {
	documents, firstCost := 0, 1
	for i, plan := range plans {
		docs := map[string]bool{}
		seen := map[passageKey]bool{}
		for _, queue := range plan.queues {
			if len(queue) == 0 {
				continue
			}
			b := queue[0]
			k := passageKey{b.path, b.Block}
			if seen[k] {
				continue
			}
			seen[k] = true
			docs[b.Document] = true
			b.Number = len(seen)
			b.Facts = plan.facts[k]
			b.Workspace, b.WorkspaceID = scope[i].member.Name, scope[i].member.WorkspaceID
			data, _ := json.Marshal(b)
			firstCost += projection.Tokens(string(data) + ",")
			if firstCost >= maxAskBudget {
				return maxAskBudget
			}
		}
		documents += len(docs)
	}
	target := 2400 + 600*max(0, terms-1) + 1200*max(0, documents-1)
	return min(maxAskBudget, max(target, firstCost))
}

// Round-robin across terms AND documents. Deduplicate overlapping results and
// budget the actual JSON array, skipping oversized blocks without cutting text.
func (s passageSelection) selectPassages(budget int) ([]passage, int, int) {
	queues := slices.Clone(s.queues)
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
				p.Facts = s.facts[key]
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

type reviewContext struct {
	id, kind, statement string
	artifacts           []string
	sources             []*Citation
}

func (v *View) prepareReviewHints() {
	add := func(id, kind, text string, artifacts []string, sources ...*Citation) {
		v.reviewHints = append(v.reviewHints, reviewContext{id, kind, strings.Join(strings.Fields(text), " "), artifacts, sources})
	}
	if v.Reconcile != nil {
		for _, c := range v.Reconcile.Cases {
			kind := current(c.History).Decision
			if kind == "unrelated" {
				continue
			}
			add(c.ID, kind, v.caseText(c), []string{c.Subject}, v.Compared[c.Left].Source, v.Compared[c.Right].Source)
		}
	}
	for _, n := range v.Entities {
		for _, f := range v.Inferred[n.ID] {
			if n.ID == f.Subject {
				add(f.ID, f.Kind, strings.TrimPrefix(v.statement(f), "[inferred] "), []string{f.Subject, f.Target}, f.Sources...)
			}
		}
	}
	events := map[string]Event{}
	for _, e := range v.Events {
		events[e.ID] = e
		add(e.ID, "temporal", v.eventText(e), []string{e.Artifact}, e.Source)
	}
	for _, l := range v.TimeLinks {
		a, b := events[l.From], events[l.To]
		add(l.ID, "temporal", v.eventText(a)+" → "+l.Kind+" → "+v.eventText(b), []string{a.Artifact, b.Artifact}, a.Source, b.Source, l.Source)
	}
	if v.TemporalDiscovery != nil {
		for _, f := range v.TemporalDiscovery.Findings {
			if !accepted(f.History) {
				continue
			}
			var citations []*Citation
			var names []string
			for _, id := range f.Events {
				citations = append(citations, events[id].Source)
				names = append(names, v.eventText(events[id]))
			}
			add(f.ID, "temporal", "[Temporal Discovery] "+f.String()+" · "+f.Reason+" · "+strings.Join(names, " / "), f.Artifacts, citations...)
		}
	}
}

type inferenceHint struct {
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	Statement string `json:"statement"`
	Sources   []int  `json:"sources"`
	citations []askCitation
}

// Only offer a conclusion when every original block fits the same budget.
func (v *View) inferenceHints(blocks []passage, tokens, budget int) ([]inferenceHint, int) {
	if len(v.reviewHints) == 0 {
		return nil, tokens
	}
	numbers := map[passageKey]int{}
	for _, b := range blocks {
		numbers[passageKey{b.path, b.Block}] = b.Number
	}
	var hints []inferenceHint
	for _, f := range v.reviewHints {
		h := inferenceHint{ID: f.id, Kind: f.kind, Statement: f.statement}
		for _, c := range f.sources {
			i := numbers[passageKey{c.Path, c.Block}]
			if i == 0 {
				break
			}
			h.Sources = append(h.Sources, i)
			h.citations = append(h.citations, askCitation{i, c.Quote})
		}
		if len(h.Sources) != len(f.sources) {
			continue
		}
		data, _ := json.Marshal(h)
		cost := projection.Tokens(string(data) + ",")
		if len(hints) == 0 {
			cost += 1
		}
		if tokens+cost > budget {
			continue
		}
		hints = append(hints, h)
		tokens += cost
	}
	return hints, tokens
}

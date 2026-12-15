package analysis

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/nestai-tools/genesis/projection"
)

type NavigationOptions struct {
	Query, ID, Type              string
	Depth, Limit, Offset, Budget int
}

type Navigation struct {
	Snapshot string         `json:"snapshot_sha256"`
	Entity   *Entity        `json:"artifact,omitempty"`
	Matches  []Entity       `json:"matches,omitempty"`
	Sections []TopicSection `json:"sections,omitempty"`
	Items    []Item         `json:"items,omitempty"`
	Total    int            `json:"total"`
	Offset   int            `json:"offset"`
	More     bool           `json:"more"`
	Context  *Packet        `json:"context,omitempty"`
}

type Item struct {
	Fact
	Text  string `json:"text"`
	Depth int    `json:"depth,omitempty"`
}
type Packet struct {
	Content   string `json:"content"`
	Estimator string `json:"estimator"`
	Budget    int    `json:"budget"`
	Tokens    int    `json:"estimated_tokens"`
	Included  int    `json:"included_artifacts"`
	Omitted   int    `json:"omitted_artifacts"`
	Evidence  int    `json:"included_evidence"`
	Unread    int    `json:"omitted_evidence"`
}

// Navigate reads one consistent accepted snapshot. It never writes a projection
// or invokes a model. An agent may safely request successive pages by snapshot.
func Navigate(ctx context.Context, root, action string, opt NavigationOptions) (Navigation, error) {
	var out Navigation
	if opt.Offset < 0 || opt.Limit < 0 || opt.Depth < 0 || opt.Budget < 0 {
		return out, fmt.Errorf("invalid navigation limits")
	}
	if opt.Limit == 0 {
		opt.Limit = 20
	}
	if opt.Depth == 0 {
		opt.Depth = 1
	}
	if opt.Budget == 0 {
		opt.Budget = 4000
	}
	if (action == "search" || action == "context") && blank(opt.Query) {
		return out, fmt.Errorf("query is required")
	}
	v, err := KnowledgeView(ctx, root)
	if err != nil {
		return out, err
	}
	out.Snapshot = v.Snapshot
	out.Offset = opt.Offset
	bounds := func(total int) (int, int) {
		out.Total = total
		first := min(total, opt.Offset)
		end := first + min(total-first, opt.Limit)
		out.More = end < total
		return first, end
	}
	switch action {
	case "search", "context":
		matches, sections := v.find(opt.Query, opt.Type, action == "context")
		if action == "context" {
			out.Total = len(matches)
			out.Context = v.packet(matches, opt.Query, opt.Budget)
			out.More = out.Context.Omitted > 0 || out.Context.Unread > 0
			return out, nil
		}
		start, end := bounds(len(matches) + len(sections))
		out.Matches = matches[min(len(matches), start):min(end, len(matches))]
		out.Sections = sections[max(0, start-len(matches)):max(0, end-len(matches))]
	case "artifact", "timeline", "relations":
		n, ok := v.ByID[opt.ID]
		if !ok {
			return out, fmt.Errorf("unknown accepted artifact %q, use genesis search", opt.ID)
		}
		out.Entity = &n
		var items []Item
		switch action {
		case "relations":
			items = v.traverse(opt.ID, opt.Depth)
		default:
			for _, f := range v.Rows[opt.ID] {
				if action == "artifact" && f.Kind != "assertion" {
					continue
				}
				items = append(items, Item{Fact: f, Text: v.statement(f)})
			}
		}
		start, end := bounds(len(items))
		out.Items = items[start:end]
	default:
		return out, fmt.Errorf("unknown navigation action %q", action)
	}
	return out, nil
}

func normalizeQuery(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// Prefer names over incidental hits in a quote. Stable ties preserve the
// alphabetical ordering and keep distinct namesakes visible together.
func (v *View) find(query, kind string, focus bool) ([]Entity, []TopicSection) {
	q := normalizeQuery(query)
	var matches []Entity
	scores := map[string]int{}
	var sections []TopicSection
	for _, s := range v.Sections {
		if strings.Contains(normalizeQuery(s.Title+" "+strings.Join(s.Topics, " ")), q) {
			if kind == "" {
				sections = append(sections, s)
			}
			if focus {
				for _, id := range s.Entities {
					scores[id] = 1
				}
			}
		}
	}
	for _, n := range v.Entities {
		if kind != "" && !strings.EqualFold(kind, n.Type) {
			continue
		}
		score := scores[n.ID]
		for _, label := range append([]string{n.Label}, n.Aliases...) {
			text := normalizeQuery(label)
			switch {
			case q == n.ID:
				score = 100
			case q == text:
				score = max(score, 90)
			case strings.HasPrefix(text, q):
				score = max(score, 80)
			case strings.Contains(text, q):
				score = max(score, 70)
			}
		}
		if score < 70 {
			if strings.Contains(normalizeQuery(n.Description), q) {
				score = 40
			}
			for _, f := range v.Rows[n.ID] {
				if strings.Contains(normalizeQuery(f.Predicate+" "+f.Value), q) {
					score = max(score, 30)
				}
				if strings.Contains(normalizeQuery(f.Source.Quote), q) {
					score = max(score, 10)
				}
			}
		}
		if score > 0 {
			scores[n.ID] = score
			matches = append(matches, n)
		}
	}
	slices.SortStableFunc(matches, func(a, b Entity) int { return cmp.Compare(scores[b.ID], scores[a.ID]) })
	// A matching name takes precedence over everything that merely occurs
	// in the same section. Search still exposes related passages separately.
	if focus && len(matches) > 0 {
		cutoff := 1
		switch best := scores[matches[0].ID]; {
		case best >= 90:
			cutoff = best
		case best >= 70:
			cutoff = 70
		case best >= 10:
			cutoff = 10
		}
		if i := slices.IndexFunc(matches, func(n Entity) bool { return scores[n.ID] < cutoff }); i >= 0 {
			matches = matches[:i]
		}
	}
	return matches, sections
}

func (v *View) traverse(id string, depth int) []Item {
	visited := map[string]bool{id: true}
	edges := map[string]bool{}
	frontier := []string{id}
	var result []Item
	for level := 1; level <= depth && len(frontier) > 0; level++ {
		var next []string
		for _, node := range frontier {
			for _, f := range v.Rows[node] {
				if f.Kind != "relation" || edges[f.ID] {
					continue
				}
				edges[f.ID] = true
				result = append(result, Item{Fact: f, Depth: level, Text: v.statement(f)})
				for _, other := range []string{f.Subject, f.Target} {
					if !visited[other] {
						next = append(next, other)
						visited[other] = true
					}
				}
			}
		}
		frontier = next
	}
	return result
}

// Pack one complete quote at a time. Never trim away an address to make a
// statement fit. The limit covers exactly the returned Markdown, not JSON.
func (v *View) packet(matches []Entity, query string, budget int) *Packet {
	p := &Packet{Estimator: projection.Estimator, Budget: budget}
	var b strings.Builder
	used := 0
	appendText := func(text string) bool {
		cost := utf8.RuneCountInString(text)
		if (used+cost+3)/4 > budget {
			return false
		}
		used += cost
		b.WriteString(text)
		return true
	}
	q := normalizeQuery(query)
	priority := map[string]int{"assertion": 3, "relation": 2, "mention": 1}
	rank := func(f Fact) int {
		score := priority[f.Kind]
		if strings.Contains(normalizeQuery(f.Predicate+" "+f.Value+" "+f.Source.Quote), q) {
			score += 4
		}
		if f.Source.Archived {
			score -= 10
		}
		return score
	}
	available, seen := map[string]bool{}, map[string]bool{}
	reviewed := map[IdentityNote]bool{}
	var remaining [][]Fact
	add := func(f Fact, summary string) bool {
		c := f.Source
		if seen[c.ID] {
			return false
		}
		quote := "    " + strings.ReplaceAll(c.Quote, "\n", "\n    ")
		s := fmt.Sprintf("%s- %s · %s\n\n%s\n\n", summary, plain(v.statement(f)), c.address(""), quote)
		if !appendText(s) {
			return false
		}
		seen[c.ID] = true
		return true
	}
	for _, n := range matches {
		rows := slices.Clone(v.Rows[n.ID])
		scores := map[string]int{}
		for _, f := range rows {
			available[f.Source.ID] = true
			scores[f.ID] = rank(f)
		}
		slices.SortStableFunc(rows, func(a, b Fact) int { return cmp.Compare(scores[b.ID], scores[a.ID]) })
		n.Reviews = slices.DeleteFunc(slices.Clone(n.Reviews), func(r IdentityNote) bool { return reviewed[r] })
		summary := v.summary(n, "")
		included := false
		for _, f := range rows {
			if add(f, summary) {
				included = true
				break
			}
		}
		if !included && !appendText(summary) {
			continue
		}
		p.Included++
		for _, r := range n.Reviews {
			reviewed[r] = true
		}
		remaining = append(remaining, rows)
	}
	for i := 0; len(remaining) > 0; i++ {
		next := remaining[:0]
		for _, rows := range remaining {
			if i < len(rows) {
				add(rows[i], "")
				next = append(next, rows)
			}
		}
		remaining = next
	}
	p.Content = b.String()
	p.Tokens = projection.Tokens(p.Content)
	p.Omitted = len(matches) - p.Included
	p.Evidence = len(seen)
	p.Unread = len(available) - len(seen)
	return p
}

package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Each lookup produces a queue. Interleaving them keeps the first character
// or document in a comparison from occupying the entire source budget.
func (r *researchSession) collect(ctx context.Context, actions []ResearchAction) error {
	start := len(r.out.Trace)
	var queues [][]passage
	for _, a := range actions {
		if err := ctx.Err(); err != nil {
			return err
		}
		a.Query = strings.TrimSpace(a.Query)
		if blank(a.Query) {
			return fmt.Errorf("empty research query")
		}
		key := ResearchAction{a.Tool, normalizeQuery(a.Query)}
		if r.attempted[key] {
			continue
		}
		r.attempted[key] = true
		step := ResearchStep{ResearchAction: a, Round: r.out.Rounds + 1, Via: "markdown"}
		candidates, err := r.lookup(ctx, &step)
		if err != nil {
			return err
		}
		r.out.Trace = append(r.out.Trace, step)
		queues = append(queues, candidates)
	}
	if len(queues) == 0 {
		r.out.Stop = "repeated_actions"
		return nil
	}
	r.out.Rounds++
	size := 2
	for i, b := range r.blocks {
		raw, _ := json.Marshal(b)
		size += utf8.RuneCount(raw)
		if i > 0 {
			size++
		}
	}
	// Keep a share for new information in later rounds. A single large
	// first passage may use the full budget if that is the only way it fits.
	limit := r.out.Budget
	if r.out.Rounds < r.out.MaxRounds {
		limit = (limit / 2) + (limit/2)/(r.out.MaxRounds-1)*(r.out.Rounds-1)
	}
	blocked := false
	for more := true; more; {
		more = false
		for i, q := range queues {
			step := &r.out.Trace[start+i]
			for len(q) > 0 {
				b := q[0]
				q = q[1:]
				k := passageKey{b.path, b.Block}
				if n := r.selected[k]; n > 0 {
					if (step.Tool == "read_section" || len(step.Sources) < 5) && !slices.Contains(step.Sources, n) {
						step.Sources = append(step.Sources, n)
					}
					continue
				}
				// Leave room for follow-up questions. Explicit section reads can
				// use all remaining space. Never slice through an evidence block.
				if len(step.Sources) >= 5 && step.Tool != "read_section" {
					r.omitted[k] = true
					continue
				}
				b.Number = len(r.blocks) + 1
				raw, _ := json.Marshal(b)
				extra := utf8.RuneCount(raw)
				if len(r.blocks) > 0 {
					extra++
				}
				cost := (size + extra + 3) / 4
				if cost > r.out.Budget || len(r.blocks) > 0 && cost > limit {
					r.omitted[k] = true
					blocked = blocked || cost > r.out.Budget
					continue
				}
				size += extra
				r.blocks = append(r.blocks, b)
				r.selected[k] = b.Number
				delete(r.omitted, k)
				step.Sources = append(step.Sources, b.Number)
				more = true
				break
			}
			queues[i] = q
		}
	}
	if err := verifyPassages(r.root, r.blocks); err != nil {
		return err
	}
	r.out.Included, r.out.Omitted = len(r.blocks), len(r.omitted)
	if len(r.blocks) > 0 {
		r.hints, r.out.Tokens = r.v.inferenceHints(r.blocks, (size+3)/4, limit)
	}
	if blocked && (r.out.Tokens >= r.out.Budget || r.out.Budget < 2) {
		r.out.Stop = "budget"
	}
	return ctx.Err()
}

func (r *researchSession) lookup(ctx context.Context, s *ResearchStep) ([]passage, error) {
	v := r.v
	q := s.Query
	if s.Tool == "read_section" || s.Tool == "expand" {
		// Resolve only in-memory addresses of current accepted sources. The
		// model has no filesystem operation, including for a supplied path.
		n, err := strconv.Atoi(q)
		if err != nil || n < 1 || n > len(r.blocks) {
			if s.Tool == "read_section" {
				return v.passages[q], nil
			}
			return nil, nil
		}
		b := r.blocks[n-1]
		section := v.passages[b.path]
		if s.Tool == "read_section" {
			return section, nil
		}
		var result []passage
		for _, delta := range []int{-1, 1, -2, 2} {
			if near, ok := r.byKey[passageKey{b.path, b.Block + delta}]; ok {
				result = append(result, near)
			}
		}
		return result, nil
	}
	if s.Tool == "retrieve" {
		v.retrieved = nil
		via, err := v.retrievePassages(ctx, r.root, q)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err == nil && len(v.retrieved) > 0 {
			s.Via = via
			return v.retrieved, nil
		}
		// With unavailable indexes, the same term still has local coverage.
	}
	matches, sections := v.find(q, "", true)
	for _, n := range matches[:min(6, len(matches))] {
		s.Matches = append(s.Matches, n.Label+" · "+n.ID)
	}
	for _, sec := range sections[:min(3, len(sections))] {
		s.Matches = append(s.Matches, sec.Title+" · "+sec.Path)
	}
	var queues [][]passage
	facts := map[passageKey][]string{}
	if s.Tool == "search" || s.Tool == "retrieve" {
		queues = v.passagesFor(q, facts)
		var literal []passage
		term := normalizeQuery(q)
		for _, sec := range v.Sections {
			for _, b := range v.passages[sec.Path] {
				if strings.Contains(normalizeQuery(b.Text), term) {
					literal = append(literal, b)
				}
			}
		}
		if len(literal) > 0 {
			queues = append(queues, literal)
		}
	} else {
		// Traverse accepted connections. Attach facts only as navigation hints;
		// the referenced passage must be independently present in the snapshot.
		for _, n := range matches[:min(len(matches), 6)] {
			var queue []passage
			add := func(c *Citation, text string) {
				if c == nil || c.Archived {
					return
				}
				k := passageKey{c.Path, c.Block}
				b, ok := r.byKey[k]
				if !ok || b.revision != c.Revision {
					return
				}
				if len(facts[k]) < 4 && !slices.Contains(facts[k], text) {
					facts[k] = append(facts[k], text)
				}
				queue = append(queue, b)
			}
			for _, h := range v.reviewHints {
				if h.subject != n.ID && h.target != n.ID {
					continue
				}
				if (s.Tool == "timeline" && h.kind == "temporal") || (s.Tool == "compare" && h.kind != "temporal" && h.kind != "inferred") || (s.Tool == "relations" && h.kind == "inferred") {
					for _, c := range h.sources {
						add(c, "["+h.kind+"] "+h.statement)
					}
				}
			}
			if len(queue) > 0 {
				queues = append(queues, queue)
			}
			byDoc := map[string][]passage{}
			var docs []string
			for _, f := range v.Rows[n.ID] {
				if s.Tool == "relations" && f.Kind != "relation" || s.Tool == "artifact" && f.Kind != "assertion" || s.Tool == "compare" && f.Kind == "mention" {
					continue
				}
				queue = nil
				add(f.Source, v.statement(f))
				if len(queue) > 0 && s.Tool == "relations" && len(s.Matches) < 12 {
					other := f.Target
					if other == n.ID {
						other = f.Subject
					}
					edge := v.statement(f) + " · " + other
					if !slices.Contains(s.Matches, edge) {
						s.Matches = append(s.Matches, edge)
					}
				}
				if len(queue) > 0 {
					doc := queue[0].Document
					if len(byDoc[doc]) == 0 {
						docs = append(docs, doc)
					}
					byDoc[doc] = append(byDoc[doc], queue[0])
				}
			}
			for _, doc := range docs {
				queues = append(queues, byDoc[doc])
			}
		}
	}
	var out []passage
	seen := map[passageKey]bool{}
	for i := 0; ; i++ {
		more := false
		for _, q := range queues {
			if i >= len(q) {
				continue
			}
			more = true
			b := q[i]
			k := passageKey{b.path, b.Block}
			if seen[k] {
				continue
			}
			seen[k] = true
			b.Facts = facts[k]
			out = append(out, b)
		}
		if !more {
			break
		}
	}
	return out, nil
}

package instance

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/nestai-tools/genesis/projection"
)

// GraphSource is a whole, addressable element of a pinned graph view.
// Provenance and IDs are assigned locally, never by the answering model.
type GraphSource struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Text string `json:"text"`
	Provenance
}

type GraphContext struct {
	View    string        `json:"view"`
	Sources []GraphSource `json:"sources"`
	Budget  int           `json:"budget"`
	Tokens  int           `json:"estimated_tokens"`
	Omitted int           `json:"omitted"`
}

type GraphCitation struct {
	ID    string `json:"id"`
	Quote string `json:"quote"`
	Provenance
}
type GraphClaim struct {
	Text      string          `json:"text"`
	Citations []GraphCitation `json:"citations"`
}

func (e Engine) graphs(s *State) (Graph, Graph, error) {
	p, err := projection.OpenPinned(e.publicationRoot(), s.Release)
	if err != nil {
		return Graph{}, Graph{}, err
	}
	base, err := PublishedGraph(p)
	if err != nil {
		return Graph{}, Graph{}, err
	}
	extra := emptyGraph("extension")
	if s.Extension != nil {
		extra = *s.Extension
	}
	if blocked := extra.conflicts(base); len(blocked) > 0 {
		return Graph{}, Graph{}, fmt.Errorf("invalid instance graph references: %v", blocked)
	}
	return base, extra, nil
}

func graphPacket(g Graph, q Request) (*GraphContext, error) {
	budget := q.Budget
	if budget == 0 {
		budget = 12000
	}
	p := &GraphContext{View: g.View, Budget: budget, Sources: []GraphSource{}}
	targets := map[string]bool{}
	for _, id := range q.Targets {
		targets[id] = true
	}
	scores := map[string]int{}
	nodes := map[string]Node{}
	neighbors := map[string]bool{}
	var items []GraphSource
	query := strings.ToLower(q.Query)
	words := strings.FieldsFunc(query, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	score := func(text string) int {
		text = strings.ToLower(text)
		points := 0
		for _, w := range words {
			if len([]rune(w)) < 3 {
				continue
			}
			if strings.Contains(text, w) {
				points += 10
			} else if r := []rune(w); len(r) > 4 && strings.Contains(text, string(r[:len(r)-1])) {
				points += 4
			}
		}
		return points
	}
	for _, n := range g.Nodes {
		nodes[n.ID] = n
		text := strings.Join(append([]string{n.Label}, n.Aliases...), " · ")
		scores[n.ID] = 4*score(text) + score(n.Description)
		if targets[n.ID] {
			scores[n.ID] += 1 << 20
		}
	}
	for id := range targets {
		if nodes[id].ID == "" && !slices.Contains(g.BaseRefs, id) {
			return nil, fmt.Errorf("unknown target %q in %s view", id, g.View)
		}
	}
	// One hop around explicit targets. Propagate relevance only once so an
	// ordering of edges cannot expand a narrow search into an entire graph.
	adjacent := map[string]int{}
	for _, r := range g.Edges {
		if len(targets) > 0 && !targets[r.From] && !targets[r.To] {
			continue
		}
		neighbors[r.From], neighbors[r.To] = true, true
		rank := max(scores[r.From], scores[r.To])
		adjacent[r.From] = max(adjacent[r.From], rank/2)
		adjacent[r.To] = max(adjacent[r.To], rank/2)
		scores[r.ID] = rank + score(r.Predicate)
		text := r.From + " → " + r.Predicate + " → " + r.To
		if len(r.Properties) > 0 {
			text += " " + compact(r.Properties)
		}
		if r.Source != nil {
			text += " " + compact(r.Source)
		}
		if len(r.Sources) > 0 {
			text += " " + compact(r.Sources)
		}
		items = append(items, GraphSource{r.ID, "edge", text, r.Provenance})
	}
	for _, n := range g.Nodes {
		if len(targets) > 0 && !targets[n.ID] && !neighbors[n.ID] {
			continue
		}
		scores[n.ID] = max(scores[n.ID], adjacent[n.ID]) + 1
		text := strings.TrimSpace(n.Label + " · " + n.Type + " " + n.Description)
		if len(n.Aliases) > 0 {
			text += " · " + strings.Join(n.Aliases, ", ")
		}
		if len(n.Properties) > 0 {
			text += " " + compact(n.Properties)
		}
		if len(n.Metadata) > 0 {
			text += " " + compact(n.Metadata)
		}
		items = append(items, GraphSource{n.ID, "node", text, n.Provenance})
	}
	for _, a := range g.Annotations {
		if len(targets) > 0 && !targets[a.Target] && !neighbors[a.Target] {
			continue
		}
		scores[a.ID] = scores[a.Target] + score(a.Key+" "+a.Value)
		items = append(items, GraphSource{a.ID, "annotation", a.Target + " · " + a.Key + " · " + a.Value, a.Provenance})
	}
	slices.SortStableFunc(items, func(a, b GraphSource) int { return cmp.Compare(scores[b.ID], scores[a.ID]) })
	for _, item := range items {
		cost := projection.Tokens(compact(item)) + 1
		if p.Tokens+cost > budget {
			if targets[item.ID] {
				return nil, fmt.Errorf("increase budget for target %s", item.ID)
			}
			p.Omitted++
			continue
		}
		p.Sources = append(p.Sources, item)
		p.Tokens += cost
	}
	return p, nil
}

func (e Engine) askGraph(ctx context.Context, s *State, q Request, out Result, onlyContext bool) (Result, error) {
	if !onlyContext && !validText(q.Query, 8192) {
		return out, errors.New("question required")
	}
	base, extra, err := e.graphs(s)
	if err != nil {
		return out, err
	}
	g, err := graphView(base, extra, q.View)
	if err != nil {
		return out, err
	}
	p, err := graphPacket(g, q)
	if err != nil {
		return out, err
	}
	out.GraphContext = p
	if onlyContext {
		return out, nil
	}
	if len(p.Sources) == 0 {
		if q.Ticket != "" {
			return out, ErrConflict
		}
		out.Status = "insufficient"
		return out, nil
	}
	var reply struct {
		Status string       `json:"status"`
		Claims []GraphClaim `json:"claims"`
	}
	waiting, err := e.exchange(ctx, s, q, &out, "ask", "Answer the question using only the listed graph sources. Distinguish the published projection (base) from private additions (instance), including their authors. Never attribute private content to a book or original document. Cite every claim using element IDs and exact nonempty substrings of their text. Cite both links and relevant nodes for relationships. Return insufficient with no claims if unsupported, or partial if incomplete.", map[string]any{"question": q.Query, "graph": p}, &reply)
	if err != nil || waiting {
		return out, err
	}
	if (len(reply.Claims) == 0) != (reply.Status == "insufficient") {
		return out, errors.New("expected cited claims or insufficient")
	}
	byID := map[string]GraphSource{}
	for _, src := range p.Sources {
		byID[src.ID] = src
	}
	for _, claim := range reply.Claims {
		if !validText(claim.Text, 16384) || len(claim.Citations) == 0 {
			return out, errors.New("graph claim needs text and evidence")
		}
		for i, c := range claim.Citations {
			src, ok := byID[c.ID]
			if !ok || !validText(c.Quote, 65536) || !strings.Contains(src.Text, c.Quote) {
				return out, fmt.Errorf("unknown graph source or invalid quotation for %q", c.ID)
			}
			claim.Citations[i].Provenance = src.Provenance
		}
	}
	if err = e.current(ctx, s); err != nil {
		return out, err
	}
	out.Status, out.Claims = reply.Status, reply.Claims
	out.GraphContext.Sources = nil
	return out, nil
}

func (e Engine) current(ctx context.Context, s *State) error {
	latest, err := e.Store.Load(ctx, s.ID)
	if err != nil {
		return err
	}
	if latest.Info != s.Info {
		return fmt.Errorf("%w: instance changed during generation", ErrConflict)
	}
	return nil
}

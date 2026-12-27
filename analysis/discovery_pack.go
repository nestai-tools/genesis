package analysis

import (
	"maps"
	"slices"

	"github.com/nestai-tools/genesis/internal/wire"
)

// Pack consecutive comparisons for one bridge by byte budget. The number
// of edges alone is a poor proxy for the size of their quotations.
type discoveryPacker struct {
	yield   func(discoveryGroup)
	pending []discoveryGroup
	bytes   int
}

func (p *discoveryPacker) flush() {
	if len(p.pending) == 0 {
		return
	}
	p.yield(packComparisons(p.pending))
	p.pending = nil
	p.bytes = 0
}

func (p *discoveryPacker) push(g discoveryGroup) {
	// Budget full IDs and quotations before sharing, and account for long
	// layout paths in the provider payload. Optional index hints must not
	// change partitions between the offline plan and a live run.
	estimate := g
	estimate.Context = nil
	raw, _ := estimate.payload(nil, false)
	size := max(len(raw), len(estimate.providerInput()))
	if len(p.pending) > 0 && (p.pending[0].Via != g.Via || len(p.pending) == 4 || p.bytes+size > 24000) {
		p.flush()
	}
	p.pending = append(p.pending, g)
	p.bytes += size
}

type comparisonWindow struct {
	ID       int   `json:"id"`
	Premises []int `json:"premise_indices"`
}

func (g discoveryGroup) comparisons() int { return max(1, len(g.parts)) }

func packComparisons(parts []discoveryGroup) discoveryGroup {
	if len(parts) == 1 {
		return parts[0]
	}
	out := discoveryGroup{parts: parts, Stage: parts[0].Stage, Via: parts[0].Via, Labels: map[string]string{}, Findings: []discoveryFinding{}}
	// A quote can support several distinct relations. Share an edge only when
	// endpoints, predicate and original evidence all match.
	type edge struct{ subject, predicate, target, evidence string }
	indices := map[edge]int{}
	for i, g := range parts {
		maps.Copy(out.Labels, g.Labels)
		out.Existing = append(out.Existing, g.Existing...)
		for _, label := range g.Context {
			if !slices.Contains(out.Context, label) {
				out.Context = append(out.Context, label)
			}
		}
		for _, f := range g.Findings {
			if !slices.Contains(out.Findings, f) {
				out.Findings = append(out.Findings, f)
			}
		}
		c := comparisonWindow{ID: i + 1}
		for _, f := range g.Premises {
			key := edge{f.Subject, f.Predicate, f.Target, f.Source.ID}
			if indices[key] == 0 {
				out.Premises = append(out.Premises, f)
				indices[key] = len(out.Premises)
			}
			c.Premises = append(c.Premises, indices[key])
		}
		out.Comparisons = append(out.Comparisons, c)
	}
	return out
}

func (g *discoveryGroup) proposePack(snapshot string, raw []byte) error {
	var reply struct {
		Comparisons []struct {
			ID     int
			Answer wire.Record
		}
	}
	if err := wire.Decode(raw, &reply); err != nil {
		return err
	}
	parts := slices.Clone(g.parts)
	if len(reply.Comparisons) != len(parts) {
		return validationIssue("answer every comparison including empty results")
	}
	seen := map[int]bool{}
	for _, c := range reply.Comparisons {
		if c.ID < 1 || c.ID > len(parts) || seen[c.ID] {
			return validationIssue("unknown or repeated comparison ID")
		}
		seen[c.ID] = true
		parts[c.ID-1].refs = g.refs
		if err := parts[c.ID-1].propose(snapshot, c.Answer); err != nil {
			return err
		}
	}
	// No partial result escapes if any window fails its own evidence check.
	g.parts = parts
	g.Proposals = nil
	for _, part := range parts {
		g.Proposals = append(g.Proposals, part.Proposals...)
	}
	return nil
}

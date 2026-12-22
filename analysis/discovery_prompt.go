package analysis

import (
	"encoding/json"
	"maps"
	"slices"
)

// Two different outer endpoints and two independent sources are necessary
// for support(). A known edge does not rule out a different predicate.
func canInfer(via string, left, right []Fact) bool {
	for _, a := range left {
		for _, b := range right {
			if a.Source.DocumentID != b.Source.DocumentID && a.Source.ID != b.Source.ID &&
				neighbor(a, via) != neighbor(b, via) {
				return true
			}
		}
	}
	return false
}

const discoveryGuidance = "\nUse the local string IDs in this request, including the # prefix. A repeated source.id refers to its first full quote. Section and group describe source context, not independent evidence. Keep each comparison independent. Use only its premise_indices and the facts relevant to its endpoints.\n"

func (r *localRefs) shorten(g discoveryGroup) discoveryGroup {
	g.Via = r.encode(g.Via)
	labels := map[string]string{}
	for _, id := range slices.Sorted(maps.Keys(g.Labels)) {
		labels[r.encode(id)] = g.Labels[id]
	}
	g.Labels = labels
	g.Findings = slices.Clone(g.Findings)
	for i, f := range g.Findings {
		g.Findings[i].Artifact, g.Findings[i].Target = r.encode(f.Artifact), r.encode(f.Target)
	}
	g.Proposals = slices.Clone(g.Proposals)
	for i, p := range g.Proposals {
		p.ID, p.Via = r.encode(p.ID), r.encode(p.Via)
		p.Subject, p.Target = r.encode(p.Subject), r.encode(p.Target)
		p.Evidence = slices.Clone(p.Evidence)
		for j, id := range p.Evidence {
			p.Evidence[j] = r.encode(id)
		}
		g.Proposals[i] = p
	}
	return g
}

func (g *discoveryGroup) providerInput() json.RawMessage {
	g.refs = newLocalRefs()
	raw, _ := g.payload(g.refs, true)
	return raw
}

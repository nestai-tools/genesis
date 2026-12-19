package analysis

import (
	"maps"
	"slices"
)

// Split one document's outer neighbors, keeping every edge of a neighbor
// together and the entire opposite side in BOTH children. Every possible
// two-document bridge therefore remains visible with all its citations.
func (g discoveryGroup) partition() (discoveryGroup, discoveryGroup, bool) {
	if n := len(g.parts); n > 1 {
		return packComparisons(g.parts[:n/2]), packComparisons(g.parts[n/2:]), true
	}
	var docs []string
	neighbors := map[string][]string{}
	for _, f := range g.Premises {
		doc := f.Source.DocumentID
		if _, ok := neighbors[doc]; !ok {
			docs = append(docs, doc)
		}
		id := neighbor(f, g.Via)
		if !slices.Contains(neighbors[doc], id) {
			neighbors[doc] = append(neighbors[doc], id)
		}
	}
	if len(docs) != 2 {
		return discoveryGroup{}, discoveryGroup{}, false
	}
	side, other := docs[0], docs[1]
	if len(neighbors[side]) < len(neighbors[other]) {
		side, other = other, side
	}
	var candidates []string
	for _, id := range neighbors[side] {
		if len(neighbors[other]) > 1 || id != neighbors[other][0] {
			candidates = append(candidates, id)
		}
	}
	if len(candidates) < 2 {
		return discoveryGroup{}, discoveryGroup{}, false
	}
	right := candidates[len(candidates)/2:]
	child := func(second bool) discoveryGroup {
		c := discoveryGroup{Stage: g.Stage, Via: g.Via, Context: g.Context,
			Labels: map[string]string{g.Via: g.Labels[g.Via]}, Findings: []discoveryFinding{}}
		for _, f := range g.Premises {
			id := neighbor(f, g.Via)
			if f.Source.DocumentID == side && slices.Contains(right, id) != second {
				continue
			}
			c.Premises = append(c.Premises, f)
			c.Labels[id] = g.Labels[id]
		}
		for _, f := range g.Existing {
			_, a := c.Labels[f.Subject]
			_, b := c.Labels[f.Target]
			if a && b {
				c.Existing = append(c.Existing, f)
			}
		}
		for _, f := range g.Findings {
			_, a := c.Labels[f.Artifact]
			_, b := c.Labels[f.Target]
			if a && (b || f.Target == "") {
				c.Findings = append(c.Findings, f)
			}
		}
		return c
	}
	return child(false), child(true), true
}

func discoveryBatch(root *discoveryGroup, snapshot string) workflowBatch {
	// Retries can finish out of order. Always replay leaves in the same
	// order before deduplication and independent review of the entire group.
	results := map[string][]Inference{}
	var window func(discoveryGroup, string) workflowBatch
	window = func(g discoveryGroup, path string) workflowBatch {
		b := workflowBatch{input: g, adaptive: true, partID: path,
			onFallback: func() { root.usedFallback = true },
			apply: func(raw []byte) error {
				if err := g.propose(snapshot, raw); err != nil {
					return err
				}
				results[path] = g.Proposals
				root.Proposals = nil
				for _, key := range slices.Sorted(maps.Keys(results)) {
					root.Proposals = append(root.Proposals, results[key]...)
				}
				return nil
			},
		}
		if len(g.parts) > 0 {
			b.response = "discovery-pack"
		}
		// At most four leaves per original group, even on persistent errors.
		if len(path) < 2 {
			if left, right, ok := g.partition(); ok {
				b.split = func() (workflowBatch, workflowBatch) {
					return window(left, path+"L"), window(right, path+"R")
				}
			}
		}
		return b
	}
	return window(*root, "")
}

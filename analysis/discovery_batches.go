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

func (g discoveryGroup) windows() []discoveryGroup {
	if len(g.parts) > 0 {
		return g.parts
	}
	return []discoveryGroup{g}
}

// Preserve the original order when only some comparisons need work. Each
// comparison owns its split leaves. A retry replaces a leaf by path.
func discoveryBatch(root *discoveryGroup, snapshot string, cache *comparisonCache) (workflowBatch, func(), int) {
	type result struct {
		key    string
		hit    bool
		leaves map[string][]Inference
	}
	results := make([]result, root.comparisons())
	var pending []discoveryGroup
	var indices []int
	for i, part := range root.windows() {
		out := &results[i]
		out.leaves = map[string][]Inference{}
		if cache != nil {
			out.key = digest([]byte(cache.policy + part.cacheScope()))
			if saved, ok := cache.restore(out.key, snapshot, part); ok {
				out.hit = true
				out.leaves[""] = saved
				continue
			}
		}
		indices = append(indices, i)
		pending = append(pending, part)
	}
	finish := func() {
		root.Proposals = nil
		for _, out := range results {
			start := len(root.Proposals)
			for _, key := range slices.Sorted(maps.Keys(out.leaves)) {
				root.Proposals = append(root.Proposals, out.leaves[key]...)
			}
			if cache != nil && !out.hit && !root.usedFallback {
				cache.save(out.key, root.Proposals[start:])
			}
		}
	}
	reused := len(results) - len(pending)
	if len(pending) == 0 {
		return workflowBatch{adaptive: true, local: true}, finish, reused
	}
	var window func(discoveryGroup, string, int) workflowBatch
	window = func(g discoveryGroup, path string, start int) workflowBatch {
		b := workflowBatch{input: g, adaptive: true, partID: path,
			onFallback: func() { root.usedFallback = true },
			apply: func(raw []byte) error {
				if err := g.propose(snapshot, raw); err != nil {
					return err
				}
				for i, part := range g.windows() {
					results[indices[start+i]].leaves[path] = part.Proposals
				}
				return nil
			},
		}
		if cache != nil {
			b.cacheScope = g.cacheScope()
			b.input = g.providerInput()
		}
		if len(g.parts) > 0 {
			b.response = "discovery-pack"
		}
		// At most four leaves per original group, even on persistent errors.
		if len(path) < 2 {
			if left, right, ok := g.partition(); ok {
				b.split = func() (workflowBatch, workflowBatch) {
					next := start
					if len(g.parts) > 1 {
						next += left.comparisons()
					}
					return window(left, path+"L", start), window(right, path+"R", next)
				}
			}
		}
		return b
	}
	return window(packComparisons(pending), "", 0), finish, reused
}

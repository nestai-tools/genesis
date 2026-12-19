package analysis

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// makeTask binds the exact prompt, contract, instructions and model. Bind
// the source addresses as well, without invalidating unrelated documents.
func (g temporalGroup) scope() string {
	var key strings.Builder
	for _, block := range g.Blocks {
		p := block.passage
		fmt.Fprintf(&key, "%s/%d/%d/%d/%d\n", p.sha, p.revision, p.fragment, p.start, block.Block)
	}
	return "temporal/v1/" + g.Document + "/" + digest([]byte(key.String()))
}

// Each original group owns one slot in the progress map. Its leaves run in
// the same worker, but a deferred retry can finish after its right siblings.
func temporalBatch(ctx context.Context, root *temporalGroup) workflowBatch {
	pieces := map[string]temporalGroup{}
	var window func(temporalGroup, string) workflowBatch
	window = func(g temporalGroup, path string) workflowBatch {
		b := workflowBatch{input: g, cacheScope: g.scope(), adaptive: true, partID: path, apply: func(raw []byte) error {
			if err := g.extract(raw); err != nil {
				return err
			}
			if path == "" {
				*root = g
			} else {
				pieces[path] = g
				root.Events, root.Links = nil, nil
				for _, key := range slices.Sorted(maps.Keys(pieces)) {
					root.Events = append(root.Events, pieces[key].Events...)
					root.Links = append(root.Links, pieces[key].Links...)
				}
			}
			reportTask(ctx, func(p *TaskProgress) {
				p.Synthesis.Events += len(g.Events)
				p.Synthesis.Links += len(g.Links)
			})
			return nil
		}}
		if len(g.Blocks) > 1 {
			b.split = func() (workflowBatch, workflowBatch) {
				left, right := g, g
				mid := len(g.Blocks) / 2
				left.Blocks, right.Blocks = g.Blocks[:mid], g.Blocks[mid:]
				return window(left, path+"L"), window(right, path+"R")
			}
		} else if len(g.Blocks) == 1 {
			b.block = g.Blocks[0].Block
		}
		return b
	}
	return window(*root, "")
}

// A review can only separate disconnected components. Keep both endpoints
// of every link, all transitively related events and their evidence together.
// Assign components in source order, balancing the number of events.
func (g temporalGroup) reviewPartition() (temporalGroup, temporalGroup, bool) {
	neighbors := map[string][]string{}
	for _, l := range g.Links {
		neighbors[l.From] = append(neighbors[l.From], l.To)
		neighbors[l.To] = append(neighbors[l.To], l.From)
	}
	side := map[string]int{}
	var sizes [2]int
	for _, e := range g.Events {
		if _, seen := side[e.ID]; seen {
			continue
		}
		dest := 0
		if sizes[0] > sizes[1] {
			dest = 1
		}
		stack := []string{e.ID}
		for len(stack) > 0 {
			id := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if _, seen := side[id]; seen {
				continue
			}
			side[id] = dest
			sizes[dest]++
			stack = append(stack, neighbors[id]...)
		}
	}
	if sizes[1] == 0 {
		return temporalGroup{}, temporalGroup{}, false
	}
	child := func(dest int) temporalGroup {
		c := temporalGroup{Stage: g.Stage, Document: g.Document, Context: g.Context}
		cited := map[int]bool{}
		for _, e := range g.Events {
			if side[e.ID] == dest {
				c.Events = append(c.Events, e)
				cited[e.Source.Block] = true
			}
		}
		for _, l := range g.Links {
			if side[l.From] == dest {
				c.Links = append(c.Links, l)
				cited[l.Source.Block] = true
			}
		}
		for _, b := range g.Blocks {
			if cited[b.Block] {
				c.Blocks = append(c.Blocks, b)
			}
		}
		return c
	}
	return child(0), child(1), true
}

func temporalReviewBatch(ctx context.Context, root *temporalGroup) workflowBatch {
	// Write validated decisions back by ID, preserving the original order
	// even when two components interleave in the same source blocks.
	histories := make(map[string]*[]Judgment, len(root.Events)+len(root.Links))
	for i, e := range root.Events {
		histories[e.ID] = &root.Events[i].History
	}
	for i, l := range root.Links {
		histories[l.ID] = &root.Links[i].History
	}
	var window func(temporalGroup, string) workflowBatch
	window = func(g temporalGroup, path string) workflowBatch {
		b := workflowBatch{input: g, cacheScope: g.scope(), adaptive: true, partID: path, apply: func(raw []byte) error {
			if err := g.review(raw); err != nil {
				return err
			}
			for _, e := range g.Events {
				*histories[e.ID] = e.History
			}
			for _, l := range g.Links {
				*histories[l.ID] = l.History
			}
			reportTask(ctx, func(p *TaskProgress) { p.Synthesis.Reviewed += len(g.Events) + len(g.Links) })
			return nil
		}}
		if left, right, ok := g.reviewPartition(); ok {
			b.split = func() (workflowBatch, workflowBatch) {
				return window(left, path+"L"), window(right, path+"R")
			}
		}
		return b
	}
	return window(*root, "")
}

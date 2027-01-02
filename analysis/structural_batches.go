package analysis

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/nestai-tools/genesis/internal/wire"
)

// Each original window remains the unit of evidence validation, even when
// the provider reads two overlapping windows in one request.
type structuralPack []structuralGroup

const structuralPackLimit = 64000

func (p structuralPack) count() int {
	n := 0
	for _, g := range p {
		n += len(g.Cases)
	}
	return n
}

func (p structuralPack) bytes(stage string) []byte {
	raw, _ := json.Marshal(newLocalRefs().structuralRequest(p, stage))
	return raw
}

// Recalculate for review so that long proposals count towards the budget.
func structuralPacks(groups []structuralGroup, stage string, compact bool) []structuralPack {
	var packs []structuralPack
	for len(groups) > 0 {
		n := 1
		for compact && n < min(3, len(groups)) {
			next := groups[n]
			trial := structuralPack(groups[:n+1])
			if next.Document != groups[0].Document || next.Revision != groups[0].Revision || trial.count() > 8 || len(trial.bytes(stage)) > structuralPackLimit {
				break
			}
			n++
		}
		packs = append(packs, groups[:n:n])
		groups = groups[n:]
	}
	return packs
}

func (g structuralGroup) pageMap() map[int]int {
	var pages map[int]int
	for _, block := range g.Blocks {
		if block.page > 0 {
			if pages == nil {
				pages = map[int]int{}
			}
			pages[block.Block] = block.page
		}
	}
	return pages
}

func (p structuralPack) pages() []PageRef {
	var pages []PageRef
	for _, g := range p {
		for _, b := range g.Blocks {
			if b.page > 0 && !slices.Contains(pages, b.pageRef()) {
				pages = append(pages, b.pageRef())
			}
		}
	}
	return pages
}

func (in structuralInput) localBatch(ctx context.Context, p structuralPack, stage, policy, path string) workflowBatch {
	b := workflowBatch{units: len(p), adaptive: true, pages: p.pages(), partID: path}
	var refs *localRefs
	if policy == "" {
		// The ticketed host agent keeps the original UUID protocol.
		g := p[0]
		g.Stage = stage
		g.PagesByBlock = g.pageMap()
		b.input = g
	} else {
		refs = newLocalRefs()
		b.input = refs.structuralRequest(p, stage)
		b.cacheScope = refinementHash(policy, p[0].Blocks[0].sha, p)
		if len(p) > 1 {
			b.split = func() (workflowBatch, workflowBatch) {
				mid := len(p) / 2
				return in.localBatch(ctx, p[:mid], stage, policy, path+"L"), in.localBatch(ctx, p[mid:], stage, policy, path+"R")
			}
		}
	}
	b.apply = func(raw []byte) error {
		if err := in.applyStructuralPack(p, stage, refs, raw); err != nil {
			return err
		}
		reportTask(ctx, func(t *TaskProgress) {
			if stage == structuralStage {
				t.Synthesis.Cases += p.count()
			} else {
				t.Synthesis.Reviewed += p.count()
			}
		})
		return nil
	}
	return b
}

func (in structuralInput) applyStructuralPack(p structuralPack, stage string, refs *localRefs, raw []byte) error {
	// Stage all results before releasing any of them to the next pass.
	next := slices.Clone(p)
	if stage == structuralStage {
		var reply struct{ Proposals []StructuralProposal }
		if err := wire.Decode(raw, &reply); err != nil {
			return err
		}
		if len(reply.Proposals) != p.count() {
			return validationIssue("return one proposal per child, including unresolved cases")
		}
		proposals := map[string]StructuralProposal{}
		for _, item := range reply.Proposals {
			item.Subject = refs.decode(item.Subject)
			parent, err := refs.restore(item.Parent)
			if err != nil {
				return err
			}
			item.Parent = parent
			if item.Subject == "" || proposals[item.Subject].Subject != "" {
				return validationIssue("unknown or duplicate structural subject")
			}
			proposals[item.Subject] = item
		}
		for i := range next {
			if err := in.applyPaths(&next[i], proposals); err != nil {
				return err
			}
		}
	} else {
		votes, err := refs.structuralVotes(raw, p.count())
		if err != nil {
			return err
		}
		for i := range next {
			if err := next[i].applyVotes(votes); err != nil {
				return err
			}
		}
	}
	for i := range p {
		p[i].Findings = next[i].Findings
	}
	return nil
}

package analysis

import (
	"context"
	"os"
	"slices"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/skills"
)

// Reuse only independently reviewed local paths. Global changes, manual
// decisions and conflict handling are never written to these entries.
type structuralCache struct {
	dir    *os.Root
	policy string
	keys   map[string]string
}

func (in structuralInput) openPathCache(root string, settings Settings) (*structuralCache, error) {
	skill, err := skills.Instructions("genesis-structural-discovery")
	if err != nil {
		return nil, err
	}
	proposals, err := schemas.Response(structuralStage)
	if err != nil {
		return nil, err
	}
	verdicts, err := schemas.Response(structuralStage + "-review")
	if err != nil {
		return nil, err
	}
	policy := refinementHash("structural-local-v1", settings, in.schema.fingerprint(), skill, structuralLocalGuide, proposals, verdicts)
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	return &structuralCache{dir, policy, map[string]string{}}, nil
}

type storedPath struct {
	Finding  StructuralFinding `json:"finding"`
	Checksum string            `json:"checksum"`
}

func (c *structuralCache) save(f StructuralFinding) {
	key := c.keys[f.Subject]
	raw, _ := wire.Marshal(storedPath{f, refinementHash(key, f)})
	// Batch checkpoints remain usable if this optional index cannot be written.
	_ = workspace.Publish(c.dir, ".genesis/analysis/"+key+".hierarchy", raw, false)
}

func (in structuralInput) restorePath(cache *structuralCache, key string, g structuralGroup) (StructuralFinding, bool) {
	var entry storedPath
	raw, err := wire.Read(cache.dir, ".genesis/analysis/"+key+".hierarchy")
	if err != nil || wire.Decode(raw, &entry) != nil {
		return StructuralFinding{}, false
	}
	f := entry.Finding
	if entry.Checksum != refinementHash(key, f) || len(f.History) != 1 || !validHistory(f.History) {
		return StructuralFinding{}, false
	}
	proposal, _ := wire.Marshal(map[string]any{"proposals": []StructuralProposal{f.StructuralProposal}})
	if schemas.Validate(structuralStage+".response", proposal) != nil || in.propose(&g, proposal) != nil || g.Findings[0].ID != f.ID || g.Findings[0].Source != f.Source || g.Findings[0].ParentSource != f.ParentSource {
		return StructuralFinding{}, false
	}
	vote := f.History[0]
	review, _ := wire.Marshal(map[string]any{"verdicts": []structuralVerdict{{f.ID, vote.Decision, vote.Reason}}})
	if schemas.Validate(structuralStage+"-review.response", review) != nil || g.review(review) != nil {
		return StructuralFinding{}, false
	}
	return f, true
}

// The complete outline, section window, layout and source revision are
// shared between siblings. Other cases and unrelated documents are not keys.
func (in structuralInput) pendingPaths(ctx context.Context, c *structuralCache, ready map[string]StructuralFinding) ([]structuralGroup, error) {
	var pending []structuralGroup
	for _, original := range in.groups {
		g := original
		g.Cases, g.Findings = nil, nil
		window := refinementHash(c.policy, g, original.Blocks[0].sha, g.pageMap())
		var missing []hierarchyCase
		for _, h := range original.Cases {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			key := refinementHash(window, h)
			g.Cases = []hierarchyCase{h}
			if f, ok := in.restorePath(c, key, g); ok {
				ready[h.Child.ID] = f
				continue
			}
			c.keys[h.Child.ID] = key
			missing = append(missing, h)
		}
		if len(missing) > 0 {
			g.Cases = missing
			pending = append(pending, g)
		}
	}
	return pending, nil
}

func (in structuralInput) runLocal(ctx context.Context, root string, header SynthesisHeader, opt *WorkflowOptions, generate Generate) (*StructuralReport, int, *Task, error) {
	compact := generate != nil
	groups := slices.Clone(in.groups)
	ready := map[string]StructuralFinding{}
	var cache *structuralCache
	var policy string
	if compact {
		var err error
		cache, err = in.openPathCache(root, opt.Settings)
		if err != nil {
			return nil, 0, nil, err
		}
		defer cache.dir.Close()
		policy = cache.policy
		groups, err = in.pendingPaths(ctx, cache, ready)
		if err != nil {
			return nil, 0, nil, err
		}
		reportTask(ctx, func(t *TaskProgress) {
			t.Synthesis.ReusedPaths = len(ready)
			t.Synthesis.Cases = len(ready)
			t.Synthesis.Reviewed = len(ready)
		})
	}
	offset := 0
	for _, stage := range []string{structuralStage, structuralStage + "-review"} {
		packs := structuralPacks(groups, stage, compact)
		if stage == structuralStage {
			header.Groups = len(packs)
			if len(ready) > 0 {
				header.Groups = len(structuralPacks(in.groups, stage, compact))
			}
		}
		if len(packs) == 0 {
			continue
		}
		batches := make([]workflowBatch, len(packs))
		for i, p := range packs {
			batches[i] = in.localBatch(ctx, p, stage, policy, "")
		}
		task, err := exchangePhase(ctx, root, stage, header.Snapshot, opt, generate, batches, offset)
		if task != nil || err != nil {
			return nil, 0, task, err
		}
		offset += len(packs)
	}
	for _, g := range groups {
		for _, f := range g.Findings {
			ready[f.Subject] = f
			if cache != nil {
				cache.save(f)
			}
		}
	}
	report := &StructuralReport{SynthesisHeader: header}
	for _, g := range in.groups {
		for _, h := range g.Cases {
			f, ok := ready[h.Child.ID]
			if !ok {
				return nil, 0, nil, validationIssue("missing reviewed structural path")
			}
			report.Findings = append(report.Findings, f)
		}
	}
	return report, offset, nil, nil
}

package analysis

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Keep the boundaries and the validated legacy prefix, not every open
// document, its source text or its prompts, while waiting for a worker.
type documentBatchPlan struct {
	revision                            int
	sourceSHA, extractionSHA, domainSHA string
	groups                              []span
	guidance                            map[int]groupHint
	legacy                              []string
	prefix                              *delta
	known                               []artifact
}

func (p *documentBatchPlan) matches(s *session) bool {
	return p.revision == s.rev.Number && p.sourceSHA == s.rev.SHA256 && p.extractionSHA == s.extractionSHA &&
		(p.prefix == nil || p.domainSHA == s.run.DomainSHA && p.prefix.StructureSHA == s.delta.StructureSHA)
}

func (s *session) planKnowledge(ctx context.Context, opt Options, process ProcessOptions, known []artifact) (*documentBatchPlan, error) {
	if process.learning != nil {
		process.guidance = make(map[int]groupHint)
	}
	groups, err := s.planGrouped(ctx, opt, process, known)
	if err != nil {
		return nil, err
	}
	legacy := len(s.run.Batches)
	if legacy > 0 {
		reportExtracted(ctx, s.delta, Counts{})
	}
	reportTask(ctx, func(p *TaskProgress) {
		p.Revision, p.StructureSHA = s.rev.Number, s.delta.StructureSHA
		p.Total, p.Done, p.Reused = legacy+len(groups), legacy, legacy
		p.Cells = strings.Repeat("c", legacy) + strings.Repeat("q", len(groups))
	})
	return &documentBatchPlan{
		revision: s.rev.Number, sourceSHA: s.rev.SHA256, extractionSHA: s.extractionSHA, domainSHA: s.run.DomainSHA,
		groups: groups, guidance: process.guidance, legacy: s.run.Batches, prefix: s.delta, known: known,
	}, nil
}

// Finish planning the whole stage before scheduling extraction. Smart grouping
// may use one low-effort call per compact outline during the planning pass.
// The two worker passes never wait on each other inside a worker slot.
func (t *progressTracker) planDocuments(ctx context.Context, root string, steps []Step, process ProcessOptions) ([]*documentBatchPlan, error) {
	var known []artifact
	if steps[0].Action == "analyze.knowledge" {
		items, err := loadArtifacts(t.dir)
		if err != nil {
			return nil, err
		}
		// Appending document-specific candidates must never write to shared storage.
		known = slices.Clip(items)
	}
	plans := make([]*documentBatchPlan, len(steps))
	err := workers(t.task(ctx, 0), len(steps), process.Workers, func(ctx context.Context, i int) error {
		step := steps[i]
		s, err := openSource(root, step.ID)
		if err != nil {
			return fmt.Errorf("%s %s: %w", step.Action, step.ID, err)
		}
		defer s.dir.Close()
		ctx = t.task(ctx, i)
		if step.Action == "analyze.structure" {
			plans[i] = &documentBatchPlan{revision: s.rev.Number, sourceSHA: s.rev.SHA256, extractionSHA: s.extractionSHA}
			if process.Until == "structure" && doclingPython() != "" {
				reportTotal(ctx, 1)
			} else {
				reportTotal(ctx, s.sequentialBatches(nil))
			}
			return nil
		}
		opt := Options{ID: step.ID, Stage: "knowledge", Settings: process.Settings}
		job, err := s.newSession(opt, process, true)
		if err == nil {
			plans[i], err = job.planKnowledge(ctx, opt, process, known)
		}
		if err != nil {
			return fmt.Errorf("%s %s: %w", step.Action, step.ID, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.snapshot.PlanningBatches = false
	t.snapshot.RateElapsed = t.snapshot.StageElapsed(time.Now())
	t.emit()
	return plans, nil
}

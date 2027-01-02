package analysis

import (
	"context"
	"slices"
)

func (c *Counts) add(n Counts) {
	c.Artifacts += n.Artifacts
	c.Mentions += n.Mentions
	c.Assertions += n.Assertions
	c.Relations += n.Relations
	c.Evidence += n.Evidence
}

// Each validated response owns a disjoint source range. Count its records
// using the same compaction as publication, without rewriting the draft or
// scanning any earlier batches. A shared citation counts once.
func reportExtracted(ctx context.Context, d *delta, before Counts) {
	if _, ok := ctx.Value(taskKey{}).(taskReporter); !ok {
		return
	}
	part := delta{
		Artifacts:  d.Artifacts[before.Artifacts:],
		Mentions:   slices.Clone(d.Mentions[before.Mentions:]),
		Assertions: slices.Clone(d.Assertions[before.Assertions:]),
		Relations:  slices.Clone(d.Relations[before.Relations:]),
		Evidence:   d.Evidence[before.Evidence:],
	}
	part.compact()
	reportTask(ctx, func(p *TaskProgress) { p.Extracted.add(part.counts()) })
}

// WithProgress overlays in-flight results only until the matching document
// proposal is visible in the inventory. No cache directory scan is needed.
func (s WorkspaceStatus) WithProgress(p *Progress) WorkspaceStatus {
	s.Progress = p
	s.Documents = slices.Clone(s.Documents)
	s.Extracted = Counts{}
	for i := range s.Documents {
		doc := &s.Documents[i]
		if doc.KnowledgeRevision != doc.Revision && len(doc.Changes) == 0 {
			doc.Extracted = Counts{}
			if p != nil && (p.Stage == "analyze.knowledge" || p.Stage == "knowledge.verify") {
				for _, task := range p.Tasks {
					if task.ID == doc.ID && task.Revision == doc.Revision && task.StructureSHA == doc.StructureSHA {
						doc.Extracted = task.Extracted
						break
					}
				}
			}
		}
		s.Extracted.add(doc.Extracted)
	}
	return s
}

type ReviewProgress struct {
	Automatic      int `json:"automatic,omitempty"`
	Reused         int `json:"reused_decisions,omitempty"`
	Candidates     int `json:"candidates"`
	Reviewed       int `json:"reviewed"`
	Merges         int `json:"merges"`
	Uncertain      int `json:"uncertain"`
	Rechecks       int `json:"rechecks,omitempty"` // Constrained decisions scheduled so far.
	Resolved       int `json:"resolved,omitempty"` // Settled candidates, including local decisions.
	RecheckWorkers int `json:"recheck_workers,omitempty"`
	Waiting        int `json:"waiting_on_dependencies,omitempty"`
	Confirmed      int `json:"confirmed,omitempty"`
	Separate       int `json:"kept_separate,omitempty"`
	Redirected     int `json:"redirected,omitempty"`
}

func (r *ReviewProgress) count(choice Decision, change int) {
	r.Reviewed += change
	if choice.Target != choice.Incoming {
		r.Merges += change
	}
	if choice.Confidence == "medium" || choice.Confidence == "low" {
		r.Uncertain += change
	}
}

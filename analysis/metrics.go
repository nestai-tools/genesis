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
			if p != nil && p.Stage == "analyze.knowledge" {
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

type CheckProgress struct {
	Artifacts    int `json:"artifacts"`
	Checked      int `json:"checked"`
	Findings     int `json:"findings"`
	NewRelations int `json:"new_relations"`
	Conflicts    int `json:"conflicts"`
	Ambiguous    int `json:"ambiguous"`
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

type relationKey struct{ subject, predicate, target string }

func (p *CheckPlan) rememberRelations(relations []relation) {
	for _, r := range relations {
		p.knownRelations[relationKey{r.Subject, r.Predicate, r.Target}] = true
	}
}

type checkReporter func(group int, blocks []InputBlock, findings []Finding)

// Windows partition the text, including when a table or parent is split.
// A group is checked only after all of its bytes in ALL documents pass.
// reportTask serializes this state across workers, including queued retries.
func (plan *CheckPlan) reporter(ctx context.Context) checkReporter {
	if _, ok := ctx.Value(taskKey{}).(taskReporter); !ok {
		return nil
	}
	size := 0
	for _, doc := range plan.Documents {
		for _, b := range doc.Blocks {
			size += len(b.Text)
		}
	}
	left := make([]int, len(plan.Groups))
	total := 0
	for i, group := range plan.Groups {
		left[i] = size
		total += len(group)
	}
	remaining := map[string]int{}
	if plan.Mode == "adaptive" {
		left = make([]int, len(plan.Windows))
		docs := map[string]CheckDocument{}
		for _, d := range plan.Documents {
			docs[d.ID] = d
		}
		for i, w := range plan.Windows {
			for _, b := range docs[w.Document].Blocks[w.First-1 : w.Last] {
				left[i] += len(b.Text)
			}
			for _, id := range w.Artifacts {
				remaining[id]++
			}
		}
	}
	reportTask(ctx, func(p *TaskProgress) { p.Check.Artifacts = total })
	return func(group int, blocks []InputBlock, findings []Finding) {
		reportTask(ctx, func(p *TaskProgress) {
			c := &p.Check
			for _, b := range blocks {
				left[group-1] -= len(b.Text)
			}
			if left[group-1] == 0 && plan.Mode == "adaptive" {
				for _, id := range plan.Windows[group-1].Artifacts {
					remaining[id]--
					if remaining[id] == 0 {
						c.Checked++
					}
				}
			} else if left[group-1] == 0 {
				c.Checked += len(plan.Groups[group-1])
			}
			c.Findings += len(findings)
			for _, f := range findings {
				switch f.Kind {
				case "conflict":
					c.Conflicts++
				case "ambiguous":
					c.Ambiguous++
				case "relation":
					key := relationKey{f.Artifact, f.Predicate, f.Target}
					if !plan.knownRelations[key] {
						plan.knownRelations[key] = true
						c.NewRelations++
					}
				}
			}
		})
	}
}

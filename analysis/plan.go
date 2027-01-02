package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
)

type PlanOptions struct {
	VerifyKnowledge bool
	finalGraph      bool
	Until           string
	Reconcile       bool
}
type Step struct {
	Local  bool   `json:"local,omitempty"`
	Action string `json:"action"`
	ID     string `json:"document_id,omitempty"`
	Change string `json:"change,omitempty"`
	From   int    `json:"from,omitempty"`
	To     int    `json:"to,omitempty"`
	Tokens int    `json:"estimated_input_tokens"`
}
type WorkPlan struct {
	OCR *OCRPlan `json:"ocr,omitempty"`
	WorkspaceStatus
	finalHead  string
	Steps      []Step              `json:"steps"`
	Candidates map[string][]string `json:"candidate_artifacts"`
	Labels     map[string]string   `json:"candidate_labels,omitempty"`
	Tokens     int                 `json:"estimated_input_tokens"`
}

func Plan(ctx context.Context, root string, opt PlanOptions) (WorkPlan, error) {
	return planWorkspace(ctx, root, opt)
}

func validateBoundary(until string) error {
	if until != "" && until != "structure" && until != "knowledge" {
		return fmt.Errorf("unknown process boundary %q, expected structure or knowledge", until)
	}
	return nil
}

func planWorkspace(ctx context.Context, root string, opt PlanOptions) (WorkPlan, error) {
	var p WorkPlan
	if err := validateBoundary(opt.Until); err != nil {
		return p, err
	}
	p.Steps = []Step{}
	p.Candidates = map[string][]string{}
	p.Labels = map[string]string{}
	err := inspect(ctx, root, func(dir *os.Root, lock *workspace.RevisionLock, inv *inventory) error {
		inv.Until = opt.Until
		inv.ReconcileEnabled = opt.Reconcile
		if err := p.build(ctx, dir, inv, lock, opt.VerifyKnowledge); err != nil {
			return err
		}
		p.WorkspaceStatus = inv.WorkspaceStatus
		if opt.finalGraph && opt.Until == "" && p.Status == "ready" && p.Skipped == 0 {
			p.finalHead = workspace.ProjectionHead(root)
		}
		return nil
	})
	return p, err
}

func (p *WorkPlan) build(ctx context.Context, dir *os.Root, inv *inventory, lock *workspace.RevisionLock, verify bool) error {
	var markdown, structure, knowledge, review, deltas []Step
	ocrPlan, _, err := pendingOCR(ctx, dir, inv, "")
	if err != nil {
		return err
	}
	p.OCR = ocrPlan
	labels := map[string]string{}
	for _, a := range inv.graph.Artifacts {
		labels[a.ID] = a.Label
	}
	for _, c := range inv.pending {
		for _, a := range c.Artifacts {
			labels[a.ID] = a.Label
		}
	}
	reports, err := readReports(dir)
	if err != nil {
		return err
	}
	for i := range inv.Documents {
		d := &inv.Documents[i]
		d.Status = "ready"
		needsOCR := p.OCR != nil && len(p.OCR.Documents[d.ID]) > 0
		if d.Blocks == 0 && !needsOCR {
			d.Status = "no_text"
			inv.Skipped++
			continue
		}
		tokens := projection.Tokens(inv.text[d.ID])
		if d.StructureSHA == "" || needsOCR {
			structure = append(structure, Step{Action: "analyze.structure", ID: d.ID, Tokens: tokens})
			d.Status = "needs_structure"
		} else if !d.Markdown {
			markdown = append(markdown, Step{Action: "project.markdown", ID: d.ID})
			d.Status = "needs_markdown"
		}
		if inv.Until == "structure" {
			continue
		}
		fresh := d.Revision != d.KnowledgeRevision && len(d.Changes) == 0
		if fresh {
			knowledge = append(knowledge, Step{Action: "analyze.knowledge", ID: d.ID, Tokens: tokens})
			review = append(review, Step{Action: "knowledge.review", ID: d.ID})
			if d.Status == "ready" {
				d.Status = "needs_knowledge"
			}
		}
		if inv.Until == "knowledge" {
			continue
		}
		from := inv.previous(d.ID, d.Revision)
		for _, id := range d.Changes {
			raw, _ := json.Marshal(inv.pending[id])
			review = append(review, Step{Action: "knowledge.review", ID: d.ID, Change: id, Tokens: projection.Tokens(string(raw))})
			if d.Status == "ready" {
				d.Status = "needs_review"
			}
		}
		if fresh || len(d.Changes) > 0 {
			p.Candidates[d.ID] = inv.candidates(d)
			for _, id := range p.Candidates[d.ID] {
				p.Labels[id] = labels[id]
			}
			if from > 0 {
				deltas = append(deltas, Step{Action: "knowledge.delta", ID: d.ID, From: from, To: d.Revision})
			}
		} else if from > 0 {
			data, err := inv.comparison(d.ID, from, d.Revision)
			if err != nil {
				return err
			}
			if report, ok := reports[data.key()]; ok {
				d.Delta = report.Index
			} else {
				deltas = append(deltas, Step{Action: "knowledge.delta", ID: d.ID, From: from, To: d.Revision, Tokens: data.estimate()})
				if d.Status == "ready" {
					d.Status = "needs_delta"
				}
			}
		}
	}
	p.Steps = append(p.Steps, markdown...)
	p.Steps = append(p.Steps, structure...)
	schema, err := readSchema(dir)
	if err != nil {
		return err
	}
	if schema.Version > 0 {
		inv.SchemaVersion = schema.Version
		inv.SchemaGlobalPending = schema.needsGlobalReview()
		inv.SchemaSHA = schema.Hash
		inv.SchemaPending = len(schema.pending())
		inv.SchemaTypes = len(schema.Active.Types)
		inv.SchemaSizeWarning = schema.sizeWarning()
	}
	// The requested boundary is inclusive. Finish here on every replan,
	// before scheduling later analysis stages.
	if inv.Until == "structure" || (inv.Until == "knowledge" && len(knowledge) == 0) {
		p.finish(inv)
		return nil
	}
	if schema.Version > 0 {
		var next Step
		if inv.Until == "knowledge" || len(knowledge) > 0 && inv.hasPartialKnowledge(dir) {
			next = schema.prerequisites(inv)
		} else {
			next = schema.next(inv)
		}
		if next.Action == "" && len(structure) > 0 {
			next = Step{Action: "schema.discover", Change: schema.Hash}
		}
		if next.Action != "" {
			if next.Action == "schema.discover" {
				next.Local = len(inv.pending) == 0
				for _, doc := range inv.Documents {
					if doc.Blocks > 0 && (schema.needsScan(doc) || doc.StructureSHA == "") && inv.scanned[doc.ID] != schema.Hash {
						next.Local = false
						next.Tokens += projection.Tokens(inv.text[doc.ID])
					}
				}
			}
			p.Steps = append(p.Steps, next)
		}
	}
	p.Steps = append(p.Steps, knowledge...)
	if verify {
		for _, step := range knowledge {
			p.Steps = append(p.Steps, Step{Action: "knowledge.verify", ID: step.ID})
		}
	}
	if inv.Until == "knowledge" {
		p.finish(inv)
		return nil
	}
	p.Steps = append(p.Steps, review...)
	refresh := len(markdown) > 0
	if !refresh {
		refresh, err = inv.projections(ctx, dir, schema.Active)
		if err != nil {
			return err
		}
	}
	if inv.discoveryTokens > 0 {
		p.Steps = append(p.Steps, Step{Action: "knowledge.discover", Tokens: inv.discoveryTokens})
	}
	p.Steps = append(p.Steps, inv.synthesisSteps...)
	p.Steps = append(p.Steps, deltas...)
	if refresh || len(review) > 0 {
		p.Steps = append(p.Steps, Step{Action: "project.knowledge"})
	}
	if len(inv.graph.Artifacts) > 0 || len(review) > 0 {
		steps, err := automaticSteps(dir.Name(), dir, lock)
		if err != nil {
			return err
		}
		p.Steps = append(p.Steps, steps...)
	}
	p.finish(inv)
	return nil
}

func (p *WorkPlan) finish(inv *inventory) {
	for _, step := range p.Steps {
		if step.Action != "knowledge.review" || step.Change == "" {
			break
		}
		inv.ReviewCount++
	}
	for _, s := range p.Steps {
		p.Tokens += s.Tokens
		if n := len(inv.Queue); n == 0 || inv.Queue[n-1] != s.Action {
			inv.Queue = append(inv.Queue, s.Action)
		}
	}
	inv.Status = "ready"
	inv.Pending = len(p.Steps)
	if inv.Pending > 0 {
		inv.Status = "pending"
		inv.Next = &p.Steps[0]
	} else if inv.Skipped > 0 {
		inv.Status = "partial"
	} else if len(inv.Documents) == 0 {
		inv.Status = "empty"
	}
}

func (inv *inventory) candidates(d *DocumentStatus) []string {
	ids := map[string]bool{}
	sources := map[string]bool{}
	for _, e := range inv.graph.Evidence {
		if e.DocumentID == d.ID {
			sources[e.ID] = true
		}
	}
	for _, m := range inv.graph.Mentions {
		if sources[m.Evidence] {
			ids[m.Artifact] = true
		}
	}
	text := strings.ToLower(inv.text[d.ID])
	for _, a := range inv.graph.Artifacts {
		for _, name := range append([]string{a.Label}, a.Aliases...) {
			if strings.Contains(text, strings.ToLower(name)) {
				ids[a.ID] = true
				break
			}
		}
	}
	for _, id := range d.Changes {
		c := inv.pending[id]
		for _, m := range c.Mentions {
			ids[m.Artifact] = true
		}
		for _, a := range c.Assertions {
			ids[a.Subject] = true
		}
		for _, r := range c.Relations {
			ids[r.Subject] = true
			ids[r.Target] = true
		}
	}
	return slices.Sorted(maps.Keys(ids))
}

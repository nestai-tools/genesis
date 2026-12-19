package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
	"github.com/nestai-tools/genesis/projection/indexes"
)

type PlanOptions struct {
	Until      string
	GroupSize  int
	Crosscheck string
	Reconcile  bool
}
type Step struct {
	Local  bool   `json:"local,omitempty"`
	Report string `json:"report,omitempty"`
	Action string `json:"action"`
	ID     string `json:"document_id,omitempty"`
	Change string `json:"change,omitempty"`
	From   int    `json:"from,omitempty"`
	To     int    `json:"to,omitempty"`
	Tokens int    `json:"estimated_input_tokens"`
}
type WorkPlan struct {
	WorkspaceStatus
	Steps          []Step              `json:"steps"`
	Candidates     map[string][]string `json:"candidate_artifacts"`
	Labels         map[string]string   `json:"candidate_labels,omitempty"`
	GroupSize      int                 `json:"group_size"`
	Pairs          int                 `json:"artifact_document_pairs"`
	CheckDocuments []string            `json:"check_documents,omitempty"`
	Tokens         int                 `json:"estimated_input_tokens"`
}

func Plan(ctx context.Context, root string, opt PlanOptions) (WorkPlan, error) {
	return planWorkspace(ctx, root, opt, false)
}

func planWorkspace(ctx context.Context, root string, opt PlanOptions, deferred bool) (WorkPlan, error) {
	var p WorkPlan
	if opt.Until != "" && opt.Until != "structure" && opt.Until != "knowledge" {
		return p, fmt.Errorf("unknown process boundary %q, expected structure or knowledge", opt.Until)
	}
	switch opt.Crosscheck {
	case "":
		opt.Crosscheck = "off"
	case "off", "strict", "adaptive":
	default:
		return p, fmt.Errorf("expected crosscheck off, strict or adaptive")
	}
	if opt.GroupSize < 0 || opt.GroupSize > 100 {
		return p, fmt.Errorf("group size must be 1..100")
	}
	p.GroupSize = opt.GroupSize
	p.Steps = []Step{}
	p.Candidates = map[string][]string{}
	p.Labels = map[string]string{}
	err := inspect(ctx, root, func(dir *os.Root, lock *workspace.RevisionLock, inv *inventory) error {
		inv.Until = opt.Until
		inv.CrosscheckMode = opt.Crosscheck
		inv.ReconcileEnabled = opt.Reconcile
		if err := p.build(ctx, dir, inv, lock, deferred); err != nil {
			return err
		}
		p.WorkspaceStatus = inv.WorkspaceStatus
		return nil
	})
	return p, err
}

// Local scan collection and structural synthesis read the validated files
// directly. Publish once after them, before any consumer of index signals.
func scheduleIndexRefresh(steps []Step) []Step {
	i := 0
	for i < len(steps) && (steps[i].Action == "knowledge.structural-discovery" || (steps[i].Action == "schema.discover" && steps[i].Local)) {
		i++
	}
	return slices.Insert(steps, i, Step{Action: "project.indexes"})
}

func (p *WorkPlan) build(ctx context.Context, dir *os.Root, inv *inventory, lock *workspace.RevisionLock, deferred bool) error {
	idx, err := readIndex(dir)
	if err != nil {
		return err
	}
	target, err := pendingBackend(dir)
	if err != nil {
		return err
	}
	if target != "" {
		idx.Backend = target
	}
	enabled := target != "" || idx.Generation != "" || inv.CrosscheckMode == "adaptive"
	audit := inv.CrosscheckMode != "off"
	if audit {
		p.GroupSize = checkGroupSize(inv.CrosscheckMode, p.GroupSize)
	}
	if enabled {
		inv.IndexBackend = idx.Backend
		if inv.IndexBackend == "" {
			inv.IndexBackend = "both"
		}
		inv.IndexPhase = idx.Phase
		if target != "" {
			inv.IndexPhase = "pending"
		}
		if inv.CrosscheckMode != "adaptive" && (deferred || !indexes.Reachable(ctx, inv.IndexBackend)) {
			inv.IndexPhase = "offline"
			if target != "" {
				inv.IndexPhase = "deferred"
			}
		}
	}
	var markdown, structure, knowledge, review, deltas []Step
	known := map[string]bool{}
	labels := map[string]string{}
	for _, a := range inv.graph.Artifacts {
		known[a.ID] = true
		labels[a.ID] = a.Label
	}
	for _, c := range inv.pending {
		for _, a := range c.Artifacts {
			known[a.ID] = true
			labels[a.ID] = a.Label
		}
	}
	textDocs, totalTokens := 0, 0
	reports, err := readReports(dir)
	if err != nil {
		return err
	}
	for i := range inv.Documents {
		d := &inv.Documents[i]
		d.Status = "ready"
		if d.Blocks == 0 {
			d.Status = "no_text"
			inv.Skipped++
			continue
		}
		textDocs++
		tokens := projection.Tokens(inv.text[d.ID])
		totalTokens += tokens
		if d.StructureSHA == "" {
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
	}
	// The requested boundary is inclusive. Finish here on every replan,
	// before adding AI tasks or prepending an index refresh.
	if inv.Until == "structure" || (inv.Until == "knowledge" && len(knowledge) == 0) {
		p.finish(inv)
		return nil
	}
	if schema.Version > 0 {
		var next Step
		if inv.Until == "knowledge" {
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
	if inv.Until == "knowledge" {
		p.finish(inv)
		return nil
	}
	if textDocs > 1 && (len(known) > 0 || len(knowledge) > 0) {
		if len(knowledge) == 0 {
			if err := inv.checkCoverage(dir, known, textDocs); err != nil {
				return err
			}
		}
		if audit && inv.Crosscheck == "" {
			for _, d := range inv.Documents {
				if d.Blocks > 0 {
					p.CheckDocuments = append(p.CheckDocuments, d.ID)
				}
			}
			p.Pairs = len(known) * textDocs
			groups := max(1, (len(known)+p.GroupSize-1)/p.GroupSize)
			p.Steps = append(p.Steps, Step{Action: "knowledge.crosscheck", Tokens: groups * totalTokens})
		}
	}
	if audit && enabled && inv.Crosscheck != "" && len(inv.pending) > 0 {
		steps, err := inv.verifications(dir)
		if err != nil {
			return err
		}
		p.Steps = append(p.Steps, steps...)
	}
	p.Steps = append(p.Steps, review...)
	refresh := len(markdown) > 0
	if !refresh {
		refresh, err = inv.projections(ctx, dir, schema.Active)
		if err != nil {
			return err
		}
	}
	refreshIndexes := false
	if enabled && textDocs > 0 && len(structure)+len(markdown) == 0 {
		v := inv.indexView
		if v == nil {
			v, err = makeView(ctx, dir, inv.graph, nil, edition{}, nil)
			if err != nil {
				return err
			}
		}
		cur, err := indexState(dir, inv, v)
		if err != nil {
			return err
		}
		if target != "" || cur.Snapshot != idx.Snapshot || cur.Head != idx.Head {
			if inv.IndexPhase == "offline" || inv.IndexPhase == "deferred" {
				inv.IndexPhase = "deferred"
			} else {
				inv.IndexPhase = "pending"
				refreshIndexes = true
			}
		}
	}
	if inv.discoveryTokens > 0 {
		p.Steps = append(p.Steps, Step{Action: "knowledge.discover", Tokens: inv.discoveryTokens})
	}
	p.Steps = append(p.Steps, inv.synthesisSteps...)
	if refreshIndexes {
		p.Steps = scheduleIndexRefresh(p.Steps)
	}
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

// A matching report remains useful context even when no new audit was requested.
func (inv *inventory) crosscheckID() string {
	if inv.Crosscheck == "" {
		return ""
	}
	return path.Base(path.Dir(inv.Crosscheck))
}

// Acceptance can merge IDs. A complete pre-review pass still covers the
// surviving identities. New proposals and changed source maps need a new pass.
func (inv *inventory) checkCoverage(dir *os.Root, known map[string]bool, n int) error {
	paths, err := fs.Glob(dir.FS(), "knowledge/crosschecks/*/report.json")
	if err != nil {
		return err
	}
	for _, name := range paths {
		var r struct {
			Schema   string
			Plan     CheckPlan
			Coverage CheckResult
		}
		raw, err := dir.ReadFile(name)
		if err != nil {
			return err
		}
		if digest(raw) != path.Base(path.Dir(name)) || json.Unmarshal(raw, &r) != nil || r.Schema != "genesis.crosscheck/v1" {
			return fmt.Errorf("invalid crosscheck report %s", name)
		}
		if inv.CrosscheckMode == "strict" && r.Plan.Mode == "adaptive" {
			continue
		}
		if len(r.Plan.Documents) != n || r.Coverage.Status != "reviewed" {
			continue
		}
		valid := true
		for _, doc := range r.Plan.Documents {
			d := inv.current[doc.ID]
			if d == nil || d.Revision != doc.Revision || d.SHA != doc.SourceSHA || d.StructureSHA != doc.StructureSHA {
				valid = false
				break
			}
		}
		for id := range inv.pending {
			if !slices.Contains(r.Plan.Changes, id) && !revisedBy(dir, id, r.Plan.Changes, path.Base(path.Dir(name))) {
				valid = false
			}
		}
		if !valid {
			continue
		}
		missing := maps.Clone(known)
		for _, group := range r.Plan.Groups {
			for _, a := range group {
				delete(missing, a.ID)
			}
		}
		if len(missing) == 0 {
			inv.Crosscheck = path.Dir(name) + "/index.md"
			inv.Findings = r.Coverage.Findings
			if r.Plan.Mode != "adaptive" {
				return nil
			}
		}
	}
	return nil
}

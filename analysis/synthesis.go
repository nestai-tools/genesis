package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

type SynthesisOptions struct {
	WorkflowOptions
	RetryRun string
	Plan     bool
	Override map[string]string
	Reason   string
}
type SynthesisHeader struct {
	Schema   string    `json:"schema"`
	Snapshot string    `json:"snapshot_sha256"`
	Model    Settings  `json:"model"`
	Groups   int       `json:"groups"`
	Recorded time.Time `json:"recorded_at"`
}
type Judgment struct {
	Actor    string    `json:"actor"`
	Decision string    `json:"decision"`
	Reason   string    `json:"reason"`
	At       time.Time `json:"at"`
}
type SynthesisResult struct {
	Status            string                   `json:"status"`
	Task              *Task                    `json:"task,omitempty"`
	Index             string                   `json:"index,omitempty"`
	Structural        *StructuralReport        `json:"structural_discovery,omitempty"`
	Temporal          *TemporalReport          `json:"temporal,omitempty"`
	TemporalDiscovery *TemporalDiscoveryReport `json:"temporal_discovery,omitempty"`
	Profiles          []string                 `json:"profiles,omitempty"`
	Reconcile         *ReconcileReport         `json:"reconcile,omitempty"`
	Facts             map[string]ReconcileFact `json:"facts,omitempty"`
	Counts            map[string]int           `json:"counts,omitempty"`
}

func judgment(actor, decision, reason string) Judgment {
	return Judgment{actor, decision, reason, time.Now().UTC()}
}
func validHistory(history []Judgment) bool {
	if len(history) == 0 {
		return false
	}
	for i, h := range history {
		if (i == 0) != (h.Actor == "ai") || blank(h.Reason) || h.At.IsZero() {
			return false
		}
	}
	return true
}
func current(h []Judgment) Judgment { return h[len(h)-1] }
func accepted(h []Judgment) bool    { return len(h) > 0 && current(h).Decision == "accept" }
func synthesisID(parts ...any) string {
	data, _ := json.Marshal(parts)
	return uuid.NewSHA1(uuid.NameSpaceURL, append([]byte("urn:genesis:"), data...)).String()
}
func (v *View) setStructuralSchema(b SchemaBundle) {
	v.structuralSchema = b
	v.structuralFingerprint = b.fingerprint()
}

func (v *View) synthesisKey(stage string) string {
	if stage == structuralStage {
		fingerprint := v.structuralFingerprint
		if fingerprint == "" {
			fingerprint = v.structuralSchema.fingerprint()
		}
		return digest([]byte(v.base + v.relationSnapshot + fingerprint))
	}
	if stage == "temporal-discovery" {
		return v.timeDiscoveryKey()
	}
	if stage == "temporal" {
		return v.base
	}
	// Reconciliation depends on accepted event identities, not review prose.
	ids := []string{v.base}
	for _, e := range v.Events {
		ids = append(ids, e.ID)
	}
	slices.Sort(ids[1:])
	key, _ := v.snapshotDigest(ids)
	return key
}
func (v *View) reportPath(stage string) string {
	return "knowledge/" + stage + "/" + v.synthesisKey(stage) + "/"
}
func (v *View) report(stage string) any {
	if stage == structuralStage && v.Structural != nil {
		return v.Structural
	}
	if stage == "temporal-discovery" && v.TemporalDiscovery != nil {
		return v.TemporalDiscovery
	}
	if stage == "temporal" && v.Temporal != nil {
		return v.Temporal
	}
	if stage == "reconcile" && v.Reconcile != nil {
		return v.Reconcile
	}
	return nil
}
func (v *View) synthesisResult(stage string) SynthesisResult {
	r := SynthesisResult{Status: "complete", Index: v.reportPath(stage) + "index.md", Counts: map[string]int{}}
	if stage == structuralStage {
		r.Structural = v.Structural
		if g := v.Structural.Global; g != nil {
			r.Counts["global_reviewed"] = 1
			for _, e := range g.Changes {
				r.Counts["global_"+current(e.History).Decision]++
			}
		} else {
			r.Counts["global_pending"] = 1
		}
		for _, f := range v.structural.effective {
			r.Counts[current(f.History).Decision]++
		}
		r.Counts["containers"] = len(v.structural.nodes)
		r.Counts["links"] = len(v.structural.edges)
		r.Counts["subjects"] = len(v.Structural.Findings)
		return r
	}
	if stage == "temporal-discovery" {
		r.TemporalDiscovery, r.Profiles = v.TemporalDiscovery, v.timeProfiles
		for _, f := range v.TemporalDiscovery.Findings {
			r.Counts[current(f.History).Decision]++
			if accepted(f.History) {
				r.Counts[f.Kind]++
			}
		}
	} else if stage == "temporal" {
		r.Temporal = v.Temporal
		r.Counts["events"] = len(v.Events)
		r.Counts["links"] = len(v.TimeLinks)
		for _, e := range v.Temporal.Events {
			r.Counts[current(e.History).Decision]++
		}
		for _, l := range v.Temporal.Links {
			r.Counts[current(l.History).Decision]++
		}
	} else {
		r.Reconcile, r.Facts = v.Reconcile, v.Compared
		for _, c := range v.Reconcile.Cases {
			r.Counts[current(c.History).Decision]++
		}
	}
	return r
}

func (v *View) checkEvents(r *TemporalReport) error {
	blocks := v.timeBlocks()
	check := func(c *Citation) (*temporalBlock, error) {
		b := blocks[blockID{c.DocumentID, c.Block}]
		expected, err := b.cite(c.Quote)
		if err != nil || *expected != *c {
			return nil, fmt.Errorf("invalid temporal citation %s", c.ID)
		}
		return b, nil
	}
	seen := map[string]bool{}
	events := map[string]string{}
	initial := map[string]bool{}
	for _, e := range r.Events {
		b, err := check(e.Source)
		if err != nil {
			return err
		}
		if _, _, err = e.bounds(); err != nil {
			return err
		}
		if e.ID != e.key() || seen[e.ID] || b.Artifacts[e.Artifact] == "" || !validTemporalHistory(e.History, e.Confidence == "high") {
			return fmt.Errorf("invalid event %s", e.ID)
		}
		seen[e.ID] = true
		events[e.ID] = e.Source.DocumentID
		initial[e.ID] = e.Confidence == "high" && e.History[0].Decision == "accept"
	}
	for _, l := range r.Links {
		if _, err := check(l.Source); err != nil {
			return err
		}
		if l.ID != l.key() || seen[l.ID] || l.From == l.To || events[l.From] != l.Source.DocumentID || events[l.To] != l.Source.DocumentID || !validTemporalHistory(l.History, initial[l.From] && initial[l.To]) {
			return fmt.Errorf("invalid temporal link %s", l.ID)
		}
		seen[l.ID] = true
	}
	var err error
	v.Events, v.TimeLinks, err = chronology(r.Events, r.Links, false)
	return err
}

// Resolve reports against the current graph, also when a pending report
// is about to be published in the same transaction as the Markdown views.
func (v *View) loadSynthesis(dir *os.Root, pending string, data []byte) error {
	return v.loadSynthesisWithSchema(dir, pending, data, nil)
}

// A plan already validated this schema and its decision history under the
// publication lock. Reuse that edition for both hierarchy and chronology.
func (v *View) loadSynthesisWithSchema(dir *os.Root, pending string, data []byte, active *SchemaBundle) error {
	v.Temporal, v.Reconcile, v.Events, v.TimeLinks, v.Compared = nil, nil, nil, nil, nil
	v.TemporalDiscovery, v.timeProfiles = nil, nil
	v.Snapshot = v.base
	if v.relationSnapshot != "" {
		v.Snapshot = v.relationSnapshot
	}
	v.Structural, v.structural = nil, nil
	for _, stage := range []string{structuralStage, "temporal", "temporal-discovery", "reconcile"} {
		if stage == structuralStage && pending != stage {
			if _, err := dir.Stat("knowledge/" + stage); os.IsNotExist(err) {
				continue
			}
		}
		if stage == "temporal-discovery" && v.Temporal == nil {
			continue
		}
		if (stage == structuralStage || stage == "temporal-discovery") && active == nil {
			s, err := readSchema(dir)
			if err != nil {
				return err
			}
			active = &s.Active
		}
		if stage == structuralStage {
			v.setStructuralSchema(*active)
		}
		if stage == "temporal-discovery" {
			v.timeProfiles = slices.Sorted(maps.Keys(active.Profiles))
			if len(v.timeProfiles) == 0 {
				v.timeProfiles = []string{"auto"}
			}
		}
		raw := data
		if stage != pending {
			var err error
			raw, err = wire.Read(dir, v.reportPath(stage)+"report.gfb")
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
		}
		key := v.synthesisKey(stage)
		if stage == structuralStage {
			var r StructuralReport
			if err := validate(stage, raw, &r); err != nil {
				return err
			}
			if r.Snapshot != key {
				return errors.New("invalid structural snapshot")
			}
			layer, err := v.compileStructure(v.structuralSchema, &r, false)
			if err != nil {
				return err
			}
			v.Structural, v.structural = &r, layer
		} else if stage == "temporal" {
			var r TemporalReport
			if err := validate(stage, raw, &r); err != nil {
				return err
			}
			if r.Snapshot != key {
				return errors.New("invalid temporal snapshot")
			}
			if err := v.checkEvents(&r); err != nil {
				return err
			}
			v.Temporal = &r
		} else if stage == "temporal-discovery" {
			var r TemporalDiscoveryReport
			if err := validate(stage, raw, &r); err != nil {
				return err
			}
			if r.Snapshot != key {
				return errors.New("invalid temporal discovery snapshot")
			}
			if err := v.checkTimeDiscovery(&r); err != nil {
				return err
			}
			v.TemporalDiscovery = &r
		} else {
			var r ReconcileReport
			if err := validate(stage, raw, &r); err != nil {
				return err
			}
			if r.Snapshot != key {
				return errors.New("invalid reconciliation snapshot")
			}
			if err := v.checkCases(&r); err != nil {
				return err
			}
			v.Reconcile = &r
		}
		v.Snapshot = digest(append([]byte(v.Snapshot), raw...))
	}
	return v.loadRefinements(dir)
}

func (v *View) correct(stage string, opt SynthesisOptions) error {
	found := 0
	apply := func(id string, h *[]Judgment) error {
		d, ok := opt.Override[id]
		if !ok {
			return nil
		}
		allowed := []string{"accept", "reject", "ambiguous"}
		if stage == "reconcile" {
			allowed = []string{"equivalent", "compatible", "changed", "conflict", "ambiguous", "unrelated"}
		}
		if !slices.Contains(allowed, d) {
			return fmt.Errorf("invalid %s verdict %q", stage, d)
		}
		found++
		*h = append(*h, judgment("manual", d, opt.Reason))
		return nil
	}
	if stage == structuralStage {
		if g := v.Structural.Global; g != nil {
			for i, e := range g.Changes {
				if err := apply(e.ID, &g.Changes[i].History); err != nil {
					return err
				}
			}
		}
		for i, f := range v.Structural.Findings {
			if err := apply(f.ID, &v.Structural.Findings[i].History); err != nil {
				return err
			}
		}
	} else if stage == "temporal" {
		active := map[string]bool{}
		for i, e := range v.Temporal.Events {
			if err := apply(e.ID, &v.Temporal.Events[i].History); err != nil {
				return err
			}
			active[e.ID] = accepted(v.Temporal.Events[i].History)
		}
		for i, l := range v.Temporal.Links {
			if opt.Override[l.ID] == "accept" && (!active[l.From] || !active[l.To]) {
				return fmt.Errorf("accept both events before accepting link %s", l.ID)
			}
			if err := apply(l.ID, &v.Temporal.Links[i].History); err != nil {
				return err
			}
		}
	} else if stage == "temporal-discovery" {
		for i, f := range v.TemporalDiscovery.Findings {
			if err := apply(f.ID, &v.TemporalDiscovery.Findings[i].History); err != nil {
				return err
			}
		}
	} else {
		for i, c := range v.Reconcile.Cases {
			if err := apply(c.ID, &v.Reconcile.Cases[i].History); err != nil {
				return err
			}
		}
	}
	if found != len(opt.Override) {
		return fmt.Errorf("unknown %s review ID", stage)
	}
	return nil
}

func publishSynthesis(ctx context.Context, dir *os.Root, lock *workspace.RevisionLock, v *View, stage string, report any) error {
	data, err := encode(stage, report)
	if err != nil {
		return err
	}
	base := v.reportPath(stage)
	prev := map[string][]byte{}
	if v.report(stage) != nil {
		for _, name := range []string{"report.gfb", "index.md"} {
			key := base + name
			original, err := wire.Read(dir, key)
			if err != nil {
				return err
			}
			prev[wire.PriorName(key, original)] = original
		}
	}
	if stage == structuralStage && v.structural != nil {
		for _, n := range v.structural.nodes {
			prev[n.Card] = n.markdown()
		}
	}
	if err := v.loadSynthesis(dir, stage, data); err != nil {
		return err
	}
	files := map[string][]byte{base + "report.gfb": data, base + "index.md": []byte(v.synthesisMarkdown(stage))}
	if stage == structuralStage {
		if err := v.structuralFiles(dir, files, prev); err != nil {
			return err
		}
	}
	if err := navigation(dir, files); err != nil {
		return err
	}
	_, next, prior, err := prepareViews(ctx, dir, v, false)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return publishLocal(ctx, dir, lock, "knowledge: "+stage+" review", files, prev, workspace.ProjectionFiles{Next: next, Previous: prior})
}

// Temporal extracts time information and submits it to an independent reviewer.
func Temporal(ctx context.Context, root string, opt SynthesisOptions, generate Generate) (SynthesisResult, error) {
	return synthesize(ctx, root, "temporal", opt, generate)
}

// TemporalDiscovery runs only when explicitly selected. It never schedules Temporal.
func TemporalDiscovery(ctx context.Context, root string, opt SynthesisOptions, generate Generate) (SynthesisResult, error) {
	if opt.Plan && (generate != nil || len(opt.Override) > 0 || opt.Ticket != "") {
		return SynthesisResult{}, errors.New("use plan without a provider, override or ticket")
	}
	return synthesize(ctx, root, "temporal-discovery", opt, generate)
}

// Reconcile compares primary facts and reviewed events across current sources.
func Reconcile(ctx context.Context, root string, opt SynthesisOptions, generate Generate) (SynthesisResult, error) {
	return synthesize(ctx, root, "reconcile", opt, generate)
}
func synthesize(ctx context.Context, root, stage string, opt SynthesisOptions, generate Generate) (SynthesisResult, error) {
	var out SynthesisResult
	if opt.RetryRun != "" && (stage != "temporal-discovery" || len(opt.Override) > 0 || opt.Ticket != "" || generate == nil && !opt.Plan) {
		return out, errors.New("retry requires temporal discovery with a provider or plan")
	}
	if err := opt.defaults(root, generate); err != nil {
		return out, err
	}
	override := len(opt.Override) > 0
	if override && (blank(opt.Reason) || opt.Ticket != "") || !override && opt.Reason != "" {
		return out, errors.New("use override with a reason and without a ticket")
	}
	var structural structuralInput
	var temporal []temporalGroup
	var discovery timeDiscoveryInput
	var compare []reconcileGroup
	var header SynthesisHeader
	view := func(dir *os.Root, inv *inventory) (*View, error) {
		for _, d := range inv.Documents {
			if d.Blocks > 0 && (d.KnowledgeRevision != d.Revision || !d.Markdown || len(d.Changes) > 0) {
				return nil, fmt.Errorf("finish extraction and identity review for %s first", d.ID)
			}
		}
		v, err := inv.view(ctx, dir)
		if err == nil && stage == structuralStage {
			state, err := readSchema(dir)
			if err != nil {
				return nil, err
			}
			v.setStructuralSchema(state.Active)
		}
		return v, err
	}
	err := inspect(ctx, root, func(dir *os.Root, lock *workspace.RevisionLock, inv *inventory) error {
		v, err := view(dir, inv)
		if err != nil {
			return err
		}
		if stage == "temporal-discovery" && v.Temporal == nil {
			return errors.New("run genesis knowledge temporal first")
		}
		if stage == structuralStage && v.Structural != nil && v.Structural.Global == nil && !override {
			if opt.Plan {
				out = SynthesisResult{Status: "planned", Counts: v.globalPlan(), Index: v.reportPath(stage) + "index.md"}
				return nil
			}
			structural = structuralInput{view: v, schema: v.structuralSchema, prior: refinementHash(v.Structural)}
			header = v.Structural.SynthesisHeader
			return nil
		}
		if v.report(stage) != nil {
			if stage == structuralStage && opt.Plan {
				out = SynthesisResult{Status: "planned", Index: v.reportPath(stage) + "index.md", Counts: map[string]int{"groups": 0, "subjects": 0}}
				return nil
			}
			if stage == "temporal-discovery" && opt.Plan {
				out = SynthesisResult{Status: "planned", Profiles: v.timeProfiles, Index: v.reportPath(stage) + "index.md", Counts: map[string]int{"groups": 0, "events": len(v.Events)}}
				return nil
			}
			if opt.Ticket != "" {
				return errors.New("stale ticket, report already published")
			}
			if override {
				if err := v.correct(stage, opt); err != nil {
					return err
				}
				if err := publishSynthesis(ctx, dir, lock, v, stage, v.report(stage)); err != nil {
					return err
				}
			}
			out = v.synthesisResult(stage)
			return nil
		}
		if override {
			return fmt.Errorf("no current %s report", stage)
		}
		if stage == structuralStage {
			structural = v.structuralInput(v.structuralSchema)
			if opt.Plan {
				out.Status = "planned"
				out.Counts = structural.plan()
				return nil
			}
		} else if stage == "temporal" {
			temporal = v.temporalGroups()
		} else if stage == "temporal-discovery" {
			discovery = timeDiscoveryInput{v.timeProfiles, v.eventMap(), v.TimeLinks, v.timeGroups()}
			if opt.Plan && opt.RetryRun == "" {
				out.Status = "planned"
				out.Profiles = v.timeProfiles
				out.Counts = discovery.plan()
				return nil
			}
		} else {
			v.eachReconcileGroup(func(g reconcileGroup) { compare = append(compare, g) })
		}
		header = SynthesisHeader{Schema: "genesis." + stage + "/v1", Model: opt.Settings, Snapshot: v.synthesisKey(stage), Groups: len(structural.groups) + len(temporal) + len(compare) + len(discovery.groups)}
		if header.Groups == 0 {
			if opt.Ticket != "" {
				return errors.New("stale ticket, no candidates")
			}
			out.Status = "no_candidates"
		}
		return nil
	})
	if err != nil || out.Status != "" {
		return out, err
	}
	var tracker *progressTracker
	phase := "failed"
	if _, nested := ctx.Value(taskKey{}).(taskReporter); !nested && generate != nil {
		tracker, err = beginProgress(ctx, root, "step")
		if err != nil {
			return out, err
		}
		defer func() { tracker.close(phase) }()
	}
	if opt.RetryRun != "" {
		out.Counts, err = discovery.checkRetry(ctx, root, header, opt.RetryRun, opt.Plan)
		if err != nil {
			return out, err
		}
		if opt.Plan {
			out.Status = "planned"
			return out, nil
		}
	}
	if tracker != nil {
		tracker.snapshot.Workers = opt.Workers
		tracker.model(opt.Settings)
		tracker.stage([]Step{{Action: "knowledge." + stage}})
		ctx = tracker.task(ctx, 0)
		generate = limitCalls(generate, opt.Workers)
	}
	var report any
	var task *Task
	if stage == structuralStage {
		report, task, err = structural.run(ctx, root, header, opt.WorkflowOptions, generate)
	} else if stage == "temporal-discovery" {
		report, task, err = discovery.run(ctx, root, header, opt.WorkflowOptions, generate)
	} else {
		report, task, err = runSynthesis(ctx, root, stage, header, temporal, compare, opt.WorkflowOptions, generate)
	}
	if errors.Is(err, ErrBlocked) {
		phase = "blocked"
	}
	if err != nil {
		return out, err
	}
	if task != nil {
		return SynthesisResult{Status: "pending", Task: task}, nil
	}
	err = inspect(ctx, root, func(dir *os.Root, lock *workspace.RevisionLock, inv *inventory) error {
		v, err := view(dir, inv)
		if err != nil {
			return err
		}
		if v.synthesisKey(stage) != header.Snapshot {
			return errors.New("knowledge changed during analysis, prepare again")
		}
		if structural.prior != "" && structural.prior != refinementHash(v.Structural) {
			return errors.New("structural decisions changed during global review, prepare again")
		}
		if v.report(stage) == nil || structural.prior != "" {
			if err := publishSynthesis(ctx, dir, lock, v, stage, report); err != nil {
				return err
			}
		}
		out = v.synthesisResult(stage)
		return nil
	})
	if err == nil && tracker != nil {
		phase = "complete"
		reportTask(ctx, func(p *TaskProgress) { p.Finished = true })
	}
	return out, err
}

// SynthesisProgress also separates a whole-hierarchy pass from local batches.
type SynthesisProgress struct {
	ReusedWindows  int `json:"reused_windows,omitempty"`
	ReusedVerdicts int `json:"reused_verdicts,omitempty"`
	ReusedPaths    int `json:"reused_paths,omitempty"`
	GlobalItems    int `json:"global_items,omitempty"`
	GlobalChanges  int `json:"global_changes,omitempty"`
	PageImages     int `json:"page_images,omitempty"`
	Events         int `json:"events"`
	Links          int `json:"links"`
	Reviewed       int `json:"reviewed"`
	Cases          int `json:"cases"`
	Conflicts      int `json:"conflicts"`
	Ambiguous      int `json:"ambiguous"`
}

func runSynthesis(ctx context.Context, root, stage string, header SynthesisHeader, temporal []temporalGroup, compare []reconcileGroup, opt WorkflowOptions, generate Generate) (any, *Task, error) {
	batches := make([]workflowBatch, 0, header.Groups)
	for i := range temporal {
		g := &temporal[i]
		if generate == nil {
			batches = append(batches, temporalBatch(ctx, g))
		}
	}
	if stage == "temporal" && generate != nil {
		n, err := runTemporalPipeline(ctx, root, header.Snapshot, temporal, opt, generate)
		if err != nil {
			return nil, nil, err
		}
		header.Groups = n
		return temporalReport(header, temporal), nil, nil
	}
	for i := range compare {
		g := &compare[i]
		batches = append(batches, workflowBatch{input: *g, adaptive: true, apply: func(raw []byte) error {
			if err := g.assess(raw); err != nil {
				return err
			}
			reportTask(ctx, func(p *TaskProgress) {
				p.Synthesis.Cases += len(g.cases)
				for _, c := range g.cases {
					switch current(c.History).Decision {
					case "conflict":
						p.Synthesis.Conflicts++
					case "ambiguous":
						p.Synthesis.Ambiguous++
					}
				}
			})
			return nil
		}})
	}
	task, err := exchangePhase(ctx, root, stage, header.Snapshot, &opt, generate, batches, 0)
	if err != nil || task != nil {
		return nil, task, err
	}
	var reviews []workflowBatch
	for i := range temporal {
		g := &temporal[i]
		if len(g.Events) == 0 {
			continue
		}
		g.Stage = "temporal-review"
		reviews = append(reviews, temporalReviewBatch(ctx, g))
	}
	if len(reviews) > 0 {
		task, err = exchangePhase(ctx, root, "temporal-review", header.Snapshot, &opt, generate, reviews, len(batches))
		if err != nil || task != nil {
			return nil, task, err
		}
	}
	if opt.Ticket != "" {
		return nil, nil, errors.New("stale ticket, prepare again")
	}
	if stage == "temporal" {
		return temporalReport(header, temporal), nil, nil
	}
	header.Recorded = time.Now().UTC()
	r := &ReconcileReport{header, []ReconcileCase{}}
	for _, g := range compare {
		r.Cases = append(r.Cases, g.cases...)
	}
	return r, nil, nil
}

func temporalReport(header SynthesisHeader, groups []temporalGroup) *TemporalReport {
	header.Recorded = time.Now().UTC()
	r := &TemporalReport{header, []Event{}, []TemporalLink{}}
	for _, g := range groups {
		r.Events = append(r.Events, g.Events...)
		r.Links = append(r.Links, g.Links...)
	}
	return r
}

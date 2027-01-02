package analysis

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

type DiscoveryProgress struct {
	ReusedComparisons int    `json:"reused_comparisons,omitempty"`
	FallbackCalls     int    `json:"fallback_calls,omitempty"`
	FallbackModel     string `json:"fallback_model,omitempty"`
	Proposed          int    `json:"proposed"`
	Reviewed          int    `json:"reviewed"`
	Accepted          int    `json:"accepted"`
	Ambiguous         int    `json:"ambiguous"`
	Rejected          int    `json:"rejected"`
	Explicit          int    `json:"explicit"`
}

type DiscoveryOptions struct {
	WorkflowOptions
	Plan     bool
	Override map[string]string
	Reason   string
}
type HierarchyPass struct {
	SchemaSHA string   `json:"schema_sha256"`
	Groups    int      `json:"groups"`
	Model     Settings `json:"model"`
}

type DiscoveryReport struct {
	Schema         string         `json:"schema"`
	Snapshot       string         `json:"snapshot_sha256"`
	LegacyReport   string         `json:"crosscheck_sha256,omitempty"`
	Model          Settings       `json:"model"`
	Fallback       *Settings      `json:"fallback,omitempty"`
	FallbackGroups []int          `json:"fallback_groups,omitempty"`
	Comparisons    int            `json:"comparisons,omitempty"`
	Groups         int            `json:"groups"`
	Hierarchy      *HierarchyPass `json:"hierarchy,omitempty"`
	Proposals      []Inference    `json:"proposals"`
}
type DiscoveryResult struct {
	Comparisons   int              `json:"comparisons,omitempty"`
	PendingGroups int              `json:"pending_groups"`
	Hierarchy     *HierarchyAudit  `json:"hierarchy,omitempty"`
	Status        string           `json:"status"`
	Task          *Task            `json:"task,omitempty"`
	Report        *DiscoveryReport `json:"report,omitempty"`
	Index         string           `json:"index,omitempty"`
	Inferred      int              `json:"inferred"`
	Ambiguous     int              `json:"ambiguous"`
}

func (r DiscoveryReport) result() DiscoveryResult {
	// Keep the archive reference only in the stored record for validation.
	r.LegacyReport = ""
	out := DiscoveryResult{Comparisons: r.Comparisons, Status: "complete", Report: &r, Index: discoveryPath(r.Snapshot) + "index.md"}
	for _, p := range r.Proposals {
		switch p.verdict() {
		case "accept":
			out.Inferred++
		case "ambiguous":
			out.Ambiguous++
		}
	}
	return out
}

func discoveryPath(snapshot string) string { return "knowledge/discoveries/" + snapshot + "/" }

func discoveryView(ctx context.Context, dir *os.Root, inv *inventory) (*View, error) {
	docs := 0
	for _, d := range inv.Documents {
		if d.Blocks == 0 {
			continue
		}
		docs++
		if d.KnowledgeRevision != d.Revision || !d.Markdown || len(d.Changes) > 0 {
			return nil, fmt.Errorf("finish extraction and identity review for %s first", d.ID)
		}
	}
	if docs == 0 {
		return nil, errors.New("discovery needs an approved text document")
	}
	return inv.view(ctx, dir)
}

// Inspect membership locally. Only Structural Discovery asks a model about
// missing parents, including those with no suitable existing container.
func (v *View) discoveryWork(ctx context.Context, b SchemaBundle, yield func(discoveryGroup)) (HierarchyAudit, error) {
	if v.discovery == nil {
		pack := discoveryPacker{yield: yield}
		if err := v.eachDiscoveryGroup(ctx, pack.push); err != nil {
			return HierarchyAudit{}, err
		}
		pack.flush()
	}
	return v.withStructure().hierarchyAudit(b), nil
}

// Discover proposes bridges, then submits them to a separate reviewer.
// No model is called under the repository lock. Only the complete, reviewed
// report and all of its views are published, in the same Git transaction.
func Discover(ctx context.Context, root string, opt DiscoveryOptions, generate Generate) (DiscoveryResult, error) {
	var out DiscoveryResult
	if opt.Plan && (generate != nil || opt.Ticket != "" || len(opt.Override) > 0) {
		return out, errors.New("discovery plan is read-only")
	}
	if err := opt.defaults(root, generate); err != nil {
		return out, err
	}
	if fb := opt.DiscoveryFallback; fb != nil {
		if generate == nil || fb.Generate == nil || fb.Settings.Provider != opt.Provider || fb.Settings.Language != opt.Language || blank(fb.Settings.Model) || fb.Settings.Model == opt.Model || len(opt.Override) > 0 {
			return out, errors.New("discovery fallback requires a different model with the same provider and language")
		}
	}
	override := len(opt.Override) > 0
	if override && (blank(opt.Reason) || opt.Ticket != "") || !override && opt.Reason != "" {
		return out, errors.New("use override with a reason and without a ticket")
	}
	var groups []discoveryGroup
	var report DiscoveryReport
	var schemaHash string
	err := inspect(ctx, root, func(dir *os.Root, lock *workspace.RevisionLock, inv *inventory) error {
		v, err := discoveryView(ctx, dir, inv)
		if err != nil {
			return err
		}
		if override {
			if v.discovery == nil {
				return errors.New("no reviewed discovery for this snapshot")
			}
			r := v.discovery
			found := 0
			for i, p := range r.Proposals {
				decision, ok := opt.Override[p.ID]
				if !ok {
					continue
				}
				if decision != "accept" && decision != "reject" && decision != "ambiguous" {
					return fmt.Errorf("unknown decision %q", decision)
				}
				found++
				r.Proposals[i].History = append(p.History, RelationDecision{"manual", decision, opt.Reason})
			}
			if found != len(opt.Override) {
				return errors.New("unknown discovery proposal ID")
			}
			out = r.result()
			return publishDiscovery(ctx, dir, lock, v, r)
		}
		schema, err := readSchema(dir)
		if err != nil {
			return err
		}
		schemaHash = schema.Hash
		audit, err := v.discoveryWork(ctx, schema.Active, func(g discoveryGroup) { groups = append(groups, g) })
		if err != nil {
			return err
		}
		for _, g := range groups {
			out.Comparisons += g.comparisons()
		}
		if opt.Plan {
			out.Status = "planned"
			out.PendingGroups = len(groups)
			out.Hierarchy = &audit
			if v.discovery != nil {
				out.Index = v.discovery.result().Index
			}
			return nil
		}
		if v.discovery != nil {
			if opt.Ticket != "" {
				return errors.New("stale ticket, discovery already published")
			}
			out = v.discovery.result()
			if audit.Checked > 0 {
				out.Hierarchy = &audit
			}
			return nil
		}
		if len(groups) == 0 {
			if opt.Ticket != "" {
				return errors.New("stale discovery ticket")
			}
			out.Status = "no_candidates"
			if audit.Checked > 0 {
				out.Hierarchy = &audit
			}
			return nil
		}
		report = DiscoveryReport{Schema: "genesis.discovery/v1", Snapshot: v.base, Model: opt.Settings, Groups: len(groups), Proposals: []Inference{}}
		report.Comparisons = out.Comparisons
		return nil
	})
	if err != nil || out.Status != "" {
		return out, err
	}
	// Standalone discovery reports to the same dashboard as process. When
	// nested, use the outer task and its worker pool.
	var tracker *progressTracker
	phase := "failed"
	if _, nested := ctx.Value(taskKey{}).(taskReporter); !nested && generate != nil {
		tracker, err = beginProgress(ctx, root, "step")
		if err != nil {
			return out, err
		}
		defer func() { tracker.close(phase) }()
		tracker.snapshot.Workers = opt.Workers
		tracker.model(opt.Settings)
		tracker.stage([]Step{{Action: "knowledge.discover"}})
		ctx = tracker.task(ctx, 0)
	}
	if generate != nil {
		pool := newCallPool(opt.Workers)
		generate = pool.wrap(generate)
		if opt.DiscoveryFallback != nil {
			fb := *opt.DiscoveryFallback
			fb.Generate = pool.wrap(fb.Generate)
			opt.DiscoveryFallback = &fb
		}
	}
	task, err := runDiscovery(ctx, root, &report, groups, opt.WorkflowOptions, generate)
	if errors.Is(err, ErrBlocked) {
		phase = "blocked"
	}
	if err != nil {
		return out, err
	}
	if task != nil {
		return DiscoveryResult{Status: "pending", Task: task}, nil
	}
	err = inspect(ctx, root, func(dir *os.Root, lock *workspace.RevisionLock, inv *inventory) error {
		v, err := discoveryView(ctx, dir, inv)
		if err != nil {
			return err
		}
		schema, err := readSchema(dir)
		if err != nil {
			return err
		}
		if schema.Hash != schemaHash || v.base != report.Snapshot {
			return errors.New("knowledge changed during discovery, prepare again")
		}
		if v.discovery != nil {
			return errors.New("discovery decisions changed, prepare again")
		}
		if err := publishDiscovery(ctx, dir, lock, v, &report); err != nil {
			return err
		}
		out = report.result()
		a := v.withStructure().hierarchyAudit(schema.Active)
		if a.Checked > 0 {
			out.Hierarchy = &a
		}
		return nil
	})
	if err == nil && tracker != nil {
		phase = "complete"
		reportTask(ctx, func(p *TaskProgress) { p.Finished = true })
	}
	return out, err
}

func runDiscovery(ctx context.Context, root string, r *DiscoveryReport, groups []discoveryGroup, opt WorkflowOptions, generate Generate) (*Task, error) {
	key := r.Snapshot + "/"
	var cache *comparisonCache
	if generate != nil {
		var err error
		cache, err = openComparisonCache(root, opt.Settings)
		if err != nil {
			return nil, err
		}
		defer cache.dir.Close()
	}
	batches := make([]workflowBatch, len(groups))
	finish := make([]func(), len(groups))
	reused := 0
	for i := range groups {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var hits int
		batches[i], finish[i], hits = discoveryBatch(&groups[i], r.Snapshot, cache)
		reused += hits
	}
	reportTask(ctx, func(p *TaskProgress) { p.Discovery.ReusedComparisons = reused })
	task, err := exchangePhase(ctx, root, "discovery", key, &opt, generate, batches, 0)
	if err != nil || task != nil {
		return task, err
	}
	// Deduplicate after all workers finish, in stable graph order.
	seen := map[string]bool{}
	for _, p := range r.Proposals {
		seen[p.ID] = true
	}
	var reviews []workflowBatch
	for i := range groups {
		finish[i]()
		g := &groups[i]
		kept := g.Proposals[:0]
		for _, p := range g.Proposals {
			if !seen[p.ID] {
				kept = append(kept, p)
				seen[p.ID] = true
			}
		}
		g.Proposals = kept
		if len(kept) == 0 {
			continue
		}
		g.Stage = "discovery-review"
		var window func(int, int, string) workflowBatch
		window = func(lo, hi int, path string) workflowBatch {
			// Only proposals are partitioned. Each verdict retains the entire
			// premise graph, existing links and independent local ID dictionary.
			part := *g
			part.Proposals = g.Proposals[lo:hi:hi]
			b := workflowBatch{input: part, partID: path, units: hi - lo, expected: 300 + (hi-lo)*200, adaptive: true, onFallback: func() { g.usedFallback = true }, apply: func(raw []byte) error {
				if err := part.review(raw); err != nil {
					return err
				}
				reportTask(ctx, func(p *TaskProgress) {
					for _, item := range part.Proposals {
						d := &p.Discovery
						d.Reviewed++
						switch item.verdict() {
						case "accept":
							d.Accepted++
						case "reject":
							d.Rejected++
						case "ambiguous":
							d.Ambiguous++
						case "explicit":
							d.Explicit++
						}
					}
				})
				return nil
			}}
			if generate != nil {
				b.cacheScope = part.cacheScope()
				b.input = part.providerInput()
			}
			if hi-lo > 1 {
				b.split = func() (workflowBatch, workflowBatch) {
					mid := (lo + hi) / 2
					return window(lo, mid, path+"L"), window(mid, hi, path+"R")
				}
			}
			return b
		}
		b := window(0, len(kept), "")
		reviews = append(reviews, b)
	}
	reportTask(ctx, func(p *TaskProgress) { p.Discovery.Proposed = len(seen) - len(r.Proposals) })
	task, err = exchangePhase(ctx, root, "discovery-review", key, &opt, generate, reviews, len(batches))
	if err != nil || task != nil {
		return task, err
	}
	if opt.Ticket != "" {
		return nil, errors.New("stale discovery ticket, prepare again")
	}
	for i, g := range groups {
		if g.usedFallback {
			r.Fallback = &opt.DiscoveryFallback.Settings
			r.FallbackGroups = append(r.FallbackGroups, max(0, r.Groups-len(groups))+i+1)
		}
		r.Proposals = append(r.Proposals, g.Proposals...)
	}
	return nil, nil
}

func (v *View) loadDiscovery(dir *os.Root) error {
	data, err := wire.Read(dir, discoveryPath(v.base)+"report.gfb")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var report DiscoveryReport
	if err := validate("discovery", data, &report); err != nil {
		return err
	}
	return v.applyDiscovery(dir, &report, data)
}

func (v *View) applyDiscovery(dir *os.Root, r *DiscoveryReport, raw []byte) error {
	if r.Snapshot != v.base {
		return errors.New("invalid discovery snapshot")
	}
	if r.Comparisons != 0 && (r.Comparisons < r.Groups || r.Comparisons > 4*r.Groups) {
		return errors.New("invalid discovery comparison count")
	}
	legacy, err := v.archivedRelations(dir, r.LegacyReport)
	if err != nil {
		return err
	}
	v.Inferred = map[string][]Fact{}
	var b SchemaBundle
	if r.Hierarchy != nil {
		if r.Hierarchy.Groups > r.Groups {
			return errors.New("invalid hierarchy group count")
		}
		b, err = readSchemaVersion(dir, r.Hierarchy.SchemaSHA)
		if err != nil {
			return err
		}
		if err = v.guardHierarchy(b, r, false); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, p := range r.Proposals {
		if p.ID != p.id(v.base) || seen[p.ID] {
			return fmt.Errorf("invalid or duplicate inference %q", p.ID)
		}
		seen[p.ID] = true
		sources, err := v.inferenceSources(b, p)
		if err != nil {
			return err
		}
		for i, d := range p.History {
			guard := d.Actor == "genesis"
			if (i == 0) != (d.Actor == "ai") || i > 0 && d.Decision == "explicit" || guard && (i != 1 || p.Kind != "hierarchy" || d.Decision != "ambiguous" || p.History[0].Decision != "accept") {
				return fmt.Errorf("invalid verdict history for %s", p.ID)
			}
		}
		if p.verdict() != "accept" {
			continue
		}
		g := discoveryGroup{Existing: v.Rows[p.Subject]}
		if legacy[p.key()] || g.direct(p.PremiseRelation) || p.History[0].Decision == "explicit" || len(p.History) == 1 && p.Confidence != "high" {
			return fmt.Errorf("cannot publish explicit, duplicate or unconfirmed inference %s", p.ID)
		}
		f := Fact{ID: p.ID, Kind: "inferred", Subject: p.Subject, Target: p.Target, Predicate: p.Predicate, Sources: sources, Reason: p.Reason, Confidence: p.Confidence}
		v.Inferred[p.Subject] = append(v.Inferred[p.Subject], f)
		v.Inferred[p.Target] = append(v.Inferred[p.Target], f)
	}
	v.discovery = r
	v.relationSnapshot = digest(append([]byte(v.base), raw...))
	return nil
}

func publishDiscovery(ctx context.Context, dir *os.Root, lock *workspace.RevisionLock, v *View, r *DiscoveryReport) error {
	data, err := encode("discovery", r)
	if err != nil {
		return err
	}
	base := discoveryPath(r.Snapshot)
	previous := map[string][]byte{}
	if v.discovery != nil {
		for _, file := range []string{"report.gfb", "index.md"} {
			key := base + file
			original, err := wire.Read(dir, key)
			if err != nil {
				return err
			}
			previous[wire.PriorName(key, original)] = original
		}
	}
	if err := v.applyDiscovery(dir, r, data); err != nil {
		return err
	}
	if err := v.loadSynthesis(dir, "", nil); err != nil {
		return err
	}
	files := map[string][]byte{base + "report.gfb": data, base + "index.md": r.markdown(dir, v)}
	if err := v.inferenceCards(dir, files, previous); err != nil {
		return err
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
	return publishLocal(ctx, dir, lock, "knowledge: review inferred relations", files, previous, workspace.ProjectionFiles{Next: next, Previous: prior})
}

func (r *DiscoveryReport) markdown(dir *os.Root, v *View) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# Relation Discovery · %d\n\n[Indeks wiedzy](../../index.md) · [Raport FlatBuffers](report.gfb)", len(r.Proposals))
	if r.Fallback != nil {
		fmt.Fprintf(&b, " · Fallback %s (%d groups)", plain(r.Fallback.Model), len(r.FallbackGroups))
	}
	b.WriteString("\n\n")
	for _, p := range r.Proposals {
		fmt.Fprintf(&b, "## %s · %s → %s → %s\n\n`%s` · %s · %s\n\n%s\n\n", p.verdict(), plain(v.ByID[p.Subject].Label), plain(p.Predicate), plain(v.ByID[p.Target].Label), p.ID, p.Kind, p.Confidence, plain(p.Reason))
		var sources []*Citation
		if p.Kind == "hierarchy" {
			sources, _ = v.hierarchySources(p)
		} else {
			sources, _ = p.support(p.Via, v.Rows[p.Via])
		}
		for _, c := range sources {
			fmt.Fprintf(&b, "- [%s r%d](../../evidence/%s%s) · %s\n", plain(c.DocumentID), c.Revision, c.ID, evidenceFormat(dir, c.ID).ext(), plain(c.Quote))
		}
		for _, d := range p.History {
			fmt.Fprintf(&b, "\n**%s · %s** · %s\n", d.Actor, d.Decision, plain(d.Reason))
		}
		b.WriteString("\n")
	}
	return []byte(b.String())
}

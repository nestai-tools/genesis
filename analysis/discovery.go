package analysis

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/nestai-tools/genesis/internal/workspace"
)

type DiscoveryProgress struct {
	FallbackCalls int    `json:"fallback_calls,omitempty"`
	FallbackModel string `json:"fallback_model,omitempty"`
	Proposed      int    `json:"proposed"`
	Reviewed      int    `json:"reviewed"`
	Accepted      int    `json:"accepted"`
	Ambiguous     int    `json:"ambiguous"`
	Rejected      int    `json:"rejected"`
	Explicit      int    `json:"explicit"`
}

type DiscoveryOptions struct {
	WorkflowOptions
	Override map[string]string
	Reason   string
}

type DiscoveryReport struct {
	Schema         string      `json:"schema"`
	Snapshot       string      `json:"snapshot_sha256"`
	Crosscheck     string      `json:"crosscheck_sha256,omitempty"`
	Model          Settings    `json:"model"`
	Fallback       *Settings   `json:"fallback,omitempty"`
	FallbackGroups []int       `json:"fallback_groups,omitempty"`
	Groups         int         `json:"groups"`
	Proposals      []Inference `json:"proposals"`
}
type DiscoveryResult struct {
	Status    string           `json:"status"`
	Task      *Task            `json:"task,omitempty"`
	Report    *DiscoveryReport `json:"report,omitempty"`
	Index     string           `json:"index,omitempty"`
	Inferred  int              `json:"inferred"`
	Ambiguous int              `json:"ambiguous"`
}

func (r *DiscoveryReport) result() DiscoveryResult {
	out := DiscoveryResult{Status: "complete", Report: r, Index: discoveryPath(r.Snapshot) + "index.md"}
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
	if docs < 2 {
		return nil, errors.New("discovery needs at least two approved text documents")
	}
	known := map[string]bool{}
	for _, a := range inv.graph.Artifacts {
		known[a.ID] = true
	}
	if err := inv.checkCoverage(dir, known, docs); err != nil {
		return nil, err
	}
	return makeView(ctx, dir, inv.graph, nil, edition{}, nil)
}

// Discover proposes bridges, then submits them to a separate reviewer.
// No model is called under the repository lock. Only the complete, reviewed
// report and all of its views are published, in the same Git transaction.
func Discover(ctx context.Context, root string, opt DiscoveryOptions, generate Generate) (DiscoveryResult, error) {
	var out DiscoveryResult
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
		if v.discovery != nil {
			if opt.Ticket != "" {
				return errors.New("stale ticket, discovery already published")
			}
			out = v.discovery.result()
			return nil
		}
		err = v.eachDiscoveryGroup(ctx, dir, inv.crosscheckID(), func(g discoveryGroup) { groups = append(groups, g) })
		if err != nil {
			return err
		}
		if len(groups) == 0 {
			if opt.Ticket != "" {
				return errors.New("stale discovery ticket")
			}
			out.Status = "no_candidates"
			return nil
		}
		report = DiscoveryReport{Schema: "genesis.discovery/v1", Snapshot: v.base, Crosscheck: inv.crosscheckID(), Model: opt.Settings, Groups: len(groups), Proposals: []Inference{}}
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
		if v.base != report.Snapshot || inv.crosscheckID() != report.Crosscheck {
			return errors.New("knowledge or cross-check changed during discovery, prepare again")
		}
		if v.discovery != nil {
			out = v.discovery.result()
			return nil
		}
		if err := publishDiscovery(ctx, dir, lock, v, &report); err != nil {
			return err
		}
		out = report.result()
		return nil
	})
	if err == nil && tracker != nil {
		phase = "complete"
		reportTask(ctx, func(p *TaskProgress) { p.Finished = true })
	}
	return out, err
}

func runDiscovery(ctx context.Context, root string, r *DiscoveryReport, groups []discoveryGroup, opt WorkflowOptions, generate Generate) (*Task, error) {
	key := r.Snapshot + "/" + r.Crosscheck
	batches := make([]workflowBatch, len(groups))
	for i := range groups {
		g := &groups[i]
		batches[i] = discoveryBatch(g, r.Snapshot)
	}
	task, err := exchangePhase(ctx, root, "discovery", key, &opt, generate, batches, 0)
	if err != nil || task != nil {
		return task, err
	}
	// Deduplicate after all workers finish, in stable graph order.
	seen := map[string]bool{}
	var reviews []workflowBatch
	for i := range groups {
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
		reviews = append(reviews, workflowBatch{input: *g, adaptive: true, onFallback: func() { g.usedFallback = true }, apply: func(raw []byte) error {
			if err := g.review(raw); err != nil {
				return err
			}
			reportTask(ctx, func(p *TaskProgress) {
				for _, item := range g.Proposals {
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
		}})
	}
	reportTask(ctx, func(p *TaskProgress) { p.Discovery.Proposed = len(seen) })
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
			r.FallbackGroups = append(r.FallbackGroups, i+1)
		}
		r.Proposals = append(r.Proposals, g.Proposals...)
	}
	return nil, nil
}

func (v *View) loadDiscovery(dir *os.Root) error {
	data, err := dir.ReadFile(discoveryPath(v.base) + "report.json")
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
	findings, err := v.findings(dir, r.Crosscheck)
	if err != nil {
		return err
	}
	v.Inferred = map[string][]Fact{}
	seen := map[string]bool{}
	for _, p := range r.Proposals {
		if p.ID != p.id(v.base) || seen[p.ID] {
			return fmt.Errorf("invalid or duplicate inference %q", p.ID)
		}
		seen[p.ID] = true
		sources, err := p.support(p.Via, v.Rows[p.Via])
		if err != nil {
			return err
		}
		for i, d := range p.History {
			if (i == 0) != (d.Actor == "ai") || i > 0 && d.Decision == "explicit" {
				return fmt.Errorf("invalid verdict history for %s", p.ID)
			}
		}
		if p.verdict() != "accept" {
			continue
		}
		g := discoveryGroup{Existing: v.Rows[p.Subject], Findings: findings[p.Subject]}
		if g.direct(p.PremiseRelation) || p.History[0].Decision == "explicit" || len(p.History) == 1 && p.Confidence != "high" {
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
		for _, file := range []string{"report.json", "index.md"} {
			previous[base+file], err = dir.ReadFile(base + file)
			if err != nil {
				return err
			}
		}
	}
	if err := v.applyDiscovery(dir, r, data); err != nil {
		return err
	}
	if err := v.loadSynthesis(dir, "", nil); err != nil {
		return err
	}
	files := map[string][]byte{base + "report.json": data, base + "index.md": r.markdown(v)}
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
	return lock.PublishKnowledge("knowledge: review inferred relations", files, previous, workspace.ProjectionFiles{Next: next, Previous: prior})
}

func (r *DiscoveryReport) markdown(v *View) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# Relation Discovery · %d\n\n[Indeks wiedzy](../../index.md) · [Raport JSON](report.json)", len(r.Proposals))
	if r.Fallback != nil {
		fmt.Fprintf(&b, " · Fallback %s (%d groups)", plain(r.Fallback.Model), len(r.FallbackGroups))
	}
	if r.Crosscheck != "" {
		fmt.Fprintf(&b, " · [Cross-check](../../crosschecks/%s/index.md)", r.Crosscheck)
	}
	b.WriteString("\n\n")
	for _, p := range r.Proposals {
		fmt.Fprintf(&b, "## %s · %s → %s → %s\n\n`%s` · inferred · %s\n\n%s\n\n", p.verdict(), plain(v.ByID[p.Subject].Label), plain(p.Predicate), plain(v.ByID[p.Target].Label), p.ID, p.Confidence, plain(p.Reason))
		sources, _ := p.support(p.Via, v.Rows[p.Via])
		for _, c := range sources {
			fmt.Fprintf(&b, "- [%s r%d](../../evidence/%s.json) · %s\n", plain(c.DocumentID), c.Revision, c.ID, plain(c.Quote))
		}
		for _, d := range p.History {
			fmt.Fprintf(&b, "\n**%s · %s** · %s\n", d.Actor, d.Decision, plain(d.Reason))
		}
		b.WriteString("\n")
	}
	return []byte(b.String())
}

package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/evolution"
)

// RefineOptions supplies independent discovery and review executors for run.
// Commands discover and review also support a ticket exchange with a host agent.
type RefineOptions struct {
	Settings
	ID, Document, Focus, Mode, Reason string
	Block, Budget, Limit              int
	Proposal                          *Refinement
	Ticket                            string
	Answer                            json.RawMessage
	Reviewer                          StageProvider
	ExpectedSnapshot                  string
}

type RefineResult struct {
	Status       string               `json:"status"`
	Proposals    []RefinementProposal `json:"proposals,omitempty"`
	Leads        []RefinementLead     `json:"leads,omitempty"`
	Scanned      int                  `json:"scanned,omitempty"`
	Published    int                  `json:"published,omitempty"`
	Calls        int                  `json:"calls,omitempty"`
	Tokens       int                  `json:"estimated_tokens,omitempty"`
	Stop         string               `json:"stop,omitempty"`
	Task         *Task                `json:"task,omitempty"`
	Registry     *evolution.Registry  `json:"registry,omitempty"`
	RegistryPath string               `json:"registry_path,omitempty"`
}

func (w *refinementWork) find(id string) *RefinementProposal {
	for i := range w.queue.Items {
		if w.queue.Items[i].ID == id {
			return &w.queue.Items[i]
		}
	}
	return nil
}

func (w *refinementWork) guard(p RefinementProposal) evolution.Guard {
	g := evolution.Guard{Expected: refinementHash(p.Base, p.Before), Candidate: p.normalized(), LowRisk: p.Change.Kind == "navigation", Profile: "navigation"}
	before := ""
	for _, e := range w.ledger.Log {
		if e.Proposal.slot() != p.slot() {
			continue
		}
		before = refinementHash(e.Proposal.ID, e.Proposal.state())
		// An automated link may not replace an explicit human decision.
		g.LowRisk = g.LowRisk && e.Proposal.History[len(e.Proposal.History)-1].Actor != "human"
		g.History = append(g.History, e.Proposal.normalized())
		if e.Gate.Rating != nil {
			g.Watermark = e.Gate.Rating
		}
	}
	g.Current = refinementHash(w.v.base, before)
	g.Rejected = p.state() == "rejected"
	return g
}

func (c Refinement) check() error {
	if blank(c.Subject, c.Value, c.Reason) || len(c.Value) > 1024 || len(c.Reason) > 2048 || len(c.Predicate) > 160 || len(c.Sources) < 1 || len(c.Sources) > 2 || c.Subject == c.Target {
		return errors.New("invalid change, target or evidence count")
	}
	if (c.Kind == "relation") != (c.Target != "") || (c.Kind == "relation" || c.Kind == "assertion") != (c.Predicate != "") {
		return errors.New("provide a predicate for assertions and relations, and a target only for relations")
	}
	switch c.Kind {
	case "navigation":
		if len(c.Value) > 160 || !strings.Contains(c.Sources[0].Quote, c.Value) {
			return errors.New("navigation text must be a short literal excerpt")
		}
	case "summary", "assertion", "relation":
	case "contradiction":
		if len(c.Sources) != 2 || c.Sources[0] == c.Sources[1] {
			return errors.New("a contradiction requires two distinct citations")
		}
	case "identity", "temporal", "artifact", "schema", "projection", "validation":
	default:
		return errors.New("unsupported refinement kind")
	}
	if len(c.Sources) > 1 && c.Kind != "contradiction" {
		return errors.New("single-source annotation required")
	}
	return nil
}

func (w *refinementWork) prepareChange(c Refinement, model *Settings, ticket string, tokens int) (RefinementProposal, error) {
	var zero RefinementProposal
	if err := c.check(); err != nil {
		return zero, err
	}
	if w.v.anchor(c) == "" {
		return zero, errors.New("unknown artifact or target")
	}
	p := RefinementProposal{Change: c, Base: w.v.base, Commit: w.head, Anchor: w.v.anchor(c)}
	var blocks []passage
	for _, s := range c.Sources {
		b, ok := w.v.blockFor(s.Document, s.Block)
		if !ok {
			return zero, errors.New("unknown current block")
		}
		source, err := refinementCitation(b, s.Quote)
		if err != nil {
			return zero, err
		}
		p.Evidence = append(p.Evidence, source)
		blocks = append(blocks, b)
	}
	if err := verifyPassages(w.dir.Name(), blocks); err != nil {
		return zero, err
	}
	p.ID = p.fingerprint()
	if old, ok := w.ledger.latest()[p.slot()]; ok {
		p.Before = refinementHash(old.Proposal.ID, old.Proposal.state())
	}
	actor := "manual"
	if ticket != "" {
		actor = "agent"
		if model != nil {
			actor = "ai"
		}
	}
	p.record("proposed", c.Reason, actor, model, ticket, tokens)
	return p, nil
}

func (w *refinementWork) duplicate(p RefinementProposal) bool {
	c := p.Change
	for _, f := range w.v.Rows[c.Subject] {
		if c.Kind == "relation" && f.Kind == "relation" && f.Subject == c.Subject && f.Target == c.Target && normalizeQuery(f.Predicate) == normalizeQuery(c.Predicate) {
			return true
		}
		if c.Kind == "assertion" && f.Kind == "assertion" && normalizeQuery(f.Predicate) == normalizeQuery(c.Predicate) && normalizeQuery(f.Value) == normalizeQuery(c.Value) {
			return true
		}
		if c.Kind == "navigation" && f.Source.Path == p.Evidence[0].Path && f.Source.Block == p.Evidence[0].Block && strings.Contains(normalizeQuery(f.Source.Quote), normalizeQuery(c.Value)) {
			return true
		}
	}
	n := w.v.ByID[c.Subject]
	return c.Kind == "summary" && normalizeQuery(c.Value) == normalizeQuery(n.Description)
}

func (w *refinementWork) enqueue(p RefinementProposal) (RefinementProposal, bool) {
	if old := w.find(p.ID); old != nil {
		if old.Base != w.v.base && (old.state() == "proposed" || old.state() == "deferred" || old.state() == "reviewed" || old.state() == "ambiguous") {
			p.History = append(old.History, p.History...)
			*old = p
			return p, true
		}
		return *old, false
	}
	for _, prev := range w.queue.Items {
		if prev.normalized() == p.normalized() && prev.Base == p.Base {
			return prev, false
		}
	}
	if w.duplicate(p) {
		p.record("rejected", "already_in_source_graph", "guard", nil, "", 0)
	} else if g := w.guard(p).Check(evolution.Registry{}, true); !g.Allowed {
		p.record("rejected", g.Reason, "guard", nil, "", 0)
	}
	w.queue.Items = append(w.queue.Items, p)
	return p, true
}

func (w *refinementWork) decide(ctx context.Context, action string, opt RefineOptions, out *RefineResult) error {
	p := w.find(opt.ID)
	if p == nil || blank(opt.Reason) || len(opt.Reason) > 2048 {
		return errors.New("need an existing proposal id and a reason")
	}
	if action == "withdraw" {
		latest := w.ledger.latest()[p.slot()]
		if p.state() != "published" || latest.Proposal.ID != p.ID {
			return errors.New("withdraw only the latest publication for a slot")
		}
		p.record("withdrawn", opt.Reason, "human", nil, "", 0)
		if err := w.publish(ctx, *p, evolution.Gate{Allowed: true, Reason: "manual_withdrawal"}, nil); err != nil {
			return err
		}
		out.Published++
	} else {
		if p.state() == "published" || p.state() == "withdrawn" {
			return errors.New("already published or withdrawn")
		}
		if action == "reject" {
			p.record("rejected", opt.Reason, "human", nil, "", 0)
		} else if action == "reopen" {
			next, err := w.prepareChange(p.Change, nil, "", 0)
			if err != nil {
				return err
			}
			if next.ID != p.ID {
				return errors.New("changed evidence requires a new proposal")
			}
			p.Base, p.Before, p.Commit = next.Base, next.Before, next.Commit
			p.record("proposed", opt.Reason, "human", nil, "", 0)
		} else {
			if !p.supported() {
				return errors.New("advisory finding only, use the relevant domain workflow")
			}
			gate := w.guard(*p).Check(evolution.Registry{}, true)
			if !gate.Allowed {
				return fmt.Errorf("guard blocked publication: %s", gate.Reason)
			}
			if w.duplicate(*p) {
				return errors.New("guard blocked duplicate publication")
			}
			p.record("published", opt.Reason, "human", nil, "", 0)
			if err := w.publish(ctx, *p, gate, nil); err != nil {
				return err
			}
			out.Published++
		}
	}
	out.Status = p.state()
	out.Proposals = []RefinementProposal{*p}
	return w.queue.save(w.dir)
}

// Refine runs a bounded operation. The workspace lock is released for every
// model invocation. Returned publications are already committed with their views.
func Refine(ctx context.Context, root, action string, opt RefineOptions, generate Generate) (RefineResult, error) {
	var out RefineResult
	if opt.Budget == 0 {
		opt.Budget = 8000
	}
	if opt.Limit == 0 {
		opt.Limit = 4
	}
	if opt.Budget < 1 || opt.Budget > 1000000 || opt.Limit < 1 || opt.Limit > 64 || opt.Block < 0 || (opt.Ticket == "") != (len(opt.Answer) == 0) || opt.Ticket != "" && generate != nil {
		return out, errors.New("invalid limits or provider/agent combination")
	}
	if action == "registry" {
		reg, path, err := RefinementRegistry()
		if reg.Schema == "" {
			out.Status = "unconfigured"
		} else {
			out.Status = "configured"
			out.Registry = &reg
		}
		out.RegistryPath = path
		return out, err
	}
	if action == "run" {
		return runRefinements(ctx, root, opt, generate)
	}
	if action == "review" || action == "discover" {
		return refineTask(ctx, root, action, opt, generate, false)
	}
	err := withRefinements(ctx, root, action != "list", func(w *refinementWork) error {
		switch action {
		case "list":
			out.Status = "complete"
			if opt.ID != "" {
				p := w.find(opt.ID)
				if p == nil {
					return errors.New("unknown proposal id")
				}
				out.Proposals = []RefinementProposal{*p}
			} else {
				out.Proposals = w.queue.Items
				out.Leads = w.queue.Leads
				out.Scanned = len(w.queue.Scanned)
			}
			return nil
		case "propose":
			if opt.Proposal == nil {
				return errors.New("provide a proposal")
			}
			p, err := w.prepareChange(*opt.Proposal, nil, "", 0)
			if err != nil {
				return err
			}
			p, changed := w.enqueue(p)
			out.Proposals = []RefinementProposal{p}
			out.Status = p.state()
			if !changed {
				out.Status = "unchanged"
				return nil
			}
			return w.queue.save(w.dir)
		case "accept", "reject", "reopen", "withdraw":
			return w.decide(ctx, action, opt, &out)
		default:
			return errors.New("unknown refinement action")
		}
	})
	return out, err
}

func runRefinements(ctx context.Context, root string, opt RefineOptions, generate Generate) (RefineResult, error) {
	out := RefineResult{Status: "complete"}
	if opt.Mode == "" {
		opt.Mode = "propose-only"
	}
	if opt.Mode == "off" {
		out.Stop = "off"
		return out, nil
	}
	if !slices.Contains([]string{"propose-only", "auto-review", "auto-apply", "autonomous"}, opt.Mode) || generate == nil || opt.Mode != "propose-only" && opt.Reviewer.Generate == nil {
		return out, errors.New("run requires an explicit provider, valid mode and independent reviewer for automatic review")
	}
	idle := 0
	for out.Calls < opt.Limit {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		step := opt
		step.Budget = opt.Budget - out.Tokens
		if step.Budget < 1 {
			out.Stop = "budget"
			break
		}
		stage, model := "discover", generate
		if opt.Mode != "propose-only" {
			err := withRefinements(ctx, root, false, func(w *refinementWork) error {
				for _, p := range w.queue.Items {
					if p.state() == "proposed" || autoApply(opt.Mode) && p.state() == "reviewed" {
						stage, step.ID, step.Settings, model = "review", p.ID, opt.Reviewer.Settings, opt.Reviewer.Generate
						break
					}
				}
				return nil
			})
			if err != nil {
				return out, err
			}
		}
		r, err := refineTask(ctx, root, stage, step, model, true)
		out.Calls += r.Calls
		out.Tokens += r.Tokens
		out.Scanned += r.Scanned
		out.Published += r.Published
		for _, p := range r.Proposals {
			// A run may both propose and review the same discovery. Retain
			// the latest status once, with the full decision history.
			i := slices.IndexFunc(out.Proposals, func(old RefinementProposal) bool { return old.ID == p.ID })
			if i < 0 {
				out.Proposals = append(out.Proposals, p)
			} else {
				out.Proposals[i] = p
			}
		}
		if err != nil {
			return out, err
		}
		if r.Stop != "" {
			out.Stop = r.Stop
			break
		}
		if len(r.Proposals) == 0 {
			idle++
		} else {
			idle = 0
		}
		if idle >= 2 {
			out.Stop = "no_progress"
			break
		}
	}
	if out.Stop == "" {
		out.Stop = "call_limit"
	}
	return out, nil
}

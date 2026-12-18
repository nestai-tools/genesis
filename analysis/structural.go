package analysis

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/projection"
)

const structuralStage = "structural-discovery"

// StructuralDiscovery uses the full outline and a local source window to resolve
// missing ownership. It never writes to the approved artifact catalog.
func StructuralDiscovery(ctx context.Context, root string, opt SynthesisOptions, generate Generate) (SynthesisResult, error) {
	if opt.Plan && (generate != nil || len(opt.Override) > 0 || opt.Ticket != "") {
		return SynthesisResult{}, errors.New("use plan without a provider, override or ticket")
	}
	return synthesize(ctx, root, structuralStage, opt, generate)
}

type StructuralReport struct {
	Global *StructuralGlobal `json:"global_review,omitempty"`
	SynthesisHeader
	Findings []StructuralFinding `json:"findings"`
}
type StructuralFinding struct {
	StructuralProposal
	ID           string     `json:"id"`
	Source       string     `json:"source"`
	ParentSource string     `json:"parent_source"`
	History      []Judgment `json:"history,omitempty"`
}
type StructuralProposal struct {
	Subject    string                `json:"subject"`
	Parent     string                `json:"parent"`
	Containers []StructuralContainer `json:"containers"`
	Confidence string                `json:"confidence"`
	Reason     string                `json:"reason"`
}
type StructuralContainer struct {
	Type  string `json:"type"`
	Label string `json:"label"`
	Block int    `json:"block"`
	Quote string `json:"quote"`
}
type outlineEntry struct {
	Number  int    `json:"section"`
	Title   string `json:"title"`
	First   int    `json:"first"`
	Last    int    `json:"last"`
	Heading string `json:"opening"`
}
type structuralGroup struct {
	Stage        string                   `json:"stage"`
	Document     string                   `json:"document"`
	Revision     int                      `json:"revision"`
	Outline      []outlineEntry           `json:"outline"`
	Section      int                      `json:"section"`
	PagesByBlock map[int]int              `json:"pages_by_block,omitempty"`
	Layout       []layoutItem             `json:"layout,omitempty"`
	Blocks       []passage                `json:"blocks"`
	Rules        map[string]HierarchyRule `json:"rules"`
	Cases        []hierarchyCase          `json:"cases"`
	Findings     []StructuralFinding      `json:"findings,omitempty"`
}

type structuralInput struct {
	prior  string
	view   *View
	schema SchemaBundle
	groups []structuralGroup
}

// Skip manual rejections in Relation Discovery. A structural pass must not
// silently override a human decision through an intermediate container.
func (v *View) structuralInput(b SchemaBundle) structuralInput {
	in := structuralInput{view: v, schema: b}
	skip := map[string]bool{}
	if v.discovery != nil {
		for _, p := range v.discovery.Proposals {
			if p.Kind == "hierarchy" && len(p.History) > 1 && p.History[len(p.History)-1].Actor == "manual" && p.verdict() != "accept" {
				skip[p.Subject] = true
			}
		}
	}
	rules := map[string]HierarchyRule{}
	types := map[string]bool{}
	var children []Entity
	for _, n := range v.Entities {
		if r, ok := b.parentRule(n.Type); ok && !skip[n.ID] && v.membership(b, n.ID, r) == "" {
			children = append(children, n)
			rules[b.canonical(n.Type)] = r
		}
	}
	if len(children) == 0 {
		return in
	}
	var expand func(string)
	expand = func(t string) {
		if types[t] {
			return
		}
		types[t] = true
		if r, ok := b.parentRule(t); ok {
			rules[t] = r
			for _, p := range r.Parents {
				expand(p)
			}
		}
	}
	for _, n := range children {
		expand(b.canonical(n.Type))
	}
	idx := v.parentIndex(b, types)
	idx.allowSharedQuote = true
	cases := map[string][]hierarchyCase{}
	for _, n := range children {
		rule := rules[b.canonical(n.Type)]
		// A root outside the direct parent types may be reachable through a new section.
		ancestors := slices.Clone(rule.Parents)
		for i := 0; i < len(ancestors); i++ {
			for _, parent := range rules[ancestors[i]].Parents {
				if !slices.Contains(ancestors, parent) {
					ancestors = append(ancestors, parent)
				}
			}
		}
		h := v.hierarchyCase(idx, n.ID, HierarchyRule{rule.Predicate, ancestors})
		// Include children with no known parent, even in a one-block form.
		var source *Citation
		for _, f := range v.Rows[n.ID] {
			if !ownQuote(f, n.ID) {
				continue
			}
			if f.Source.ID == h.Child.Evidence.ID || h.Child.ID == "" && (source == nil || f.Kind == "mention") {
				source = f.Source
				if h.Child.ID != "" || f.Kind == "mention" {
					break
				}
			}
		}
		if source == nil {
			continue
		}
		if h.Child.ID == "" {
			h = hierarchyCase{v.hierarchyNode(n.ID, source), rule.Predicate, []hierarchyNode{}}
		}
		// A nearby reference to the document often describes a constraint.
		// Prefer a name-bearing heading when the same parent has one.
		for i, parent := range h.Parents {
			for _, f := range v.Rows[parent.ID] {
				if ownQuote(f, parent.ID) && f.Source.DocumentID == source.DocumentID && f.Source.Revision == source.Revision && f.Source.Block <= source.Block && strings.Contains(normalizeQuery(f.Source.Quote), normalizeQuery(parent.Label)) {
					h.Parents[i] = v.hierarchyNode(parent.ID, f.Source)
					break
				}
			}
		}
		cases[source.Path] = append(cases[source.Path], h)
	}
	outlines := map[string][]outlineEntry{}
	for _, s := range v.Sections {
		blocks := v.passages[s.Path]
		if len(blocks) == 0 {
			continue
		}
		heading := []rune(blocks[0].Text)
		outlines[s.Document] = append(outlines[s.Document], outlineEntry{s.Number, s.Title, blocks[0].Block, blocks[len(blocks)-1].Block, string(heading[:min(len(heading), 160)])})
	}
	for _, s := range v.Sections {
		remaining := cases[s.Path]
		slices.SortFunc(remaining, func(a, b hierarchyCase) int {
			return cmp.Or(cmp.Compare(a.Child.Evidence.Block, b.Child.Evidence.Block), cmp.Compare(a.Child.ID, b.Child.ID))
		})
		blocks := v.passages[s.Path]
		for len(remaining) > 0 {
			start := remaining[0].Child.Evidence.Block - blocks[0].Block
			end, n, size := start, 0, 0
			for n < min(8, len(remaining)) {
				stop := remaining[n].Child.Evidence.Block - blocks[0].Block + 1
				raw, _ := json.Marshal(remaining[n])
				cost := len(raw)
				for _, p := range blocks[end:stop] {
					cost += len(p.Text)
				}
				if n > 0 && size+cost > 24000 {
					break
				}
				end, size = stop, size+cost
				n++
			}
			// Prefer the preceding heading when only a window will fit.
			for start > 0 && size+len(blocks[start-1].Text) <= 32000 {
				start--
				size += len(blocks[start].Text)
			}
			for end < len(blocks) && size+len(blocks[end].Text) <= 32000 {
				size += len(blocks[end].Text)
				end++
			}
			in.groups = append(in.groups, structuralGroup{Stage: structuralStage, Document: s.Document, Revision: s.Revision, Outline: outlines[s.Document], Section: s.Number, Layout: v.layouts[s.Path], Blocks: blocks[start:end], Rules: rules, Cases: remaining[:n:n]})
			remaining = remaining[n:]
		}
	}
	return in
}
func (in structuralInput) plan() map[string]int {
	counts := map[string]int{"groups": len(in.groups), "subjects": 0}
	if len(in.groups) > 0 {
		counts["global"] = 1
	}
	docs := map[string]bool{}
	for _, g := range in.groups {
		docs[g.Document] = true
		counts["subjects"] += len(g.Cases)
		raw, _ := json.Marshal(g)
		counts["tokens"] += projection.Tokens(string(raw))
	}
	counts["documents"] = len(docs)
	return counts
}

func (in structuralInput) propose(g *structuralGroup, raw []byte) error {
	var reply struct{ Proposals []StructuralProposal }
	if err := json.Unmarshal(raw, &reply); err != nil {
		return err
	}
	proposals := map[string]StructuralProposal{}
	for _, p := range reply.Proposals {
		proposals[p.Subject] = p
	}
	if len(reply.Proposals) != len(g.Cases) {
		return validationIssue("return one proposal per child, including unresolved cases")
	}
	var findings []StructuralFinding
	for _, h := range g.Cases {
		p, ok := proposals[h.Child.ID]
		if !ok {
			return validationIssue("missing subject " + h.Child.ID)
		}
		f := StructuralFinding{StructuralProposal: p, Source: h.Child.Evidence.ID}
		for _, parent := range h.Parents {
			if parent.ID == p.Parent {
				f.ParentSource = parent.Evidence.ID
			}
		}
		if f.unresolved() && p.Confidence != "low" {
			return validationIssue("use low confidence for unresolved paths")
		}
		if p.Parent != "" && f.ParentSource == "" {
			return validationIssue("parent outside candidates for " + p.Subject)
		}
		for _, c := range p.Containers {
			for _, parent := range h.Parents {
				if in.schema.canonical(parent.Type) == c.Type && normalizeQuery(parent.Label) == normalizeQuery(c.Label) && parent.Evidence.Block == c.Block {
					return validationIssue("reuse the existing container " + parent.ID)
				}
			}
			allowed := slices.ContainsFunc(g.Blocks, func(b passage) bool { return b.Block == c.Block }) ||
				slices.ContainsFunc(g.Outline, func(e outlineEntry) bool { return e.First == c.Block && strings.Contains(e.Heading, c.Quote) })
			if !allowed {
				return validationIssue("container heading outside supplied blocks")
			}
		}
		f.ID = f.key()
		if _, err := in.view.structuralPath(in.schema, f); err != nil {
			return validationIssue(err.Error())
		}
		findings = append(findings, f)
	}
	g.Findings = findings
	return nil
}
func (g *structuralGroup) review(raw []byte) error {
	var reply struct {
		Verdicts []struct{ ID, Decision, Reason string }
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return err
	}
	if len(reply.Verdicts) != len(g.Findings) {
		return validationIssue("expected one verdict per finding")
	}
	votes := map[string]Judgment{}
	for _, d := range reply.Verdicts {
		votes[d.ID] = judgment("ai", d.Decision, d.Reason)
	}
	checked := slices.Clone(g.Findings)
	for i, f := range checked {
		j, ok := votes[f.ID]
		if !ok || blank(j.Reason) {
			return validationIssue("missing verdict or reason for " + f.ID)
		}
		if j.Decision == "accept" && (f.Confidence != "high" || f.unresolved()) {
			return validationIssue("cannot accept unresolved or uncertain path " + f.ID)
		}
		checked[i].History = []Judgment{j}
	}
	g.Findings = checked
	return nil
}
func (in structuralInput) run(ctx context.Context, root string, header SynthesisHeader, opt WorkflowOptions, generate Generate) (any, *Task, error) {
	for _, stage := range []string{structuralStage, structuralStage + "-review"} {
		var batches []workflowBatch
		for i := range in.groups {
			g := &in.groups[i]
			g.Stage = stage
			var pages []PageRef
			for _, p := range g.Blocks {
				if p.page > 0 {
					if g.PagesByBlock == nil {
						g.PagesByBlock = map[int]int{}
					}
					g.PagesByBlock[p.Block] = p.page
				}
				if p.page > 0 && !slices.Contains(pages, p.pageRef()) {
					pages = append(pages, p.pageRef())
				}
			}
			batches = append(batches, workflowBatch{input: *g, pages: pages, adaptive: true, apply: func(raw []byte) error {
				if stage == structuralStage {
					if err := in.propose(g, raw); err != nil {
						return err
					}
					reportTask(ctx, func(p *TaskProgress) { p.Synthesis.Cases += len(g.Findings) })
				} else {
					if err := g.review(raw); err != nil {
						return err
					}
					reportTask(ctx, func(p *TaskProgress) { p.Synthesis.Reviewed += len(g.Findings) })
				}
				return nil
			}})
		}
		offset := 0
		if stage != structuralStage {
			offset = len(batches)
		}
		task, err := exchangePhase(ctx, root, stage, header.Snapshot, &opt, generate, batches, offset)
		if task != nil || err != nil {
			return nil, task, err
		}
	}
	r := in.view.Structural
	if r == nil {
		r = &StructuralReport{SynthesisHeader: header}
		for _, g := range in.groups {
			r.Findings = append(r.Findings, g.Findings...)
		}
		r.Recorded = time.Now().UTC()
	}
	task, err := in.globalReview(ctx, root, r, &opt, generate, 2*len(in.groups))
	return r, task, err
}

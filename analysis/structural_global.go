package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/projection"
)

const globalStructureStage = "structural-global-review"
const verifyStructureStage = "structural-global-verify"

type StructuralGlobal struct {
	Model    Settings         `json:"model"`
	Recorded time.Time        `json:"recorded_at"`
	Summary  string           `json:"summary"`
	Changes  []StructuralEdit `json:"changes"`
}

// An edit replaces paths only in the inferred layer. The base catalog and
// original findings are retained for audit, rollback and repeat builds.
type StructuralEdit struct {
	ID         string                `json:"id,omitempty"`
	Operation  string                `json:"operation"`
	Subjects   []string              `json:"subjects"`
	Target     string                `json:"target"`
	Containers []StructuralContainer `json:"containers"`
	Confidence string                `json:"confidence"`
	Reason     string                `json:"reason"`
	History    []Judgment            `json:"history,omitempty"`
}

func (e StructuralEdit) key() string {
	return synthesisID(globalStructureStage, e.Operation, e.Subjects, e.Target, e.Containers)
}

type structuralItem struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Label    string   `json:"label"`
	Document string   `json:"document,omitempty"`
	Block    int      `json:"block,omitempty"`
	Page     int      `json:"page,omitempty"`
	Quote    string   `json:"quote,omitempty"`
	Parents  []string `json:"parents,omitempty"`
	Status   string   `json:"status"`
	Detail   string   `json:"detail,omitempty"`
}
type structuralOverview struct {
	Stage   string                   `json:"stage"`
	Rules   map[string]HierarchyRule `json:"rules"`
	Items   []structuralItem         `json:"items"`
	Changes []StructuralEdit         `json:"changes,omitempty"`
	pages   []PageRef
}

// Return a stable source witness for an existing root. Prefer the actual title.
func (v *View) containerQuote(id, doc string) *Citation {
	var first *Citation
	for _, row := range v.Rows[id] {
		if !ownQuote(row, id) || doc != "" && row.Source.DocumentID != doc {
			continue
		}
		if first == nil {
			first = row.Source
		}
		if strings.Contains(normalizeQuery(row.Source.Quote), normalizeQuery(v.ByID[id].Label)) {
			return row.Source
		}
	}
	return first
}

func (v *View) structuralOverview(b SchemaBundle, r *StructuralReport, layer *structuralLayer) structuralOverview {
	x := *v
	x.structural = layer
	full := x.withStructure()
	g := structuralOverview{Stage: globalStructureStage, Rules: map[string]HierarchyRule{}}
	byID := map[string]StructuralFinding{}
	include := map[string]bool{}
	for _, f := range r.Findings {
		byID[f.Subject] = f
		include[f.Subject] = true
		if f.Parent != "" {
			include[f.Parent] = true
		}
	}
	for _, n := range layer.nodes {
		include[n.ID] = true
	}
	parents := map[string][]string{}
	for _, n := range full.Entities {
		rule, ok := b.parentRule(n.Type)
		if !ok {
			continue
		}
		g.Rules[b.canonical(n.Type)] = rule
		for _, rows := range [][]Fact{full.Rows[n.ID], full.Inferred[n.ID]} {
			for _, f := range rows {
				if f.Subject != n.ID || f.Kind != "inferred" && (f.Kind != "relation" || f.Source.Archived) || b.predicate(b.canonical(n.Type), f.Predicate) != rule.Predicate {
					continue
				}
				include[n.ID], include[f.Target] = true, true
				if !slices.Contains(parents[n.ID], f.Target) {
					parents[n.ID] = append(parents[n.ID], f.Target)
				}
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(include)) {
		n := full.ByID[id]
		item := structuralItem{ID: id, Label: n.Label, Type: n.Type, Parents: parents[id], Status: "fixed"}
		q := full.containerQuote(id, "")
		if v.ByID[id].ID == "" {
			item.Status = "container"
		} else if _, ok := b.parentRule(n.Type); !ok {
			item.Status = "root"
		}
		if f, ok := byID[id]; ok {
			q = layer.paths[id][0].source
			last := current(f.History)
			if last.Actor != "manual" && last.Decision != "reject" {
				item.Status = last.Decision
			}
			if last.Decision == "ambiguous" {
				item.Detail = last.Reason
			}
		}
		if q != nil {
			item.Document, item.Block = q.DocumentID, q.Block
			if item.Status != "fixed" {
				text := []rune(q.Quote)
				item.Quote = string(text[:min(220, len(text))])
			}
			if p, ok := v.blockFor(q.DocumentID, q.Block); ok && p.page > 0 {
				item.Page = p.page
				if !slices.Contains(g.pages, p.pageRef()) {
					g.pages = append(g.pages, p.pageRef())
				}
			}
		}
		g.Items = append(g.Items, item)
	}
	// Include adjacent pages of affected documents for split tables and headings.
	selected := slices.Clone(g.pages)
	for _, s := range v.Sections {
		for _, p := range v.passages[s.Path] {
			if p.page <= 0 || slices.Contains(g.pages, p.pageRef()) {
				continue
			}
			if slices.ContainsFunc(selected, func(r PageRef) bool { return r.Document == p.Document && (r.Page == p.page-1 || r.Page == p.page+1) }) {
				g.pages = append(g.pages, p.pageRef())
			}
		}
	}
	slices.SortFunc(g.pages, func(a, b PageRef) int {
		if a.Document == b.Document {
			return a.Page - b.Page
		}
		return strings.Compare(a.Document, b.Document)
	})
	return g
}

func (v *View) globalPlan() map[string]int {
	overview := v.structuralOverview(v.structuralSchema, v.Structural, v.structural)
	data, _ := json.Marshal(newLocalRefs().globalRequest(overview))
	return map[string]int{"global": 1, "groups": 0, "subjects": len(v.Structural.Findings), "items": len(overview.Items), "pages": len(overview.pages), "tokens": projection.Tokens(string(data))}
}

func (in structuralInput) globalReview(ctx context.Context, root string, r *StructuralReport, opt *WorkflowOptions, generate Generate, offset int) (*Task, error) {
	v, b := in.view, in.schema
	layer, err := v.compileLocal(b, r, true)
	if err != nil {
		return nil, err
	}
	overview := v.structuralOverview(b, r, layer)
	reportTask(ctx, func(p *TaskProgress) { p.Synthesis.GlobalItems = len(overview.Items) })
	var refs *localRefs
	var input any = overview
	if generate != nil {
		refs = newLocalRefs()
		input = refs.globalRequest(overview)
	}
	var review StructuralGlobal
	submit := func(raw []byte) error {
		var next StructuralGlobal
		if err := wire.Decode(raw, &next); err != nil {
			return err
		}
		if blank(next.Summary) {
			return validationIssue("explain the global structural review")
		}
		used := map[string]bool{}
		for i := range next.Changes {
			e := &next.Changes[i]
			var err error
			e.Target, err = refs.restore(e.Target)
			if err != nil {
				return err
			}
			for j, id := range e.Subjects {
				e.Subjects[j], err = refs.restore(id)
				if err != nil {
					return err
				}
			}
			e.ID = e.key()
			if used[e.ID] {
				return validationIssue("duplicate edit")
			}
			used[e.ID] = true
			replacements, link, err := v.resolveEdit(b, r, layer, *e)
			if err != nil {
				return validationIssue(fmt.Sprintf("change %d: %s", i+1, err))
			}
			if link != nil {
				key := correspondenceKey(*link)
				if used[key] {
					return validationIssue("duplicate link between the same roots")
				}
				used[key] = true
			}
			for id := range replacements {
				key := "child/" + id
				if used[key] {
					return validationIssue("multiple edits for the same child " + id)
				}
				used[key] = true
			}
		}
		review = next
		return nil
	}
	key := refinementHash(globalStructureStage, r.Snapshot, overview.Items)
	task, err := exchangePhase(ctx, root, overview.Stage, key, opt, generate, []workflowBatch{{input: input, pages: overview.pages, adaptive: true, apply: submit}}, offset)
	if task != nil || err != nil {
		return task, err
	}
	if len(review.Changes) > 0 {
		reportTask(ctx, func(p *TaskProgress) { p.Synthesis.GlobalChanges = len(review.Changes) })
		overview.Stage = verifyStructureStage
		overview.Changes = slices.Clone(review.Changes)
		input = overview
		if generate != nil {
			refs = newLocalRefs()
			input = refs.globalRequest(overview)
		}
		verify := func(raw []byte) error {
			votes, err := refs.structuralVotes(raw, len(review.Changes))
			if err != nil {
				return err
			}
			checked := slices.Clone(review.Changes)
			for i, e := range checked {
				j, ok := votes[e.ID]
				if !ok || blank(j.Reason) || j.Decision == "accept" && e.Confidence != "high" {
					return validationIssue("missing or unsupported verdict for " + e.ID)
				}
				checked[i].History = []Judgment{judgment("ai", j.Decision, j.Reason)}
			}
			review.Changes = checked
			return nil
		}
		task, err = exchangePhase(ctx, root, overview.Stage, key, opt, generate, []workflowBatch{{input: input, pages: overview.pages, adaptive: true, apply: verify}}, offset+1)
		if task != nil || err != nil {
			return task, err
		}
	}
	if opt.Ticket != "" {
		return nil, errors.New("stale global review ticket, prepare again")
	}
	review.Recorded, review.Model = time.Now().UTC(), opt.Settings
	r.Global = &review
	_, err = v.compileStructure(b, r, true)
	return nil, err
}

// Resolve a projected target into its original root and quoted container path.
// A new path cannot borrow a heading or a parent from a different original.
func (v *View) resolveEdit(b SchemaBundle, r *StructuralReport, local *structuralLayer, e StructuralEdit) (map[string]StructuralFinding, *Fact, error) {
	if e.ID != e.key() || blank(e.Reason, e.Target) || len(e.Subjects) == 0 || len(e.Containers) > 8 {
		return nil, nil, errors.New("invalid structural edit")
	}
	if e.Operation == "merge" {
		moves, err := v.mergeHeadings(b, r, local, e)
		return moves, nil, err
	}
	if e.Operation == "link" {
		a, z := e.Subjects[0], e.Target
		if !local.scope[a] || !local.scope[z] || len(e.Subjects) != 1 || len(e.Containers) != 0 || a == z || v.ByID[a].ID == "" || v.ByID[z].ID == "" || b.canonical(v.ByID[a].Type) != b.canonical(v.ByID[z].Type) {
			return nil, nil, errors.New("link requires two distinct existing roots of the same type")
		}
		if _, ok := b.parentRule(v.ByID[a].Type); ok {
			return nil, nil, errors.New("link requires roots")
		}
		x, y := v.containerQuote(a, ""), v.containerQuote(z, "")
		if x == nil || y == nil || x.ID == y.ID {
			return nil, nil, errors.New("link needs two current root citations")
		}
		return nil, &Fact{ID: e.ID, Subject: a, Target: z, Kind: "inferred", Predicate: "corresponds_to", Sources: []*Citation{x, y}, Reason: e.Reason, Confidence: e.Confidence, StructuralIndex: v.reportPath(structuralStage) + "index.md"}, nil
	}
	if !slices.Contains([]string{"retype", "split", "reparent"}, e.Operation) {
		return nil, nil, errors.New("unknown structural operation")
	}
	targets := map[string]StructuralFinding{}
	var prefix []StructuralContainer
	root := e.Target
	var witness string
	for _, old := range r.Findings {
		if slices.Contains(e.Subjects, old.Subject) {
			targets[old.Subject] = old
		}
		if !accepted(old.History) {
			continue
		}
		for depth, n := range local.paths[old.Subject][1:] {
			if n.ID != e.Target || n.ID == old.Parent {
				continue
			}
			root, witness = old.Parent, old.ParentSource
			prefix = old.Containers[:len(old.Containers)-depth]
		}
	}
	if len(prefix) == 0 && !local.scope[root] {
		return nil, nil, errors.New("target is outside the supplied hierarchy")
	}
	if len(targets) != len(e.Subjects) {
		return nil, nil, errors.New("use distinct editable subjects from items")
	}
	if (e.Operation == "retype" || e.Operation == "split") && len(e.Containers) == 0 {
		return nil, nil, errors.New("include the new container with its original heading")
	}
	for id, f := range targets {
		if current(f.History).Actor == "manual" || current(f.History).Decision == "reject" {
			return nil, nil, errors.New("manual or rejected decisions are protected")
		}
		old := f
		f.Parent, f.ParentSource = root, witness
		if root != "" && witness == "" {
			q := v.containerQuote(root, local.paths[id][0].source.DocumentID)
			if q == nil {
				return nil, nil, errors.New("target lacks evidence in this document")
			}
			f.ParentSource = q.ID
		}
		f.Containers = append(slices.Clone(prefix), e.Containers...)
		if e.Operation == "retype" {
			if len(f.Containers) != len(old.Containers) || old.Parent != f.Parent {
				return nil, nil, errors.New("retype must preserve the heading path")
			}
			changed := false
			for i, c := range f.Containers {
				prev := old.Containers[i]
				if c.Block != prev.Block || normalizeQuery(c.Label) != normalizeQuery(prev.Label) {
					return nil, nil, errors.New("retype must preserve the heading")
				}
				changed = changed || c.Type != prev.Type
			}
			if !changed {
				return nil, nil, errors.New("retype must change a type")
			}
		}
		if e.Operation == "split" {
			path := local.paths[id]
			if !accepted(old.History) || len(path) < 2 || !slices.ContainsFunc(local.edges, func(edge Fact) bool { return edge.Target == path[1].ID && !slices.Contains(e.Subjects, edge.Subject) }) {
				return nil, nil, errors.New("split requires a subset of a shared group")
			}
		}
		f.Confidence, f.Reason = e.Confidence, e.Reason
		f.ID = f.key()
		if _, err := v.structuralPath(b, f); err != nil {
			return nil, nil, err
		}
		if accepted(old.History) && old.Parent == f.Parent && slices.Equal(old.Containers, f.Containers) {
			return nil, nil, errors.New("edit leaves an accepted path unchanged")
		}
		targets[id] = f
	}
	return targets, nil, nil
}

func correspondenceKey(link Fact) string {
	return min(link.Subject, link.Target) + "/" + max(link.Subject, link.Target)
}

func (v *View) compileStructure(b SchemaBundle, r *StructuralReport, auto bool) (*structuralLayer, error) {
	local, err := v.compileLocal(b, r, auto)
	if err != nil || r.Global == nil {
		return local, err
	}
	effective := *r
	effective.Findings = slices.Clone(r.Findings)
	byID := map[string]int{}
	for i, f := range r.Findings {
		byID[f.Subject] = i
	}
	seen, used := map[string]bool{}, map[string]bool{}
	edits := map[string]string{}
	var links []Fact
	for i, e := range r.Global.Changes {
		if seen[e.ID] || !validHistory(e.History) || e.ID != e.key() || e.History[0].Decision == "accept" && e.Confidence != "high" {
			return nil, fmt.Errorf("invalid global verdict for %s", e.ID)
		}
		seen[e.ID] = true
		if !accepted(e.History) {
			continue
		}
		replacements, link, err := v.resolveEdit(b, r, local, e)
		if err != nil {
			return nil, err
		}
		if link != nil {
			key := correspondenceKey(*link)
			if used[key] {
				return nil, errors.New("duplicate correspondence")
			}
			used[key] = true
			links = append(links, *link)
			continue
		}
		conflict := false
		for id := range replacements {
			if used[id] {
				conflict = true
			}
		}
		if !conflict {
			for id, f := range replacements {
				f.History = e.History
				effective.Findings[byID[id]] = f
			}
			_, err = v.compileLocal(b, &effective, false)
		}
		if conflict || err != nil {
			if !auto {
				return nil, fmt.Errorf("global edit %s conflicts with another path or introduces a cycle", e.ID)
			}
			for id := range replacements {
				j := byID[id]
				if !used[id] {
					effective.Findings[j] = r.Findings[j]
				}
			}
			r.Global.Changes[i].History = append(e.History, judgment("validator", "ambiguous", "Conflicting paths or containment cycle."))
			continue
		}
		for id := range replacements {
			used[id] = true
			edits[id] = e.ID
		}
	}
	result, err := v.compileLocal(b, &effective, false)
	if err != nil {
		return nil, err
	}
	result.edges = append(result.edges, links...)
	result.edits = edits
	result.effective = effective.Findings
	return result, nil
}

// A merge rewrites every affected path at once. Only duplicates anchored at
// the same heading can collapse. Keep the more complete compatible ancestry
// and each original suffix (for instance a nested address or expenses group).
func (v *View) mergeHeadings(b SchemaBundle, r *StructuralReport, local *structuralLayer, e StructuralEdit) (map[string]StructuralFinding, error) {
	if len(e.Subjects) != 1 || e.Subjects[0] == e.Target || len(e.Containers) != 0 {
		return nil, errors.New("merge requires one duplicate container and one survivor")
	}
	from, to := e.Subjects[0], e.Target
	var a, z structuralNode
	for _, n := range local.nodes {
		if n.ID == from {
			a = n
		}
		if n.ID == to {
			z = n
		}
	}
	if a.source == nil || z.source == nil || a.source.DocumentID != z.source.DocumentID || a.source.Revision != z.source.Revision || a.source.Block != z.source.Block || normalizeQuery(a.Label) != normalizeQuery(z.Label) {
		return nil, errors.New("merge requires duplicate containers with the same label, source and heading block")
	}
	positions := map[string]int{}
	var outer []StructuralContainer
	var survivor StructuralContainer
	var root string
	for _, f := range r.Findings {
		if !accepted(f.History) {
			continue
		}
		for depth, n := range local.paths[f.Subject][1:] {
			if n.ID != from && n.ID != to {
				continue
			}
			if current(f.History).Actor == "manual" {
				return nil, errors.New("merge would change a manual decision")
			}
			if len(positions) > 0 && f.Parent != root {
				return nil, errors.New("different document roots")
			}
			root = f.Parent
			pos := len(f.Containers) - 1 - depth
			if _, exists := positions[f.Subject]; exists || pos < 0 {
				return nil, errors.New("nested duplicates cannot be merged")
			}
			positions[f.Subject] = pos
			if n.ID == to {
				survivor = f.Containers[pos]
			}
			for j := 0; j < min(pos, len(outer)); j++ {
				x, y := outer[j], f.Containers[j]
				if x.Type != y.Type || x.Block != y.Block || normalizeQuery(x.Label) != normalizeQuery(y.Label) {
					return nil, errors.New("incompatible outer headings")
				}
			}
			if pos > len(outer) {
				outer = f.Containers[:pos]
			}
		}
	}
	replacements := map[string]StructuralFinding{}
	for _, f := range r.Findings {
		pos, ok := positions[f.Subject]
		if !ok {
			continue
		}
		chain := append(slices.Clone(outer), survivor)
		chain = append(chain, f.Containers[pos+1:]...)
		if slices.Equal(f.Containers, chain) {
			continue
		}
		f.Containers = chain
		f.Confidence, f.Reason = e.Confidence, e.Reason
		f.ID = f.key()
		if _, err := v.structuralPath(b, f); err != nil {
			return nil, err
		}
		replacements[f.Subject] = f
	}
	if len(replacements) == 0 {
		return nil, errors.New("no duplicate heading to merge")
	}
	return replacements, nil
}

package analysis

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// HierarchyRule describes containment between instances. Extends, in contrast,
// expresses inheritance between types. A missing parent is a review item, never
// permission to synthesize a source fact.
type HierarchyRule struct {
	Predicate string   `json:"predicate"`
	Parents   []string `json:"parents"`
}

func (b SchemaBundle) checkHierarchy() error {
	for child, r := range b.Hierarchy {
		if b.Types[child].Name == "" || b.member(child, r.Predicate).Kind != "relation" || len(r.Parents) == 0 || len(r.Parents) > 32 || !uniqueStrings(r.Parents, typeIdent) {
			return fmt.Errorf("invalid hierarchy rule for %s", child)
		}
		for _, p := range r.Parents {
			if b.Types[p].Name == "" {
				return fmt.Errorf("unknown hierarchy parent %s for %s", p, child)
			}
		}
	}
	return nil
}

// Older grants profiles already declare part_of_form on ApplicationField.
// Resolve defaults at use time so stored versions and hashes stay intact.
func (b SchemaBundle) parentRule(typ string) (HierarchyRule, bool) {
	for t := b.canonical(typ); t != ""; t = b.Types[t].Extends {
		if rule, ok := b.Hierarchy[t]; ok {
			return rule, true
		}
		if b.Profiles["grants"] == "" {
			continue
		}
		var parents []string
		switch t {
		case "ApplicationField":
			parents = []string{"FieldGroup", "RepeatingGroup", "FormSection"}
		case "FieldGroup", "RepeatingGroup":
			parents = []string{"FormSection"}
		case "FormSection":
			parents = []string{"FormSection"}
		default:
			continue
		}
		parents = append(parents, "GrantApplication", "RequiredDocument", "Document")
		for i, name := range parents {
			parents[i] = b.canonical(name)
		}
		return HierarchyRule{b.predicate(t, "part_of_form"), parents}, true
	}
	return HierarchyRule{}, false
}

func (b SchemaBundle) hierarchyInstructions() string {
	rules := map[string]HierarchyRule{}
	for name := range b.Types {
		if r, ok := b.parentRule(name); ok {
			rules[name] = r
		}
	}
	if b.Profiles["grants"] != "" {
		for _, name := range []string{"ApplicationField", "FieldGroup", "RepeatingGroup", "FormSection"} {
			if r, ok := b.parentRule(name); ok {
				rules[b.canonical(name)] = r
			}
		}
	}
	if len(rules) == 0 {
		return ""
	}
	raw, _ := json.Marshal(rules)
	return "Check containment for every applicable child. Use child -> predicate -> nearest evidenced parent of a listed type. Prefer an evidenced section or group to a distant root. If no direct quote supports containment leave it for hierarchy discovery. Never guess based on a shared label. Rules by child type:\n" + string(raw) + "\n"
}

type HierarchyGap struct {
	Subject    string   `json:"subject"`
	Label      string   `json:"label"`
	Type       string   `json:"type"`
	Predicate  string   `json:"predicate"`
	Candidates []string `json:"candidates"`
}
type HierarchyAudit struct {
	Checked     int            `json:"checked"`
	Direct      int            `json:"direct"`
	Inferred    int            `json:"inferred"`
	Missing     int            `json:"missing"`
	NoCandidate int            `json:"no_candidate"`
	Groups      int            `json:"pending_groups"`
	Gaps        []HierarchyGap `json:"gaps,omitempty"`
}

// Only quotes attached to the entity itself qualify. An incoming relation
// or a reference to another document cannot establish ownership.
type hierarchyQuote struct {
	ID       string `json:"id"`
	Document string `json:"document_id"`
	Revision int    `json:"revision"`
	Block    int    `json:"block"`
	Section  string `json:"section"`
	Quote    string `json:"quote"`
}
type hierarchyNode struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Label    string         `json:"label"`
	Evidence hierarchyQuote `json:"evidence"`
}

func (v *View) hierarchyNode(id string, c *Citation) hierarchyNode {
	n := v.ByID[id]
	return hierarchyNode{id, n.Type, n.Label, hierarchyQuote{c.ID, c.DocumentID, c.Revision, c.Block, c.Section, c.Quote}}
}

type hierarchyCase struct {
	Child     hierarchyNode   `json:"child"`
	Predicate string          `json:"predicate"`
	Parents   []hierarchyNode `json:"parents"`
}

func ownQuote(f Fact, id string) bool {
	return f.Subject == id && (f.Kind == "mention" || f.Kind == "assertion") && f.Source != nil && !f.Source.Archived && f.Source.Block > 0
}

func hierarchyPair(a, b *Citation) bool {
	return a.ID != b.ID && a.DocumentID == b.DocumentID && a.Revision == b.Revision && (a.Block != b.Block || a.Quote != b.Quote)
}

func (v *View) membership(b SchemaBundle, id string, r HierarchyRule) string {
	for _, facts := range [][]Fact{v.Rows[id], v.Inferred[id]} {
		for _, f := range facts {
			if f.Subject != id || f.Target == id || b.predicate(b.canonical(v.ByID[id].Type), f.Predicate) != r.Predicate || !slices.Contains(r.Parents, b.canonical(v.ByID[f.Target].Type)) {
				continue
			}
			if f.Kind == "relation" && f.Source != nil && !f.Source.Archived {
				return "direct"
			}
			if f.Kind == "inferred" {
				return "inferred"
			}
		}
	}
	return ""
}

type parentRef struct {
	id      string
	quote   *Citation
	mention bool
}
type parentIndex struct {
	allowSharedQuote bool
	docs             map[string]map[string][]parentRef
	anchored         map[string]map[string]bool
}

func (v *View) parentIndex(b SchemaBundle, types map[string]bool) parentIndex {
	idx := parentIndex{docs: map[string]map[string][]parentRef{}, anchored: map[string]map[string]bool{}}
	for _, n := range v.Entities {
		typ := b.canonical(n.Type)
		if !types[typ] {
			continue
		}
		for _, f := range v.Rows[n.ID] {
			if f.Source == nil || f.Source.Archived {
				continue
			}
			doc := f.Source.DocumentID
			if f.Kind == "relation" && f.Target == n.ID {
				child := b.canonical(v.ByID[f.Subject].Type)
				if r, ok := b.parentRule(child); ok && r.Predicate == b.predicate(child, f.Predicate) && slices.Contains(r.Parents, typ) {
					if idx.anchored[doc] == nil {
						idx.anchored[doc] = map[string]bool{}
					}
					idx.anchored[doc][n.ID] = true
				}
			}
			if !ownQuote(f, n.ID) {
				continue
			}
			if idx.docs[doc] == nil {
				idx.docs[doc] = map[string][]parentRef{}
			}
			idx.docs[doc][typ] = append(idx.docs[doc][typ], parentRef{n.ID, f.Source, f.Kind == "mention"})
		}
	}
	return idx
}

// Prefer parents already evidenced for siblings, local headings, then nearby
// quotes. Ranking selects inputs only. The model and reviewer decide the link.
func (v *View) hierarchyCase(idx parentIndex, id string, r HierarchyRule) hierarchyCase {
	type choice struct {
		parentRef
		// Prefer known containers to incidental mentions. Ties use source order.
		rank, distance int
	}
	less := func(x, y choice) int {
		return cmp.Or(cmp.Compare(x.rank, y.rank), cmp.Compare(x.distance, y.distance), cmp.Compare(x.id, y.id))
	}
	var best choice
	var h hierarchyCase
	for _, f := range v.Rows[id] {
		if !ownQuote(f, id) {
			continue
		}
		c := f.Source
		options := map[string]choice{}
		for _, typ := range r.Parents {
			for _, p := range idx.docs[c.DocumentID][typ] {
				q := p.quote
				if id == p.id || c.Revision != q.Revision || !idx.allowSharedQuote && !hierarchyPair(c, q) {
					continue
				}
				anchored := idx.anchored[c.DocumentID][p.id]
				// A grant form frequently lists other documents. A reference (even in
				// the same section) is insufficient to nominate them as containers.
				if r.Predicate == "part_of_form" && !anchored {
					switch typ {
					case "Document", "RequiredDocument":
						if q.Block != 1 || len(idx.anchored[c.DocumentID]) > 0 {
							continue
						}
					case "GrantApplication":
						if len(idx.anchored[c.DocumentID]) > 0 {
							continue
						}
					}
				}
				rank := 0
				// A later assertion may quote only a limit, unit or option.
				// Prefer a name-bearing mention to that incidental value.
				if !p.mention {
					rank += 16
				}
				if f.Kind != "mention" {
					rank += 8
				}
				if c.Path != q.Path {
					rank += 4
				}
				if !anchored {
					rank += 2
				}
				if q.Block > c.Block {
					rank++
				}
				cand := choice{p, rank, max(c.Block-q.Block, q.Block-c.Block)}
				if old, ok := options[p.id]; !ok || less(cand, old) < 0 {
					options[p.id] = cand
				}
			}
		}
		if len(options) == 0 {
			continue
		}
		sorted := slices.SortedFunc(maps.Values(options), less)
		if h.Child.ID != "" && less(sorted[0], best) >= 0 {
			continue
		}
		best = sorted[0]
		h = hierarchyCase{Child: v.hierarchyNode(id, c), Predicate: r.Predicate}
		for _, p := range sorted[:min(len(sorted), 5)] {
			h.Parents = append(h.Parents, v.hierarchyNode(p.id, p.quote))
		}
	}
	return h
}

func (v *View) hierarchyGroups(b SchemaBundle, pending bool, yield func(discoveryGroup)) HierarchyAudit {
	var a HierarchyAudit
	rules := map[string]HierarchyRule{}
	parents := map[string]bool{}
	for _, n := range v.Entities {
		r, ok := b.parentRule(n.Type)
		if !ok || !slices.ContainsFunc(v.Rows[n.ID], func(f Fact) bool { return ownQuote(f, n.ID) }) {
			continue
		}
		a.Checked++
		switch v.membership(b, n.ID, r) {
		case "direct":
			a.Direct++
		case "inferred":
			a.Inferred++
		default:
			rules[n.ID] = r
			for _, p := range r.Parents {
				parents[p] = true
			}
		}
	}
	a.Missing = len(rules)
	if a.Missing == 0 {
		return a
	}
	idx := v.parentIndex(b, parents)
	byDoc := map[string][]hierarchyCase{}
	for _, n := range v.Entities {
		r, ok := rules[n.ID]
		if !ok {
			continue
		}
		h := v.hierarchyCase(idx, n.ID, r)
		gap := HierarchyGap{n.ID, n.Label, n.Type, r.Predicate, []string{}}
		for _, p := range h.Parents {
			gap.Candidates = append(gap.Candidates, p.ID)
		}
		a.Gaps = append(a.Gaps, gap)
		if len(h.Parents) == 0 {
			a.NoCandidate++
			continue
		}
		if pending {
			doc := h.Child.Evidence.Document
			byDoc[doc] = append(byDoc[doc], h)
		}
	}
	for _, doc := range slices.Sorted(maps.Keys(byDoc)) {
		cases := byDoc[doc]
		slices.SortStableFunc(cases, func(x, y hierarchyCase) int { return cmp.Compare(x.Child.Evidence.Block, y.Child.Evidence.Block) })
		for len(cases) > 0 {
			n, size := 0, 0
			for n < min(8, len(cases)) {
				raw, _ := json.Marshal(cases[n])
				if n > 0 && size+len(raw) > 24000 {
					break
				}
				size += len(raw)
				n++
			}
			a.Groups++
			yield(discoveryGroup{Stage: "discovery", Hierarchy: cases[:n:n]})
			cases = cases[n:]
		}
	}
	return a
}

func (h hierarchyCase) supports(p PremiseRelation) bool {
	if p.Subject != h.Child.ID || p.Target == p.Subject || p.Predicate != h.Predicate || blank(p.Reason) || len(p.Evidence) != 2 || p.Evidence[0] == p.Evidence[1] || !slices.Contains(p.Evidence, h.Child.Evidence.ID) {
		return false
	}
	for _, candidate := range h.Parents {
		if p.Target == candidate.ID && slices.Contains(p.Evidence, candidate.Evidence.ID) {
			return true
		}
	}
	return false
}

// Recheck the original identities, not the ranking heuristic, when reading a
// previously published report. The schema version is pinned by the report.
func (v *View) inferenceSources(b SchemaBundle, p Inference) ([]*Citation, error) {
	if p.Kind != "hierarchy" {
		return p.support(p.Via, v.Rows[p.Via])
	}
	rule, ok := b.parentRule(v.ByID[p.Subject].Type)
	if !ok || p.Predicate != rule.Predicate || p.Subject == p.Target || !slices.Contains(rule.Parents, b.canonical(v.ByID[p.Target].Type)) || len(p.Evidence) != 2 || p.Evidence[0] == p.Evidence[1] {
		return nil, fmt.Errorf("invalid hierarchy endpoints or predicate for %s", p.ID)
	}
	return v.hierarchySources(p)
}

func (v *View) hierarchySources(p Inference) ([]*Citation, error) {
	var sources []*Citation
	for _, id := range []string{p.Subject, p.Target} {
		for _, f := range v.Rows[id] {
			if ownQuote(f, id) && slices.Contains(p.Evidence, f.Source.ID) && (len(sources) == 0 || f.Source.ID != sources[0].ID) {
				sources = append(sources, f.Source)
				break
			}
		}
		if len(sources) == 0 {
			break
		}
	}
	if len(sources) != 2 || !hierarchyPair(sources[0], sources[1]) {
		return nil, fmt.Errorf("invalid hierarchy evidence for %s", p.ID)
	}
	return sources, nil
}

// Check the full candidate set, including links from different batches.
// Conflicting automatic decisions stay visible for review. A manual override
// cannot introduce a second inferred parent or close a containment cycle.
func (v *View) guardHierarchy(b SchemaBundle, r *DiscoveryReport, auto bool) error {
	parents := map[string][]string{}
	for _, n := range v.Entities {
		rule, ok := b.parentRule(n.Type)
		if !ok {
			continue
		}
		for _, f := range v.Rows[n.ID] {
			if f.Kind == "relation" && f.Subject == n.ID && !f.Source.Archived && b.predicate(b.canonical(n.Type), f.Predicate) == rule.Predicate {
				parents[n.ID] = append(parents[n.ID], f.Target)
			}
		}
	}
	for _, p := range r.Proposals {
		if p.verdict() != "accept" {
			continue
		}
		if rule, ok := b.parentRule(v.ByID[p.Subject].Type); ok && p.Predicate == rule.Predicate {
			parents[p.Subject] = append(parents[p.Subject], p.Target)
		}
	}
	for i, p := range r.Proposals {
		if p.Kind != "hierarchy" || p.verdict() != "accept" {
			continue
		}
		if len(parents[p.Subject]) == 1 && !reaches(parents, p.Target, p.Subject) {
			continue
		}
		if !auto {
			return fmt.Errorf("conflicting parents or cycle for %s", p.Subject)
		}
		r.Proposals[i].History = append(p.History, RelationDecision{"genesis", "ambiguous", "Conflicting parents or containment cycle."})
	}
	return nil
}

func reaches(edges map[string][]string, from, to string) bool {
	seen := map[string]bool{}
	todo := []string{from}
	for len(todo) > 0 {
		id := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if id == to {
			return true
		}
		if !seen[id] {
			seen[id] = true
			todo = append(todo, edges[id]...)
		}
	}
	return false
}

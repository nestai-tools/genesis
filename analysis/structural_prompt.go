package analysis

import (
	"slices"

	"github.com/nestai-tools/genesis/internal/wire"
)

const structuralLocalGuide = `
Use only the short string IDs from this request, including the # prefix. All blocks and evidence belong to the stated document and revision. The outline maps section numbers to inclusive block ranges. Layout rows per section are [block, kind, literal label, depth]. Each case has its own section, inclusive window and allowed parents. Each parent.node is a 1-based position in candidate_nodes. Return its id, never its position. A group is a layout hint, not proof. Only that case's blocks and the literal outline openings can justify its containers. Evaluate cases independently even if their windows overlap.
`
const structuralGlobalGuide = `
Use only the short string IDs in this request, including the # prefix. When item_columns is present each items row follows those columns. Empty strings, zero pages/blocks and null parent lists denote missing optional values.
`

type structuralBlock struct {
	Block int    `json:"block"`
	Text  string `json:"text"`
}

type structuralParent struct {
	ID   string `json:"id"`
	Node int    `json:"node"`
}

// Document and revision are shared. The block number identifies the
// section in the full outline, including parents outside the local window.
type structuralEvidence struct {
	ID    string `json:"id"`
	Block int    `json:"block"`
	Group string `json:"group,omitempty"`
	Quote string `json:"quote"`
}

type structuralNodeInput struct {
	ID       string             `json:"id"`
	Type     string             `json:"type"`
	Label    string             `json:"label"`
	Evidence structuralEvidence `json:"evidence"`
}

type structuralCase struct {
	Section   int                 `json:"section"`
	Window    [2]int              `json:"window"`
	Child     structuralNodeInput `json:"child"`
	Predicate string              `json:"predicate"`
	Parents   []structuralParent  `json:"parents"`
}

type structuralRequest struct {
	Stage    string                   `json:"stage"`
	Document string                   `json:"document"`
	Revision int                      `json:"revision"`
	Outline  []outlineEntry           `json:"outline"`
	Rules    map[string]HierarchyRule `json:"rules"`
	Layouts  map[int][][4]any         `json:"layouts,omitempty"`
	Blocks   []structuralBlock        `json:"blocks"`
	Pages    map[int]int              `json:"pages_by_block,omitempty"`
	Nodes    []structuralNodeInput    `json:"candidate_nodes,omitempty"`
	Cases    []structuralCase         `json:"cases"`
	Findings []StructuralFinding      `json:"findings,omitempty"`
}

// One dictionary per request. A parent can have different witnesses for
// different children, so its UUID alone is not a suitable dictionary key.
func (refs *localRefs) structuralRequest(groups []structuralGroup, stage string) structuralRequest {
	first := groups[0]
	req := structuralRequest{Stage: stage, Document: first.Document, Revision: first.Revision, Outline: first.Outline, Rules: first.Rules, Layouts: map[int][][4]any{}, Pages: map[int]int{}}
	seen := map[int]bool{}
	nodes := map[hierarchyNode]int{}
	shorten := func(h hierarchyNode) structuralNodeInput {
		q := h.Evidence
		return structuralNodeInput{refs.encode(h.ID), h.Type, h.Label, structuralEvidence{refs.encode(q.ID), q.Block, q.Group, q.Quote}}
	}
	for _, g := range groups {
		if _, ok := req.Layouts[g.Section]; !ok {
			for _, l := range g.Layout {
				req.Layouts[g.Section] = append(req.Layouts[g.Section], [4]any{l.Block, l.Kind, l.Label, l.Depth})
			}
		}
		for _, p := range g.Blocks {
			if seen[p.Block] {
				continue
			}
			seen[p.Block] = true
			req.Blocks = append(req.Blocks, structuralBlock{p.Block, p.Text})
			if p.page > 0 {
				req.Pages[p.Block] = p.page
			}
		}
		for _, h := range g.Cases {
			c := structuralCase{Section: g.Section, Window: [2]int{g.Blocks[0].Block, g.Blocks[len(g.Blocks)-1].Block}, Child: shorten(h.Child), Predicate: h.Predicate, Parents: []structuralParent{}}
			for _, p := range h.Parents {
				if nodes[p] == 0 {
					req.Nodes = append(req.Nodes, shorten(p))
					nodes[p] = len(req.Nodes)
				}
				c.Parents = append(c.Parents, structuralParent{refs.encode(p.ID), nodes[p]})
			}
			req.Cases = append(req.Cases, c)
		}
		if stage == structuralStage+"-review" {
			for _, f := range g.Findings {
				f.ID, f.Subject, f.Parent = refs.encode(f.ID), refs.encode(f.Subject), refs.encode(f.Parent)
				f.Source, f.ParentSource = refs.encode(f.Source), refs.encode(f.ParentSource)
				req.Findings = append(req.Findings, f)
			}
		}
	}
	return req
}

type globalStructureRequest struct {
	Stage   string                   `json:"stage"`
	Rules   map[string]HierarchyRule `json:"rules"`
	Columns []string                 `json:"item_columns,omitempty"`
	Items   any                      `json:"items"`
	Changes []StructuralEdit         `json:"changes,omitempty"`
}

// Both global passes receive the entire hierarchy, including fixed records,
// alternate paths and source coordinates. Large lists share column names.
func (refs *localRefs) globalRequest(g structuralOverview) globalStructureRequest {
	items := slices.Clone(g.Items)
	for i, it := range items {
		it.ID = refs.encode(it.ID)
		it.Parents = slices.Clone(it.Parents)
		for j, id := range it.Parents {
			it.Parents[j] = refs.encode(id)
		}
		items[i] = it
	}
	req := globalStructureRequest{Stage: g.Stage, Rules: g.Rules, Items: items, Changes: slices.Clone(g.Changes)}
	if len(items) > 8 {
		req.Columns = []string{"id", "type", "label", "document", "block", "page", "parents", "quote", "status", "detail"}
		rows := make([][10]any, len(items))
		for i, it := range items {
			rows[i] = [10]any{it.ID, it.Type, it.Label, it.Document, it.Block, it.Page, it.Parents, it.Quote, it.Status, it.Detail}
		}
		req.Items = rows
	}
	for i, e := range req.Changes {
		e.ID, e.Target = refs.encode(e.ID), refs.encode(e.Target)
		e.Subjects = slices.Clone(e.Subjects)
		for j, id := range e.Subjects {
			e.Subjects[j] = refs.encode(id)
		}
		req.Changes[i] = e
	}
	return req
}

// A missing reference must not turn a proposed parent into an empty parent.
func (refs *localRefs) restore(id string) (string, error) {
	if id == "" {
		return "", nil
	}
	full := refs.decode(id)
	if full == "" {
		return "", validationIssue("unknown structural reference")
	}
	return full, nil
}

type structuralVerdict struct {
	ID       string `json:"id"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func (refs *localRefs) structuralVotes(raw []byte, count int) (map[string]structuralVerdict, error) {
	var reply struct{ Verdicts []structuralVerdict }
	if err := wire.Decode(raw, &reply); err != nil {
		return nil, err
	}
	if len(reply.Verdicts) != count {
		return nil, validationIssue("expected one verdict per structural decision")
	}
	votes := map[string]structuralVerdict{}
	for _, d := range reply.Verdicts {
		d.ID = refs.decode(d.ID)
		if blank(d.ID, d.Reason) || votes[d.ID].ID != "" {
			return nil, validationIssue("unknown, duplicate or unexplained structural verdict")
		}
		votes[d.ID] = d
	}
	return votes, nil
}

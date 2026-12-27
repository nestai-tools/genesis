package analysis

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
)

type structuralNode struct {
	Entity
	source *Citation
}
type structuralLayer struct {
	scope     map[string]bool
	edits     map[string]string
	effective []StructuralFinding
	paths     map[string][]structuralNode
	nodes     []structuralNode
	edges     []Fact
}

func (f StructuralFinding) key() string {
	return synthesisID(structuralStage, f.Subject, f.Source, f.Parent, f.ParentSource, f.Containers)
}
func (f StructuralFinding) unresolved() bool { return f.Parent == "" && len(f.Containers) == 0 }
func (v *View) structuralNode(id, source string) (structuralNode, error) {
	for _, f := range v.Rows[id] {
		if ownQuote(f, id) && f.Source.ID == source {
			return structuralNode{v.ByID[id], f.Source}, nil
		}
	}
	return structuralNode{}, fmt.Errorf("missing active evidence for %s", id)
}

// Paths run from a source-backed child outward. Check each hop, including the
// type of a proposed intermediate container, before considering the verdict.
func (v *View) structuralPath(b SchemaBundle, f StructuralFinding) ([]structuralNode, error) {
	child, err := v.structuralNode(f.Subject, f.Source)
	if err != nil {
		return nil, err
	}
	rule, ok := b.parentRule(child.Type)
	if !ok || v.membership(b, child.ID, rule) != "" || len(f.Containers) > 8 || f.ID != f.key() || blank(f.Reason) || (f.Parent == "") != (f.ParentSource == "") {
		return nil, fmt.Errorf("invalid structural subject %s", f.Subject)
	}
	path := []structuralNode{child}
	if f.unresolved() {
		return path, nil
	}
	doc := child.source.DocumentID
	for _, c := range slices.Backward(f.Containers) {
		block, ok := v.blockFor(doc, c.Block)
		if !ok || c.Block > path[len(path)-1].source.Block || blank(c.Label) || !strings.Contains(c.Quote, c.Label) || b.canonical(c.Type) != c.Type {
			return nil, fmt.Errorf("invalid heading at block %d, use an exact label in source order", c.Block)
		}
		cite, err := (&temporalBlock{Block: c.Block, Text: block.Text, passage: block}).cite(c.Quote)
		if err != nil {
			return nil, err
		}
		id := synthesisID("structural-container", doc, block.revision, c.Block, c.Type, normalizeQuery(c.Label))
		n := Entity{ID: id, Type: c.Type, Label: c.Label, Description: "Structural Discovery · " + block.Section, Card: v.reportPath(structuralStage) + id + ".md", Counts: Counts{Artifacts: 1, Mentions: 1, Evidence: 1}}
		if v.ByID[id].ID != "" {
			return nil, fmt.Errorf("container identity collision %s", id)
		}
		path = append(path, structuralNode{n, cite})
	}
	if f.Parent != "" {
		parent, err := v.structuralNode(f.Parent, f.ParentSource)
		if err != nil {
			return nil, err
		}
		if parent.ID == child.ID || parent.source.DocumentID != doc || parent.source.Revision != child.source.Revision {
			return nil, fmt.Errorf("parent must belong to %s", doc)
		}
		path = append(path, parent)
	} else if _, ok := b.parentRule(path[len(path)-1].Type); ok {
		return nil, fmt.Errorf("missing root above %s", path[len(path)-1].Type)
	}
	for i, p := range path[1:] {
		r, ok := b.parentRule(path[i].Type)
		if !ok || !slices.Contains(r.Parents, b.canonical(p.Type)) {
			return nil, fmt.Errorf("%s cannot contain %s", p.Type, path[i].Type)
		}
	}
	return path, nil
}

func (v *View) compileLocal(b SchemaBundle, r *StructuralReport, auto bool) (*structuralLayer, error) {
	paths := map[string][]structuralNode{}
	layer := &structuralLayer{paths: paths, effective: r.Findings, scope: map[string]bool{}}
	parents := map[string][]string{}
	for _, n := range v.Entities {
		rule, ok := b.parentRule(n.Type)
		if !ok {
			continue
		}
		for _, rows := range [][]Fact{v.Rows[n.ID], v.Inferred[n.ID]} {
			for _, f := range rows {
				if f.Subject == n.ID && (f.Kind == "inferred" || f.Kind == "relation" && !f.Source.Archived) && b.predicate(b.canonical(n.Type), f.Predicate) == rule.Predicate {
					layer.scope[n.ID], layer.scope[f.Target] = true, true
					parents[n.ID] = append(parents[n.ID], f.Target)
				}
			}
		}
	}
	for _, f := range r.Findings {
		path, err := v.structuralPath(b, f)
		if err != nil {
			return nil, err
		}
		if paths[f.Subject] != nil || !validHistory(f.History) || f.History[0].Decision == "accept" && (f.Confidence != "high" || f.unresolved()) || f.unresolved() && accepted(f.History) {
			return nil, fmt.Errorf("invalid structural decision for %s", f.Subject)
		}
		layer.scope[f.Subject], layer.scope[f.Parent] = true, true
		paths[f.Subject] = path
		if accepted(f.History) {
			for i, p := range path[1:] {
				id := path[i].ID
				if !slices.Contains(parents[id], p.ID) {
					parents[id] = append(parents[id], p.ID)
				}
			}
		}
	}
	seen := map[string]bool{}
	// Sibling batches may quote different portions of the same heading.
	// Give every projected edge the exact citation saved for that container.
	headings := map[string]*Citation{}
	for i, f := range r.Findings {
		if !accepted(f.History) {
			continue
		}
		path := paths[f.Subject]
		conflict := false
		for j, p := range path[1:] {
			id := path[j].ID
			if len(parents[id]) != 1 || reaches(parents, p.ID, id) {
				conflict = true
				break
			}
		}
		if conflict {
			if !auto {
				return nil, fmt.Errorf("conflicting parents or cycle for %s", f.Subject)
			}
			r.Findings[i].History = append(f.History, judgment("validator", "ambiguous", "Conflicting parents or containment cycle."))
			continue
		}
		for j, p := range path[1:] {
			if p.ID != f.Parent {
				if headings[p.ID] == nil {
					layer.nodes = append(layer.nodes, p)
					headings[p.ID] = p.source
				}
				p.source = headings[p.ID]
			}
			child := path[j]
			if j > 0 {
				child.source = headings[child.ID]
			}
			rule, _ := b.parentRule(child.Type)
			id := synthesisID("structural-edge", child.ID, rule.Predicate, p.ID)
			if seen[id] {
				continue
			}
			seen[id] = true
			sources := []*Citation{child.source}
			if child.source.ID != p.source.ID {
				sources = append(sources, p.source)
			}
			layer.edges = append(layer.edges, Fact{ID: id, Kind: "inferred", StructuralIndex: "knowledge/" + structuralStage + "/" + r.Snapshot + "/index.md", Subject: child.ID, Target: p.ID, Predicate: rule.Predicate, Sources: sources, Reason: f.Reason, Confidence: f.Confidence})
		}
	}
	return layer, nil
}

// Preserve the exact base used by discovery, temporal analysis and replay.
func (v *View) withStructure() *View {
	if v.structural == nil {
		return v
	}
	x := *v
	x.structural = nil
	x.Entities = slices.Clone(v.Entities)
	x.Sections = slices.Clone(v.Sections)
	x.Rows = maps.Clone(v.Rows)
	x.ByID = maps.Clone(v.ByID)
	x.Inferred = maps.Clone(v.Inferred)
	if x.Inferred == nil {
		x.Inferred = map[string][]Fact{}
	}
	for _, n := range v.structural.nodes {
		x.Entities = append(x.Entities, n.Entity)
		x.ByID[n.ID] = n.Entity
		x.Rows[n.ID] = []Fact{{ID: synthesisID("structural-mention", n.ID), Subject: n.ID, Kind: "mention", Value: n.Label, Source: n.source}}
		for i, s := range x.Sections {
			if s.Path == n.source.Path {
				x.Sections[i].Entities = append(slices.Clone(s.Entities), n.ID)
				slices.Sort(x.Sections[i].Entities)
				break
			}
		}
	}
	for _, f := range v.structural.edges {
		for _, id := range []string{f.Subject, f.Target} {
			x.Inferred[id] = append(slices.Clip(x.Inferred[id]), f)
		}
	}
	return &x
}

func (n structuralNode) markdown() []byte {
	return []byte(fmt.Sprintf("# %s\n\n[Structural Discovery](index.md) · %s\n\n`%s`\n\n%s\n\n%s\n\n> %s\n", plain(n.Label), plain(n.Type), n.ID, plain(n.Description), n.source.address("../../../"), plain(n.source.Quote)))
}

func (v *View) structuralFiles(dir *os.Root, files, prev map[string][]byte) error {
	for _, n := range v.structural.nodes {
		raw, err := wire.Marshal(n.source.evidence)
		if err != nil {
			return err
		}
		files["knowledge/structural-discovery/evidence/"+n.source.ID+".gfb"] = raw
		files[n.Card] = n.markdown()
	}
	return v.inferenceCards(dir, files, prev)
}
func (v *View) structuralMarkdown(out *strings.Builder, history func(string, []Judgment), cite func(*Citation)) {
	fmt.Fprintf(out, "# Structural Discovery · %d\n\n[Indeks wiedzy](../../index.md) · [Raport](report.gfb)\n", len(v.Structural.Findings))
	if g := v.Structural.Global; g != nil {
		fmt.Fprintf(out, "\n## Global Structural Review\n\n%s\n", plain(g.Summary))
		for _, e := range g.Changes {
			fmt.Fprintf(out, "\n### %s · %s\n\n%s → `%s` · %s\n", e.Operation, current(e.History).Decision, strings.Join(e.Subjects, ", "), e.Target, plain(e.Reason))
			history(e.ID, e.History)
		}
	}
	for i, f := range v.structural.effective {
		path := v.structural.paths[f.Subject]
		fmt.Fprintf(out, "\n## %s · %s\n\n%s · %s\n", current(f.History).Decision, plain(path[0].Label), f.Confidence, plain(f.Reason))
		for _, n := range path {
			label := plain(n.Label)
			if accepted(f.History) || v.ByID[n.ID].ID != "" {
				label = "[" + label + "](../../../" + n.Card + ")"
			}
			fmt.Fprintf(out, "\n**%s** · %s\n", label, plain(n.Type))
			cite(n.source)
		}
		old := v.Structural.Findings[i]
		history(old.ID, old.History)
		if old.ID != f.ID || current(f.History) != current(old.History) {
			fmt.Fprintln(out, "\nGlobal Structural Review")
			history(v.structural.edits[f.Subject], f.History)
		}
	}
}

package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
)

// A workspace UUID qualifies every hit. Identical document or artifact IDs
// across projects never imply an identity match.
type LinkedHit struct {
	Workspace   string `json:"workspace"`
	WorkspaceID string `json:"workspace_id"`
	Snapshot    string `json:"snapshot_sha256"`
	ID          string `json:"id,omitempty"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Document    string `json:"document_id"`
	Revision    int    `json:"revision"`
	Path        string `json:"path"`
	Block       int    `json:"block,omitempty"`
	Quote       string `json:"quote,omitempty"`
}

type LinkedSearch struct {
	Hits  []LinkedHit `json:"hits"`
	Total int         `json:"total"`
	More  bool        `json:"more"`
}

// SearchLinked only reads accepted workspace knowledge. The HTTP action
// catalog deliberately does not grant access to this local registry.
func SearchLinked(ctx context.Context, root string, opt NavigationOptions) (LinkedSearch, error) {
	out := LinkedSearch{Hits: []LinkedHit{}}
	if blank(opt.Query) || opt.Limit < 0 || opt.Offset < 0 {
		return out, fmt.Errorf("query and non-negative limits required")
	}
	if opt.Limit == 0 {
		opt.Limit = 20
	}
	members, err := workspace.Linked(root)
	if err != nil {
		return out, err
	}
	var lists [][]LinkedHit
	for _, m := range members {
		v, err := KnowledgeView(ctx, m.Path)
		if err != nil {
			return out, err
		}
		var list []LinkedHit
		matches, sections := v.find(opt.Query, opt.Type, false)
		for _, n := range matches {
			docs := map[string]bool{}
			for _, f := range v.Rows[n.ID] {
				c := f.Source
				if c == nil || c.Archived || docs[c.DocumentID] {
					continue
				}
				docs[c.DocumentID] = true
				list = append(list, LinkedHit{m.Name, m.WorkspaceID, v.Snapshot, n.ID, n.Label, n.Type, c.DocumentID, c.Revision, c.Path, c.Block, c.Quote})
			}
		}
		for _, sec := range sections {
			list = append(list, LinkedHit{Workspace: m.Name, WorkspaceID: m.WorkspaceID, Snapshot: v.Snapshot, Label: sec.Title, Type: "section", Document: sec.Document, Revision: sec.Revision, Path: sec.Path})
		}
		out.Total += len(list)
		lists = append(lists, list)
	}
	for pos, n := 0, 0; n < out.Total && len(out.Hits) < opt.Limit; pos++ {
		for _, list := range lists {
			if pos >= len(list) {
				continue
			}
			if n >= opt.Offset && len(out.Hits) < opt.Limit {
				out.Hits = append(out.Hits, list[pos])
			}
			n++
		}
	}
	out.More = out.Total-min(out.Total, opt.Offset) > len(out.Hits)
	return out, nil
}

type linkedView struct {
	member workspace.Registration
	view   *View
}
type questionScope []linkedView

func openQuestions(ctx context.Context, root string, links, passages bool) (questionScope, error) {
	members := []workspace.Registration{{Path: root}}
	if links {
		var err error
		members, err = workspace.Linked(root)
		if err != nil {
			return nil, err
		}
	}
	var scope questionScope
	for _, m := range members {
		var texts map[string][]passage
		if passages {
			texts = make(map[string][]passage)
		}
		v, err := readView(ctx, m.Path, texts)
		if err != nil {
			return nil, err
		}
		scope = append(scope, linkedView{m, v})
	}
	return scope, nil
}

func (scope questionScope) checkAccess(root string) error {
	members, err := workspace.Linked(root)
	if err != nil {
		return err
	}
	if len(members) != len(scope) {
		return fmt.Errorf("linked workspaces changed")
	}
	for i, m := range members {
		w := scope[i].member
		if m.WorkspaceID != w.WorkspaceID || m.InstanceID != w.InstanceID || m.Path != w.Path || m.Name != w.Name {
			return fmt.Errorf("linked workspaces changed")
		}
	}
	return nil
}

func (scope questionScope) snapshot() string {
	if scope[0].member.WorkspaceID == "" {
		return scope[0].view.Snapshot
	}
	var all [][]string
	for _, w := range scope {
		all = append(all, []string{w.member.Name, w.member.WorkspaceID, w.member.InstanceID, w.view.Snapshot})
	}
	data, _ := json.Marshal(all)
	return digest(data)
}

func (scope questionScope) catalog() []string {
	if scope[0].member.WorkspaceID == "" {
		return scope[0].view.catalogLabels()
	}
	var out []string
	for _, w := range scope {
		size := 0
		for _, label := range w.view.catalogLabels() {
			label = w.member.Name + " · " + label
			size += len(label)
			if size > 32000/len(scope) {
				break
			}
			out = append(out, label)
		}
	}
	return out
}

// Interleave independent result sets under a single budget. Only primary
// passages are used here, keeping workspace-local review IDs out of the mix.
func (scope questionScope) selectLinked(plans []passageSelection, budget int) ([]passage, int, int) {
	var queues [][]passage
	total := 0
	for pos, w := range scope {
		list, _, omitted := plans[pos].selectPassages(budget)
		for i := range list {
			list[i].Workspace = w.member.Name
			list[i].WorkspaceID = w.member.WorkspaceID
		}
		queues = append(queues, list)
		total += len(list) + omitted
	}
	var blocks []passage
	size := 2
	for remaining := true; remaining; {
		remaining = false
		for i := range queues {
			for len(queues[i]) > 0 {
				b := queues[i][0]
				queues[i] = queues[i][1:]
				b.Number = len(blocks) + 1
				data, _ := json.Marshal(b)
				cost := utf8.RuneCount(data)
				if len(blocks) > 0 {
					cost++
				}
				if (size+cost+3)/4 > budget {
					continue
				}
				size += cost
				blocks = append(blocks, b)
				break
			}
			remaining = remaining || len(queues[i]) > 0
		}
	}
	if len(blocks) == 0 {
		return nil, 0, total
	}
	data, _ := json.Marshal(blocks)
	return blocks, projection.Tokens(string(data)), total - len(blocks)
}

func (scope questionScope) verify(blocks []passage) error {
	for _, w := range scope {
		if w.member.WorkspaceID == "" {
			return verifyPassages(w.member.Path, blocks)
		}
		var selected []passage
		var positions []int
		for i, b := range blocks {
			if b.WorkspaceID == w.member.WorkspaceID {
				selected = append(selected, b)
				positions = append(positions, i)
			}
		}
		if err := verifyPassages(w.member.Path, selected); err != nil {
			return err
		}
		for i, pos := range positions {
			blocks[pos] = selected[i]
		}
	}
	return nil
}

func (scope questionScope) empty() bool {
	return !slices.ContainsFunc(scope, func(w linkedView) bool { return len(w.view.passages) > 0 })
}

package instance

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/projection"
)

// ImpactReport contains addresses and reasons, never saved answers or the
// text of private additions. Review means a dependency requires attention.
type ImpactReport struct {
	Info
	Status   string    `json:"status"`
	ToCommit string    `json:"to_workspace_commit,omitempty"`
	To       string    `json:"to_generation"`
	Changes  []string  `json:"changes,omitempty"`
	Affected []string  `json:"affected,omitempty"`
	Blocked  []string  `json:"blocked,omitempty"`
	Findings []Finding `json:"new_findings,omitempty"`
}

func (e Engine) publicationImpact(ctx context.Context, owner string, q Request) (Result, error) {
	out := Result{Status: "complete"}
	if q.Apply || q.ID == "" && q.Name == "" {
		return out, errors.New("impact requires an instance ID or projection name and never applies changes")
	}
	semantic := q.Semantic || q.Ticket != "" || e.Generate != nil
	if semantic && q.ID == "" {
		return out, errors.New("semantic review requires a single instance ID")
	}
	if q.ID != "" && !validInstanceID(q.ID) {
		return out, errors.New("invalid instance ID")
	}
	ids := []string{q.ID}
	var err error
	if q.ID == "" {
		ids, err = e.Store.List(ctx)
		if err != nil {
			return out, err
		}
	}
	var next projection.Published
	previous := map[string]projection.Published{}
	for _, id := range ids {
		s, err := e.Store.Load(ctx, id)
		if err != nil {
			return out, err
		}
		if !s.matches(owner, id) {
			return out, errors.New("invalid instance or workspace mismatch")
		}
		if q.Name != "" && s.Projection != q.Name {
			if q.ID != "" {
				return out, errors.New("instance belongs to another projection")
			}
			continue
		}
		if next.Generation == "" {
			next, err = e.openRelease(owner, s.Projection)
			if err != nil {
				return out, err
			}
			out.PublicationStatus = "unknown"
			if e.ProjectDir == "" {
				status, err := analysis.ProjectionStatus(e.Root, s.Projection)
				if err == nil && status.Published != nil && status.Published.Generation == next.Generation {
					out.PublicationStatus = status.Status
				}
			}
		}
		old, ok := previous[s.Generation]
		if !ok {
			old, err = projection.OpenPinned(e.publicationRoot(), s.Release)
			if err != nil {
				return out, err
			}
			previous[s.Generation] = old
		}
		future := *s
		report, err := e.comparePublication(ctx, s, &future, q, old, next)
		if err != nil {
			return out, fmt.Errorf("instance %s: %w", id, err)
		}
		out.Reports = append(out.Reports, report)
		if semantic {
			out.Total = 1
			if report.Status != "review" {
				if q.Ticket != "" {
					return out, ErrConflict
				}
				return out, nil
			}
			return e.reviewImpact(ctx, s, &future, q, out)
		}
	}
	out.Total = len(out.Reports)
	return out, nil
}

func (e Engine) comparePublication(ctx context.Context, s, copyState *State, q Request, old, next projection.Published) (ImpactReport, error) {
	report := ImpactReport{Info: s.Info, To: next.Generation, ToCommit: next.Commit}

	// A caller may provide the next external form schema. If neither release
	// embeds one, compare the pinned definition against the new source files.
	if q.Definition == nil && !s.Definition.GraphOnly && next.Files["instance.json"] == "" && next.Files["fields.json"] == "" && old.Files["instance.json"] == "" && old.Files["fields.json"] == "" {
		q.Definition = &s.Definition
	}
	preview, err := e.migrateTo(ctx, copyState, q, Result{}, next)
	if err != nil {
		return report, err
	}
	m := preview.Migration
	report.Blocked = m.Blocked
	if preview.Status == "unchanged" {
		report.Status = "unchanged"
		return report, nil
	}
	changed := map[string]bool{}
	fields := map[string]bool{}
	for kind, list := range map[string][]string{"added": m.Added, "removed": m.Removed, "changed": m.Changed} {
		for _, id := range list {
			fields[id] = true
			changed[kind+"/field/"+id] = true
		}
	}
	before, after := sources(old), sources(next)
	for id, f := range copyState.Definition.Fields {
		for _, ref := range f.Sources {
			a, errA := before.read(ref)
			b, errB := after.read(ref)
			if errB != nil {
				return report, errB
			}
			if errA != nil || a != b {
				fields[id] = true
				changed["source/"+ref] = true
			}
		}
	}
	rules := func(d Definition) map[string][]Rule {
		r := map[string][]Rule{}
		for _, rule := range d.Rules {
			r[rule.Target] = append(r[rule.Target], rule)
		}
		return r
	}
	a, b := rules(s.Definition), rules(copyState.Definition)
	for _, set := range []map[string][]Rule{a, b} {
		for k := range set {
			if hash(a[k]) != hash(b[k]) {
				fields[k] = true
				changed["rules/"+k] = true
			}
		}
	}
	affected := map[string]bool{}
	for _, state := range []*State{s, copyState} {
		if err := state.checkGraphSize(); err != nil {
			return report, err
		}
		g := state.graph()
		var starts []string
		for k := range fields {
			starts = append(starts, g.rows[k]...)
		}
		for _, path := range append(starts, walk(g.downstream, starts)...) {
			if _, ok := state.Values[path]; ok {
				affected["field/"+path] = true
			}
		}
	}
	prior := map[string]bool{}
	for _, f := range s.validate("") {
		prior[hash(f)] = true
	}
	for _, f := range preview.Findings {
		if !prior[hash(f)] {
			report.Findings = append(report.Findings, f)
			for _, path := range f.Paths {
				affected["field/"+path] = true
			}
		}
	}
	if s.Extension != nil || s.Definition.GraphOnly {
		left, err := PublishedGraph(old)
		if err != nil {
			return report, err
		}
		right, err := PublishedGraph(next)
		if err != nil {
			return report, err
		}
		graphImpact(left, right, s.Extension, changed, affected)
	}
	report.Changes, report.Affected = sortedKeys(changed), sortedKeys(affected)
	report.Status = "unaffected"
	if len(report.Affected) > 0 {
		report.Status = "review"
	}
	if len(report.Blocked) > 0 {
		report.Status = "blocked"
	}
	return report, nil
}

// A changed base relationship affects both endpoints. Follow links through
// private nodes only, so one edit does not invalidate the entire source graph.
func graphImpact(left, right Graph, extra *Graph, changed, affected map[string]bool) {
	fingerprint := func(g Graph) map[string]string {
		m := map[string]string{}
		for _, n := range g.Nodes {
			m[n.ID] = hash(n)
		}
		for _, r := range g.Edges {
			m[r.ID] = hash(r)
		}
		return m
	}
	a, b := fingerprint(left), fingerprint(right)
	seeds := map[string]bool{}
	for _, g := range []Graph{left, right} {
		for _, n := range g.Nodes {
			if a[n.ID] != b[n.ID] {
				changed["graph/"+n.ID] = true
				seeds[n.ID] = true
			}
		}
		for _, r := range g.Edges {
			if a[r.ID] != b[r.ID] {
				changed["graph/"+r.ID] = true
				seeds[r.From], seeds[r.To] = true, true
			}
		}
	}
	if extra == nil {
		return
	}
	adj := map[string][]string{}
	local := extra.ids()
	for _, r := range extra.Edges {
		adj[r.From] = append(adj[r.From], r.ID)
		adj[r.To] = append(adj[r.To], r.ID)
		for _, id := range []string{r.From, r.To} {
			if local[id] == "node" {
				adj[r.ID] = append(adj[r.ID], id)
			}
		}
	}
	for _, note := range extra.Annotations {
		adj[note.Target] = append(adj[note.Target], note.ID)
	}
	for _, id := range walk(adj, sortedKeys(seeds)) {
		affected["graph/"+id] = true
	}
}

// Inspect a prospective migration in memory. Private form values stay
// excluded even when the new schema relaxes the old privacy setting.
func (e Engine) reviewImpact(ctx context.Context, s, future *State, q Request, out Result) (Result, error) {
	if err := s.checkExclusions(q.Exclude); err != nil {
		return out, err
	}
	if q.Budget == 0 {
		q.Budget = 24000
	}
	q.Mode = "static"
	q.IncludeHistory = false
	q.Exclude = slices.Clone(q.Exclude)
	for _, key := range sortedKeys(s.Definition.Fields) {
		if s.Definition.Fields[key].Private {
			q.Exclude = append(q.Exclude, key)
		}
	}
	var paths []string
	targets := map[string]bool{}
	fields := &Packet{Budget: q.Budget}
	seen := map[Item]bool{}
	for _, address := range out.Reports[0].Affected {
		kind, id, _ := strings.Cut(address, "/")
		if kind == "graph" {
			targets[id] = true
		} else {
			if !q.visible(future, id) {
				continue
			}
			q.Path = id
			r, err := e.buildContext(ctx, future, q, Result{})
			if err != nil {
				return out, err
			}
			if len(r.Context.Omitted) > 0 {
				return out, errors.New("increase budget for impact review")
			}
			for _, item := range r.Context.Items {
				if seen[item] {
					continue
				}
				if err := fields.add(item, true); err != nil {
					return out, err
				}
				seen[item] = true
			}
		}
		paths = append(paths, address)
	}
	if len(paths) == 0 {
		return out, errors.New("no visible affected answers or additions for review")
	}
	input := map[string]any{"new_generation": future.Generation, "review_paths": paths, "form": fields.Items}
	if len(targets) > 0 {
		base, extra, err := e.graphs(future)
		if err != nil {
			return out, err
		}
		merged, _ := graphView(base, extra, "merged")
		nodes := map[string]bool{}
		for _, n := range extra.Nodes {
			if targets[n.ID] {
				nodes[n.ID] = true
			}
		}
		for _, r := range extra.Edges {
			if targets[r.ID] {
				nodes[r.From], nodes[r.To] = true, true
			}
		}
		for _, a := range extra.Annotations {
			if targets[a.ID] {
				nodes[a.Target] = true
			}
		}
		packet, err := graphPacket(merged, Request{Budget: q.Budget, Options: Options{Targets: sortedKeys(nodes)}})
		if err != nil {
			return out, err
		}
		if packet.Omitted > 0 || packet.Tokens+fields.Tokens > q.Budget {
			return out, errors.New("increase budget for complete impact context")
		}
		input["graph"] = packet.Sources
	}
	var reply struct {
		Findings []Finding `json:"findings"`
	}
	pending, err := e.exchange(ctx, s, q, &out, "validate", "Review the existing additions and answers in review_paths against the NEW projection and its requirements before migration. Use the exact prefixed paths in findings. Distinguish permissible fiction from actual contradictions. Identify incompatible rules, evidence and missing information. Explain each verdict. Do not propose edits.", input, &reply)
	if err != nil || pending {
		return out, err
	}
	ok, err := reviewComplete(paths, reply.Findings)
	if err != nil {
		return out, err
	}
	next, err := e.openRelease(s.Workspace, s.Projection)
	if err != nil {
		return out, err
	}
	if next.Generation != future.Generation {
		return out, ErrConflict
	}
	if err = e.current(ctx, s); err != nil {
		return out, err
	}
	out.Findings = reply.Findings
	out.Status = "consistent"
	if !ok || len(out.Reports[0].Findings) > 0 {
		out.Status = "issues"
	} else if len(paths) < len(out.Reports[0].Affected) {
		out.Status = "partial"
	}
	return out, nil
}

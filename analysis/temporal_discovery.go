package analysis

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/internal/wire"
)

// TemporalDiscoveryReport is an inferred layer. The event IDs point to the
// reviewed Temporal evidence. Even approved constraints never rewrite it.
type TemporalDiscoveryReport struct {
	SynthesisHeader
	Profiles []string          `json:"profiles"`
	Findings []TemporalFinding `json:"findings"`
}

type TemporalFinding struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Events     []string   `json:"events"`
	Artifacts  []string   `json:"artifacts"`
	Label      string     `json:"label"`
	Start      string     `json:"start"`
	End        string     `json:"end"`
	Confidence string     `json:"confidence"`
	Reason     string     `json:"reason"`
	History    []Judgment `json:"history,omitempty"`
}

func (f TemporalFinding) key() string {
	ids := slices.Clone(f.Events)
	kind, topic := f.Kind, ""
	switch kind {
	case "after":
		kind = "before"
		slices.Reverse(ids)
	case "same_event", "conflict", "overlaps", "thread":
		slices.Sort(ids)
		if kind == "thread" {
			topic = normalizeQuery(f.Label)
		}
	case "narrower":
		slices.Sort(ids[1:])
	}
	return synthesisID("temporal-discovery", kind, ids, topic, f.Start, f.End)
}

func (f TemporalFinding) check(events map[string]Event) ([]string, error) {
	if len(f.Events) < 2 || (len(f.Events) > 2 && f.Kind != "thread" && f.Kind != "narrower") || blank(f.Reason) || blank(f.Label) {
		return nil, validationIssue("expected a label, reason and two events (or more for threads and constraints)")
	}
	seen, artifacts := map[string]bool{}, map[string]bool{}
	for _, id := range f.Events {
		e, ok := events[id]
		if !ok || seen[id] {
			return nil, validationIssue("unknown or repeated event ID")
		}
		seen[id], artifacts[e.Artifact] = true, true
	}
	if f.Kind == "narrower" {
		target := events[f.Events[0]]
		lo, hi, _ := target.bounds()
		x, y, err := (EventTime{Start: f.Start, End: f.End}).bounds()
		if err != nil || x < lo || y > hi || x == lo && y == hi {
			return nil, validationIssue("expected a strict subinterval of the target")
		}
		supported := func(date string) bool {
			return slices.ContainsFunc(f.Events[1:], func(id string) bool {
				a := events[id]
				return date != "" && (date == a.Start || date == a.End)
			})
		}
		if (f.Start != target.Start && !supported(f.Start)) || (f.End != target.End && !supported(f.End)) {
			return nil, validationIssue("copy each changed bound verbatim from an anchor event")
		}
	} else if f.Start != "" || f.End != "" {
		return nil, validationIssue("only narrower may supply bounds")
	}
	return slices.Sorted(maps.Keys(artifacts)), nil
}

func (g *timeGroup) propose(raw []byte, events map[string]Event) error {
	var reply struct{ Findings []TemporalFinding }
	if err := wire.Decode(raw, &reply); err != nil {
		return err
	}
	available := map[string]Event{}
	for _, e := range g.Events {
		available[e.ID] = events[e.ID]
	}
	for i := range reply.Findings {
		f := &reply.Findings[i]
		var err error
		f.Artifacts, err = f.check(available)
		if err != nil {
			return temporalIssue("findings", i, validationIssue(err.Error()))
		}
		f.ID = f.key()
	}
	g.Findings = reply.Findings
	return nil
}

func (g *timeGroup) review(raw []byte) error {
	var reply struct {
		Verdicts []struct{ ID, Decision, Reason string }
	}
	if err := wire.Decode(raw, &reply); err != nil {
		return err
	}
	if len(reply.Verdicts) != len(g.Findings) {
		return validationIssue("expected one verdict for every finding")
	}
	byID := map[string]Judgment{}
	for i, d := range reply.Verdicts {
		if _, ok := byID[d.ID]; ok || blank(d.Reason) {
			return temporalIssue("verdicts", i, "duplicate verdict or empty reason")
		}
		byID[d.ID] = judgment("ai", d.Decision, d.Reason)
	}
	checked := slices.Clone(g.Findings)
	for i, f := range checked {
		j, ok := byID[f.ID]
		if !ok {
			return temporalIssue("findings", i, "missing verdict, copy its exact finding ID")
		}
		if j.Decision == "accept" && f.Confidence != "high" {
			return temporalIssue("findings", i, "confidence below high, decision must be ambiguous or reject")
		}
		checked[i].History = []Judgment{j}
	}
	g.Findings = checked
	return nil
}

// Validate inference on a disposable graph. Alias equal occurrences, intersect
// their bounds and check the entire chain together with existing precedence.
func consistentFindings(events map[string]Event, links []TemporalLink, findings []TemporalFinding) error {
	parent := map[string]string{}
	root := func(id string) string {
		for parent[id] != "" {
			id = parent[id]
		}
		return id
	}
	for _, f := range findings {
		if accepted(f.History) && f.Kind == "same_event" {
			a, b := root(f.Events[0]), root(f.Events[1])
			if events[a].Axis != events[b].Axis {
				return errors.New("equivalent events require the same axis")
			}
			if a != b {
				parent[b] = a
			}
		}
	}
	merged := map[string]Event{}
	tighten := func(id string, t EventTime) error {
		id = root(id)
		e, ok := merged[id]
		if !ok {
			e = events[id]
		}
		lo, hi, _ := e.bounds()
		x, y, _ := t.bounds()
		if x > hi || y < lo {
			return errors.New("incompatible event date constraints")
		}
		if x > lo {
			e.Start = t.Start
		}
		if y < hi {
			e.End = t.End
		}
		merged[id] = e
		return nil
	}
	for id, e := range events {
		if err := tighten(id, e.EventTime); err != nil {
			return err
		}
	}
	joint := slices.Clone(links)
	for _, f := range findings {
		if !accepted(f.History) {
			continue
		}
		switch f.Kind {
		case "narrower":
			if err := tighten(f.Events[0], EventTime{Start: f.Start, End: f.End}); err != nil {
				return err
			}
		case "before", "after", "during", "overlaps":
			joint = append(joint, TemporalLink{From: f.Events[0], To: f.Events[1], Kind: f.Kind, History: f.History})
		}
	}
	for i := range joint {
		joint[i].From = root(joint[i].From)
		joint[i].To = root(joint[i].To)
	}
	_, _, err := chronology(slices.Collect(maps.Values(merged)), joint, true)
	return err
}

func (v *View) eventMap() map[string]Event {
	m := make(map[string]Event, len(v.Events))
	for _, e := range v.Events {
		m[e.ID] = e
	}
	return m
}

func (v *View) checkTimeDiscovery(r *TemporalDiscoveryReport) error {
	if !slices.Equal(r.Profiles, v.timeProfiles) {
		return errors.New("wrong temporal discovery profiles")
	}
	events, seen := v.eventMap(), map[string]bool{}
	for _, f := range r.Findings {
		a, err := f.check(events)
		if err != nil || !slices.Equal(a, f.Artifacts) || seen[f.ID] || f.ID != f.key() || !validHistory(f.History) || f.History[0].Decision == "accept" && f.Confidence != "high" {
			return fmt.Errorf("invalid temporal finding %s", f.ID)
		}
		seen[f.ID] = true
	}
	return consistentFindings(events, v.TimeLinks, r.Findings)
}

type timeDiscoveryInput struct {
	profiles []string
	events   map[string]Event
	links    []TemporalLink
	groups   []timeGroup
}

func (in timeDiscoveryInput) run(ctx context.Context, root string, header SynthesisHeader, opt WorkflowOptions, generate Generate) (any, *Task, error) {
	groups := in.groups
	batches := make([]workflowBatch, 0, len(groups))
	for i := range groups {
		g := &groups[i]
		// Keep every event and link for cross-window threads and bounds.
		// Partition only responsibility for the first event of a finding.
		base := *g
		pieces := map[int][]TemporalFinding{}
		var window func(int, int, string) workflowBatch
		window = func(lo, hi int, path string) workflowBatch {
			part := base
			n := hi - lo
			b := workflowBatch{input: part, partID: path, adaptive: true, units: n, expected: 500 + n*300}
			owners := map[string]bool{}
			if path != "" {
				ids := []string{}
				for _, e := range part.Events[lo:hi] {
					ids = append(ids, e.ID)
					owners[e.ID] = true
				}
				b.input = struct {
					timeGroup
					First []string `json:"allowed_first_event_ids"`
				}{part, ids}
				b.guide = "Only propose findings whose first event ID is listed in allowed_first_event_ids. All other events remain available for comparison. For symmetric findings place the earliest event in input order first.\n"
			}
			b.apply = func(raw []byte) error {
				if err := part.propose(raw, in.events); err != nil {
					return err
				}
				for _, f := range part.Findings {
					if path != "" && !owners[f.Events[0]] {
						return validationIssue("first event outside the assigned window")
					}
				}
				pieces[lo] = part.Findings
				g.Findings = nil
				for _, first := range slices.Sorted(maps.Keys(pieces)) {
					g.Findings = append(g.Findings, pieces[first]...)
				}
				reportTask(ctx, func(p *TaskProgress) { p.Synthesis.Cases += len(part.Findings) })
				return nil
			}
			if n > 1 {
				b.split = func() (workflowBatch, workflowBatch) {
					mid := (lo + hi) / 2
					return window(lo, mid, path+"L"), window(mid, hi, path+"R")
				}
			}
			return b
		}
		batches = append(batches, window(0, len(base.Events), ""))
	}
	task, err := exchangePhase(ctx, root, "temporal-discovery", header.Snapshot, &opt, generate, batches, 0)
	if err != nil || task != nil {
		return nil, task, err
	}
	if opt.retryCheck != nil && opt.retryCheck.total == len(batches) {
		return nil, nil, nil
	}
	// Overlapping groups may rediscover an existing link or the same inference.
	seen := map[string]bool{}
	for _, l := range in.links {
		seen[(TemporalFinding{Kind: l.Kind, Events: []string{l.From, l.To}}).key()] = true
	}
	var reviews []workflowBatch
	for i := range groups {
		g := &groups[i]
		unique := []TemporalFinding{}
		for _, f := range g.Findings {
			if !seen[f.ID] {
				seen[f.ID] = true
				unique = append(unique, f)
			}
		}
		g.Findings = unique
		if len(unique) == 0 {
			continue
		}
		g.Stage = "temporal-discovery-review"
		reviews = append(reviews, timeReviewBatch(ctx, g))
	}
	if len(reviews) > 0 {
		task, err = exchangePhase(ctx, root, "temporal-discovery-review", header.Snapshot, &opt, generate, reviews, len(batches))
		if err != nil || task != nil {
			return nil, task, err
		}
	}
	if opt.Ticket != "" {
		return nil, nil, errors.New("stale ticket, prepare again")
	}
	if opt.retryCheck != nil {
		if opt.retryCheck.total != len(batches)+len(reviews) {
			return nil, nil, errors.New("temporal discovery batch count changed")
		}
		return nil, nil, nil
	}
	r := &TemporalDiscoveryReport{SynthesisHeader: header, Profiles: in.profiles, Findings: []TemporalFinding{}}
	for _, g := range groups {
		r.Findings = append(r.Findings, g.Findings...)
	}
	// A local verdict may conflict with an accepted inference in another group.
	// Keep the first consistent prefix and retain each collision for inspection.
	var check func(int, int)
	check = func(lo, hi int) {
		if lo >= hi {
			return
		}
		err := consistentFindings(in.events, in.links, r.Findings[:hi])
		if err == nil {
			return
		}
		if hi-lo == 1 {
			f := &r.Findings[lo]
			f.History = append(f.History, judgment("validator", "ambiguous", err.Error()))
			return
		}
		mid := (lo + hi) / 2
		check(lo, mid)
		check(mid, hi)
	}
	check(0, len(r.Findings))
	r.Recorded = time.Now().UTC()
	return r, nil, nil
}

// Each child retains the original events, links and quotes. Split only the
// verdicts, copying decisions back in proposal order after validation.
func timeReviewBatch(ctx context.Context, group *timeGroup) workflowBatch {
	var window func(int, int, string) workflowBatch
	window = func(lo, hi int, path string) workflowBatch {
		g := *group
		g.Findings = slices.Clone(group.Findings[lo:hi])
		b := workflowBatch{input: g, units: hi - lo, expected: 300 + (hi-lo)*200, adaptive: true, partID: path, apply: func(raw []byte) error {
			if err := g.review(raw); err != nil {
				return err
			}
			copy(group.Findings[lo:hi], g.Findings)
			reportTask(ctx, func(p *TaskProgress) { p.Synthesis.Reviewed += hi - lo })
			return nil
		}}
		if hi-lo > 1 {
			b.split = func() (workflowBatch, workflowBatch) {
				mid := lo + (hi-lo)/2
				return window(lo, mid, path+"L"), window(mid, hi, path+"R")
			}
		}
		return b
	}
	return window(0, len(group.Findings), "")
}

// The evidence, model and acceptance rules have not changed. Apply the
// validator's constraints at request time so existing valid tickets still work.
func guideTimeReview(task Task, g timeGroup) Task {
	var restricted []string
	for _, f := range g.Findings {
		if f.Confidence != "high" {
			restricted = append(restricted, f.ID)
		}
	}
	if len(restricted) == 0 {
		return task
	}
	task.Prompt = "Use each finding's ORIGINAL confidence, never your own confidence. For these finding IDs the only permitted decisions are ambiguous (plausible but uncertain) or reject (unsupported): " + strings.Join(restricted, ", ") + ". Never accept them. Copy finding IDs exactly.\n" + task.Prompt
	if len(restricted) == len(g.Findings) {
		return restrictTimeDecisions(task)
	}
	return task
}

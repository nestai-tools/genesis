package instance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	schemas "github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
)

// GenerationPlan travels with the caller. A preview never changes a revision,
// even while a second agent reviews the draft. The token binds both passes.
type GenerationPlan struct {
	Revision int         `json:"revision"`
	Intent   string      `json:"intent"`
	Path     string      `json:"path,omitempty"`
	Targets  []string    `json:"targets,omitempty"`
	Budget   int         `json:"budget"`
	Exclude  []string    `json:"exclude,omitempty"`
	Draft    wire.Record `json:"draft"`
	Findings []Finding   `json:"findings,omitempty"`
	Token    string      `json:"token,omitempty"`
}

type graphDraft struct {
	Nodes       []Node       `json:"nodes"`
	Edges       []Edge       `json:"edges"`
	Annotations []Annotation `json:"annotations"`
}

// Only propose additions grounded in the selected neighborhood. A model
// cannot supply provenance or modify, replace or remove existing elements.
func stageAdditions(base, extra Graph, p *GraphContext, q Request, raw []byte) (Graph, []GraphChange, []string, error) {
	var d graphDraft
	if err := decode(raw, &d); err != nil {
		return extra, nil, nil, err
	}
	if n := len(d.Nodes) + len(d.Edges) + len(d.Annotations); n == 0 || n > 512 {
		return extra, nil, nil, errors.New("expected 1..512 additions")
	}
	var changes []GraphChange
	var ids []string
	visible := map[string]bool{}
	for _, src := range p.Sources {
		if src.Kind == "node" {
			visible[src.ID] = true
		}
	}
	// Reachability starts at selected nodes (or any existing visible node).
	anchors := slices.Clone(q.Targets)
	if len(anchors) == 0 {
		anchors = sortedKeys(visible)
	}
	adj := map[string][]string{}
	seen := map[string]bool{}
	key := func(parts ...string) string {
		return strings.ToLower(strings.Join(strings.Fields(strings.Join(parts, "\x00")), " "))
	}
	for _, g := range []Graph{base, extra} {
		for _, n := range g.Nodes {
			seen[key("node", n.Type, n.Label)] = true
		}
		for _, r := range g.Edges {
			seen[key("edge", r.From, r.Predicate, r.To)] = true
		}
		for _, a := range g.Annotations {
			seen[key("note", a.Target, a.Key, a.Value)] = true
		}
	}
	add := func(op, id, k string, opts Options) error {
		if id == "" || seen[k] {
			return fmt.Errorf("duplicate proposal or missing id %q", id)
		}
		opts.Actor = "ai"
		c, _, err := extra.edit(base, op, Request{Revision: q.Revision, Options: opts})
		if err != nil {
			return err
		}
		changes = append(changes, c)
		ids = append(ids, id)
		seen[k] = true
		return nil
	}
	for _, n := range d.Nodes {
		if err := add("graph.add-node", n.ID, key("node", n.Type, n.Label), Options{Node: &n}); err != nil {
			return extra, nil, nil, err
		}
		visible[n.ID] = true
	}
	for _, r := range d.Edges {
		if !visible[r.From] || !visible[r.To] || r.From == r.To {
			return extra, nil, nil, fmt.Errorf("unknown or identical endpoints for %q", r.ID)
		}
		if err := add("graph.add-edge", r.ID, key("edge", r.From, r.Predicate, r.To), Options{Edge: &r}); err != nil {
			return extra, nil, nil, err
		}
		adj[r.From] = append(adj[r.From], r.To)
		adj[r.To] = append(adj[r.To], r.From)
	}
	connected := map[string]bool{}
	for _, id := range append(slices.Clone(anchors), walk(adj, anchors)...) {
		connected[id] = true
	}
	for _, n := range d.Nodes {
		if !connected[n.ID] {
			return extra, nil, nil, fmt.Errorf("unconnected addition %q", n.ID)
		}
	}
	for _, r := range d.Edges {
		if !connected[r.From] {
			return extra, nil, nil, fmt.Errorf("unconnected edge %q", r.ID)
		}
	}
	for _, a := range d.Annotations {
		if !visible[a.Target] || !connected[a.Target] {
			return extra, nil, nil, fmt.Errorf("invalid annotation target %q", a.Target)
		}
		if err := add("graph.annotate", a.ID, key("note", a.Target, a.Key, a.Value), Options{Annotation: &a}); err != nil {
			return extra, nil, nil, err
		}
	}
	for _, id := range q.Targets {
		if len(adj[id]) == 0 && !slices.ContainsFunc(d.Annotations, func(a Annotation) bool { return a.Target == id }) {
			return extra, nil, nil, fmt.Errorf("proposal skipped target %q", id)
		}
	}
	return extra, changes, ids, nil
}

func reviewComplete(ids []string, findings []Finding) (bool, error) {
	expected := map[string]bool{}
	for _, id := range ids {
		expected[id] = false
	}
	ok := true
	for _, f := range findings {
		if len(f.Paths) == 0 || !validText(f.Reason, 8192) {
			return false, errors.New("review needs paths and a reason")
		}
		for _, id := range f.Paths {
			if _, exists := expected[id]; !exists {
				return false, fmt.Errorf("unknown review path %q", id)
			}
			expected[id] = true
		}
		if f.Status != "consistent" {
			ok = false
		}
	}
	for _, id := range ids {
		if !expected[id] {
			return false, fmt.Errorf("missing review for %q", id)
		}
	}
	return ok, nil
}

func (e Engine) propose(ctx context.Context, s *State, q Request, out Result) (Result, error) {
	if q.Apply && (q.GenerationPlan == nil || q.Revision != s.Revision || q.Ticket != "" || e.Generate != nil) {
		return out, errors.New("applying requires a reviewed plan and its revision without AI")
	}
	if q.TargetType != "" && (q.GenerationPlan != nil || len(q.Targets) > 0 || q.Path != "") || q.TargetType == "" && (q.Offset != 0 || q.Limit != 0) {
		return out, errors.New("use --target-type with optional offset and limit for a new graph draft")
	}
	var plan GenerationPlan
	if q.GenerationPlan != nil {
		plan = *q.GenerationPlan
		if plan.Revision != s.Revision {
			return out, ErrConflict
		}
		if q.Intent != "" && q.Intent != plan.Intent ||
			q.Path != "" && q.Path != plan.Path ||
			len(q.Targets) > 0 && !slices.Equal(q.Targets, plan.Targets) ||
			q.Budget != 0 && q.Budget != plan.Budget ||
			len(q.Exclude) > 0 && !slices.Equal(q.Exclude, plan.Exclude) {
			return out, errors.New("scope differs from draft")
		}
		q.Intent, q.Path, q.Targets, q.Budget, q.Exclude = plan.Intent, plan.Path, plan.Targets, plan.Budget, plan.Exclude
	} else {
		if q.Budget == 0 {
			q.Budget = 24000
			if q.Path == "" && len(q.Targets) == 0 && q.Limit == 0 {
				q.Budget = 60000
			}
		}
		plan = GenerationPlan{Revision: s.Revision, Intent: q.Intent, Path: q.Path, Targets: q.Targets, Budget: q.Budget, Exclude: q.Exclude}
	}
	if !validText(q.Intent, 1024) || q.Budget <= 0 || q.Budget > 1000000 || q.Path != "" && len(q.Targets) > 0 || q.Mode != "" || q.View != "" || q.IncludeHistory {
		return out, errors.New("supply intent and choose graph targets or a field path")
	}
	if err := s.checkExclusions(q.Exclude); err != nil {
		return out, err
	}
	q.Revision = s.Revision
	var base, extra Graph
	var err error
	var packet *GraphContext
	input := map[string]any{"intent": q.Intent}
	stage := "generate"
	instruction := "Propose private, fictional graph additions consistent with the intent and supplied projection. Include a new relationship or annotation for every listed target. Use new unique portable IDs (letters, digits, dot, underscore or hyphen, start with a letter or digit). Connect each new node with an edge to the chosen neighborhood. Preserve all facts. No duplicates or replacements. Use annotations for extra descriptions. Return nodes, edges and annotations arrays."
	if q.Path == "" {
		base, extra, err = e.graphs(s)
		if err != nil {
			return out, err
		}
		if q.TargetType != "" {
			var matching []string
			for _, n := range base.Nodes {
				if n.Type == q.TargetType {
					matching = append(matching, n.ID)
				}
			}
			out.Total = len(matching)
			if q.Offset >= len(matching) {
				return out, errors.New("no base nodes match the requested type and offset")
			}
			q.Targets = matching[q.Offset:]
			if q.Limit > 0 && len(q.Targets) > q.Limit {
				q.Targets = q.Targets[:q.Limit]
			}
			plan.Targets = q.Targets
		}
		merged, _ := graphView(base, extra, "merged")
		packet, err = graphPacket(merged, q)
		if err != nil {
			return out, err
		}
		if len(packet.Sources) == 0 || packet.Omitted > 0 {
			return out, errors.New("need complete graph context: select --target nodes or increase --budget")
		}
		input["graph"], input["targets"] = packet, q.Targets
	} else {
		stage = "suggest"
		instruction = "Suggest a single answer for the requested form field consistent with its rules, supplied sources and other answers. Return value as a native scalar of the declared type. Use YYYY-MM-DD for dates. Do not invent personal or factual details."
		r, err := e.buildContext(ctx, s, q, out)
		if err != nil {
			return out, err
		}
		if len(r.Context.Omitted) > 0 {
			return out, errors.New("increase budget for complete field context")
		}
		input["field"], input["context"] = q.Path, r.Context.Items
	}
	if q.GenerationPlan == nil {
		waiting, err := e.exchange(ctx, s, q, &out, stage, instruction, input, &plan.Draft)
		if err != nil || waiting {
			return out, err
		}
		q.Ticket, q.Answer = "", nil
	}
	var value Scalar
	// Only a previously issued plan may use the legacy scalar envelope.
	legacy := false
	if q.GenerationPlan != nil && stage == "suggest" && len(plan.Draft) <= 8<<20 {
		var old struct {
			Value *string `json:"value_json"`
		}
		if decode(plan.Draft, &old) == nil && old.Value != nil {
			if err := json.Unmarshal([]byte(*old.Value), &value); err != nil {
				return out, err
			}
			legacy = true
		}
	}
	if len(plan.Draft) > 8<<20 || !legacy && schemas.Validate("instance-"+stage+".response", plan.Draft) != nil {
		return out, errors.New("invalid draft")
	}
	var changes []GraphChange
	var ids []string
	if q.Path == "" {
		extra, changes, ids, err = stageAdditions(base, extra, packet, q, plan.Draft)
		if err != nil {
			return out, err
		}
	} else {
		if !legacy {
			var proposal struct {
				Value Scalar `json:"value"`
			}
			if err = decode(plan.Draft, &proposal); err != nil {
				return out, err
			}
			value = proposal.Value
		}
		field, err := s.Definition.field(q.Path)
		if err != nil {
			return out, err
		}
		value, err = field.checkValue(value)
		if err != nil {
			return out, err
		}
		// Check completed cross-field rules before the review call and again
		// on apply. Partial forms may still have unanswered required fields.
		candidate := *s
		candidate.Values = maps.Clone(s.Values)
		candidate.Values[q.Path] = Value{Data: value, Revision: s.Revision + 1}
		if err := candidate.checkGraphSize(); err != nil {
			return out, err
		}
		for _, finding := range candidate.validate(q.Path) {
			if finding.Status == "conflict" {
				return out, errors.New("proposed answer conflicts with a local form rule")
			}
		}
		ids = []string{q.Path}
	}
	input["proposal"], input["review_paths"] = plan.Draft, ids
	out.GenerationPlan = &plan
	if !q.Apply {
		plan.Token, plan.Findings = "", nil
		var review struct {
			Findings []Finding `json:"findings"`
		}
		waiting, err := e.exchange(ctx, s, q, &out, "validate", "Independently check the proposal against the intent, all supplied evidence and existing additions. Reject contradictions, duplicate inventions, missing requirements and unsupported factual claims. Fictional additions are permitted when compatible with the source. Review each review_paths ID, including edges, in findings.paths. Use consistent only for compatible items. Explain each verdict.", input, &review)
		if err != nil || waiting {
			return out, err
		}
		plan.Findings = review.Findings
	}
	ok, err := reviewComplete(ids, plan.Findings)
	if err != nil {
		return out, err
	}
	if !ok {
		if q.Apply {
			return out, errors.New("review issues block this proposal")
		}
		out.Status = "issues"
		return out, nil
	}
	token := plan.Token
	plan.Token = ""
	plan.Token = hash([]any{s.Info, input, plan})
	if !q.Apply {
		out.Status = "planned"
		return out, e.current(ctx, s)
	}
	if token != plan.Token {
		return out, fmt.Errorf("%w: review this draft again", ErrConflict)
	}
	out.Status = "applied"
	if q.Path != "" {
		q.Values = map[string]Scalar{q.Path: value}
		q.Actor = "ai"
		return e.update(ctx, s, q, out, plan.Findings)
	}
	s.Extension = &extra
	return e.commit(ctx, s, Event{Kind: "graph.generated", Actor: q.Actor, Generation: s.Generation, Additions: changes, GenerationReview: plan.Findings}, out)
}

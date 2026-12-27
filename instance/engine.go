package instance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
)

// Keep published graph names and existing instance pins addressable.
func legacyHash(v any) string { b, _ := json.Marshal(v); return projection.Hash(b) }
func hash(v any) string       { key, _ := wire.Digest(v); return key }
func (s *State) validDefinition() bool {
	return s.DefinitionSHA != "" && (hash(s.Definition) == s.DefinitionSHA || legacyHash(s.Definition) == s.DefinitionSHA)
}

func (s *State) matches(owner, id string) bool {
	return s.Workspace == owner && s.ID == id && s.Generation == s.Release.Generation && s.Projection == s.Release.Target && s.validDefinition()
}

func (s *State) checkExclusions(exclude []string) error {
	for _, ex := range exclude {
		if _, ok := s.Definition.Fields[ex]; !ok {
			if _, err := s.Definition.field(ex); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e Engine) Run(ctx context.Context, action string, q Request) (Result, error) {
	var out Result
	if err := ctx.Err(); err != nil {
		return out, err
	}
	owner, err := workspace.ProjectID(e.Root)
	if err != nil {
		return out, err
	}
	if owner == "" {
		return out, errors.New("run genesis init to assign a workspace UUID")
	}
	if e.Store == nil {
		e.Store = Local{Root: e.Root}
	}
	if q.Offset < 0 || q.Limit < 0 || q.Limit > 1000 || q.Budget < 0 || q.Budget > 1000000 || len(q.Intent) > 1024 || len(q.Actor) > 128 || len(q.Note) > 8192 {
		return out, errors.New("invalid instance limits")
	}
	if action == "list" {
		ids, err := e.Store.List(ctx)
		return Result{Status: "complete", Instances: ids, Total: len(ids)}, err
	}
	if (q.Ticket == "") != (len(q.Answer) == 0) || q.Ticket != "" && e.Generate != nil {
		return out, errors.New("choose provider or supply a ticket and answer together")
	}
	if action == "impact" && q.Path != "" && (q.Name != "" || q.Semantic || q.Ticket != "" || e.Generate != nil) {
		return out, errors.New("use impact --path alone for field dependencies")
	}
	if action == "impact" && q.Path == "" {
		return e.publicationImpact(ctx, owner, q)
	}
	if !validInstanceID(q.ID) {
		return out, errors.New("use a portable, non-reserved lowercase instance id with letters, digits, _ or -")
	}
	if q.Actor == "" {
		q.Actor = "user"
	}
	if action == "create" {
		p, err := e.openRelease(owner, q.Name)
		if err != nil {
			return out, err
		}
		d, err := definition(p, q.Definition)
		if err != nil {
			return out, err
		}
		s := &State{Info: Info{ID: q.ID, Workspace: owner}, Values: map[string]Value{}, Derived: map[string]Extraction{}, Pending: map[string]int{}, Reviews: map[string]Review{}}
		s.pin(p, d)
		return e.commit(ctx, s, Event{Kind: "instance.created", Actor: q.Actor, Generation: s.Generation, DefinitionSHA: s.DefinitionSHA}, out)
	}
	s, err := e.Store.Load(ctx, q.ID)
	if err != nil {
		return out, err
	}
	if !s.matches(owner, q.ID) {
		return out, errors.New("invalid instance or workspace mismatch")
	}
	if q.Revision != 0 && q.Revision != s.Revision {
		return out, fmt.Errorf("%w: current revision %d", ErrConflict, s.Revision)
	}
	if q.Path != "" {
		if _, err := s.Definition.field(q.Path); err != nil {
			return out, err
		}
	}
	if err := s.checkExclusions(q.Exclude); err != nil {
		return out, err
	}
	out = Result{Info: s.Info, Status: "complete"}
	if strings.HasPrefix(action, "graph.") {
		return e.runGraph(ctx, s, action, q, out)
	}
	switch action {
	case "generate":
		return e.propose(ctx, s, q, out)
	case "ask", "graph-context":
		return e.askGraph(ctx, s, q, out, action == "graph-context")
	case "read":
		if q.Path != "" {
			out.Values = map[string]Value{}
			if v, ok := s.Values[q.Path]; ok {
				out.Values[q.Path] = v
			}
			if v, ok := s.Derived[q.Path]; ok {
				out.Derived = map[string]Extraction{q.Path: v}
			}
			if v, ok := s.Reviews[q.Path]; ok {
				out.Reviews = map[string]Review{q.Path: v}
			}
		} else {
			out.Values = s.Values
			out.Definition = &s.Definition
			out.Reviews = s.Reviews
			out.Derived = s.Derived
			out.Pending = s.Pending
		}
		return out, nil
	case "history":
		if q.Limit == 0 {
			q.Limit = 100
		}
		out.Total = len(s.History)
		start := min(q.Offset, out.Total)
		out.Events = s.History[start:min(start+q.Limit, out.Total)]
		return out, nil
	case "impact":
		if q.Path == "" {
			return out, errors.New("path required")
		}
		out.Impact = walk(s.graph(q.Path).downstream, []string{q.Path})
		return out, nil
	case "context":
		return e.buildContext(ctx, s, q, out)
	case "validate":
		out.Findings = s.validate(q.Path)
		if !q.Semantic && e.Generate == nil && q.Ticket == "" {
			if len(out.Findings) > 0 {
				out.Status = "issues"
			} else {
				out.Status = "consistent"
			}
			return out, nil
		}
		return e.assess(ctx, s, q, out)
	case "extract":
		return e.extract(ctx, s, q, out)
	case "migrate":
		return e.migrate(ctx, s, q, out)
	case "record", "update":
		if q.Revision <= 0 {
			return out, errors.New("supply the current revision before writing")
		}
	default:
		return out, fmt.Errorf("unknown instance action %q", action)
	}
	if action == "record" {
		if !identifier.MatchString(q.Event) {
			return out, errors.New("invalid interaction event")
		}
		for key, r := range s.Reviews {
			if r.IncludeHistory {
				r.Status = "stale"
				s.Reviews[key] = r
			}
		}
		return e.commit(ctx, s, Event{Kind: "interaction." + q.Event, Actor: q.Actor, Note: q.Note}, out)
	}
	return e.update(ctx, s, q, out, nil)
}

func (e Engine) update(ctx context.Context, s *State, q Request, out Result, review []Finding) (Result, error) {
	if len(q.Values) == 0 && !q.Complete {
		return out, errors.New("supply values or complete the section")
	}
	ev := Event{Kind: "state.changed", GenerationReview: review, Actor: q.Actor, Changes: map[string]Scalar{}, Superseded: map[string]Extraction{}}
	for path, data := range q.Values {
		f, err := s.Definition.field(path)
		if err != nil {
			return out, err
		}
		old, exists := s.Values[path]
		if data.IsZero() {
			if !exists {
				continue
			}
			ev.Changes[path] = Scalar{}
		} else {
			v, err := f.checkValue(data)
			if err != nil {
				return out, fmt.Errorf("%s: %w", path, err)
			}
			if exists && equal(v, old.Data) {
				continue
			}
			ev.Changes[path] = v
		}
	}
	if len(ev.Changes) == 0 && !q.Complete {
		out.Status = "unchanged"
		return out, nil
	}
	// Compute the dependency closure before deleting any old edges or rows.
	changed := sortedKeys(ev.Changes)
	if err := s.checkGraphSize(changed...); err != nil {
		return out, err
	}
	ev.Impact = s.invalidate(changed)
	for path, data := range ev.Changes {
		if old, ok := s.Derived[path]; ok {
			ev.Superseded[path] = old
			delete(s.Derived, path)
		}
		delete(s.Pending, path)
		if data.IsZero() {
			delete(s.Values, path)
			continue
		}
		s.Values[path] = Value{Data: data, Revision: s.Revision + 1, SHA: hash(data)}
	}
	if q.Complete {
		ev.Kind = "state.completed"
	}
	if s.Definition.Extraction == "background" || q.Complete && s.Definition.Extraction == "on-complete" {
		s.enqueue()
	}
	out.Findings = s.validate("")
	return e.commit(ctx, s, ev, out)
}

func (s *State) enqueue() {
	for p, v := range s.Values {
		f, _ := s.Definition.field(p)
		if !f.Private && s.Derived[p].Revision != v.Revision && strings.TrimSpace(textOf(v)) != "" {
			s.Pending[p] = v.Revision
		}
	}
}

func (s *State) pin(p projection.Published, d Definition) {
	s.Release = p.Release
	s.ProjectCommit = p.ProjectCommit
	s.WorkspaceCommit = p.Commit
	s.Projection = p.Target
	s.Version = p.Steps[p.Target].Definition.Version
	s.Generation = p.Generation
	s.Definition = d
	s.DefinitionSHA = hash(d)
}

func (e Engine) commit(ctx context.Context, s *State, event Event, out Result) (Result, error) {
	previous := s.Revision
	s.Revision++
	event.Revision = s.Revision
	event.At = time.Now().UTC()
	s.History = append(s.History, event)
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := e.Store.CompareAndSwap(ctx, previous, s); err != nil {
		return Result{}, err
	}
	out.Info = s.Info
	out.Impact = event.Impact
	out.Pending = s.Pending
	if out.Status == "" {
		out.Status = "complete"
	}
	return out, nil
}

func (e Engine) migrate(ctx context.Context, s *State, q Request, out Result) (Result, error) {
	p, err := e.openRelease(s.Workspace, s.Projection)
	if err != nil {
		return out, err
	}
	return e.migrateTo(ctx, s, q, out, p)
}

func (e Engine) migrateTo(ctx context.Context, s *State, q Request, out Result, p projection.Published) (Result, error) {
	// Keep a graph-only schema even if the new publication has no nodes.
	// Missing targets must still appear in the migration plan.
	if s.Definition.GraphOnly && q.Definition == nil && !hasDefinition(p) {
		q.Definition = &s.Definition
	}
	d, err := definition(p, q.Definition)
	if err != nil {
		return out, err
	}
	old := s.Definition
	previous := s.Info
	s.pin(p, d)
	m := &Migration{To: s.Info, Token: hash([]any{previous, s.Info})}
	m.To.Revision++
	for k, f := range d.Fields {
		if before, ok := old.Fields[k]; !ok {
			m.Added = append(m.Added, k)
		} else if hash(before) != hash(f) {
			m.Changed = append(m.Changed, k)
		}
	}
	for k := range old.Fields {
		if _, ok := d.Fields[k]; !ok {
			m.Removed = append(m.Removed, k)
		}
	}
	for path, v := range s.Values {
		f, err := d.field(path)
		prior, _ := old.field(path)
		if err == nil {
			_, err = f.checkValue(v.Data)
		}
		if err != nil || prior.Group != f.Group || prior.Type != f.Type {
			m.Blocked = append(m.Blocked, path)
		}
	}
	if s.Extension != nil || d.GraphOnly {
		base, err := PublishedGraph(p)
		if err != nil {
			return out, err
		}
		if s.Extension != nil {
			for _, id := range s.Extension.conflicts(base) {
				m.Blocked = append(m.Blocked, "graph/"+id)
			}
		}
	}
	for _, list := range [][]string{m.Added, m.Removed, m.Changed, m.Blocked} {
		slices.Sort(list)
	}
	out.Migration = m
	out.Status = "planned"
	if previous.Generation == s.Generation && previous.DefinitionSHA == s.DefinitionSHA {
		out.Status = "unchanged"
		m.To = previous
		return out, nil
	}
	if len(m.Blocked) > 0 {
		out.Status = "blocked"
		if q.Apply {
			return out, errors.New("migration would invalidate saved answers or graph references")
		}
		return out, nil
	}
	if err := s.checkGraphSize(); err != nil {
		return out, err
	}
	out.Findings = s.validate("")
	if !q.Apply {
		return out, nil
	}
	if q.Revision != previous.Revision || m.Token != q.Migration {
		return out, fmt.Errorf("%w: review the latest migration plan", ErrConflict)
	}
	ev := Event{Kind: "instance.migrated", Actor: q.Actor, Generation: s.Generation, DefinitionSHA: s.DefinitionSHA, Superseded: s.Derived}
	s.Derived = map[string]Extraction{}
	s.Pending = map[string]int{}
	if s.Definition.Extraction == "background" {
		s.enqueue()
	}
	for k, v := range s.Reviews {
		v.Status = "stale"
		s.Reviews[k] = v
	}
	out.Status = "migrated"
	return e.commit(ctx, s, ev, out)
}

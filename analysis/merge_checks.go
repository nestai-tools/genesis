package analysis

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Only the scheduler reads and writes this graph. Workers receive a frozen
// list of eligible targets. The final array keeps the original review order.
type mergeGraph struct {
	choices   []Decision
	order     map[string]int
	neighbors map[string][]string
	matches   map[string][]Match
	pending   []int
	next      [][]int
	ready     []int
	resolved  int
}

func newMergeGraph(keys []string, matches map[string][]Match, choices []Decision, relations []relation) *mergeGraph {
	g := &mergeGraph{
		choices: make([]Decision, len(keys)), order: map[string]int{},
		neighbors: map[string][]string{}, matches: matches,
		pending: make([]int, len(keys)), next: make([][]int, len(keys)),
	}
	for i, id := range keys {
		g.order[id] = i
	}
	for _, c := range choices {
		g.choices[g.order[c.Incoming]] = c
	}
	for _, rel := range relations {
		if rel.Subject != rel.Target {
			g.neighbors[rel.Subject] = append(g.neighbors[rel.Subject], rel.Target)
			g.neighbors[rel.Target] = append(g.neighbors[rel.Target], rel.Subject)
		}
	}
	// The old serial pass could see only earlier decisions. Wait for every
	// alternative (even one not selected initially) and earlier relation
	// endpoint whose final target could affect eligibility. Edges always go
	// forward, even if the source relations contain cycles.
	for i, id := range keys {
		if g.choices[i].Target != id {
			seen := map[int]bool{}
			depend := func(other string) {
				j, ok := g.order[other]
				if ok && j < i && !seen[j] {
					seen[j] = true
					g.pending[i]++
					g.next[j] = append(g.next[j], i)
				}
			}
			for _, m := range matches[id] {
				depend(m.Candidate)
			}
			for _, other := range g.neighbors[id] {
				depend(other)
			}
		}
		if g.pending[i] == 0 {
			g.ready = append(g.ready, i)
		}
	}
	return g
}

func (g *mergeGraph) settle(i int, c Decision) {
	g.choices[i] = c
	g.resolved++
	for _, j := range g.next[i] {
		g.pending[j]--
		if g.pending[j] == 0 {
			g.ready = append(g.ready, j)
		}
	}
}

type mergeCheck struct {
	index       int
	original    Decision
	priorTarget string
	allowed     []string
}

// Settle everything already consistent without a provider call. New checks
// depend only on previous decisions, never on wall time or completion order.
func (g *mergeGraph) advance(r Review) []mergeCheck {
	var checks []mergeCheck
	for len(g.ready) > 0 {
		i := g.ready[0]
		g.ready = g.ready[1:]
		c := g.choices[i]
		id := c.Incoming
		prior := func(other string) string {
			if j, ok := g.order[other]; ok && j < i {
				return g.choices[j].Target
			}
			return other
		}
		eligible := func(to string) bool {
			if to == id {
				return true
			}
			if prior(to) != to || !strings.EqualFold(r.Profiles[id].Artifact.Type, r.Profiles[to].Artifact.Type) {
				return false
			}
			for _, other := range g.neighbors[id] {
				if other == to || prior(other) == to {
					return false
				}
			}
			return true
		}
		if eligible(c.Target) {
			g.settle(i, c)
			continue
		}
		check := mergeCheck{index: i, original: c, priorTarget: prior(c.Target), allowed: []string{id}}
		for _, m := range g.matches[id] {
			if eligible(m.Candidate) {
				check.allowed = append(check.allowed, m.Candidate)
			}
		}
		checks = append(checks, check)
	}
	return checks
}

// Keep the original payload, target order and ticket so interrupted serial
// reviews can resume from their already validated answers.
func (r Review) recheck(ctx context.Context, runner batchRunner, settings Settings, matches []Match, check mergeCheck, slot int) (Decision, error) {
	id := check.original.Incoming
	part := DecisionLog{Change: r.Change, Matches: matches, Profiles: map[string]*identityProfile{id: r.Profiles[id]}}
	for _, m := range matches {
		part.Profiles[m.Candidate] = r.Profiles[m.Candidate]
	}
	task, err := part.task(settings, r.Task.Ticket)
	if err != nil {
		return Decision{}, err
	}
	task.Prompt = "Re-evaluate this identity. A prior target would create a chained merge or collapse a relation. The only eligible targets are " + strings.Join(check.allowed, ", ") + ".\n" + task.Prompt
	task.Ticket = digest([]byte(task.Ticket + task.Prompt))
	var choice Decision
	err = runBatches(ctx, 1, 1, slot, func(ctx context.Context, _ int) (bool, error) {
		return runner.run(ctx, *task, false, func(raw []byte) error {
			updated, err := part.validateChoices(raw)
			if err != nil {
				return err
			}
			if len(updated) != 1 || !slices.Contains(check.allowed, updated[0].Target) {
				return fmt.Errorf("choose one eligible target for %s", id)
			}
			choice = updated[0]
			return nil
		})
	})
	return choice, err
}

func (r Review) checkMerges(ctx context.Context, runner batchRunner, opt ReviewOptions, keys []string, grouped map[string][]Match, choices []Decision) ([]Decision, error) {
	d, err := readChange(runner.dir, r.Change)
	if err != nil {
		return nil, err
	}
	g := newMergeGraph(keys, grouped, choices, d.Relations)
	return r.runMergeChecks(ctx, runner, opt, g)
}

func (r Review) runMergeChecks(ctx context.Context, runner batchRunner, opt ReviewOptions, g *mergeGraph) ([]Decision, error) {
	type result struct {
		check    mergeCheck
		decision Decision
		err      error
	}
	// Allow all outstanding workers to finish even after shrinking the limit
	// or cancelling the scheduler on an error.
	results := make(chan result, 32)
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()

	var queue []mergeCheck
	active, scheduled, failed := 0, 0, 0
	var blocked error
	var last *result
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		limit, changed := workerCapacity(ctx, max(1, opt.workers))
		newChecks := g.advance(r)
		queue = append(queue, newChecks...)
		if len(newChecks) > 0 || last != nil {
			reportTask(ctx, func(p *TaskProgress) {
				v := &p.Review
				v.Resolved = g.resolved
				v.RecheckWorkers = limit
				v.Waiting = len(g.choices) - g.resolved - active - len(queue) - failed
				v.Rechecks += len(newChecks)
				p.Total += len(newChecks)
				p.Cells += strings.Repeat("q", len(newChecks))
				if last != nil && last.err == nil {
					v.count(last.check.original, -1)
					v.count(last.decision, 1)
					switch last.decision.Target {
					case last.decision.Incoming:
						v.Separate++
					case last.check.priorTarget:
						v.Confirmed++
					default:
						v.Redirected++
					}
				}
			})
		}
		for active < limit && len(queue) > 0 {
			check := queue[0]
			queue = queue[1:]
			slot := (len(g.choices)+reviewBatchSize-1)/reviewBatchSize + scheduled
			scheduled++
			active++
			wg.Go(func() {
				c, err := r.recheck(ctx, runner, opt.Settings, g.matches[check.original.Incoming], check, slot)
				results <- result{check, c, err}
			})
		}
		if active == 0 {
			break
		}
		last = nil
		var done result
		select {
		case <-changed:
			continue
		case done = <-results:
		}
		active--
		last = &done
		if errors.Is(done.err, ErrBlocked) {
			// Leave dependents waiting, but drain unrelated branches.
			blocked = errors.Join(blocked, done.err)
			failed++
		} else if done.err != nil {
			return nil, done.err
		} else {
			g.settle(done.check.index, done.decision)
		}
	}
	if blocked != nil {
		return nil, blocked
	}
	if g.resolved != len(g.choices) {
		return nil, fmt.Errorf("incomplete merge checks: %d of %d resolved", g.resolved, len(g.choices))
	}
	return g.choices, nil
}

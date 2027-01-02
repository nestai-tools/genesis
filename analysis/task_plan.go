package analysis

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/generation"
)

// A run owns its history. Do not retain prompts, IDs or provider output.
// The task ticket still describes the user's configured policy and input;
// scheduling hints must not change it during a replay.
type planningKey struct{}
type taskPlanner struct {
	model    string
	learning extractionLearning
}

// WithTaskPlanning enables adaptive routing only for the selected API model.
// Nested adapters reuse the coordinator owned by their current run.
func WithTaskPlanning(ctx context.Context, model string) context.Context {
	if p, _ := ctx.Value(planningKey{}).(*taskPlanner); p != nil {
		return ctx
	}
	return context.WithValue(ctx, planningKey{}, &taskPlanner{model: model})
}

type workload struct {
	limitOnly                  bool
	stage, model, base, effort string
	units, expected            int
	managed                    bool
	planner                    *taskPlanner
}

// ForStage labels a provider request without changing its external schema.
func (t Task) ForStage(stage string) Task { t.work.stage = stage; return t }

// ForBatch marks a collection whose owner will partition it on truncation.
func (t Task) ForBatch(units, estimated int) Task {
	t.work.units, t.work.expected, t.work.managed = units, estimated, units > 1
	return t
}

func (t Task) estimate() int {
	if t.work.expected > 0 {
		return t.work.expected
	}
	// Conservative fallback for a single dependent decision. Stages with
	// independent records pass their cardinality and cost explicitly.
	n := len(t.Prompt)
	switch t.work.stage {
	case "ask-plan", "research-plan":
		return 1000 + n/32
	case "schema-discovery", "discovery", "discovery-pack", "temporal-discovery":
		return 900 + n/6
	case "structure", "analyze.structure", "structural", "schema-review", "temporal-review":
		return 800 + n/7
	case "projection-design", "projection-enhance", "schema-global-review", "synthesis":
		return 3800 + n/8
	default:
		return 1600 + n/9
	}
}

// Plan only after checking saved results. The specialized extractor owns its
// per-section effort, coverage sample, fallback ticket and answer reserve.
func (t Task) planned(ctx context.Context, split bool) (Task, bool) {
	p, _ := ctx.Value(planningKey{}).(*taskPlanner)
	w := &t.work
	if p == nil || w.stage == "" || w.planner != nil || t.AnswerTokens != 0 || t.LongExtraction ||
		w.model != "" && w.model != p.model || strings.HasPrefix(w.stage, "knowledge.") && w.stage != "knowledge.verify" ||
		w.stage == "analyze.knowledge" || w.stage == "knowledge" {
		return t, false
	}
	w.planner = p
	h := p.learning.history(w.stage)
	cost := t.estimate()
	level := 2
	switch w.stage {
	case "knowledge.verify":
		// Respect System One / verifier / escalation order and their policies.
		level = effortIndex(w.base)
		if level < 0 {
			level = 2
		}
	case "identity.merge", "schema-global-review", "synthesis", "projection-design", "projection-enhance":
		level = 3
	default:
		if cost >= 4200 || len(t.Images) > 0 || len(t.Pages) > 0 || conflictingRule.MatchString(t.Prompt) {
			level = 3
		} else if w.stage == "identity.review" && w.units == 1 && len(t.Prompt) < 5000 {
			level = 1
		}
	}
	if w.stage != "knowledge.verify" {
		level = min(4, level+h.boost)
	}
	w.effort = effortLevels[level]
	cost += h.reserve * 1200
	switch {
	case cost <= 1400:
		t.AnswerTokens = 1500
	case cost <= 3500:
		t.AnswerTokens = 4000
	case cost <= 7000:
		t.AnswerTokens = 8000
	default:
		t.AnswerTokens = 10000
	}
	return t, split && cost > 8000
}

func (t Task) rescue() Task {
	if t.work.planner != nil {
		t.AnswerTokens = 10000
		if t.work.stage != "knowledge.verify" {
			t.work.effort = "extreme"
		}
	}
	return t
}

func (t Task) observe(ctx context.Context, err error) {
	w := t.work
	if w.planner == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return
	}
	limited := generation.Limited(err)
	w.planner.learning.observe(w.stage, err != nil, limited, err == nil)
	reportTask(ctx, func(p *TaskProgress) {
		i := slices.IndexFunc(p.Profiles, func(x TaskProfile) bool { return x.Stage == w.stage && x.Effort == w.effort })
		if i < 0 {
			i = len(p.Profiles)
			p.Profiles = append(p.Profiles, TaskProfile{Stage: w.stage, Effort: w.effort})
		}
		stats := &p.Profiles[i]
		switch {
		case limited:
			stats.Limited++
		case err != nil:
			stats.Rejected++
		default:
			stats.Validated++
		}
	})
}

// TransportPlan covers standalone API calls too, without overriding an
// explicitly selected model, a manual reserve or a stage-specific fallback.
func (t Task) TransportPlan(ctx context.Context, model, base string) (Task, string, bool) {
	p, _ := ctx.Value(planningKey{}).(*taskPlanner)
	if p == nil || p.model != model || t.work.model != "" && t.work.model != model {
		if t.work.planner != nil {
			t.AnswerTokens = 0
		}
		return t, base, false
	}
	if t.work.planner == nil {
		t, _ = t.planned(ctx, false)
	}
	if t.work.planner == nil {
		return t, base, false
	}
	level := t.work.effort
	if t.work.stage == "knowledge.verify" {
		level = base
	}
	return t, level, !t.work.managed
}

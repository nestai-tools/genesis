package analysis

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

// StageProvider binds generation and cache metadata to the same selection.
type StageProvider struct {
	Settings Settings
	Generate Generate
}

type ProcessOptions struct {
	NoGraph      bool
	NextOnly     bool
	ReviewSeries bool
	ExpectedStep string
	Until        string
	Providers    map[string]StageProvider
	WorkflowOptions
	Reconcile         bool
	Parallel          bool
	BatchSections     int  // Provider extraction defaults to four sections per batch.
	BatchBytes        int  // Default target is 16,000 source bytes.
	AdaptiveBatching  bool // Additional batching for revision comparisons.
	collectSchema     bool
	knowledgeSimple   *StageProvider
	knowledgeFallback *StageProvider
	knowledgePrior    *Settings
	batchPlan         *documentBatchPlan
}
type CompletedStep struct {
	Step
	Index    string `json:"index,omitempty"`
	Findings int    `json:"findings,omitempty"`
}
type ProcessResult struct {
	Graph     *IndexResult    `json:"graph,omitempty"`
	Status    string          `json:"status"`
	Completed []CompletedStep `json:"completed"`
	Next      *Step           `json:"next,omitempty"`
	Task      *Task           `json:"task,omitempty"`
	State     WorkspaceStatus `json:"state"`
}

func (p WorkPlan) sourceKey() string {
	var s strings.Builder
	for _, d := range p.Documents {
		fmt.Fprintf(&s, "%s/%d/%s\n", d.ID, d.Revision, d.SHA)
	}
	return digest([]byte(s.String()))
}
func (p WorkPlan) scope(parallel bool) string {
	// Keep the reserved zero so existing agent tickets retain their scope.
	scope := []any{p.Workspace, p.Documents, 0, p.Steps[0], parallel}
	if p.Until != "" {
		scope = append(scope, p.Until)
	}
	data, _ := wire.Marshal(scope)
	return digest(data)
}

// Process advances from published state, so recovery needs no mutable queue.
// Replan after every publication phase. Identity decisions must be serialized.
func Process(ctx context.Context, root string, opt ProcessOptions, generate Generate) (ProcessResult, error) {
	result := ProcessResult{Completed: []CompletedStep{}}
	if err := validateBoundary(opt.Until); err != nil {
		return result, err
	}
	if opt.NextOnly && (generate == nil || opt.Until != "") || (opt.ExpectedStep != "" || opt.ReviewSeries) && !opt.NextOnly {
		return result, errors.New("next step requires a provider and cannot be combined with until")
	}
	if err := opt.defaults(root, generate); err != nil {
		return result, err
	}
	if opt.Parallel && generate != nil {
		return result, errors.New("parallel assignments require an agent, use workers for provider calls")
	}
	if (generate == nil && opt.batching()) || opt.BatchSections < 0 || opt.BatchSections > 16 || opt.BatchBytes < 0 || opt.BatchBytes > 64000 {
		return result, errors.New("batching requires a provider, batch sections 1..16 and batch bytes 1..64000")
	}
	baseGenerate := generate
	var slots callPool
	if generate != nil {
		slots = newCallPool(opt.Workers)
		generate = slots.wrap(generate)
	}
	if generate != nil {
		guard, err := workspace.ProjectionGuard(false)
		if err != nil {
			return result, err
		}
		defer guard.Close()
	}
	var tracker *progressTracker
	if generate == nil {
		tracker = startProgress(ctx, root, false)
	} else {
		mode := "continuous"
		if opt.NextOnly {
			mode = "step"
		} else if opt.Until != "" {
			mode = "until"
		}
		var err error
		tracker, err = beginProgress(ctx, root, mode)
		if err != nil {
			return result, err
		}
	}
	if tracker != nil && generate != nil {
		tracker.snapshot.Workers = opt.Workers
	}
	phase := "failed"
	defer func() { tracker.close(phase) }()
	if o, _ := ctx.Value(ocrContextKey{}).(ocrOptions); o.config.Enabled {
		if generate == nil || opt.NextOnly {
			return result, errors.New("OCR requires a provider run without --next")
		}
		if err := runOCR(ctx, root, "", 0, tracker); err != nil {
			return result, err
		}
		ctx = context.WithValue(ctx, ocrContextKey{}, ocrOptions{})
	}
	var sources string
	var previous Step
	var reviews []Step
	for {
		if tracker != nil && previous.Action != "" && (!opt.NextOnly || opt.ReviewSeries) {
			if err := checkpoint(tracker.task(ctx, 0)); err != nil {
				return result, err
			}
		}
		plan := PlanOptions{finalGraph: !opt.NoGraph && !opt.ReviewSeries, Until: opt.Until, Reconcile: opt.Reconcile}
		p, err := planWorkspace(ctx, root, plan)
		if err != nil {
			return result, err
		}
		if sources == "" {
			sources = p.sourceKey()
		} else if p.sourceKey() != sources {
			return result, errors.New("workspace sources changed, run process again")
		}
		result.State = p.WorkspaceStatus
		if len(result.Completed) == 0 {
			if err := verifyNext(result.State, opt.ExpectedStep); err != nil {
				return result, err
			}
			if opt.ReviewSeries {
				if p.ReviewCount == 0 {
					return result, errors.New("review series requires knowledge.review as the next step")
				}
				// Pin the ordered proposals from the selected plan. Replan after
				// each acceptance so the next document uses fresh identities.
				reviews = p.Steps[:p.ReviewCount]
				tracker.snapshot.ReviewTotal = len(reviews)
			}
		} else if opt.NextOnly && !collectStructureScans(previous, p.Next) && !(opt.ReviewSeries && continueReviews(p.Next, reviews)) {
			if err := result.finishGraph(ctx, root, p, opt, tracker); err != nil {
				return result, err
			}
			phase, result.Status, result.Next = "complete", "complete", p.Next
			return result, nil
		}
		if len(p.Steps) == 0 {
			if opt.Ticket != "" {
				return result, errors.New("stale ticket, no steps pending")
			}
			result.Status = "complete"
			if p.Skipped > 0 {
				result.Status = "partial"
			}
			if err := result.finishGraph(ctx, root, p, opt, tracker); err != nil {
				return result, err
			}
			phase = result.Status
			return result, nil
		}
		for _, d := range p.Documents {
			if opt.Until == "" && len(d.Changes) > 1 {
				return result, fmt.Errorf("multiple pending proposals for %s r%d, review them individually before processing", d.ID, d.Revision)
			}
		}
		first := p.Steps[0]
		if first == previous {
			return result, fmt.Errorf("no progress at %s %s, inspect genesis plan", first.Action, first.ID)
		}
		previous = first
		scope := p.scope(opt.Parallel)
		if opt.Ticket != "" {
			prefix, ticket, ok := strings.Cut(opt.Ticket, ".")
			if !ok || prefix != scope || !changeID.MatchString(ticket) {
				return result, errors.New("stale process ticket, prepare again")
			}
			opt.Ticket = ticket
		}
		count := 1
		if generate != nil && (first.Action == "analyze.structure" || first.Action == "analyze.knowledge") {
			for count < len(p.Steps) && p.Steps[count].Action == first.Action {
				count++
			}
		}
		done := make([]CompletedStep, count)
		stageOpt, stageGenerate := opt, generate
		if choice, ok := opt.Providers[first.Action]; ok && generate != nil && !first.Local {
			if choice.Generate == nil {
				return result, fmt.Errorf("missing provider for %s", first.Action)
			}
			stageOpt.Settings = choice.Settings
			if err := stageOpt.defaults(root, choice.Generate); err != nil {
				return result, err
			}
			stageGenerate = slots.wrap(choice.Generate)
		}
		if first.Action == "analyze.structure" && opt.Until != "structure" {
			// Only share a source read when the user chose the same model for both stages.
			scan := opt.Settings
			if choice, ok := opt.Providers["schema.discover"]; ok && generate != nil {
				scan = choice.Settings
			}
			stageOpt.collectSchema = scan == stageOpt.Settings
		}
		// Apply the defaults only to provider extraction. Keep the agent
		// protocol and independent audit, review and delta settings intact.
		if first.Action == "analyze.knowledge" && generate != nil {
			if stageOpt.BatchSections == 0 {
				stageOpt.BatchSections = 4
			}
			if stageOpt.BatchBytes == 0 {
				stageOpt.BatchBytes = 16000
			}
			if old, ok := opt.Providers["analyze.knowledge.reuse"]; ok {
				if old.Generate != nil || blank(old.Settings.Model) || old.Settings == stageOpt.Settings ||
					old.Settings.Provider != stageOpt.Provider || old.Settings.Language != stageOpt.Language {
					return result, errors.New("knowledge reuse requires a different read-only profile with the same provider and language")
				}
				stageOpt.knowledgePrior = &old.Settings
			}
			if simple, ok := opt.Providers["analyze.knowledge.simple"]; ok && simple.Settings.Model != stageOpt.Model {
				if simple.Generate == nil || blank(simple.Settings.Model) || simple.Settings.Provider != stageOpt.Provider || simple.Settings.Language != stageOpt.Language {
					return result, errors.New("simple knowledge extraction requires a model with the same provider and language")
				}
				simple.Generate = slots.wrap(simple.Generate)
				stageOpt.knowledgeSimple = &simple
			}
			if fb, ok := opt.Providers["analyze.knowledge.fallback"]; ok && fb.Settings.Model != stageOpt.Model {
				if fb.Generate == nil || blank(fb.Settings.Model) || fb.Settings.Provider != stageOpt.Provider || fb.Settings.Language != stageOpt.Language {
					return result, errors.New("knowledge fallback requires a model with the same provider and language")
				}
				fb.Generate = slots.wrap(fb.Generate)
				stageOpt.knowledgeFallback = &fb
			}
		}
		// Discovery owns a single slot pool shared by both model profiles.
		if first.Action == "knowledge.discover" && generate != nil {
			stageGenerate = baseGenerate
			if choice, ok := opt.Providers[first.Action]; ok {
				stageGenerate = choice.Generate
			}
		}
		if tracker != nil && stageGenerate != nil {
			tracker.nextModel = nil
			if !first.Local && !strings.HasPrefix(first.Action, "project.") {
				if first.Action == "analyze.structure" && stageOpt.Until == "structure" && doclingPython() != "" {
					tracker.model(Settings{Provider: "local", Model: "docling-hybrid"})
				} else {
					tracker.model(stageOpt.Settings)
				}
			}
		}
		tracker.stageWithPlan(p.Steps[:count], &p.WorkspaceStatus)
		var pending *Task
		stageCtx := ctx
		var plans []*documentBatchPlan
		if count > 1 {
			plans, err = tracker.planDocuments(stageCtx, root, p.Steps[:count], stageOpt)
			if err != nil {
				return result, err
			}
		}
		err = workers(tracker.task(stageCtx, 0), count, opt.Workers, func(ctx context.Context, i int) error {
			ctx = tracker.task(ctx, i)
			step := p.Steps[i]
			options := stageOpt
			if plans != nil {
				options.batchPlan, plans[i] = plans[i], nil
			}
			item, task, err := runStep(ctx, root, options, step, stageGenerate)
			if err != nil {
				return fmt.Errorf("%s %s: %w", step.Action, step.ID, err)
			}
			if task != nil {
				pending = task
			} else {
				done[i] = item
				reportTask(ctx, func(p *TaskProgress) { p.Finished = true })
			}
			return nil
		})
		if err != nil {
			if errors.Is(err, ErrBlocked) {
				phase, result.Status = "blocked", "blocked"
			}
			return result, err
		}
		opt.Ticket = ""
		opt.Answer = nil
		if pending != nil {
			pending.Ticket = scope + "." + pending.Ticket
			result.Status = "pending"
			result.Task = pending
			result.Next = &first
			phase = result.Status
			return result, nil
		}
		result.Completed = append(result.Completed, done...)
		if opt.ReviewSeries && first.Action == "knowledge.review" {
			reviews = reviews[1:]
		}
	}
}

func collectStructureScans(previous Step, next *Step) bool {
	return previous.Action == "analyze.structure" && next != nil && next.Action == "schema.discover" && next.Local
}

// Continue only to the next proposal selected by the user.
func continueReviews(next *Step, remaining []Step) bool {
	if next == nil {
		return false
	}
	return len(remaining) > 0 && next.Action == "knowledge.review" &&
		next.ID == remaining[0].ID && next.Change == remaining[0].Change
}

func runStep(ctx context.Context, root string, opt ProcessOptions, step Step, generate Generate) (CompletedStep, *Task, error) {
	item := CompletedStep{Step: step}
	switch step.Action {
	case "project.markdown":
		r, err := Project(root, step.ID)
		item.Index = r.Index
		return item, nil, err
	case "analyze.structure", "analyze.knowledge":
		r, err := analyze(ctx, root, Options{ID: step.ID, Stage: strings.TrimPrefix(step.Action, "analyze."), Settings: opt.Settings, Parallel: opt.Parallel, Ticket: opt.Ticket, Answer: opt.Answer}, generate, opt)
		item.Index = r.Index
		return item, r.Task, err
	case "schema.discover", "schema.review", "schema.enrich":
		r, err := runSchema(ctx, root, step.Action, opt.WorkflowOptions, generate, step.Local)
		item.Index = r.Index
		return item, r.Task, err
	case "knowledge.review":
		options := ReviewOptions{Settings: opt.Settings, Auto: true, process: true, workers: opt.Workers, Ticket: opt.Ticket, Answer: opt.Answer}
		r, err := ReviewKnowledge(ctx, root, step.Change, options, generate)
		if err == nil && r.Task != nil && len(r.Matches) == 0 {
			options.Ticket = r.Task.Ticket
			options.Answer = []byte(`{"decisions":[]}`)
			r, err = ReviewKnowledge(ctx, root, step.Change, options, nil)
		}
		item.Index = r.Audit
		return item, r.Task, err
	case "knowledge.discover":
		r, err := Discover(ctx, root, DiscoveryOptions{WorkflowOptions: opt.WorkflowOptions}, generate)
		item.Index, item.Findings = r.Index, r.Inferred
		return item, r.Task, err
	case "knowledge.structural-discovery", "knowledge.temporal", "knowledge.reconcile":
		r, err := synthesize(ctx, root, strings.TrimPrefix(step.Action, "knowledge."), SynthesisOptions{WorkflowOptions: opt.WorkflowOptions}, generate)
		item.Index, item.Findings = r.Index, r.Counts["conflict"]+r.Counts["ambiguous"]
		return item, r.Task, err
	case "knowledge.delta":
		r, err := knowledgeDelta(ctx, root, DeltaOptions{WorkflowOptions: opt.WorkflowOptions, ID: step.ID, From: step.From, To: step.To}, generate, opt.AdaptiveBatching)
		item.Index = r.Index
		return item, r.Task, err
	case "project.build":
		r, err := runAutomatic(ctx, root, step, opt.WorkflowOptions, generate)
		item.Index = r.Directory
		return item, nil, err
	case "project.knowledge":
		r, err := ProjectKnowledge(ctx, root, false, false)
		item.Index = r.Index
		return item, nil, err
	default:
		return item, nil, fmt.Errorf("unsupported process step %q", step.Action)
	}
}

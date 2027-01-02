package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/skills"
)

// The callback must allow concurrent calls when Workers > 1.
type WorkflowOptions struct {
	retryCheck        *timeRetryCheck
	schemaFallback    *StageProvider
	DiscoveryFallback *StageProvider
	Settings
	Workers int
	Ticket  string
	Answer  json.RawMessage
}

func (o *WorkflowOptions) defaults(root string, generate Generate) error {
	if (o.Ticket == "") != (len(o.Answer) == 0) || generate != nil && o.Ticket != "" {
		return errors.New("submit requires ticket and answer together without a provider")
	}
	if o.Workers == 0 {
		o.Workers = 1
	}
	if o.Workers < 1 || o.Workers > 32 {
		return errors.New("workers must be 1..32")
	}
	if generate == nil {
		o.Provider = "agent"
		o.Effort = ""
	} else if blank(o.Provider) {
		o.Provider = "host"
	}
	if blank(o.Model) {
		o.Model = "default"
	}
	if blank(o.Language) {
		cfg, err := Defaults(root)
		if err != nil {
			return err
		}
		o.Language = cfg.Language
	}
	return nil
}

func workers(ctx context.Context, n, limit int, work func(context.Context, int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	blocked := make([]error, n)
	done := make(chan struct{})
	// A larger limit starts queued work immediately. On a reduction, drain
	// in-flight jobs before assigning more. Keep results in source order.
	next, active := 0, 0
	for {
		capacity, changed := workerCapacity(ctx, limit)
		for next < n && active < capacity && ctx.Err() == nil {
			i := next
			next++
			active++
			go func() {
				defer func() { done <- struct{}{} }()
				if err := checkpoint(ctx); err != nil {
					cancel(err)
					return
				}
				if err := work(ctx, i); errors.Is(err, ErrBlocked) {
					blocked[i] = err
				} else if err != nil {
					cancel(err)
				}
			}()
		}
		if active == 0 {
			break
		}
		select {
		case <-changed:
		case <-done:
			active--
		}
	}
	if err := context.Cause(ctx); err != nil {
		return err
	}
	return errors.Join(blocked...)
}

type workflowBatch struct {
	guide           string
	units, expected int
	scheduled       bool   // Temporal prepared the checkpoint directory and progress slot.
	local           bool   // All comparison results were restored before scheduling.
	response        string // optional transport schema for a group of independent jobs
	pages           []PageRef
	partID          string
	onFallback      func()
	applySchema     func([]byte, Settings) error
	cacheScope      string
	input           any
	apply           func([]byte) error
	recoverInvalid  func([]byte) error
	adaptive        bool
	block           int
	split           func() (workflowBatch, workflowBatch)
	reviewParts     func() []workflowBatch
}

func exchanges(ctx context.Context, root, stage, snapshot string, opt WorkflowOptions, generate Generate, batches []workflowBatch) (*Task, error) {
	task, err := exchangePhase(ctx, root, stage, snapshot, &opt, generate, batches, 0)
	if err == nil && task == nil && opt.Ticket != "" {
		return nil, errors.New("stale ticket, prepare again")
	}
	return task, err
}

// A later phase may consume the ticket after replaying earlier cached batches.
func exchangePhase(ctx context.Context, root, stage, snapshot string, opt *WorkflowOptions, generate Generate, batches []workflowBatch, offset int) (*Task, error) {
	schema, err := schemas.Response(stage)
	if err != nil {
		return nil, err
	}
	// CLI structured outputs require all properties. Legacy hosts and
	// submitted responses can omit occurrence hints and graph scope.
	projectionDesign := stage == "projection-design" || stage == "projection-enhance"
	if (stage == "schema-discovery" || projectionDesign) && generate != nil && (opt.Provider == "codex" || opt.Provider == "claude") {
		var contract map[string]json.RawMessage
		if err := json.Unmarshal(schema, &contract); err != nil {
			return nil, err
		}
		if projectionDesign {
			contract["required"] = json.RawMessage(`["description","rationale","depends_on","outputs","graph"]`)
		} else {
			contract["required"] = json.RawMessage(`["proposals","occurrences"]`)
		}
		schema, err = json.Marshal(contract)
		if err != nil {
			return nil, err
		}
	}
	name := "genesis-process"
	if stage == "projection-design" {
		name = "genesis-projection-designer"
	} else if stage == "projection-review" || stage == "projection-enhance" {
		name = "genesis-" + stage
	} else if strings.HasPrefix(stage, "schema-") {
		name = "genesis-schema"
	} else if stage == "knowledge-delta" {
		name = "genesis-delta"
	} else if stage == "discovery" || stage == "discovery-review" {
		name = "genesis-discover"
	} else if stage == structuralStage || stage == structuralStage+"-review" || stage == globalStructureStage || stage == verifyStructureStage {
		name = "genesis-structural-discovery"
	} else if stage == "temporal" || stage == "temporal-review" {
		name = "genesis-temporal"
	} else if stage == "temporal-discovery" || stage == "temporal-discovery-review" {
		name = "genesis-temporal-discovery"
	} else if stage == "reconcile" {
		name = "genesis-reconcile"
	}
	skill, err := skills.Instructions(name)
	if err != nil {
		return nil, err
	}
	_, instructions, ok := strings.Cut(skill, "## Model instructions")
	if !ok {
		return nil, fmt.Errorf("missing instructions in %s", name)
	}
	if generate != nil && (stage == "discovery" || stage == "discovery-review") {
		instructions = strings.ReplaceAll(instructions, "UUID", "ID") + discoveryGuidance
	}
	if generate != nil && name == "genesis-structural-discovery" {
		instructions = strings.ReplaceAll(instructions, "UUID", "ID")
		if stage == structuralStage || stage == structuralStage+"-review" {
			// The global edit protocol does not apply to individual paths.
			instructions, _, _ = strings.Cut(instructions, "Stage `structural-global-review`")
			instructions += structuralLocalGuide
		} else {
			instructions += structuralGlobalGuide
		}
	}
	if name == "genesis-schema" {
		local, global, ok := strings.Cut(instructions, "## Global review instructions")
		if !ok {
			return nil, errors.New("missing global review instructions")
		}
		instructions = local
		switch stage {
		case "schema-global-review":
			instructions = global
		case "schema-combined-review":
			instructions = local + "\n" + global + "\nFor this combined review, first decide all proposals in order. Then return global for the resulting catalog. In reviewed_types list every original active type plus any new accepted names exactly once, excluding rejected, ambiguous and merged aliases. Apply global operations only after these local decisions.\n"
		}
	}
	r := run{Stage: stage, Settings: opt.Settings, SkillSHA: digest([]byte(skill)), SchemaSHA: digest(schema)}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	scheduled := len(batches) > 0 && batches[0].scheduled
	if !scheduled {
		if offset == 0 {
			reportTotal(ctx, len(batches))
		} else {
			reportTask(ctx, func(p *TaskProgress) {
				p.Total = offset + len(batches)
				p.Cells += strings.Repeat("q", len(batches))
			})
		}
	}
	// A packed request may split into ordinary, separately cached tasks.
	makeBatchTask := func(b workflowBatch, scope string, config run) (Task, string, error) {
		contract, stageName := schema, stage
		if b.response != "" {
			var err error
			stageName = b.response
			contract, err = schemas.Response(stageName)
			if err != nil {
				return Task{}, "", err
			}
			config.SchemaSHA = digest(contract)
		}
		guide := instructions
		if stage == "schema-combined-review" && stageName == "schema-review" {
			_, guide, _ = strings.Cut(skill, "## Model instructions")
			guide, _, _ = strings.Cut(guide, "## Global review instructions")
		}
		req, compact := b.input.(temporalRequest)
		if compact {
			guide = strings.ReplaceAll(guide, "UUID", "ID") + temporalGuide
		}
		t, err := makeTask(b.input, config, contract, b.guide+guide, scope)
		t.work.stage, t.work.units, t.work.expected = stageName, b.units, b.expected
		if err == nil && stageName == "temporal-review" {
			if compact {
				t = guideTemporalReview(t, req.reviewGuide())
			} else {
				t = guideTemporalReview(t, b.input.(temporalGroup))
			}
		}
		return withPages(t, b.pages), stageName, err
	}
	runOne := func(ctx context.Context, i int, o *Options) (*Task, error) {
		scope := fmt.Sprintf("%s/%d", snapshot, i)
		if generate != nil && batches[i].cacheScope != "" {
			scope = batches[i].cacheScope
		}
		task, contract, err := makeBatchTask(batches[i], scope, r)
		o.Stage = contract
		if err != nil {
			return nil, err
		}
		if stage == "temporal-discovery-review" {
			task = guideTimeReview(task, batches[i].input.(timeGroup))
		}
		return exchangeBatch(ctx, dir, offset+i+1, o, generate, task, nil, batches[i].apply)
	}
	if generate != nil {
		runner := batchRunner{dir, generate}
		if opt.retryCheck == nil && !scheduled {
			if err := dir.MkdirAll(".genesis/analysis", 0700); err != nil {
				return nil, err
			}
		}
		var runCheck func(context.Context, workflowBatch) (bool, error)
		runCheck = func(ctx context.Context, b workflowBatch) (bool, error) {
			if b.local {
				return true, nil
			}
			setLocation(ctx, b.block, nil)
			scope := snapshot
			if stage == "projection-review" || stage == "knowledge-delta" && b.cacheScope == "" {
				i, _ := ctx.Value(batchKey{}).(int)
				scope = fmt.Sprintf("%s/%d", snapshot, i-offset)
			}
			if b.cacheScope != "" {
				scope = b.cacheScope
			}
			legacyScope := snapshot
			localTime := b.cacheScope != "" && (stage == "temporal" || stage == "temporal-review")
			if b.partID != "" {
				i, _ := ctx.Value(batchKey{}).(int)
				suffix := fmt.Sprintf("/part/%d/%s", i, b.partID)
				legacyScope += suffix
				if localTime || stage == "discovery" && b.cacheScope != "" {
					scope += "/part/" + b.partID
				} else {
					scope += suffix
				}
			}
			var prior []string
			if localTime {
				g := b.input.(temporalGroup)
				// Resume both earlier UUID protocols without decoding their
				// answers as short IDs. Packed requests have no legacy form.
				legacy := false
				if g.second == nil {
					for _, old := range []string{scope, legacyScope} {
						t, _, err := makeBatchTask(b, old, r)
						if err != nil {
							return false, err
						}
						if temporalCheckpoint(dir, t.Ticket) {
							legacy = true
							prior = append(prior, t.Ticket)
							break
						}
					}
				}
				if !legacy {
					scope = refinementHash(scope, g)
					b = compactTemporalBatch(b)
				}
			}
			task, contract, err := makeBatchTask(b, scope, r)
			if err != nil {
				return false, err
			}
			var guidance string
			if in, ok := b.input.(schemaReviewInput); ok && contract == "schema-review" && (opt.Provider == "api" || opt.Provider == "codex" || opt.Provider == "claude") {
				// Full-ID checkpoints predate compact IDs. Verify them in their own format.
				recorded, err := recordedTask(dir, task.Ticket)
				if err != nil {
					return false, err
				}
				if !recorded {
					scope = task.Ticket
					b = in.compact(b)
					task, contract, err = makeBatchTask(b, scope, r)
					if err != nil {
						return false, err
					}
					guidance = reviewGuide(len(in.Proposals))
					task.Prompt = guidance + task.Prompt
				}
			}
			if stage == "temporal-discovery-review" {
				task = guideTimeReview(task, b.input.(timeGroup))
			}
			canSplit := b.split != nil || b.reviewParts != nil
			// Unbounded semantic errors should not explode into one
			// request per graph edge. Only size limits justify deeper
			// partitions. Keep the existing fallback route for those leaves.
			task.work.limitOnly = canSplit && ((stage == "discovery" || stage == "schema-discovery") && len(b.partID) >= 2 ||
				(stage == "discovery-review" || stage == "temporal-discovery") && ctx.Value(planningKey{}) == nil)
			var recovery *batchRecovery
			if scan, ok := b.input.(scanInput); ok && stage == "schema-discovery" {
				recovery = &batchRecovery{stage: stage, document: scan.Document, model: r.Model, part: b.partID, schemaBlocks: scan.Blocks}
				guidance = schemaRepairInstructions
			} else if contract == "schema-review" || contract == "schema-global-review" || contract == "schema-combined-review" {
				recovery = &batchRecovery{stage: contract, model: r.Model, part: b.partID}
			}
			if recovery != nil && (!canSplit || task.work.limitOnly) && opt.schemaFallback != nil {
				recovery.fallback = opt.schemaFallback
				alt := r
				alt.Settings = opt.schemaFallback.Settings
				recovery.alternate, _, err = makeBatchTask(b, scope, alt)
				if err != nil {
					return false, err
				}
				recovery.alternate.Prompt = guidance + recovery.alternate.Prompt
			}
			temporal := stage == "temporal" || strings.HasPrefix(stage, "temporal-")
			if temporal || b.onFallback != nil {
				recovery = &batchRecovery{stage: stage, part: b.partID, model: r.Settings.Model, used: b.onFallback, retryTimeout: temporal}
				if b.split == nil {
					recovery.recoverInvalid = b.recoverInvalid
				}
				if opt.retryCheck != nil {
					recovery.inspectMissing = func(ticket string) error {
						i, _ := ctx.Value(batchKey{}).(int)
						return opt.retryCheck.missing(dir, ticket, stage, i+1, b)
					}
				}
				if b.onFallback != nil && (b.split == nil || task.work.limitOnly) && opt.DiscoveryFallback != nil {
					recovery.fallback = opt.DiscoveryFallback
					alt := r
					alt.Settings = recovery.fallback.Settings
					recovery.alternate, _, err = makeBatchTask(b, scope, alt)
					if err != nil {
						return false, err
					}
				}
			}
			cached, err := runner.runRecoverable(ctx, task, prior, canSplit, func(ticket string, raw []byte) error {
				raw, err := checkedResponse(contract, raw)
				if err != nil {
					if recovery != nil && !wire.IsFrame(raw) && !json.Valid(raw) {
						return validationIssue("invalid JSON")
					}
					if temporal {
						return temporalSchemaIssue(err)
					}
					if contract == "schema-review" || contract == "schema-global-review" || contract == "schema-combined-review" {
						return reviewSchemaIssue(err)
					}
					if contract == "schema-discovery" {
						return validationIssue("schema discovery needs proposals and occurrences in the required JSON format")
					}
					return err
				}
				if b.applySchema != nil && recovery != nil && recovery.fallback != nil && ticket == recovery.alternate.Ticket {
					return b.applySchema(raw, recovery.fallback.Settings)
				}
				return b.apply(raw)
			}, recovery)
			if !errors.Is(err, errSplit) {
				return cached, err
			}
			if b.reviewParts != nil {
				allCached := true
				for _, child := range b.reviewParts() {
					if stage == "schema-combined-review" {
						child.response = "schema-review"
					}
					cached, err := runCheck(ctx, child)
					if err != nil {
						return false, err
					}
					allCached = allCached && cached
				}
				return allCached, nil
			}
			left, right := b.split()
			l, err := runCheck(ctx, left)
			if err != nil {
				return false, err
			}
			rightCached, err := runCheck(ctx, right)
			return l && rightCached, err
		}
		if len(batches) > 0 && batches[0].adaptive {
			return nil, runBatches(ctx, len(batches), opt.Workers, offset, func(ctx context.Context, i int) (bool, error) {
				cached, err := runCheck(ctx, batches[i])
				if err != nil {
					err = fmt.Errorf("batch %d: %w", offset+i+1, err)
				}
				return cached, err
			})
		}
		return nil, workers(ctx, len(batches), opt.Workers, func(ctx context.Context, i int) error {
			_, err := runOne(ctx, i, &Options{Stage: stage})
			return err
		})
	}
	o := Options{Stage: stage, Ticket: opt.Ticket, Answer: opt.Answer}
	for i := range batches {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		t, err := runOne(ctx, i, &o)
		if err != nil || t != nil {
			return t, err
		}
	}
	opt.Ticket = o.Ticket
	return nil, nil
}

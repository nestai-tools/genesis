package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/skills"
)

// The callback must allow concurrent calls when Workers > 1.
type WorkflowOptions struct {
	retryCheck        *timeRetryCheck
	DiscoveryFallback *StageProvider
	checkPrior        []Settings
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
	scheduled      bool   // Temporal prepared the checkpoint directory and progress slot.
	local          bool   // All comparison results were restored before scheduling.
	response       string // optional transport schema for a group of independent jobs
	pages          []PageRef
	partID         string
	onFallback     func()
	cacheScope     string
	input          any
	apply          func([]byte) error
	recoverInvalid func([]byte) error
	adaptive       bool
	block          int
	part           *tablePart
	split          func() (workflowBatch, workflowBatch)
}

// Each root owns one output slice. When a window is split, its children
// append in source order. No lexical hint can exclude a block or artifact.
func checkBatch(doc CheckDocument, answer CheckAnswer, group []artifact, blocks []InputBlock, targets map[string]bool, dst *[]Finding, adaptive bool, report checkReporter) workflowBatch {
	return checkWindow(doc, answer, group, blocks, targets, dst, adaptive, nil, report)
}

func checkWindow(doc CheckDocument, answer CheckAnswer, group []artifact, blocks []InputBlock, targets map[string]bool, dst *[]Finding, adaptive bool, rows *rowRange, report checkReporter) workflowBatch {
	data := struct {
		Document  string       `json:"document"`
		Artifacts any          `json:"artifacts"`
		Blocks    []InputBlock `json:"blocks"`
		Table     *tablePart   `json:"table_part,omitempty"`
	}{doc.ID, group, blocks, nil}
	var local map[string]string
	if answer.compact {
		local = map[string]string{}
		cards := make([]map[string]any, len(group))
		for i, a := range group {
			key := strconv.Itoa(i + 1)
			local[key] = a.ID
			cards[i] = map[string]any{"id": key, "type": a.Type, "label": a.Label, "aliases": a.Aliases, "description": a.Description}
		}
		data.Artifacts = cards
	}
	if rows != nil {
		b := blocks[0]
		b.Text = b.Text[rows.table.offsets[rows.start]:rows.table.offsets[rows.end]]
		data.Blocks = []InputBlock{b}
		data.Table = rows.part()
	}
	b := workflowBatch{input: data, cacheScope: "check-v2/" + doc.ID + "/" + doc.SourceSHA + "/" + doc.StructureSHA + "/" + strings.Join(answer.Artifacts, ","), adaptive: adaptive, block: blocks[0].ID, part: data.Table, apply: func(raw []byte) error {
		var out struct{ Findings []Finding }
		if err := wire.Decode(raw, &out); err != nil {
			return err
		}
		if local != nil {
			for i, f := range out.Findings {
				if local[f.Artifact] == "" || f.Target != "" && local[f.Target] == "" {
					return errors.New("unknown local artifact id")
				}
				out.Findings[i].Artifact = local[f.Artifact]
				out.Findings[i].Target = local[f.Target]
			}
		}
		for _, f := range out.Findings {
			if f.Block < blocks[0].ID || f.Block > blocks[len(blocks)-1].ID {
				return fmt.Errorf("finding outside assigned blocks")
			}
			if data.Table != nil && !strings.Contains(data.Blocks[0].Text, f.Quote) {
				return fmt.Errorf("finding outside assigned rows")
			}
		}
		one := answer
		one.Findings = out.Findings
		if err := validateFindings(one, doc, targets); err != nil {
			return err
		}
		// Deferred left-hand leaves can finish after their right siblings.
		at := len(*dst)
		for at > 0 {
			f := (*dst)[at-1]
			if f.Block < blocks[0].ID || f.Block == blocks[0].ID && (data.Table == nil || strings.Index(blocks[0].Text, f.Quote) < rows.table.offsets[rows.start]) {
				break
			}
			at--
		}
		*dst = slices.Insert(*dst, at, out.Findings...)
		if report != nil {
			report(answer.Group, data.Blocks, out.Findings)
		}
		return nil
	}}
	if adaptive && len(blocks) > 1 {
		b.split = func() (workflowBatch, workflowBatch) {
			mid := len(blocks) / 2
			return checkBatch(doc, answer, group, blocks[:mid], targets, dst, true, report), checkBatch(doc, answer, group, blocks[mid:], targets, dst, true, report)
		}
	} else if adaptive {
		// Avoid multiplying every cross-check window by the number of rows.
		// Subdivide a single table only after a failed full-block request.
		if rows == nil {
			if t := parseTable(blocks[0].Text); t != nil {
				rows = &rowRange{t, 0, len(t.offsets) - 1}
			}
		}
		if rows != nil && rows.end-rows.start > 1 {
			b.split = func() (workflowBatch, workflowBatch) {
				mid := (rows.start + rows.end) / 2
				part := func(start, end int) workflowBatch {
					return checkWindow(doc, answer, group, blocks, targets, dst, true, &rowRange{rows.table, start, end}, report)
				}
				return part(rows.start, mid), part(mid, rows.end)
			}
		}
	}
	return b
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
	} else if stage == "crosscheck-review" {
		name = "genesis-crosscheck"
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
	if stage == "crosscheck" || stage == "crosscheck-review" {
		r.SkillSHA = digest([]byte(instructions))
	}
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
		req, compact := b.input.(temporalRequest)
		if compact {
			guide = strings.ReplaceAll(guide, "UUID", "ID") + temporalGuide
		}
		t, err := makeTask(b.input, config, contract, guide, scope)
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
			setLocation(ctx, b.block, b.part)
			scope := snapshot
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
			if in, ok := b.input.(schemaReviewInput); ok && stage == "schema-review" && (opt.Provider == "codex" || opt.Provider == "claude") {
				// Revalidate completed full-ID batches on resume. A missing
				// batch gets a separate ticket bound to its original input.
				recorded, err := recordedTask(dir, task.Ticket)
				if err != nil {
					return false, err
				}
				if !recorded {
					b = in.compact(b)
					task, contract, err = makeBatchTask(b, task.Ticket, r)
					if err != nil {
						return false, err
					}
				}
			}
			if stage == "temporal-discovery-review" {
				task = guideTimeReview(task, b.input.(timeGroup))
			}
			if stage == "crosscheck" {
				for _, settings := range opt.checkPrior {
					prev := r
					prev.Settings = settings
					other, err := makeTask(b.input, prev, schema, instructions, scope)
					if err != nil {
						return false, err
					}
					prior = append(prior, other.Ticket)
				}
			}
			var recovery *batchRecovery
			if scan, ok := b.input.(scanInput); ok && stage == "schema-discovery" {
				recovery = &batchRecovery{stage: stage, document: scan.Document, model: r.Model, part: b.partID}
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
				if b.onFallback != nil && b.split == nil && opt.DiscoveryFallback != nil {
					recovery.fallback = opt.DiscoveryFallback
					alt := r
					alt.Settings = recovery.fallback.Settings
					recovery.alternate, _, err = makeBatchTask(b, scope, alt)
					if err != nil {
						return false, err
					}
				}
			}
			cached, err := runner.runRecoverable(ctx, task, prior, b.split != nil, func(_ string, raw []byte) error {
				raw, err := checkedResponse(contract, raw)
				if err != nil {
					if recovery != nil && !wire.IsFrame(raw) && !json.Valid(raw) {
						return validationIssue("invalid JSON")
					}
					if temporal {
						return temporalSchemaIssue(err)
					}
					if contract == "schema-discovery" {
						return validationIssue("schema discovery needs proposals and occurrences in the required JSON format")
					}
					return err
				}
				return b.apply(raw)
			}, recovery)
			if !errors.Is(err, errSplit) {
				return cached, err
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

// AutoCrosscheck runs one review even if a prior report already satisfies
// Process. Only a complete, validated report is published. No findings are applied.
func AutoCrosscheck(ctx context.Context, root string, opt CheckOptions, settings Settings, generate Generate) (CheckResult, error) {
	if generate == nil || opt.Ticket != "" || len(opt.Answer) != 0 {
		return CheckResult{}, errors.New("automatic cross-check requires a provider without a ticket or answer")
	}
	if opt.Mode != "" && opt.Mode != "strict" && opt.Mode != "adaptive" || opt.GroupSize < 0 || opt.GroupSize > 100 {
		return CheckResult{}, errors.New("expected strict or adaptive cross-check and group size 1..100")
	}
	flow := WorkflowOptions{Settings: settings, Workers: opt.Workers}
	if err := flow.defaults(root, generate); err != nil {
		return CheckResult{}, err
	}
	if opt.ReuseFrom != "" {
		for _, spec := range strings.Split(opt.ReuseFrom, ",") {
			model, effort, ok := strings.Cut(strings.TrimSpace(spec), ":")
			if !ok || blank(model) || blank(effort) || strings.Contains(effort, ":") {
				return CheckResult{}, errors.New("expected reuse-from model:effort")
			}
			prev := flow.Settings
			prev.Model, prev.Effort = model, effort
			if effort == "default" {
				prev.Effort = ""
			}
			if prev != flow.Settings && !slices.Contains(flow.checkPrior, prev) {
				flow.checkPrior = append(flow.checkPrior, prev)
			}
		}
	}
	tracker, err := beginProgress(ctx, root, "step")
	if err != nil {
		return CheckResult{}, err
	}
	tracker.snapshot.Workers = flow.Workers
	tracker.model(flow.Settings)
	tracker.stage([]Step{{Action: "knowledge.crosscheck"}})
	ctx = tracker.task(ctx, 0)
	phase := "failed"
	defer func() { tracker.close(phase) }()
	// Match the 64 kB windows of --plan in strict mode as well.
	options := ProcessOptions{WorkflowOptions: flow, GroupSize: opt.GroupSize, Crosscheck: opt.Mode, AdaptiveBatching: true}
	result, _, err := runChecks(ctx, root, options, limitCalls(generate, flow.Workers))
	switch {
	case err == nil:
		phase = "complete"
		reportTask(ctx, func(p *TaskProgress) { p.Finished = true })
	case errors.Is(err, context.Canceled):
		phase = "stopped"
	case errors.Is(err, ErrBlocked):
		phase = "blocked"
	}
	return result, err
}

func runChecks(ctx context.Context, root string, opt ProcessOptions, generate Generate) (CheckResult, *Task, error) {
	options := CheckOptions{Mode: opt.Crosscheck, GroupSize: opt.GroupSize, Workers: opt.Workers}
	res, err := Crosscheck(ctx, root, options)
	if err != nil {
		return res, nil, err
	}
	p := res.Plan
	targets := p.targets()
	report := p.reporter(ctx)
	window := 16000
	if opt.AdaptiveBatching {
		window = checkWindowBytes
	}
	answers := make([]CheckAnswer, len(p.Jobs))
	type part struct {
		job      int
		findings []Finding
	}
	var parts []*part
	var batches []workflowBatch
	for i, j := range p.Jobs {
		doc := p.Documents[i%len(p.Documents)]
		group := p.Groups[j.Group-1]
		answer := CheckAnswer{Group: j.Group, Document: j.Document, Findings: []Finding{}}
		for _, a := range group {
			answer.Artifacts = append(answer.Artifacts, a.ID)
		}
		for n := range p.sectionCount(doc) {
			answer.Sections = append(answer.Sections, n+1)
		}
		answers[i] = answer
		if p.Mode == "adaptive" {
			continue
		}
		for start := 0; start < len(doc.Blocks); {
			end, size := start, 0
			for end < len(doc.Blocks) && size < window {
				n := len(doc.Blocks[end].Text)
				if opt.AdaptiveBatching && end > start && size+n > window {
					break
				}
				size += n
				end++
			}
			dst := &part{job: i}
			parts = append(parts, dst)
			batches = append(batches, checkBatch(doc, answer, group, doc.Blocks[start:end], targets, &dst.findings, opt.AdaptiveBatching, report))
			start = end
		}
	}
	var selected [][]Finding
	type slot struct{ doc, id string }
	jobs := map[slot]int{}
	if p.Mode == "adaptive" {
		docs := map[string]CheckDocument{}
		for _, doc := range p.Documents {
			docs[doc.ID] = doc
		}
		arts := map[string]artifact{}
		for i, a := range answers {
			for _, item := range p.Groups[a.Group-1] {
				arts[item.ID] = item
				jobs[slot{a.Document, item.ID}] = i
			}
		}
		selected = make([][]Finding, len(p.Windows))
		for i, w := range p.Windows {
			doc := docs[w.Document]
			group := make([]artifact, len(w.Artifacts))
			for k, id := range w.Artifacts {
				group[k] = arts[id]
			}
			answer := CheckAnswer{Group: i + 1, Document: w.Document, Artifacts: w.Artifacts, compact: true}
			batches = append(batches, checkBatch(doc, answer, group, doc.Blocks[w.First-1:w.Last], targets, &selected[i], true, report))
		}
	}
	pending, err := exchanges(ctx, root, "crosscheck", res.Ticket, opt.WorkflowOptions, generate, batches)
	if err != nil || pending != nil {
		return res, pending, err
	}
	for i, findings := range selected {
		for _, f := range findings {
			a := &answers[jobs[slot{p.Windows[i].Document, f.Artifact}]]
			a.Findings = append(a.Findings, f)
		}
	}
	for _, part := range parts {
		a := &answers[part.job]
		a.Findings = append(a.Findings, part.findings...)
	}
	if generate != nil {
		options.model = &opt.Settings
		options.prior = opt.checkPrior
	}
	options.Ticket = res.Ticket
	options.Answer, err = wire.Marshal(answers)
	if err != nil {
		return res, nil, err
	}
	res, err = Crosscheck(ctx, root, options)
	return res, nil, err
}

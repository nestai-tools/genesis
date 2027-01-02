package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
)

// SchemaOperation is a reference to existing definitions, not replacement
// JSON supplied by a model. Each operation is validated independently.
type SchemaOperation struct {
	Action string `json:"action"`
	Source string `json:"source"`
	Target string `json:"target"`
	Reason string `json:"reason"`
}
type GlobalDecision struct {
	SchemaOperation
	Status string `json:"status"`
	Issue  string `json:"issue,omitempty"`
}
type GlobalReview struct {
	Through   int              `json:"through_proposal"`
	Input     string           `json:"input_sha256"`
	Output    string           `json:"output_sha256"`
	Model     Settings         `json:"model"`
	Summary   string           `json:"summary"`
	Reviewed  []string         `json:"reviewed_types"`
	Decisions []GlobalDecision `json:"decisions"`
}

type GlobalStats struct {
	Before    int `json:"types_before"`
	After     int `json:"types_after"`
	Applied   int `json:"applied"`
	Ambiguous int `json:"ambiguous"`
}

func (r GlobalReview) stats() *GlobalStats {
	x := &GlobalStats{Before: len(r.Reviewed), After: len(r.Reviewed)}
	for _, d := range r.Decisions {
		switch d.Status {
		case "applied":
			x.Applied++
			if d.Action == "merge_type" {
				x.After--
			}
		case "ambiguous":
			x.Ambiguous++
		}
	}
	return x
}

func (s *SchemaState) reviewedThrough() int {
	if n := len(s.GlobalReviews); n > 0 {
		return s.GlobalReviews[n-1].Through
	}
	return 0
}

// Workspaces reviewed before global review was introduced have decisions
// but no checkpoint. Their completed local batches must never run again.
func (s *SchemaState) needsGlobalReview() bool {
	for _, p := range s.Proposals[s.reviewedThrough():] {
		if len(p.History) > 0 && p.History[0].Actor == "ai" {
			return true
		}
	}
	return false
}

func (s *SchemaState) needsReview() bool { return len(s.pending()) > 0 || s.needsGlobalReview() }

type mergeHint struct {
	Definition SchemaType `json:"definition"`
	Target     string     `json:"target"`
}
type globalInput struct {
	Phase     string               `json:"phase"`
	Active    SchemaBundle         `json:"active"`
	BaseTypes []string             `json:"base_types"`
	InUse     []string             `json:"in_use"`
	Blocked   map[string]mergeHint `json:"blocked_merges"`
}

func (s *SchemaState) globalInput(b SchemaBundle, inv *inventory) globalInput {
	used := map[string]bool{}
	protect := func(records []artifact) {
		for _, a := range records {
			for n := b.canonical(a.Type); n != ""; n = b.Types[n].Extends {
				used[n] = true
			}
		}
	}
	protect(inv.graph.Artifacts)
	for _, draft := range inv.pending {
		protect(draft.Artifacts)
	}
	for _, p := range s.Proposals {
		if len(p.History) > 0 && p.History[len(p.History)-1].Actor == "manual" {
			used[b.canonical(p.Definition.Name)] = true
		}
	}
	in := globalInput{Phase: "schema-global-review", Active: b, BaseTypes: slices.Sorted(maps.Keys(s.Base.Types)), InUse: slices.Sorted(maps.Keys(used)), Blocked: map[string]mergeHint{}}
	for i := s.reviewedThrough(); i < len(s.Proposals); i++ {
		p := s.Proposals[i]
		if blockedMerge(p) && currentProof(inv, p) {
			in.Blocked[fmt.Sprintf("P%d", i+1)] = mergeHint{p.Definition, p.History[0].Target}
		}
	}
	return in
}

func (s *SchemaState) globalBatch(inv *inventory, in globalInput, settings Settings) workflowBatch {
	apply := func(raw []byte, model Settings) error {
		var reply struct {
			Reviewed   []string          `json:"reviewed_types"`
			Summary    string            `json:"summary"`
			Operations []SchemaOperation `json:"operations"`
		}
		if err := wire.Decode(raw, &reply); err != nil {
			return err
		}
		slices.Sort(reply.Reviewed)
		if !slices.Equal(reply.Reviewed, slices.Sorted(maps.Keys(in.Active.Types))) {
			return validationIssue("list each active type exactly once in reviewed_types")
		}
		if blank(reply.Summary) || len(reply.Summary) > 4096 || len(reply.Operations) > 512 {
			return validationIssue("invalid global review summary or operation count")
		}
		b := in.Active
		round := GlobalReview{Through: len(s.Proposals), Input: b.fingerprint(), Model: model, Summary: reply.Summary, Reviewed: reply.Reviewed, Decisions: []GlobalDecision{}}
		for _, op := range reply.Operations {
			if blank(op.Source, op.Target, op.Reason) || len(op.Source) > 150 || len(op.Target) > 150 || len(op.Reason) > 1600 {
				return validationIssue("expected a concise reason and two references per schema operation")
			}
			d := GlobalDecision{SchemaOperation: op, Status: "applied"}
			if op.Action == "ambiguous" || op.Action == "keep_separate" {
				d.Status = op.Action
			} else {
				owner, _, _ := strings.Cut(op.Source, ".")
				var err error
				next := b
				switch {
				case op.Action == "include" && in.Blocked[owner].Target == "":
					err = errors.New("proposal unavailable for this review")
				case slices.Contains(in.InUse, b.canonical(owner)) || ((op.Action == "merge_type" || op.Action == "include") && slices.Contains(in.InUse, op.Target)):
					err = errors.New("type protected by an existing artifact or manual decision")
				default:
					next, err = s.applyGlobal(b, op)
				}
				if err == nil {
					err = next.checkDrafts(inv)
				}
				if err != nil {
					d.Status = "ambiguous"
					d.Issue = err.Error()
				} else {
					b = next
				}
			}
			round.Decisions = append(round.Decisions, d)
		}
		round.Output = b.fingerprint()
		s.GlobalReviews = append(s.GlobalReviews, round)
		return nil
	}
	return workflowBatch{input: in, adaptive: true, applySchema: apply, apply: func(raw []byte) error { return apply(raw, settings) }}
}

// Combine only a complete small queue with a stable catalog. A separate
// global pass is still needed for cross-batch decisions, legacy checkpoints,
// draft protections, or an unexpected result of reconciling local decisions.
func (j *schemaJob) combinedReview() (workflowBatch, bool) {
	if len(j.batches) != 1 || len(j.pending) == 0 || len(j.inventory.pending) > 0 || j.state.needsGlobalReview() {
		return workflowBatch{}, false
	}
	in := struct {
		globalInput
		Proposals []SchemaProposal `json:"proposals"`
	}{globalInput: j.state.globalInput(j.state.Active, j.inventory)}
	in.Phase = "schema-combined-review"
	for _, i := range j.pending {
		in.Proposals = append(in.Proposals, j.state.Proposals[i])
	}
	if len(schemaJSON(in)) > 24000 {
		return workflowBatch{}, false
	}
	batch := j.batches[0]
	batch.input = in
	return batch, true
}

// Both calls share the schema.review provider, progress and transaction.
// Agent submissions replay validated local answers before consuming the
// global ticket. No catalog is published in between the two phases.
func (j *schemaJob) review(ctx context.Context, root string, opt WorkflowOptions, generate Generate) (*Task, error) {
	var global json.RawMessage
	if len(j.batches) > 0 {
		stage, batches := "schema-review", j.batches
		// Agent tickets and third-party host callbacks retain their standalone contracts.
		if generate != nil && (opt.Provider == "codex" || opt.Provider == "claude") {
			if batch, ok := j.combinedReview(); ok {
				local := batch.apply
				batch.apply = func(raw []byte) error {
					var answer struct{ Global json.RawMessage }
					if err := wire.Decode(raw, &answer); err != nil {
						return err
					}
					if err := local(raw); err != nil {
						return err
					}
					global = answer.Global
					return nil
				}
				stage, batches = "schema-combined-review", []workflowBatch{batch}
			}
		}
		task, err := exchangePhase(ctx, root, stage, j.snapshot, &opt, generate, batches, 0)
		if err != nil || task != nil {
			return task, err
		}
	}
	j.reconcile(j.inventory)
	if j.state.needsGlobalReview() {
		b, err := j.state.compile()
		if err != nil {
			return nil, err
		}
		in := j.state.globalInput(b, j.inventory)
		reportTask(ctx, func(t *TaskProgress) { t.GlobalTypes = len(b.Types) })
		batch := j.state.globalBatch(j.inventory, in, opt.Settings)
		// Validate against the actual reconciled vocabulary. This also catches
		// an omitted type or an AI acceptance that Genesis had to overrule.
		if global != nil && len(in.Blocked) == 0 {
			for _, i := range j.pending {
				if len(j.state.Proposals[i].History) != 1 {
					global = nil
					break
				}
			}
			if global != nil && batch.apply(global) == nil {
				return nil, nil
			}
		}
		task, err := exchangePhase(ctx, root, "schema-global-review", j.snapshot, &opt, generate, []workflowBatch{batch}, len(j.batches))
		if err != nil || task != nil {
			return task, err
		}
	}
	if opt.Ticket != "" {
		return nil, errors.New("stale schema review ticket, prepare again")
	}
	return nil, nil
}

func (s *SchemaState) globalFiles(files map[string][]byte, index *strings.Builder, render func(any) []byte, ext string) {
	if len(s.GlobalReviews) == 0 {
		return
	}
	index.WriteString("## Globalny przegląd schematu\n\n")
	for i, r := range s.GlobalReviews {
		path := fmt.Sprintf("global-reviews/%04d%s", i+1, ext)
		files["schemas/"+path] = render(r)
		stats := r.stats()
		fmt.Fprintf(index, "### [Przegląd %d](%s) · typy %d → %d\n\n%s\n\n", i+1, path, stats.Before, stats.After, plain(r.Summary))
		for _, d := range r.Decisions {
			fmt.Fprintf(index, "- %s · %s · %s → %s — %s", plain(d.Status), plain(d.Action), plain(d.Source), plain(d.Target), plain(d.Reason))
			if d.Issue != "" {
				fmt.Fprintf(index, " (%s)", plain(d.Issue))
			}
			index.WriteByte('\n')
		}
		index.WriteByte('\n')
	}
}

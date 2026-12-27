package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/skills"
)

// The host replays only ticketed replies. Source text, tool outputs and
// citation addresses are reconstructed by Genesis, never loaded from a client.
type ResearchTurn struct {
	Ticket string      `json:"ticket"`
	Answer wire.Record `json:"answer"`
}

type ResearchOptions struct {
	Refine bool
	Settings
	Query          string
	Budget, Rounds int
	History        []ResearchTurn
	Ticket         string
	Answer         json.RawMessage
	Progress       func(stage string, round, blocks, tokens int)
	OnStep         func(ResearchStep)
}

type ResearchAction struct {
	Tool  string `json:"tool"`
	Query string `json:"query"`
}

type ResearchStep struct {
	ResearchAction
	Round   int      `json:"round"`
	Via     string   `json:"via"`
	Matches []string `json:"matches,omitempty"`
	Sources []int    `json:"sources,omitempty"`
}

type ResearchResult struct {
	AskResult
	Rounds      int            `json:"rounds"`
	MaxRounds   int            `json:"max_rounds"`
	Trace       []ResearchStep `json:"trace,omitempty"`
	Stop        string         `json:"stop,omitempty"`
	Verified    bool           `json:"verified"`
	Corrections int            `json:"corrections,omitempty"`
	Rejected    int            `json:"rejected_claims"`
	History     []ResearchTurn `json:"history,omitempty"`
}

type researchSession struct {
	root      string
	v         *View
	out       ResearchResult
	blocks    []passage
	hints     []inferenceHint
	byKey     map[passageKey]passage
	selected  map[passageKey]int
	omitted   map[passageKey]bool
	attempted map[ResearchAction]bool
}

func Research(ctx context.Context, root string, opt ResearchOptions, generate Generate) (ResearchResult, error) {
	var zero ResearchResult
	if blank(root, opt.Query) || opt.Budget < 0 || opt.Rounds < 0 || opt.Rounds > 6 {
		return zero, fmt.Errorf("require a workspace, question, non-negative budget and 1..6 rounds")
	}
	if opt.Rounds == 0 {
		opt.Rounds = 3
	}
	if opt.Budget == 0 {
		opt.Budget = 12000
	}
	if (opt.Ticket == "") != (len(opt.Answer) == 0) || len(opt.History) > opt.Rounds+1 || (len(opt.History) > 0 && opt.Ticket == "") || (generate != nil && opt.Ticket != "") {
		return zero, fmt.Errorf("submit the pending research task with its history and ticket, or supply a model")
	}
	if opt.Language == "" {
		defaults, err := Defaults(root)
		if err != nil {
			return zero, err
		}
		opt.Language = defaults.Language
	}
	v, err := readView(ctx, root, make(map[string][]passage))
	if err != nil {
		return zero, err
	}
	r := researchSession{root: root, v: v, byKey: map[passageKey]passage{}, selected: map[passageKey]int{}, omitted: map[passageKey]bool{}, attempted: map[ResearchAction]bool{}}
	r.out = ResearchResult{MaxRounds: opt.Rounds, AskResult: AskResult{Status: "pending", Stage: "research-plan", Query: opt.Query, Budget: opt.Budget, Snapshot: v.Snapshot}}
	if len(v.passages) == 0 {
		if opt.Ticket != "" {
			return zero, fmt.Errorf("stale research ticket, no current knowledge")
		}
		r.out.AskResult = r.out.insufficient("no_current_knowledge")
		return r.out, nil
	}
	for path, blocks := range v.passages {
		for _, b := range blocks {
			r.byKey[passageKey{path, b.Block}] = b
		}
	}
	v.prepareReviewHints()
	skill, err := skills.Instructions("genesis-research")
	if err != nil {
		return zero, err
	}
	_, instructions, ok := strings.Cut(skill, "## Model instructions")
	if !ok {
		return zero, fmt.Errorf("missing research instructions")
	}
	history := slices.Clone(opt.History)
	if opt.Ticket != "" {
		frame, err := wire.Frame(opt.Answer)
		if err != nil {
			return zero, err
		}
		history = append(history, ResearchTurn{opt.Ticket, frame})
	}
	chain := v.Snapshot
	exchange := func(stage, schemaName string, input map[string]any) (json.RawMessage, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		r.out.Stage = stage
		input["stage"] = stage
		input["question"] = opt.Query
		input["budget"] = opt.Budget
		input["max_rounds"] = opt.Rounds
		input["rounds_completed"] = r.out.Rounds
		input["sources"] = r.blocks
		for _, h := range r.hints {
			key := "reviewed"
			if h.Kind == "inferred" {
				key = "inferred"
			}
			list, _ := input[key].([]inferenceHint)
			input[key] = append(list, h)
		}
		schema, err := schemas.Response(schemaName)
		if err != nil {
			return nil, err
		}
		run := run{Settings: opt.Settings, Stage: stage, SkillSHA: digest([]byte(skill)), SchemaSHA: digest(schema)}
		task, err := makeTask(input, run, schema, instructions, chain)
		if err != nil {
			return nil, err
		}
		if opt.Progress != nil {
			opt.Progress(stage, r.out.Rounds, r.out.Included, r.out.Tokens)
		}
		var raw json.RawMessage
		switch {
		case generate != nil:
			raw, err = generate(ctx, task)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", stage, err)
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
		case len(history) > 0:
			if history[0].Ticket != task.Ticket {
				return nil, fmt.Errorf("stale or invalid research ticket at %s, prepare again", stage)
			}
			raw = json.RawMessage(history[0].Answer)
			history = history[1:]
		default:
			r.out.Task = &task
			return nil, nil
		}
		if !wire.IsFrame(raw) && !json.Valid(raw) {
			return nil, fmt.Errorf("invalid %s reply", stage)
		}
		// Chain canonical values, independent of JSON whitespace or frame layout.
		frame, err := wire.Frame(raw)
		if err != nil {
			return nil, err
		}
		var normalized any
		if err := wire.Unmarshal(frame, &normalized); err != nil {
			return nil, err
		}
		data, err := wire.Marshal(normalized)
		if err != nil {
			return nil, err
		}
		chain = digest(append([]byte(task.Ticket), data...))
		if generate == nil {
			r.out.History = append(r.out.History, ResearchTurn{task.Ticket, data})
		}
		return data, nil
	}
	for r.out.Rounds < opt.Rounds {
		input := map[string]any{"trace": r.out.Trace, "used_tokens": r.out.Tokens}
		if r.out.Rounds == 0 {
			input["catalog"] = v.catalogLabels()
			var docs []string
			for _, sec := range v.Sections {
				if len(v.passages[sec.Path]) > 0 && !slices.Contains(docs, sec.Document) {
					docs = append(docs, sec.Document)
				}
			}
			input["documents"] = docs
		}
		raw, err := exchange("research-plan", "research-plan", input)
		if err != nil {
			return zero, err
		}
		if r.out.Task != nil {
			return r.out, nil
		}
		var plan struct {
			Actions []ResearchAction `json:"actions"`
		}
		if err := validate("research-plan.response", raw, &plan); err != nil {
			return zero, err
		}
		if len(plan.Actions) == 0 {
			r.out.Stop = "finished"
			break
		}
		first := len(r.out.Trace)
		if err := r.collect(ctx, plan.Actions); err != nil {
			return zero, err
		}
		if opt.OnStep != nil {
			for _, step := range r.out.Trace[first:] {
				opt.OnStep(step)
			}
		}
		if r.out.Stop != "" {
			break
		}
	}
	if r.out.Stop == "" {
		r.out.Stop = "round_limit"
	}
	if len(r.blocks) == 0 {
		if len(history) > 0 {
			return zero, fmt.Errorf("unexpected research replies")
		}
		reason := "no_matching_blocks"
		if r.out.Omitted > 0 {
			reason = "budget_too_small"
		}
		r.out.AskResult = r.out.insufficient(reason)
		r.out.History = nil
		return r.out, nil
	}
	// A provider gets one correction for a malformed draft. A host may
	// resubmit the same pending task. Never accept a guessed byte offset.
	input := map[string]any{"stop": r.out.Stop, "omitted_blocks": r.out.Omitted}
	var claims []askClaim
	var status string
	for {
		raw, problem := exchange("research-answer", askSchema("ask", r.hints), input)
		if problem != nil {
			return zero, problem
		}
		if r.out.Task != nil {
			return r.out, nil
		}
		status, claims, problem = parseAnswer(raw, r.hints)
		if problem == nil {
			_, problem = r.out.ground(status, claims, r.blocks)
		}
		if problem == nil {
			break
		}
		if generate == nil || r.out.Corrections > 0 {
			return zero, problem
		}
		r.out.Corrections++
		input["validation_error"] = problem.Error()
		input["previous_draft"] = wire.Record(raw)
		input["unique_excerpts"] = uniqueExcerpts(claims, r.blocks)
	}
	if len(claims) > 0 {
		candidates := make([]map[string]any, 0, len(claims))
		for i, c := range claims {
			candidates = append(candidates, map[string]any{"claim": i + 1, "text": c.Text, "kind": c.kind, "citations": c.Citations})
		}
		raw, err := exchange("research-verify", "research-verify", map[string]any{"candidates": candidates})
		if err != nil {
			return zero, err
		}
		if r.out.Task != nil {
			return r.out, nil
		}
		accepted, complete, err := reviewClaims(raw, claims)
		if err != nil {
			return zero, err
		}
		r.out.Verified = true
		r.out.Rejected = len(claims) - len(accepted)
		claims = accepted
		if !complete || r.out.Rejected > 0 {
			status = "partial"
		}
	}
	if len(history) != 0 {
		return zero, fmt.Errorf("unexpected extra research replies")
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	current, err := KnowledgeView(ctx, root)
	if err != nil {
		return zero, err
	}
	if current.Snapshot != v.Snapshot {
		return zero, fmt.Errorf("knowledge changed during research, prepare again")
	}
	if err := verifyPassages(root, r.blocks); err != nil {
		return zero, err
	}
	r.out.AskResult, err = r.out.ground(status, claims, r.blocks)
	if err != nil {
		return zero, err
	}
	r.out.History = nil
	r.out.Stage = "research"
	if opt.Refine {
		captureRefinements(ctx, root, &r.out.AskResult)
	}
	return r.out, nil
}

func reviewClaims(raw []byte, claims []askClaim) ([]askClaim, bool, error) {
	var response struct {
		Complete bool
		Verdicts []struct {
			Claim    int
			Decision string
		}
	}
	if err := validate("research-verify.response", raw, &response); err != nil {
		return nil, false, err
	}
	if len(response.Verdicts) != len(claims) {
		return nil, false, fmt.Errorf("expected a verdict for every claim")
	}
	decisions := make([]string, len(claims))
	for _, v := range response.Verdicts {
		if v.Claim < 1 || v.Claim > len(claims) || decisions[v.Claim-1] != "" {
			return nil, false, fmt.Errorf("invalid or duplicate claim number %d", v.Claim)
		}
		decisions[v.Claim-1] = v.Decision
	}
	var kept []askClaim
	for i, c := range claims {
		if decisions[i] == "supported" {
			kept = append(kept, c)
		}
	}
	return kept, response.Complete, nil
}

// Give the model exact, distinguishable contexts for a repeated line.
// Only the model can select the occurrence relevant to its claim.
func uniqueExcerpts(claims []askClaim, blocks []passage) map[int][]string {
	options := map[int][]string{}
	for _, claim := range claims {
		for _, c := range claim.Citations {
			if c.Source < 1 || c.Source > len(blocks) || blank(c.Quote) {
				continue
			}
			text := blocks[c.Source-1].Text
			first, last := strings.Index(text, c.Quote), strings.LastIndex(text, c.Quote)
			if first < 0 || first == last {
				continue
			}
			for _, at := range []int{first, last} {
				left, right := []rune(text[:at]), []rune(text[at+len(c.Quote):])
				sample := string(left[max(0, len(left)-55):]) + c.Quote + string(right[:min(55, len(right))])
				if strings.Index(text, sample) == strings.LastIndex(text, sample) && !slices.Contains(options[c.Source], sample) {
					options[c.Source] = append(options[c.Source], sample)
				}
			}
		}
	}
	return options
}

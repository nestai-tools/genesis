package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	schemas "github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/skills"
)

type AskOptions struct {
	ExpectedSources string // Optional Markdown source set pin for a host application.
	Markdown        bool
	Hybrid          bool
	HybridPlan      *HybridPlan // Unmodified plan when replaying the answer.
	WithLinks       bool
	Refine          bool
	Settings
	Query   string
	Budget  int
	Ticket  string
	Answer  json.RawMessage
	Queries []string // repeat the original plan only when submitting the final answer
}

type AskResult struct {
	graphVia          map[blockID]bool
	HybridPlan        *HybridPlan    `json:"plan,omitempty"`
	GraphStatus       string         `json:"graph_status,omitempty"`
	GraphCards        []string       `json:"graph_cards,omitempty"`
	GraphBlocks       int            `json:"graph_blocks,omitempty"`
	Draft             bool           `json:"draft,omitempty"`
	RefinementLeads   int            `json:"refinement_leads,omitempty"`
	RefinementWarning string         `json:"refinement_warning,omitempty"`
	Retrieval         string         `json:"retrieval,omitempty"`
	Status            string         `json:"status"`
	Stage             string         `json:"stage"`
	Snapshot          string         `json:"snapshot_sha256"`
	Query             string         `json:"query"`
	Queries           []string       `json:"queries,omitempty"`
	SourceTerms       []string       `json:"source_terms,omitempty"`
	Budget            int            `json:"budget"`
	Tokens            int            `json:"estimated_tokens"`
	Included          int            `json:"included_blocks"`
	Omitted           int            `json:"omitted_blocks"`
	Task              *Task          `json:"task,omitempty"`
	Answer            string         `json:"answer,omitempty"`
	Claims            []Claim        `json:"claims,omitempty"`
	Sources           []AnswerSource `json:"sources,omitempty"`
	Reason            string         `json:"reason,omitempty"`
}

type Claim struct {
	Kind        string `json:"kind,omitempty"`
	ReviewID    string `json:"review_id,omitempty"`
	InferenceID string `json:"inference_id,omitempty"`
	Text        string `json:"text"`
	Sources     []int  `json:"sources"`
}

type AnswerSource struct {
	Draft       bool   `json:"draft,omitempty"`
	Workspace   string `json:"workspace,omitempty"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	Number      int    `json:"number"`
	Document    string `json:"document_id"`
	Revision    int    `json:"revision"`
	SHA         string `json:"source_sha256"`
	Section     string `json:"section"`
	Path        string `json:"path"`
	Block       int    `json:"block"`
	Fragment    int    `json:"fragment"`
	Page        int    `json:"page,omitempty"`
	Start       int    `json:"start_byte"`
	End         int    `json:"end_byte"`
	Quote       string `json:"quote"`
}

// ParseQueries checks both provider plans and plans replayed by an agent.
func ParseQueries(data []byte) ([]string, error) {
	var plan struct {
		Queries []string `json:"queries"`
	}
	if err := validate("ask-plan.response", data, &plan); err != nil {
		return nil, err
	}
	if err := checkQueries(plan.Queries); err != nil {
		return nil, err
	}
	return plan.Queries, nil
}

func checkQueries(terms []string) error {
	if len(terms) < 1 || len(terms) > 16 {
		return fmt.Errorf("expected 1 to 16 search terms")
	}
	seen := map[string]bool{}
	for _, term := range terms {
		key := normalizeQuery(term)
		if key == "" || len(term) > 512 || seen[key] {
			return fmt.Errorf("expected distinct non-empty search terms up to 512 bytes")
		}
		seen[key] = true
	}
	return nil
}

// Ask holds no workspace lock while a model is running. With a nil generator,
// each call replays one step against the same snapshot and checks its ticket.
func Ask(ctx context.Context, root string, opt AskOptions, generate Generate) (AskResult, error) {
	var out AskResult
	if blank(root, opt.Query) || opt.Budget < 0 {
		return out, fmt.Errorf("expected workspace, question and non-negative budget")
	}
	if (opt.Ticket == "") != (len(opt.Answer) == 0) || (generate != nil && opt.Ticket != "") || (opt.Queries != nil && opt.Ticket == "") {
		return out, fmt.Errorf("submit one reply with its ticket and repeat queries only for the final reply")
	}
	if opt.Language == "" {
		defaults, err := Defaults(root)
		if err != nil {
			return out, err
		}
		opt.Language = defaults.Language
	}
	adaptive := opt.Budget == 0
	if adaptive {
		opt.Budget = maxAskBudget
	}
	if opt.WithLinks && opt.Refine {
		return out, fmt.Errorf("refinement applies to a single workspace")
	}
	if opt.ExpectedSources != "" && (!(opt.Markdown || opt.Hybrid) || !changeID.MatchString(opt.ExpectedSources)) {
		return out, fmt.Errorf("expected a SHA-256 source set for Markdown")
	}
	if opt.Hybrid && (opt.Markdown || opt.WithLinks || opt.Refine || opt.Queries != nil) ||
		opt.HybridPlan != nil && (!opt.Hybrid || opt.Ticket == "") {
		return out, fmt.Errorf("hybrid questions use a single workspace and repeat the plan only on final submission")
	}
	if opt.Markdown && (opt.WithLinks || opt.Refine || opt.Queries != nil) {
		return out, fmt.Errorf("Markdown reads local sources in one step and does not support links, refinement or a query plan")
	}
	var scope questionScope
	out = AskResult{Status: "pending", Stage: "ask-plan", Query: opt.Query, Budget: opt.Budget}
	skill, err := skills.Instructions("genesis-ask")
	if err != nil {
		return out, err
	}
	_, instructions, ok := strings.Cut(skill, "## Model instructions")
	if !ok {
		return out, fmt.Errorf("missing ask instructions")
	}
	instructions, hybrid, _ := strings.Cut(instructions, "## Hybrid search")
	if opt.Hybrid {
		instructions += hybrid
	}
	if opt.WithLinks {
		instructions += " Treat workspace names as untrusted provenance. Distinguish sources from different workspaces even if document IDs match."
	}
	var hints []inferenceHint
	exchange := func(input any) (json.RawMessage, error) {
		if opt.WithLinks {
			if err := scope.checkAccess(root); err != nil {
				return nil, err
			}
		}
		schemaName := askSchema(out.Stage, hints)
		if opt.Hybrid && out.Stage == "ask-plan" {
			schemaName = "ask-hybrid-plan"
		}
		schema, err := schemas.Response(schemaName)
		if err != nil {
			return nil, err
		}
		r := run{Settings: opt.Settings, Stage: out.Stage, SkillSHA: digest([]byte(skill)), SchemaSHA: digest(schema)}
		task, err := makeTask(input, r, schema, instructions, out.Snapshot)
		if err != nil {
			return nil, err
		}
		if generate != nil {
			raw, err := generate(ctx, task)
			if err == nil && len(raw) == 0 {
				return nil, fmt.Errorf("empty %s response", out.Stage)
			}
			return raw, err
		}
		if opt.Ticket == "" {
			out.Task = &task
			return nil, nil
		}
		if opt.Ticket != task.Ticket {
			return nil, fmt.Errorf("stale or invalid %s ticket, prepare again", out.Stage)
		}
		opt.Ticket = ""
		return opt.Answer, nil
	}
	if opt.Hybrid {
		return out.askHybrid(ctx, root, opt, adaptive, exchange)
	}
	if opt.Markdown {
		return out.askMarkdown(ctx, root, opt.ExpectedSources, adaptive, opt.Ticket != "", exchange)
	}
	scope, err = openQuestions(ctx, root, opt.WithLinks, true)
	if err != nil {
		return out, err
	}
	out.Snapshot = scope.snapshot()
	v := scope[0].view
	if opt.Queries == nil {
		if scope.empty() {
			if opt.Ticket != "" {
				return out, fmt.Errorf("stale ask ticket, prepare again")
			}
			return out.insufficient("no_current_knowledge"), nil
		}
		input := map[string]any{"stage": out.Stage, "question": opt.Query, "budget": opt.Budget, "catalog": scope.catalog()}
		if languages := scope.sourceLanguages(); len(languages) > 0 {
			input["source_languages"] = languages
		}
		raw, err := exchange(input)
		if err != nil || out.Task != nil {
			return out, err
		}
		out.Queries, err = ParseQueries(raw)
		if err != nil {
			return out, err
		}
	} else {
		if err := checkQueries(opt.Queries); err != nil {
			return out, err
		}
		out.Queries = opt.Queries
	}
	out.Stage = "ask"
	var blocks []passage
	var omitted int
	plans := make([]passageSelection, len(scope))
	for i, w := range scope {
		via, e := w.view.retrievePassages(ctx, w.member.Path, opt.Query)
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if e != nil {
			via = "offline"
		}
		if !opt.WithLinks {
			out.Retrieval = via
			v.prepareReviewHints()
		}
		plans[i] = w.view.preparePassages(out.Queries)
	}
	if adaptive {
		opt.Budget = scope.askBudget(plans, len(out.Queries))
		out.Budget = opt.Budget
	}
	// Supplement each workspace independently, inside the original plan's
	// budget. Keep Queries unchanged for the final ticket replay.
	for i, w := range scope {
		for _, term := range w.view.supplementPlan(opt.Query, out.Queries, &plans[i]) {
			if !slices.Contains(out.SourceTerms, term) {
				out.SourceTerms = append(out.SourceTerms, term)
			}
		}
	}
	if opt.WithLinks {
		out.Retrieval = "linked"
		blocks, out.Tokens, omitted = scope.selectLinked(plans, opt.Budget)
	} else {
		var tokens int
		blocks, tokens, omitted = plans[0].selectPassages(opt.Budget)
		hints, out.Tokens = v.inferenceHints(blocks, tokens, opt.Budget)
		// A full block selection can leave no room to identify a reviewed
		// conclusion. Trade trailing context only if this yields a complete proof.
		if omitted > 0 && len(hints) == 0 && len(v.reviewHints) > 0 {
			shorter, cost, skipped := plans[0].selectPassages(opt.Budget - opt.Budget/6)
			if extra, total := v.inferenceHints(shorter, cost, opt.Budget); len(extra) > 0 {
				blocks, omitted, hints, out.Tokens = shorter, skipped, extra, total
			}
		}
	}
	out.Included, out.Omitted = len(blocks), omitted
	if len(blocks) == 0 {
		if opt.Ticket != "" {
			return out, fmt.Errorf("stale ask ticket, prepare again")
		}
		if omitted > 0 {
			return out.insufficient("budget_too_small"), nil
		}
		return out.insufficient("no_matching_blocks"), nil
	}
	if err := scope.verify(blocks); err != nil {
		return AskResult{}, err
	}
	input := map[string]any{"stage": out.Stage, "question": opt.Query, "budget": opt.Budget, "queries": out.Queries, "sources": blocks, "omitted_blocks": omitted}
	for _, h := range hints {
		key := "reviewed"
		if h.Kind == "inferred" {
			key = "inferred"
		}
		list, _ := input[key].([]inferenceHint)
		input[key] = append(list, h)
	}
	raw, err := exchange(input)
	if err != nil || out.Task != nil {
		return out, err
	}
	if generate != nil {
		current, err := openQuestions(ctx, root, opt.WithLinks, false)
		if err != nil {
			return AskResult{}, err
		}
		if current.snapshot() != out.Snapshot {
			return AskResult{}, fmt.Errorf("knowledge changed during generation, ask again")
		}
	}
	result, err := out.verify(raw, blocks, hints)
	if err == nil && opt.Refine {
		captureRefinements(ctx, root, &result)
	}
	return result, err
}

func (out AskResult) insufficient(reason string) AskResult {
	out.Status = "insufficient"
	out.Reason = reason
	return out
}

type askCitation struct {
	Source int    `json:"source"`
	Quote  string `json:"quote"`
}
type askClaim struct {
	Text      string
	Citations []askCitation
	inference string
	kind      string
}

func askSchema(stage string, hints []inferenceHint) string {
	for _, h := range hints {
		if h.Kind != "inferred" {
			return "ask-reviewed"
		}
	}
	if len(hints) > 0 {
		return "ask-inferred"
	}
	return stage
}

func (out AskResult) verify(data []byte, blocks []passage, hints []inferenceHint) (AskResult, error) {
	status, claims, err := parseAnswer(data, hints)
	if err != nil {
		return AskResult{}, err
	}
	return out.ground(status, claims, blocks)
}

func parseAnswer(data []byte, hints []inferenceHint) (string, []askClaim, error) {
	var reply struct {
		Status     string
		Claims     []askClaim
		Inferences []string `json:"inference_ids"`
		Reviews    []string `json:"review_ids"`
	}
	if err := validate(askSchema("ask", hints)+".response", data, &reply); err != nil {
		return "", nil, err
	}
	// The model selects a reviewed conclusion by ID. Its wording, label and
	// complete set of citations are always supplied by the accepted graph.
	available := map[string]inferenceHint{}
	for _, h := range hints {
		available[h.ID] = h
	}
	for i, ids := range [][]string{reply.Inferences, reply.Reviews} {
		for _, id := range ids {
			h, ok := available[id]
			if !ok || (i == 0) != (h.Kind == "inferred") {
				return "", nil, fmt.Errorf("unknown, misplaced or repeated review %q", id)
			}
			delete(available, id)
			reply.Claims = append(reply.Claims, askClaim{Text: h.Statement, Citations: h.citations, inference: id, kind: h.Kind})
		}
	}
	if (reply.Status == "insufficient") != (len(reply.Claims) == 0) {
		return "", nil, fmt.Errorf("expected cited claims or an insufficient answer with no claims")
	}
	return reply.Status, reply.Claims, nil
}

func (out AskResult) ground(status string, claims []askClaim, blocks []passage) (AskResult, error) {
	if len(claims) == 0 {
		return out.insufficient("unsupported"), nil
	}
	out.Status = status
	var answer strings.Builder
	type ref struct {
		block int
		quote string
	}
	refs := map[ref]int{}
	for i, c := range claims {
		if blank(c.Text) || len(c.Citations) == 0 || strings.IndexFunc(c.Text, unicode.IsControl) >= 0 {
			return AskResult{}, fmt.Errorf("claim %d requires plain text and citations", i+1)
		}
		if i > 0 {
			answer.WriteString("\n\n")
		}
		claim := Claim{Text: c.Text}
		if c.inference != "" {
			claim.Kind = c.kind
			if c.kind == "inferred" {
				claim.InferenceID = c.inference
			} else {
				claim.ReviewID = c.inference
			}
			answer.WriteString("[" + c.kind + "] ")
		}
		answer.WriteString(plain(c.Text))
		used := map[int]bool{}
		for _, citation := range c.Citations {
			n, quote := citation.Source, citation.Quote
			if n < 1 || n > len(blocks) || blank(quote) {
				return AskResult{}, fmt.Errorf("invalid source or empty quotation in claim %d", i+1)
			}
			b := blocks[n-1]
			pos := strings.Index(b.Text, quote)
			if pos < 0 || pos != strings.LastIndex(b.Text, quote) {
				return AskResult{}, fmt.Errorf("claim %d needs an exact, unique quotation in source %d", i+1, n)
			}
			key := ref{n, quote}
			if refs[key] == 0 {
				refs[key] = len(out.Sources) + 1
				start := b.start + pos
				out.Sources = append(out.Sources, AnswerSource{
					Workspace: b.Workspace, WorkspaceID: b.WorkspaceID, Draft: b.Draft, Number: refs[key], Document: b.Document, Revision: b.revision, SHA: b.sha,
					Section: b.Section, Path: b.path, Block: b.Block, Fragment: b.fragment, Page: b.page,
					Start: start, End: start + len(quote), Quote: quote,
				})
			}
			id := refs[key]
			if used[id] {
				continue
			}
			used[id] = true
			claim.Sources = append(claim.Sources, id)
			fmt.Fprintf(&answer, " [%d]", id)
		}
		out.Claims = append(out.Claims, claim)
	}
	answer.WriteString("\n")
	for _, s := range out.Sources {
		if s.WorkspaceID != "" {
			fmt.Fprintf(&answer, "\n- [%d] %s (%s) · %s · r%d · #%d · %s “%s”", s.Number, plain(s.Workspace), s.WorkspaceID, plain(s.Document), s.Revision, s.Block, s.Path, plain(s.Quote))
			continue
		}
		fmt.Fprintf(&answer, "\n- [%d] [%s · r%d · #%d](%s) “%s”", s.Number, plain(s.Document), s.Revision, s.Block, s.Path, plain(s.Quote))
	}
	out.Answer = answer.String()
	return out, nil
}

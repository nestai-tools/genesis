package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	schemas "github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/skills"
)

type AskOptions struct {
	Settings
	Query   string
	Budget  int
	Ticket  string
	Answer  json.RawMessage
	Queries []string // repeat the original plan only when submitting the final answer
}

type AskResult struct {
	Status   string         `json:"status"`
	Stage    string         `json:"stage"`
	Snapshot string         `json:"snapshot_sha256"`
	Query    string         `json:"query"`
	Queries  []string       `json:"queries,omitempty"`
	Budget   int            `json:"budget"`
	Tokens   int            `json:"estimated_tokens"`
	Included int            `json:"included_blocks"`
	Omitted  int            `json:"omitted_blocks"`
	Task     *Task          `json:"task,omitempty"`
	Answer   string         `json:"answer,omitempty"`
	Claims   []Claim        `json:"claims,omitempty"`
	Sources  []AnswerSource `json:"sources,omitempty"`
	Reason   string         `json:"reason,omitempty"`
}

type Claim struct {
	Text    string `json:"text"`
	Sources []int  `json:"sources"`
}

type AnswerSource struct {
	Number   int    `json:"number"`
	Document string `json:"document_id"`
	Revision int    `json:"revision"`
	SHA      string `json:"source_sha256"`
	Section  string `json:"section"`
	Path     string `json:"path"`
	Block    int    `json:"block"`
	Fragment int    `json:"fragment"`
	Start    int    `json:"start_byte"`
	End      int    `json:"end_byte"`
	Quote    string `json:"quote"`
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
	if opt.Budget == 0 {
		opt.Budget = 12000
	}
	v, err := readView(ctx, root, make(map[string][]passage))
	if err != nil {
		return out, err
	}
	out = AskResult{Status: "pending", Stage: "ask-plan", Snapshot: v.Snapshot, Query: opt.Query, Budget: opt.Budget}
	skill, err := skills.Instructions("genesis-ask")
	if err != nil {
		return out, err
	}
	_, instructions, ok := strings.Cut(skill, "## Model instructions")
	if !ok {
		return out, fmt.Errorf("missing ask instructions")
	}
	exchange := func(input any) (json.RawMessage, error) {
		schema, err := schemas.Response(out.Stage)
		if err != nil {
			return nil, err
		}
		r := run{Settings: opt.Settings, Stage: out.Stage, SkillSHA: digest([]byte(skill)), SchemaSHA: digest(schema)}
		task, err := makeTask(input, r, schema, instructions, v.Snapshot)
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
	if opt.Queries == nil {
		if len(v.passages) == 0 {
			if opt.Ticket != "" {
				return out, fmt.Errorf("stale ask ticket, prepare again")
			}
			return out.insufficient("no_current_knowledge"), nil
		}
		raw, err := exchange(map[string]any{"stage": out.Stage, "question": opt.Query, "budget": opt.Budget, "catalog": v.catalogLabels()})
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
	blocks, tokens, omitted := v.selectPassages(out.Queries, opt.Budget)
	out.Included, out.Tokens, out.Omitted = len(blocks), tokens, omitted
	if len(blocks) == 0 {
		if opt.Ticket != "" {
			return out, fmt.Errorf("stale ask ticket, prepare again")
		}
		if omitted > 0 {
			return out.insufficient("budget_too_small"), nil
		}
		return out.insufficient("no_matching_blocks"), nil
	}
	raw, err := exchange(map[string]any{"stage": out.Stage, "question": opt.Query, "budget": opt.Budget, "queries": out.Queries, "sources": blocks, "omitted_blocks": omitted})
	if err != nil || out.Task != nil {
		return out, err
	}
	if generate != nil {
		current, err := KnowledgeView(ctx, root)
		if err != nil {
			return AskResult{}, err
		}
		if current.Snapshot != v.Snapshot {
			return AskResult{}, fmt.Errorf("knowledge changed during generation, ask again")
		}
	}
	return out.verify(raw, blocks)
}

func (out AskResult) insufficient(reason string) AskResult {
	out.Status = "insufficient"
	out.Reason = reason
	return out
}

func (out AskResult) verify(data []byte, blocks []passage) (AskResult, error) {
	var reply struct {
		Status string
		Claims []struct {
			Text      string
			Citations []struct {
				Source int
				Quote  string
			}
		}
	}
	if err := validate("ask.response", data, &reply); err != nil {
		return AskResult{}, err
	}
	if (reply.Status == "insufficient") != (len(reply.Claims) == 0) {
		return AskResult{}, fmt.Errorf("expected cited claims or an insufficient answer with no claims")
	}
	if len(reply.Claims) == 0 {
		return out.insufficient("unsupported"), nil
	}
	out.Status = reply.Status
	var answer strings.Builder
	type ref struct {
		block int
		quote string
	}
	refs := map[ref]int{}
	for i, c := range reply.Claims {
		if blank(c.Text) || len(c.Citations) == 0 || strings.IndexFunc(c.Text, unicode.IsControl) >= 0 {
			return AskResult{}, fmt.Errorf("claim %d requires plain text and citations", i+1)
		}
		if i > 0 {
			answer.WriteString("\n\n")
		}
		claim := Claim{Text: c.Text}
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
					Number: refs[key], Document: b.Document, Revision: b.revision, SHA: b.sha,
					Section: b.Section, Path: b.path, Block: b.Block, Fragment: b.fragment,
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
		fmt.Fprintf(&answer, "\n- [%d] [%s · r%d · #%d](%s) “%s”", s.Number, plain(s.Document), s.Revision, s.Block, s.Path, plain(s.Quote))
	}
	out.Answer = answer.String()
	return out, nil
}

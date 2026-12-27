package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// HybridPlan is data, never an executable query. The same contract is used
// by the provider, CLI replay, and the action API.
type HybridPlan struct {
	Queries       []string `json:"queries"`
	GraphTerms    []string `json:"graph_terms"`
	Depth         int      `json:"depth"`
	MarkdownTerms []string `json:"markdown_terms"`
	Neighbors     int      `json:"neighbors"`
}

func ParseHybridPlan(data []byte) (*HybridPlan, error) {
	var p HybridPlan
	if err := validate("ask-hybrid-plan.response", data, &p); err != nil {
		return nil, err
	}
	return &p, p.check()
}

func (p HybridPlan) check() error {
	if len(p.Queries) == 0 || len(p.Queries) > 8 || len(p.GraphTerms) > 6 || len(p.MarkdownTerms) > 6 ||
		p.Depth < 1 || p.Depth > 2 || p.Neighbors < 0 || p.Neighbors > 2 {
		return errors.New("invalid hybrid search bounds")
	}
	for _, terms := range [][]string{p.Queries, p.GraphTerms, p.MarkdownTerms} {
		if len(terms) > 0 {
			if err := checkQueries(terms); err != nil {
				return err
			}
		}
		for _, q := range terms {
			if len(q) > 256 || !utf8.ValidString(q) || strings.ContainsFunc(q, unicode.IsControl) {
				return errors.New("expected short, single-line hybrid search terms")
			}
		}
	}
	return nil
}

// Probe evenly spaced FTS rows. Only the resulting language codes leave the
// workspace during planning, never titles or unverified strings from SQLite.
func (m mdSnapshot) languages(ctx context.Context) ([]string, error) {
	if len(m.entries) == 0 {
		return nil, nil
	}
	rows, err := m.db.QueryContext(ctx, `WITH RECURSIVE n(i) AS (SELECT 0 UNION ALL SELECT i+1 FROM n WHERE i<31),
      sizes AS (SELECT document,max(number) AS total FROM blocks GROUP BY document)
      SELECT b.document,substr(f.body,1,4096/min(32,s.total)) FROM sizes s JOIN n ON i<s.total
      JOIN blocks b ON b.document=s.document AND b.number=1+(2*i+1)*s.total/(2*min(32,s.total))
      JOIN block_fts f ON f.rowid=b.id ORDER BY b.document,b.number`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	codes := map[string]bool{}
	var doc string
	var blocks []string
	finish := func() {
		if code := sampleLanguage(blocks); code != "" {
			codes[code] = true
		}
	}
	for rows.Next() {
		var id, text string
		if err := rows.Scan(&id, &text); err != nil {
			return nil, err
		}
		if doc != id {
			finish()
			doc, blocks = id, blocks[:0]
		}
		blocks = append(blocks, text)
	}
	finish()
	return slices.Sorted(maps.Keys(codes)), rows.Err()
}

func (out *AskResult) askHybrid(ctx context.Context, root string, opt AskOptions, adaptive bool, exchange func(any) (json.RawMessage, error)) (AskResult, error) {
	if len(out.Query) > 16384 || strings.ContainsRune(out.Query, 0) {
		return AskResult{}, errors.New("expected a question up to 16384 bytes")
	}
	plan := opt.HybridPlan
	if plan == nil {
		var languages []string
		var count int
		err := withMarkdown(ctx, root, opt.ExpectedSources, func(m mdSnapshot) error {
			out.Snapshot, count = m.structure, len(m.entries)
			var err error
			languages, err = m.languages(ctx)
			return err
		})
		if err != nil {
			return AskResult{}, err
		}
		if count == 0 {
			if opt.Ticket != "" {
				return AskResult{}, errors.New("stale hybrid ticket, prepare again")
			}
			out.Stage = "ask"
			out.Retrieval = "markdown"
			out.GraphStatus = "skipped"
			return out.insufficient("no_matching_blocks"), nil
		}
		raw, err := exchange(map[string]any{"stage": out.Stage, "mode": "hybrid", "question": out.Query, "source_languages": languages, "documents": count, "budget": out.Budget})
		if err != nil || out.Task != nil {
			return *out, err
		}
		plan, err = ParseHybridPlan(raw)
		if err != nil {
			return AskResult{}, fmt.Errorf("invalid hybrid plan: %w", err)
		}
	} else if err := plan.check(); err != nil {
		return AskResult{}, err
	}
	out.HybridPlan = plan
	out.Stage = "ask"
	out.Queries = plan.Queries
	selection, err := out.hybridPassages(ctx, root, opt.ExpectedSources)
	if err != nil {
		return AskResult{}, err
	}
	if adaptive {
		out.Budget = questionScope{{}}.askBudget([]passageSelection{selection}, len(plan.Queries)+len(plan.MarkdownTerms))
	}
	return out.answerMarkdown(ctx, root, opt.ExpectedSources, opt.HybridPlan != nil, selection, exchange)
}

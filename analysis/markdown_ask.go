package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

// askMarkdown prepares one explicit answer request from verified Markdown blocks.
// No analysis step uses this search or sends these results to a provider.
func (out *AskResult) askMarkdown(ctx context.Context, root, expected string, adaptive, submitting bool, exchange func(any) (json.RawMessage, error)) (AskResult, error) {
	out.Stage, out.Retrieval = "ask", "markdown"
	result, candidates, err := markdownPassages(ctx, root, out.Query, 64, expected)
	if err != nil {
		return AskResult{}, err
	}
	out.Snapshot = result.Snapshot
	selection := passageSelection{queues: [][]passage{candidates}}
	if adaptive {
		out.Budget = questionScope{{}}.askBudget([]passageSelection{selection}, len(markdownTerms(out.Query)))
	}
	return out.answerMarkdown(ctx, root, expected, submitting, selection, exchange)
}

func (out *AskResult) answerMarkdown(ctx context.Context, root, expected string, submitting bool, selection passageSelection, exchange func(any) (json.RawMessage, error)) (AskResult, error) {
	blocks, tokens, omitted := selection.selectPassages(out.Budget)
	out.Included, out.Tokens, out.Omitted = len(blocks), tokens, omitted
	if out.GraphStatus == "used" {
		for _, b := range blocks {
			if out.graphVia[blockID{b.Document, b.Block}] {
				out.GraphBlocks++
			}
		}
		out.graphVia = nil
		if out.GraphBlocks > 0 {
			out.Retrieval = "hybrid"
		} else {
			out.GraphStatus = "omitted"
			out.GraphCards = nil
		}
	}
	if len(blocks) == 0 {
		if submitting {
			return AskResult{}, fmt.Errorf("stale ask ticket, prepare again")
		}
		if omitted > 0 {
			return out.insufficient("budget_too_small"), nil
		}
		return out.insufficient("no_matching_blocks"), nil
	}
	// A background analysis may complete an unrelated document during a
	// question. Bind the ticket to the selected editions and the task data.
	var keys []string
	if out.HybridPlan != nil {
		keys = append(keys, out.Snapshot)
	}
	seen := map[string]bool{}
	for _, p := range blocks {
		out.Draft = out.Draft || p.Draft
		if !seen[p.Document] {
			seen[p.Document] = true
			keys = append(keys, p.structureSHA)
		}
	}
	out.Snapshot = digest([]byte(markdownFormat + "\x00ask\x00" + strings.Join(keys, "\x00")))
	input := map[string]any{"stage": out.Stage, "question": out.Query, "budget": out.Budget,
		"retrieval": out.Retrieval, "sources": blocks, "omitted_blocks": omitted}
	if out.HybridPlan != nil {
		input["plan"] = out.HybridPlan
		input["graph_status"] = out.GraphStatus
	}
	raw, err := exchange(input)
	if err != nil || out.Task != nil {
		return *out, err
	}
	// No workspace lock was held during the provider call. Recheck the
	// chosen sources, even if a replacement happens to have identical text.
	err = inspectLocked(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock) error {
		if expected != "" {
			docs, err := workspace.List(root, nil)
			if err != nil {
				return err
			}
			if markdownSourceSet(docs) != expected {
				return fmt.Errorf("Markdown source set changed during generation, ask again")
			}
		}
		for _, p := range blocks {
			if !seen[p.Document] {
				continue
			}
			delete(seen, p.Document)
			rev, _, extraction, err := workspace.LatestSource(dir, p.Document)
			if err != nil {
				return err
			}
			data, err := wire.Read(dir, fmt.Sprintf("projection-inputs/enhanced-document/%s/r%d/structure.gfb", p.Document, rev.Number))
			var st struct{ Run run }
			if err != nil || rev.Number != p.revision || rev.SHA256 != p.sha || digest(data) != p.structureSHA ||
				wire.Decode(data, &st) != nil || st.Run.ExtractionSHA != extraction {
				return fmt.Errorf("source changed during generation, ask again")
			}
		}
		return verifyPassages(root, blocks)
	})
	if err != nil {
		return AskResult{}, err
	}
	return out.verify(raw, blocks, nil)
}

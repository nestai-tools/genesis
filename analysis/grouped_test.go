package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nestai-tools/genesis/analysis"
)

const emptyGrouped = `{"artifacts":[],"evidence":[],"mentions":[],"assertions":[],"relations":[]}`

func onePerBlock(_ context.Context, t analysis.Task) (json.RawMessage, error) {
	_, raw, _ := strings.Cut(t.Prompt, "Input JSON\n")
	var in struct{ Blocks []analysis.InputBlock }
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return nil, err
	}
	var parts []string
	for _, b := range in.Blocks {
		parts = append(parts, fmt.Sprintf(`{"first":%d,"last":%d,"title":"Scene","kind":"scene","summary":"A meeting","topics":[],"continues":false}`, b.ID, b.ID))
	}
	return []byte(`{"document_type":"story","sections":[` + strings.Join(parts, ",") + `]}`), nil
}

func groupedReply(block int) json.RawMessage {
	return []byte(fmt.Sprintf(`{"evidence":[{"block":%d,"quote":"Alicja spotkała Kota."}],"artifacts":[{"key":"a","label":"Alicja","type":"Person","aliases":[],"description":"Bohaterka"}],"mentions":[{"artifact":"a","name":"Alicja","evidence":0}],"assertions":[{"subject":"a","predicate":"spotkała","value":"Kota","evidence":0}],"relations":[]}`, block))
}

func TestAdaptiveResumesLegacyAndSplitChildren(t *testing.T) {
	root := sample(t, strings.TrimSpace(strings.Repeat(example+"\n\n", 5)))
	ctx := t.Context()
	opt := analysis.Options{ID: "book", Settings: analysis.Settings{Provider: "host"}}
	if _, err := analysis.Analyze(ctx, root, opt, onePerBlock); err != nil {
		t.Fatal(err)
	}
	opt.Stage = "knowledge"
	stop := errors.New("stop")
	old := 0
	_, err := analysis.Analyze(ctx, root, opt, func(context.Context, analysis.Task) (json.RawMessage, error) {
		old++
		if old == 1 {
			return []byte(knowledge), nil
		}
		return nil, stop
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
	var task analysis.TaskProgress
	ctx = analysis.WithProgress(ctx, func(p analysis.Progress) {
		if p.Stage == "analyze.knowledge" {
			task = p.Tasks[0]
		}
	})
	options := analysis.ProcessOptions{}
	calls := []int{}
	resume := false
	model := func(ctx context.Context, t analysis.Task) (json.RawMessage, error) {
		if !strings.Contains(string(t.Schema), `"evidence"`) {
			return workflowModel(ctx, t)
		}
		_, raw, _ := strings.Cut(t.Prompt, "Input JSON\n")
		var in struct {
			Sections []any
			Blocks   []analysis.InputBlock
		}
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			return nil, err
		}
		id := in.Blocks[0].ID
		calls = append(calls, id)
		if len(in.Sections) == 4 {
			if len(calls) == 2 && !strings.Contains(t.Prompt, "unique verbatim quote in block 2") {
				return nil, errors.New("validation feedback missing")
			}
			return []byte(strings.Replace(string(groupedReply(2)), "spotkała", "poznała", 1)), nil
		}
		if len(in.Sections) != 2 {
			return nil, fmt.Errorf("unexpected sections %d", len(in.Sections))
		}
		if id == 4 && !resume {
			return nil, stop
		}
		if id == 2 {
			return groupedReply(2), nil
		}
		return []byte(emptyGrouped), nil
	}
	if _, err := analysis.Process(ctx, root, options, model); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	if !slices.Equal(calls, []int{2, 2, 2, 4}) || task.Cells != "cx" || task.Retries != 1 || task.Splits != 1 || task.Reused != 1 {
		t.Fatal(calls, task)
	}
	resume = true
	// Explicit limits and adaptive mode must reuse the default checkpoints.
	options.BatchSections = 4
	options.BatchBytes = 16000
	options.AdaptiveBatching = true
	options.Workers = 3
	calls = nil
	result, err := analysis.Process(ctx, root, options, model)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(calls, []int{4}) || task.Cells != "cd" || task.Done != 2 || task.Reused != 1 || !task.Finished {
		t.Fatal(calls, task)
	}
	if task.Extracted != result.State.Extracted || task.Extracted != (analysis.Counts{Artifacts: 3, Mentions: 3, Assertions: 2, Relations: 1, Evidence: 4}) {
		t.Fatal("legacy prefix or cached child counted incorrectly", task.Extracted, result.State.Extracted)
	}
	if result.Status != "complete" || result.State.Counts.Artifacts != 2 || result.State.Counts.Mentions != 3 || result.State.Counts.Assertions != 2 || result.State.Counts.Evidence != 4 {
		t.Fatal(result.State.Counts)
	}
}

func TestPoolAndOutOfOrderSnapshots(t *testing.T) {
	text := strings.TrimSpace(strings.Repeat(example+"\n\n", 8))
	root := sample(t, text)
	addText(t, root, "second", text)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var live, peak, started atomic.Int32
	var sparse bool
	var busy analysis.Progress
	barrier := make(chan struct{})
	ctx = analysis.WithProgress(ctx, func(p analysis.Progress) {
		if p.Stage != "analyze.knowledge" {
			return
		}
		total := 0
		for _, task := range p.Tasks {
			total += len(task.Active)
			if strings.Contains(task.Cells, "rd") {
				sparse = true
			}
		}
		if total == 3 && busy.Stage == "" {
			busy = p
		}
	})
	opt := analysis.ProcessOptions{BatchSections: 2, WorkflowOptions: analysis.WorkflowOptions{Workers: 3}}
	interrupt := errors.New("stop before review")
	_, err := analysis.Process(ctx, root, opt, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(string(task.Schema), "document_type") {
			return onePerBlock(ctx, task)
		}
		if !strings.Contains(string(task.Schema), `"evidence"`) {
			return nil, interrupt
		}
		n := live.Add(1)
		defer live.Add(-1)
		for old := peak.Load(); n > old; old = peak.Load() {
			if peak.CompareAndSwap(old, n) {
				break
			}
		}
		_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var in struct {
			Blocks   []analysis.InputBlock
			Sections []any
		}
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			return nil, err
		}
		if len(in.Sections) != 2 || len(in.Blocks) != 2 {
			return nil, errors.New("wrong section grouping")
		}
		if started.Add(1) == 3 {
			close(barrier)
		}
		select {
		case <-barrier:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if in.Blocks[0].ID == 1 {
			time.Sleep(50 * time.Millisecond)
		}
		return groupedReply(in.Blocks[0].ID), nil
	})
	if !errors.Is(err, interrupt) || peak.Load() != 3 || started.Load() != 8 || !sparse || busy.Workers != 3 {
		t.Fatal(err, peak.Load(), started.Load(), sparse, busy)
	}
	seen := map[int]bool{}
	for _, task := range busy.Tasks {
		for _, worker := range task.Active {
			seen[worker.ID] = true
			if task.Cells[worker.Batch-1] != 'r' {
				t.Fatal(task)
			}
		}
	}
	if len(seen) != 3 {
		t.Fatal(busy)
	}
}

func TestInvalidBatchOptions(t *testing.T) {
	root := sample(t, example)
	for _, opt := range []analysis.ProcessOptions{{BatchSections: 17}, {BatchBytes: 64001}, {BatchSections: -1}, {BatchBytes: -1}} {
		if _, err := analysis.Process(t.Context(), root, opt, workflowModel); err == nil {
			t.Fatal(opt)
		}
	}
	if _, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{AdaptiveBatching: true}, nil); err == nil {
		t.Fatal("agent cannot use provider batching")
	}
}

func TestDefaultReviewRechecksOnlyChainedChoice(t *testing.T) {
	root := sample(t, strings.TrimSpace(strings.Repeat(example+"\n\n", 3)))
	// Extract one artifact per section, then start review with default batching.
	_, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{BatchSections: 1, Until: "knowledge"}, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(string(task.Schema), "document_type") {
			return onePerBlock(ctx, task)
		}
		if strings.Contains(string(task.Schema), `"evidence"`) {
			_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
			var in struct{ Blocks []analysis.InputBlock }
			if err := json.Unmarshal([]byte(raw), &in); err != nil {
				return nil, err
			}
			return groupedReply(in.Blocks[0].ID), nil
		}
		return workflowModel(ctx, task)
	})
	if err != nil {
		t.Fatal(err)
	}
	opts := analysis.ProcessOptions{WorkflowOptions: analysis.WorkflowOptions{Workers: 3}}
	var checks atomic.Int32
	var review analysis.ReviewProgress
	var checked bool
	watch := analysis.WithProgress(t.Context(), func(p analysis.Progress) {
		if p.Stage == "knowledge.review" {
			review = p.Tasks[0].Review
			if task := p.MergeReview(); task != nil {
				if task.Retries != 0 || strings.Contains(task.Cells, "!") || task.Total != 2 || review.Rechecks != 1 {
					t.Errorf("merge check counted as retry: %+v", task)
				}
				checked = checked || task.Rechecked() == 1 && task.Cells == "dd"
			}
		}
	})
	result, err := analysis.Process(watch, root, opts, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
		if !strings.Contains(string(task.Schema), `"decisions"`) {
			return workflowModel(ctx, task)
		}
		var log analysis.DecisionLog
		if err := json.Unmarshal([]byte(raw), &log); err != nil {
			return nil, err
		}
		choose := func(m analysis.Match) analysis.Decision {
			return analysis.Decision{Incoming: m.Incoming, Target: m.Candidate, Confidence: "high", Reason: "Ten sam bohater."}
		}
		var decisions []analysis.Decision
		switch checks.Add(1) {
		case 1:
			if len(log.Matches) != 3 {
				return nil, fmt.Errorf("expected 3 possible pairs")
			}
			decisions = []analysis.Decision{choose(log.Matches[2]), choose(log.Matches[0])}
		case 2:
			if len(log.Matches) != 2 || !strings.Contains(task.Prompt, "eligible targets") {
				return nil, fmt.Errorf("expected one constrained second review")
			}
			decisions = []analysis.Decision{choose(log.Matches[0])}
		default:
			return nil, fmt.Errorf("unexpected repeated review")
		}
		return json.Marshal(map[string]any{"decisions": decisions})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !checked || review != (analysis.ReviewProgress{Candidates: 2, Reviewed: 2, Merges: 2, Rechecks: 1, Resolved: 2, RecheckWorkers: 3, Confirmed: 1}) {
		t.Fatal("reconciliation counted twice", review)
	}
	if result.Status != "complete" || checks.Load() != 2 || result.State.Counts.Artifacts != 1 || result.State.Counts.Mentions != 3 {
		t.Fatal(result.State.Counts, checks.Load())
	}
}

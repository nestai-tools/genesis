package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

type groupedInput struct {
	Document string
	Blocks   []analysis.InputBlock
	Table    *struct {
		First  int `json:"first_row"`
		Last   int `json:"last_row"`
		Header string
	} `json:"table_part"`
}

func decodeInput(task analysis.Task) (groupedInput, error) {
	var in groupedInput
	_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
	err := json.Unmarshal([]byte(raw), &in)
	return in, err
}

func TestBlockedResumeAndIsolation(t *testing.T) {
	root := sample(t, strings.TrimSpace(strings.Repeat(example+"\n\n", 3)))
	addText(t, root, "second", example)
	opt := analysis.ProcessOptions{BatchSections: 1, AdaptiveBatching: true, Crosscheck: "strict"}
	var calls []string
	resume := false
	model := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(string(task.Schema), "document_type") {
			return onePerBlock(ctx, task)
		}
		if !strings.Contains(string(task.Schema), `"evidence"`) {
			return workflowModel(ctx, task)
		}
		in, err := decodeInput(task)
		if err != nil {
			return nil, err
		}
		id := in.Blocks[0].ID
		calls = append(calls, fmt.Sprintf("%s%d", in.Document, id))
		if in.Document == "book" && !resume {
			switch id {
			case 1:
				return nil, context.DeadlineExceeded
			case 2:
				return []byte(`{"private":"not for the terminal"}`), nil
			}
		}
		return groupedReply(id), nil
	}
	res, err := analysis.Process(t.Context(), root, opt, model)
	if !errors.Is(err, analysis.ErrBlocked) || res.Status != "blocked" || !slices.Equal(calls, []string{"book1", "book2", "book3", "book1", "book2", "second1"}) {
		t.Fatal(err, res.Status, calls)
	}
	state, err := analysis.Status(t.Context(), root)
	if err != nil || state.Progress == nil || state.Progress.Phase != "blocked" || state.Next.Action != "analyze.knowledge" || len(state.Documents[0].Changes) != 0 || len(state.Documents[1].Changes) != 1 || state.Counts.Artifacts != 0 {
		t.Fatal(state, err)
	}
	if state.Extracted != (analysis.Counts{Artifacts: 2, Mentions: 2, Assertions: 2, Evidence: 2}) || state.Documents[0].Extracted.Artifacts != 1 || state.Documents[1].Extracted.Artifacts != 1 {
		t.Fatal("expected blocked and published parts once each", state.Extracted, state.Documents)
	}
	p := state.Progress.Tasks[0]
	if p.Cells != "bbd" || p.Done != 1 || p.Finished || p.Retries != 2 || len(p.Blocked) != 2 || p.Blocked[0].Block != 1 || p.Blocked[0].Attempts != 2 || p.Blocked[0].Reason != "provider timeout" || p.Blocked[1].Reason != "invalid response" || !state.Progress.Tasks[1].Finished {
		t.Fatal(state.Progress)
	}
	if strings.Contains(string(read(t, filepath.Join(root, ".genesis/progress.gfb"))), "private") {
		t.Fatal("diagnostic leaked model response")
	}
	resume = true
	calls = nil
	stop := errors.New("stop at crosscheck")
	_, err = analysis.Process(t.Context(), root, opt, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(string(task.Schema), `"findings"`) {
			return nil, stop
		}
		return model(ctx, task)
	})
	if !errors.Is(err, stop) || !slices.Equal(calls, []string{"book1", "book2"}) {
		t.Fatal(err, calls)
	}
}

func TestBlockedDoesNotCancelLiveSibling(t *testing.T) {
	root := sample(t, example)
	addText(t, root, "second", example)
	unblock := make(chan struct{})
	waiting := make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	ctx = analysis.WithProgress(ctx, func(p analysis.Progress) {
		if len(p.Tasks) > 0 && len(p.Tasks[0].Blocked) > 0 {
			select {
			case <-unblock:
			default:
				close(unblock)
			}
		}
	})
	opt := analysis.ProcessOptions{AdaptiveBatching: true, WorkflowOptions: analysis.WorkflowOptions{Workers: 2}}
	_, err := analysis.Process(ctx, root, opt, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(string(task.Schema), "document_type") {
			return onePerBlock(ctx, task)
		}
		in, err := decodeInput(task)
		if err != nil {
			return nil, err
		}
		if in.Document == "book" {
			select {
			case <-waiting:
				return nil, context.DeadlineExceeded
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		close(waiting)
		select {
		case <-unblock:
			return groupedReply(1), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	p, e := analysis.ReadProgress(root)
	if !errors.Is(err, analysis.ErrBlocked) || e != nil || p == nil || p.Phase != "blocked" || p.Tasks[1].Cells != "d" || !p.Tasks[1].Finished {
		t.Fatal(p, err, e)
	}
}

func TestTableWindowsRetryAndEvidence(t *testing.T) {
	var body strings.Builder
	body.WriteString("| Rok | Autor |\n| --- | --- |\n")
	for i := 1; i <= 50; i++ {
		fmt.Fprintf(&body, "| %d | Żuk%02d |\n", 1800+i, i)
	}
	text := strings.TrimSpace(body.String())
	root := sample(t, text)
	var combined strings.Builder
	var calls []int
	var progress analysis.TaskProgress
	var partial bool
	ctx := analysis.WithProgress(t.Context(), func(p analysis.Progress) {
		if p.Stage == "analyze.knowledge" {
			progress = p.Tasks[0]
			if progress.Done == 0 && progress.Extracted.Artifacts == 2 && progress.Extracted.Evidence == 2 {
				partial = true
			}
		}
	})
	opt := analysis.ProcessOptions{AdaptiveBatching: true}
	_, err := analysis.Process(ctx, root, opt, func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		if strings.Contains(string(task.Schema), "document_type") {
			return onePerBlock(ctx, task)
		}
		if !strings.Contains(string(task.Schema), `"evidence"`) {
			return workflowModel(ctx, task)
		}
		in, err := decodeInput(task)
		if err != nil {
			return nil, err
		}
		part := in.Table
		if part == nil || len(in.Blocks) != 1 || in.Blocks[0].ID != 1 || part.Last-part.First >= 24 || !strings.Contains(part.Header, "Rok") {
			return nil, fmt.Errorf("bad table window %+v", in)
		}
		calls = append(calls, part.First)
		if part.First == 49 && part.Last == 50 {
			return nil, context.DeadlineExceeded
		}
		if part.First != 49 || len(calls) == 4 {
			combined.WriteString(in.Blocks[0].Text)
		}
		if part.First == 49 && len(calls) == 4 {
			// A genuine quote from a neighboring slice must still fail validation.
			return []byte(strings.ReplaceAll(strings.ReplaceAll(string(groupedReply(1)), "Alicja spotkała Kota.", "Żuk01"), "Alicja", "Żuk01")), nil
		}
		if part.First == 49 && !strings.Contains(task.Prompt, "outside assigned rows") {
			return nil, errors.New("missing correction diagnostic")
		}
		name := fmt.Sprintf("Żuk%02d", part.First)
		reply := strings.ReplaceAll(string(groupedReply(1)), "Alicja spotkała Kota.", name)
		return []byte(strings.ReplaceAll(reply, "Alicja", name)), nil
	})
	if err != nil || !slices.Equal(calls, []int{1, 25, 49, 49, 50, 49}) || progress.Done != 1 || progress.Retries != 1 || progress.Splits != 2 {
		t.Fatal(err, calls, progress)
	}
	if !partial || progress.Extracted != (analysis.Counts{Artifacts: 4, Mentions: 4, Assertions: 4, Evidence: 4}) {
		t.Fatal("expected one citation per valid slice", partial, progress.Extracted)
	}
	if combined.String() != text {
		t.Fatal("table text changed", combined.String())
	}
	changes, _ := filepath.Glob(filepath.Join(root, "knowledge/changes/*.gfb"))
	if len(changes) != 1 {
		t.Fatal(changes)
	}
	var proposal struct {
		Evidence []struct {
			Quote string
			Start int `json:"start_byte"`
			End   int `json:"end_byte"`
		}
	}
	if err := wire.Unmarshal(read(t, changes[0]), &proposal); err != nil {
		t.Fatal(err)
	}
	if len(proposal.Evidence) != 4 {
		t.Fatal(proposal)
	}
	last := -1
	for _, e := range proposal.Evidence {
		if e.Start <= last || e.End > len(text) || text[e.Start:e.End] != e.Quote {
			t.Fatal(e)
		}
		last = e.Start
	}
}

package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

func hybridFixture(t *testing.T, dir string, count int) (*session, []hybridPart) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	src := &source{dir: root, id: "example"}
	var parts []hybridPart
	for i := 1; i <= count; i++ {
		text := fmt.Sprintf("Pole %d", i)
		src.fragments = append(src.fragments, workspace.SourceFragment{Text: text})
		src.blocks = append(src.blocks, block{ID: i, Fragment: i, End: len(text)})
		parts = append(parts, hybridPart{section: section{First: i, Last: i, Title: text, Kind: "prose", Summary: text}, review: true})
	}
	job, err := src.newSession(Options{Stage: "structure"}, ProcessOptions{}, true)
	if err != nil {
		t.Fatal(err)
	}
	return job, parts
}

func hybridRequest(task Task) ([]InputBlock, error) {
	_, payload, ok := strings.Cut(task.Prompt, "Input JSON\n")
	if !ok {
		return nil, errors.New("missing input")
	}
	var in input
	if err := json.Unmarshal([]byte(payload), &in); err != nil {
		return nil, err
	}
	return in.Blocks, nil
}

func hybridAnswer(blocks []InputBlock) (json.RawMessage, error) {
	var sections []map[string]any
	for _, b := range blocks {
		sections = append(sections, map[string]any{"first": b.ID, "last": b.ID, "continues": false, "kind": "prose", "title": b.Text, "summary": "Opis", "topics": []string{},
			"layout": []layoutItem{{Block: b.ID, Kind: "heading", Label: b.Text}}})
	}
	return json.Marshal(map[string]any{"document_type": "Test", "sections": sections})
}

func TestHybridFiveHundredReviews(t *testing.T) {
	dir := t.TempDir()
	var calls atomic.Int32
	model := func(ctx context.Context, task Task) (json.RawMessage, error) {
		calls.Add(1)
		blocks, err := hybridRequest(task)
		if err != nil {
			return nil, err
		}
		if len(blocks) > 12 || len(blocks) == 0 {
			return nil, fmt.Errorf("batch size %d", len(blocks))
		}
		for _, b := range blocks {
			if b.ID%2 == 0 {
				return nil, fmt.Errorf("local block %d in request", b.ID)
			}
		}
		return hybridAnswer(blocks)
	}
	for i := 0; i < 2; i++ {
		job, parts := hybridFixture(t, dir, 1000)
		for j := 1; j < len(parts); j += 2 {
			parts[j].review = false
		}
		if used, err := job.reviewHybrid(t.Context(), model, doclingDocument{}, parts); err != nil || !used {
			t.Fatal(used, err)
		}
		if got := calls.Load(); got != 42 {
			t.Fatalf("pass %d: %d calls for 500 independent reviews", i, got)
		}
		if len(job.run.Batches) != 500+42 {
			t.Fatalf("expected 500 local sections and 42 group digests, got %d", len(job.run.Batches))
		}
		if len(job.structure.Sections) != 1000 {
			t.Fatal("missing sections")
		}
		for j, sec := range job.structure.Sections {
			if sec.First != j+1 || sec.Last != j+1 || sec.Title != fmt.Sprintf("Pole %d", j/2*2+1) {
				t.Fatalf("source ordering or heading error at %d: %+v", j, sec)
			}
		}
	}
	t.Log("500 reviews, 42 requests, 0 further requests after replay")
}

func TestHybridResumeSingleBlockPrefix(t *testing.T) {
	dir := t.TempDir()
	job, parts := hybridFixture(t, dir, 7)
	if err := job.dir.MkdirAll(".genesis/analysis", 0700); err != nil {
		t.Fatal(err)
	}
	// Produce the former chain of two isolated requests with an intervening
	// local section inheriting the first heading.
	previous := *job.run
	for _, id := range []int{1, 3} {
		blocks := job.inputBlocks(job.blocks[id-1 : id])
		task, err := makeTask(input{Document: job.id, Format: job.rev.Format, Blocks: blocks}, previous, job.schema,
			job.instructions+"\nThis is one isolated, ambiguous fragment. Do not continue a preceding section.", "")
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := hybridAnswer(blocks)
		frame, err := wire.Frame(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := workspace.Publish(job.dir, ".genesis/analysis/"+task.Ticket+".gfb", frame, true); err != nil {
			t.Fatal(err)
		}
		previous.Batches = append(previous.Batches, digest(append([]byte(task.Ticket), frame...)))
		if id == 1 {
			local := parts[1].section
			local.Title, local.Topics = "Pole 1", []string{"Pole 1"}
			data, _ := json.Marshal(local)
			previous.Batches = append(previous.Batches, digest(data))
		}
	}
	parts[1].review = false
	parts[4].review = false
	count := 0
	model := func(_ context.Context, task Task) (json.RawMessage, error) {
		count++
		blocks, err := hybridRequest(task)
		if err != nil {
			return nil, err
		}
		if len(blocks) != 3 || blocks[0].ID != 4 || blocks[1].ID != 6 || blocks[2].ID != 7 {
			return nil, fmt.Errorf("expected only missing IDs, got %v", blocks)
		}
		return hybridAnswer(blocks)
	}
	if _, err := job.reviewHybrid(t.Context(), model, doclingDocument{}, parts); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if len(job.structure.Sections) != 7 || job.structure.Sections[4].Title != "Pole 4" {
		t.Fatal(job.structure.Sections)
	}
}

func TestHybridSplitAndStop(t *testing.T) {
	dir := t.TempDir()
	var requests []int
	model := func(_ context.Context, task Task) (json.RawMessage, error) {
		blocks, err := hybridRequest(task)
		if err != nil {
			return nil, err
		}
		requests = append(requests, blocks[0].ID)
		if len(blocks) > 2 {
			return hybridAnswer(blocks[:1])
		}
		if blocks[0].ID == 3 && len(requests) == 4 {
			return nil, context.Canceled
		}
		return hybridAnswer(blocks)
	}
	for pass := 0; pass < 3; pass++ {
		job, parts := hybridFixture(t, dir, 4)
		_, err := job.reviewHybrid(t.Context(), model, doclingDocument{}, parts)
		if pass == 0 {
			if !errors.Is(err, context.Canceled) || len(job.structure.Sections) != 0 {
				t.Fatal("partial publication", err)
			}
		} else if err != nil || len(job.structure.Sections) != 4 {
			t.Fatal(err)
		}
	}
	if got := fmt.Sprint(requests); got != "[1 1 1 3 3]" {
		t.Fatal("unexpected retries or lost checkpoint", got)
	}
}

func TestHybridIndependentBlockValidation(t *testing.T) {
	job, parts := hybridFixture(t, t.TempDir(), 3)
	group := hybridGroup{&parts[0], &parts[2]}
	blocks := job.inputBlocks(job.blocks)
	for _, bad := range [][]InputBlock{{blocks[0], blocks[0]}, {blocks[2], blocks[0]}, {blocks[0], blocks[1]}, {blocks[0], {ID: 3, Text: "Pole 1"}}} {
		raw, _ := hybridAnswer(bad)
		if err := job.acceptHybrid(group, "test", raw); err == nil || parts[0].batch != nil || parts[2].batch != nil {
			t.Fatal("accepted invalid answer", bad)
		}
	}
	for i := range job.fragments {
		job.fragments[i].Text = strings.Repeat("<", 1100)
		job.blocks[i].End = 1100
	}
	groups, err := job.hybridGroups(parts)
	if err != nil || len(groups) != 3 {
		t.Fatal("escaped input exceeded budget", len(groups), err)
	}
}

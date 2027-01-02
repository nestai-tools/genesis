package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
)

// These limits bound both the number of output sections and the encoded input.
// A single oversized source block keeps its original address and text.
const hybridReviewLimit = 12
const hybridReviewBytes = 12000

const hybridInstructions = `Review only the supplied independent, possibly nonadjacent blocks of a document.
Return exactly one section per supplied block, in input order. For each, first = last = its original id and continues = false. Never fill gaps, merge blocks or use one block to describe another.
Use a concise title, kind, brief factual summary and specific topics for that block. Distinguish real headings from emphasis, fields, groups, diagrams and tables. Preserve nested structure within the block in layout. Use [] for ordinary text. Every layout item must cite the same block id. Copy each short label literally from that block, preserving whitespace. Start depth at 0 per block and increase by at most 1, up to 8. Omit unsupported labels.`

type hybridGroup []*hybridPart

// Shared across the validated members of a single provider reply. Record the
// digest once, at the first source position, even for nonadjacent blocks.
type hybridBatch struct {
	first int
	proof string
}

func (s *session) hybridGroups(parts []hybridPart) ([]hybridGroup, error) {
	var groups []hybridGroup
	size := 0
	for i := range parts {
		part := &parts[i]
		if !part.review {
			continue
		}
		raw, err := json.Marshal(s.inputBlocks(s.blocks[part.First-1 : part.Last])[0])
		if err != nil {
			return nil, err
		}
		if len(groups) == 0 || len(groups[len(groups)-1]) == hybridReviewLimit || size+len(raw)+1 > hybridReviewBytes {
			groups = append(groups, nil)
			size = 1
		}
		j := len(groups) - 1
		groups[j] = append(groups[j], part)
		size += len(raw) + 1
	}
	return groups, nil
}

// The normal structure validator expects a contiguous interval. Here each
// requested ID is its own interval. Validate the entire reply before making
// any decision visible to the assembler or the checkpoint store.
func (s *session) acceptHybrid(group hybridGroup, ticket string, raw []byte) error {
	answer, err := checkedResponse("structure", raw)
	if err != nil {
		return err
	}
	var reply struct {
		DocumentType string `json:"document_type"`
		Sections     []struct {
			section
			Continues bool `json:"continues"`
		} `json:"sections"`
	}
	if err := wire.Decode(answer, &reply); err != nil {
		return err
	}
	if blank(reply.DocumentType) || len(reply.Sections) != len(group) {
		return validationIssue("return a document type and exactly one section per supplied ID")
	}
	for i, sec := range reply.Sections {
		id := group[i].First
		if sec.First != id || sec.Last != id || sec.Continues {
			return validationIssue(fmt.Sprintf("section %d must cover only block %d with continues=false", i+1, id))
		}
		if blank(sec.Title, sec.Kind, sec.Summary) || blank(sec.Topics...) {
			return validationIssue(fmt.Sprintf("empty section metadata at block %d", id))
		}
		if err := sec.validateLayout(s.source); err != nil {
			return err
		}
	}
	batch := &hybridBatch{first: group[0].First, proof: digest(append([]byte(ticket), answer...))}
	for i, part := range group {
		part.section = reply.Sections[i].section
		part.batch = batch
	}
	return nil
}

// The former one-block requests were chained to the previous result, including
// locally assembled sections. Recreate that exact prefix until the first miss.
// Never ask the provider for a legacy request.
func (s *session) priorHybrid(part *hybridPart) (bool, error) {
	in := input{Document: s.id, Format: s.rev.Format, Blocks: s.inputBlocks(s.blocks[part.First-1 : part.Last])}
	task, err := makeTask(in, *s.run, s.schema, s.instructions+"\nThis is one isolated, ambiguous fragment. Do not continue a preceding section.", "")
	if err != nil {
		return false, err
	}
	raw, err := wire.Read(s.dir, ".genesis/analysis/"+task.Ticket+".gfb")
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = s.acceptHybrid(hybridGroup{part}, task.Ticket, raw); err != nil {
		return false, fmt.Errorf("invalid cached Docling block %d: %w", part.First, err)
	}
	return true, nil
}

func (s *session) reviewGroup(ctx context.Context, runner batchRunner, group hybridGroup) (bool, error) {
	if err := checkpoint(ctx); err != nil {
		return false, err
	}
	blocks := make([]block, len(group))
	for i, p := range group {
		blocks[i] = s.blocks[p.First-1]
	}
	in := input{Document: s.id, Format: s.rev.Format, Blocks: s.inputBlocks(blocks)}
	// Independent tickets allow out-of-order completion and replay after a stop.
	r := *s.run
	r.Batches = nil
	task, err := makeTask(in, r, s.schema, hybridInstructions, "")
	if err != nil {
		return false, err
	}
	task.work.units, task.work.expected = len(group), 400+len(group)*290+len(blocks)*90
	recovery := &batchRecovery{stage: "analyze.structure", document: s.id, model: r.Model}
	setLocation(ctx, blocks[0].ID, nil)
	cached, err := runner.runRecoverable(ctx, task, nil, len(group) > 1, func(ticket string, raw []byte) error {
		if err := s.acceptHybrid(group, ticket, raw); err != nil {
			return err
		}
		reportTask(ctx, func(p *TaskProgress) { p.Sections += len(group) })
		return nil
	}, recovery)
	if !errors.Is(err, errSplit) {
		return cached, err
	}
	mid := len(group) / 2
	left, err := s.reviewGroup(ctx, runner, group[:mid])
	if err != nil {
		return false, err
	}
	right, err := s.reviewGroup(ctx, runner, group[mid:])
	return left && right, err
}

func (s *session) appendHybrid(part hybridPart, doc doclingDocument, inferred *string) error {
	if part.review {
		if part.batch == nil {
			return fmt.Errorf("missing Docling decision for block %d", part.First)
		}
		if part.First == part.batch.first {
			s.run.Batches = append(s.run.Batches, part.batch.proof)
		}
		for _, item := range part.Layout {
			if item.Kind == "heading" {
				*inferred = item.Label
			}
		}
	} else {
		if doc.Headings[part.First] != "" {
			*inferred = ""
		}
		if *inferred != "" {
			part.Topics = []string{*inferred}
			if part.Kind != "table" {
				part.Title = *inferred
			}
		}
		encoded, err := json.Marshal(part.section)
		if err != nil {
			return err
		}
		s.run.Batches = append(s.run.Batches, digest(encoded))
	}
	s.structure.Sections = append(s.structure.Sections, part.section)
	return nil
}

func (s *session) reviewHybrid(ctx context.Context, generate Generate, doc doclingDocument, parts []hybridPart) (bool, error) {
	inferred := ""
	usedAI := false
	for len(parts) > 0 {
		if err := checkpoint(ctx); err != nil {
			return false, err
		}
		if parts[0].review {
			usedAI = true
			found, err := s.priorHybrid(&parts[0])
			if err != nil {
				return false, err
			}
			if !found {
				break
			}
		}
		if err := s.appendHybrid(parts[0], doc, &inferred); err != nil {
			return false, err
		}
		parts = parts[1:]
	}
	groups, err := s.hybridGroups(parts)
	if err != nil {
		return false, err
	}
	// One local pass, then one progress cell per independent review group.
	reportTask(ctx, func(p *TaskProgress) {
		p.Total, p.Done = 1+len(groups), 1
		p.Cells = "d" + strings.Repeat("q", len(groups))
		p.Sections = len(s.structure.Sections)
		for _, part := range parts {
			if !part.review {
				p.Sections++
			}
		}
	})
	if len(groups) == 0 {
		return usedAI, nil
	}
	if err := s.dir.MkdirAll(".genesis/analysis", 0700); err != nil {
		return false, err
	}
	s.run.SkillSHA = digest([]byte(s.run.SkillSHA + hybridInstructions))
	runner := batchRunner{s.dir, generate}
	err = runBatches(ctx, len(groups), 3, 1, func(ctx context.Context, i int) (bool, error) {
		return s.reviewGroup(ctx, runner, groups[i])
	})
	if err != nil {
		return false, err
	}
	// Heading inheritance is sequential even when model responses arrive out of order.
	for _, part := range parts {
		if err := s.appendHybrid(part, doc, &inferred); err != nil {
			return false, err
		}
	}
	return true, nil
}

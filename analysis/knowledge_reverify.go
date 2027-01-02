package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/workspace"
)

// Snapshot all original candidates, including withheld ones. This file is
// private, content-addressed, and never read by projection or identity review.
type savedExtraction struct {
	Draft    delta                   `json:"draft"`
	Bindings map[string]savedBinding `json:"bindings"`
}
type savedBinding struct {
	Block block `json:"block"`
	Start int   `json:"start"`
	End   int   `json:"end"`
}

func saveExtracted(s *source, d *delta, bindings draftBindings) (string, error) {
	saved := savedExtraction{*d, map[string]savedBinding{}}
	for id, b := range bindings {
		saved.Bindings[id] = savedBinding{b.owned, b.required.start, b.required.end}
	}
	data, err := json.Marshal(saved)
	if err != nil {
		return "", err
	}
	key := digest(data)
	path := ".genesis/analysis/" + key + ".extracted"
	if err = workspace.Publish(s.dir, path, data, true); errors.Is(err, os.ErrExist) {
		found, e := s.dir.ReadFile(path)
		if e != nil || digest(found) != key {
			return "", errors.New("invalid saved extraction")
		}
		err = nil
	}
	return key, err
}

// Commit the verifier's decisions and the immutable extraction to the
// proposal ID without adding a synthetic batch to the extraction log.
func verifiedBatches(original []string, report []byte) []string {
	ids := slices.Clone(original)
	hash := digest(report)
	for i, b := range ids {
		ids[i] = digest([]byte("verification-v1/" + b + "/" + hash))
	}
	return ids
}

func validateBinding(s *source, b draftBinding) error {
	o := b.owned
	if o.ID > 0 && o.ID <= len(s.blocks) {
		bound := s.blocks[o.ID-1]
		if bound.Fragment == o.Fragment && o.Start >= bound.Start && o.End <= bound.End && o.Start < o.End &&
			b.required.start >= 0 && b.required.start <= b.required.end && b.required.end <= o.End-o.Start {
			return nil
		}
	}
	return errors.New("invalid verification range")
}

func pendingVerification(dir *os.Root, id string) error {
	status, err := closedChange(dir, id, nil)
	if err != nil {
		return err
	}
	if status != "" {
		return fmt.Errorf("cannot reverify %s proposal", status)
	}
	return nil
}

func reverifyPending(ctx context.Context, root string, t *progressTracker, opt ProcessOptions, slots callPool, generate Generate) (ProcessResult, error) {
	var result ProcessResult
	id := opt.Reverify
	check := func() error { return pendingVerification(t.dir, id) }
	if err := check(); err != nil {
		return result, err
	}
	old, err := readChange(t.dir, id)
	if err != nil {
		return result, err
	}
	raw, err := t.dir.ReadFile("knowledge/reviews/" + id + "/verification.json")
	if err != nil {
		return result, fmt.Errorf("previous verification report required: %w", err)
	}
	var report verificationReport
	if json.Unmarshal(raw, &report) != nil || !changeID.MatchString(report.Snapshot) {
		return result, errors.New("invalid verification report")
	}
	data, err := t.dir.ReadFile(".genesis/analysis/" + report.Snapshot + ".extracted")
	if err != nil {
		return result, fmt.Errorf("saved extraction required: %w", err)
	}
	var saved savedExtraction
	if digest(data) != report.Snapshot || json.Unmarshal(data, &saved) != nil ||
		len(saved.Draft.Run.Batches) == 0 || !slices.Equal(verifiedBatches(saved.Draft.Run.Batches, raw), old.Run.Batches) ||
		saved.Draft.Run.DocumentID != old.Run.DocumentID || saved.Draft.StructureSHA != old.StructureSHA {
		return result, errors.New("verification report or extraction checksum mismatch")
	}
	schema, err := readSchema(t.dir)
	if err != nil {
		return result, err
	}
	if schema.Hash != old.Run.DomainSHA || schema.needsReview() {
		return result, errors.New("domain changed since extraction")
	}
	state, err := Status(ctx, root)
	if err != nil {
		return result, err
	}
	if !slices.ContainsFunc(state.Documents, func(d DocumentStatus) bool {
		return d.ID == old.Run.DocumentID && d.StructureSHA == old.StructureSHA && slices.Contains(d.Changes, id)
	}) {
		return result, errors.New("proposal is not pending for the current document")
	}
	if model, ok := opt.Providers["analyze.knowledge"]; ok {
		opt.Settings = model.Settings
	}
	v, err := newVerification(opt, generate, slots, 1)
	if err != nil {
		return result, err
	}
	bindings := draftBindings{}
	for id, b := range saved.Bindings {
		bindings[id] = draftBinding{owned: b.Block, required: literal{start: b.Start, end: b.End}}
	}
	v.documents[0] = verificationDocument{previous: id, draft: &saved.Draft, groups: []draftBindings{bindings}}
	result.Completed = make([]CompletedStep, 1)
	err = v.run(ctx, root, t, opt, []Step{{ID: old.Run.DocumentID, Change: id}}, &state, result.Completed, check)
	if err != nil {
		return result, err
	}
	result.Status = "complete"
	result.Completed[0].Change = strings.TrimSuffix(strings.TrimPrefix(result.Completed[0].Index, "knowledge/reviews/"), "/index.md")
	result.State, err = Status(ctx, root)
	result.Next = result.State.Next
	return result, err
}

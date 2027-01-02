package analysis

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
)

// Children own disjoint output ranges. Never expose a partial decision list
// to reconciliation, even when valid siblings are already on disk.
func reviewBatch(active SchemaBundle, proposals []SchemaProposal, out []SchemaDecision, primary Settings, offset int) workflowBatch {
	in := schemaReviewInput{active, proposals}
	b := workflowBatch{input: in, adaptive: true, units: len(proposals), expected: 300 + len(proposals)*190}
	if len(proposals) > 1 {
		b.reviewParts = func() []workflowBatch {
			size := 1
			switch {
			case len(proposals) > 10:
				size = 10
			case len(proposals) > 5:
				size = 5
			}
			var children []workflowBatch
			for i := 0; i < len(proposals); i += size {
				end := min(i+size, len(proposals))
				child := reviewBatch(active, proposals[i:end], out[i:end], primary, offset+i)
				child.partID = fmt.Sprintf("%d-%d", offset+i+1, offset+end)
				children = append(children, child)
			}
			return children
		}
	}
	b.applySchema = func(raw []byte, model Settings) error {
		var reply schemaReviewReply
		if err := wire.Decode(raw, &reply); err != nil {
			return validationIssue("cannot decode review decisions")
		}
		if len(reply.Decisions) != len(proposals) {
			return validationIssue(fmt.Sprintf("expected %d decisions, received %d; review every proposal exactly once", len(proposals), len(reply.Decisions)))
		}
		byID := make(map[string]SchemaDecision, len(proposals))
		for i, d := range reply.Decisions {
			var issue string
			switch {
			case byID[d.ID].Actor != "":
				issue = "duplicate proposal ID"
			case blank(d.Reason):
				issue = "reason is empty"
			case len(d.Reason) > 1600:
				issue = "reason exceeds 1600 bytes"
			case d.Decision == "merge" && d.Target == "":
				issue = "merge requires a target type"
			case d.Decision != "merge" && d.Target != "":
				issue = "target must be empty unless merging"
			case d.Target != "" && !typeIdent.MatchString(d.Target):
				issue = "target must be a canonical type name"
			}
			if issue != "" {
				return validationIssue(fmt.Sprintf("decisions[%d]: %s", i, issue))
			}
			byID[d.ID] = SchemaDecision{d.Decision, d.Target, d.Reason, "ai", model}
		}
		for i, p := range proposals {
			if _, ok := byID[p.ID]; !ok {
				return validationIssue(fmt.Sprintf("missing decision for proposal %d", i+1))
			}
		}
		for i, p := range proposals {
			out[i] = byID[p.ID]
		}
		return nil
	}
	b.apply = func(raw []byte) error { return b.applySchema(raw, primary) }
	return b
}

// Keep canonical IDs in the workspace. Each fragment has its own local IDs,
// and its ticket is bound to the corresponding full-ID input.
func (in schemaReviewInput) compact(b workflowBatch) workflowBatch {
	in.Proposals = slices.Clone(in.Proposals)
	ids := make(map[string]string, len(in.Proposals))
	for i := range in.Proposals {
		id := "P" + strconv.Itoa(i+1)
		ids[id], in.Proposals[i].ID = in.Proposals[i].ID, id
	}
	b.input = in
	remap := func(raw []byte) ([]byte, error) {
		var reply schemaReviewReply
		if err := wire.Decode(raw, &reply); err != nil {
			return nil, validationIssue("cannot decode review decisions")
		}
		for i, d := range reply.Decisions {
			id, ok := ids[d.ID]
			if !ok {
				return nil, validationIssue(fmt.Sprintf("decisions[%d]: expected a local ID P1 to P%d", i, len(ids)))
			}
			reply.Decisions[i].ID = id
		}
		return wire.Marshal(reply)
	}
	apply, profile := b.apply, b.applySchema
	b.apply = func(raw []byte) error {
		data, err := remap(raw)
		if err != nil {
			return err
		}
		return apply(data)
	}
	if profile != nil {
		b.applySchema = func(raw []byte, model Settings) error {
			data, err := remap(raw)
			if err != nil {
				return err
			}
			return profile(data, model)
		}
	}
	return b
}

var reviewField = regexp.MustCompile(`^(decisions|operations|reviewed_types|summary)(\.[0-9]+(\.(id|decision|target|reason|action|source))?)?$`)

// Never include submitted values, arbitrary keys or source text in diagnostics.
func reviewSchemaIssue(err error) validationIssue {
	var v *schemas.Violation
	if !errors.As(err, &v) {
		return validationIssue("invalid schema review response")
	}
	if reviewField.MatchString(v.Field) {
		return validationIssue("schema " + v.Rule + " at " + v.Field)
	}
	return validationIssue("schema " + v.Rule)
}

func reviewGuide(n int) string {
	return fmt.Sprintf("Return exactly %d decisions, one per local ID P1 through P%d, including proposals sharing a type name. Copy the ID exactly. Use a canonical type name as target for merge only, otherwise use an empty string. Give a short nonempty reason for each decision.\n", n, n)
}

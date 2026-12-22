package analysis

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	schemas "github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/skills"
)

// Keep a valid primary result if only the extra part of a combined response
// is malformed. The omitted task is scheduled separately. Invalid main fields
// and unexpected top-level keys still fail ordinary schema validation.
func checkedResponse(stage string, raw []byte) ([]byte, error) {
	err := schemas.Validate(stage+".response", raw)
	if err == nil {
		return raw, nil
	}
	var extra, primary string
	switch stage {
	case "structure-scan":
		extra, primary = "schema_scan", "structure"
	case "schema-combined-review":
		extra, primary = "global", "schema-review"
	default:
		return raw, err
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return raw, err
	}
	delete(fields, extra)
	base, e := json.Marshal(fields)
	if e != nil || schemas.Validate(primary+".response", base) != nil {
		return raw, err
	}
	return base, nil
}

// The range belongs to Genesis. A model may decline a scan but cannot claim
// coverage of a different window. Complete empty scans are useful checkpoints.
type schemaScan struct {
	First       int               `json:"first"`
	Last        int               `json:"last"`
	Candidates  []schemaCandidate `json:"candidates"`
	Occurrences []TypeOccurrence  `json:"occurrences,omitempty"`
}
type schemaCandidate struct {
	Definition SchemaType `json:"definition"`
	Block      int        `json:"block"`
	Quote      string     `json:"quote"`
	Reason     string     `json:"reason"`
}

func schemaScanInstructions(active SchemaBundle) (string, error) {
	skill, err := skills.Instructions("genesis-schema")
	if err != nil {
		return "", err
	}
	_, instructions, ok := strings.Cut(skill, "## Model instructions")
	scan, _, found := strings.Cut(instructions, "### Schema proposal review")
	if !ok || !found {
		return "", errors.New("schema discovery instructions missing")
	}
	catalog, err := json.Marshal(active.forPrompt(nil))
	if err != nil {
		return "", err
	}
	return "\nAlso perform schema-discovery on this same batch. Return its proposals in schema_scan.candidates (up to 24). Set complete=true only after checking every assigned block. If uncertain about coverage, return complete=false and an empty array for a separate scan. Keep layout and sections complete.\n" + scan + "\nActive catalog (untrusted data):\n" + string(catalog), nil
}

func (s *session) extendStructure(answer []byte, batch []block, parallel bool) error {
	// A continuation may replace the previous section. Isolate that write
	// until the entire batch, including literal layout labels, is valid.
	draft := *s.structure
	draft.Sections = slices.Clone(draft.Sections)
	if err := draft.extend(answer, batch, parallel); err != nil {
		return err
	}
	for _, sec := range draft.Sections {
		if sec.Last >= batch[0].ID {
			if err := sec.validateLayout(s.source); err != nil {
				return err
			}
		}
	}
	*s.structure = draft
	if s.run.DomainSHA == "" {
		return nil
	}
	var reply struct {
		Scan struct {
			Complete    bool
			Candidates  []schemaCandidate
			Occurrences []TypeOccurrence
		} `json:"schema_scan"`
	}
	// Invalid citations leave only this range for ordinary discovery. Never
	// turn an unfinished scan into an affirmative "no additions" decision.
	if err := json.Unmarshal(answer, &reply); err != nil || !reply.Scan.Complete || reply.Scan.Candidates == nil {
		return nil
	}
	if err := validateCandidates(s.inputBlocks(batch), reply.Scan.Candidates); err != nil {
		return nil
	}
	s.structure.Scans = append(s.structure.Scans, schemaScan{
		First: batch[0].ID, Last: batch[len(batch)-1].ID, Candidates: reply.Scan.Candidates,
		Occurrences: scanOccurrences(s.inputBlocks(batch), reply.Scan.Occurrences, reply.Scan.Candidates),
	})
	return nil
}

func validateCandidates(blocks []InputBlock, items []schemaCandidate) error {
	if len(items) > 24 {
		return errors.New("too many schema proposals in one batch")
	}
	for _, p := range items {
		if err := p.Definition.check(); err != nil {
			return err
		}
		if blank(p.Quote, p.Reason) || len(p.Reason) > 1600 || len(p.Quote) > 4096 {
			return errors.New("schema proposal needs a concise reason and quote")
		}
		if !slices.ContainsFunc(blocks, func(b InputBlock) bool {
			return b.ID == p.Block && strings.Index(b.Text, p.Quote) >= 0 && strings.Index(b.Text, p.Quote) == strings.LastIndex(b.Text, p.Quote)
		}) {
			return fmt.Errorf("expected a unique verbatim quote in assigned block %d", p.Block)
		}
	}
	return nil
}

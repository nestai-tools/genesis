package analysis

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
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
	var fields map[string]any
	if wire.Decode(raw, &fields) != nil {
		return raw, err
	}
	delete(fields, extra)
	base, e := wire.Marshal(fields)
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

// Only add these constraints to rejected requests and their children. Leave
// the normal discovery instruction and all validated tickets unchanged.
const schemaRepairInstructions = `Recheck every supplied block for schema discovery. Return all supported additions (maximum 24) and occurrences. Do not invent evidence or discard valid proposals to pass validation.
For each proposal copy a short, distinctive substring that occurs exactly ONCE in the cited blocks[].text. Use its actual numeric id, not its position. Preserve original language, punctuation, spaces and newlines. Never quote a heading from metadata, concatenate blocks or put ellipses into a quote.
Use ASCII type names [A-Z][A-Za-z0-9]{0,62}. Never extend a type with itself. Use a lowercase dotted profile. Use unique ASCII field and relation names [a-z][a-z0-9_]{0,62} with no overlap. Reserved field and relation names: id, uuid, type, schema, evidence, document_id, revision, source_sha256, aliases, label, description. Reserved types: Core, Artifact, Mention, Assertion, Evidence, Relation, Run, Delta, Schema, Review, Source, Projection.
Only enum fields have nonempty values. Use unique, trimmed, nonempty terms and enum values of at most 200 UTF-8 bytes. Keep reasons and descriptions short. Do not use any block absent from this assignment, even when it occurs in the outline.
`

func schemaDefinitionIssue(err error) string {
	// Deliberately exclude field names, quotes and arbitrary provider text
	// from diagnostics, including when a response contains instructions.
	switch {
	case strings.HasPrefix(err.Error(), "invalid or protected schema type"):
		return "check the type name, parent, lowercase profile and description"
	case strings.HasPrefix(err.Error(), "invalid relations or terms"):
		return "use up to 64 distinct relations and 48 distinct, trimmed terms"
	case strings.HasPrefix(err.Error(), "protected relation"):
		return "avoid reserved relation names"
	case strings.HasPrefix(err.Error(), "invalid or repeated field"):
		return "check field names for duplicates, reserved names, overlap with relations or missing descriptions"
	default:
		return "check field kinds and provide a nonempty vocabulary only for enum fields"
	}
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
	if err := wire.Decode(answer, &reply); err != nil || !reply.Scan.Complete || reply.Scan.Candidates == nil {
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
		return validationIssue("too many schema proposals in one batch (maximum 24)")
	}
	for i, p := range items {
		if err := p.Definition.check(); err != nil {
			return validationIssue(fmt.Sprintf("proposals[%d] %s", i, schemaDefinitionIssue(err)))
		}
		if blank(p.Quote, p.Reason) || len(p.Reason) > 1600 || len(p.Quote) > 4096 {
			return validationIssue(fmt.Sprintf("proposals[%d] needs a concise reason and quote", i))
		}
		if !slices.ContainsFunc(blocks, func(b InputBlock) bool {
			return b.ID == p.Block && strings.Index(b.Text, p.Quote) >= 0 && strings.Index(b.Text, p.Quote) == strings.LastIndex(b.Text, p.Quote)
		}) {
			return validationIssue(fmt.Sprintf("proposals[%d] expected a unique verbatim quote in assigned block %d", i, p.Block))
		}
	}
	return nil
}

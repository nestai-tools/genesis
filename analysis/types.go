// Package analysis builds source-backed navigation and proposed knowledge.
// Hosts may provide a model callback or exchange one task at a time.
package analysis

import (
	"context"
	"encoding/json"

	"github.com/nestai-tools/genesis/internal/workspace"
)

type Settings = workspace.AISettings

type Options struct {
	Settings
	ID           string
	Stage        string
	Parallel     bool
	ValidateOnly bool
	// Set both fields to answer a task previously returned by Analyze.
	Ticket string
	Answer json.RawMessage
}

type Generate func(context.Context, Task) (json.RawMessage, error)

type Task struct {
	work workload
	// LongExtraction permits more generation time for grouped extraction only.
	// AnswerTokens is a per-call reserve, separate from the reasoning budget.
	AnswerTokens   int             `json:"-"`
	LongExtraction bool            `json:"-"`
	Pages          []PageRef       `json:"available_pages,omitempty"`
	Images         []PageImage     `json:"images,omitempty"`
	Ticket         string          `json:"ticket"`
	Prompt         string          `json:"prompt"`
	Schema         json.RawMessage `json:"schema"`
	Parts          []Part          `json:"parts,omitempty"`
	Known          []artifact      `json:"known,omitempty"`
}

// Part is an independent assignment. Block IDs always refer to the full source.
type Part struct {
	Number   int          `json:"number"`
	Fragment int          `json:"fragment"`
	First    int          `json:"first"`
	Last     int          `json:"last"`
	Blocks   []InputBlock `json:"blocks,omitempty"`
	Section  *section     `json:"section,omitempty"`
}

// Validation describes structural coverage, independent of semantic review.
type Validation struct {
	StructureSHA string `json:"structure_sha256"`
	Fragments    int    `json:"fragments"`
	Blocks       int    `json:"blocks"`
	Sections     int    `json:"sections"`
	SourceBytes  int    `json:"source_bytes"`
	CoveredBytes int    `json:"covered_bytes"`
}
type Result struct {
	Status     string      `json:"status"`
	Stage      string      `json:"stage"`
	ID         string      `json:"id"`
	Revision   int         `json:"revision"`
	Batches    int         `json:"completed_batches"`
	Task       *Task       `json:"task,omitempty"`
	Path       string      `json:"path,omitempty"`
	Index      string      `json:"index,omitempty"`
	Validation *Validation `json:"validation,omitempty"`
	Knowledge  *Counts     `json:"knowledge,omitempty"`
}

type run struct {
	Schema        string `json:"schema"`
	DocumentID    string `json:"document_id"`
	Revision      int    `json:"revision"`
	SourceSHA     string `json:"source_sha256"`
	ExtractionSHA string `json:"extraction_sha256"`
	Stage         string `json:"stage"`
	Settings
	SkillSHA   string            `json:"skill_sha256"`
	SchemaSHA  string            `json:"response_schema_sha256"`
	Batches    []string          `json:"batches"`
	DomainSHA  string            `json:"domain_schema_sha256,omitempty"`
	Efforts    []extractionModel `json:"efforts,omitempty"`
	Simple     *extractionModel  `json:"simple,omitempty"`
	Fallback   *extractionModel  `json:"fallback,omitempty"`
	ReusedFrom *extractionModel  `json:"reused_from,omitempty"`
}

// Batches holds one-based positions in the final, source-ordered run.
type extractionModel struct {
	Settings
	Batches []int `json:"batches"`
}

type block struct {
	ID       int `json:"id"`
	Fragment int `json:"fragment"`
	Start    int `json:"start_byte"`
	End      int `json:"end_byte"`
}
type layoutItem struct {
	Block int    `json:"block"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Depth int    `json:"depth"`
}
type section struct {
	Layout  []layoutItem `json:"layout,omitempty"`
	First   int          `json:"first"`
	Last    int          `json:"last"`
	Title   string       `json:"title"`
	Kind    string       `json:"kind"`
	Summary string       `json:"summary"`
	Topics  []string     `json:"topics"`
}
type structure struct {
	Scans        []schemaScan `json:"schema_scans,omitempty"`
	Schema       string       `json:"schema"`
	Run          run          `json:"run"`
	DocumentType string       `json:"document_type"`
	Blocks       []block      `json:"blocks"`
	Sections     []section    `json:"sections"`
}

type artifact struct {
	Schema      string   `json:"schema"`
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	Label       string   `json:"label"`
	Aliases     []string `json:"aliases"`
	Description string   `json:"description"`
}
type evidence struct {
	Schema     string `json:"schema"`
	ID         string `json:"id"`
	DocumentID string `json:"document_id"`
	Revision   int    `json:"revision"`
	SourceSHA  string `json:"source_sha256"`
	Fragment   int    `json:"fragment"`
	Start      int    `json:"start_byte"`
	End        int    `json:"end_byte"`
	Quote      string `json:"quote"`
	Section    string `json:"section,omitempty"`
	Group      string `json:"group,omitempty"`
}
type mention struct {
	Schema   string `json:"schema"`
	ID       string `json:"id"`
	Artifact string `json:"artifact"`
	Name     string `json:"name"`
	Evidence string `json:"evidence"`
}
type assertion struct {
	Schema    string `json:"schema"`
	ID        string `json:"id"`
	Subject   string `json:"subject"`
	Predicate string `json:"predicate"`
	Value     string `json:"value"`
	Evidence  string `json:"evidence"`
}
type relation struct {
	Schema    string `json:"schema"`
	ID        string `json:"id"`
	Subject   string `json:"subject"`
	Predicate string `json:"predicate"`
	Target    string `json:"target"`
	Evidence  string `json:"evidence"`
}
type delta struct {
	Schema       string      `json:"schema"`
	Run          run         `json:"run"`
	StructureSHA string      `json:"structure_sha256"`
	Status       string      `json:"status"`
	Artifacts    []artifact  `json:"artifacts"`
	Mentions     []mention   `json:"mentions"`
	Assertions   []assertion `json:"assertions"`
	Relations    []relation  `json:"relations"`
	Evidence     []evidence  `json:"evidence"`
}

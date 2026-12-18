package watchui

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/xeipuuv/gojsonschema"
)

//go:embed layout.schema.json
var layoutSchema json.RawMessage

// Compose sends only numeric aggregates, terminal dimensions and a known
// stage name. No workspace names, source text, identifiers or tags.
func Compose(ctx context.Context, generate analysis.Generate, d Data, w, h int) (Message, error) {
	state := d.State
	stage := "idle"
	if p := dashboardProgress(state); p != nil {
		switch p.Stage {
		case "schema.discover", "schema.review", "schema.enrich", "analyze.structure", "analyze.knowledge", "knowledge.review", "knowledge.crosscheck", "knowledge.verify", "knowledge.discover", "knowledge.structural-discovery", "knowledge.temporal", "knowledge.temporal-discovery", "knowledge.reconcile", "knowledge.delta", "project.markdown", "project.indexes", "project.knowledge", "project.build":
			stage = p.Stage
		default:
			stage = "process"
		}
	}
	prompt := fmt.Sprintf(`Compose one A2UI 1.0 updateComponents message for the existing Genesis watch surface.
Replace root only. Its children are existing IDs. Put progress first, then choose useful panels in priority order, without duplicates.
documents shows source revisions and draft work, queue shows pending steps and problems, knowledge compares live extraction with approved counts and tracks cross-checks and review, activity shows recent changes.
Include knowledge directly after progress during extraction, cross-checks and review. Highlight a relevant live metric. Choose compact for small screens. Prefer remaining for a known batch total, pending when idle or the total is unknown. Use no tools.
Stage %s. Screen %dx%d cells. Documents %d, pending %d, skipped %d, validated %d, total %d (0 means unknown), drafts %d, reused %d, extracted artifacts %d, approved artifacts %d, current evidence %d, findings %d.`, stage, w, h, len(state.Documents), state.Pending, state.Skipped, d.Batches.Done, d.Batches.Total, d.Batches.Drafts, d.Batches.Reused, state.Extracted.Artifacts, state.Counts.Artifacts, state.ActiveEvidence, state.Findings)
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	raw, err := generate(ctx, analysis.Task{Prompt: prompt, Schema: layoutSchema})
	if err != nil {
		return Message{}, err
	}
	var m Message
	if len(raw) > 8192 {
		return m, errors.New("oversize watch layout")
	}
	result, err := gojsonschema.Validate(gojsonschema.NewBytesLoader(layoutSchema), gojsonschema.NewBytesLoader(raw))
	if err != nil || !result.Valid() || json.Unmarshal(raw, &m) != nil {
		return Message{}, errors.New("invalid A2UI response")
	}
	return m, nil
}

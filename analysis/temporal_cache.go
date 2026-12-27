package analysis

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/skills"
)

// The ordinary request tickets still checkpoint splits, failures and partial
// replies. This additional index is independent of packing and source offsets.
type temporalCache struct {
	dir       *os.Root
	policy    string
	snapshot  string
	settings  Settings
	skill     string
	contracts map[string]json.RawMessage
}

func openTemporalCache(root, snapshot string, settings Settings) (*temporalCache, error) {
	skill, err := skills.Instructions("genesis-temporal")
	if err != nil {
		return nil, err
	}
	contracts := map[string]json.RawMessage{}
	for _, stage := range []string{"temporal", "temporal-review"} {
		schema, err := schemas.Response(stage)
		if err != nil {
			return nil, err
		}
		contracts[stage] = schema
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	policy := refinementHash("temporal-window-v1", settings, skill, temporalGuide, contracts)
	return &temporalCache{dir, policy, snapshot, settings, skill, contracts}, nil
}

func temporalCheckpoint(dir *os.Root, ticket string) bool {
	for _, suffix := range []string{".gfb", ".split", ".partial"} {
		if _, err := wire.Stat(dir, ".genesis/analysis/"+ticket+suffix); err == nil {
			return true
		}
	}
	return false
}

// An existing single-window job must resume under its original ticket even
// when a newly added neighbour could now be packed with it.
func (c *temporalCache) checkpoint(g temporalGroup) bool {
	_, instructions, _ := strings.Cut(c.skill, "## Model instructions")
	schema := c.contracts[g.Stage]
	r := run{Stage: g.Stage, Settings: c.settings, SkillSHA: digest([]byte(c.skill)), SchemaSHA: digest(schema)}
	for _, scope := range []string{g.scope(), c.snapshot} {
		task, err := makeTask(g, r, schema, instructions, scope)
		if err == nil && temporalCheckpoint(c.dir, task.Ticket) {
			return true
		}
	}
	task, err := makeTask(newLocalRefs().temporalRequest(g), r, schema, strings.ReplaceAll(instructions, "UUID", "ID")+temporalGuide, refinementHash(g.scope(), g))
	return err == nil && temporalCheckpoint(c.dir, task.Ticket)
}

type temporalMemo struct {
	Data     []byte `json:"data"`
	Checksum string `json:"checksum"`
}

func (c *temporalCache) read(key string) []byte {
	if key == "" {
		return nil
	}
	var memo temporalMemo
	raw, err := wire.Read(c.dir, ".genesis/analysis/"+key+".temporal")
	if err != nil || wire.Decode(raw, &memo) != nil || memo.Checksum != digest(append([]byte(key), memo.Data...)) {
		return nil
	}
	return memo.Data
}

func (c *temporalCache) write(key string, data []byte) {
	if key == "" {
		return
	}
	raw, err := wire.Marshal(temporalMemo{data, digest(append([]byte(key), data...))})
	if err == nil {
		// The original validated ticket remains available if this index is lost.
		_ = workspace.Publish(c.dir, ".genesis/analysis/"+key+".temporal", raw, false)
	}
}

// Save source-relative claims, never old UUIDs for citations or events.
// extract() resolves verbatim quotes and regenerates all source addresses.
func (g temporalGroup) claims() temporalAnswerData {
	a := temporalAnswerData{Events: []temporalOccurrence{}, Links: []temporalOrder{}}
	ids := map[string]string{}
	for i, e := range g.Events {
		ids[e.ID] = strconv.Itoa(i + 1)
		a.Events = append(a.Events, temporalOccurrence{ids[e.ID], e.EventTime, temporalQuote{e.Source.Block, e.Source.Quote}})
	}
	for _, l := range g.Links {
		a.Links = append(a.Links, temporalOrder{ids[l.From], ids[l.To], l.Kind, l.Reason, temporalQuote{l.Source.Block, l.Source.Quote}})
	}
	return a
}

func (c *temporalCache) key(g temporalGroup) string {
	var sections []string
	var hints [][]temporalHint
	for _, b := range g.Blocks {
		if b.passage.sha == "" {
			return ""
		}
		sections = append(sections, b.passage.Section)
		hints = append(hints, b.hints)
	}
	return refinementHash(c.policy, g.Stage, g.Document, g.Context, g.Blocks, sections, hints, g.claims())
}

func (c *temporalCache) restoreExtraction(g *temporalGroup, key string) bool {
	raw := c.read(key)
	return raw != nil && schemas.Validate("temporal.response", raw) == nil && g.extract(raw) == nil
}

// Number judgments within a connected component in source order. The
// key includes both endpoint identities, all claims and every cited block.
func (g temporalGroup) decisionIDs() []string {
	ids := make([]string, 0, len(g.Events)+len(g.Links))
	for _, e := range g.Events {
		ids = append(ids, e.ID)
	}
	for _, l := range g.Links {
		ids = append(ids, l.ID)
	}
	return ids
}

func (c *temporalCache) restoreReview(g *temporalGroup) bool {
	raw := c.read(c.key(*g))
	if raw == nil || schemas.Validate("temporal-review.response", raw) != nil {
		return false
	}
	var votes temporalVotes
	ids := g.decisionIDs()
	if wire.Decode(raw, &votes) != nil || len(votes.Verdicts) != len(ids) {
		return false
	}
	for i, id := range ids {
		if votes.Verdicts[i].ID != strconv.Itoa(i+1) {
			return false
		}
		votes.Verdicts[i].ID = id
	}
	raw, _ = wire.Marshal(votes)
	return g.review(raw) == nil
}

func (c *temporalCache) saveReview(g temporalGroup) {
	var votes temporalVotes
	for _, history := range g.decisions() {
		// Partial repairs and manual overrides stay in the original audit only.
		if len(history) != 1 || history[0].Actor != "ai" {
			return
		}
		v := history[0]
		votes.Verdicts = append(votes.Verdicts, temporalVerdict{strconv.Itoa(len(votes.Verdicts) + 1), v.Decision, v.Reason})
	}
	data, _ := wire.Marshal(votes)
	c.write(c.key(g), data)
}

func (g temporalGroup) decisions() [][]Judgment {
	var out [][]Judgment
	for _, e := range g.Events {
		out = append(out, e.History)
	}
	for _, l := range g.Links {
		out = append(out, l.History)
	}
	return out
}

func (g temporalGroup) copyReviews(from temporalGroup) {
	histories := map[string][]Judgment{}
	for _, e := range from.Events {
		histories[e.ID] = e.History
	}
	for _, l := range from.Links {
		histories[l.ID] = l.History
	}
	for i, e := range g.Events {
		if h := histories[e.ID]; len(h) > 0 {
			g.Events[i].History = h
		}
	}
	for i, l := range g.Links {
		if h := histories[l.ID]; len(h) > 0 {
			g.Links[i].History = h
		}
	}
}

// reviewPartition already guarantees that a link, its endpoints and its
// transitive dependencies cannot land in separate review components.
func (g temporalGroup) components(visit func(temporalGroup)) {
	if left, right, ok := g.reviewPartition(); ok {
		left.components(visit)
		right.components(visit)
		return
	}
	// A single component can still have unrelated, uncited blocks in
	// the extraction window. Use the same evidence scope as a split leaf.
	g.Blocks = g.citedBlocks(g.Blocks)
	visit(g)
}

func (c *temporalCache) pendingReview(ctx context.Context, g *temporalGroup) temporalGroup {
	g.Stage = "temporal-review"
	g.components(func(part temporalGroup) {
		if c.restoreReview(&part) {
			g.copyReviews(part)
		}
	})
	reportTemporalReview(ctx, *g, true)
	pending := *g
	pending.Events, pending.Links = nil, nil
	for _, e := range g.Events {
		if len(e.History) == 0 {
			pending.Events = append(pending.Events, e)
		}
	}
	for _, l := range g.Links {
		if len(l.History) == 0 {
			pending.Links = append(pending.Links, l)
		}
	}
	return pending
}

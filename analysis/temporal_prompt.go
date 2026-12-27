package analysis

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
)

// Only accepted assertions from the current revision can supply hints.
// Keep the artifact, predicate and exact precision. A year may also be a
// number, so bare values need a time-bearing predicate.
type temporalHint struct {
	Artifact  string `json:"artifact"`
	Predicate string `json:"predicate"`
	Value     string `json:"value"`
}

func (v *View) temporalHints() map[blockID][]temporalHint {
	hints := map[blockID][]temporalHint{}
	for id, rows := range v.Rows {
		for _, row := range rows {
			q := row.Source
			if row.Kind != "assertion" || row.Subject != id || q == nil || q.Archived || q.Block < 1 || row.Value == "" {
				continue
			}
			if len(row.Value) == 4 || len(row.Value) == 7 {
				name := strings.ToLower(row.Predicate)
				if !strings.Contains(name, "year") && !strings.Contains(name, "month") && !strings.Contains(name, "date") {
					continue
				}
			} else if len(row.Value) != 10 {
				continue
			}
			if _, err := dayBound(row.Value, false); err != nil {
				continue
			}
			k := blockID{q.DocumentID, q.Block}
			hints[k] = append(hints[k], temporalHint{id, row.Predicate, row.Value})
		}
	}
	for k, items := range hints {
		slices.SortFunc(items, func(a, b temporalHint) int {
			return cmp.Or(strings.Compare(a.Artifact, b.Artifact), strings.Compare(a.Predicate, b.Predicate), strings.Compare(a.Value, b.Value))
		})
		hints[k] = slices.Compact(items)
	}
	return hints
}

const temporalGuide = `
Use only the short string IDs supplied in this task, including their # prefix. In each block, artifacts lists the ONLY allowed IDs. An empty label repeats the name at the first occurrence of that ID. Each entry in date_hints is a candidate from an earlier assertion, never evidence by itself. Verify its role and precision against the text. Include relative events even without dates or digits. If second_window is present, blocks starting at its first_block belong to a separate window with its own related labels. Give events distinct keys across the whole request. Each link, its quotation and BOTH events must be in the same window. Evaluate each window independently.
`

type temporalBoundary struct {
	First   int      `json:"first_block"`
	Context []string `json:"related_labels_not_evidence,omitempty"`
}

type temporalInputBlock struct {
	Block     int               `json:"block"`
	Text      string            `json:"text"`
	Artifacts map[string]string `json:"artifacts"`
	Hints     []temporalHint    `json:"date_hints,omitempty"`
}

type temporalInputEvent struct {
	ID string `json:"id"`
	EventTime
	Source temporalQuote `json:"source"`
}
type temporalInputLink struct {
	ID     string        `json:"id"`
	From   string        `json:"from"`
	To     string        `json:"to"`
	Kind   string        `json:"kind"`
	Reason string        `json:"reason"`
	Source temporalQuote `json:"source"`
}

type temporalRequest struct {
	Stage    string               `json:"stage"`
	Document string               `json:"document"`
	Context  []string             `json:"related_labels_not_evidence,omitempty"`
	Second   *temporalBoundary    `json:"second_window,omitempty"`
	Blocks   []temporalInputBlock `json:"blocks"`
	Sections map[int]string       `json:"sections,omitempty"`
	Events   []temporalInputEvent `json:"events,omitempty"`
	Links    []temporalInputLink  `json:"links,omitempty"`
}

// Long IDs, byte offsets and checksums remain local. Quotes, labels and
// reasons are literal data and must never go through ID substitution.
func (refs *localRefs) temporalRequest(g temporalGroup) temporalRequest {
	x := temporalRequest{Stage: g.Stage, Document: g.Document, Context: g.Context, Second: g.second, Sections: map[int]string{}}
	for _, b := range g.Blocks {
		p := temporalInputBlock{Block: b.Block, Text: b.Text, Artifacts: map[string]string{}}
		for _, id := range slices.Sorted(maps.Keys(b.Artifacts)) {
			name := b.Artifacts[id]
			if refs.short[id] != "" {
				name = ""
			}
			p.Artifacts[refs.encode(id)] = name
		}
		if g.Stage == "temporal" {
			for _, h := range b.hints {
				if b.Artifacts[h.Artifact] != "" {
					h.Artifact = refs.encode(h.Artifact)
					p.Hints = append(p.Hints, h)
				}
			}
		}
		x.Blocks = append(x.Blocks, p)
	}
	source := func(q *Citation) temporalQuote {
		if q.Section != "" {
			x.Sections[q.Block] = q.Section
		}
		return temporalQuote{q.Block, q.Quote}
	}
	for _, e := range g.Events {
		e.Artifact = refs.encode(e.Artifact)
		x.Events = append(x.Events, temporalInputEvent{refs.encode(e.ID), e.EventTime, source(e.Source)})
	}
	for _, l := range g.Links {
		x.Links = append(x.Links, temporalInputLink{refs.encode(l.ID), refs.encode(l.From), refs.encode(l.To), l.Kind, l.Reason, source(l.Source)})
	}
	return x
}

type temporalVerdict struct {
	ID       string `json:"id"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}
type temporalVotes struct {
	Verdicts []temporalVerdict `json:"verdicts"`
}

// Decode only after validating the original wire schema. In particular,
// a malformed partial response must not be repaired by JSON re-encoding.
func (refs *localRefs) decodeTemporal(stage string, raw []byte) ([]byte, error) {
	if stage == "temporal" {
		var a temporalAnswerData
		if err := wire.Decode(raw, &a); err != nil {
			return nil, err
		}
		for i, e := range a.Events {
			a.Events[i].Artifact = refs.decode(e.Artifact)
		}
		return wire.Marshal(a)
	}
	var a temporalVotes
	if err := wire.Decode(raw, &a); err != nil {
		return nil, err
	}
	for i, v := range a.Verdicts {
		a.Verdicts[i].ID = refs.decode(v.ID)
	}
	return wire.Marshal(a)
}

// Keep the original validation and repair callbacks. This adapter is
// used for every provider leaf, including retries of a divided window.
func compactTemporalBatch(b workflowBatch) workflowBatch {
	g := b.input.(temporalGroup)
	refs := newLocalRefs()
	b.input = refs.temporalRequest(g)
	adapt := func(apply func([]byte) error, partial bool) func([]byte) error {
		return func(raw []byte) error {
			if partial {
				if _, err := checkedResponse(g.Stage, raw); err != nil {
					return temporalSchemaIssue(err)
				}
			}
			original, err := refs.decodeTemporal(g.Stage, raw)
			if err != nil {
				return err
			}
			return apply(original)
		}
	}
	b.apply = adapt(b.apply, false)
	if b.recoverInvalid != nil {
		b.recoverInvalid = adapt(b.recoverInvalid, true)
	}
	return b
}

func (x temporalRequest) reviewGuide() temporalGroup {
	var g temporalGroup
	for _, e := range x.Events {
		g.Events = append(g.Events, Event{ID: e.ID, EventTime: e.EventTime})
	}
	for _, l := range x.Links {
		g.Links = append(g.Links, TemporalLink{ID: l.ID, From: l.From, To: l.To})
	}
	return g
}

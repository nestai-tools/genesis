package analysis

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
)

// EventTime preserves the precision supplied by the source. Empty bounds
// mean unknown. Calendar bounds are expanded only for comparison.
type EventTime struct {
	Artifact    string `json:"artifact"`
	Label       string `json:"label"`
	Axis        string `json:"axis"`
	Start       string `json:"start"`
	End         string `json:"end"`
	Approximate bool   `json:"approximate"`
	Confidence  string `json:"confidence"`
	Reason      string `json:"reason"`
}
type Event struct {
	Schema string `json:"schema"`
	ID     string `json:"id"`
	EventTime
	Source  *Citation  `json:"source"`
	History []Judgment `json:"history"`
}
type TemporalLink struct {
	ID      string     `json:"id"`
	From    string     `json:"from"`
	To      string     `json:"to"`
	Kind    string     `json:"kind"`
	Reason  string     `json:"reason"`
	Source  *Citation  `json:"source"`
	History []Judgment `json:"history"`
}
type TemporalReport struct {
	SynthesisHeader
	Events []Event        `json:"events"`
	Links  []TemporalLink `json:"links"`
}
type temporalBlock struct {
	Block     int               `json:"block"`
	Text      string            `json:"text"`
	Artifacts map[string]string `json:"artifacts"`
	passage   passage
	hints     []temporalHint
}
type temporalGroup struct {
	Context  []string         `json:"related_labels_not_evidence,omitempty"`
	Stage    string           `json:"stage"`
	Document string           `json:"document"`
	Blocks   []*temporalBlock `json:"blocks"`
	Events   []Event          `json:"events,omitempty"`
	Links    []TemporalLink   `json:"links,omitempty"`
	second   *temporalBoundary
}
type temporalQuote struct {
	Block int    `json:"block"`
	Quote string `json:"quote"`
}
type blockID struct {
	doc   string
	block int
}

func (p passage) timeBlock() *temporalBlock {
	return &temporalBlock{Block: p.Block, Text: p.Text, Artifacts: p.participants, passage: p}
}

func (v *View) timeBlocks() map[blockID]*temporalBlock {
	blocks := map[blockID]*temporalBlock{}
	for _, section := range v.passages {
		for _, p := range section {
			if len(p.participants) > 0 {
				blocks[blockID{p.Document, p.Block}] = p.timeBlock()
			}
		}
	}
	return blocks
}

func (v *View) temporalGroups() []temporalGroup {
	var groups []temporalGroup
	hints := v.temporalHints()
	size := 0
	for _, s := range v.Sections {
		for _, p := range v.passages[s.Path] {
			if len(p.participants) == 0 {
				continue
			}
			b := p.timeBlock()
			b.hints = hints[blockID{p.Document, p.Block}]
			if len(groups) == 0 || groups[len(groups)-1].Document != p.Document || len(groups[len(groups)-1].Blocks) >= 24 || size+len(b.Text) > 16000 {
				groups = append(groups, temporalGroup{Stage: "temporal", Document: p.Document})
				size = 0
			}
			g := &groups[len(groups)-1]
			g.Blocks = append(g.Blocks, b)
			size += len(b.Text)
		}
	}
	return groups
}

func (b *temporalBlock) cite(quote string) (*Citation, error) {
	if b == nil {
		return nil, validationIssue("block outside assigned window")
	}
	if blank(quote) {
		return nil, validationIssue("empty quote")
	}
	pos := strings.Index(b.Text, quote)
	if pos < 0 {
		return nil, validationIssue(fmt.Sprintf("quote is not verbatim in block %d", b.Block))
	}
	if pos != strings.LastIndex(b.Text, quote) {
		return nil, validationIssue(fmt.Sprintf("quote occurs more than once in block %d", b.Block))
	}
	p := b.passage
	start := p.start + pos
	id := synthesisID("quote", p.Document, p.revision, p.sha, p.fragment, start, quote)
	e := evidence{Schema: "genesis.evidence/v1", ID: id, DocumentID: p.Document, Revision: p.revision, SourceSHA: p.sha, Fragment: p.fragment, Start: start, End: start + len(quote), Quote: quote}
	return &Citation{evidence: e, Block: p.Block, Path: p.path, Section: p.Section}, nil
}

const unknownEnd = 100000000

func dayBound(value string, end bool) (int, error) {
	if value == "" {
		if end {
			return unknownEnd, nil
		}
		return 0, nil
	}
	layout := map[int]string{4: "2006", 7: "2006-01", 10: "2006-01-02"}[len(value)]
	d, err := time.Parse(layout, value)
	if err != nil || d.Year() < 1 || d.Format(layout) != value {
		if end {
			return 0, validationIssue("invalid end date, expected YYYY, YYYY-MM or YYYY-MM-DD")
		}
		return 0, validationIssue("invalid start date, expected YYYY, YYYY-MM or YYYY-MM-DD")
	}
	if end {
		switch len(value) {
		case 4:
			d = d.AddDate(1, 0, -1)
		case 7:
			d = d.AddDate(0, 1, -1)
		}
	}
	return d.Year()*10000 + int(d.Month())*100 + d.Day(), nil
}
func (e EventTime) bounds() (int, int, error) {
	a, err := dayBound(e.Start, false)
	if err != nil {
		return 0, 0, err
	}
	b, err := dayBound(e.End, true)
	if err != nil {
		return 0, 0, err
	}
	if a > b {
		return 0, 0, validationIssue("reversed interval, start is after end")
	}
	return a, b, nil
}
func (e EventTime) String() string {
	interval := e.Start
	switch {
	case e.Start == "" && e.End == "":
		interval = "?"
	case e.Start == "":
		interval = "… – " + e.End
	case e.End == "":
		interval = e.Start + " – …"
	case e.Start != e.End:
		interval = e.Start + " – " + e.End
	}
	if e.Approximate {
		interval = "≈ " + interval
	}
	return interval + " · " + e.Axis + " · " + e.Label
}
func (e Event) key() string {
	return synthesisID("event", e.Artifact, normalizeQuery(e.Label), e.Axis, e.Start, e.End, e.Approximate, e.Source.ID)
}
func (l TemporalLink) key() string {
	return synthesisID("temporal-link", l.From, l.Kind, l.To, l.Source.ID)
}

// A schema violation can contain arbitrary property names and submitted values.
// Only known paths and the validator's rule code are safe to log or send back.
var temporalField = regexp.MustCompile(`^(events|links|verdicts)(\.[0-9]+(\.(key|artifact|label|axis|start|end|approximate|confidence|reason|block|quote|from|to|kind|id|decision))?)?$`)

func temporalSchemaIssue(err error) validationIssue {
	var v *schemas.Violation
	if !errors.As(err, &v) {
		return validationIssue("invalid temporal response schema")
	}
	if temporalField.MatchString(v.Field) {
		return validationIssue("schema " + v.Rule + " at " + v.Field)
	}
	return validationIssue("schema " + v.Rule)
}

func temporalIssue(collection string, index int, detail validationIssue) validationIssue {
	return validationIssue(fmt.Sprintf("%s[%d] %s", collection, index, detail))
}

type temporalOccurrence struct {
	Key string `json:"key"`
	EventTime
	temporalQuote
}

type temporalOrder struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
	temporalQuote
}

type temporalAnswerData struct {
	Events []temporalOccurrence `json:"events"`
	Links  []temporalOrder      `json:"links"`
}

func (g *temporalGroup) extract(raw []byte) error {
	var reply temporalAnswerData
	if err := wire.Decode(raw, &reply); err != nil {
		return err
	}
	blocks := map[int]*temporalBlock{}
	for _, b := range g.Blocks {
		blocks[b.Block] = b
	}
	keys := map[string]string{}
	window := map[string]bool{}
	seen := map[string]bool{}
	var events []Event
	var links []TemporalLink
	for i, item := range reply.Events {
		issue := func(detail validationIssue) error { return temporalIssue("events", i, detail) }
		b := blocks[item.Block]
		switch {
		case b == nil:
			return issue("block outside assigned window")
		case b.Artifacts[item.Artifact] == "":
			return issue(validationIssue(fmt.Sprintf("artifact not listed in block %d", b.Block)))
		case blank(item.Key):
			return issue("empty event key")
		case keys[item.Key] != "":
			return issue("duplicate event key")
		case blank(item.Label):
			return issue("empty label")
		case blank(item.Reason):
			return issue("empty reason")
		}
		if _, _, err := item.bounds(); err != nil {
			return issue(safeIssue(err))
		}
		c, err := b.cite(item.Quote)
		if err != nil {
			return issue(safeIssue(err))
		}
		e := Event{Schema: "genesis.event/v1", EventTime: item.EventTime, Source: c}
		e.ID = e.key()
		if seen[e.ID] {
			return issue("duplicate temporal event")
		}
		seen[e.ID] = true
		keys[item.Key] = e.ID
		window[item.Key] = g.second != nil && item.Block >= g.second.First
		events = append(events, e)
	}
	for i, item := range reply.Links {
		issue := func(detail validationIssue) error { return temporalIssue("links", i, detail) }
		switch {
		case keys[item.From] == "":
			return issue("unknown from event key")
		case keys[item.To] == "":
			return issue("unknown to event key")
		case item.From == item.To:
			return issue("link requires two distinct events")
		case g.second != nil && (window[item.From] != window[item.To] || window[item.From] != (item.Block >= g.second.First)):
			return issue("link and both events must belong to the same window")
		case blank(item.Reason):
			return issue("empty reason")
		}
		c, err := blocks[item.Block].cite(item.Quote)
		if err != nil {
			return issue(safeIssue(err))
		}
		l := TemporalLink{From: keys[item.From], To: keys[item.To], Kind: item.Kind, Source: c, Reason: item.Reason}
		l.ID = l.key()
		if seen[l.ID] {
			return issue("duplicate temporal link")
		}
		seen[l.ID] = true
		links = append(links, l)
	}
	g.Events, g.Links = events, links
	return nil
}

func (g *temporalGroup) review(raw []byte) error {
	return g.reviewVerdicts(raw, false)
}

// An omitted verdict can be recovered only when acceptance was impossible
// independently of the reviewer. Keep the missing verdict distinct from an AI
// decision and require a complete, valid chronology before publishing.
func (g *temporalGroup) reviewVerdicts(raw []byte, exhausted bool) error {
	var reply struct {
		Verdicts []struct{ ID, Decision, Reason string }
	}
	if err := wire.Decode(raw, &reply); err != nil {
		return err
	}
	if want := len(g.Events) + len(g.Links); !exhausted && len(reply.Verdicts) != want {
		return validationIssue(fmt.Sprintf("expected %d verdicts, received %d", want, len(reply.Verdicts)))
	}
	decisions := map[string][]Judgment{}
	for i, d := range reply.Verdicts {
		if blank(d.Reason) {
			return temporalIssue("verdicts", i, "empty reason")
		}
		if decisions[d.ID] != nil {
			return temporalIssue("verdicts", i, "duplicate temporal decision")
		}
		decisions[d.ID] = []Judgment{judgment("ai", d.Decision, d.Reason)}
	}
	events, links := slices.Clone(g.Events), slices.Clone(g.Links)
	active := make(map[string]bool, len(events))
	for i, e := range events {
		h := decisions[e.ID]
		delete(decisions, e.ID)
		if h == nil {
			if !exhausted || e.Confidence == "high" {
				return temporalIssue("events", i, "missing event verdict")
			}
			h = []Judgment{judgment("validator", "ambiguous", "Missing verdict after retries. Event confidence is below high.")}
		}
		if accepted(h) && e.Confidence != "high" {
			if !exhausted {
				return temporalIssue("events", i, "only high-confidence events may be accepted")
			}
			h = append(h, judgment("validator", "ambiguous", "AI acceptance withheld after retries. Event confidence is below high."))
		}
		events[i].History = h
		active[e.ID] = accepted(h)
	}
	for i, l := range links {
		from, hasFrom := active[l.From]
		to, hasTo := active[l.To]
		if !hasFrom || !hasTo {
			return temporalIssue("links", i, "unknown endpoint")
		}
		h := decisions[l.ID]
		delete(decisions, l.ID)
		if h == nil {
			if !exhausted || from && to {
				return temporalIssue("links", i, "missing temporal link verdict")
			}
			h = []Judgment{judgment("validator", "ambiguous", "Missing link verdict after retries. Both events must be accepted.")}
		} else if accepted(h) && (!from || !to) {
			h = append(h, judgment("validator", "ambiguous", "AI link acceptance withheld. Both events must be accepted."))
		}
		links[i].History = h
	}
	if len(decisions) != 0 {
		return validationIssue("unknown temporal decision ID")
	}
	if _, _, err := chronology(events, links, true); err != nil {
		return err
	}
	g.Events, g.Links = events, links
	return nil
}

// Only Temporal may start with a validator decision after a missing verdict.
// The validator can withhold an acceptance but can never grant one.
func validTemporalHistory(h []Judgment, eligible bool) bool {
	if len(h) == 0 {
		return false
	}
	for i, j := range h {
		if blank(j.Reason) || j.At.IsZero() {
			return false
		}
		switch j.Actor {
		case "ai":
			if i != 0 || !eligible && j.Decision == "accept" && (len(h) < 2 || h[1].Actor != "validator") {
				return false
			}
		case "validator":
			if eligible || j.Decision != "ambiguous" || i > 1 || i == 1 && (h[0].Actor != "ai" || h[0].Decision != "accept") {
				return false
			}
		case "manual":
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// Linearize only for display. Explicit precedence constrains the ordering,
// and calendar dates break ties. Unknown dates remain unknown.
func chronology(events []Event, links []TemporalLink, strict bool) ([]Event, []TemporalLink, error) {
	type interval struct{ lo, hi int }
	dates := map[string]interval{}
	byID := map[string]Event{}
	var ordered []Event
	for _, e := range events {
		if !accepted(e.History) {
			continue
		}
		a, b, err := e.bounds()
		if err != nil {
			return nil, nil, err
		}
		dates[e.ID] = interval{a, b}
		byID[e.ID] = e
		ordered = append(ordered, e)
	}
	var active []TemporalLink
	prior := map[string][]string{}
	for i, l := range links {
		if !accepted(l.History) {
			continue
		}
		x, y := l.From, l.To
		if l.Kind == "after" {
			x, y = y, x
		}
		a, ok := dates[x]
		b, other := dates[y]
		if !ok || !other {
			if strict {
				return nil, nil, temporalIssue("links", i, "accepted link requires two accepted events")
			}
			continue
		}
		invalid := false
		switch l.Kind {
		case "before", "after":
			invalid = a.lo > b.hi
			prior[y] = append(prior[y], x)
		case "during":
			invalid = a.lo != 0 && a.lo < b.lo || a.hi != unknownEnd && a.hi > b.hi
		case "overlaps":
			invalid = a.lo > b.hi || b.lo > a.hi
		default:
			return nil, nil, temporalIssue("links", i, "invalid temporal link type")
		}
		if invalid {
			return nil, nil, temporalIssue("links", i, "temporal link contradicts dates, mark it ambiguous or reject it")
		}
		active = append(active, l)
	}
	rank := func(id string) int {
		d := dates[id]
		if d.lo == 0 {
			return d.hi
		}
		return d.lo
	}
	slices.SortFunc(ordered, func(a, b Event) int {
		return cmp.Or(cmp.Compare(rank(a.ID), rank(b.ID)), compareFact(Fact{Source: a.Source, ID: a.ID}, Fact{Source: b.Source, ID: b.ID}))
	})
	state := map[string]int{}
	var result []Event
	var visit func(string) error
	visit = func(id string) error {
		switch state[id] {
		case 1:
			return validationIssue("cyclic before/after links, mark uncertain links ambiguous")
		case 2:
			return nil
		}
		state[id] = 1
		d := dates[id]
		for _, prev := range prior[id] {
			if err := visit(prev); err != nil {
				return err
			}
			d.lo = max(d.lo, dates[prev].lo)
		}
		if d.lo > d.hi {
			return validationIssue("temporal order contradicts date bounds")
		}
		dates[id] = d
		state[id] = 2
		result = append(result, byID[id])
		return nil
	}
	for _, e := range ordered {
		if err := visit(e.ID); err != nil {
			return nil, nil, err
		}
	}
	return result, active, nil
}

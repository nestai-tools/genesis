package analysis

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
)

type draftReview struct {
	kind, class    string
	forced         map[int]string
	sample, cached bool
}

var invalidRow = regexp.MustCompile(`^(assertions|relations)\[([0-9]+)\] `)

// Keep only rows independently accepted by the ordinary validator. If an
// invalid row cannot be assigned to a source block unambiguously, abandon
// local recovery. Entity/mention dependencies and citations stay immutable.
func isolateInvalid(ticket string, raw []byte, blocks []InputBlock, validateDraft func(string, []byte) error) (map[int]string, error) {
	var data map[string][]map[string]any
	if e := validate("knowledge-batch.response", raw, &data); e != nil {
		return nil, e
	}
	flagged := map[int]string{}
	total := len(data["assertions"]) + len(data["relations"])
	for removed := 0; removed < min(total, 33); removed++ {
		frame, e := wire.Marshal(data)
		if e != nil {
			return nil, e
		}
		err := validateDraft(ticket, frame)
		if err == nil {
			if removed == 0 {
				return nil, errors.New("partial draft has no invalid rows")
			}
			return flagged, nil
		}
		m := invalidRow.FindStringSubmatch(string(safeIssue(err)))
		if m == nil {
			return nil, err
		}
		rows := data[m[1]]
		i, e := strconv.Atoi(m[2])
		if e != nil || i >= len(rows) {
			return nil, err
		}
		idx, ok := literalIndex(rows[i]["evidence"])
		if !ok {
			idx, ok = literalIndex(rows[i]["e"])
		}
		if !ok || idx >= len(data["evidence"]) {
			return nil, err
		}
		id, ok := literalIndex(data["evidence"][idx]["block"])
		if !ok || !slices.ContainsFunc(blocks, func(b InputBlock) bool { return b.ID == id }) {
			return nil, err
		}
		flagged[id] += fmt.Sprintf(" Recheck missing %s in this block (%s).", m[1], safeIssue(err))
		data[m[1]] = slices.Delete(rows, i, i+1)
	}
	return nil, errors.New("no independently valid subset")
}

var contactAddress = regexp.MustCompile(`(?i)[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}`)

// Compare facts to source values within the same block. A quote alone does
// not establish coverage. These are review hints, never automatic assertions.
func (in coverageInput) supplementGaps(gaps []coverageGap, forced map[int]string) []coverageGap {
	reasons := map[int]string{}
	for _, g := range gaps {
		reasons[g.Block] = g.Reason
	}
	facts := in.factsByBlock()
	for _, b := range in.Blocks {
		id := b.ID
		reasons[id] += forced[id]
		text := facts[id]
		values := map[string]bool{}
		for _, n := range literals(text) {
			values[n.value] = true
		}
		for _, n := range factNumber.FindAllString(text, -1) {
			values[strings.ReplaceAll(strings.Join(strings.Fields(n), ""), ",", ".")] = true
		}
		for _, n := range literals(b.Text) {
			if !values[n.value] {
				reasons[id] += " Recheck missing numeric limits, amounts and dates."
				break
			}
		}
		for _, e := range contactAddress.FindAllString(b.Text, -1) {
			if !strings.Contains(strings.ToLower(text), strings.ToLower(e)) {
				reasons[id] += " Check the missing contact address."
				break
			}
		}
	}
	var out []coverageGap
	for _, b := range in.Blocks {
		if r := strings.TrimSpace(reasons[b.ID]); r != "" {
			out = append(out, coverageGap{b.ID, r})
		}
	}
	return out
}

var factNumber = regexp.MustCompile(quantity)

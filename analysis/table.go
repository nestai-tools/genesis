package analysis

import (
	"regexp"
	"strings"
)

// Table boundaries are transport hints only. offsets starts at zero and
// ends at len(text), so the first and last parts also own any surrounding text.
type tableRows struct {
	header  string
	offsets []int
}

type tablePart struct {
	FirstRow  int    `json:"first_row"`
	LastRow   int    `json:"last_row"`
	Header    string `json:"header"`
	TotalRows int    `json:"total_rows"`
}

type rowRange struct {
	table      *tableRows
	start, end int
}

func (r rowRange) part() *tablePart {
	return &tablePart{FirstRow: r.start + 1, LastRow: r.end, Header: r.table.header, TotalRows: len(r.table.offsets) - 1}
}

// Small enough for dense indexes that yield multiple claims per row. On a
// provider deadline, halve again down to a single complete row.
const rowsPerCall = 24

var (
	texTable  = regexp.MustCompile(`\\begin\{(longtable|tabular\*?|tabularx)\}`)
	texRowEnd = regexp.MustCompile(`\\\\\*?(\[[^]]*\])?\s*(\\hline\s*)?$`)
	pipeRule  = regexp.MustCompile(`^\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)+\|?$`)
)

// Recognize only explicit row boundaries. In particular a TeX newline can
// occur inside a cell or an equation. Leave ambiguous nested tables alone.
func parseTable(text string) *tableRows {
	if m := texTable.FindStringSubmatchIndex(text); m != nil {
		start := m[0]
		end := strings.Index(text[start:], `\end{`+text[m[2]:m[3]]+"}")
		if end < 0 {
			return nil
		}
		body := text[start : start+end]
		if strings.Contains(body[1:], `\begin{`) {
			return nil
		}
		at := start
		for _, marker := range []string{`\endfirsthead`, `\endhead`, `\endfoot`, `\endlastfoot`} {
			if i := strings.LastIndex(body, marker); i >= 0 {
				at = max(at, start+i+len(marker))
			}
		}
		pos := at
		var ends []int
		var row strings.Builder
		for line := range strings.SplitAfterSeq(text[at:start+end], "\n") {
			pos += len(line)
			if strings.HasPrefix(strings.TrimSpace(line), "%") {
				continue
			}
			row.WriteString(line)
			if !texRowEnd.MatchString(strings.TrimSpace(line)) {
				continue
			}
			if strings.Contains(row.String(), "&") {
				ends = append(ends, pos)
			}
			row.Reset()
		}
		if len(ends) < 2 {
			return nil
		}
		// Include a preceding caption or column explanation when short.
		if start < 1024 {
			start = 0
		}
		header := text[start:at]
		if at == m[0] {
			// A tabular without an explicit head may begin directly with
			// data. Keep row one in its assigned range in either case.
			header = text[start:ends[0]]
		}
		return newTableRows(text, header, ends)
	}
	lines := strings.SplitAfter(text, "\n")
	if len(lines) < 4 || !strings.Contains(lines[0], "|") || !pipeRule.MatchString(strings.TrimSpace(lines[1])) {
		return nil
	}
	pos := len(lines[0]) + len(lines[1])
	header := text[:pos]
	var ends []int
	for _, line := range lines[2:] {
		if strings.TrimSpace(line) == "" {
			break
		}
		if !strings.Contains(line, "|") {
			return nil
		}
		pos += len(line)
		ends = append(ends, pos)
	}
	return newTableRows(text, header, ends)
}

func newTableRows(text, header string, ends []int) *tableRows {
	if len(ends) < 2 || len(header) > 4096 {
		return nil
	}
	offsets := append([]int{0}, ends...)
	offsets[len(ends)] = len(text)
	return &tableRows{header: header, offsets: offsets}
}

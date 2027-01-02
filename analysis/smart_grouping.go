package analysis

import (
	"regexp"
	"strings"
)

// These are soft extraction costs, not token estimates. They limit how many
// independent assertions one reply is likely to contain. Byte, block and
// section limits are still enforced by ranges, including on partial sections.
const groupCostLimit = 24

var dependentClause = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:jeśli|jeżeli|chyba że|z wyjątkiem|wyjątek|o ile|pod warunkiem|z pkt|zgodnie z|unless|except|provided that|referred to)(?:$|[^\pL])`)

type sectionLoad struct {
	cost          int
	linked, table bool
}

func (s *session) sectionLoad(sec section, start int) sectionLoad {
	load := sectionLoad{cost: 1}
	for _, item := range sec.Layout {
		switch item.Kind {
		case "table", "diagram":
			load.table = true
		case "field", "repeating_group":
			load.cost++
		}
	}
	for _, b := range s.blocks[max(start, sec.First-1):sec.Last] {
		text := s.text(b)
		if parseTable(text) != nil {
			load.table = true
		}
		if dependentClause.MatchString(text) {
			load.linked = true
			load.cost++
		}
		load.cost += len(literals(text)) + (len(text)-1)/500
		if load.cost >= groupCostLimit || load.table {
			break
		}
	}
	return load
}

func shareTopic(a, b []string) bool {
	for _, x := range a {
		for _, y := range b {
			if strings.EqualFold(strings.TrimSpace(x), strings.TrimSpace(y)) {
				return true
			}
		}
	}
	return false
}

// Choose a section cap before applying the ordinary hard limits. Keep
// related paragraphs together and isolate tables for the native row splitter.
// A validated, cached outline takes precedence over local topic boundaries.
func (s *session) groupCap(sections []section, start, cap int, ends map[int]bool) int {
	cost := 0
	for i, sec := range sections[:cap] {
		load := s.sectionLoad(sec, start)
		if load.table {
			return max(i, 1)
		}
		if i > 0 {
			prev := sections[i-1]
			if ends[prev.Last] {
				return i
			}
			if ends == nil && !load.linked && i >= 4 && len(prev.Topics) > 0 && len(sec.Topics) > 0 && !shareTopic(prev.Topics, sec.Topics) {
				return i
			}
			limit := groupCostLimit
			if load.linked {
				limit += 4
			}
			if cost+load.cost > limit {
				return i
			}
		}
		cost += load.cost
	}
	return cap
}

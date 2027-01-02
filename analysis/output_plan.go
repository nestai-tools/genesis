package analysis

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Estimate the serialized answer, independently of the prompt's byte budget.
// These weights are soft costs for a fact, a relation and a short verbatim
// quote with its JSON keys. A quote may support both a fact and a relation.
// Never truncate a block, a row or the model's list of findings to fit.
type outputPlan struct {
	facts, relations, citations, entities int
}

var clauseBreak = regexp.MustCompile(`[.!?;][\t ]+|\n+`)

func forecastOutput(blocks []InputBlock) outputPlan {
	var p outputPlan
	for _, b := range blocks {
		text := strings.TrimSpace(b.Text)
		if text == "" {
			continue
		}
		// Count each quantity even when there are too many for the compact
		// literal dictionary. Account for dense rows and unpunctuated prose.
		clauses := 1 + len(clauseBreak.FindAllStringIndex(text, -1))
		facts := max(clauses, len(literals(text)), (utf8.RuneCountInString(text)+299)/300)
		links := len(dependentClause.FindAllStringIndex(text, -1))
		if bindingRule.MatchString(text) {
			links++
		}
		p.facts += facts
		p.relations += links
		p.citations += max(facts, links)
		p.entities += 1 + facts/4
	}
	return p
}

func (p outputPlan) tokens() int {
	// Envelope, assertions, relations, evidence, and entities with mentions.
	return 48 + 50*p.facts + 40*p.relations + 46*p.citations + 88*p.entities
}

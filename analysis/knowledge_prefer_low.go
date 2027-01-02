package analysis

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// With --prefer-low, short instructions and simple conditions may be
// extracted cheaply. Multiple linked clauses, exceptions, financial limits,
// legal chains, tabular data and deadlines still need the stronger profile.
var protectedClause = regexp.MustCompile(`(?i)(?:chyba że|z wyjątkiem|wyjąt(?:ek|k)|z wyłączeniem|z zastrzeżeniem|pod warunkiem|nie przysługu|zakaz|nie dopuszcza|odsetk|sankcj|najpóźniej|nie później|nie mniej niż|nie więcej niż|przekroczy|przekracza|co najmniej|at least|at most|deadline|punktacj|[€$£]\s*\d|\d[\s\pZ]*(?:%|€|pln|eur|usd|zł|dni|godzin|miesięcy|tygodni|lata|lat\b|punkt|days|months|years)|unless|except|provided that|no later than|subject to|not eligible|must not)`)
var negativeRule = regexp.MustCompile(`(?i)(?:niekwalifikow|nie kwalifik|nie może|nie należy)`)
var legalReference = regexp.MustCompile(`(?i)(?:\x{00a7}|(?:^|[^\pL])(?:art\.|ust\.|pkt\.?|article|paragraf)\s*\d)`)
var lowConditional = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:jeśli|jeżeli|w przypadku|o ile|gdy|if|when)(?:$|[^\pL])`)

func lowCandidate(blocks []InputBlock, sections []section, values batchLiterals, table bool) bool {
	if table || len(blocks) == 0 || len(blocks) > 48 {
		return false
	}
	for _, sec := range sections {
		title := normalizeQuery(sec.Title)
		if protectedClause.MatchString(title) || len(legalReference.FindAllStringIndex(title, 2)) > 1 {
			return false
		}
		for _, l := range sec.Layout {
			if l.Block > 0 && (l.Block < blocks[0].ID || l.Block > blocks[len(blocks)-1].ID) {
				continue
			}
			if l.Kind == "table" || l.Kind == "diagram" {
				return false
			}
		}
	}
	size, refs, conditions, quantities, negatives := 0, 0, 0, 0, 0
	for _, b := range blocks {
		text := normalizeQuery(b.Text)
		n := utf8.RuneCountInString(text)
		size += n
		if n > 1300 || size > 3500 || parseTable(b.Text) != nil || protectedClause.MatchString(text) {
			return false
		}
		refs += len(legalReference.FindAllStringIndex(text, 2))
		negatives += len(negativeRule.FindAllStringIndex(text, 2))
		count := len(lowConditional.FindAllStringIndex(text, 3))
		if count > 2 {
			return false
		}
		conditions += count
		quantities += len(values.spans[b.ID])
		if refs >= 2 || conditions > 4 || negatives > 1 || quantities > 1 {
			return false
		}
	}
	if negatives > 0 && (size > 2000 || quantities > 0) {
		return false
	}
	if conditions > 2 {
		return refs+quantities+negatives == 0 && size <= 2000
	}
	return refs+conditions+quantities+negatives <= 2
}

var lowURL = regexp.MustCompile(`(?i)https?://[^\s<>"\x60\[\]]+`)

// Escalate omissions with a clear source signal. Do not compare wording:
// inflections and paraphrases belong to the subsequent verification stage.
func lowCoverage(blocks []InputBlock, sections []section, d *delta, bindings draftBindings) error {
	covered := map[int]bool{}
	for _, e := range d.Evidence {
		covered[bindings[e.ID].owned.ID] = true
	}
	fields := map[int]bool{}
	for _, s := range sections {
		for _, l := range s.Layout {
			if l.Kind == "field" {
				fields[l.Block] = true
			}
		}
	}
	var facts strings.Builder
	for _, a := range d.Assertions {
		facts.WriteString(a.Value + "\n")
	}
	for _, a := range d.Artifacts {
		facts.WriteString(a.Label + "\n" + a.Description + "\n")
	}
	for _, m := range d.Mentions {
		facts.WriteString(m.Name + "\n")
	}
	for _, b := range blocks {
		text := normalizeQuery(b.Text)
		if !covered[b.ID] && text != "" && (fields[b.ID] || lowConditional.MatchString(text) || (len(d.Evidence) == 0 && utf8.RuneCountInString(text) >= 80)) {
			return validationIssue("include evidence for substantive fields and conditions in every applicable block")
		}
		for _, url := range lowURL.FindAllString(b.Text, -1) {
			if !strings.Contains(facts.String(), strings.TrimRight(url, ".,;:!?)}")) {
				return validationIssue("preserve the full source URLs as facts where relevant")
			}
		}
	}
	return nil
}

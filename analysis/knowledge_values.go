package analysis

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Only marked quantities and unambiguous date formats. Bare numbers can be
// identifiers, page numbers or legal references. Keep the original bounds to
// check that a confirmation actually cites the selected occurrence.
const quantity = `(?:[0-9]{1,3}(?:[ \x{00a0}\x{202f}][0-9]{3})+|[0-9]+)(?:[.,][0-9]+)?`
const unit = `(?:%|PLN|EUR|USD|zł|znak(?:ów|i)?|cyfr(?:y)?|characters?|digits?)`

var literalPattern = regexp.MustCompile(`(?i)([0-9]{4}-[0-9]{2}-[0-9]{2}|[0-9]{1,2}\.[0-9]{1,2}\.[0-9]{4})|(?:min(?:imalnie|imum)?|ma(?:ks|x)(?:ymalnie|imum)?|co najmniej|nie więcej niż|at least|at most)\.?[ \t]+(` + quantity + `)(?:[ \t]*` + unit + `)?|(` + quantity + `)[ \t]*` + unit)

type literal struct {
	value      string
	start, end int
}

func literals(text string) []literal {
	var result []literal
	for _, m := range literalPattern.FindAllStringSubmatchIndex(text, -1) {
		before, _ := utf8.DecodeLastRuneInString(text[:m[0]])
		after, _ := utf8.DecodeRuneInString(text[m[1]:])
		if unicode.IsLetter(before) || unicode.IsDigit(before) || strings.ContainsRune(".,-−+/", before) ||
			unicode.IsLetter(after) || unicode.IsDigit(after) || after == '/' {
			continue
		}
		if (after == '.' || after == ',') && m[1]+1 < len(text) && text[m[1]+1] >= '0' && text[m[1]+1] <= '9' {
			continue
		}
		var value string
		if m[2] >= 0 {
			format := "2006-01-02"
			if strings.Contains(text[m[0]:m[1]], ".") {
				format = "2.1.2006"
			}
			d, err := time.Parse(format, text[m[0]:m[1]])
			if err != nil {
				continue
			}
			value = d.Format("2006-01-02")
		} else {
			from, to := m[4], m[5]
			if from < 0 {
				from, to = m[6], m[7]
			}
			raw := text[from:to]
			// A lone separator before three digits is ambiguous (1,000).
			if sep := strings.IndexAny(raw, ".,"); sep >= 0 && len(raw)-sep == 4 {
				continue
			}
			value = strings.ReplaceAll(strings.Join(strings.Fields(raw), ""), ",", ".")
		}
		result = append(result, literal{value, m[0], m[1]})
	}
	return result
}

type batchLiterals struct {
	blocks map[int]string
	spans  map[int][]literal
	values map[int][]string
}

func findLiterals(blocks []InputBlock) batchLiterals {
	b := batchLiterals{map[int]string{}, map[int][]literal{}, map[int][]string{}}
	for _, block := range blocks {
		b.blocks[block.ID] = block.Text
		hits := literals(block.Text)
		if len(hits) == 0 || len(hits) > 32 {
			continue
		}
		b.spans[block.ID] = hits
		for _, h := range hits {
			b.values[block.ID] = append(b.values[block.ID], h.value)
		}
	}
	return b
}

const valueInstructions = `
values lists normalized numbers and dates by block in source order. Check meaning, units and exceptions against the text. Confirm supported assertions as {"s":"subject key","p":"predicate","i":0,"e":0}, i indexing values for the cited block and e indexing evidence (both zero-based). Cite the full marked expression. Use ordinary assertions for other values. Never infer a fact from this list alone.`

// Expand local references before normal ownership, quote and domain checks.
func (b batchLiterals) expand(data map[string][]map[string]json.RawMessage) error {
	citations := data["evidence"]
	for j, c := range citations {
		var block int
		var quote string
		if json.Unmarshal(c["block"], &block) != nil || json.Unmarshal(c["quote"], &quote) != nil {
			return knowledgeIssue("evidence", j, "invalid block or quotation")
		}
		if quote == "@full" && !strings.Contains(b.blocks[block], quote) {
			text := strings.TrimSpace(b.blocks[block])
			if len(text) == 0 || len(text) > 600 {
				return knowledgeIssue("evidence", j, "expected a supplied short block for @full")
			}
			c["quote"], _ = json.Marshal(text)
		}
	}
	for j, a := range data["assertions"] {
		if a["i"] == nil {
			continue
		}
		var e, i, block int
		var quote string
		if json.Unmarshal(a["e"], &e) != nil || e < 0 || e >= len(citations) {
			return knowledgeIssue("assertions", j, "invalid zero-based evidence index")
		}
		c := citations[e]
		if json.Unmarshal(c["block"], &block) != nil || json.Unmarshal(a["i"], &i) != nil || i < 0 || i >= len(b.spans[block]) {
			return knowledgeIssue("assertions", j, "invalid local value index for cited block")
		}
		h := b.spans[block][i]
		if err := json.Unmarshal(c["quote"], &quote); err != nil {
			return err
		}
		start := strings.Index(b.blocks[block], quote)
		if start < 0 || h.start < start || h.end > start+len(quote) {
			return knowledgeIssue("assertions", j, "quotation must include the selected expression")
		}
		value, _ := json.Marshal(h.value)
		data["assertions"][j] = map[string]json.RawMessage{"subject": a["s"], "predicate": a["p"], "value": value, "evidence": a["e"]}
	}
	return nil
}

// Reserve the light model for short, mostly structured inputs. An unknown
// document, dense prose or a legal exception stays on the main model.
func simpleKnowledge(blocks []InputBlock, sections []section, values batchLiterals) bool {
	fields := map[int]bool{}
	for _, s := range sections {
		for _, l := range s.Layout {
			switch l.Kind {
			case "field":
				fields[l.Block] = true
			case "diagram", "table":
				return false
			}
		}
	}
	size, marked := 0, 0
	for _, b := range blocks {
		size += len(b.Text)
		if size > 6000 || len(b.Text) > 400 || parseTable(b.Text) != nil {
			return false
		}
		text := normalizeQuery(b.Text)
		for _, condition := range []string{"z wyjątkiem", "z wyłączeniem", "chyba że", "pod warunkiem", "art.", "§", "unless ", "except ", "provided that", "subject to "} {
			if strings.Contains(text, condition) {
				return false
			}
		}
		if fields[b.ID] || len(values.spans[b.ID]) > 0 {
			marked++
		}
	}
	return marked > 0 && marked*3 >= len(blocks)
}

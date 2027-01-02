package analysis

import (
	"hash/crc32"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

// Shared by this knowledge pass only. Store counters by bounded content kind,
// never source text, model output or document identifiers.
type extractionLearning struct {
	mu    sync.Mutex
	kinds map[string]kindHistory
}

type kindHistory struct {
	boost, clean, reserve int
}

func (l *extractionLearning) history(kind string) kindHistory {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.kinds[kind]
}

// Unchecked, plausible-looking answers must not erase a signal from a
// stronger reader. Expire a promotion only after three clean audited samples.
func (l *extractionLearning) observe(kind string, failed, length, checked bool) {
	if !failed && !length && !checked {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.kinds == nil {
		l.kinds = make(map[string]kindHistory)
	}
	h := l.kinds[kind]
	switch {
	case length:
		h.reserve = min(2, h.reserve+1)
		h.clean = 0
	case failed:
		h.boost = min(2, h.boost+1)
		h.clean = 0
	case checked:
		h.clean++
		if h.clean >= 3 {
			h.clean = 0
			h.boost = max(0, h.boost-1)
			h.reserve = max(0, h.reserve-1)
		}
	}
	l.kinds[kind] = h
}

var effortLevels = []string{"fast", "low", "medium", "high", "extreme"}
var effortClasses = []string{"fast", "low", "normal", "hard", "rescue"}

func baseClass(level string) string {
	if i := effortIndex(level); i >= 0 {
		return effortClasses[i]
	}
	return ""
}
func effortIndex(level string) int { return slices.Index(effortLevels, level) }

type extractionPlan struct {
	kind, class     string
	answer          int
	split, promoted bool
}

var (
	relatedRule     = regexp.MustCompile(`(?i)(?:wyjąt|zastrzeż|wyłączeni|zależn(?:ie|ości) od|w razie|nie przysługu|nie dopuszcz|zakaz|unless|except|subject to|must not|only if|not eligible)`)
	conflictingRule = regexp.MustCompile(`(?i)(?:w razie sprzeczności|w przypadku rozbieżności|wzajemnie sprzeczne|conflicting (?:rules|provisions)|in case of (?:conflict|discrepancy))`)
	plainContact    = regexp.MustCompile(`(?i)(?:kontakt|contact|e-mail|telefon|phone|@)`)
	listItem        = regexp.MustCompile(`(?m)^\s*(?:[-*•]|\d+[.)])\s+`)
	explicitDate    = regexp.MustCompile(`\b(?:\d{1,2}\.\d{1,2}\.\d{4}|\d{4}-\d{2}-\d{2})\b`)
)

// The model sees only the outline. Check the actual leaf independently,
// especially after a table/section split or a legacy cached grouping.
func (s extractor) predict(blocks []InputBlock, sections []section, part *tablePart, visual bool) extractionPlan {
	hint := s.guidance[sections[0].Last]
	local := forecastOutput(blocks)
	var builder strings.Builder
	table := part != nil
	for _, b := range blocks {
		builder.WriteString(b.Text)
		builder.WriteByte('\n')
		table = table || parseTable(b.Text) != nil
	}
	for _, sec := range sections {
		for _, item := range sec.Layout {
			if item.Block > 0 && (item.Block < blocks[0].ID || item.Block > blocks[len(blocks)-1].ID) {
				continue
			}
			table = table || item.Kind == "table"
			visual = visual || item.Kind == "diagram"
		}
	}
	text := strings.TrimSpace(builder.String())
	n := utf8.RuneCountInString(text)
	kind, level := hint.Kind, effortIndex(hint.Difficulty)
	if level < 0 {
		kind, level = "prose", 2
		switch {
		case len(blocks) == 1 && n <= 90 && !strings.ContainsAny(text, ".?!0123456789@") && !bindingRule.MatchString(text) &&
			(strings.EqualFold(text, sections[0].Title) || strings.HasPrefix(text, "#") || sections[0].Kind == "heading"):
			kind, level = "heading", 0
		case n <= 550 && plainContact.MatchString(text):
			kind, level = "contact", 1
		case n <= 650 && (explicitDate.MatchString(text) || len(literals(text)) > 0):
			kind, level = "literal", 1
		case labelKnowledge.MatchString(text) && n <= 900:
			kind, level = "definition", 1
		case len(listItem.FindAllStringIndex(text, 2)) >= 2:
			kind, level = "list", 1
		}
	}
	if kind == "heading" && (n > 120 || local.facts > 1 || bindingRule.MatchString(text) || len(literals(text)) > 0) {
		kind, level = "prose", max(level, 2)
	}
	if kind != "heading" {
		level = max(1, level)
	}
	if kind == "prose" {
		level = max(2, level)
	}
	if table {
		kind, level = "table", max(level, 2)
	}
	if visual {
		level = max(3, level)
	}
	switch {
	case kind == "conflict" || conflictingRule.MatchString(text):
		kind, level = "conflict", 4
	case kind == "exception" || relatedRule.MatchString(text):
		kind, level = "exception", max(level, 3)
	case kind == "rule" || lowConditional.MatchString(text) || dependentClause.MatchString(text) ||
		negativeRule.MatchString(text) || len(legalReference.FindAllStringIndex(text, 2)) >= 2 ||
		s.domain.Profiles["grants"] != "" && complexGrantRule(text):
		kind, level = "rule", max(level, 3)
	}
	// A group prediction is apportioned, never copied wholesale to every child.
	if hint.lastBlock >= hint.firstBlock && hint.firstBlock > 0 {
		share := func(count int) int {
			num, den := len(blocks), hint.lastBlock-hint.firstBlock+1
			if part != nil && part.TotalRows > 0 {
				num *= part.LastRow - part.FirstRow + 1
				den *= part.TotalRows
			}
			return (count*num + den - 1) / den
		}
		local.facts = max(local.facts, share(hint.Facts))
		local.relations = max(local.relations, share(hint.Relations))
		local.citations = max(local.citations, share(hint.Citations))
	}
	history := s.learning.history(kind)
	// Keep EXTREME for genuine conflicts and repair; a noisy category
	// alone must not move all subsequent calls to the most expensive tier.
	adjusted := max(level, min(3, level+history.boost))
	if adjusted == 4 && s.efforts["rescue"].Generate == nil {
		adjusted = 3
	}
	minimum := 4000
	switch {
	case table:
		minimum = 10000
	case kind == "list" && (local.facts >= 12 || n > 1600):
		minimum = 8000
	case kind == "heading" || ((kind == "list" || kind == "literal" || kind == "contact" || kind == "definition") && n <= 700):
		minimum = 1500
	}
	need := max(minimum, ((local.tokens()*3/2+499)/500)*500)
	reserve := min(10000, need+need*history.reserve/2)
	return extractionPlan{kind: kind, class: effortClasses[adjusted], answer: reserve, split: need > 10000, promoted: adjusted > level}
}

// Stable across restarts. A sample is selected independently of the answer.
func sampleDraft(ticket string) bool { return crc32.ChecksumIEEE([]byte(ticket))%10 == 0 }

// Look for already validated results, child splits and interrupted drafts
// before applying today's recommendation to an older ticket.
func (s extractor) adaptiveTask(class string, in any, instructions string, base Task) (Task, string, StageProvider, error) {
	selected, task := s.efforts[class], base
	seen := map[Settings]bool{}
	for _, name := range append([]string{baseClass(s.run.Effort)}, effortClasses...) {
		provider, ok := s.efforts[name]
		if !ok || seen[provider.Settings] {
			continue
		}
		seen[provider.Settings] = true
		candidate := base
		if provider.Settings != s.run.Settings {
			alt := *s.run
			alt.Settings = provider.Settings
			t, err := makeTask(in, alt, s.schema, instructions, s.delta.StructureSHA)
			if err != nil {
				return Task{}, "", StageProvider{}, err
			}
			candidate = withPages(t, base.Pages)
		}
		cached, err := s.hasBaseWork(candidate.Ticket)
		if err != nil {
			return Task{}, "", StageProvider{}, err
		}
		if cached {
			return candidate, name, provider, nil
		}
		if name == class {
			task = candidate
		}
	}
	return task, class, selected, nil
}

package analysis

import (
	"iter"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/abadojack/whatlanggo"
)

// The language of the accepted text can differ from both the labels and
// the requested answer. Send only reliable language codes to the planner.
func (scope questionScope) sourceLanguages() []string {
	codes := map[string]bool{}
	for _, w := range scope {
		byDoc := map[string][]string{}
		for _, sec := range w.view.Sections {
			for _, b := range w.view.passages[sec.Path] {
				byDoc[b.Document] = append(byDoc[b.Document], b.Text)
			}
		}
		for _, blocks := range byDoc {
			if code := sampleLanguage(blocks); code != "" {
				codes[code] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(codes))
}

func sampleLanguage(blocks []string) string {
	// Spread a bounded sample across the document to avoid relying
	// on a cover, table of contents or publisher's notice.
	var sample strings.Builder
	n := min(32, len(blocks))
	for i := 0; i < n; i++ {
		text := blocks[(2*i+1)*len(blocks)/(2*n)]
		if limit := 4096 / n; len(text) > limit {
			for !utf8.RuneStart(text[limit]) {
				limit--
			}
			text = text[:limit]
		}
		sample.WriteString(text)
		sample.WriteByte(' ')
	}
	if sample.Len() < 128 {
		return ""
	}
	info := whatlanggo.Detect(sample.String())
	if info.IsReliable() {
		if code := info.Lang.Iso6391(); code != "" {
			return code
		}
	}
	return ""
}

// Preserve punctuation inside identifiers, and avoid finding a short name
// in the middle of an unrelated word. Both arguments are normalized.
func containsTerm(text, term string) bool {
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) }
	for start := 0; term != "" && start < len(text); {
		offset := strings.Index(text[start:], term)
		if offset < 0 {
			break
		}
		i := start + offset
		left, _ := utf8.DecodeLastRuneInString(text[:i])
		right, _ := utf8.DecodeRuneInString(text[i+len(term):])
		if !word(left) && !word(right) {
			return true
		}
		start = i + 1
	}
	return false
}

// A catalog alias becomes a search term only if it occurs in current
// evidence for the same entity. Bound expansion even for prolific entities.
func (v *View) sourceAliases(queries []string) []string {
	var aliases []string
	for _, q := range queries {
		for _, n := range v.Entities {
			if normalizeQuery(n.Label) != q && !slices.ContainsFunc(n.Aliases, func(name string) bool { return normalizeQuery(name) == q }) {
				continue
			}
			for _, name := range append([]string{n.Label}, n.Aliases...) {
				term := normalizeQuery(name)
				if utf8.RuneCountInString(term) < 3 || len(term) > 128 || slices.Contains(queries, term) || slices.Contains(aliases, term) {
					continue
				}
				if slices.ContainsFunc(v.Rows[n.ID], func(f Fact) bool {
					return !f.Source.Archived && containsTerm(normalizeQuery(f.Source.Quote), term)
				}) {
					aliases = append(aliases, term)
					if len(aliases) == 4 {
						return aliases
					}
				}
			}
		}
	}
	return aliases
}

// Join an expression in the question to approved predicates or values.
// A quote may cover an entire sentence, so keep its three-word windows
// only as candidates. Another block must independently confirm the wording.
func (v *View) quoteCandidates(question string, anchors []string) map[string]passageKey {
	words := func(text string) []string {
		return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	}
	q := words(question)
	pairs := map[string]bool{}
	for i := 1; i < len(q); i++ {
		pair := q[i-1] + " " + q[i]
		if utf8.RuneCountInString(pair) >= 8 {
			pairs[pair] = true
		}
	}
	candidates := map[string]passageKey{}
	if len(pairs) == 0 {
		return candidates
	}
	matches := func(f Fact) bool {
		// Avoid expanding an incidental pair of words inside a long summary.
		pred := words(f.Predicate)
		for i := 1; i < len(pred); i++ {
			if pairs[pred[i-1]+" "+pred[i]] {
				return true
			}
		}
		return pairs[normalizeQuery(f.Value)]
	}
	for _, n := range v.Entities {
		for _, f := range v.Rows[n.ID] {
			if f.Subject != n.ID || f.Source.Archived || f.Kind == "mention" {
				continue
			}
			if !matches(f) {
				continue
			}
			quote := normalizeQuery(f.Source.Quote)
			// A quote containing the anchor is already covered by the plan.
			if slices.ContainsFunc(anchors, func(q string) bool { return containsTerm(quote, q) }) {
				continue
			}
			for phrase := range sourceTriples(quote) {
				if len(phrase) <= 96 && utf8.RuneCountInString(phrase) >= 11 && !strings.ContainsFunc(phrase, unicode.IsPunct) {
					candidates[phrase] = passageKey{f.Source.Path, f.Source.Block}
					if len(candidates) >= 512 {
						return candidates
					}
				}
			}
		}
	}
	return candidates
}

func sourceTriples(text string) iter.Seq[string] {
	return func(yield func(string) bool) {
		words := strings.Fields(text)
		for i := 2; i < len(words); i++ {
			phrase := strings.TrimFunc(strings.Join(words[i-2:i+1], " "), unicode.IsPunct)
			if !yield(phrase) {
				return
			}
		}
	}
}

// Literal phrases can occur outside any annotated section hit. Search the
// current source blocks once, keeping a single extra queue for the workspace.
func (v *View) supplementPlan(question string, queries []string, selection *passageSelection) []string {
	plan := make([]string, len(queries))
	for i, q := range queries {
		plan[i] = normalizeQuery(q)
	}
	aliases := v.sourceAliases(plan)
	anchors := append(plan, aliases...)
	candidates := v.quoteCandidates(question, anchors)
	confirmed := map[passageKey]string{}
	var hits []passage
	known := map[passageKey]bool{}
	for _, queue := range selection.queues {
		for _, b := range queue {
			known[passageKey{b.path, b.Block}] = true
		}
	}
	for _, sec := range v.Sections {
		for _, b := range v.passages[sec.Path] {
			key := passageKey{b.path, b.Block}
			text := normalizeQuery(b.Text)
			if !slices.ContainsFunc(anchors, func(q string) bool { return utf8.RuneCountInString(q) >= 3 && containsTerm(text, q) }) {
				continue
			}
			hits = append(hits, b)
			if len(candidates) > 0 {
				for phrase := range sourceTriples(text) {
					origin, ok := candidates[phrase]
					if !ok || origin == key {
						continue
					}
					// When several fragments of a quotation recur, the
					// correspondence is ambiguous. Do not guess which to use.
					if prev, seen := confirmed[origin]; seen && prev != phrase {
						confirmed[origin] = ""
					} else {
						confirmed[origin] = phrase
					}
				}
			}
		}
	}
	phrases := slices.Sorted(maps.Values(confirmed))
	phrases = slices.Compact(phrases)
	if len(phrases) > 0 && phrases[0] == "" {
		phrases = phrases[1:]
	}
	extra := append(aliases, phrases[:min(2, len(phrases))]...)
	// An existing queue already covers single-word hits. Reconsider them
	// only for a more specific match, including a confirmed source phrase.
	focus := slices.Clone(extra)
	for _, q := range plan {
		if strings.Contains(q, " ") {
			focus = append(focus, q)
		}
	}
	hits = slices.DeleteFunc(hits, func(b passage) bool {
		if !known[passageKey{b.path, b.Block}] {
			return false
		}
		text := normalizeQuery(b.Text)
		return !slices.ContainsFunc(focus, func(q string) bool { return containsTerm(text, q) })
	})
	if len(hits) > 0 {
		queue := rankRetrieved(hits, append(plan, extra...))
		at := len(selection.queues)
		if len(phrases) > 0 {
			// Give corroborated phrases an early slot after the leading result.
			at = min(at, 1)
		}
		selection.queues = slices.Insert(selection.queues, at, queue)
	}
	return extra
}

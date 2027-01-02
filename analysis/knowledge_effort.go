package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"regexp"
	"time"
	"unicode/utf8"
)

// An isolated topic ("funding", "budget", etc.) in a heading says little
// about the reasoning needed to extract the fields below it. Keep conditions,
// exceptions, references and quantitative obligations on the stronger profile.
var bindingRule = regexp.MustCompile(`(?i)(?:\x{00a7}|(?:^|[^\pL])(?:art\.|ust\.|pkt\.?\s*\d|wyklucz|wyłącz|zastrzeż|niekwalifik|nie dotyczy|nie (?:moż|kwalifik|przysługu|podlega|dopuszcz|wymaga|jest)|zakaz|niedopuszcz|obowiąz|wymaga|warunk|termin|kryteri|punktac|punktów|przepis|należy|powini|musi|zobowiąz|odsetk|stawka|limit|maksymal|minimal|co najmniej|nie więcej|nie mniej|przekracza|najpóźniej|wyłącznie|w przypadku|podlega|except|unless|excluded|criteria|eligibility|deadline|mandatory|shall|must|provided that|subject to|article|scoring|at least|at most|only if|not eligible)|\d[\s\pZ]*(?:%|pln|eur|usd|zł|dni|miesięcy|lat\b|days|months|years))`)
var sensitiveTopic = regexp.MustCompile(`(?i)(?:kwalifikow|dofinansowan|budżet|finansow|pomoc(?:y)? (?:publiczn|de minimis)|koszt|wydatk|eligible|funding|budget|costs?)`)

var labelKnowledge = regexp.MustCompile(`(?i)^(?:załącznik|słownik|definicj[aei]|nazwa|imię|nazwisko|adres|identyfikator|numer|telefon|e-mail|załączniki|name|definition|attachment|appendix|address|phone)(?:[^\pL]|$)`)

// Simple form directions and short descriptions often use obligation words.
// They can use the inexpensive profile when there is no condition, financial
// rule or other independent risk signal.
var simpleDirection = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:należy|powini\pL*|musi\pL*|obowiązkow\pL*|wymaga\pL*)(?:[^\pL]|$)`)
var sensitiveDirection = regexp.MustCompile(`(?i)(?:\d{2,}|%|(?:^|[^\pL])(?:nie|bez)\s|wyjąt|wyłąc|umow|sankcj|kar[ayę]\b|zwrot|płatno|decyzj|zobowiąz|wartoś|pomoc|złożeni|ocen[ayę]|prawo|trwałoś)`)
var formDirection = regexp.MustCompile(`(?i)(?:wpis|wskaza|poda[ćj]|wypełni|uzupełni|wybra|zaznacz|wybierz|opis|przedstawi|określ|formularz|pol[aeu]\b|nazw|danych|dane|adres|załącznik)`)

func knowledgeDifficulty(blocks []InputBlock, sections []section, values batchLiterals, table bool) string {
	if table {
		return "hard"
	}
	if len(blocks) == 0 {
		return "normal"
	}
	directions := 0
	risky := false
	form := false
	rule := func(text string) bool {
		if dependentClause.MatchString(text) {
			return true
		}
		if formDirection.MatchString(text) {
			form = true
		}
		if sensitiveTopic.MatchString(text) || sensitiveDirection.MatchString(text) {
			risky = true
		}
		if !bindingRule.MatchString(text) {
			return false
		}
		plain := simpleDirection.ReplaceAllString(text, " ")
		if bindingRule.MatchString(plain) {
			return true
		}
		directions += len(simpleDirection.FindAllString(text, 3))
		return directions > 2
	}
	fields := map[int]bool{}
	for _, sec := range sections {
		if rule(normalizeQuery(sec.Title)) {
			return "hard"
		}
		for _, l := range sec.Layout {
			// A split may cover only a few blocks of a large section.
			if l.Block > 0 && (l.Block < blocks[0].ID || l.Block > blocks[len(blocks)-1].ID) {
				continue
			}
			switch l.Kind {
			case "table", "diagram":
				return "hard"
			case "field":
				fields[l.Block] = true
			}
		}
	}
	size, longest, marked, topics, quantities := 0, 0, 0, 0, 0
	for _, b := range blocks {
		text := normalizeQuery(b.Text)
		n := utf8.RuneCountInString(text)
		size += n
		longest = max(longest, n)
		if parseTable(b.Text) != nil || rule(text) || size > 8000 {
			return "hard"
		}
		quantities += len(values.spans[b.ID])
		if n <= 350 && (fields[b.ID] || labelKnowledge.MatchString(text)) {
			marked++
		}
		if sensitiveTopic.MatchString(text) && n > 100 {
			topics++
		}
	}
	if directions > 0 && (risky || size > 1800 || longest > 550 || quantities > 0 || !form && (size > 900 || directions > 1)) {
		return "hard"
	}
	if quantities >= 2 || topics >= 3 || (topics > 0 && (longest > 500 || quantities > 0)) {
		return "hard"
	}
	// Prefer low for short descriptive text and lists of labels. Do not
	// promote a whole form just because its title mentions the grant.
	structured := marked*2 >= len(blocks) && size <= 3500 && longest <= 400
	compact := size <= 1600 && longest <= 480 && len(blocks) <= 16
	plainForm := form && !risky && len(blocks) > 1 && size <= 2600 && longest <= 750 && len(blocks) <= 24
	if quantities == 0 && (structured || (compact && topics <= 1) || plainForm) {
		return "easy"
	}
	return "normal"
}

// Before changing the effort, prefer any existing work on the original
// ticket. Reusing the split marker preserves all completed child tickets.
func (s extractor) hasBaseWork(ticket string) (bool, error) {
	ok, err := recordedTask(s.dir, ticket)
	if ok || err != nil || s.bindings == nil {
		return ok, err
	}
	for _, ext := range []string{".draft", ".citation", ".partial"} {
		if _, err = s.dir.Stat(".genesis/analysis/" + ticket + ext); err == nil {
			return true, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
	}
	return false, nil
}

// One attempt covers one reply and its validation (including an optional
// page follow-up). Time starts at worker acquisition, never in the queue.
type EffortStats struct {
	Queued    int   `json:"queued,omitempty"`
	Active    int   `json:"active,omitempty"`
	Validated int   `json:"validated,omitempty"`
	Failed    int   `json:"failed,omitempty"`
	Timeouts  int   `json:"timeouts,omitempty"`
	Cancelled int   `json:"cancelled,omitempty"`
	ElapsedMS int64 `json:"elapsed_ms,omitempty"`
}

func (s *EffortStats) add(v EffortStats) {
	s.Queued += v.Queued
	s.Active += v.Active
	s.Validated += v.Validated
	s.Failed += v.Failed
	s.Timeouts += v.Timeouts
	s.Cancelled += v.Cancelled
	s.ElapsedMS += v.ElapsedMS
}

func (e *ExtractionProgress) effortStats(class, level string) (*EffortStats, *int) {
	switch class {
	case "helper":
		e.HelperEffort = level
		return &e.HelperStats, &e.HelperCalls
	case "fast":
		e.FastEffort = level
		return &e.FastStats, &e.FastCalls
	case "low":
		e.LowEffort = level
		return &e.LowStats, &e.LightCalls
	case "easy":
		e.EasyEffort = level
		return &e.EasyStats, &e.EasyCalls
	case "normal":
		e.NormalEffort = level
		return &e.NormalStats, &e.NormalCalls
	case "hard":
		e.HardEffort = level
		return &e.HardStats, &e.HardCalls
	case "rescue":
		e.RescueEffort = level
		return &e.RescueStats, &e.RescueCalls
	default:
		panic("unknown extraction class")
	}
}

type effortAttemptKey struct{}
type effortAttempt struct {
	class, level string
	started      time.Time
	generation   <-chan struct{}
}

func (s extractor) effortCall(class, level string, generate Generate) Generate {
	return func(ctx context.Context, t Task) (json.RawMessage, error) {
		a, _ := ctx.Value(effortAttemptKey{}).(*effortAttempt)
		if a != nil && a.class == "" {
			a.class, a.level = class, level
			reportTask(ctx, func(p *TaskProgress) {
				stats, _ := p.Extraction.effortStats(class, level)
				stats.Queued++
			})
		}
		return generate(ctx, t)
	}
}

func (a *effortAttempt) start(p *TaskProgress, w *WorkerProgress, generation <-chan struct{}) {
	if a == nil || a.class == "" {
		return
	}
	w.Effort, w.Difficulty = a.level, a.class
	if !a.started.IsZero() {
		return
	}
	a.started, a.generation = time.Now(), generation
	stats, calls := p.Extraction.effortStats(a.class, a.level)
	stats.Queued--
	stats.Active++
	(*calls)++
}

func (a *effortAttempt) finish(ctx context.Context, err error) {
	if a == nil || a.class == "" {
		return
	}
	reportTask(ctx, func(p *TaskProgress) {
		stats, _ := p.Extraction.effortStats(a.class, a.level)
		if a.started.IsZero() {
			stats.Queued--
			return
		}
		stats.Active--
		if err != nil && ctx.Err() != nil {
			stats.Cancelled++
			return
		}
		stats.ElapsedMS += time.Since(a.started).Milliseconds()
		if err == nil {
			stats.Validated++
			return
		}
		stats.Failed++
		if errors.Is(err, context.DeadlineExceeded) {
			stats.Timeouts++
		}
	})
}

func (r *run) recordEffort(cfg Settings, n int) {
	if cfg == r.Settings {
		return
	}
	for i, profile := range r.Efforts {
		if profile.Settings == cfg {
			r.Efforts[i].Batches = append(profile.Batches, n)
			return
		}
	}
	r.Efforts = append(r.Efforts, extractionModel{Settings: cfg, Batches: []int{n}})
}

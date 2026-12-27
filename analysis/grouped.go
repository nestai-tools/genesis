package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
)

const groupedInstructions = `
The sections array describes consecutive sections. Analyze every supplied block, including partial sections. Use one namespace of local keys for the whole batch. In this response put block and quote in the evidence array once per distinct citation. Each mention, assertion and relation refers to that array with an integer evidence index starting at 0. Reuse an index for shared evidence. Every quote must occur exactly once inside its numbered block. Copy TeX literally including backslashes and whitespace, escaping JSON correctly. Prefer short unique quotes. To cite an entire short block (up to 600 UTF-8 bytes), set quote to "@full". Genesis copies the trimmed source verbatim. Keep descriptions concise. Return all five arrays.`

// Expand the transport dictionary before the ordinary schema, ownership,
// quotation and graph checks. Stored proposals remain Genesis v1.
func expandEvidence(raw []byte) ([]byte, error) {
	return batchLiterals{}.expandEvidence(raw)
}

func (values batchLiterals) expandEvidence(raw []byte) ([]byte, error) {
	if !wire.IsFrame(raw) {
		frame, err := wire.FromJSON(raw)
		if err != nil {
			return nil, knowledgeSchemaIssue(raw, err)
		}
		raw = frame
	}
	var data map[string][]map[string]any
	if err := validate("knowledge-batch.response", raw, &data); err != nil {
		// Older host callbacks return fully expanded, inline citations.
		// Require the entire legacy contract and the same source checks.
		if schemas.Validate("knowledge.response", raw) == nil {
			return raw, nil
		}
		return nil, knowledgeSchemaIssue(raw, err)
	}
	if err := values.expand(data); err != nil {
		return nil, err
	}
	citations := data["evidence"]
	delete(data, "evidence")
	for _, kind := range []string{"mentions", "assertions", "relations"} {
		for i, row := range data[kind] {
			index, ok := literalIndex(row["evidence"])
			if !ok || index < 0 || index >= len(citations) {
				return nil, knowledgeIssue(kind, i, "invalid zero-based evidence index, dictionary length %d", len(citations))
			}
			delete(row, "evidence")
			row["block"], row["quote"] = citations[index]["block"], citations[index]["quote"]
		}
	}
	expanded, err := wire.Marshal(data)
	if err != nil {
		return nil, err
	}
	if err := schemas.Validate("knowledge.response", expanded); err != nil {
		return nil, knowledgeSchemaIssue(expanded, err)
	}
	return expanded, nil
}

// Half-open block offsets. The source and published section boundaries stay
// immutable even when a large section has to be represented by several parts.
type span struct{ start, end int }

func (s *session) ranges(start int, opt ProcessOptions) []span {
	var groups []span
	sections := s.structure.Sections
	for start < len(s.blocks) {
		for sections[0].Last <= start {
			sections = sections[1:]
		}
		limit := min(sections[min(len(sections), opt.BatchSections)-1].Last, start+128)
		size, end, boundary := 0, start, start
		sec := 0
		for end < limit {
			b := s.blocks[end]
			if end > start && size+b.End-b.Start > opt.BatchBytes {
				break
			}
			size += b.End - b.Start
			end++
			if end == sections[sec].Last {
				boundary = end
				sec++
			}
		}
		if boundary > start {
			end = boundary
		}
		groups = append(groups, span{start, end})
		start = end
	}
	return groups
}

// The initial knowledge skill is an exact prefix of the current one. Rebuild
// its tickets solely for replay. New requests always use the current skill.
func (s *session) previousSkill(skill string) *session {
	base, _, ok := strings.Cut(skill, "\n## Source-specific extraction")
	if !ok {
		return nil
	}
	previous, r := *s, *s.run
	previous.run = &r
	r.SkillSHA = digest([]byte(base))
	_, previous.instructions, _ = strings.Cut(base, "## Analysis instructions")
	return &previous
}

func (s *session) planGrouped(ctx context.Context, opt Options, process ProcessOptions, known []artifact) ([]span, error) {
	// Reconstruct the exact legacy ticket chain up to its first miss, without
	// issuing a call, changing its IDs or publishing intermediate counters.
	quiet := context.WithValue(ctx, taskKey{}, struct{}{})
	previous := s.previousSkill(s.skill)
	if s.run.DomainSHA != "" {
		previous = nil
	}
	pending, err := s.sequential(quiet, opt, nil, known)
	if err == nil && pending != nil && len(s.run.Batches) == 0 && previous != nil {
		pending, err = previous.sequential(quiet, opt, nil, known)
		s.run.Batches = previous.run.Batches
	}
	if err != nil || pending == nil {
		return nil, err
	}
	legacy := len(s.run.Batches)
	start := 0
	for _, sec := range s.structure.Sections {
		for start < sec.Last && legacy > 0 {
			start += len(s.batch(start, sec.Last, false))
			legacy--
		}
		if legacy == 0 {
			break
		}
	}
	return s.ranges(start, process), nil
}

func (s *session) grouped(ctx context.Context, opt Options, process ProcessOptions, generate Generate) error {
	plan := process.batchPlan
	if plan == nil {
		// A single document needs no separate pass over its source.
		known, err := loadArtifacts(s.dir)
		if err != nil {
			return err
		}
		plan, err = s.planKnowledge(ctx, opt, process, known)
		if err != nil {
			return err
		}
	}
	groups := plan.groups
	s.delta, s.run.Batches = plan.prefix, plan.legacy
	legacy := len(plan.legacy)
	if len(groups) == 0 {
		return nil
	}
	var previous *session
	if s.run.DomainSHA == "" {
		previous = s.previousSkill(s.skill)
	}
	known := append(plan.known, s.delta.Artifacts...)
	var err error
	s.schema, err = schemas.Response("knowledge-batch")
	if err != nil {
		return err
	}
	for _, profile := range []*session{s, previous} {
		if profile == nil {
			continue
		}
		profile.instructions += groupedInstructions
		profile.run.SkillSHA = digest([]byte(profile.run.SkillSHA + groupedInstructions))
		profile.run.SchemaSHA = digest(s.schema)
		profile.run.Batches = s.run.Batches
	}
	// A slot per leaf preserves source order even when that leaf is retried
	// after all its siblings. Results become visible only after validation.
	results := make([][]*delta, len(groups))
	ex := extractor{session: s, previous: previous, runner: batchRunner{s.dir, generate}, known: known,
		simple: process.knowledgeSimple, fallback: process.knowledgeFallback, prior: process.knowledgePrior}
	err = runBatches(ctx, len(groups), process.Workers, legacy, func(ctx context.Context, i int) (bool, error) {
		cached, err := ex.extract(ctx, groups[i], nil, &results[i])
		if err != nil {
			err = fmt.Errorf("batch %d (blocks %d–%d): %w", legacy+i+1, groups[i].start+1, groups[i].end, err)
		}
		return cached, err
	})
	if err != nil {
		return err
	}
	for _, parts := range results {
		for _, part := range parts {
			s.delta.appendPart(*part)
			s.run.Batches = append(s.run.Batches, part.Run.Batches...)
			recordModel(&s.run.Simple, part.Run.Simple, len(s.run.Batches))
			recordModel(&s.run.Fallback, part.Run.Fallback, len(s.run.Batches))
			recordModel(&s.run.ReusedFrom, part.Run.ReusedFrom, len(s.run.Batches))
		}
	}
	return nil
}

func recordModel(dst **extractionModel, choice *extractionModel, position int) {
	if choice == nil {
		return
	}
	if *dst == nil {
		*dst = &extractionModel{Settings: choice.Settings}
	}
	(*dst).Batches = append((*dst).Batches, position)
}

func (d *delta) appendPart(p delta) {
	d.Artifacts = append(d.Artifacts, p.Artifacts...)
	d.Mentions = append(d.Mentions, p.Mentions...)
	d.Assertions = append(d.Assertions, p.Assertions...)
	d.Relations = append(d.Relations, p.Relations...)
	d.Evidence = append(d.Evidence, p.Evidence...)
}

type extractor struct {
	*session
	previous *session
	runner   batchRunner
	known    []artifact
	simple   *StageProvider
	fallback *StageProvider
	prior    *Settings
}

func (s extractor) extract(ctx context.Context, group span, rows *rowRange, dst *[]*delta) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	st := s.structure
	first := slices.IndexFunc(st.Sections, func(sec section) bool { return sec.Last > group.start })
	end := first + 1
	for end < len(st.Sections) && st.Sections[end].First <= group.end {
		end++
	}
	sections := st.Sections[first:end]
	blocks := s.blocks[group.start:group.end]
	var part *tablePart
	if rows != nil {
		b := blocks[0]
		b.End = b.Start + rows.table.offsets[rows.end]
		b.Start += rows.table.offsets[rows.start]
		blocks = []block{b}
		part = rows.part()
	}
	setLocation(ctx, blocks[0].ID, part)
	in := struct {
		input
		Sections []section        `json:"sections"`
		Table    *tablePart       `json:"table_part,omitempty"`
		Values   map[int][]string `json:"values,omitempty"`
	}{input: input{Document: s.id, Format: s.rev.Format, DocumentType: st.DocumentType, Blocks: s.inputBlocks(blocks)}, Sections: sections, Table: part}
	if s.rev.TeX != "" {
		in.Format = "tex"
	}
	var text strings.Builder
	for _, b := range in.Blocks {
		text.WriteString(b.Text)
	}
	in.Known = candidates(s.known, text.String())
	values := findLiterals(in.Blocks)
	in.Values = values.values
	instructions := s.knowledgeInstructions(in.input, sections)
	if len(in.Values) > 0 {
		instructions += valueInstructions
	}
	r, runner := *s.run, s.runner
	simple := s.simple != nil && part == nil && simpleKnowledge(in.Blocks, sections, values)
	if simple {
		r.Settings, runner.generate = s.simple.Settings, s.simple.Generate
	}
	task, err := makeTask(in, r, s.schema, instructions, s.delta.StructureSHA)
	task = withPages(task, s.pageOptions(in.Blocks))
	if err != nil {
		return false, err
	}
	// Split large tables before the first provider call, including when
	// embedded in a multi-section group. Existing validated parents win.
	force := false
	if rows == nil {
		for _, b := range in.Blocks {
			if t := parseTable(b.Text); t != nil {
				if len(blocks) == 1 {
					rows = &rowRange{t, 0, len(t.offsets) - 1}
				}
				if len(t.offsets)-1 > rowsPerCall {
					force = true
					break
				}
			}
		}
	}
	canSplit := len(blocks) > 1 || rows != nil && rows.end-rows.start > 1
	if part == nil && s.previous != nil && !simple {
		old, err := makeTask(in, *s.previous.run, s.schema, s.previous.instructions, s.delta.StructureSHA)
		old = withPages(old, s.pageOptions(in.Blocks))
		if err != nil {
			return false, err
		}
		base := ".genesis/analysis/" + old.Ticket
		if _, err := wire.Stat(s.dir, base+".gfb"); err == nil {
			task = old
		} else if !errors.Is(err, fs.ErrNotExist) {
			return false, err
		} else if canSplit {
			if _, err := wire.Stat(s.dir, base+".split"); err == nil {
				force = true
			} else if !errors.Is(err, fs.ErrNotExist) {
				return false, err
			}
		}
	}
	if force {
		if _, err := wire.Stat(s.dir, ".genesis/analysis/"+task.Ticket+".gfb"); errors.Is(err, fs.ErrNotExist) {
			reportTask(ctx, func(p *TaskProgress) { p.Splits++ })
			return s.split(ctx, group, sections, rows, dst)
		} else if err != nil {
			return false, err
		}
	}
	recovery := &batchRecovery{stage: "analyze.knowledge", document: s.id, model: r.Model}
	alternate := func() error {
		if canSplit || s.fallback == nil || s.fallback.Settings.Model == r.Model {
			return nil
		}
		recovery.fallback = s.fallback
		alt := *s.run
		alt.Settings = s.fallback.Settings
		repair := s.instructions
		if len(in.Values) > 0 {
			repair += valueInstructions
		}
		recovery.alternate, err = makeTask(in, alt, s.schema, repair+"\n"+knowledgeRepairInstructions, s.delta.StructureSHA)
		recovery.alternate = withPages(recovery.alternate, s.pageOptions(in.Blocks))
		return err
	}
	if err := alternate(); err != nil {
		return false, err
	}
	recovery.reuse = revisionKey(r, task)
	// A page image can change independently of its text. Only text-only
	// responses are eligible for reuse in a different revision.
	if len(task.Pages) > 0 || simple {
		generate := runner.generate
		runner.generate = func(ctx context.Context, t Task) (json.RawMessage, error) {
			if simple {
				reportTask(ctx, func(p *TaskProgress) {
					p.Extraction.SimpleModel = r.Model
					p.Extraction.SimpleCalls++
				})
			}
			if len(t.Images) > 0 {
				recovery.reuse.visual = true
			}
			return generate(ctx, t)
		}
	}
	// Reconstruct the prior ticket from the final input, including the
	// context, schema and page references. Never relabel a response as coming
	// from the new provider profile or call the old model on a cache miss.
	var prior []string
	if s.prior != nil && *s.prior != r.Settings {
		old := r
		old.Settings = *s.prior
		t, err := makeTask(in, old, s.schema, instructions, s.delta.StructureSHA)
		if err != nil {
			return false, err
		}
		prior = []string{withPages(t, task.Pages).Ticket}
	}
	draft := new(delta)
	cached, err := runner.runRecoverable(ctx, task, prior, canSplit, func(ticket string, raw []byte) error {
		data, err := values.expandEvidence(raw)
		if err != nil {
			return err
		}
		var result delta
		if err := result.extend(s.source, blocks, in.Known, ticket, data, nil); err != nil {
			return err
		}
		result.Run.Batches = []string{digest(append([]byte(ticket), raw...))}
		if len(prior) != 0 && ticket == prior[0] {
			result.Run.ReusedFrom = &extractionModel{Settings: *s.prior}
		} else if ticket != task.Ticket {
			result.Run.Fallback = &extractionModel{Settings: s.fallback.Settings}
		} else if simple {
			result.Run.Simple = &extractionModel{Settings: r.Settings}
		}
		*draft = result
		reportExtracted(ctx, draft, Counts{})
		return nil
	}, recovery)
	if errors.Is(err, errSplit) {
		return s.split(ctx, group, sections, rows, dst)
	}
	if err == nil {
		*dst = append(*dst, draft)
	}
	return cached, err
}

func (s extractor) split(ctx context.Context, group span, sections []section, rows *rowRange, dst *[]*delta) (bool, error) {
	if rows != nil {
		size := min(rowsPerCall, (rows.end-rows.start+1)/2)
		cached := true
		for start := rows.start; start < rows.end; start += size {
			part := rowRange{rows.table, start, min(start+size, rows.end)}
			ok, err := s.extract(ctx, group, &part, dst)
			if err != nil {
				return false, err
			}
			cached = cached && ok
		}
		return cached, nil
	}
	mid := group.start + (group.end-group.start)/2
	if len(sections) > 1 {
		mid = sections[len(sections)/2-1].Last
	}
	a, err := s.extract(ctx, span{group.start, mid}, nil, dst)
	if err != nil {
		return false, err
	}
	b, err := s.extract(ctx, span{mid, group.end}, nil, dst)
	return a && b, err
}

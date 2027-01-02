package analysis

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	schemas "github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/skills"
)

// Only current citations and words in the approved document select sections.
// This also works with no search projection and no configured services.
func (s *source) affectedBlocks(g delta, terms []string) map[int]bool {
	changed := map[string]bool{}
	for _, t := range terms {
		changed[t] = true
	}
	entities := map[string]bool{}
	for _, a := range g.Artifacts {
		if changed[a.Type] {
			entities[a.ID] = true
		}
	}
	proofs := map[string]bool{}
	for _, m := range g.Mentions {
		if entities[m.Artifact] {
			proofs[m.Evidence] = true
		}
	}
	for _, a := range g.Assertions {
		if entities[a.Subject] {
			proofs[a.Evidence] = true
		}
	}
	for _, r := range g.Relations {
		if entities[r.Subject] || entities[r.Target] {
			proofs[r.Evidence] = true
		}
	}
	selected := map[int]bool{}
	for _, e := range g.Evidence {
		if proofs[e.ID] && e.DocumentID == s.id && e.Revision == s.rev.Number && e.SourceSHA == s.rev.SHA256 {
			if id := s.evidenceBlock(e); id > 0 {
				selected[id] = true
			}
		}
	}
	return selected
}

func (j *schemaJob) prepareEnrichment(ctx context.Context, root string) error {
	terms := j.state.Backfill[j.document]
	if len(terms) == 0 {
		return nil
	}
	return inspect(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock, inv *inventory) error {
		s, err := readSchema(dir)
		if err != nil {
			return err
		}
		stamp, err := schemaStamp(s, inv)
		if err != nil {
			return err
		}
		if stamp != j.snapshot {
			return fmt.Errorf("stale enrichment snapshot")
		}
		src, err := openSource(root, j.document)
		if err != nil {
			return err
		}
		defer src.dir.Close()
		st, _, err := src.readStructure()
		if err != nil {
			return err
		}
		src.domain = s.Active
		selected := src.affectedBlocks(inv.graph, terms)
		for _, sec := range st.Sections {
			match := false
			var text strings.Builder
			text.WriteString(sec.Title + " " + sec.Summary + " " + strings.Join(sec.Topics, " "))
			for _, b := range src.blocks[sec.First-1 : sec.Last] {
				match = match || selected[b.ID]
				text.WriteString("\n" + src.text(b))
			}
			lowered := strings.ToLower(text.String())
			for _, term := range terms {
				if strings.Contains(lowered, strings.ToLower(term)) {
					match = true
					break
				}
			}
			if !match {
				continue
			}
			known := candidates(inv.graph.Artifacts, text.String())
			for start := sec.First - 1; start < sec.Last; {
				batch := src.batch(start, sec.Last, false)
				start += len(batch)
				input := struct {
					Document string       `json:"document"`
					Active   SchemaBundle `json:"active"`
					Terms    []string     `json:"terms"`
					Section  section      `json:"section"`
					Blocks   []InputBlock `json:"blocks"`
					Known    []artifact   `json:"known"`
				}{src.id, s.Active, terms, sec, src.inputBlocks(batch), known}
				i := len(j.additions)
				j.additions = append(j.additions, nil)
				key, err := wire.Digest([]any{j.snapshot, i, input})
				if err != nil {
					return err
				}
				pieces := map[int]*delta{}
				var window func(int, int, string) workflowBatch
				window = func(lo, hi int, path string) workflowBatch {
					part := input
					part.Blocks = input.Blocks[lo:hi:hi]
					scope := key
					if path != "" {
						scope = refinementHash(key, path)
					}
					b := workflowBatch{input: part, partID: path, adaptive: true, units: hi - lo, expected: 500 + (hi-lo)*440, apply: func(raw []byte) error {
						d := &delta{}
						if err := d.extend(src, batch[lo:hi], known, scope, raw, nil); err != nil {
							return err
						}
						d.Run.Batches = []string{digest(append([]byte(scope), raw...))}
						pieces[lo] = d
						merged := &delta{}
						for _, start := range slices.Sorted(maps.Keys(pieces)) {
							leaf := pieces[start]
							merged.appendPart(*leaf)
							merged.Run.Batches = append(merged.Run.Batches, leaf.Run.Batches...)
						}
						j.additions[i] = merged
						return nil
					}}
					if hi-lo > 1 {
						b.split = func() (workflowBatch, workflowBatch) {
							mid := (lo + hi) / 2
							return window(lo, mid, path+"L"), window(mid, hi, path+"R")
						}
					}
					return b
				}
				j.batches = append(j.batches, window(0, len(batch), ""))
			}
		}
		return nil
	})
}

func (j *schemaJob) publishEnrichment(dir *os.Root, inv *inventory, settings Settings) error {
	delete(j.state.Backfill, j.document)
	if len(j.additions) == 0 {
		return nil
	}
	src, err := openSource(dir.Name(), j.document)
	if err != nil {
		return err
	}
	defer src.dir.Close()
	src.domain = j.state.Active
	skill, err := skills.Instructions("genesis-schema")
	if err != nil {
		return err
	}
	schema, err := schemas.Response("schema-enrich")
	if err != nil {
		return err
	}
	r := run{Schema: "genesis.run/v1", DocumentID: src.id, Revision: src.rev.Number, SourceSHA: src.rev.SHA256, ExtractionSHA: src.extractionSHA, Stage: "knowledge", Settings: settings, SkillSHA: digest([]byte(skill)), SchemaSHA: digest(schema), DomainSHA: j.state.Hash}
	d := delta{"genesis.delta/v1", r, inv.current[src.id].StructureSHA, "proposed", []artifact{}, []mention{}, []assertion{}, []relation{}, []evidence{}}
	for _, part := range j.additions {
		d.appendPart(*part)
		d.Run.Batches = append(d.Run.Batches, part.Run.Batches...)
	}
	if len(d.Evidence) == 0 {
		return nil
	}
	_, err = src.prepareProposal(&d, Result{ID: src.id, Revision: src.rev.Number, Stage: "knowledge"}, false, nil, func(_ string, files map[string][]byte) error {
		j.files = files
		for path := range files {
			if id, ok := strings.CutPrefix(path, "knowledge/changes/"); ok {
				j.state.Observed[strings.TrimSuffix(id, ".gfb")] = true
			}
		}
		return nil
	})
	return err
}

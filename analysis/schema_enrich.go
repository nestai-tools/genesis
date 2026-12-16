package analysis

import (
	"context"
	"fmt"
	"os"
	"strings"

	schemas "github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/skills"
)

// Indexed hits and lexical matches nominate sections. Only the current
// source blocks may become evidence. Never call retrieval under the lock.
func (j *schemaJob) prepareEnrichment(ctx context.Context, root string) error {
	terms := j.state.Backfill[j.document]
	if len(terms) == 0 {
		return nil
	}
	hits, err := Retrieve(ctx, root, strings.Join(terms[:min(len(terms), 20)], " "), 32, false)
	if err != nil {
		return err
	}
	return inspect(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock, inv *inventory) error {
		s, err := readSchema(dir)
		if err != nil {
			return err
		}
		if schemaStamp(s, inv) != j.snapshot {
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
		selected := map[int]bool{}
		for _, h := range hits.Hits {
			if h.Doc == src.id && h.Revision == src.rev.Number && h.Block > 0 {
				selected[h.Block] = true
			}
		}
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
			for start := sec.First - 1; start < sec.Last; {
				batch := src.batch(start, sec.Last, false)
				start += len(batch)
				known := candidates(inv.graph.Artifacts, text.String())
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
				key := digest(schemaJSON([]any{j.snapshot, i, input}))
				j.batches = append(j.batches, workflowBatch{input: input, adaptive: true, apply: func(raw []byte) error {
					d := &delta{}
					if err := d.extend(src, batch, known, key, raw, nil); err != nil {
						return err
					}
					d.Run.Batches = []string{digest(append([]byte(key), raw...))}
					j.additions[i] = d
					return nil
				}})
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
				j.state.Observed[strings.TrimSuffix(id, ".json")] = true
			}
		}
		return nil
	})
	return err
}

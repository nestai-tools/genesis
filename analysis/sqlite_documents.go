package analysis

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	flatbuffers "github.com/google/flatbuffers/go"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/wire/fb"
	"github.com/nestai-tools/genesis/internal/workspace"
)

type mdEdition struct {
	id                                                       string
	revision                                                 int
	source, extraction, structure, manifest, change, receipt string
}

func (d mdEdition) structurePath() string {
	return fmt.Sprintf("projection-inputs/enhanced-document/%s/r%d/structure.gfb", d.id, d.revision)
}
func (d mdEdition) manifestPath() string { return "documents/" + d.id + "/manifest.gfb" }
func (d mdEdition) current(doc workspace.DocumentSummary) bool {
	return d.id == doc.ID && d.revision == doc.LatestRevision && d.source == doc.SourceSHA
}
func mdEditions(ctx context.Context, db markdownReader) (map[string]mdEdition, error) {
	rows, err := db.QueryContext(ctx, "SELECT id,revision,source_sha,extraction_sha,structure_sha,manifest_sha,accepted_change,receipt_sha FROM documents")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	editions := map[string]mdEdition{}
	for rows.Next() {
		var d mdEdition
		if err := rows.Scan(&d.id, &d.revision, &d.source, &d.extraction, &d.structure, &d.manifest, &d.change, &d.receipt); err != nil {
			return nil, err
		}
		editions[d.id] = d
	}
	return editions, rows.Err()
}
func markdownSourceSet(docs []workspace.DocumentSummary) string {
	var s strings.Builder
	for _, d := range docs {
		fmt.Fprintf(&s, "%s\t%s\n", d.ID, d.SourceSHA)
	}
	return digest([]byte(s.String()))
}
func staleMD(id string) error {
	return fmt.Errorf("Markdown projection for %s is stale, run genesis project sqlite", id)
}

// Do not allow a query pinned to a complete source set to silently answer
// from a subset. Without a pin, published documents are available while other
// documents are still being processed.
func checkEditions(ctx context.Context, dir *os.Root, db markdownReader, docs []workspace.DocumentSummary, all bool) (map[string]mdEdition, error) {
	entries, err := mdEditions(ctx, db)
	if err != nil {
		return nil, err
	}
	current := make([]mdEdition, 0, len(docs))
	for _, doc := range docs {
		d, ok := entries[doc.ID]
		if !ok && !all {
			continue
		}
		if !ok || !d.current(doc) {
			return nil, staleMD(doc.ID)
		}
		current = append(current, d)
	}
	if len(current) != len(entries) {
		return nil, staleMD("removed sources")
	}
	if err := readOrdered(len(current), 6, func(i int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		d := current[i]
		if !wire.MatchesDigest(dir, d.structurePath(), d.structure) {
			return staleMD(d.id)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return entries, nil
}

func removeDocument(ctx context.Context, tx *sql.Tx, id string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM block_fts WHERE rowid IN (SELECT id FROM blocks WHERE document=?)", id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM documents WHERE id=?", id)
	return err
}
func (out *SQLiteResult) syncDocuments(ctx context.Context, dir *os.Root, tx *sql.Tx, docs []workspace.DocumentSummary) error {
	old, err := mdEditions(ctx, tx)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		if err := ctx.Err(); err != nil {
			return err
		}
		d := mdEdition{id: doc.ID, revision: doc.LatestRevision, source: doc.SourceSHA}
		m, err := wire.Read(dir, d.manifestPath())
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		prev, exists := old[d.id]
		if exists && prev.current(doc) && prev.manifest == digest(m) {
			// A previous publication can be reused only with the same extraction,
			// structure and checked-out Markdown, even on an in-place file edit.
			raw, err := wire.Read(dir, d.structurePath())
			if err != nil {
				return err
			}
			data, err := wire.Read(dir, "sources/"+d.id+"/extraction.gfb")
			if err != nil {
				return err
			}
			if digest(raw) == prev.structure && digest(data) == prev.extraction {
				ok, err := checkMarkdown(dir, &DocumentStatus{ID: d.id, StructureSHA: prev.structure})
				if err != nil {
					return err
				}
				if !ok {
					return staleMD(d.id)
				}
				out.Reused++
				delete(old, d.id)
				continue
			}
		}
		s, err := openInput(dir.Name(), d.id, true)
		if err != nil {
			return err
		}
		st, report, err := s.readStructure()
		if err == nil {
			err = s.storeDocument(ctx, tx, st, report, m)
		}
		s.dir.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", d.id, err)
		}
		delete(old, d.id)
		out.Built++
	}
	for id := range old {
		if err := removeDocument(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *source) storeDocument(ctx context.Context, tx *sql.Tx, st structure, report *Validation, manifest []byte) error {
	ok, err := checkMarkdown(s.dir, &DocumentStatus{ID: s.id, StructureSHA: report.StructureSHA})
	if err != nil {
		return err
	}
	if !ok {
		return staleMD(s.id)
	}
	var change, receipt string
	err = tx.QueryRowContext(ctx, "SELECT accepted_change,receipt_sha FROM documents WHERE id=? AND source_sha=? AND revision=? AND structure_sha=?", s.id, s.rev.SHA256, s.rev.Number, report.StructureSHA).Scan(&change, &receipt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err = removeDocument(ctx, tx, s.id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO documents(id,revision,source_sha,extraction_sha,structure_sha,manifest_sha,accepted_change,receipt_sha) VALUES(?,?,?,?,?,?,?,?)`, s.id, s.rev.Number, s.rev.SHA256, s.extractionSHA, report.StructureSHA, digest(manifest), change, receipt)
	if err != nil {
		return err
	}
	put, err := tx.PrepareContext(ctx, "INSERT INTO blocks(document,section,number,address) VALUES(?,?,?,?)")
	if err != nil {
		return err
	}
	defer put.Close()
	terms, err := tx.PrepareContext(ctx, "INSERT INTO block_fts(rowid,body) VALUES(?,?)")
	if err != nil {
		return err
	}
	defer terms.Close()
	builder := flatbuffers.NewBuilder(256)
	for i, sec := range st.Sections {
		file := fmt.Sprintf("documents/%s/sections/%04d.md", s.id, i+1)
		data, err := wire.Read(s.dir, file)
		if err != nil {
			return err
		}
		page := string(data)
		details, err := wire.Marshal(sec)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO sections VALUES(?,?,?,?,?,?,?,?)", s.id, i+1, sec.Title, sec.Kind, sec.First, sec.Last, file, details); err != nil {
			return err
		}
		for _, b := range s.blocks[sec.First-1 : sec.Last] {
			text, err := verifiedBlock(file, page, b.ID, s.text(b))
			if err != nil {
				return err
			}
			addr := s.blockAddress(builder, i+1, b, text)
			result, err := put.ExecContext(ctx, s.id, i+1, b.ID, addr)
			if err != nil {
				return err
			}
			id, err := result.LastInsertId()
			if err != nil {
				return err
			}
			if _, err = terms.ExecContext(ctx, id, normalizeMD(text)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *source) blockAddress(builder *flatbuffers.Builder, section int, b block, text string) []byte {
	builder.Reset()
	id := builder.CreateString(s.id)
	sha := sha256.Sum256([]byte(text))
	hash := builder.CreateByteVector(sha[:])
	fb.BlockStart(builder)
	fb.BlockAddDocument(builder, id)
	fb.BlockAddRevision(builder, uint32(s.rev.Number))
	fb.BlockAddSection(builder, uint32(section))
	fb.BlockAddNumber(builder, uint32(b.ID))
	fb.BlockAddFragment(builder, uint32(b.Fragment))
	fb.BlockAddStart(builder, uint32(b.Start))
	fb.BlockAddEnd(builder, uint32(b.End))
	fb.BlockAddPage(builder, uint32(s.fragments[b.Fragment-1].Page))
	fb.BlockAddTextDigest(builder, hash)
	builder.FinishWithFileIdentifier(fb.BlockEnd(builder), []byte("GMB1"))
	return builder.FinishedBytes()
}

// The publication lock is already held here. Project only this edition,
// without rescanning the other documents or accepting any knowledge.
func (s *source) publishSQLite(ctx context.Context, st structure, report *Validation, files map[string]string, views workspace.ProjectionFiles) error {
	exists, err := checkDBPath(s.dir, markdownDB)
	if err != nil {
		return err
	}
	if !exists {
		return new(SQLiteResult).sync(ctx, s.dir, false)
	}
	base := "documents/" + s.id + "/"
	data, err := wire.Read(s.dir, base+"manifest.gfb")
	if err != nil {
		return err
	}
	return writeMarkdownDB(ctx, s.dir, false, func(tx *sql.Tx) error {
		if err := s.storeDocument(ctx, tx, st, report, data); err != nil {
			return err
		}
		out := new(SQLiteResult)
		if err := out.syncDocumentFiles(ctx, s.dir, tx, base, files); err != nil {
			return err
		}
		// Re-rendering a document must retain the approval of its exact edition.
		if len(views.Next) > 0 {
			if err := syncReceipts(ctx, s.dir, tx); err != nil {
				return err
			}
		}
		return publishPages(ctx, s.dir, tx, out, changedPages(views.Next, views.Previous), changedPages(views.Cards, views.PriorCards))
	})
}

func markAccepted(ctx context.Context, tx *sql.Tx, r run, structure, id, receipt string) error {
	_, err := tx.ExecContext(ctx, `UPDATE documents SET accepted_change=?,receipt_sha=?
 WHERE id=? AND revision=? AND source_sha=? AND structure_sha=?`, id, receipt, r.DocumentID, r.Revision, r.SourceSHA, structure)
	return err
}

// Only a matching receipt and immutable change can remove the draft marker.
// Knowledge data is never added to the block index.
func syncReceipts(ctx context.Context, dir *os.Root, tx *sql.Tx) error {
	paths, err := wire.Glob(dir, "knowledge/accepted/*.gfb")
	if err != nil {
		return err
	}
	old, err := mdEditions(ctx, tx)
	if err != nil {
		return err
	}
	byChange := map[string]mdEdition{}
	for _, d := range old {
		if d.change != "" {
			byChange[d.change] = d
		}
	}
	if len(paths) == 0 && len(byChange) == 0 {
		return nil
	}
	if _, err = tx.ExecContext(ctx, `UPDATE documents SET accepted_change='',receipt_sha='' WHERE accepted_change<>''`); err != nil {
		return err
	}
	for _, name := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		id := strings.TrimSuffix(path.Base(name), ".gfb")
		if !changeID.MatchString(id) {
			return fmt.Errorf("invalid receipt %s", name)
		}
		raw, err := wire.Read(dir, name)
		if err != nil {
			return err
		}
		receipt := digest(raw)
		change, err := wire.Read(dir, "knowledge/changes/"+id+".gfb")
		if err != nil || digest(change) != id {
			return fmt.Errorf("invalid knowledge change %s", id)
		}
		var meta struct {
			Run          run    `json:"run"`
			StructureSHA string `json:"structure_sha256"`
		}
		if d, ok := byChange[id]; ok && d.receipt == receipt {
			meta.Run = run{DocumentID: d.id, Revision: d.revision, SourceSHA: d.source}
			meta.StructureSHA = d.structure
		} else {
			var ack struct {
				Change string `json:"change"`
			}
			if wire.Decode(raw, &ack) != nil || ack.Change != id || wire.Decode(change, &meta) != nil {
				return fmt.Errorf("invalid acceptance receipt for %s", id)
			}
		}
		if err = markAccepted(ctx, tx, meta.Run, meta.StructureSHA, id, receipt); err != nil {
			return err
		}
	}
	return nil
}

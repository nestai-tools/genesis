package analysis

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

// Project rebuilds the latest revision's Markdown entirely from saved inputs.
func Project(root, id string) (Result, error) {
	return savedStructure(root, id, false)
}

func savedStructure(root, id string, validateOnly bool) (Result, error) {
	return savedView(root, id, validateOnly, nativeViews)
}
func savedView(root, id string, validateOnly bool, format viewFormat) (Result, error) {
	s, err := openSource(root, id)
	if err != nil {
		return Result{}, err
	}
	defer s.dir.Close()
	lock, err := workspace.LockRevision(s.dir, s.id, s.rev, s.extractionSHA)
	if err != nil {
		return Result{}, err
	}
	defer lock.Close()
	st, report, err := s.readStructure()
	if err != nil {
		return Result{}, err
	}
	name := s.base + "/structure.gfb"
	if file, err := wire.Stat(s.dir, name); err == nil {
		name = s.base + "/" + file.Name()
	}
	result := Result{Status: "valid", ID: id, Revision: s.rev.Number, Stage: "structure", Batches: len(st.Run.Batches), Path: name, Validation: report}
	if !validateOnly {
		result.Status = "complete"
		result.Index, err = s.project(context.Background(), lock, st, report, nil, format)
	}
	return result, err
}

var plainEscaper = strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "<", "&lt;", ">", "&gt;", "*", "\\*", "_", "\\_", "`", "\\`")

func plain(v string) string {
	return plainEscaper.Replace(strings.Join(strings.Fields(v), " "))
}

func (s *source) project(ctx context.Context, lock *workspace.RevisionLock, st structure, report *Validation, structureData []byte, format viewFormat) (string, error) {
	sha := report.StructureSHA
	base := "documents/" + s.id
	staging := ".genesis/project-" + rand.Text()
	if err := s.dir.Mkdir(staging, 0700); err != nil {
		return "", err
	}
	defer s.dir.RemoveAll(staging)
	if err := s.dir.Mkdir(staging+"/sections", 0700); err != nil {
		return "", err
	}
	files := map[string]string{}
	write := func(name string, data []byte) error {
		files[name] = digest(data)
		return s.dir.WriteFile(staging+"/"+name, data, 0600)
	}
	type entry struct {
		section
		Path   string `json:"path"`
		Tokens int    `json:"estimated_tokens"`
	}
	manifest := struct {
		Schema       string            `json:"schema"`
		Run          run               `json:"run"`
		StructureSHA string            `json:"structure_sha256"`
		Blocks       []block           `json:"blocks"`
		Sections     []entry           `json:"sections"`
		Files        map[string]string `json:"files"`
	}{Schema: "genesis.edp/v1", Run: st.Run, StructureSHA: sha, Blocks: s.blocks, Files: files}
	var index strings.Builder
	structureName := "structure.gfb"
	if structureData == nil {
		if file, err := wire.Stat(s.dir, s.base+"/"+structureName); err == nil {
			structureName = file.Name()
		}
	}
	fmt.Fprintf(&index, "# %s · r%d\n\n%s · %s / %s\n\n[Struktura](../../%s/%s) · [Manifest](manifest%s) · [Walidacja](validation%s)\n\nLiczba sekcji %d · Liczba bloków %d\n\n", plain(s.id), s.rev.Number, plain(st.DocumentType), plain(st.Run.Provider), plain(st.Run.Model), s.base, structureName, format.ext(), format.ext(), report.Sections, report.Blocks)
	extraction := s.rev.Extraction
	if s.rev.Markdown != "" {
		extraction = s.rev.Markdown
	}
	// Each checked-out view carries the exact edition its sections refer to.
	source, err := wire.Read(s.dir, extraction)
	if err != nil {
		return "", err
	}
	snapshot := filepath.Base(extraction)
	if err := write(snapshot, source); err != nil {
		return "", err
	}
	fmt.Fprintf(&index, "[Pełny tekst](%s)", snapshot)
	if _, _, err := workspace.CurrentMedia(s.dir, s.id, s.rev); err == nil {
		index.WriteString(" · [Obrazy](media/index.md)")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	index.WriteString("\n\n")
	for i, sec := range st.Sections {
		path := fmt.Sprintf("sections/%04d.md", i+1)
		var body strings.Builder
		fmt.Fprintf(&body, "# %s\n\n[Indeks](../index.md) · [Źródło](../%s) · r%d\n\n%s\n\n", plain(sec.Title), snapshot, s.rev.Number, plain(sec.Summary))
		if len(sec.Layout) > 0 {
			body.WriteString("## Układ dokumentu\n\n")
			for _, item := range sec.Layout {
				fmt.Fprintf(&body, "%s- %s · %s · blok %d\n", strings.Repeat("  ", item.Depth), plain(item.Label), item.Kind, item.Block)
			}
			body.WriteString("\n")
		}
		for _, b := range s.blocks[sec.First-1 : sec.Last] {
			f := s.fragments[b.Fragment-1]
			fmt.Fprintf(&body, "### Blok %d · fragment %d · [%d, %d)", b.ID, b.Fragment, b.Start, b.End)
			if f.Page > 0 {
				fmt.Fprintf(&body, " · str. %d", f.Page)
			}
			if f.Section != "" {
				fmt.Fprintf(&body, " · %s", plain(f.Section))
			}
			fmt.Fprintf(&body, "\n\n    %s\n\n", strings.ReplaceAll(s.text(b), "\n", "\n    "))
		}
		tokens := (utf8.RuneCountInString(body.String()) + 3) / 4
		manifest.Sections = append(manifest.Sections, entry{sec, path, tokens})
		fmt.Fprintf(&index, "## [%s](%s)\n\n%s · bloki %d–%d · ~%d tok.\n\n%s\n\n%s\n\n", plain(sec.Title), path, plain(sec.Kind), sec.First, sec.Last, tokens, plain(sec.Summary), plain(strings.Join(sec.Topics, ", ")))
		if err := write(path, []byte(body.String())); err != nil {
			return "", err
		}
	}
	validation, err := format.encode(report)
	if err != nil {
		return "", err
	}
	if err := write("validation"+format.ext(), validation); err != nil {
		return "", err
	}
	if err := write("index.md", []byte(index.String())); err != nil {
		return "", err
	}
	data, err := format.encode(manifest)
	if err != nil {
		return "", err
	}
	if err := write("manifest"+format.ext(), data); err != nil {
		return "", err
	}
	views, err := editionViews(s.dir, edition{id: s.id, structure: &st})
	if err != nil {
		return "", err
	}
	if err := lock.PublishProjection(staging, files, s.base+"/"+structureName, structureData, views); err != nil {
		return "", err
	}
	if err := s.publishSQLite(ctx, st, report, files, views); err != nil {
		return "", fmt.Errorf("Markdown saved, update SQLite with genesis project sqlite: %w", err)
	}
	return base + "/index.md", nil
}

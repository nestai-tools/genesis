package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Migrate at init only. Retain all original bundles until every revision is
// committed, so an interrupted migration can resume without a converter.
func (r repository) migrateSources() error {
	base := filepath.Join(r.root, "sources")
	dirs, err := os.ReadDir(base)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		id := dir.Name()
		if !dir.IsDir() || !documentID.MatchString(id) {
			continue
		}
		path := filepath.Join(base, id, documentMetadata)
		current, err := readDocument(path, id)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		marker := r.migrationPath(id)
		old, err := readDocument(marker, id)
		if errors.Is(err, fs.ErrNotExist) {
			if len(current.Revisions) == 0 {
				continue
			}
			old = current
		} else if err != nil {
			return err
		}
		if !r.auto {
			return fmt.Errorf("migration of %s requires git.auto_commit enabled", id)
		}
		if err := r.migrateDocument(old, current); err != nil {
			return fmt.Errorf("migrate %s: %w", id, err)
		}
	}
	return nil
}

func (r repository) migrationPath(id string) string {
	base := filepath.Join(r.root, ".genesis", "migration-"+id)
	// An interrupted v1 migration owns its existing marker until completion.
	if _, err := os.Lstat(base + ".json"); !errors.Is(err, fs.ErrNotExist) {
		return base + ".json"
	}
	return base + ".gfb"
}

func (r repository) migrateDocument(old, current Document) error {
	id := old.ID
	base := "sources/" + id + "/"
	meta := base + documentMetadata
	marker := r.migrationPath(id)
	if len(old.Revisions) == 0 {
		return errors.New("empty migration record")
	}
	// Never replace a user's edited or staged tracked file.
	dirty, err := r.text("status", "--porcelain", "--untracked-files=no", "--", base)
	if err != nil {
		return err
	}
	if dirty != "" {
		return fmt.Errorf("local changes in %s", base)
	}
	var previous DocumentRevision
	if len(current.Revisions) == 0 {
		previous = current.Revision
		if previous.Number > len(old.Revisions) || previous.SHA256 != old.Revisions[previous.Number-1].SHA256 {
			return errors.New("source changed during migration")
		}
	}
	var removals []replacement
	for i, rev := range old.Revisions {
		if rev.Format == "" {
			rev.Format = strings.TrimPrefix(filepath.Ext(rev.Original), ".")
			old.Revisions[i] = rev
		}
		if _, err := hex.DecodeString(rev.SHA256); err != nil || len(rev.SHA256) != 64 || rev.Number != i+1 || !documentID.MatchString(rev.Format) {
			return fmt.Errorf("invalid r%d", i+1)
		}
		folder := base + "revisions/" + rev.SHA256 + "/"
		if rev.Original != folder+"original."+rev.Format || rev.Extraction != folder+"extraction.json" || rev.Markdown != "" && rev.Markdown != folder+"content.md" {
			return errors.New("unexpected legacy source path")
		}
		for _, rel := range []string{rev.Original, rev.Extraction, rev.Markdown} {
			if rel == "" {
				continue
			}
			path := filepath.Join(r.root, rel)
			if real, err := filepath.EvalSymlinks(path); err != nil || real != path {
				return fmt.Errorf("missing file or symbolic link: %s", rel)
			}
			file, err := os.Open(path)
			if err != nil {
				return err
			}
			h := sha256.New()
			_, err = io.Copy(h, file)
			file.Close()
			if err != nil {
				return err
			}
			if rel == rev.Original && hex.EncodeToString(h.Sum(nil)) != rev.SHA256 {
				return fmt.Errorf("SHA-256 mismatch in %s", rel)
			}
			removals = append(removals, replacement{rel, ""})
		}
		if i >= previous.Number {
			for _, f := range revisionFiles(DocumentRevision{}, flatRevision(id, rev, rev.Markdown != ""), "") {
				if f.path == previous.Original || f.path == previous.Markdown || f.path == previous.Extraction {
					continue
				}
				if _, err := os.Lstat(filepath.Join(r.root, f.path)); !errors.Is(err, fs.ErrNotExist) {
					return fmt.Errorf("unexpected existing file %s", f.path)
				}
			}
		}
	}
	if _, err := os.Stat(marker); errors.Is(err, fs.ErrNotExist) {
		if err := writeRecord(marker, old); err != nil {
			return err
		}
	}
	staging, err := os.MkdirTemp(filepath.Join(r.root, ".genesis"), "migration-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	for _, rev := range old.Revisions[previous.Number:] {
		active := flatRevision(id, rev, rev.Markdown != "")
		data := Document{ID: id, Tags: old.Tags, Revision: active}
		if err := writeRecord(filepath.Join(staging, documentMetadata), data); err != nil {
			return err
		}
		files := revisionFiles(previous, active, filepath.Join(r.root, filepath.Dir(rev.Original)))
		files = append(files, replacement{meta, filepath.Join(staging, documentMetadata)})
		message := fmt.Sprintf("source: migrate %s r%d\n\nGenesis-Document: %s", id, rev.Number, id)
		if _, err := r.replace(message, files); err != nil {
			return err
		}
		previous = active
	}
	// Check the Git blobs against the legacy files before retiring them.
	records, err := r.recorded(id)
	if err != nil {
		return err
	}
	for _, rev := range old.Revisions {
		rec, err := resolveRevision(records, rev.Number, rev.SHA256)
		if err != nil {
			return err
		}
		for _, file := range revisionFiles(DocumentRevision{}, rec.DocumentRevision, filepath.Join(r.root, filepath.Dir(rev.Original))) {
			want, err := r.text("hash-object", "--no-filters", "--", file.source)
			if err != nil {
				return err
			}
			actual, err := r.text("rev-parse", "--verify", rec.commit+":"+file.path)
			if err != nil || want != actual {
				return fmt.Errorf("could not verify %s in Git", file.path)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(r.root, base, "metadata.json")); err == nil {
		removals = append(removals, replacement{base + "metadata.json", ""})
	}
	tracked, err := r.text("ls-files", "--", base+"revisions/", base+"metadata.json")
	if err != nil {
		return err
	}
	cleanup := r
	if tracked == "" {
		cleanup.auto = false
	}
	if _, err := cleanup.replace("source: retire migrated bundles for "+id, removals); err != nil {
		return err
	}
	if err := os.Remove(marker); err != nil {
		return err
	}
	for _, rev := range old.Revisions {
		_ = os.Remove(filepath.Dir(filepath.Join(r.root, rev.Original)))
	}
	_ = os.Remove(filepath.Join(r.root, base, "revisions"))
	return nil
}

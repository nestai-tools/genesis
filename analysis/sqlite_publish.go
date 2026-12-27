package analysis

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/nestai-tools/genesis/internal/workspace"
)

// Publish the canonical files first. The same lock protects readers while the
// changed Markdown, deleted pages and receipt markers are projected.
func publishLocal(ctx context.Context, dir *os.Root, lock *workspace.RevisionLock, message string, files, previous map[string][]byte, views workspace.ProjectionFiles) error {
	if err := lock.PublishKnowledge(message, files, previous, views); err != nil {
		return err
	}
	return updateMarkdown(ctx, dir, changedPages(files, previous), changedPages(views.Next, views.Previous))
}

// A publication supplies the whole desired view. Touch SQLite only for
// pages actually changed or retired by this commit.
func changedPages(next, prior map[string][]byte) map[string][]byte {
	if len(prior) == 0 {
		return next
	}
	diff := map[string][]byte{}
	for name, data := range next {
		if !mdPath(name) && !strings.HasPrefix(name, "knowledge/accepted/") {
			continue
		}
		if old, ok := prior[name]; !ok || !bytes.Equal(old, data) {
			diff[name] = data
		}
	}
	for name := range prior {
		if _, ok := next[name]; !ok {
			diff[name] = nil
		}
	}
	return diff
}

func updateMarkdown(ctx context.Context, dir *os.Root, edits ...map[string][]byte) error {
	exists, err := checkDBPath(dir, markdownDB)
	if err != nil {
		return err
	}
	out := new(SQLiteResult)
	if !exists {
		return out.sync(ctx, dir, false)
	}
	err = writeMarkdownDB(ctx, dir, false, func(tx *sql.Tx) error {
		return publishPages(ctx, dir, tx, out, edits...)
	})
	if err != nil {
		return fmt.Errorf("saved Markdown, run genesis project sqlite to update the search index: %w", err)
	}
	return nil
}

func publishPages(ctx context.Context, dir *os.Root, tx *sql.Tx, out *SQLiteResult, edits ...map[string][]byte) error {
	writer := newFileWriter(ctx, tx, out)
	receipts := false
	get, err := tx.PrepareContext(ctx, "SELECT id,sha FROM files WHERE path=?")
	if err != nil {
		return err
	}
	defer get.Close()
	for _, files := range edits {
		for name, data := range files {
			if strings.HasPrefix(name, "knowledge/accepted/") && strings.HasSuffix(name, ".gfb") {
				receipts = true
			}
			if !mdPath(name) {
				continue
			}
			var old mdFile
			err := get.QueryRowContext(ctx, name).Scan(&old.id, &old.hash)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			if data == nil {
				if old.id != 0 {
					if err = removeFile(ctx, tx, old); err != nil {
						return err
					}
				}
			} else if err = writer.put(name, data, old); err != nil {
				return err
			}
		}
	}
	if err = writer.flush(); err != nil {
		return err
	}
	if receipts {
		return syncReceipts(ctx, dir, tx)
	}
	return nil
}

// SourcePublished updates both sides of a source import while the caller
// still owns the repository lock. In addition to retiring old blocks the
// publication can edit media indexes, knowledge cards and projected pages.
func SourcePublished(root, retired string, paths []string) error {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	exists, err := checkDBPath(dir, markdownDB)
	if err != nil {
		return err
	}
	ctx := context.Background()
	out := new(SQLiteResult)
	if !exists {
		if len(paths) == 0 {
			return nil
		}
		return out.sync(ctx, dir, false)
	}
	files := make(map[string][]byte, len(paths))
	for _, name := range paths {
		if !mdPath(name) {
			continue
		}
		data, err := dir.ReadFile(name)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		files[name] = data
	}
	return writeMarkdownDB(ctx, dir, false, func(tx *sql.Tx) error {
		if retired != "" {
			if err := removeDocument(ctx, tx, retired); err != nil {
				return err
			}
		}
		return publishPages(ctx, dir, tx, out, files)
	})
}

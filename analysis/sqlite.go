package analysis

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/nestai-tools/genesis/internal/workspace"
	_ "modernc.org/sqlite"
)

// A workspace owns a single disposable, untracked database. The source of a
// quote is always a document in the worktree. Only row addresses, searchable
// terms and structural metadata are kept here.
const (
	markdownDB     = workspace.MarkdownDB
	markdownFormat = "genesis.markdown/v2"
)

type SQLiteStatus struct {
	SourceSet string `json:"source_set_sha256"`
	Total     int    `json:"total"`
	Documents int    `json:"documents"`
	Sections  int    `json:"sections"`
	Blocks    int    `json:"blocks"`
	Files     int    `json:"files"`
	Headings  int    `json:"headings"`
	Links     int    `json:"links"`
}
type SQLiteResult struct {
	SQLiteStatus
	Built        int `json:"built"`
	Reused       int `json:"reused"`
	UpdatedFiles int `json:"updated_files"`
	RemovedFiles int `json:"removed_files"`
}

const createMarkdownSQL = `
CREATE TABLE format(version TEXT NOT NULL);
CREATE TABLE documents(
 id TEXT PRIMARY KEY, revision INTEGER NOT NULL, source_sha TEXT NOT NULL,
 extraction_sha TEXT NOT NULL, structure_sha TEXT NOT NULL, manifest_sha TEXT NOT NULL,
 accepted_change TEXT NOT NULL DEFAULT '', receipt_sha TEXT NOT NULL DEFAULT ''
);
CREATE TABLE sections(
 document TEXT REFERENCES documents(id) ON DELETE CASCADE,
 number INTEGER NOT NULL, title TEXT NOT NULL, kind TEXT NOT NULL, first_block INTEGER NOT NULL,
 last_block INTEGER NOT NULL, path TEXT NOT NULL UNIQUE, details BLOB NOT NULL,
 PRIMARY KEY(document,number)
) WITHOUT ROWID;
CREATE TABLE blocks(
 id INTEGER PRIMARY KEY, document TEXT NOT NULL, section INTEGER NOT NULL,
 number INTEGER NOT NULL, address BLOB NOT NULL, UNIQUE(document,number),
 FOREIGN KEY (document,section) REFERENCES sections(document,number) ON DELETE CASCADE
);
CREATE VIRTUAL TABLE block_fts USING fts5(
 body, tokenize='trigram case_sensitive 1'
);
CREATE TABLE files(
 id INTEGER PRIMARY KEY, path TEXT UNIQUE NOT NULL, sha TEXT NOT NULL, bytes INTEGER NOT NULL
);
CREATE TABLE file_ranges(
 id INTEGER PRIMARY KEY, file INTEGER NOT NULL REFERENCES files(id) ON DELETE CASCADE,
 start INTEGER NOT NULL, stop INTEGER NOT NULL, line INTEGER NOT NULL, UNIQUE(file,start)
);
CREATE VIRTUAL TABLE file_fts USING fts5(
 body, tokenize='trigram case_sensitive 1', content='', contentless_delete=1, detail=none
);
CREATE TABLE headings(
 file INTEGER REFERENCES files(id) ON DELETE CASCADE, line INTEGER NOT NULL,
 level INTEGER NOT NULL, parent_line INTEGER NOT NULL, title TEXT NOT NULL,
 PRIMARY KEY(file,line)
) WITHOUT ROWID;
CREATE TABLE targets(id INTEGER PRIMARY KEY, path TEXT NOT NULL UNIQUE);
CREATE TABLE edges(
 file INTEGER REFERENCES files(id) ON DELETE CASCADE,
 line INTEGER NOT NULL, destination INTEGER NOT NULL REFERENCES targets(id), fragment TEXT NOT NULL
);
CREATE INDEX outgoing ON edges(file,line);
CREATE INDEX incoming ON edges(destination);
CREATE VIEW links AS SELECT e.file,e.line,t.path AS target,e.fragment
 FROM edges e JOIN targets t ON t.id=e.destination;
`

// SQLiteAvailable checks the exact tokenizer and deletion mode used by
// this build. Doctor does not need a workspace, an external CLI or a server.
func SQLiteAvailable(ctx context.Context) bool {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return false
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.ExecContext(ctx, createMarkdownSQL); err != nil {
		return false
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO file_fts(rowid,body) VALUES(1,'ŁÓDŹ')"); err != nil {
		return false
	}
	var n int
	return db.QueryRowContext(ctx, "SELECT COUNT(*) FROM file_fts WHERE file_fts MATCH 'ÓDŹ'").Scan(&n) == nil && n == 1
}

// Keep both the database and SQLite's sidecars inside the private directory.
// Do not let a checked-out symlink turn a projection into a write elsewhere.
func checkDBPath(dir *os.Root, name string) (bool, error) {
	base, err := dir.Lstat(".genesis")
	if err != nil {
		return false, err
	}
	if !base.IsDir() {
		return false, errors.New("expected a local .genesis directory")
	}
	exists := false
	for _, suffix := range []string{"", "-journal", "-wal", "-shm"} {
		st, err := dir.Lstat(name + suffix)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if !st.Mode().IsRegular() {
			return false, fmt.Errorf("unsafe SQLite path %s", name+suffix)
		}
		if suffix == "" {
			exists = true
		}
	}
	return exists, nil
}

func openMarkdownDB(ctx context.Context, dir *os.Root, name string, write, create bool) (*sql.DB, error) {
	exists, err := checkDBPath(dir, name)
	if err != nil {
		return nil, err
	}
	if create {
		f, err := dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil {
			return nil, err
		}
		if err = f.Close(); err != nil {
			return nil, err
		}
	} else if !exists {
		return nil, fs.ErrNotExist
	}
	file, err := filepath.Abs(filepath.Join(dir.Name(), name))
	if err != nil {
		return nil, err
	}
	file = filepath.ToSlash(file)
	if !strings.HasPrefix(file, "/") {
		file = "/" + file
	}
	u := url.URL{Scheme: "file", Path: file}
	q := url.Values{"mode": {"ro"}, "_pragma": {"busy_timeout(5000)", "foreign_keys(1)", "trusted_schema(0)", "cache_size(-16384)"}}
	if write {
		q.Set("mode", "rw")
	}
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if !create {
		var version string
		err = db.QueryRowContext(ctx, "SELECT version FROM format").Scan(&version)
		if err != nil || version != markdownFormat {
			db.Close()
			if err == nil {
				err = fmt.Errorf("unknown version %q", version)
			}
			return nil, fmt.Errorf("read Markdown database, run genesis project sqlite --rebuild: %w", err)
		}
	}
	return db, nil
}

// Replacements are built next to the previous database. A cancelled rebuild
// or a failed verification leaves the previous snapshot available.
func writeMarkdownDB(ctx context.Context, dir *os.Root, rebuild bool, fn func(*sql.Tx) error) error {
	exists, err := checkDBPath(dir, markdownDB)
	if err != nil {
		return err
	}
	fresh := rebuild || !exists
	name := markdownDB
	if fresh {
		name += "." + rand.Text()
	}
	db, err := openMarkdownDB(ctx, dir, name, true, fresh)
	if err != nil {
		return err
	}
	if fresh {
		defer dir.Remove(name)
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if fresh {
		if _, err = tx.ExecContext(ctx, createMarkdownSQL); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO format VALUES(?)", markdownFormat); err != nil {
			return err
		}
	}
	if err = fn(tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if err = db.Close(); err != nil {
		return err
	}
	if fresh {
		if err = ctx.Err(); err != nil {
			return err
		}
		return dir.Rename(name, markdownDB)
	}
	return nil
}

type markdownReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *SQLiteStatus) counts(ctx context.Context, q markdownReader) error {
	return q.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM documents),
 (SELECT count(*) FROM sections),(SELECT count(*) FROM blocks),(SELECT count(*) FROM files),
 (SELECT count(*) FROM headings),(SELECT count(*) FROM edges)`).Scan(&s.Documents, &s.Sections, &s.Blocks, &s.Files, &s.Headings, &s.Links)
}

// SQLiteState never creates an index, even on a newly initialized workspace.
func SQLiteState(ctx context.Context, root string) (out SQLiteStatus, err error) {
	err = inspectLocked(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock) error {
		docs, err := workspace.List(root, nil)
		if err != nil {
			return err
		}
		out.Total = len(docs)
		out.SourceSet = markdownSourceSet(docs)
		db, err := openMarkdownDB(ctx, dir, markdownDB, false, false)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		defer db.Close()
		if _, err = checkEditions(ctx, dir, db, docs, false); err != nil {
			return err
		}
		return out.counts(ctx, db)
	})
	return
}

// ProjectSQLite publishes only local Markdown, without a model, external
// service or dependency on an earlier search generation.
func ProjectSQLite(ctx context.Context, root string, rebuild bool) (out SQLiteResult, err error) {
	err = inspectLocked(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock) error {
		return out.sync(ctx, dir, rebuild)
	})
	return
}

func (out *SQLiteResult) sync(ctx context.Context, dir *os.Root, rebuild bool) error {
	docs, err := workspace.List(dir.Name(), nil)
	if err != nil {
		return err
	}
	out.Total = len(docs)
	out.SourceSet = markdownSourceSet(docs)
	return writeMarkdownDB(ctx, dir, rebuild, func(tx *sql.Tx) error {
		if err := out.syncDocuments(ctx, dir, tx, docs); err != nil {
			return err
		}
		if err := out.syncFiles(ctx, dir, tx); err != nil {
			return err
		}
		if err := syncReceipts(ctx, dir, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM targets WHERE NOT EXISTS (SELECT 1 FROM edges WHERE destination=targets.id)"); err != nil {
			return err
		}
		return out.counts(ctx, tx)
	})
}

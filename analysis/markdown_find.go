package analysis

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nestai-tools/genesis/internal/workspace"
)

type MarkdownLine struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}
type MarkdownMatches struct {
	Engine  string         `json:"engine"`
	Matches []MarkdownLine `json:"matches"`
}

func foldRune(r rune) rune {
	if r < 128 {
		return unicode.ToUpper(r)
	}
	smallest := r
	for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
		smallest = min(smallest, next)
	}
	return smallest
}

// Use the same simple Unicode case folding for indexed and direct scans.
func foldLiteral(s string) string { return strings.Map(foldRune, s) }

// FindMarkdown searches for a single literal, with no regular expression or
// shell interpretation. Direct search also works on an unprojected workspace.
func FindMarkdown(ctx context.Context, root, query, engine string, limit int) (MarkdownMatches, error) {
	out := MarkdownMatches{Engine: engine, Matches: []MarkdownLine{}}
	if limit == 0 {
		limit = 50
	}
	if limit < 1 || limit > 1000 || blank(query) || len(query) > 16384 || strings.ContainsAny(query, "\x00\r\n") || !utf8.ValidString(query) {
		return out, errors.New("expected a single non-empty line, limit 1..1000")
	}
	err := inspectLocked(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock) error {
		switch engine {
		case "", "auto", "rg":
			exe, err := exec.LookPath("rg")
			if err == nil {
				out.Engine = "rg"
				return out.ripgrep(ctx, dir, exe, query, limit)
			}
			if engine == "rg" {
				return fmt.Errorf("ripgrep is unavailable: %w", err)
			}
			out.Engine = "go"
		case "sqlite", "go":
		default:
			return errors.New("choose rg, sqlite, go or auto")
		}
		query = foldLiteral(query)
		var current string
		var data []byte
		scan := func(name, hash string, start, stop, line int) error {
			if !mdPath(name) {
				return staleMD(name)
			}
			if current != name {
				var err error
				data, err = dir.ReadFile(name)
				if err != nil {
					return err
				}
				if hash != "" && digest(data) != hash {
					return staleMD(name)
				}
				current = name
			}
			if stop == -1 {
				stop = len(data)
			}
			if start < 0 || stop < start || stop > len(data) || line <= 0 || start > 0 && data[start-1] != '\n' || stop < len(data) && (stop == 0 || data[stop-1] != '\n') {
				return staleMD(name)
			}
			for value := range strings.SplitSeq(string(data[start:stop]), "\n") {
				if strings.Contains(foldLiteral(value), query) {
					out.Matches = append(out.Matches, MarkdownLine{name, line, strings.TrimSuffix(value, "\r")})
					if len(out.Matches) == limit {
						return fs.SkipAll
					}
				}
				line++
			}
			return nil
		}
		if out.Engine == "go" {
			return walkMarkdown(ctx, dir, func(name string) error {
				if len(out.Matches) >= limit {
					return fs.SkipAll
				}
				return scan(name, "", 0, -1, 1)
			})
		}
		db, err := openMarkdownDB(ctx, dir, markdownDB, false, false)
		if errors.Is(err, fs.ErrNotExist) {
			return staleMD("files")
		}
		if err != nil {
			return err
		}
		defer db.Close()
		// fs.WalkDir and ripgrep --sort=path sort each directory before
		// descending. A separator that sorts before every filename byte
		// preserves that order for a/b.md beside a.md, including with a limit.
		var rows *sql.Rows
		if utf8.RuneCountInString(query) < 3 {
			rows, err = db.QueryContext(ctx, "SELECT path,sha,0,bytes,1 FROM files ORDER BY replace(path,'/',char(0))")
		} else {
			rows, err = db.QueryContext(ctx, `SELECT f.path,f.sha,r.start,r.stop,r.line FROM file_fts
 JOIN file_ranges r ON r.id=file_fts.rowid JOIN files f ON f.id=r.file
 WHERE file_fts MATCH ? ORDER BY replace(f.path,'/',char(0)),r.start`, fileTrigrams(query))
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name, hash string
			var start, stop, line int
			if err = rows.Scan(&name, &hash, &start, &stop, &line); err != nil {
				return err
			}
			if err = scan(name, hash, start, stop, line); err == fs.SkipAll {
				return nil
			} else if err != nil {
				return err
			}
		}
		return rows.Err()
	})
	return out, err
}

func (out *MarkdownMatches) ripgrep(ctx context.Context, dir *os.Root, exe, query string, limit int) error {
	// --null separates paths from line numbers, including paths containing ':'
	// or spaces. A workspace cannot supply options via the user configuration.
	args := []string{"--no-config", "--color=never", "--sort=path", "--fixed-strings", "--ignore-case", "--no-ignore", "--no-heading", "--with-filename", "--line-number", "--null", "--text", "--encoding=none", "--glob=*.[mM][dD]", "--glob=!**/.*", "--max-count", strconv.Itoa(limit), "--", query}
	roots := len(args)
	for _, base := range markdownRoots {
		st, err := dir.Lstat(base)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if st.IsDir() {
			args = append(args, base)
		}
	}
	if len(args) == roots {
		return nil
	}
	child, stop := context.WithCancel(ctx)
	defer stop()
	cmd := exec.CommandContext(child, exe, args...)
	cmd.Dir = dir.Name()
	stream, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	r := bufio.NewReader(stream)
	read := func() error {
		for len(out.Matches) < limit {
			name, err := r.ReadString(0)
			if errors.Is(err, io.EOF) && name == "" {
				return nil
			}
			if err != nil {
				return err
			}
			name = filepath.ToSlash(strings.TrimSuffix(name, "\x00"))
			record, err := r.ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				return err
			}
			n, line, ok := strings.Cut(record, ":")
			number, err := strconv.Atoi(n)
			if !ok || err != nil || number <= 0 || !mdPath(name) {
				return errors.New("invalid ripgrep match")
			}
			out.Matches = append(out.Matches, MarkdownLine{name, number, strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")})
		}
		return nil
	}
	err = read()
	full := len(out.Matches) == limit
	if err != nil || full {
		stop()
	}
	wait := cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	if full || cmd.ProcessState.ExitCode() == 1 {
		return nil
	} // exit 1 means no matches
	if wait != nil {
		return fmt.Errorf("ripgrep search: %w", wait)
	}
	return nil
}

// A contentless file index stores membership, not token positions. Intersect
// up to 16 trigrams distributed over the query and verify the exact literal
// against the matching lines. No query can eliminate a true substring hit.
func fileTrigrams(query string) string {
	letters := []rune(query)
	last := len(letters) - 3
	var clauses []string
	n := min(last, 15)
	for i := 0; i <= n; i++ {
		start := i * last / max(n, 1)
		clauses = append(clauses, ftsQuote(string(letters[start:start+3])))
	}
	return strings.Join(clauses, " AND ")
}

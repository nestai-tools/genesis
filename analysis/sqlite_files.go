package analysis

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Exclude operational files (agent instructions, control directories, Git,
// private uploads) from both the index and direct searches.
var markdownRoots = []string{"documents", "knowledge", "notes", "projections", "schemas"}

func mdPath(name string) bool {
	root, _, ok := strings.Cut(name, "/")
	return ok && fs.ValidPath(name) && slices.Contains(markdownRoots, root) &&
		!strings.Contains(name, "/.") && !strings.ContainsAny(name, "\\\r\n") && strings.EqualFold(path.Ext(name), ".md")
}
func walkMarkdown(ctx context.Context, dir *os.Root, visit func(string) error) error {
	for _, base := range markdownRoots {
		if err := fs.WalkDir(dir.FS(), base, func(name string, d fs.DirEntry, err error) error {
			if name == base && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if d.IsDir() && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			if d.Type().IsRegular() && mdPath(name) {
				return visit(name)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

type mdFile struct {
	id   int64
	hash string
}

func fileInventory(ctx context.Context, tx *sql.Tx, prefix string) (map[string]mdFile, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id,path,sha FROM files WHERE substr(path,1,length(?))=?", prefix, prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := map[string]mdFile{}
	for rows.Next() {
		var f mdFile
		var name string
		if err = rows.Scan(&f.id, &name, &f.hash); err != nil {
			return nil, err
		}
		files[name] = f
	}
	return files, rows.Err()
}
func (out *SQLiteResult) syncFiles(ctx context.Context, dir *os.Root, tx *sql.Tx) error {
	files, err := fileInventory(ctx, tx, "")
	if err != nil {
		return err
	}
	writer := newFileWriter(ctx, tx, out)
	err = walkMarkdown(ctx, dir, func(name string) error {
		raw, err := dir.ReadFile(name)
		if err != nil {
			return err
		}
		old := files[name]
		delete(files, name)
		return writer.put(name, raw, old)
	})
	if err != nil {
		return err
	}
	if err = writer.flush(); err != nil {
		return err
	}
	return out.removeFiles(ctx, tx, files)
}

func (out *SQLiteResult) syncDocumentFiles(ctx context.Context, dir *os.Root, tx *sql.Tx, base string, files map[string]string) error {
	old, err := fileInventory(ctx, tx, base)
	if err != nil {
		return err
	}
	writer := newFileWriter(ctx, tx, out)
	for sub, sha := range files {
		name := base + sub
		if !mdPath(name) {
			continue
		}
		f := old[name]
		delete(old, name)
		if f.hash == sha {
			continue
		}
		raw, err := dir.ReadFile(name)
		if err != nil {
			return err
		}
		if err = writer.put(name, raw, f); err != nil {
			return err
		}
	}
	if err = writer.flush(); err != nil {
		return err
	}
	// Preserve user notes, media and other files outside the renderer's manifest.
	for name := range old {
		if _, err := dir.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
			delete(old, name)
		}
	}
	return out.removeFiles(ctx, tx, old)
}
func removeFile(ctx context.Context, tx *sql.Tx, f mdFile) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM file_fts WHERE rowid IN (SELECT id FROM file_ranges WHERE file=?)", f.id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM files WHERE id=?", f.id)
	return err
}
func (out *SQLiteResult) removeFiles(ctx context.Context, tx *sql.Tx, old map[string]mdFile) error {
	for _, f := range old {
		if err := removeFile(ctx, tx, f); err != nil {
			return err
		}
		out.RemovedFiles++
	}
	return nil
}

type MDHeading struct {
	Line   int    `json:"line"`
	Level  int    `json:"level"`
	Parent int    `json:"parent_line,omitempty"`
	Title  string `json:"title"`
}
type MDLink struct {
	Line     int    `json:"line"`
	Path     string `json:"path"`
	Fragment string `json:"fragment,omitempty"`
}
type MDOutline struct {
	Path     string      `json:"path"`
	SHA      string      `json:"sha256"`
	Headings []MDHeading `json:"headings"`
	Outgoing []MDLink    `json:"outgoing"`
	Incoming []MDLink    `json:"incoming"`
}

// Goldmark omits the source segment for an ATX heading without text. Keep
// its position so consecutive empty headings get distinct lines and parents.
type positionedHeading struct{ parser.BlockParser }

func (p positionedHeading) Open(parent ast.Node, r text.Reader, pc parser.Context) (ast.Node, parser.State) {
	_, span := r.PeekLine()
	n, state := p.BlockParser.Open(parent, r, pc)
	if n != nil && n.Lines().Len() == 0 {
		n.SetAttributeString("genesis-offset", span.Start)
	}
	return n, state
}

// Run immediately before the normal ATX parser (priority 600).
var mdParser = goldmark.New(goldmark.WithParserOptions(parser.WithBlockParsers(
	util.Prioritized(positionedHeading{parser.NewATXHeadingParser()}, 599),
))).Parser()

// Parse actual Markdown nodes. Code fences, indentation in quoted source
// blocks, images and escaped brackets must not invent document dependencies.
func mdStructure(name string, raw []byte) ([]MDHeading, []MDLink) {
	var headings []MDHeading
	var links []MDLink
	var parent [7]int
	var lines []int
	for i, b := range raw {
		if b == '\n' {
			lines = append(lines, i)
		}
	}
	line := func(offset int) int { return 1 + sort.SearchInts(lines, offset) }
	tree := mdParser.Parse(text.NewReader(raw))
	block := 1
	_ = ast.Walk(tree, func(n ast.Node, in bool) (ast.WalkStatus, error) {
		if !in {
			return ast.WalkContinue, nil
		}
		if n.Type() == ast.TypeBlock && n.Lines().Len() > 0 {
			block = line(n.Lines().At(0).Start)
		}
		switch v := n.(type) {
		case *ast.Heading:
			if at, ok := v.AttributeString("genesis-offset"); ok {
				block = line(at.(int))
			}
			clear(parent[v.Level:])
			p := v.Level - 1
			for p > 0 && parent[p] == 0 {
				p--
			}
			headings = append(headings, MDHeading{block, v.Level, parent[p], string(v.Text(raw))})
			parent[v.Level] = block
		case *ast.Link:
			ref, err := url.Parse(string(v.Destination))
			if err != nil || ref.IsAbs() || ref.Host != "" || strings.HasPrefix(ref.Path, "/") {
				break
			}
			target := name
			if ref.Path != "" {
				target = path.Join(path.Dir(name), ref.Path)
			}
			if !mdPath(target) {
				break
			}
			first := block
			for child := v.FirstChild(); child != nil; child = child.FirstChild() {
				if t, ok := child.(*ast.Text); ok {
					first = line(t.Segment.Start)
					break
				}
			}
			links = append(links, MDLink{first, target, ref.Fragment})
		}
		return ast.WalkContinue, nil
	})
	return headings, links
}

// Do not store a long repeated UUID path twice per link. Keep names of
// unresolved targets too, so backlinks survive a page disappearing.
type fileWriter struct {
	ctx                    context.Context
	tx                     *sql.Tx
	out                    *SQLiteResult
	targets                map[string]int64
	terms, headings, edges []any
	bytes                  int
}

func newFileWriter(ctx context.Context, tx *sql.Tx, out *SQLiteResult) *fileWriter {
	return &fileWriter{ctx: ctx, tx: tx, out: out, targets: map[string]int64{}}
}
func (w *fileWriter) target(name string) (int64, error) {
	if id, ok := w.targets[name]; ok {
		return id, nil
	}
	// RETURNING establishes a statement savepoint. On a database with
	// pending FTS5 rows that forces a full-text flush for each new link.
	r, err := w.tx.ExecContext(w.ctx, "INSERT INTO targets(path) VALUES(?) ON CONFLICT DO NOTHING", name)
	if err != nil {
		return 0, err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return 0, err
	}
	var id int64
	if n == 1 {
		id, err = r.LastInsertId()
	} else {
		err = w.tx.QueryRowContext(w.ctx, "SELECT id FROM targets WHERE path=?", name).Scan(&id)
	}
	if err == nil {
		w.targets[name] = id
	}
	return id, err
}

// Batch metadata separately from FTS rows. This bounds the number of
// SQL statements and the amount of pending text, even during a full rebuild.
func (w *fileWriter) flush() error {
	for _, q := range []struct {
		prefix, values string
		width          int
		rows           []any
	}{
		{"INSERT INTO headings VALUES", "(?,?,?,?,?)", 5, w.headings},
		{"INSERT INTO edges VALUES", "(?,?,?,?)", 4, w.edges},
		{"INSERT INTO file_fts(rowid,body) VALUES", "(?,?)", 2, w.terms},
	} {
		for args := q.rows; len(args) > 0; {
			n := min(1024, len(args)/q.width)
			sql := q.prefix + q.values + strings.Repeat(","+q.values, n-1)
			if _, err := w.tx.ExecContext(w.ctx, sql, args[:n*q.width]...); err != nil {
				return err
			}
			args = args[n*q.width:]
		}
		clear(q.rows)
	}
	w.headings = w.headings[:0]
	w.edges = w.edges[:0]
	w.terms = w.terms[:0]
	w.bytes = 0
	return nil
}

func (w *fileWriter) put(name string, raw []byte, old mdFile) error {
	ctx, tx := w.ctx, w.tx
	hash := digest(raw)
	if hash == old.hash {
		return nil
	}
	if !utf8.Valid(raw) {
		return fmt.Errorf("invalid UTF-8 in %s", name)
	}
	if old.id != 0 {
		if err := removeFile(ctx, tx, old); err != nil {
			return err
		}
	}
	result, err := tx.ExecContext(ctx, "INSERT INTO files(path,sha,bytes) VALUES(?,?,?)", name, hash, len(raw))
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	// Limit the false positives that a multi-megabyte report would
	// otherwise cause in a positionless trigram index. Never split a line.
	const rangeBytes = 8 << 10
	for start, line := 0, 1; start < len(raw); {
		stop := len(raw)
		if stop-start > rangeBytes {
			if i := bytes.IndexByte(raw[start+rangeBytes:], '\n'); i >= 0 {
				stop = start + rangeBytes + i + 1
			}
		}
		part := raw[start:stop]
		r, err := tx.ExecContext(ctx, "INSERT INTO file_ranges(file,start,stop,line) VALUES(?,?,?,?)", id, start, stop, line)
		if err != nil {
			return err
		}
		rangeID, err := r.LastInsertId()
		if err != nil {
			return err
		}
		w.terms = append(w.terms, rangeID, foldLiteral(string(part)))
		w.bytes += len(part)
		if w.bytes >= 4<<20 || len(w.terms) >= 2*1024 {
			if err = w.flush(); err != nil {
				return err
			}
		}
		line += bytes.Count(part, []byte{'\n'})
		start = stop
	}
	headings, links := mdStructure(name, raw)
	for _, h := range headings {
		w.headings = append(w.headings, id, h.Line, h.Level, h.Parent, h.Title)
	}
	for _, l := range links {
		target, err := w.target(l.Path)
		if err != nil {
			return err
		}
		w.edges = append(w.edges, id, l.Line, target, l.Fragment)
		if len(w.edges) >= 4*16384 {
			if err = w.flush(); err != nil {
				return err
			}
		}
	}
	if len(w.headings) >= 5*4096 {
		if err = w.flush(); err != nil {
			return err
		}
	}
	w.out.UpdatedFiles++
	return nil
}

func MarkdownOutline(ctx context.Context, root, name string) (out MDOutline, err error) {
	if !mdPath(name) {
		return out, fmt.Errorf("require a relative Markdown path inside %s", strings.Join(markdownRoots, ", "))
	}
	out = MDOutline{Path: name, Headings: []MDHeading{}, Outgoing: []MDLink{}, Incoming: []MDLink{}}
	err = inspectLocked(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock) error {
		db, err := openMarkdownDB(ctx, dir, markdownDB, false, false)
		if err != nil {
			return err
		}
		defer db.Close()
		var id int64
		if err = db.QueryRowContext(ctx, "SELECT id,sha FROM files WHERE path=?", name).Scan(&id, &out.SHA); err != nil {
			if err == sql.ErrNoRows {
				return staleMD(name)
			}
			return err
		}
		raw, err := dir.ReadFile(name)
		if err != nil || digest(raw) != out.SHA {
			return staleMD(name)
		}
		rows, err := db.QueryContext(ctx, "SELECT line,level,parent_line,title FROM headings WHERE file=? ORDER BY line", id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var h MDHeading
			if err = rows.Scan(&h.Line, &h.Level, &h.Parent, &h.Title); err != nil {
				return err
			}
			if h.Level < 1 || h.Level > 6 {
				return staleMD(name)
			}
			out.Headings = append(out.Headings, h)
		}
		if err = rows.Err(); err != nil {
			return err
		}
		links, err := db.QueryContext(ctx, `SELECT 0,line,target,fragment FROM links WHERE file=?
  UNION ALL SELECT 1,l.line,f.path,l.fragment FROM links l JOIN files f ON f.id=l.file WHERE l.target=?
  ORDER BY 1,2,3,4`, id, name)
		if err != nil {
			return err
		}
		defer links.Close()
		for links.Next() {
			var back bool
			var l MDLink
			if err = links.Scan(&back, &l.Line, &l.Path, &l.Fragment); err != nil {
				return err
			}
			if !mdPath(l.Path) {
				return staleMD(name)
			}
			if back {
				out.Incoming = append(out.Incoming, l)
			} else {
				out.Outgoing = append(out.Outgoing, l)
			}
		}
		return links.Err()
	})
	return
}

package analysis

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/wire/fb"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

func normalizeMD(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
func ftsQuote(s string) string    { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

const mdStop = " dla co czy ile jak jaka jakie jakim jest kiedy która którym której można musi przy się przez trzeba oraz and are can does for how the what when which who shall "

var mdIdentifier = regexp.MustCompile(`[\pL][\pL\pN]*-[0-9][\pL\pN-]*`)

// Quoted adjacent words reward exact phrases even when a question starts
// with unrelated words. Let FTS5 compute their weight from corpus frequency.
func markdownPhrases(q string) []string {
	words := strings.FieldsFunc(strings.ToLower(q), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	var pairs []string
	var prev string
	for _, word := range words {
		if utf8.RuneCountInString(word) < 3 || strings.Contains(mdStop, " "+word+" ") {
			prev = ""
			continue
		}
		if prev != "" {
			pairs = append(pairs, prev+" "+word)
			if len(pairs) == 16 {
				break
			}
		}
		prev = word
	}
	return pairs
}

func markdownTerms(q string) []string {
	var terms []string
	seen := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(q), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		if len(terms) >= 64 {
			break
		}
		runes := []rune(w)
		if len(runes) < 3 || strings.Contains(mdStop, " "+w+" ") {
			continue
		}
		if len(runes) > 5 && strings.IndexFunc(w, func(r rune) bool { return !unicode.IsLetter(r) }) < 0 {
			w = string(runes[:5])
		}
		if !seen[w] {
			terms = append(terms, w)
			seen[w] = true
		}
	}
	if len(terms) == 0 {
		return []string{normalizeMD(q)}
	}
	return terms
}

type mdCandidate struct {
	document        string
	section, number int
	title, body     string
	address         []byte
	score           float64
	offset          int
}

// FTS5 treats punctuation as syntax unless quoted. Keep source identifiers
// mandatory so that incidental common words cannot satisfy a missing code.
func mdCandidates(ctx context.Context, db *sql.DB, q string, limit int) ([]mdCandidate, error) {
	terms := markdownTerms(q)
	var match string
	var seeds string
	if len(terms) == 1 && utf8.RuneCountInString(terms[0]) < 3 {
		match = terms[0]
		seeds = "SELECT rowid,0 AS score FROM block_fts WHERE instr(body,?)>0 ORDER BY rowid LIMIT ?"
	} else {
		// Short questions can otherwise be dominated by a single table
		// heading. With more terms, preserve coverage across the question
		// instead of letting one uncommon phrase overwhelm other evidence.
		if len(terms) <= 3 {
			terms = append(terms, markdownPhrases(q)...)
		}
		for i, t := range terms {
			terms[i] = ftsQuote(t)
		}
		match = "(" + strings.Join(terms, " OR ") + ")"
		for _, id := range mdIdentifier.FindAllString(strings.ToLower(q), 8) {
			match += " AND " + ftsQuote(id)
		}
		seeds = "SELECT rowid,-rank AS score FROM block_fts WHERE block_fts MATCH ? ORDER BY rank,rowid LIMIT ?"
	}
	// A table label often precedes a value in the next numbered source block.
	// Restrict neighbours to the same section and preserve a stable tie break.
	// Prefer a complete short label or a leading phrase over dispersed
	// matches. Only rerank the FTS candidate pool. No model is involved.
	words := strings.Fields(strings.ToLower(q))
	prefix := strings.Join(words[:min(3, len(words))], " ")
	if len(words) < 2 {
		prefix = ""
	}
	rows, err := db.QueryContext(ctx, `WITH matches AS MATERIALIZED (`+seeds+`),
 seeds AS MATERIALIZED (
 SELECT m.rowid,m.score*CASE WHEN ?<>'' AND f.body=? THEN 1.5
 WHEN ?<>'' AND instr(f.body,?)>0 THEN 1.12 ELSE 1.0 END AS score,
 CASE WHEN length(f.body)<=90 THEN 4 ELSE 0 END AS tail
 FROM matches m JOIN block_fts f ON f.rowid=m.rowid)
 SELECT b.document,b.section,b.number,s.title,f.body,b.address,k.score,b.number-a.number
 FROM seeds k JOIN blocks a ON a.id=k.rowid
 JOIN blocks b ON b.document=a.document AND b.section=a.section AND b.number BETWEEN a.number AND a.number+k.tail
 JOIN sections s ON s.document=b.document AND s.number=b.section JOIN block_fts f ON f.rowid=b.id
 ORDER BY k.score DESC,a.document,a.number,b.number`, match, max(20, limit*3), prefix, prefix, prefix, prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	var result []mdCandidate
	// Keep table column headings and values together (including repeated
	// values from different columns). Repeated independent hits are suppressed.
	expand := false
	previous := ""
	for len(result) < limit && rows.Next() {
		var c mdCandidate
		if err := rows.Scan(&c.document, &c.section, &c.number, &c.title, &c.body, &c.address, &c.score, &c.offset); err != nil {
			return nil, err
		}
		size := utf8.RuneCountInString(c.body)
		if c.offset == 0 {
			expand = size > 0 && size <= 90 && !seen[c.body]
		} else {
			if !expand || size > 120 || size == 0 || (!strings.ContainsFunc(c.body, unicode.IsDigit) && size > 24) {
				expand = false
				continue
			}
		}
		if size == 0 || seen[c.body] && !(c.offset > 0 && c.body == previous && strings.ContainsFunc(c.body, unicode.IsDigit)) {
			continue
		}
		seen[c.body] = true
		result = append(result, c)
		previous = c.body
	}
	return result, rows.Err()
}

type mdRead struct {
	dir       *os.Root
	pages     map[string]string
	fragments []workspace.SourceFragment
}

func (r *mdRead) load(d mdEdition) error {
	rev, fragments, hash, err := workspace.LatestSource(r.dir, d.id)
	if err != nil || rev.Number != d.revision || rev.SHA256 != d.source || hash != d.extraction {
		return staleMD(d.id)
	}
	if !wire.MatchesDigest(r.dir, d.manifestPath(), d.manifest) {
		return staleMD(d.id)
	}
	if d.change != "" {
		if !changeID.MatchString(d.change) {
			return staleMD(d.id)
		}
		if !wire.MatchesDigest(r.dir, "knowledge/accepted/"+d.change+".gfb", d.receipt) {
			return staleMD(d.id)
		}
		if !wire.MatchesDigest(r.dir, "knowledge/changes/"+d.change+".gfb", d.change) {
			return staleMD(d.id)
		}
	}
	r.fragments = fragments
	return nil
}

// Addresses are untrusted acceleration data. Decode only selected blocks,
// verify their byte ranges against the extraction, then take the quotation
// from the Markdown itself. Never follow a path supplied by SQLite.
func (r *mdRead) passage(d mdEdition, c mdCandidate) (p passage, err error) {
	defer func() {
		if recover() != nil {
			p = passage{}
			err = staleMD(d.id)
		}
	}()
	if c.document != d.id || d.id == "" || c.number < 1 || c.section < 1 || len(c.address) < 8 || string(c.address[4:8]) != "GMB1" {
		return p, staleMD(c.document)
	}
	b := fb.GetRootAsBlock(c.address, 0)
	if string(b.Document()) != d.id || int(b.Revision()) != d.revision || int(b.Section()) != c.section || int(b.Number()) != c.number {
		return p, staleMD(d.id)
	}
	fr := r.fragments
	pos, start, end := int(b.Fragment()), int(b.Start()), int(b.End())
	if pos < 1 || pos > len(fr) || start < 0 || start >= end || end > len(fr[pos-1].Text) || int(b.Page()) != fr[pos-1].Page {
		return p, staleMD(d.id)
	}
	expected := fr[pos-1].Text[start:end]
	sha := sha256.Sum256([]byte(expected))
	if !bytes.Equal(b.TextDigestBytes(), sha[:]) || normalizeMD(expected) != c.body {
		return p, staleMD(d.id)
	}
	file := fmt.Sprintf("documents/%s/sections/%04d.md", d.id, c.section)
	page, ok := r.pages[file]
	if !ok {
		raw, err := wire.Read(r.dir, file)
		if err != nil {
			return p, err
		}
		page = string(raw)
		r.pages[file] = page
	}
	heading := fmt.Sprintf("\n### Blok %d · fragment %d · [%d, %d)", c.number, pos, start, end)
	if !strings.HasPrefix(page, "# "+plain(c.title)+"\n") || !strings.Contains(page, heading) {
		return p, staleMD(d.id)
	}
	value, err := verifiedBlock(file, page, c.number, expected)
	if err != nil {
		return p, err
	}
	return passage{Document: d.id, Block: c.number, Text: value, Section: c.title, Draft: d.change == "", path: file, sha: d.source, structureSHA: d.structure, revision: d.revision, fragment: pos, page: int(b.Page()), start: start}, nil
}

func RetrieveMarkdown(ctx context.Context, root, q string, limit int) (Retrieval, error) {
	out, _, err := markdownPassages(ctx, root, q, limit, "")
	return out, err
}
func markdownPassages(ctx context.Context, root, q string, limit int, expected string) (Retrieval, []passage, error) {
	if limit == 0 {
		limit = 12
	}
	if blank(q) || len(q) > 16384 || strings.ContainsRune(q, 0) || limit < 1 || limit > 200 {
		return Retrieval{}, nil, errors.New("require a query up to 16384 bytes and a limit 1..200")
	}
	out := Retrieval{Hits: []indexes.Hit{}}
	var blocks []passage
	err := withMarkdown(ctx, root, expected, func(m mdSnapshot) error {
		out.Snapshot = m.snapshot
		if m.db == nil {
			return nil
		}
		candidates, err := mdCandidates(ctx, m.db, q, limit)
		if err != nil {
			return err
		}
		blocks, err = m.read(ctx, candidates)
		if err != nil {
			return err
		}
		for i, p := range blocks {
			c := candidates[i]
			out.Hits = append(out.Hits, indexes.Hit{ID: indexBlock(p.Document, p.Block), Doc: p.Document, Block: p.Block, Kind: "block", Path: p.path, Revision: p.revision, Fragment: p.fragment, Page: p.page, Start: p.start, End: p.start + len(p.Text), Label: p.Section, Text: p.Text, Draft: p.Draft, Via: "markdown", Score: c.score})
		}
		return nil
	})
	if err != nil {
		return Retrieval{}, nil, err
	}
	return out, blocks, ctx.Err()
}

// A snapshot is valid only inside the callback, under the workspace lock.
// Never hold it across provider or graph I/O.
type mdSnapshot struct {
	dir       *os.Root
	db        *sql.DB
	entries   map[string]mdEdition
	snapshot  string
	structure string // Excludes review state which may change while the planner runs.
}

func withMarkdown(ctx context.Context, root, expected string, use func(mdSnapshot) error) error {
	return inspectLocked(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock) error {
		docs, err := workspace.List(root, nil)
		if err != nil {
			return err
		}
		if expected != "" && markdownSourceSet(docs) != expected {
			return errors.New("Markdown source set changed, refresh the structure")
		}
		db, err := openMarkdownDB(ctx, dir, markdownDB, false, false)
		if errors.Is(err, fs.ErrNotExist) {
			if len(docs) > 0 {
				return staleMD("sources")
			}
			empty := digest([]byte(markdownFormat))
			return use(mdSnapshot{dir: dir, snapshot: empty, structure: empty})
		}
		if err != nil {
			return err
		}
		defer db.Close()
		entries, err := checkEditions(ctx, dir, db, docs, expected != "")
		if err != nil {
			return err
		}
		var snapshot, structure strings.Builder
		structure.WriteString(markdownFormat)
		snapshot.WriteString(markdownFormat)
		for _, doc := range docs {
			d := entries[doc.ID]
			fmt.Fprintf(&structure, "\n%s\t%d\t%s\t%s\t%s", doc.ID, d.revision, d.source, d.extraction, d.structure)
			fmt.Fprintf(&snapshot, "\n%s\t%s\t%s\t%s", doc.ID, doc.SourceSHA, d.structure, d.receipt)
		}
		return use(mdSnapshot{dir: dir, db: db, entries: entries, snapshot: digest([]byte(snapshot.String())), structure: digest([]byte(structure.String()))})
	})
}

func (m mdSnapshot) read(ctx context.Context, candidates []mdCandidate) ([]passage, error) {
	// Each source is opened and checked once. Independent source reads
	// may run concurrently, but matches must retain SQL rank order.
	var docsInOrder []string
	groups := make(map[string][]int)
	for i, c := range candidates {
		if _, ok := groups[c.document]; !ok {
			docsInOrder = append(docsInOrder, c.document)
		}
		groups[c.document] = append(groups[c.document], i)
	}
	blocks := make([]passage, len(candidates))
	err := readOrdered(len(docsInOrder), 1, func(i int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		doc := docsInOrder[i]
		d, ok := m.entries[doc]
		if !ok {
			return staleMD(doc)
		}
		read := mdRead{dir: m.dir, pages: map[string]string{}}
		if err := read.load(d); err != nil {
			return err
		}
		for _, idx := range groups[doc] {
			if err := ctx.Err(); err != nil {
				return err
			}
			p, err := read.passage(d, candidates[idx])
			if err != nil {
				return err
			}
			blocks[idx] = p
		}
		return nil
	})
	return blocks, err
}

package analysis

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

func (c mdCandidate) key() blockID { return blockID{c.document, c.number} }

// Exact probes are useful for quoted expressions, codes and table labels.
// They still go through the checked source reader. Never run model-generated
// SQL, Cypher, file paths, regexes or command arguments.
func literalBlocks(ctx context.Context, db *sql.DB, term string, limit int) ([]mdCandidate, error) {
	q := normalizeMD(term)
	cond := "block_fts MATCH ?"
	arg := ftsQuote(q)
	if utf8.RuneCountInString(q) < 3 {
		cond = "instr(f.body,?)>0"
		arg = q
	}
	rows, err := db.QueryContext(ctx, `SELECT b.document,b.section,b.number,s.title,f.body,b.address
      FROM block_fts f JOIN blocks b ON b.id=f.rowid JOIN sections s ON s.document=b.document AND s.number=b.section
      WHERE `+cond+` ORDER BY length(f.body),b.document,b.number LIMIT ?`, arg, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []mdCandidate
	for rows.Next() {
		var c mdCandidate
		if err := rows.Scan(&c.document, &c.section, &c.number, &c.title, &c.body, &c.address); err != nil {
			return nil, err
		}
		hits = append(hits, c)
	}
	return hits, rows.Err()
}

type hybridCandidates struct {
	ranked []mdCandidate
	seeds  []indexes.BlockRef
	graph  indexes.Neighborhood
}

// Fuse independent rankings instead of comparing SQLite BM25 values from
// different languages. Preserve a leading hit for each part of the question.
func (h *hybridCandidates) search(ctx context.Context, m mdSnapshot, p *HybridPlan, question string) (bool, error) {
	if m.db == nil {
		return false, nil
	}
	// An invented identifier must not be answered from a generic match even
	// when the planner omitted the code. A partial comparison can still
	// succeed if at least one of its identifiers exists.
	if ids := mdIdentifier.FindAllString(question, 8); len(ids) > 0 {
		found := false
		for _, id := range ids {
			hits, err := literalBlocks(ctx, m.db, id, 1)
			if err != nil {
				return false, err
			}
			if len(hits) > 0 {
				found = true
				break
			}
		}
		if !found {
			return false, nil
		}
	}
	var lists [][]mdCandidate
	for _, q := range p.Queries {
		list, err := mdCandidates(ctx, m.db, q, 28)
		if err != nil {
			return false, err
		}
		list = slices.DeleteFunc(list, func(c mdCandidate) bool { return c.offset != 0 })
		lists = append(lists, list)
	}
	for _, q := range p.MarkdownTerms {
		list, err := literalBlocks(ctx, m.db, q, 16)
		if err != nil {
			return false, err
		}
		lists = append(lists, list)
	}
	scores := map[blockID]float64{}
	for i, list := range lists {
		for j, c := range list {
			key := c.key()
			if _, ok := scores[key]; !ok {
				h.ranked = append(h.ranked, c)
			}
			weight := 1.0
			if i >= len(p.Queries) || strings.Contains(c.body, normalizeMD(p.Queries[i])) {
				weight = 1.6
			}
			scores[key] += weight / float64(4+j)
		}
	}
	slices.SortStableFunc(h.ranked, func(a, b mdCandidate) int { return cmp.Compare(scores[b.key()], scores[a.key()]) })
	var leading []mdCandidate
	seen := map[blockID]bool{}
	for _, list := range lists {
		if len(list) > 0 && !seen[list[0].key()] {
			seen[list[0].key()] = true
			leading = append(leading, list[0])
		}
	}
	for _, c := range h.ranked {
		if !seen[c.key()] {
			leading = append(leading, c)
		}
	}
	h.ranked = leading
	for _, c := range leading[:min(24, len(leading))] {
		d := m.entries[c.document]
		if d.change != "" {
			h.seeds = append(h.seeds, indexes.BlockRef{Document: d.id, Revision: d.revision, Number: c.number})
		}
	}
	return true, nil
}

func currentGraph(dir *os.Root, head func(string) string) (indexes.State, string) {
	if pending, err := pendingBackend(dir); err != nil || pending != "" {
		return indexes.State{}, "stale"
	}
	s, err := readBoundIndex(dir, false)
	if err != nil {
		return indexes.State{}, "unavailable"
	}
	if s.Generation == "" {
		return s, "disabled"
	}
	if s.Format != indexes.Format || s.Phase != "accepted" || s.Head == "" || s.Head != head(dir.Name()) {
		return s, "stale"
	}
	return s, ""
}

func (h *hybridCandidates) expand(ctx context.Context, s indexes.State, p *HybridPlan) string {
	if len(h.seeds)+len(p.GraphTerms) == 0 {
		return "no_matches"
	}
	scope, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if !indexes.Reachable(scope, s.Backend) {
		return "offline"
	}
	r, err := indexes.Open(scope, s.Backend)
	if err != nil {
		return "offline"
	}
	defer r.Close()
	// Both reads are independent. Wait for the full integrity check
	// before accepting any addresses, even if traversal already returned.
	checked := make(chan error, 1)
	go func() { checked <- r.Validate(scope, s) }()
	graph, err := r.Related(scope, s, h.seeds, p.GraphTerms, p.Depth)
	if validation := <-checked; err != nil || validation != nil {
		return "unavailable"
	}
	if len(graph.Blocks) == 0 {
		return "no_matches"
	}
	h.graph = graph
	return "used"
}

func (out *AskResult) hybridPassages(ctx context.Context, root, expected string) (passageSelection, error) {
	var h hybridCandidates
	var graph indexes.State
	var result passageSelection
	out.Retrieval = "markdown"
	err := withMarkdown(ctx, root, expected, func(m mdSnapshot) error {
		if out.Snapshot != "" && out.Snapshot != m.structure {
			return errors.New("Markdown source changed during planning, ask again")
		}
		out.Snapshot = m.structure
		search, err := h.search(ctx, m, out.HybridPlan, out.Query)
		if err != nil {
			return err
		}
		if !search {
			out.GraphStatus = "skipped"
			return nil
		}
		// Discard outdated publications cheaply. Only a graph that actually
		// supplies addresses needs a full worktree check, below.
		graph, out.GraphStatus = currentGraph(m.dir, workspace.CommittedProjectionHead)
		if out.GraphStatus != "" {
			return out.collectHybrid(ctx, m, &h, &result)
		}
		return nil
	})
	if err != nil || out.GraphStatus != "" {
		return result, err
	}
	out.GraphStatus = h.expand(ctx, graph, out.HybridPlan)
	if err := ctx.Err(); err != nil {
		return result, err
	}
	err = withMarkdown(ctx, root, expected, func(m mdSnapshot) error {
		if out.Snapshot != m.structure {
			return errors.New("Markdown source changed during lookup, ask again")
		}
		if out.GraphStatus == "used" {
			now, status := currentGraph(m.dir, workspace.ProjectionHead)
			if status != "" || now.Space != graph.Space || now.Generation != graph.Generation || now.Head != graph.Head {
				out.GraphStatus = "stale"
				h.graph = indexes.Neighborhood{}
			}
		}
		return out.collectHybrid(ctx, m, &h, &result)
	})
	return result, err
}

// Resolve graph pointers by document, exact revision and block. A malformed
// or stale graph cannot introduce another document or suppress local results.
func graphCandidates(ctx context.Context, m mdSnapshot, refs []indexes.BlockRef) ([]mdCandidate, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	query, err := m.db.PrepareContext(ctx, `SELECT b.section,s.title,f.body,b.address FROM blocks b
        JOIN sections s ON s.document=b.document AND s.number=b.section JOIN block_fts f ON f.rowid=b.id
        WHERE b.document=? AND b.number=?`)
	if err != nil {
		return nil, err
	}
	defer query.Close()
	var hits []mdCandidate
	for _, ref := range refs {
		d, ok := m.entries[ref.Document]
		if !ok || d.revision != ref.Revision || d.change == "" {
			return nil, nil
		}
		c := mdCandidate{document: d.id, number: ref.Number}
		err := query.QueryRowContext(ctx, d.id, ref.Number).Scan(&c.section, &c.title, &c.body, &c.address)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		hits = append(hits, c)
	}
	return hits, nil
}

// Preserve table values immediately after short headings, even at zero
// prose radius. Keep separate block numbers and never cross a section.
func contextBlocks(ctx context.Context, m mdSnapshot, anchors []mdCandidate, radius int) ([]mdCandidate, error) {
	window, err := m.db.PrepareContext(ctx, `SELECT b.number,f.body,b.address FROM blocks b JOIN block_fts f ON f.rowid=b.id
        WHERE b.document=? AND b.section=? AND b.number BETWEEN ? AND ? ORDER BY b.number`)
	if err != nil {
		return nil, err
	}
	defer window.Close()
	var hits []mdCandidate
	seen := map[blockID]bool{}
	add := func(c mdCandidate) {
		if c.body != "" && !seen[c.key()] {
			seen[c.key()] = true
			hits = append(hits, c)
		}
	}
	var nearby []mdCandidate
	for i, c := range anchors {
		add(c)
		short := utf8.RuneCountInString(c.body) <= 90
		before, after := radius, radius
		if i >= 24 {
			before, after = 0, 0
		}
		if short {
			before, after = max(before, 1), 4
		}
		if before+after == 0 {
			continue
		}
		rows, err := window.QueryContext(ctx, c.document, c.section, c.number-before, c.number+after)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			b := mdCandidate{document: c.document, section: c.section, title: c.title}
			if err := rows.Scan(&b.number, &b.body, &b.address); err != nil {
				rows.Close()
				return nil, err
			}
			if b.number == c.number {
				continue
			}
			n := utf8.RuneCountInString(b.body)
			if short && n > 0 && n <= 120 && (n <= 24 || strings.ContainsFunc(b.body, unicode.IsDigit)) {
				add(b)
			} else {
				if b.number > c.number {
					short = false
				}
				if b.number <= c.number+radius {
					nearby = append(nearby, b)
				}
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rows.Close()
	}
	for _, c := range nearby {
		add(c)
	}
	return hits, nil
}

func (out *AskResult) collectHybrid(ctx context.Context, m mdSnapshot, h *hybridCandidates, s *passageSelection) error {
	gh, err := graphCandidates(ctx, m, h.graph.Blocks)
	if err != nil {
		return err
	}
	if len(gh) == 0 && out.GraphStatus == "used" {
		out.GraphStatus = "stale"
	}
	// Blend graph addresses into the lexical ranking without allowing a
	// high-degree card to crowd out the planner's search terms.
	via := map[blockID]bool{}
	for _, c := range gh {
		via[c.key()] = true
	}
	var anchors []mdCandidate
	unique := map[blockID]bool{}
	add := func(c mdCandidate) {
		if !unique[c.key()] && len(anchors) < 72 {
			unique[c.key()] = true
			anchors = append(anchors, c)
		}
	}
	for i, j := 0, 0; i < len(h.ranked) || j < len(gh); {
		for n := 0; n < 3 && i < len(h.ranked); n++ {
			add(h.ranked[i])
			i++
		}
		if j < len(gh) {
			add(gh[j])
			j++
		}
	}
	candidates, err := contextBlocks(ctx, m, anchors, out.HybridPlan.Neighbors)
	if err != nil {
		return err
	}
	blocks, err := m.read(ctx, candidates)
	if err != nil {
		return err
	}
	s.queues = [][]passage{blocks}
	if len(gh) > 0 {
		out.GraphCards = h.graph.Cards
		out.graphVia = via
	}
	return ctx.Err()
}

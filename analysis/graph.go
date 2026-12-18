package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

// ExploreGraph deliberately uses only Neo4j. Never present a fallback from
// another backend as a verified graph traversal.
func ExploreGraph(ctx context.Context, root string, opt indexes.GraphOptions, quotes bool) (indexes.GraphResult, error) {
	var empty indexes.GraphResult
	opt.Defaults()
	if err := opt.Validate(); err != nil {
		return empty, err
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return empty, err
	}
	defer dir.Close()
	s, err := readIndex(dir)
	if err != nil {
		return empty, err
	}
	if s.Generation == "" || (s.Backend != "neo4j" && s.Backend != "both") {
		return empty, errors.New("no published Neo4j index; run genesis project indexes --backend both or use genesis relations <uuid> offline")
	}
	if s.Format != indexes.Format || s.Model != indexes.Model || s.Head == "" || s.Head != workspace.ProjectionHead(root) {
		return empty, errors.New("stale graph or uncommitted inputs; check workspace changes and run genesis project indexes")
	}
	r, err := indexes.Open(ctx, "neo4j")
	if err != nil {
		return empty, err
	}
	defer r.Close()
	if err = r.Validate(ctx, s); err != nil {
		return empty, fmt.Errorf("check Neo4j generation (genesis project indexes --status): %w", err)
	}
	out, err := r.Explore(ctx, s, opt)
	if err != nil {
		return empty, err
	}

	// The receipt can change during the read. Keep database I/O outside the
	// publication lock and verify the selected cards on the same Git trees.
	lock, err := workspace.LockKnowledge(root)
	if err != nil {
		return empty, err
	}
	defer lock.Close()
	now, err := readIndex(dir)
	if err != nil {
		return empty, err
	}
	if now.Space != s.Space || now.Generation != s.Generation || now.Head != s.Head || workspace.ProjectionHead(root) != s.Head {
		return empty, errors.New("graph changed during lookup; retry the query")
	}
	if err := graphMarkdown(dir, &out, quotes); err != nil {
		return empty, err
	}
	return out, nil
}

// Only read exact quotes from accepted evidence files. Never trust a path or
// text supplied by a database without verifying its address in Markdown.
func graphMarkdown(dir *os.Root, out *indexes.GraphResult, quotes bool) error {
	hits := []indexes.Hit{}
	cards := map[string]bool{}
	add := func(c indexes.GraphCard) {
		if !cards[c.ID] {
			hits = append(hits, indexes.Hit{ID: c.ID, Label: c.Label, Path: c.Path, Kind: "artifact"})
			cards[c.ID] = true
		}
	}
	for _, c := range out.Matches {
		add(c)
	}
	var citations []*indexes.GraphSource
	var visit func(*indexes.Branch)
	visit = func(b *indexes.Branch) {
		add(b.GraphCard)
		for i := range b.Sources {
			citations = append(citations, &b.Sources[i])
		}
		for _, child := range b.Children {
			visit(child)
		}
	}
	if out.Root != nil {
		visit(out.Root)
	}
	first := len(hits)
	for _, c := range citations {
		hits = append(hits, indexes.Hit{Kind: "block", Doc: c.Document, Revision: c.Revision, Path: c.Path, Block: c.Block})
	}
	pages := map[string]string{}
	if err := readMarkdownHits(dir, hits, false, pages); err != nil {
		return err
	}
	if !quotes {
		return nil
	}
	for i, c := range citations {
		if err := uuid.Validate(c.ID); err != nil {
			return errors.New("invalid graph evidence ID")
		}
		raw, err := dir.ReadFile("knowledge/evidence/" + c.ID + ".json")
		if os.IsNotExist(err) {
			raw, err = dir.ReadFile("knowledge/structural-discovery/evidence/" + c.ID + ".json")
		}
		if err != nil {
			return err
		}
		var e evidence
		if err := json.Unmarshal(raw, &e); err != nil {
			return err
		}
		// A repeated phrase in a different block is not the same citation.
		_, header, _ := strings.Cut(pages[c.Path], fmt.Sprintf("\n### Blok %d · fragment ", c.Block))
		var fragment, start, end int
		_, err = fmt.Sscanf(header, "%d · [%d, %d)", &fragment, &start, &end)
		text := hits[first+i].Text
		if err != nil || e.Schema != "genesis.evidence/v1" || e.ID != c.ID || e.DocumentID != c.Document || e.Revision != c.Revision ||
			e.Fragment != fragment || start < 0 || end-start != len(text) || e.Start < start || e.End > end ||
			e.End <= e.Start || text[e.Start-start:e.End-start] != e.Quote {
			return fmt.Errorf("evidence %s does not match %s block %d", c.ID, c.Path, c.Block)
		}
		c.Quote = e.Quote
	}
	return nil
}

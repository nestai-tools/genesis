package analysis

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
	"github.com/nestai-tools/genesis/projection/indexes"
)

// Section Markdown preserves all source whitespace by adding four spaces per
// line. Only unindented block headings delimit source passages.
func markdownBlock(page string, number int) (string, error) {
	_, tail, ok := strings.Cut(page, fmt.Sprintf("\n### Blok %d · fragment ", number))
	if !ok {
		return "", fmt.Errorf("block %d missing from Markdown", number)
	}
	_, body, ok := strings.Cut(tail, "\n")
	if !ok || !strings.HasPrefix(body, "\n    ") {
		return "", fmt.Errorf("invalid Markdown block %d", number)
	}
	body = strings.TrimPrefix(body, "\n    ")
	if before, _, found := strings.Cut(body, "\n\n### Blok "); found {
		body = before + "\n\n"
	}
	if !strings.HasSuffix(body, "\n\n") {
		return "", fmt.Errorf("incomplete Markdown block %d", number)
	}
	return strings.ReplaceAll(strings.TrimSuffix(body, "\n\n"), "\n    ", "\n"), nil
}

// Only accept a known card or an addressed section, never an arbitrary path
// returned by an adapter. Read the actual Markdown, even on a vector hit.
func hydrate(dir *os.Root, hits []indexes.Hit, draft bool) error {
	pages := map[string]string{}
	if err := readMarkdownHits(dir, hits, draft, pages); err != nil {
		return err
	}
	attachStatements(hits, pages)
	return nil
}

func readMarkdownHits(dir *os.Root, hits []indexes.Hit, draft bool, pages map[string]string) error {
	for i := range hits {
		h := &hits[i]
		if h.Draft && !draft || !fs.ValidPath(h.Path) || !strings.HasSuffix(h.Path, ".md") {
			return fmt.Errorf("invalid index address %q", h.Path)
		}
		switch h.Kind {
		case "artifact":
			parts := strings.Split(h.Path, "/")
			valid := !h.Draft && h.Path == "knowledge/artifacts/"+h.ID+".md" && len(parts) == 3
			if !h.Draft && len(parts) == 4 {
				valid = parts[0] == "knowledge" && parts[1] == structuralStage && changeID.MatchString(parts[2]) && parts[3] == h.ID+".md"
			}
			if h.Draft && len(parts) == 5 {
				valid = parts[0] == "knowledge" && parts[1] == "reviews" && changeID.MatchString(parts[2]) && parts[3] == "artifacts" && parts[4] == h.ID+".md"
			}
			if !valid {
				return fmt.Errorf("invalid card address %q", h.Path)
			}
		case "section", "block":
			n, err := strconv.Atoi(strings.TrimSuffix(path.Base(h.Path), ".md"))
			if err != nil || n < 1 || h.Revision < 1 || h.Block < 1 || strings.Contains(h.Doc, "/") || h.Path != fmt.Sprintf("documents/%s/sections/%04d.md", h.Doc, n) {
				return fmt.Errorf("invalid section address %q", h.Path)
			}
		default:
			return fmt.Errorf("unsupported index kind %q", h.Kind)
		}
		page, ok := pages[h.Path]
		if !ok {
			raw, err := dir.ReadFile(h.Path)
			if err != nil {
				return err
			}
			page = string(raw)
			pages[h.Path] = page
		}
		if h.Kind != "block" && !strings.HasPrefix(page, "# "+plain(h.Label)+"\n") {
			return fmt.Errorf("index title mismatch at %s", h.Path)
		}
		switch h.Kind {
		case "block":
			body, err := markdownBlock(page, h.Block)
			if err != nil {
				return fmt.Errorf("%s: %w", h.Path, err)
			}
			h.Text = body
		case "section":
			h.Text, _, _ = strings.Cut(page, "\n### Blok ")
			if _, tail, ok := strings.Cut(h.Text, "\n\n"); ok {
				if _, body, ok := strings.Cut(tail, "\n\n"); ok {
					h.Text = body
				}
			}
			h.Text = strings.TrimSpace(h.Text)
		case "artifact":
			h.Text, _, _ = strings.Cut(page, "\n[Artefakt JSON]")
			h.Text, _, _ = strings.Cut(h.Text, "\n## ")
			_, body, ok := strings.Cut(h.Text, "\n`"+h.ID+"`\n")
			if !ok {
				return fmt.Errorf("card identity mismatch at %s", h.Path)
			}
			h.Text = strings.TrimSpace(body)
		}
	}
	return nil
}

// Only include statements on a selected card whose own Markdown citation
// points at the exact revision, section and block in the packet.
var cardLink = regexp.MustCompile(`\[([^\]\n]+)\]\([a-f0-9-]{36}\.md\)`)

func attachStatements(hits []indexes.Hit, pages map[string]string) {
	type address struct {
		path  string
		block int
	}
	selected := map[address]*indexes.Hit{}
	for i, h := range hits {
		if h.Kind == "block" {
			selected[address{h.Path, h.Block}] = &hits[i]
		}
	}
	if len(selected) == 0 {
		return
	}
	for _, card := range hits {
		if card.Kind != "artifact" || card.Draft {
			continue
		}
		for line := range strings.SplitSeq(pages[card.Path], "\n") {
			if !strings.HasPrefix(line, "- ") || !strings.Contains(line, "**") {
				continue
			}
			i := strings.LastIndex(line, " · [")
			if i < 0 {
				continue
			}
			cite, link, ok := strings.Cut(line[i:], "](../../")
			if !ok {
				continue
			}
			_, id, ok := strings.Cut(cite, " · blok ")
			if !ok {
				continue
			}
			n, err := strconv.Atoi(id)
			h := selected[address{strings.TrimSuffix(link, ")"), n}]
			if err != nil || h == nil || h.Draft || len(h.Statements) >= 2 || !strings.HasPrefix(cite, fmt.Sprintf(" · [%s · r%d · fragment ", h.Doc, h.Revision)) {
				continue
			}
			statement := cardLink.ReplaceAllString(line[:i], "$1")
			if !strings.Contains(statement, " → ") {
				statement = "- " + plain(card.Label) + " · " + strings.TrimPrefix(statement, "- ")
			}
			if !slices.Contains(h.Statements, statement) {
				h.Statements = append(h.Statements, statement)
			}
		}
	}
}

// Recheck the file generation after lookup. Database reads may overlap a
// new commit, so never combine candidates from one revision with another.
func fastSearch(ctx context.Context, root, q string, limit int, draft bool) (Retrieval, bool, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return Retrieval{}, false, err
	}
	defer dir.Close()
	s, err := readIndex(dir)
	if err != nil {
		return Retrieval{}, false, err
	}
	if !s.Readable() || s.Head == "" || s.Head != workspace.ProjectionHead(root) {
		return Retrieval{}, false, nil
	}
	hits, _, err := searchGeneration(ctx, s, q, limit, draft)
	if err != nil || len(hits) == 0 {
		return Retrieval{}, false, ctx.Err()
	}
	lock, err := workspace.LockKnowledge(root)
	if err != nil {
		return Retrieval{}, false, err
	}
	defer lock.Close()
	now, err := readIndex(dir)
	if err != nil {
		return Retrieval{}, false, err
	}
	if now.Generation != s.Generation || workspace.ProjectionHead(root) != s.Head {
		return Retrieval{}, false, nil
	}
	if err = hydrate(dir, hits, draft); err != nil {
		return Retrieval{}, false, err
	}
	return Retrieval{Snapshot: s.Snapshot, Hits: hits, Accepted: s.Accepted}, true, nil
}

func searchGeneration(ctx context.Context, s indexes.State, q string, limit int, draft bool) ([]indexes.Hit, string, error) {
	backend := s.Backend
	r, err := indexes.Open(ctx, backend)
	if err != nil && s.Backend == "both" {
		for _, backend = range []string{"neo4j", "pgvector"} {
			r, err = indexes.Open(ctx, backend)
			if err == nil || ctx.Err() != nil {
				break
			}
		}
	}
	if err != nil {
		return nil, "", err
	}
	defer r.Close()
	hits, err := r.Search(ctx, s, q, limit, draft)
	return hits, backend, err
}

// The packet is a selection of complete addressed passages. Do not silently
// truncate a quotation to squeeze it into the remaining budget.
func indexedPacket(hits []indexes.Hit, budget int) *Packet {
	p := &Packet{Estimator: projection.Estimator, Budget: budget}
	var b strings.Builder
	appendItem := func(s string) bool {
		if projection.Tokens(b.String()+s) > budget {
			return false
		}
		b.WriteString(s)
		return true
	}
	var intros []indexes.Hit
	var blocks []string
	for _, h := range hits {
		if h.Kind == "block" {
			prefix := ""
			if len(h.Statements) > 0 {
				prefix = strings.Join(h.Statements, "\n") + "\n"
			}
			blocks = append(blocks, fmt.Sprintf("%s- [%s · r%d · blok %d](%s)\n\n    %s\n\n", prefix, plain(h.Doc), h.Revision, h.Block, h.Path, strings.ReplaceAll(h.Text, "\n", "\n    ")))
		} else {
			intros = append(intros, h)
		}
	}
	for i := 0; i < max(len(intros), len(blocks)); i++ {
		if i < len(intros) {
			h := intros[i]
			included := appendItem(fmt.Sprintf("[%s](%s)\n\n%s\n\n", plain(h.Label), h.Path, h.Text))
			if h.Kind == "artifact" {
				if included {
					p.Included++
				} else {
					p.Omitted++
				}
			}
		}
		if i < len(blocks) {
			if appendItem(blocks[i]) {
				p.Evidence++
			} else {
				p.Unread++
			}
		}
	}
	p.Content = b.String()
	p.Tokens = projection.Tokens(p.Content)
	return p
}

// Keep byte ranges in the source revision meaningful. A modified passage
// needs a new revision before a model can cite it.
func verifiedBlock(file, page string, id int, expected string) (string, error) {
	value, err := markdownBlock(page, id)
	if err != nil || value != expected {
		return "", fmt.Errorf("Markdown no longer matches the source at %s block %d", file, id)
	}
	return value, nil
}

func verifyPassages(root string, blocks []passage) error {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	pages := map[string]string{}
	for i, b := range blocks {
		page, ok := pages[b.path]
		if !ok {
			raw, err := dir.ReadFile(b.path)
			if err != nil {
				return err
			}
			page = string(raw)
			pages[b.path] = page
		}
		value, err := verifiedBlock(b.path, page, b.Block, b.Text)
		if err != nil {
			return err
		}
		blocks[i].Text = value
	}
	return nil
}

package analysis_test

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

// Assemble a reproducible 10-page PDF from the two public quick-start kits.
// The provider is deterministic. This checks transport and citations, not LLM accuracy.
func TestTenPageExtraction(t *testing.T) {
	for _, name := range []string{"pdfunite", "pdftotext", "pdfimages"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("requires %s", name)
		}
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	var files []string
	for _, lang := range []string{"pl", "en"} {
		z, err := zip.OpenReader("../docs/examples/library-" + lang + ".zip")
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		for _, name := range []string{"ticket", "manual", "parts", "stock", "team"} {
			data, err := fs.ReadFile(&z.Reader, name+".pdf")
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, lang+name+".pdf")
			if err := os.WriteFile(file, data, 0600); err != nil {
				t.Fatal(err)
			}
			files = append(files, file)
		}
	}
	pdf := filepath.Join(dir, "book.pdf")
	if out, err := exec.Command("pdfunite", append(files, pdf)...).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	files[9] = files[4]
	next := filepath.Join(dir, "revised.pdf")
	if out, err := exec.Command("pdfunite", append(files, next)...).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	t.Run("default", func(t *testing.T) {
		checkTenPages(t, pdf, next, analysis.ProcessOptions{Until: "knowledge"}, []int{1, 5, 9})
	})
	t.Run("one_section", func(t *testing.T) {
		checkTenPages(t, pdf, next, analysis.ProcessOptions{Until: "knowledge", BatchSections: 1}, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10})
	})
}

func checkTenPages(t *testing.T, pdf, next string, opt analysis.ProcessOptions, wantStarts []int) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := t.TempDir()
	ctx := t.Context()
	if _, err := genesis.Init(root, "tenpages"); err != nil {
		t.Fatal(err)
	}
	if _, err := genesis.Add(root, pdf, "book", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := analysis.ConfigureSchema(ctx, root, []string{"technical", "legal", "scientific", "literature"}, nil); err != nil {
		t.Fatal(err)
	}
	// One section per page. Discovery reports repeated literal mentions,
	// including types that need no new definitions.
	labels := [][2]string{{"Orion P4", "Object"}, {"F-08", "Object"}, {"Marta Lis", "Person"}}
	seen := map[int]bool{}
	input := map[int]string{}
	var pages []int
	provider := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		_, data, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var v struct{ Blocks []analysis.InputBlock }
		if err := json.Unmarshal([]byte(data), &v); err != nil {
			return nil, err
		}
		schema := string(task.Schema)
		if strings.Contains(schema, "document_type") {
			var sections []map[string]any
			var hits []analysis.TypeOccurrence

			for i, b := range v.Blocks {
				input[b.ID] = b.Text
				if i == 0 || b.Page != v.Blocks[i-1].Page {
					sections = append(sections, map[string]any{"first": b.ID, "title": fmt.Sprintf("Page %d", b.Page), "kind": "manual", "summary": "Service", "topics": []string{}, "continues": false})
				}
				sections[len(sections)-1]["last"] = b.ID
				for _, pair := range labels {
					if strings.Contains(b.Text, pair[0]) {
						hits = append(hits, analysis.TypeOccurrence{Type: pair[1], Blocks: []int{b.ID}})
					}
				}
			}
			return json.Marshal(map[string]any{"document_type": "manual", "sections": sections, "schema_scan": map[string]any{"complete": true, "candidates": []any{}, "occurrences": hits}})
		}
		if !strings.Contains(task.Prompt, `"block_hints"`) || !strings.Contains(task.Prompt, `"other_types"`) {
			return nil, fmt.Errorf("missing scoped catalog")
		}
		first := v.Blocks[0]
		pages = append(pages, first.Page)
		for _, b := range v.Blocks {
			if seen[b.ID] || input[b.ID] != b.Text {
				return nil, fmt.Errorf("duplicate or changed block %d", b.ID)
			}
			seen[b.ID] = true
		}
		// Choose one literal source mention per page in each group.
		var artifacts, mentions, evidence []map[string]any
		lastPage := 0
		for _, b := range v.Blocks {
			if b.Page == lastPage {
				continue
			}
			for _, pair := range labels {
				if strings.Contains(b.Text, pair[0]) {
					key := fmt.Sprintf("a%d", b.Page)
					artifacts = append(artifacts, map[string]any{"key": key, "label": pair[0], "type": pair[1], "aliases": []string{}, "description": "Service record"})
					mentions = append(mentions, map[string]any{"artifact": key, "name": pair[0], "evidence": len(evidence)})
					evidence = append(evidence, map[string]any{"block": b.ID, "quote": strings.TrimSpace(b.Text)})
					lastPage = b.Page
					break
				}
			}
		}
		return json.Marshal(map[string]any{"artifacts": artifacts, "mentions": mentions, "evidence": evidence, "assertions": []any{}, "relations": []any{}})
	}
	if _, err := analysis.Process(ctx, root, opt, provider); err != nil {
		t.Fatal(err)
	}
	check := func(rev int) {
		t.Helper()
		changes, err := filepath.Glob(filepath.Join(root, "knowledge", "changes", "*.gfb"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range changes {
			var result struct {
				Run      struct{ Revision int }
				Evidence []struct{ Fragment, Revision int }
			}
			if err := wire.Unmarshal(read(t, path), &result); err != nil {
				t.Fatal(err)
			}
			if result.Run.Revision != rev {
				continue
			}
			if len(result.Evidence) != 10 {
				t.Fatal(len(result.Evidence))
			}
			for i, e := range result.Evidence {
				if e.Fragment != i+1 || e.Revision != rev {
					t.Fatal("wrong citation", e)
				}
			}
			t.Logf("r%d: %d source blocks, 10 pages with validated citations, batches starting on pages %v", rev, len(input), pages)
			return
		}
		t.Fatal("missing change", rev)
	}
	check(1)
	if len(seen) != len(input) || !slices.Equal(pages, wantStarts) {
		t.Fatal(len(seen), len(input), pages)
	}

	// Only the group containing the changed last page needs another call.
	if _, err := genesis.Add(root, next, "book", nil); err != nil {
		t.Fatal(err)
	}
	clear(input)
	clear(seen)
	pages = nil
	if _, err := analysis.Process(ctx, root, opt, provider); err != nil {
		t.Fatal(err)
	}
	check(2)
	if len(pages) != 1 || pages[0] != wantStarts[len(wantStarts)-1] {
		t.Fatal("expected only the last batch", pages)
	}
}

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/workspace"
)

func TestSourcePageAndVisualStructure(t *testing.T) {
	requirePoppler(t)
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm needed")
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := t.TempDir()
	t.Chdir(root)
	runInitOK(t)
	writePDF(t, "form.pdf", "Form. Data. Group. A B")
	runJSON[workspace.AddResult](t, "add", "form.pdf", "--id", "form", "--json")
	page := func() analysis.PageImage {
		return runJSON[analysis.PageImage](t, "source", "page", "form", "--page", "1", "--json")
	}
	p := page()
	if p.Cached || p.Page != 1 || p.Document != "form" || p.Revision != 1 || !filepath.IsAbs(p.Path) || len(p.SHA) != 64 || len(p.PNG) != 0 || !page().Cached {
		t.Fatal(p)
	}
	raw, err := os.ReadFile(p.Path)
	if err != nil || !bytes.HasPrefix(raw, []byte("\x89PNG")) {
		t.Fatal("missing image", err)
	}
	if err = os.WriteFile(p.Path, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if regenerated := page(); regenerated.Cached || regenerated.SHA != p.SHA {
		t.Fatal("corrupt cache reused")
	}
	for _, n := range []int{-1, 0, 3} {
		if _, err = analysis.SourcePage(t.Context(), root, "form", n); err == nil {
			t.Fatal("accepted page", n)
		}
	}
	if blank, err := analysis.SourcePage(t.Context(), root, "form", 2); err != nil || blank.Page != 2 || blank.SHA == p.SHA {
		t.Fatal("blank physical page", err)
	}
	calls := 0
	gen := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		calls++
		if calls == 1 {
			if len(task.Pages) != 1 || task.Pages[0] != p.PageRef || len(task.Images) != 0 {
				return nil, fmt.Errorf("unexpected offered pages %v", task.Pages)
			}
			return []byte(`{"request_pages":[1]}`), nil
		}
		if len(task.Images) != 1 || len(task.Pages) != 0 || !bytes.Equal(task.Images[0].PNG, raw) {
			return nil, fmt.Errorf("missing original page")
		}
		return []byte(`{"document_type":"form","sections":[{"first":1,"last":1,"kind":"form","title":"Form","summary":"Fields","topics":["Data"],"continues":false,"layout":[{"block":1,"kind":"table","label":"Data","depth":0},{"block":1,"kind":"column","label":"Group","depth":1}]}]}`), nil
	}
	opt := analysis.Options{ID: "form", Stage: "structure", Settings: analysis.Settings{Provider: "codex", Model: "fixture"}}
	if _, err = analysis.Analyze(t.Context(), root, opt, gen); err != nil || calls != 2 {
		t.Fatal(calls, err)
	}
	md, err := os.ReadFile("documents/form/sections/0001.md")
	if err != nil || !bytes.Contains(md, []byte("Układ dokumentu")) || !bytes.Contains(md, []byte("column")) {
		t.Fatal(string(md), err)
	}
	task, err := analysis.Analyze(t.Context(), root, analysis.Options{ID: "form", Stage: "knowledge"}, nil)
	if err != nil || task.Task == nil || !strings.Contains(task.Task.Prompt, `"layout":[`) || len(task.Task.Pages) != 1 {
		t.Fatal("layout missing in extraction", err)
	}
	if err = os.WriteFile("sources/form/original.pdf", []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = analysis.SourcePage(t.Context(), root, "form", 1); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatal("expected source checksum error", err)
	}
}

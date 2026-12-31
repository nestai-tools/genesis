package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/workspace"
)

func ocrTestServer(t *testing.T, failAt int32) (string, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			File                 string
			FileType             int
			Visualize            bool
			ReturnMarkdownImages bool
		}
		if r.URL.Path != "/layout-parsing" || r.Method != "POST" || json.NewDecoder(r.Body).Decode(&in) != nil || in.File == "" || in.FileType != 1 || in.Visualize || in.ReturnMarkdownImages {
			t.Error("wrong OCR request")
		}
		n := calls.Add(1)
		if n == failAt {
			http.Error(w, "untrusted response", 503)
			return
		}
		fmt.Fprintf(w, `{"errorCode":0,"result":{"layoutParsingResults":[{"markdown":{"text":"Kwota %d zł"}}]}}`, n)
	}))
	t.Cleanup(server.Close)
	path := filepath.Join(t.TempDir(), "ocr.json")
	config := fmt.Sprintf(`{"schemaVersion":1,"useForDocumentAnalysis":true,"pages":"scans","engine":"local","localUrl":%q,"localModel":"fixture"}`, server.URL)
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	return path, &calls
}
func TestOCRResumesAndPublishesPagesAtomically(t *testing.T) {
	requirePoppler(t)
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm required")
	}
	mediaWorkspace(t)
	config, calls := ocrTestServer(t, 2)
	imagePDF(t, "../scan.pdf", sampleJPEG(t), false)
	runJSON[genesis.AddResult](t, "add", "../scan.pdf", "--id", "scan", "--json")
	plan := runJSON[analysis.WorkPlan](t, "process", "--until", "structure", "--dry-run", "--ocr-config", config, "--json")
	if plan.OCR == nil || plan.OCR.Pages != 2 || calls.Load() != 0 || len(plan.Steps) != 1 || plan.Steps[0].Action != "analyze.structure" {
		t.Fatal(plan.OCR, plan.Steps)
	}
	if off := runJSON[analysis.WorkPlan](t, "plan", "--until", "structure", "--ocr-config", "off", "--json"); off.OCR != nil || len(off.Steps) != 0 {
		t.Fatal(off)
	}
	args := []string{"add", "../scan.pdf", "--id", "scan", "--ocr-config", config, "--json"}
	mediaFailure(t, "page 2", args...)
	if data, err := os.ReadFile("sources/scan/content.md"); err != nil || strings.Contains(string(data), "Kwota") {
		t.Fatal(err, string(data))
	}
	for range 2 {
		if result := runJSON[genesis.AddResult](t, args...); result.Revision != 1 {
			t.Fatal(result)
		}
	}
	dir, err := os.OpenRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	rev, fragments, _, err := workspace.LatestSource(dir, "scan")
	if err != nil || rev.SHA256 != plan.Documents[0].SHA || len(fragments) != 2 || calls.Load() != 3 {
		t.Fatal(rev, fragments, calls.Load(), err)
	}
	for i, f := range fragments {
		if f.Page != i+1 || f.Text != []string{"Kwota 1 zł", "Kwota 3 zł"}[i] || f.EndByte != len(f.Text) {
			t.Fatal(f)
		}
	}
	if len(mediaGit(t, "status", "--short")) != 0 {
		t.Error("OCR left untracked files")
	}
}

func TestOCRMixedDocumentRefreshesStructureOnlyWhenNeeded(t *testing.T) {
	requirePoppler(t)
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm required")
	}
	mediaWorkspace(t)
	path, calls := ocrTestServer(t, 0)
	imagePDF(t, "../mix.pdf", sampleJPEG(t), true)
	runJSON[genesis.AddResult](t, "add", "../mix.pdf", "--id", "mix", "--json")
	var modelCalls int
	model := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		modelCalls++
		answer := fmt.Sprintf(`{"document_type":"regulamin","sections":[{"first":1,"last":%d,"title":"Wniosek","kind":"opis","summary":"Koszty","topics":[],"continues":false}]}`, modelCalls)
		return []byte(answer), nil
	}
	opt := analysis.ProcessOptions{Until: "structure"}
	if _, err := analysis.Process(t.Context(), ".", opt, model); err != nil {
		t.Fatal(err)
	}
	ctx, err := analysis.WithOCR(t.Context(), path, "")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := analysis.Plan(ctx, ".", analysis.PlanOptions{Until: "structure"})
	if err != nil || plan.OCR == nil || plan.OCR.Pages != 1 || plan.OCR.Documents["mix"][0] != 1 || calls.Load() != 0 {
		t.Fatal(err, plan.OCR)
	}
	for range 2 {
		result, err := analysis.Process(ctx, ".", opt, model)
		if err != nil || result.Status != "complete" || calls.Load() != 1 || modelCalls != 2 {
			t.Fatal(result.Status, calls.Load(), modelCalls, err)
		}
	}
	data, err := os.ReadFile("documents/mix/content.md")
	if err != nil || strings.Count(string(data), "Kwota 1 zł") != 1 || strings.Count(string(data), "Table 7. Revenue") != 1 {
		t.Fatal(err, string(data))
	}
}

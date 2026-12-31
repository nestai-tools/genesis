package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func TestAttachmentLightImport(t *testing.T) {
	requirePoppler(t)
	t.Chdir(t.TempDir())
	t.Setenv("GENESIS_DOCLING_PYTHON", "off")
	config, calls := ocrTestServer(t, 0)
	imagePDF(t, "scan.pdf", sampleJPEG(t), true)
	read := func() analysis.Attachment {
		return runJSON[analysis.Attachment](t, "add", "scan.pdf", "--attachment", "--ocr-config", config, "--json")
	}
	got := read()
	if len(got.Pages) != 2 || calls.Load() != 1 || got.Pages[1].Method != "Tekst" || !strings.Contains(got.Pages[0].Text, "Kwota 1") {
		t.Fatalf("unexpected pages %+v, calls %d", got.Pages, calls.Load())
	}
	b, _ := os.ReadFile(config)
	if err := os.WriteFile(config, []byte(strings.Replace(string(b), "{", `{"useForAttachmentAnalysis":false,`, 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if got = read(); calls.Load() != 1 || got.Pages[0].Text != "" || got.Pages[1].Text == "" {
		t.Fatal("disabled OCR", got)
	}
	if err := os.WriteFile(config, []byte(`{"schemaVersion":1,"useForDocumentAnalysis":true,"pages":"scans","engine":"external","externalUrl":"https://ocr.invalid/v1/ocr","externalModel":"test"}`), 0600); err != nil {
		t.Fatal(err)
	}
	got = read()
	if got.Approval == nil || got.Approval.Pages != 1 || got.Approval.Documents["attachment"][0] != 1 || got.Approval.Approval != read().Approval.Approval {
		t.Fatal("missing external OCR consent for exact pages")
	}
	entries, _ := os.ReadDir(".")
	if len(entries) != 1 || entries[0].Name() != "scan.pdf" {
		t.Fatal("workspace or cache persisted next to original", entries)
	}
}

func TestAttachmentDoclingOnly(t *testing.T) {
	python := os.Getenv("GENESIS_TEST_DOCLING_PYTHON")
	if python == "" {
		t.Skip("requires Docling")
	}
	t.Setenv("GENESIS_DOCLING_PYTHON", python)
	t.Chdir(t.TempDir())
	body := "# Koszty\n\n**Samodzielny tekst**\n\nKwota 1234 PLN."
	if err := os.WriteFile("input.md", []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	got := runJSON[analysis.Attachment](t, "add", "input.md", "--attachment", "--ocr-config", "off", "--json")
	if got.Chunks < 1 || got.Warning != "" || len(got.Pages) != 1 || strings.TrimSpace(got.Pages[0].Text) != body {
		t.Fatalf("invalid light import %+v", got)
	}
}

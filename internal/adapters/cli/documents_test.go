package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

func TestImportPDFRevisionsAndTags(t *testing.T) {
	requirePoppler(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := t.TempDir()
	t.Chdir(root)
	runInitOK(t)
	writePDF(t, "first.pdf", "First edition")
	writePDF(t, "second.pdf", "Second edition")
	const id = "a41e544f-df20-4fff-aed2-88d61958176e"

	first := runJSON[workspace.AddResult](t, "add", "first.pdf", "--id", id, "--tag", " Product-X , guides", "--tag", "product-x", "--json")
	if first.ID != id || first.Revision != 1 || first.Status != "imported" || !slices.Equal(first.Tags, []string{"guides", "product-x"}) {
		t.Fatalf("first import: %+v", first)
	}
	second := runJSON[workspace.AddResult](t, "add", "--id", id, "second.pdf", "--json")
	if second.Revision != 2 || second.Status != "imported" || !slices.Equal(second.Tags, first.Tags) {
		t.Fatalf("revised import: %+v", second)
	}
	repeated := runJSON[workspace.AddResult](t, "add", "first.pdf", "--id", id, "--tag", `service,"maintenance, repairs"`, "--json")
	if repeated.Revision != 1 || repeated.Status != "existing" || !slices.Equal(repeated.Tags, []string{"guides", "maintenance, repairs", "product-x", "service"}) {
		t.Fatalf("repeated import: %+v", repeated)
	}
	other := runJSON[workspace.AddResult](t, "add", "first.pdf", "--id", "other", "--tag", "product-x", "--json")
	if other.Revision != 1 || other.Status != "imported" {
		t.Fatalf("independent import: %+v", other)
	}

	if err := os.WriteFile("invalid.pdf", []byte("not a PDF"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if code := Run([]string{"add", "invalid.pdf", "--id", id, "--tag", "broken", "--json"}, io.Discard, &stderr); code != 1 {
		t.Fatalf("invalid PDF exited with %d: %s", code, stderr.String())
	}
	t.Chdir(filepath.Join(root, "knowledge"))
	list := runJSON[[]workspace.DocumentSummary](t, "list", "--tag", "PRODUCT-X, service", "--tag", `"maintenance, repairs"`, "--json")
	if len(list) != 1 || list[0].ID != id || list[0].LatestRevision != 2 || !slices.Equal(list[0].Tags, repeated.Tags) {
		t.Fatalf("filtered documents: %+v", list)
	}
	if list := runJSON[[]workspace.DocumentSummary](t, "list", "--tag", "product-x", "--json"); len(list) != 2 {
		t.Fatalf("shared tag: %+v", list)
	}

	var document workspace.Document
	readRecord(t, filepath.Join(root, "sources", id, "metadata.gfb"), &document)
	if document.Revision.Number != 2 || len(document.Revisions) != 0 {
		t.Fatalf("current revision: %+v", document)
	}
	for index, name := range []string{"first.pdf", "second.pdf"} {
		show := func(part string) []byte {
			data, err := workspace.Show(root, id, index+1, "", part)
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
		var historical workspace.Document
		if err := wire.Unmarshal(show("metadata"), &historical); err != nil {
			t.Fatal(err)
		}
		revision := historical.Revision
		original := readFile(t, filepath.Join(root, name))
		if !bytes.Equal(original, show("original")) || revision.SHA256 != fmt.Sprintf("%x", sha256.Sum256(original)) {
			t.Fatalf("stored original for revision %d: %+v", index+1, revision)
		}
		var extraction struct {
			ConverterVersion string                     `json:"converter_version"`
			PageCount        int                        `json:"page_count"`
			PagesWithoutText []int                      `json:"pages_without_text"`
			Fragments        []workspace.SourceFragment `json:"fragments"`
		}
		if err := wire.Unmarshal(show("extraction"), &extraction); err != nil {
			t.Fatal(err)
		}
		if extraction.ConverterVersion == "" || extraction.PageCount != 2 || !slices.Equal(extraction.PagesWithoutText, []int{2}) {
			t.Fatalf("extraction metadata for revision %d: %+v", index+1, extraction)
		}
		text := []string{"First edition", "Second edition"}[index]
		expected := []workspace.SourceFragment{{Page: 1, EndByte: len(text), Text: text}}
		if !slices.Equal(extraction.Fragments, expected) {
			t.Fatalf("fragments for revision %d: %+v", index+1, extraction.Fragments)
		}
	}
}

func TestConcurrentImportsKeepBothRevisionsAndTags(t *testing.T) {
	requirePoppler(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t)
	writePDF(t, "first.pdf", "First edition")
	writePDF(t, "second.pdf", "Second edition")

	start := make(chan struct{})
	var callers sync.WaitGroup
	for _, name := range []string{"first", "second"} {
		callers.Go(func() {
			<-start
			var stderr bytes.Buffer
			args := []string{"add", name + ".pdf", "--id", "manual", "--tag", name}
			if code := Run(args, io.Discard, &stderr); code != 0 {
				t.Errorf("add %s exited with %d: %s", name, code, stderr.String())
			}
		})
	}
	close(start)
	callers.Wait()

	list := runJSON[[]workspace.DocumentSummary](t, "list", "--json")
	if len(list) != 1 || list[0].LatestRevision != 2 || !slices.Equal(list[0].Tags, []string{"first", "second"}) {
		t.Fatalf("concurrent imports: %+v", list)
	}
}

func requirePoppler(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is required for PDF import")
	}
	if _, err := exec.LookPath("pdfimages"); err != nil {
		t.Skip("pdfimages is required for PDF import")
	}
}

func writePDF(t *testing.T, path, text string) {
	t.Helper()
	stream := fmt.Sprintf("BT /F1 14 Tf 50 700 Td (%s) Tj ET\n", text)
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 /MediaBox [0 0 612 792] >>",
		"<< /Type /Page /Parent 2 0 R /Resources << /Font << /F1 6 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Page /Parent 2 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	writePDFObjects(t, path, objects)
}

func writePDFObjects(t *testing.T, path string, objects []string) {
	t.Helper()
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	offsets := make([]int, 0, len(objects))
	for index, object := range objects {
		offsets = append(offsets, pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", index+1, object)
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	if err := os.WriteFile(path, pdf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runJSON[T any](t *testing.T, args ...string) T {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(args, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("%v returned %d: %s", args, code, stderr.String())
	}
	var result T
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("%v returned invalid JSON: %v\n%s", args, err, stdout.String())
	}
	return result
}

func readRecord(t *testing.T, path string, result any) {
	t.Helper()
	if err := wire.Unmarshal(readFile(t, path), result); err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
}

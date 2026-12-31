package cli

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/nestai-tools/genesis/internal/workspace"
)

func TestImportOfficeAndTextFormats(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t)

	tests := []struct {
		format string
		input  string
		parts  map[string]string
		want   []string
	}{
		{
			format: "docx",
			parts: map[string]string{"word/styles.xml": `<w:styles xmlns:w="urn:word">
                <w:style w:type="paragraph" w:styleId="Nagwek3"><w:name w:val="heading 3"/></w:style>
                <w:style w:type="paragraph" w:styleId="Rozdzial"><w:pPr><w:outlineLvl w:val="1"/></w:pPr></w:style>
                </w:styles>`, "word/document.xml": `<w:document xmlns:w="urn:word"><w:body>
				<w:p><w:pPr><w:pStyle w:val="Heading2"/></w:pPr><w:r><w:t>Instrukcja</w:t></w:r></w:p>
				<w:p><w:pPr><w:pStyle w:val="Nagwek3"/></w:pPr><w:r><w:t>Warunki</w:t></w:r></w:p>
                <w:p><w:pPr><w:pStyle w:val="Rozdzial"/></w:pPr><w:r><w:t>Wymogi</w:t></w:r></w:p>
                <w:p><w:r><w:t>Włącz </w:t></w:r><w:r><w:t>drukarkę.</w:t></w:r></w:p>
				<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Kod</w:t></w:r></w:p></w:tc>
				<w:tc><w:p><w:r><w:t>E123</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
				</w:body></w:document>`},
			want: []string{"## Instrukcja", "### Warunki", "## Wymogi", "Włącz drukarkę.", "- Kod | E123"},
		},
		{
			format: "odt",
			parts: map[string]string{"content.xml": `<office:document-content xmlns:office="urn:office" xmlns:text="urn:text">
				<office:body><office:text><text:h text:outline-level="1">Opis</text:h>
				<text:p>Przed <text:span>konwersją</text:span> i po.</text:p></office:text></office:body></office:document-content>`},
			want: []string{"# Opis", "Przed konwersją i po."},
		},
		{
			format: "xlsx",
			parts: map[string]string{
				"xl/workbook.xml":            `<workbook xmlns:r="urn:rels"><sheets><sheet name="Koszty" r:id="rId3"/></sheets></workbook>`,
				"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId3" Type="urn:x/worksheet" Target="worksheets/sheet2.xml"/></Relationships>`,
				"xl/sharedStrings.xml":       `<sst><si><r><t>Koszt </t></r><r><t>netto</t></r></si></sst>`,
				"xl/worksheets/sheet2.xml": `<worksheet><sheetData><row r="2"><c r="A2" t="s"><v>0</v></c>
					<c r="B2"><f>SUM(1,2)</f><v>3</v></c><c r="C2" t="inlineStr"><is><t>PLN</t></is></c>
					</row></sheetData></worksheet>`,
			},
			want: []string{"## Koszty", "A2: Koszt netto", "B2: 3 (formula =SUM(1,2))", "C2: PLN"},
		},
		{
			format: "ods",
			parts: map[string]string{"content.xml": `<office:document-content xmlns:office="urn:office" xmlns:table="urn:table" xmlns:text="urn:text">
				<office:body><office:spreadsheet><table:table table:name="Budżet"><table:table-row table:number-rows-repeated="2"/>
				<table:table-row><table:table-cell table:number-columns-repeated="2"/><table:table-cell office:value="42"
				table:formula="of:=SUM(40;2)"/></table:table-row></table:table></office:spreadsheet></office:body></office:document-content>`},
			want: []string{"## Budżet", "C3: 42 (formula of:=SUM(40;2))"},
		},
		{format: "txt", input: "\uFEFFWłącz drukarkę.\r\nZaczekaj.\r\n", want: []string{"Włącz drukarkę.\nZaczekaj."}},
		{format: "md", input: "# Instrukcja\n\n- Włącz urządzenie.\n", want: []string{"# Instrukcja\n\n- Włącz urządzenie."}},
		{format: "csv", input: "Kod,Opis\n1,Włącz urządzenie.\n", want: []string{"    Kod,Opis\n    1,Włącz urządzenie."}},
		{format: "html", input: "<h1>Instrukcja</h1><p>Włącz <strong>drukarkę</strong>.</p><script>hidden</script><table><tr><td>Kod<td>E123</table>", want: []string{"# Instrukcja", "Włącz drukarkę.", "- Kod | E123"}},
	}
	for _, test := range tests {
		t.Run(test.format, func(t *testing.T) {
			path := "document." + strings.ToUpper(test.format)
			if test.parts != nil {
				writeArchiveFixture(t, path, test.parts)
			} else if err := os.WriteFile(path, []byte(test.input), 0o600); err != nil {
				t.Fatal(err)
			}
			result := runJSON[workspace.AddResult](t, "add", path, "--id", test.format, "--json")
			if result.Revision != 1 || result.Status != "imported" {
				t.Fatalf("import: %+v", result)
			}
			var document workspace.Document
			readRecord(t, filepath.Join("sources", test.format, "metadata.gfb"), &document)
			revision := document.Revision
			if revision.Format != test.format || filepath.Ext(revision.Original) != "."+test.format ||
				!bytes.Equal(readFile(t, path), readFile(t, revision.Original)) {
				t.Fatalf("stored source: %+v", revision)
			}
			markdown := string(readFile(t, revision.Markdown))
			for _, expected := range test.want {
				if !strings.Contains(markdown, expected) {
					t.Errorf("missing %q in %q", expected, markdown)
				}
			}
			if strings.Contains(markdown, "hidden") {
				t.Errorf("included script content: %q", markdown)
			}
			var extraction struct {
				Format    string                     `json:"format"`
				Fragments []workspace.SourceFragment `json:"fragments"`
			}
			readRecord(t, revision.Extraction, &extraction)
			if extraction.Format != test.format || len(extraction.Fragments) == 0 {
				t.Fatalf("extraction: %+v", extraction)
			}
			for _, fragment := range extraction.Fragments {
				if fragment.Page != 0 || markdown[fragment.StartByte:fragment.EndByte] != fragment.Text {
					t.Fatalf("invalid Markdown address: %+v", fragment)
				}
			}
		})
	}
	repeated := runJSON[workspace.AddResult](t, "add", "document.DOCX", "--id", "docx", "--tag", "office", "--json")
	if repeated.Revision != 1 || repeated.Status != "existing" {
		t.Fatalf("repeated import: %+v", repeated)
	}
}

func TestImportEPUBInSpineOrder(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t)
	const filename = "book.epub"
	secondChapter := `<html xmlns="http://www.w3.org/1999/xhtml">
		<head><title>Drugi rozdział</title></head><body><p>To jest koniec.</p></body></html>`
	secondChapterUTF16 := []byte{0xff, 0xfe}
	for _, unit := range utf16.Encode([]rune(secondChapter)) {
		secondChapterUTF16 = binary.LittleEndian.AppendUint16(secondChapterUTF16, unit)
	}
	writeArchiveFixture(t, filename, map[string]string{
		"mimetype":               "application/epub+zip",
		"META-INF/container.xml": `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container" version="1.0"><rootfiles><rootfile full-path="Book/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
		"META-INF/encryption.xml": `<encryption><EncryptedData><CipherData>
			<CipherReference URI="Book/Fonts/regular.otf"/></CipherData></EncryptedData></encryption>`,
		"Book/content.opf": `<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="book">
			<metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
				<dc:identifier id="book">urn:example:genesis</dc:identifier><dc:title>Próba</dc:title>
				<dc:language>pl</dc:language><meta property="dcterms:modified">2026-12-15T00:00:00Z</meta>
			</metadata>
			<manifest>
				<item id="second" href="Text/second.xhtml" media-type="application/xhtml+xml"/>
				<item id="first" href="Text/first%20chapter.xhtml" media-type="application/xhtml+xml"/>
				<item id="toc" href="toc.xhtml" media-type="application/xhtml+xml" properties="nav"/>
			</manifest>
			<spine><itemref idref="first"/><itemref idref="second"/></spine></package>`,
		"Book/Text/first chapter.xhtml": `<html xmlns="http://www.w3.org/1999/xhtml">
			<head><title>Książka</title></head><body><header><h1>Pierwszy rozdział</h1></header>
			<p>To jest początek.</p></body></html>`,
		"Book/Text/second.xhtml": string(secondChapterUTF16),
		"Book/toc.xhtml": `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops">
			<head><title>Spis treści</title></head><body><nav epub:type="toc"><ol>
			<li><a href="Text/first%20chapter.xhtml">Pierwszy rozdział</a></li>
			<li><a href="Text/second.xhtml">Drugi rozdział</a></li>
			</ol></nav></body></html>`,
	})
	first := runJSON[workspace.AddResult](t, "add", filename, "--id", "book", "--tag", "ebook", "--json")
	again := runJSON[workspace.AddResult](t, "add", filename, "--id", "book", "--json")
	if first.Revision != 1 || first.Status != "imported" || again.Revision != 1 || again.Status != "existing" {
		t.Fatalf("EPUB import: %+v, repeated: %+v", first, again)
	}
	var document workspace.Document
	readRecord(t, filepath.Join("sources", "book", "metadata.gfb"), &document)
	revision := document.Revision
	if revision.Format != "epub" || !bytes.Equal(readFile(t, filename), readFile(t, revision.Original)) {
		t.Fatalf("stored source: %+v", revision)
	}
	markdown := string(readFile(t, revision.Markdown))
	_, afterFirst, foundFirst := strings.Cut(markdown, "To jest początek.")
	if strings.Count(markdown, "Pierwszy rozdział") != 1 || !strings.Contains(markdown, "## Drugi rozdział") ||
		!foundFirst || !strings.Contains(afterFirst, "To jest koniec.") {
		t.Fatalf("EPUB Markdown: %q", markdown)
	}
	var extraction struct {
		Fragments []workspace.SourceFragment `json:"fragments"`
	}
	readRecord(t, revision.Extraction, &extraction)
	if len(extraction.Fragments) != 2 {
		t.Fatalf("EPUB extraction: %+v", extraction)
	}
	for index, name := range []string{"Book/Text/first chapter.xhtml", "Book/Text/second.xhtml"} {
		fragment := extraction.Fragments[index]
		if fragment.Source != name || markdown[fragment.StartByte:fragment.EndByte] != fragment.Text {
			t.Errorf("EPUB fragment: %+v", fragment)
		}
	}
}

func writeArchiveFixture(t *testing.T, path string, parts map[string]string) {
	t.Helper()
	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	if mime, ok := parts["mimetype"]; ok {
		part, err := archive.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(mime)); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range parts {
		if name == "mimetype" {
			continue
		}
		part, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

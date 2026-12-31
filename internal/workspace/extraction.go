package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type SourceFragment struct {
	Page      int    `json:"page,omitempty"`
	Section   string `json:"section,omitempty"`
	Source    string `json:"source,omitempty"`
	StartByte int    `json:"start_byte"`
	EndByte   int    `json:"end_byte"`
	Text      string `json:"text"`
}

type documentExtraction struct {
	Version          int    `json:"version"`
	Format           string `json:"format"`
	Converter        string `json:"converter"`
	ConverterVersion string `json:"converter_version"`
	*PDFPages
	Fragments    []SourceFragment `json:"fragments"`
	PDFFragments []SourceFragment `json:"pdf_fragments,omitempty"`
	OCR          []OCRPage        `json:"ocr,omitempty"`
}

type textSection struct {
	name       string
	text       string
	source     string
	hasHeading bool
}

func prepareRevision(staging, input string, rev DocumentRevision, images int) error {
	format := rev.Format
	original := filepath.Join(staging, "original")
	namedOriginal := filepath.Join(staging, "original."+format)
	if err := os.Rename(original, namedOriginal); err != nil {
		return err
	}
	extraction, markdown, err := extractDocument(namedOriginal, rev)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(input), err)
	}
	if format != "pdf" && !imageFormat(format) && len(extraction.Fragments) == 0 && images == 0 {
		return fmt.Errorf("%s: no readable text found", filepath.Base(input))
	}
	if err := writeRecord(filepath.Join(staging, "extraction.gfb"), extraction); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(staging, "content.md"), []byte(markdown), 0o600)
}

func sourceFormat(input, original string) (string, error) {
	file, err := os.Open(original)
	if err != nil {
		return "", err
	}
	var header [1024]byte
	size, readErr := file.Read(header[:])
	file.Close()
	if size == 0 && readErr != nil && !errors.Is(readErr, io.EOF) {
		return "", readErr
	}
	if bytes.HasPrefix(header[:size], []byte("%PDF-")) {
		return "pdf", nil
	}
	extension := strings.ToLower(filepath.Ext(input))
	switch extension {
	case ".pdf", ".doc", ".docx", ".odt", ".xlsx", ".xlsm", ".ods", ".epub", ".txt", ".md", ".csv", ".html", ".json", ".xml", ".tex":
		return extension[1:], nil
	case ".jpeg", ".jpg":
		return "jpg", nil
	case ".png":
		return "png", nil
	case ".htm":
		return "html", nil
	}
	if bytes.Contains(header[:size], []byte("%PDF-")) {
		return "pdf", nil
	}
	return "", fmt.Errorf("unsupported document format for %q", filepath.Base(input))
}

func extractDocument(path string, rev DocumentRevision) (documentExtraction, string, error) {
	format := rev.Format
	if imageFormat(format) {
		return extractImage(path, format)
	}
	// Links must work both in sources/<id> and the documents/<id> snapshot.
	base := "../../" + filepath.ToSlash(filepath.Dir(rev.Original)) + "/"
	if format == "tex" {
		return extractTeX(path, base, documentExtraction{Format: format})
	}
	if format == "pdf" {
		pdf, md, err := extractPDF(path)
		if err != nil || rev.TeX == "" {
			return pdf, md, err
		}
		return extractTeX(filepath.Join(filepath.Dir(path), "source.tex"), base, pdf)
	}
	sections, converter, version, err := readDocumentSections(path, format)
	if err != nil {
		return documentExtraction{}, "", err
	}
	result := documentExtraction{Version: 1, Format: format, Converter: converter, ConverterVersion: version, Fragments: []SourceFragment{}}
	var markdown strings.Builder
	for _, section := range sections {
		text := strings.Trim(normalizeLineEndings(section.text), "\n")
		if strings.TrimSpace(text) == "" {
			continue
		}
		if markdown.Len() > 0 {
			markdown.WriteByte('\n')
		}
		if section.name != "" && !section.hasHeading {
			fmt.Fprintf(&markdown, "## %s\n\n", strings.Join(strings.Fields(section.name), " "))
		}
		start := markdown.Len()
		markdown.WriteString(text)
		result.Fragments = append(result.Fragments, SourceFragment{
			Section: section.name, Source: section.source, StartByte: start, EndByte: markdown.Len(), Text: text,
		})
		markdown.WriteByte('\n')
	}
	return result, markdown.String(), nil
}

func readDocumentSections(path, format string) ([]textSection, string, string, error) {
	switch format {
	case "doc":
		text, version, err := extractLegacyWord(path)
		return []textSection{{text: text}}, "wvWare", version, err
	case "docx", "odt", "xlsx", "xlsm", "ods":
		sections, err := readOfficeDocument(path, format)
		return sections, "genesis-office-xml", "1", err
	case "epub":
		sections, err := readEPUBSections(path)
		return sections, "genesis-epub", "1", err
	case "html":
		file, err := os.Open(path)
		if err != nil {
			return nil, "", "", err
		}
		defer file.Close()
		text, err := htmlMarkdown(file)
		return []textSection{{text: text}}, "genesis-html", "1", err
	default:
		text, err := readUTF8(path)
		if err == nil && (format == "csv" || format == "json" || format == "xml") {
			text = indentedMarkdown(text)
		}
		return []textSection{{text: text}}, "utf-8", "1", err
	}
}

func readUTF8(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", errors.New("text file is not valid UTF-8")
	}
	return normalizeLineEndings(strings.TrimPrefix(string(data), "\uFEFF")), nil
}

func normalizeLineEndings(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

func indentedMarkdown(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return "    " + strings.ReplaceAll(strings.TrimRight(text, "\n"), "\n", "\n    ")
}

// ExtractAttachment reads a caller-owned snapshot without publishing a revision,
// registering a workspace or touching the source and knowledge inventories.
func ExtractAttachment(name string) (DocumentRevision, []SourceFragment, int, string, error) {
	format, err := sourceFormat(name, name)
	rev := DocumentRevision{Format: format, Original: filepath.Base(name), Number: 1}
	if err != nil {
		return rev, nil, 0, "", err
	}
	x, md, err := extractDocument(name, rev)
	pages := 0
	if x.PDFPages != nil {
		pages = x.PageCount
	}
	return rev, x.Fragments, pages, md, err
}

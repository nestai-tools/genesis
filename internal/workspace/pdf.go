package workspace

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// PDFPages must be exported so JSON can allocate the embedded pointer on read.
type PDFPages struct {
	PageCount        int   `json:"page_count"`
	PagesWithoutText []int `json:"pages_without_text"`
}

func extractPDF(path string) (documentExtraction, string, error) {
	converter, err := exec.LookPath("pdftotext")
	if err != nil {
		return documentExtraction{}, "", errors.New("pdftotext not found in PATH (install Poppler to import PDFs)")
	}
	version, err := exec.Command(converter, "-v").CombinedOutput()
	if err != nil {
		return documentExtraction{}, "", fmt.Errorf("read pdftotext version: %w (%s)", err, strings.TrimSpace(string(version)))
	}
	data, err := exec.Command(converter, "-enc", "UTF-8", "-eol", "unix", path, "-").Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return documentExtraction{}, "", fmt.Errorf("extract PDF text: %w (%s)", err, strings.TrimSpace(string(exit.Stderr)))
		}
		return documentExtraction{}, "", fmt.Errorf("extract PDF text: %w", err)
	}
	// Poppler ends each page with a form feed, including the last and any blank pages.
	pages := strings.Split(strings.TrimSuffix(string(data), "\f"), "\f")
	versionLine, _, _ := strings.Cut(strings.TrimSpace(string(version)), "\n")
	result := documentExtraction{
		Version:          1,
		Format:           "pdf",
		Converter:        "pdftotext",
		ConverterVersion: strings.TrimPrefix(versionLine, "pdftotext version "),
		PDFPages:         &PDFPages{PageCount: len(pages), PagesWithoutText: []int{}},
		Fragments:        make([]SourceFragment, 0, len(pages)),
	}
	return pageExtraction(result, pages)
}

func pageExtraction(result documentExtraction, pages []string) (documentExtraction, string, error) {
	result.Fragments = make([]SourceFragment, 0, len(pages))
	result.PagesWithoutText = []int{}
	var markdown strings.Builder
	for index, page := range pages {
		if index > 0 {
			markdown.WriteByte('\n')
		}
		fmt.Fprintf(&markdown, "## Page %d\n\n", index+1)
		text := strings.TrimSpace(page)
		if text == "" {
			result.PagesWithoutText = append(result.PagesWithoutText, index+1)
			continue
		}
		result.Fragments = append(result.Fragments, SourceFragment{Page: index + 1, EndByte: len(text), Text: text})
		markdown.WriteString(text)
		markdown.WriteByte('\n')
	}
	return result, markdown.String(), nil
}

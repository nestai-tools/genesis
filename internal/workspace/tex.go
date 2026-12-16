package workspace

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// Both components contribute to the identity of the edition used by evidence.
func pairedDigest(pdf, tex string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte("genesis.pdf-tex/v1\n"+pdf+"\n"+tex)))
}
func (r DocumentRevision) originalDigest() string {
	if r.OriginalSHA != "" {
		return r.OriginalSHA
	}
	return r.SHA256
}

// A match locates prose near an equation. It cannot certify the location
// of the equation itself. Keep it separate from a real PDF page address.
type pageHints map[string]int

func phrases(text string, visit func(string)) {
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) })
	const window = 6
	for i := window; i <= len(words); i++ {
		visit(strings.Join(words[i-window:i], " "))
	}
}
func indexPages(pages []SourceFragment) pageHints {
	hints := pageHints{}
	for _, p := range pages {
		phrases(p.Text, func(s string) {
			if prev, ok := hints[s]; ok && prev != p.Page {
				hints[s] = 0
			} else {
				hints[s] = p.Page
			}
		})
	}
	return hints
}
func (h pageHints) locate(text string) int {
	if len(h) == 0 {
		return 0
	}
	page := 0
	phrases(text, func(s string) {
		if p := h[s]; p != 0 {
			if page != 0 && page != p {
				page = -1
			} else {
				page = p
			}
		}
	})
	return max(0, page)
}

var texFence = regexp.MustCompile("~{3,}")
var texBegin = regexp.MustCompile(`^\s*\\begin\s*\{document\}`)
var texEnd = regexp.MustCompile(`\\end\s*\{document\}`)

func beforeTeXComment(line string) string {
	escaped := false
	for i, r := range line {
		if r == '%' && !escaped {
			return line[:i]
		}
		escaped = r == '\\' && !escaped
	}
	return line
}

// TeX is inert UTF-8 data. Never compile, expand macros, resolve includes,
// read referenced files or interpret shell directives.
func extractTeX(filename, base string, out documentExtraction) (documentExtraction, string, error) {
	raw, err := readUTF8(filename)
	if err != nil {
		return out, "", err
	}
	if strings.ContainsRune(raw, 0) {
		return out, "", errors.New("invalid TeX source")
	}
	lines := strings.Split(raw, "\n")
	start, stop := 0, len(lines)
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "%") {
			continue
		}
		if marker := texBegin.FindString(line); marker != "" {
			start = i
			lines[i] = strings.TrimPrefix(line, marker)
		}
		if end := texEnd.FindStringIndex(beforeTeXComment(lines[i])); end != nil {
			lines[i] = lines[i][:end[0]]
			stop = i + 1
			break
		}
	}
	hints := indexPages(out.Fragments)
	out.PDFFragments = out.Fragments
	out.Fragments = []SourceFragment{}
	out.Converter = "genesis-tex"
	out.ConverterVersion = "1"
	src := filepath.Base(filename)
	var md strings.Builder
	fmt.Fprintf(&md, "# TeX\n\n[%s](%s%s)", src, base, src)
	if out.PDFPages != nil {
		fmt.Fprintf(&md, " · [PDF](%soriginal.pdf)", base)
	}
	md.WriteString("\n")
	matched := 0
	for i := start; i < stop; {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "%") {
			i++
			continue
		}
		first := i
		for i < stop && strings.TrimSpace(lines[i]) != "" {
			i++
		}
		text := strings.Join(lines[first:i], "\n")
		heading := fmt.Sprintf("TeX L%d–%d", first+1, i)
		page := hints.locate(text)
		fmt.Fprintf(&md, "\n## [%s](%s%s#L%d)", heading, base, src, first+1)
		if page > 0 {
			matched++
			heading += fmt.Sprintf(" · PDF ≈ %d", page)
			fmt.Fprintf(&md, " · [PDF ≈ %d](%soriginal.pdf#page=%d)", page, base, page)
		}
		width := 3
		for _, s := range texFence.FindAllString(text, -1) {
			width = max(width, len(s)+1)
		}
		fence := strings.Repeat("~", width)
		fmt.Fprintf(&md, "\n\n%stex\n", fence)
		begin := md.Len()
		md.WriteString(text)
		out.Fragments = append(out.Fragments, SourceFragment{Source: src, Section: heading, StartByte: begin, EndByte: md.Len(), Text: text})
		fmt.Fprintf(&md, "\n%s\n", fence)
	}
	if len(out.Fragments) == 0 {
		return out, "", errors.New("no TeX body text")
	}
	if len(hints) > 0 && matched == 0 && len(out.Fragments) > 1 && out.PageCount > 1 {
		return out, "", errors.New("could not match source paragraphs to PDF pages, check the selected TeX file or import it separately")
	}
	return out, md.String(), nil
}

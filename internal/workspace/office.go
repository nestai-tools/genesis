package workspace

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

func readOfficeDocument(filename, format string) ([]textSection, error) {
	archive, err := zip.OpenReader(filename)
	if err != nil {
		return nil, fmt.Errorf("open %s package: %w", format, err)
	}
	defer archive.Close()
	source := documentArchive{reader: archive, budget: archiveReadLimit}
	switch format {
	case "docx":
		return source.wordSections("word/document.xml", true)
	case "odt":
		return source.wordSections("content.xml", false)
	case "ods":
		return source.odsSections()
	default:
		return source.xlsxSections()
	}
}

type officeNode struct {
	name     string
	attrs    []xml.Attr
	text     string
	children []*officeNode
}

func (node *officeNode) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	node.name, node.attrs = start.Name.Local, start.Attr
	stack := []*officeNode{node}
	for len(stack) > 0 {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		parent := stack[len(stack)-1]
		switch item := token.(type) {
		case xml.StartElement:
			if len(stack) >= 256 {
				return errors.New("Office XML is nested too deeply")
			}
			child := &officeNode{name: item.Name.Local, attrs: item.Attr}
			parent.children = append(parent.children, child)
			stack = append(stack, child)
		case xml.CharData:
			parent.children = append(parent.children, &officeNode{text: string(item)})
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
	}
	return nil
}

func (node *officeNode) attr(name string) string {
	for _, attribute := range node.attrs {
		if attribute.Name.Local == name {
			return attribute.Value
		}
	}
	return ""
}

func (node *officeNode) walk(visit func(*officeNode) bool) {
	if visit(node) {
		for _, child := range node.children {
			child.walk(visit)
		}
	}
}

func (source *documentArchive) wordSections(part string, word bool) ([]textSection, error) {
	var root officeNode
	if err := source.readXML(part, &root); err != nil {
		return nil, err
	}
	var levels map[string]int
	if word {
		var err error
		levels, err = source.wordHeadingLevels()
		if err != nil {
			return nil, err
		}
	}
	var blocks []string
	root.walk(func(node *officeNode) bool {
		switch node.name {
		case "p", "h":
			text := strings.TrimSpace(paragraphText(node, word))
			if text != "" {
				blocks = append(blocks, headingPrefix(node, word, levels)+text)
			}
			return false
		case "tbl", "table":
			var rows []string
			node.walk(func(row *officeNode) bool {
				if row.name != "tr" && row.name != "table-row" {
					return true
				}
				var cells []string
				for _, cell := range row.children {
					if cell.name == "tc" || cell.name == "table-cell" || cell.name == "covered-table-cell" {
						cells = append(cells, cellParagraphs(cell, word))
					}
				}
				if strings.TrimSpace(strings.Join(cells, "")) != "" {
					rows = append(rows, "- "+strings.Join(cells, " | "))
				}
				return false
			})
			if len(rows) > 0 {
				blocks = append(blocks, strings.Join(rows, "\n"))
			}
			return false
		}
		return true
	})
	return []textSection{{text: strings.Join(blocks, "\n\n")}}, nil
}

func paragraphText(node *officeNode, word bool) string {
	var text strings.Builder
	if word {
		node.walk(func(part *officeNode) bool {
			switch part.name {
			case "t":
				for _, child := range part.children {
					text.WriteString(child.text)
				}
			case "tab":
				text.WriteByte('\t')
			case "br", "cr":
				text.WriteByte('\n')
			}
			return part.name != "del"
		})
		return text.String()
	}
	node.walk(func(part *officeNode) bool {
		switch part.name {
		case "":
			text.WriteString(part.text)
		case "s":
			text.WriteString(strings.Repeat(" ", int(min(officeRepeat(part, "c"), 1024))))
		case "tab":
			text.WriteByte('\t')
		case "line-break":
			text.WriteByte('\n')
		}
		return true
	})
	return text.String()
}

// Word localizes style IDs (e.g. Nagwek2). Resolve the semantic name and
// outline level from the styles part before falling back to an English ID.
func (source *documentArchive) wordHeadingLevels() (map[string]int, error) {
	var root officeNode
	if err := source.readXML("word/styles.xml", &root); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	levels := make(map[string]int)
	for _, style := range root.children {
		if style.name != "style" || style.attr("type") != "paragraph" {
			continue
		}
		id := strings.ToLower(style.attr("styleId"))
		for _, p := range style.children {
			if p.name == "name" {
				name := strings.ToLower(p.attr("val"))
				if level, ok := strings.CutPrefix(name, "heading "); ok {
					if n, err := strconv.Atoi(level); err == nil && n > 0 && n <= 9 {
						levels[id] = n
					}
				}
			}
			if p.name == "pPr" {
				for _, v := range p.children {
					if v.name == "outlineLvl" {
						if n, err := strconv.Atoi(v.attr("val")); err == nil && n >= 0 && n < 9 {
							levels[id] = n + 1
						}
					}
				}
			}
		}
	}
	return levels, nil
}

func headingPrefix(node *officeNode, word bool, levels map[string]int) string {
	level := 0
	if word {
		for _, properties := range node.children {
			if properties.name != "pPr" {
				continue
			}
			for _, property := range properties.children {
				if property.name != "pStyle" {
					continue
				}
				style := strings.ToLower(property.attr("val"))
				if n := levels[style]; n > 0 {
					level = n
				} else if style == "title" {
					level = 1
				} else if suffix, ok := strings.CutPrefix(style, "heading"); ok {
					level, _ = strconv.Atoi(suffix)
				}
			}
		}
	} else if node.name == "h" {
		level = int(min(officeRepeat(node, "outline-level"), 6))
	}
	if level <= 0 {
		return ""
	}
	return strings.Repeat("#", min(level, 6)) + " "
}

func cellParagraphs(cell *officeNode, word bool) string {
	var paragraphs []string
	cell.walk(func(node *officeNode) bool {
		if node.name != "p" && node.name != "h" {
			return true
		}
		if text := strings.Join(strings.Fields(paragraphText(node, word)), " "); text != "" {
			paragraphs = append(paragraphs, text)
		}
		return false
	})
	return strings.Join(paragraphs, " / ")
}

func officeRepeat(node *officeNode, name string) int64 {
	count, err := strconv.ParseInt(node.attr(name), 10, 32)
	if err != nil || count < 1 {
		return 1
	}
	return count
}

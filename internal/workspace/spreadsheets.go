package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"
)

type xlsxText struct {
	Text string `xml:"t"`
	Runs []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

func (text xlsxText) plain() string {
	var value strings.Builder
	value.WriteString(text.Text)
	for _, run := range text.Runs {
		value.WriteString(run.Text)
	}
	return value.String()
}

func (source *documentArchive) xlsxSections() ([]textSection, error) {
	var workbook struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := source.readXML("xl/workbook.xml", &workbook); err != nil {
		return nil, err
	}
	var relationships struct {
		Links []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
			Type   string `xml:"Type,attr"`
			Mode   string `xml:"TargetMode,attr"`
		} `xml:"Relationship"`
	}
	if err := source.readXML("xl/_rels/workbook.xml.rels", &relationships); err != nil {
		return nil, err
	}
	targets := make(map[string]string)
	sharedStrings := "xl/sharedStrings.xml"
	for _, link := range relationships.Links {
		if link.Mode == "External" {
			continue
		}
		target, absolute := strings.CutPrefix(link.Target, "/")
		if absolute {
			target = path.Clean(target)
		} else {
			target = path.Join("xl", target)
		}
		switch {
		case strings.HasSuffix(link.Type, "/worksheet"):
			targets[link.ID] = target
		case strings.HasSuffix(link.Type, "/sharedStrings"):
			sharedStrings = target
		}
	}
	var shared struct {
		Items []xlsxText `xml:"si"`
	}
	if err := source.readXML(sharedStrings, &shared); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var sections []textSection
	for _, sheet := range workbook.Sheets {
		target, ok := targets[sheet.ID]
		if !ok {
			continue
		}
		text, err := source.xlsxSheet(target, shared.Items)
		if err != nil {
			return nil, fmt.Errorf("read worksheet %q: %w", sheet.Name, err)
		}
		sections = append(sections, textSection{name: sheet.Name, text: text})
	}
	return sections, nil
}

func (source *documentArchive) xlsxSheet(part string, shared []xlsxText) (string, error) {
	var sheet struct {
		Rows []struct {
			Number int64 `xml:"r,attr"`
			Cells  []struct {
				Address string   `xml:"r,attr"`
				Kind    string   `xml:"t,attr"`
				Value   string   `xml:"v"`
				Inline  xlsxText `xml:"is"`
				Formula string   `xml:"f"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := source.readXML(part, &sheet); err != nil {
		return "", err
	}
	var markdown strings.Builder
	var rowNumber int64
	for _, row := range sheet.Rows {
		rowNumber++
		if row.Number > 0 {
			rowNumber = row.Number
		}
		for index, cell := range row.Cells {
			address := cell.Address
			if address == "" {
				address = cellAddress(int64(index)+1, rowNumber)
			}
			value := cell.Value
			switch cell.Kind {
			case "s":
				number, err := strconv.Atoi(value)
				if err != nil || number < 0 || number >= len(shared) {
					return "", fmt.Errorf("invalid shared-string index at %s", address)
				}
				value = shared[number].plain()
			case "inlineStr":
				value = cell.Inline.plain()
			}
			if cell.Formula != "" {
				writeCell(&markdown, address, value, "="+cell.Formula)
			} else {
				writeCell(&markdown, address, value, "")
			}
		}
	}
	return markdown.String(), nil
}

func (source *documentArchive) odsSections() ([]textSection, error) {
	var root officeNode
	if err := source.readXML("content.xml", &root); err != nil {
		return nil, err
	}
	var sections []textSection
	root.walk(func(sheet *officeNode) bool {
		if sheet.name != "table" {
			return true
		}
		var markdown strings.Builder
		var rowNumber int64 = 1
		sheet.walk(func(row *officeNode) bool {
			if row.name != "table-row" {
				return true
			}
			rows := officeRepeat(row, "number-rows-repeated")
			var column int64 = 1
			for _, cell := range row.children {
				if cell.name != "table-cell" && cell.name != "covered-table-cell" {
					continue
				}
				columns := officeRepeat(cell, "number-columns-repeated")
				value := cellParagraphs(cell, false)
				if value == "" {
					for _, attr := range []string{"string-value", "value", "date-value", "time-value", "boolean-value"} {
						if value = cell.attr(attr); value != "" {
							break
						}
					}
				}
				address := cellAddress(column, rowNumber)
				if columns > 1 || rows > 1 {
					address += ":" + cellAddress(column+columns-1, rowNumber+rows-1)
				}
				writeCell(&markdown, address, value, cell.attr("formula"))
				column += columns
			}
			rowNumber += rows
			return false
		})
		sections = append(sections, textSection{name: sheet.attr("name"), text: markdown.String()})
		return false
	})
	return sections, nil
}

func cellAddress(column, row int64) string {
	var letters [16]byte
	start := len(letters)
	for column > 0 {
		column--
		start--
		letters[start] = byte('A' + column%26)
		column /= 26
	}
	return string(letters[start:]) + strconv.FormatInt(row, 10)
}

func writeCell(markdown *strings.Builder, address, value, formula string) {
	value = strings.Join(strings.Fields(value), " ")
	formula = strings.Join(strings.Fields(formula), " ")
	if value == "" && formula == "" {
		return
	}
	fmt.Fprintf(markdown, "- %s:", address)
	if value != "" {
		fmt.Fprintf(markdown, " %s", value)
	}
	if formula != "" {
		fmt.Fprintf(markdown, " (formula %s)", formula)
	}
	markdown.WriteByte('\n')
}

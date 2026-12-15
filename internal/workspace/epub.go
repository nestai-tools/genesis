package workspace

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"strings"

	"golang.org/x/net/html"
)

type epubItem struct {
	ID        string `xml:"id,attr"`
	Href      string `xml:"href,attr"`
	MediaType string `xml:"media-type,attr"`
	Fallback  string `xml:"fallback,attr"`
}

func readEPUBSections(filename string) ([]textSection, error) {
	archive, err := zip.OpenReader(filename)
	if err != nil {
		return nil, fmt.Errorf("open EPUB package: %w", err)
	}
	defer archive.Close()
	source := documentArchive{reader: archive, budget: archiveReadLimit}
	parts, err := source.epubSpine()
	if err != nil {
		return nil, err
	}
	var sections []textSection
	for _, part := range parts {
		root, err := source.epubChapter(part)
		if err != nil {
			return nil, fmt.Errorf("read EPUB chapter %q: %w", part, err)
		}
		sections = append(sections, epubSection(part, root))
	}
	return sections, nil
}

func (source *documentArchive) epubSpine() ([]string, error) {
	var container struct {
		Rootfiles []struct {
			Location string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := source.readXML("META-INF/container.xml", &container); err != nil {
		return nil, fmt.Errorf("read EPUB container: %w", err)
	}
	if len(container.Rootfiles) == 0 {
		return nil, errors.New("EPUB container has no package document")
	}
	packagePath, err := epubPath(".", container.Rootfiles[0].Location)
	if err != nil {
		return nil, err
	}
	var book struct {
		Manifest []epubItem `xml:"manifest>item"`
		Spine    []struct {
			ID string `xml:"idref,attr"`
		} `xml:"spine>itemref"`
	}
	if err := source.readXML(packagePath, &book); err != nil {
		return nil, fmt.Errorf("read EPUB package document: %w", err)
	}
	manifest := make(map[string]epubItem, len(book.Manifest))
	for _, item := range book.Manifest {
		manifest[item.ID] = item
	}
	encrypted, err := source.epubEncryptedFiles()
	if err != nil {
		return nil, err
	}

	var parts []string
	for _, entry := range book.Spine {
		item, err := epubTextItem(manifest, entry.ID)
		if err != nil {
			return nil, err
		}
		if item.ID == "" {
			continue
		}
		part, err := epubPath(path.Dir(packagePath), item.Href)
		if err != nil {
			return nil, err
		}
		if encrypted[part] {
			return nil, fmt.Errorf("EPUB chapter %q is encrypted", part)
		}
		parts = append(parts, part)
	}
	return parts, nil
}

func epubPath(directory, href string) (string, error) {
	ref, err := url.Parse(href)
	if err != nil || ref.IsAbs() || ref.Host != "" || ref.Path == "" {
		return "", fmt.Errorf("invalid EPUB resource path %q", href)
	}
	location := path.Join(directory, ref.Path)
	if strings.HasPrefix(ref.Path, "/") {
		location = path.Clean(strings.TrimPrefix(ref.Path, "/"))
	}
	if location == "." || !fs.ValidPath(location) {
		return "", fmt.Errorf("invalid EPUB resource path %q", href)
	}
	return location, nil
}

func epubTextItem(manifest map[string]epubItem, id string) (epubItem, error) {
	for remaining := len(manifest); ; remaining-- {
		if remaining < 0 {
			return epubItem{}, errors.New("cycle in EPUB manifest fallbacks")
		}
		item, ok := manifest[id]
		if !ok {
			return epubItem{}, fmt.Errorf("EPUB manifest item %q is missing", id)
		}
		if item.MediaType == "application/xhtml+xml" || item.MediaType == "text/html" {
			return item, nil
		}
		if item.Fallback == "" {
			return epubItem{}, nil
		}
		id = item.Fallback
	}
}

func (source *documentArchive) epubEncryptedFiles() (map[string]bool, error) {
	var encryption struct {
		References []struct {
			URI string `xml:"URI,attr"`
		} `xml:"EncryptedData>CipherData>CipherReference"`
	}
	if err := source.readXML("META-INF/encryption.xml", &encryption); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	encrypted := make(map[string]bool, len(encryption.References))
	for _, reference := range encryption.References {
		part, err := epubPath(".", reference.URI)
		if err != nil {
			return nil, err
		}
		encrypted[part] = true
	}
	return encrypted, nil
}

func (source *documentArchive) epubChapter(part string) (*html.Node, error) {
	data, err := source.readPart(part)
	if err != nil {
		return nil, err
	}
	data, _, err = archiveUTF8(data)
	if err != nil {
		return nil, err
	}
	return html.Parse(bytes.NewReader(data))
}

func epubSection(part string, root *html.Node) textSection {
	markdown := renderHTMLMarkdown(root, true)
	first, _, _ := strings.Cut(strings.TrimSpace(markdown), "\n")
	marker, heading, _ := strings.Cut(first, " ")
	heading = strings.TrimSpace(heading)
	if heading != "" && len(marker) > 0 && len(marker) <= 6 && strings.Trim(marker, "#") == "" {
		return textSection{name: heading, text: markdown, source: part, hasHeading: true}
	}
	for node := range root.Descendants() {
		if node.Type == html.ElementNode && node.Data == "title" {
			if title := strings.TrimSpace(rawHTMLText(node)); title != "" {
				return textSection{name: title, text: markdown, source: part}
			}
		}
	}
	title := strings.TrimSuffix(path.Base(part), path.Ext(part))
	return textSection{name: title, text: markdown, source: part}
}

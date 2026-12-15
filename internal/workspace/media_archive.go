package workspace

import (
	"archive/zip"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// Keep raster package parts even when no chapter refers to them (e.g. covers).
func (m *mediaBuilder) packageImages(original string) error {
	z, err := zip.OpenReader(original)
	if err != nil {
		return err
	}
	defer z.Close()
	src := documentArchive{reader: z, budget: archiveReadLimit}
	var encrypted map[string]bool
	if m.Format == "epub" {
		encrypted, err = src.epubEncryptedFiles()
		if err != nil {
			return err
		}
	}
	images := map[string]string{}
	var names []string
	for _, part := range z.File {
		name := part.Name
		switch strings.ToLower(path.Ext(name)) {
		case ".jpg", ".jpeg", ".jpe", ".jfif", ".png", ".gif", ".webp", ".bmp", ".tif", ".tiff":
		default:
			continue
		}
		if !fs.ValidPath(name) || strings.Contains(name, "\\") || !part.Mode().IsRegular() || images[name] != "" || len(name) > 1024 {
			return fmt.Errorf("invalid or duplicate image path %q", name)
		}
		if encrypted[name] {
			return fmt.Errorf("encrypted EPUB image %q", name)
		}
		if len(names) >= maxOccurrences || part.UncompressedSize64 > uint64(m.budget) {
			return errors.New("document exceeds embedded image limits")
		}
		f, err := part.Open()
		if err != nil {
			return err
		}
		sha, err := m.store(f)
		if err := errors.Join(err, f.Close()); err != nil {
			return fmt.Errorf("image %q: %w", name, err)
		}
		images[name] = sha
		names = append(names, name)
	}
	if len(names) == 0 {
		return nil
	}
	referenced := map[string]bool{}
	if m.Format == "epub" {
		parts, err := src.epubSpine()
		if err != nil {
			return err
		}
		for _, part := range parts {
			if len(part) > 1024 {
				return errors.New("EPUB chapter path exceeds 1024 bytes")
			}
			root, err := src.epubChapter(part)
			if err != nil {
				return err
			}
			if err := m.epubReferences(part, root, images, referenced); err != nil {
				return err
			}
		}
	}
	slices.Sort(names)
	for _, name := range names {
		if !referenced[name] {
			if err := m.add(MediaOccurrence{SHA256: images[name], Source: name}); err != nil {
				return err
			}
		}
	}
	return nil
}

func shortLabel(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 400 {
		runes := []rune(s)
		return string(runes[:min(len(runes), 400)])
	}
	return s
}

// Record both neighboring headings. A plate can precede its own title.
func (m *mediaBuilder) epubReferences(part string, root *html.Node, images map[string]string, referenced map[string]bool) error {
	heading, start, pos := "", len(m.Occurrences), 0
	for n := range root.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			heading = shortLabel(rawHTMLText(n))
			for i := start; i < len(m.Occurrences); i++ {
				m.Occurrences[i].After = heading
			}
			start = len(m.Occurrences)
		case "img", "image":
			pos++
			var href, alt, title string
			for _, a := range n.Attr {
				switch a.Key {
				case "src", "href", "xlink:href":
					href = a.Val
				case "alt":
					alt = shortLabel(a.Val)
				case "title":
					title = shortLabel(a.Val)
				}
			}
			name, err := epubPath(path.Dir(part), href)
			if err != nil || images[name] == "" {
				continue
			}
			referenced[name] = true
			o := MediaOccurrence{SHA256: images[name], Source: name, Chapter: part, Position: pos, Alt: alt, Title: title, Before: heading}
			if err := m.add(o); err != nil {
				return err
			}
		}
	}
	return nil
}

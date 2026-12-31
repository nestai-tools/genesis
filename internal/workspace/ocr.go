package workspace

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"

	"github.com/nestai-tools/genesis/internal/ocr"
	"github.com/nestai-tools/genesis/internal/wire"
)

func imageFormat(format string) bool { return format == "png" || format == "jpg" }

func extractImage(name, format string) (documentExtraction, string, error) {
	f, err := os.Open(name)
	if err != nil {
		return documentExtraction{}, "", err
	}
	defer f.Close()
	cfg, kind, err := image.DecodeConfig(f)
	if err != nil || kind != "png" && kind != "jpeg" || (kind == "png") != (format == "png") || int64(cfg.Width)*int64(cfg.Height) > 32_000_000 {
		return documentExtraction{}, "", errors.New("invalid or oversized JPEG/PNG image")
	}
	return pageExtraction(documentExtraction{Version: 1, Format: format, Converter: "image", PDFPages: &PDFPages{PageCount: 1}}, []string{""})
}

// OCRPage records provenance, never credentials, server URLs or duplicated page text.
type OCRPage struct {
	Page   int    `json:"page"`
	Engine string `json:"engine"`
	Model  string `json:"model"`
	Key    string `json:"key"`
	Blank  bool   `json:"blank,omitempty"`
}

type OCRSource struct {
	ID            string
	Revision      DocumentRevision
	ExtractionSHA string
	Pages         []int
	extraction    documentExtraction
}

func ReadOCRSource(dir *os.Root, id string, c ocr.Config) (OCRSource, error) {
	var s OCRSource
	rev, _, hash, err := LatestSource(dir, id)
	if err != nil {
		return s, err
	}
	if rev.TeX != "" || rev.Format != "pdf" && !imageFormat(rev.Format) {
		return s, nil
	}
	s.ID, s.Revision, s.ExtractionSHA = id, rev, hash
	raw, err := wire.Read(dir, rev.Extraction)
	if err != nil {
		return s, err
	}
	x := &s.extraction
	if wire.Decode(raw, x) != nil || x.PDFPages == nil || x.PageCount < 1 || x.PageCount > 100000 || fmt.Sprintf("%x", sha256.Sum256(raw)) != hash {
		return s, fmt.Errorf("OCR: invalid page metadata for %s", id)
	}
	usable := make(map[int]bool)
	for _, f := range x.Fragments {
		if f.Page < 1 || f.Page > x.PageCount {
			return s, errors.New("OCR: invalid page number")
		}
		usable[f.Page] = ocr.Readable(f.Text)
	}
	for _, p := range x.OCR {
		usable[p.Page] = p.Blank || p.Key == c.CacheKey(rev.SHA256, p.Page)
	}
	for page := 1; page <= x.PageCount; page++ {
		if !usable[page] {
			s.Pages = append(s.Pages, page)
		}
	}
	return s, nil
}

func (s OCRSource) Image(dir *os.Root) ([]byte, string, error) {
	if !imageFormat(s.Revision.Format) {
		return nil, "", errors.New("OCR: expected an image")
	}
	file, err := dir.Open(s.Revision.Original)
	if err != nil {
		return nil, "", err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, (32<<20)+1))
	if err != nil || len(raw) > 32<<20 || fmt.Sprintf("%x", sha256.Sum256(raw)) != s.Revision.SHA256 {
		return nil, "", errors.New("OCR: invalid source image or size over 32 MiB")
	}
	if s.Revision.Format == "jpg" {
		return raw, "image/jpeg", nil
	}
	return raw, "image/png", nil
}

// PublishOCR atomically replaces the matching extraction and retires only its
// generated structure. No provider call takes place under the publication lock.
func (lock *RevisionLock) PublishOCR(dir *os.Root, s OCRSource, c ocr.Config, texts map[int]string, after SourceObserver) error {
	if lock.id != s.ID || lock.revision != s.Revision.Number || len(texts) != len(s.Pages) {
		return errors.New("OCR: incomplete or stale page set")
	}
	x := s.extraction
	rev := s.Revision
	pages := make([]string, x.PageCount)
	for _, f := range x.Fragments {
		pages[f.Page-1] = f.Text
	}
	records := map[int]OCRPage{}
	for _, p := range x.OCR {
		records[p.Page] = p
	}
	for _, page := range s.Pages {
		text, ok := texts[page]
		if !ok {
			return errors.New("OCR: missing page")
		}
		pages[page-1] = text
		records[page] = OCRPage{Page: page, Engine: c.Engine, Model: c.Model(), Key: c.CacheKey(rev.SHA256, page), Blank: text == ""}
	}
	x.OCR = nil
	for i := range pages {
		if p, ok := records[i+1]; ok {
			x.OCR = append(x.OCR, p)
		}
	}
	x, md, err := pageExtraction(x, pages)
	if err != nil {
		return err
	}
	if len(x.Fragments) == 0 {
		return fmt.Errorf("OCR: %s has only blank pages", s.ID)
	}
	r := lock.repo
	tmp, err := os.MkdirTemp(filepath.Join(r.root, ".genesis"), "ocr-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if rev.Markdown == "" {
		return errors.New("OCR: migrate this source with genesis init first")
	}
	raw, err := wire.Read(dir, rev.Extraction)
	if err != nil {
		return err
	}
	extraction := wire.PriorName(rev.Extraction, raw)
	newPath := filepath.Join(tmp, filepath.Base(extraction))
	if err = writeRecord(newPath, x); err != nil {
		return err
	}
	content := filepath.Join(tmp, "content.md")
	if err = os.WriteFile(content, []byte(md), 0600); err != nil {
		return err
	}
	changes, err := r.projectionChanges(s.ID, "", nil)
	if err != nil {
		return err
	}
	changes = append(changes, replacement{extraction, newPath}, replacement{rev.Markdown, content})
	base := fmt.Sprintf("projection-inputs/enhanced-document/%s/r%d/structure", s.ID, rev.Number)
	for _, ext := range []string{".gfb", ".json"} {
		name := base + ext
		if _, err := dir.Lstat(name); err == nil {
			changes = append(changes, replacement{name, ""})
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	paths := make([]string, 0, len(changes))
	for _, ch := range changes {
		paths = append(paths, ch.path)
	}
	if err = r.clean(paths...); err != nil {
		return err
	}
	if _, err = r.replace("source: OCR "+s.ID+"\n\nGenesis-Document: "+s.ID, changes); err != nil {
		return err
	}
	return after.notify(r.root, s.ID, changes)
}

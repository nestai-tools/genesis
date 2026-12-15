package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Use the same Poppler numbering for the preflight and export. Keep DCT
// streams as JPEG. Export other raster encodings as PNG without rendering pages.
func (m *mediaBuilder) pdfImages(original string) error {
	tool, err := exec.LookPath("pdfimages")
	if err != nil {
		return errors.New("pdfimages not found in PATH (install Poppler to import PDFs)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	list, err := exec.CommandContext(ctx, tool, "-list", original).Output()
	if err != nil {
		return fmt.Errorf("list PDF images: %w", err)
	}
	var rows []MediaOccurrence
	var pixels int64
	for _, line := range strings.Split(string(list), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] == "page" || strings.HasPrefix(fields[0], "---") {
			continue
		}
		var page, number, w, h int
		var kind string
		if _, err := fmt.Sscan(line, &page, &number, &kind, &w, &h); err != nil || page < 1 || number != len(rows) || w < 1 || h < 1 {
			return fmt.Errorf("unexpected pdfimages listing at image %d", len(rows))
		}
		if w > 100000 || h > 100000 || int64(w)*int64(h) > 100_000_000 || len(rows) >= maxOccurrences {
			return errors.New("PDF exceeds embedded image limits")
		}
		pixels += int64(w) * int64(h)
		if pixels > 4_000_000_000 {
			return errors.New("PDF exceeds total image pixel limit")
		}
		rows = append(rows, MediaOccurrence{Page: page, Kind: kind})
	}
	if len(rows) == 0 {
		return nil
	}
	tmp, err := os.MkdirTemp(m.dir, "pdf-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	cmd := exec.CommandContext(ctx, tool, "-j", "-png", original, filepath.Join(tmp, "image"))
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("export PDF images: %w", err)
	}
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return err
	}
	if len(entries) != len(rows) {
		return fmt.Errorf("pdfimages exported %d of %d images", len(entries), len(rows))
	}
	for _, entry := range entries {
		name := entry.Name()
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, "image-"), filepath.Ext(name)))
		if err != nil || n < 0 || n >= len(rows) || rows[n].SHA256 != "" || !entry.Type().IsRegular() {
			return fmt.Errorf("unexpected pdfimages output %q", name)
		}
		p := filepath.Join(tmp, name)
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		rows[n].SHA256, err = m.store(f)
		if err := errors.Join(err, f.Close()); err != nil {
			return fmt.Errorf("PDF image %d: %w", n, err)
		}
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	for _, row := range rows {
		if err := m.add(row); err != nil {
			return err
		}
	}
	return nil
}

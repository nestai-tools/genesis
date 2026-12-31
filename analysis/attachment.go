package analysis

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nestai-tools/genesis/internal/ocr"
	"github.com/nestai-tools/genesis/internal/workspace"
)

type AttachmentPage struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
	Method string `json:"method"`
}

type Attachment struct {
	SHA      string           `json:"sha256"`
	Pages    []AttachmentPage `json:"pages"`
	Chunks   int              `json:"chunks"`
	Approval *OCRPlan         `json:"approval,omitempty"`
	Warning  string           `json:"warning,omitempty"`
}

// ReadAttachment is deliberately independent of the current workspace.
// Only a snapshot, local extraction, optional OCR and Docling run here.
// Nothing in this function accepts a semantic model or publishes evidence.
func ReadAttachment(ctx context.Context, path, config, approval string) (Attachment, error) {
	var out Attachment
	c, err := ocr.Load(config)
	if err != nil {
		return out, err
	}
	f, err := os.Open(path)
	if err != nil {
		return out, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() < 1 || stat.Size() > 32<<20 {
		return out, errors.New("invalid or oversized attachment")
	}
	data, err := io.ReadAll(io.LimitReader(f, (32<<20)+1))
	if err != nil || int64(len(data)) != stat.Size() {
		return out, errors.New("attachment changed during import")
	}
	out.SHA = digest(data)
	dir, err := os.MkdirTemp("", "genesis-attachment-")
	if err != nil {
		return out, err
	}
	defer os.RemoveAll(dir)
	name := filepath.Join(dir, "input"+strings.ToLower(filepath.Ext(path)))
	if err := os.WriteFile(name, data, 0600); err != nil {
		return out, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return out, err
	}
	defer root.Close()
	rev, fragments, count, md, err := workspace.ExtractAttachment(name)
	if err != nil {
		return out, err
	}
	rev.SHA256 = out.SHA
	if count > 0 {
		if count > 10000 {
			return out, errors.New("too many attachment pages")
		}
		out.Pages = make([]AttachmentPage, count)
		for i := range out.Pages {
			out.Pages[i] = AttachmentPage{Number: i + 1, Method: "Tekst"}
		}
		for _, frag := range fragments {
			out.Pages[frag.Page-1].Text = frag.Text
		}
		if c.Enabled && (c.Attachments == nil || *c.Attachments) {
			if err = out.readScans(ctx, c, approval, rev.Format, data); err != nil {
				return out, err
			}
		}
		fragments = nil
		for _, p := range out.Pages {
			if strings.TrimSpace(p.Text) != "" {
				fragments = append(fragments, workspace.SourceFragment{Page: p.Number, Text: p.Text, EndByte: len(p.Text)})
			}
		}
	} else {
		out.Pages = []AttachmentPage{{Number: 1, Text: md, Method: "Tekst"}}
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	python := doclingPython()
	if len(fragments) == 0 || python == "" {
		return out, nil
	}
	raw, err := json.Marshal(fragments)
	if err != nil {
		return out, err
	}
	s := source{dir: root, id: "attachment", rev: rev, extractionSHA: digest(raw), fragments: fragments, blocks: blocksFor(fragments)}
	doc, plan, err := s.docling(ctx, python)
	if err != nil {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		out.Warning = "docling"
		return out, nil
	}
	out.Chunks = len(plan.Chunks)
	// Keep source text and tables intact. Add Markdown heading markers only
	// at anchored block boundaries. Offsets refer to the unchanged source.
	offsets := make([][]int, len(out.Pages))
	for _, b := range s.blocks {
		if doc.Headings[b.ID] == "" {
			continue
		}
		frag := fragments[b.Fragment-1]
		i := max(0, frag.Page-1)
		offset := frag.StartByte + b.Start
		text := out.Pages[i].Text
		if offset < len(text) && (offset == 0 || text[offset-1] == '\n') && !strings.HasPrefix(strings.TrimSpace(text[offset:]), "#") {
			offsets[i] = append(offsets[i], offset)
		}
	}
	for i, starts := range offsets {
		if len(starts) == 0 {
			continue
		}
		var buf strings.Builder
		text := out.Pages[i].Text
		last := 0
		for _, start := range starts {
			buf.WriteString(text[last:start])
			buf.WriteString("## ")
			last = start
		}
		buf.WriteString(text[last:])
		out.Pages[i].Text = buf.String()
	}
	return out, nil
}

func (a *Attachment) readScans(ctx context.Context, c ocr.Config, approval, format string, data []byte) error {
	var pages []int
	for _, p := range a.Pages {
		if !ocr.Readable(p.Text) {
			pages = append(pages, p.Number)
		}
	}
	if len(pages) == 0 {
		return nil
	}
	if c.Engine == "external" {
		plan := &OCRPlan{Engine: c.Engine, Model: c.Model(), Endpoint: c.URL(), Pages: len(pages), Documents: map[string][]int{"attachment": pages}}
		scope, _ := json.Marshal([]any{"attachment/v1", a.SHA, plan})
		plan.Approval = digest(scope)
		if approval != plan.Approval {
			a.Approval = plan
			return nil
		}
	}
	var reader *ocr.Reader
	for _, n := range pages {
		if err := ctx.Err(); err != nil {
			return err
		}
		image, mime := data, "image/png"
		var err error
		if format == "pdf" {
			image, err = renderPDFPage(ctx, bytes.NewReader(data), n)
		} else if format == "jpg" {
			mime = "image/jpeg"
		}
		if err != nil {
			return err
		}
		blank, err := blankImage(image)
		if err != nil {
			return err
		}
		if blank {
			a.Pages[n-1].Method = "Pusta strona"
			continue
		}
		if reader == nil {
			reader, err = ocr.New(ctx, c)
			if err != nil {
				return err
			}
		}
		text, err := reader.Read(ctx, image, mime)
		if err != nil {
			return err
		}
		a.Pages[n-1] = AttachmentPage{Number: n, Method: "OCR · " + c.Model(), Text: text}
	}
	return nil
}

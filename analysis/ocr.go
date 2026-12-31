package analysis

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"time"

	"github.com/nestai-tools/genesis/internal/ocr"
	"github.com/nestai-tools/genesis/internal/workspace"
)

type ocrOptions struct {
	config   ocr.Config
	approval string
}
type ocrContextKey struct{}

// WithOCR enables OCR only for the invoking client. Workspace content cannot
// select a service, enable uploads, or override the operator's settings.
func WithOCR(ctx context.Context, path, approval string) (context.Context, error) {
	c, err := ocr.Load(path)
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, ocrContextKey{}, ocrOptions{c, approval}), nil
}

type OCRPlan struct {
	Pages     int              `json:"pages"`
	Engine    string           `json:"engine"`
	Model     string           `json:"model"`
	Endpoint  string           `json:"endpoint,omitempty"`
	Approval  string           `json:"approval,omitempty"`
	Documents map[string][]int `json:"documents"`
}

func pendingOCR(ctx context.Context, dir *os.Root, inv *inventory, only string) (*OCRPlan, []workspace.OCRSource, error) {
	opt, _ := ctx.Value(ocrContextKey{}).(ocrOptions)
	c := opt.config
	if !c.Enabled {
		return nil, nil, nil
	}
	p := &OCRPlan{Documents: map[string][]int{}, Engine: c.Engine, Model: c.Model()}
	var sources []workspace.OCRSource
	hashes := map[string]string{}
	for _, d := range inv.Documents {
		if only != "" && d.ID != only {
			continue
		}
		s, err := workspace.ReadOCRSource(dir, d.ID, c)
		if err != nil {
			return nil, nil, err
		}
		if len(s.Pages) == 0 {
			continue
		}
		if d.KnowledgeRevision == d.Revision || len(d.Changes) > 0 {
			return nil, nil, fmt.Errorf("OCR: %s has current knowledge or proposals, keep this revision unchanged and import a new edition", d.ID)
		}
		sources = append(sources, s)
		p.Documents[d.ID] = s.Pages
		hashes[d.ID] = d.SHA
		p.Pages += len(s.Pages)
	}
	if p.Pages == 0 {
		return nil, nil, nil
	}
	if c.Engine == "external" {
		p.Endpoint = c.URL()
		scope, _ := json.Marshal([]any{inv.WorkspaceID, p, hashes})
		p.Approval = digest(scope)
	}
	return p, sources, nil
}

// OCRDocument is the explicit import-time option. A normal add stays offline.
func OCRDocument(ctx context.Context, root, id string, revision int) error {
	if o, _ := ctx.Value(ocrContextKey{}).(ocrOptions); !o.config.Enabled {
		return nil
	}
	tracker, err := beginProgress(ctx, root, "step")
	if err != nil {
		return err
	}
	phase := "failed"
	defer func() { tracker.close(phase) }()
	if err = runOCR(ctx, root, id, revision, tracker); err != nil {
		return err
	}
	phase = "complete"
	return nil
}

func runOCR(ctx context.Context, root, only string, revision int, t *progressTracker) error {
	opt, _ := ctx.Value(ocrContextKey{}).(ocrOptions)
	if !opt.config.Enabled {
		return nil
	}
	var plan *OCRPlan
	var sources []workspace.OCRSource
	err := inspect(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock, inv *inventory) error {
		if only != "" {
			if d := inv.current[only]; d == nil || d.Revision != revision {
				return errors.New("OCR: imported revision is no longer current")
			}
		}
		var err error
		plan, sources, err = pendingOCR(ctx, dir, inv, only)
		return err
	})
	if err != nil || plan == nil {
		return err
	}
	if plan.Approval != "" && plan.Approval != opt.approval {
		return fmt.Errorf("OCR: external upload requires approval for %d pages at %s, review --dry-run before using --approve-ocr %s", plan.Pages, plan.Endpoint, plan.Approval)
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	steps := make([]Step, len(sources))
	for i, s := range sources {
		steps[i] = Step{Action: "analyze.ocr", ID: s.ID}
	}
	t.model(Settings{Provider: plan.Engine, Model: plan.Model})
	t.stage(steps)
	for i, s := range sources {
		reportTask(t.task(ctx, i), func(p *TaskProgress) { p.OCRPages = s.Pages })
		reportTotal(t.task(ctx, i), len(s.Pages))
	}
	var reader *ocr.Reader
	for i, s := range sources {
		task := t.task(ctx, i)
		texts := map[int]string{}
		for j, page := range s.Pages {
			if err = checkpoint(task); err != nil {
				return err
			}
			reportTask(task, func(p *TaskProgress) {
				p.mark(j, 'r')
				p.Active = []WorkerProgress{{ID: 1, Batch: j + 1, Block: page, Started: time.Now().UTC()}}
			})
			text, cached, e := recognizePage(task, dir, s, page, opt.config, &reader)
			reportTask(task, func(p *TaskProgress) {
				p.Active = nil
				if e != nil {
					p.mark(j, 'x')
				}
			})
			if e != nil {
				return fmt.Errorf("OCR: %s, page %d: %w", s.ID, page, e)
			}
			texts[page] = text
			reportBatch(task, cached, 0)
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = publishOCR(ctx, dir, s, opt.config, texts); err != nil {
			return err
		}
		reportTask(task, func(p *TaskProgress) { p.Finished = true })
	}
	return nil
}

func publishOCR(ctx context.Context, dir *os.Root, s workspace.OCRSource, c ocr.Config, texts map[int]string) error {
	lock, err := workspace.LockRevision(dir, s.ID, s.Revision, s.ExtractionSHA)
	if err != nil {
		return err
	}
	defer lock.Close()
	// A decision may have been accepted while the OCR server was running.
	inv, err := readInventory(ctx, dir)
	if err != nil {
		return err
	}
	d := inv.current[s.ID]
	if d == nil || d.KnowledgeRevision == d.Revision || len(d.Changes) > 0 {
		return errors.New("OCR: knowledge changed during recognition, source left unchanged")
	}
	return lock.PublishOCR(dir, s, c, texts, SourcePublished)
}

func recognizePage(ctx context.Context, dir *os.Root, s workspace.OCRSource, page int, c ocr.Config, r **ocr.Reader) (string, bool, error) {
	key := c.CacheKey(s.Revision.SHA256, page)
	const cache = ".genesis/ocr"
	if err := dir.MkdirAll(cache, 0700); err != nil {
		return "", false, err
	}
	name := cache + "/" + key + ".json"
	var entry struct {
		Text string
		Hash string
	}
	if raw, e := dir.ReadFile(name); e == nil && json.Unmarshal(raw, &entry) == nil && entry.Hash == digest([]byte(key+entry.Text)) {
		return entry.Text, true, nil
	}
	var data []byte
	var err error
	mime := "image/png"
	if s.Revision.Format == "pdf" {
		var im PageImage
		im, err = renderPage(ctx, dir, PageRef{Document: s.ID, Revision: s.Revision.Number, SourceSHA: s.Revision.SHA256, Page: page})
		data = im.PNG
	} else {
		data, mime, err = s.Image(dir)
	}
	if err != nil {
		return "", false, err
	}
	blank, err := blankImage(data)
	if err != nil {
		return "", false, err
	}
	if !blank {
		if *r == nil {
			*r, err = ocr.New(ctx, c)
			if err != nil {
				return "", false, err
			}
		}
		entry.Text, err = (*r).Read(ctx, data, mime)
		if err != nil {
			return "", false, err
		}
	}
	entry.Hash = digest([]byte(key + entry.Text))
	raw, err := json.Marshal(entry)
	if err != nil {
		return "", false, err
	}
	return entry.Text, false, workspace.Publish(dir, name, raw, false)
}

func blankImage(data []byte) (bool, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || int64(cfg.Width)*int64(cfg.Height) > 32_000_000 {
		return false, errors.New("invalid or oversized OCR page")
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return false, err
	}
	for y := 0; y < cfg.Height; y++ {
		for x := 0; x < cfg.Width; x++ {
			r, g, b, a := im.At(x, y).RGBA()
			if a-min(r, g, b) > 0x0800 {
				return false, nil
			}
		}
	}
	return true, nil
}

package analysis

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

type mediaHint struct {
	Number int               `json:"number"`
	Page   int               `json:"page,omitempty"`
	Text   map[string]string `json:"text"`
}

type mediaMatch struct {
	Number     int    `json:"number"`
	Field      string `json:"field"`
	Quote      string `json:"quote"`
	Confidence string `json:"confidence"`
	Reason     string `json:"reason"`
}

type mediaContext struct {
	Schema      string       `json:"schema"`
	Run         run          `json:"run"`
	ManifestSHA string       `json:"manifest_sha256"`
	IndexSHA    string       `json:"index_sha256"`
	Matches     []mediaMatch `json:"matches"`
}

func (m *mediaContext) apply(batch []mediaHint, answer []byte) error {
	var reply struct {
		Matches []mediaMatch `json:"matches"`
	}
	if err := wire.Decode(answer, &reply); err != nil {
		return err
	}
	if len(reply.Matches) != len(batch) {
		return fmt.Errorf("expected %d matches", len(batch))
	}
	for i, v := range reply.Matches {
		h := batch[i]
		if v.Number != h.Number || blank(v.Reason) || len(v.Reason) > 2000 {
			return fmt.Errorf("expected an explained decision for image %d", h.Number)
		}
		if v.Field == "unresolved" {
			if v.Quote != "" || v.Confidence != "low" {
				return errors.New("unresolved matches require an empty quote and low confidence")
			}
		} else if blank(v.Quote) || !strings.Contains(h.Text[v.Field], v.Quote) {
			return fmt.Errorf("image %d: quote not found in %s", v.Number, v.Field)
		}
		m.Matches[v.Number-1] = v
	}
	return nil
}

// Keep the provider payload textual. A scan without nearby text stays available
// in the local inventory even if there is nothing to send for matching.
func (s *session) media(ctx context.Context, opt Options, generate Generate, result Result) (Result, error) {
	manifest, sha, err := workspace.CurrentMedia(s.dir, s.id, s.rev)
	if err != nil {
		return result, err
	}
	doc := mediaContext{Schema: "genesis.media-context/v1", ManifestSHA: sha}
	pageText := map[int]string{}
	fragments := s.fragments
	if s.rev.TeX != "" {
		// Captions belong to physical pages, never to approximate TeX matches.
		raw, err := wire.Read(s.dir, s.rev.Extraction)
		if err != nil {
			return Result{}, err
		}
		var pdf struct {
			Pages []workspace.SourceFragment `json:"pdf_fragments"`
		}
		if err := wire.Decode(raw, &pdf); err != nil {
			return Result{}, err
		}
		fragments = pdf.Pages
	}
	for _, f := range fragments {
		if f.Page > 0 {
			r := []rune(f.Text)
			pageText[f.Page] = string(r[:min(len(r), 1200)])
		}
	}
	var hints []mediaHint
	for _, o := range manifest.Occurrences {
		doc.Matches = append(doc.Matches, mediaMatch{o.Number, "unresolved", "", "low", "Brak kontekstu tekstowego."})
		fields := map[string]string{"alt": o.Alt, "title": o.Title, "heading_before": o.Before, "heading_after": o.After, "page_text": pageText[o.Page]}
		for key, value := range fields {
			if blank(value) {
				delete(fields, key)
			}
		}
		if len(fields) > 0 && (o.Kind == "" || o.Kind == "image") {
			hints = append(hints, mediaHint{o.Number, o.Page, fields})
		}
	}
	if len(hints) == 0 {
		if opt.Ticket != "" {
			return result, errors.New("stale ticket, no text context")
		}
		result.Status = "no_context"
		result.Index = "documents/" + s.id + "/media/index.md"
		return result, nil
	}
	for len(hints) > 0 {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		batch := hints[:min(16, len(hints))]
		task, err := makeTask(batch, *s.run, s.schema, s.instructions, sha)
		if err != nil {
			return result, err
		}
		result.Task, err = s.exchange(ctx, &opt, generate, task, func(data []byte) error { return doc.apply(batch, data) })
		if err != nil {
			return result, err
		}
		result.Batches = len(s.run.Batches)
		if result.Task != nil {
			result.Status = "pending"
			return result, nil
		}
		hints = hints[len(batch):]
	}
	if opt.Ticket != "" {
		return result, errors.New("this ticket is no longer pending")
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	lock, err := workspace.LockRevision(s.dir, s.id, s.rev, s.extractionSHA)
	if err != nil {
		return result, err
	}
	defer lock.Close()
	doc.Run = *s.run
	md := doc.render(manifest)
	doc.IndexSHA = digest(md)
	data, err := encode("media-context", doc)
	if err != nil {
		return result, err
	}
	result.Path, result.Index, err = lock.SaveMediaContext(sha, data, md)
	if err == nil {
		err = updateMarkdown(ctx, s.dir, map[string][]byte{result.Index: md})
	}
	if err != nil {
		return result, err
	}
	result.Status = "complete"
	return result, nil
}

func (m *mediaContext) render(manifest workspace.MediaManifest) []byte {
	files := map[string]string{}
	for _, img := range manifest.Images {
		files[img.SHA256] = img.File
	}
	var out strings.Builder
	fmt.Fprintf(&out, "# Kontekst obrazów · %s · r%d\n\n[Spis obrazów](index.md) · [Dane](context.gfb)\n\nPropozycje oparte na tekście. Treść obrazów pozostaje niezweryfikowana.\n\n", manifest.ID, manifest.Revision)
	for i, v := range m.Matches {
		o := manifest.Occurrences[i]
		ref := fmt.Sprintf("%d", o.Number)
		if o.Page > 0 {
			ref += fmt.Sprintf(" · str. %d", o.Page)
		}
		label := v.Quote
		if v.Field == "unresolved" {
			label = "Bez przypisania"
		}
		fmt.Fprintf(&out, "- [%s](%s) · **%s** · `%s` · %s · %s\n", ref, files[o.SHA256], plain(label), v.Field, v.Confidence, plain(v.Reason))
	}
	return []byte(out.String())
}

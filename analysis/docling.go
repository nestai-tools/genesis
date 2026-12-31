package analysis

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nestai-tools/genesis/internal/workspace"
)

//go:embed docling.py
var doclingScript string

// Only an operator-installed interpreter may execute the embedded worker.
// Never look for executable files or model paths inside a source workspace.
func doclingPython() string {
	if path, set := os.LookupEnv("GENESIS_DOCLING_PYTHON"); set {
		if path == "off" {
			return ""
		}
		return path
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	path := filepath.Join(filepath.Dir(exe), "..", "share", "genesis", "docling-hybrid")
	if runtime.GOOS == "windows" {
		path = filepath.Join(path, "Scripts", "python.exe")
	} else {
		path = filepath.Join(path, "bin", "python")
	}
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		return path
	}
	return ""
}

const doclingLimit = 2048

// The full DoclingDocument and its anchors are independent of the tokenizer.
// A split table can share one source interval across multiple token chunks.
type doclingDocument struct {
	Headings  map[int]string    `json:"headings"`
	Ambiguous []int             `json:"ambiguous"`
	Spans     map[string][2]int `json:"spans"`
	Document  json.RawMessage   `json:"document"`
}

type doclingChunk struct {
	Text     string   `json:"text"`
	Tokens   int      `json:"tokens"`
	First    int      `json:"first"`
	Last     int      `json:"last"`
	Headings []string `json:"headings"`
	Refs     []string `json:"refs"`
	Pages    []int    `json:"pages,omitempty"`
}

type doclingPlan struct {
	ID          string         `json:"document_id"`
	Revision    int            `json:"revision"`
	Source      string         `json:"source_sha256"`
	Extraction  string         `json:"extraction_sha256"`
	Worker      string         `json:"worker_sha256"`
	DocumentSHA string         `json:"document_sha256"`
	Tokenizer   string         `json:"tokenizer"`
	Limit       int            `json:"max_tokens"`
	Blocks      []block        `json:"blocks"`
	Chunks      []doclingChunk `json:"chunks"`
}

var doclingSlots = make(chan struct{}, 2)

func runDocling(ctx context.Context, python string, request any) ([]byte, error) {
	if !filepath.IsAbs(python) {
		return nil, errors.New("GENESIS_DOCLING_PYTHON must be absolute or off")
	}
	select {
	case doclingSlots <- struct{}{}:
		defer func() { <-doclingSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	data, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-I", "-B", "-X", "utf8", "-c", doclingScript)
	cmd.Dir = os.TempDir()
	cmd.Stdin = bytes.NewReader(data)
	cmd.Env = []string{"HF_HUB_OFFLINE=1", "OPENBLAS_NUM_THREADS=1", "OMP_NUM_THREADS=1", "TOKENIZERS_PARALLELISM=false"}
	for _, k := range []string{"HOME", "USERPROFILE", "SystemRoot", "TMP", "TEMP", "TMPDIR", "LANG"} {
		if value, ok := os.LookupEnv(k); ok {
			cmd.Env = append(cmd.Env, k+"="+value)
		}
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	const maxResult = 128 << 20
	output, readErr := io.ReadAll(io.LimitReader(pipe, maxResult+1))
	pipe.Close()
	err = cmd.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if readErr != nil {
		return nil, readErr
	}
	if len(output) > maxResult {
		return nil, errors.New("Docling exceeded 128 MiB")
	}
	if err != nil {
		return nil, fmt.Errorf("offline Docling failed (%w), check the installed reader and tokenizer", err)
	}
	return output, nil
}

func (s *source) docling(ctx context.Context, python string) (doclingDocument, doclingPlan, error) {
	plan := doclingPlan{ID: s.id, Revision: s.rev.Number, Source: s.rev.SHA256, Extraction: s.extractionSHA,
		Worker: digest([]byte(doclingScript)), Tokenizer: "cl100k_base", Limit: doclingLimit, Blocks: s.blocks}
	var doc doclingDocument
	tokenizer := os.Getenv("GENESIS_DOCLING_TOKENIZER")
	if tokenizer != "" {
		if !filepath.IsAbs(tokenizer) {
			return doc, plan, errors.New("GENESIS_DOCLING_TOKENIZER must be an absolute path to tokenizer.json")
		}
		vocab, err := os.ReadFile(tokenizer)
		if err != nil {
			return doc, plan, err
		}
		plan.Tokenizer = "tokenizer.json:" + digest(vocab)
	}
	dir := fmt.Sprintf(".genesis/docling/%s/r%d/%s", s.id, s.rev.Number, s.extractionSHA)
	if err := s.dir.MkdirAll(dir, 0700); err != nil {
		return doc, plan, err
	}
	request := map[string]any{"limit": plan.Limit, "tokenizer": tokenizer}
	documentPath := dir + "/document.json"
	previous, err := s.dir.ReadFile(documentPath)
	if err == nil {
		var last struct {
			DocHash    string `json:"document_sha256"`
			Extraction string `json:"extraction_sha256"`
			Source     string `json:"source_sha256"`
			Worker     string `json:"worker_sha256"`
		}
		raw, readErr := s.dir.ReadFile(dir + "/chunks.json")
		if readErr != nil || json.Unmarshal(raw, &last) != nil || last.Source != s.rev.SHA256 ||
			last.Extraction != s.extractionSHA || last.Worker != plan.Worker || last.DocHash != digest(previous) {
			previous = nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return doc, plan, err
	}
	if previous != nil {
		request["cached"] = json.RawMessage(previous)
	} else {
		request["blocks"] = s.inputBlocks(s.blocks)
		if s.rev.Format == "docx" {
			original, err := s.dir.ReadFile(s.rev.Original)
			if err != nil {
				return doc, plan, err
			}
			if digest(original) != s.rev.SHA256 {
				return doc, plan, errors.New("Docling source checksum mismatch")
			}
			request["original"] = original
		}
	}
	output, err := runDocling(ctx, python, request)
	if err != nil {
		return doc, plan, err
	}
	var response struct {
		Cached json.RawMessage
		Chunks []doclingChunk
		Error  string
	}
	if err := json.Unmarshal(output, &response); err != nil {
		return doc, plan, err
	}
	if response.Error != "" {
		return doc, plan, fmt.Errorf("Docling: %s", response.Error)
	}
	data := previous
	if data == nil {
		data = response.Cached
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, plan, err
	}
	plan.DocumentSHA = digest(data)
	plan.Chunks = response.Chunks
	if len(plan.Chunks) == 0 || len(doc.Document) == 0 {
		return doc, plan, errors.New("missing Docling document or chunks")
	}
	for n, h := range doc.Headings {
		if n < 1 || n > len(s.blocks) || !strings.Contains(s.text(s.blocks[n-1]), h) {
			delete(doc.Headings, n)
		}
	}
	for i := range plan.Chunks {
		part := &plan.Chunks[i]
		if part.First < 1 || part.Last < part.First || part.Last > len(s.blocks) || part.Tokens < 0 || part.Tokens > plan.Limit {
			return doc, plan, errors.New("invalid Docling source span or chunk over token budget")
		}
		if part.First > 1 && doc.Headings[part.First] == "" && doc.Headings[part.First-1] != "" {
			part.First--
		}
		for _, b := range s.blocks[part.First-1 : part.Last] {
			page := s.fragments[b.Fragment-1].Page
			if page > 0 && (len(part.Pages) == 0 || part.Pages[len(part.Pages)-1] != page) {
				part.Pages = append(part.Pages, page)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return doc, plan, err
	}
	if previous == nil {
		if err := workspace.Publish(s.dir, documentPath, data, false); err != nil {
			return doc, plan, err
		}
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		return doc, plan, err
	}
	return doc, plan, workspace.Publish(s.dir, dir+"/chunks.json", raw, false)
}

type hybridPart struct {
	section
	review bool
	batch  *hybridBatch
}

func excerpt(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) <= limit {
		return text
	}
	for !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit] + "…"
}

func (s *source) hybridParts(doc doclingDocument, plan doclingPlan) []hybridPart {
	// Hybrid parts refer to the unchanged, numbered Genesis blocks. Table splits
	// inside one block share an anchor, but each block is published exactly once.
	starts := map[int]bool{1: true}
	headings := doc.Headings
	uncertain := map[int]bool{}
	table := map[int]bool{}
	for ref, span := range doc.Spans {
		if strings.HasPrefix(ref, "#/tables/") {
			table[span[0]] = true
			starts[span[0]] = true
			starts[span[1]+1] = true
		}
	}
	for i := range headings {
		starts[i] = true
	}
	for _, i := range doc.Ambiguous {
		starts[i] = true
		uncertain[i] = true
		starts[i+1] = true
	}
	for _, chunk := range plan.Chunks {
		if headings[chunk.First-1] == "" {
			starts[chunk.First] = true
		}
	}
	var parts []hybridPart
	title := ""
	for start := 1; start <= len(s.blocks); {
		end := start
		for end < len(s.blocks) && !starts[end+1] {
			end++
		}
		raw := strings.TrimSpace(s.text(s.blocks[start-1]))
		local := section{First: start, Last: end, Kind: "prose"}
		if h := headings[start]; h != "" {
			title = excerpt(h, 180)
			if len(h) <= 500 && strings.Contains(raw, h) {
				local.Layout = []layoutItem{{start, "heading", h, 0}}
			}
		}
		local.Title = title
		if table[start] {
			local.Kind = "table"
			header := strings.TrimSpace(strings.SplitN(raw, "\n", 2)[0])
			if header != "" && len(header) <= 500 {
				local.Layout = []layoutItem{{start, "table", header, 0}}
			}
			local.Title = excerpt(header, 140)
		}
		if local.Title == "" {
			local.Title = excerpt(strings.SplitN(raw, "\n", 2)[0], 120)
		}
		if local.Title == "" {
			local.Title = fmt.Sprintf("%s · %d", s.id, start)
		}
		if title != "" {
			local.Topics = []string{title}
		} else {
			local.Topics = []string{}
		}
		local.Summary = excerpt(raw, 320)
		if end > start && headings[start] != "" {
			local.Summary = excerpt(s.text(s.blocks[start]), 320)
		}
		if local.Summary == "" {
			local.Summary = local.Title
		}
		parts = append(parts, hybridPart{section: local, review: uncertain[start]})
		start = end + 1
	}
	return parts
}

func (s *session) hybrid(ctx context.Context, generate Generate, python string) error {
	if err := checkpoint(ctx); err != nil {
		return err
	}
	reportTotal(ctx, 1)
	reportTask(ctx, func(p *TaskProgress) { p.mark(0, 'r') })
	doc, plan, err := s.docling(ctx, python)
	if err != nil {
		return err
	}
	r := s.run
	r.SkillSHA = digest([]byte(r.SkillSHA + plan.Worker + plan.DocumentSHA + plan.Tokenizer))
	usedAI, err := s.reviewHybrid(ctx, generate, doc, s.hybridParts(doc, plan))
	if err != nil {
		return err
	}
	if !usedAI {
		r.Provider = "local"
		r.Model = "docling-hybrid"
		r.Effort = ""
	} else {
		r.Model = "docling-hybrid + " + r.Model
	}
	s.structure.DocumentType = strings.ToUpper(s.rev.Format) + " · " + s.structure.Sections[0].Title
	return nil
}

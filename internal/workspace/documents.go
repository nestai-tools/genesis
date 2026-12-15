package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const documentMetadata = "metadata.json"

var documentID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

type Document struct {
	ID       string           `json:"id"`
	Tags     []string         `json:"tags"`
	Revision DocumentRevision `json:"revision"`
	// Read only during migration from the old content-addressed workspace.
	Revisions []DocumentRevision `json:"revisions,omitempty"`
}
type DocumentRevision struct {
	Number       int    `json:"number"`
	SHA256       string `json:"sha256"`
	OriginalName string `json:"original_name"`
	Original     string `json:"original"`
	Extraction   string `json:"extraction"`
	Format       string `json:"format,omitempty"`
	Markdown     string `json:"markdown,omitempty"`
}

type AddResult struct {
	Commit     string   `json:"commit,omitempty"`
	ID         string   `json:"id"`
	Revision   int      `json:"revision"`
	Status     string   `json:"status"`
	Tags       []string `json:"tags"`
	Images     int      `json:"images,omitempty"`
	MediaIndex string   `json:"media_index,omitempty"`
}

type DocumentSummary struct {
	ID             string   `json:"id"`
	LatestRevision int      `json:"latest_revision"`
	Tags           []string `json:"tags"`
}

func Add(root, path, id string, tags []string) (AddResult, error) {
	return AddWithProjections(root, path, id, tags, nil)
}

func AddWithProjections(root, path, id string, tags []string, archive func(root, id string) (ProjectionFiles, error)) (AddResult, error) {
	if !documentID.MatchString(id) {
		return AddResult{}, errors.New("document ID must be 1–128 letters, digits, dots, underscores or hyphens and start with a letter or digit")
	}
	tags, err := normalizeTags(tags)
	if err != nil {
		return AddResult{}, err
	}
	r, err := openRepository(root)
	if err != nil {
		return AddResult{}, err
	}
	if err := os.MkdirAll(filepath.Join(r.root, ".genesis"), 0700); err != nil {
		return AddResult{}, err
	}
	staging, err := os.MkdirTemp(filepath.Join(r.root, ".genesis"), "import-")
	if err != nil {
		return AddResult{}, err
	}
	defer os.RemoveAll(staging)
	digest, err := copyAndHash(path, filepath.Join(staging, "original"))
	if err != nil {
		return AddResult{}, err
	}
	// A Git branch switch can change the active revision. Resolve it while
	// holding the same publication lock as the history operations.
	gl, err := r.lock()
	if err != nil {
		return AddResult{}, err
	}
	defer gl.Close()
	if _, err := os.Stat(r.migrationPath(id)); !errors.Is(err, fs.ErrNotExist) {
		return AddResult{}, errors.New("run genesis init to finish source migration")
	}
	meta := filepath.Join("sources", id, documentMetadata)
	doc, err := readDocument(filepath.Join(r.root, meta), id)
	if errors.Is(err, fs.ErrNotExist) {
		doc = Document{ID: id}
	} else if err != nil {
		return AddResult{}, err
	}
	if len(doc.Revisions) > 0 {
		return AddResult{}, errors.New("legacy document, run genesis init to migrate its revisions")
	}
	merged, err := normalizeTags(append(tags, doc.Tags...))
	if err != nil {
		return AddResult{}, err
	}
	previous := doc.Revision
	number := previous.Number
	exists := previous.SHA256 == digest
	if !exists {
		records, err := r.recorded(id)
		if err != nil {
			return AddResult{}, err
		}
		for _, rec := range records {
			if previous.Number > 0 && rec.SHA256 == digest {
				exists = true
				number = rec.Number
				break
			}
			number = max(number, rec.Number)
		}
	}
	sameTags := slices.Equal(doc.Tags, merged)
	doc.Tags = merged
	changes := []replacement{}
	status := "existing"
	message := "source: update tags " + id
	if !exists {
		format, err := sourceFormat(path, filepath.Join(staging, "original"))
		if err != nil {
			return AddResult{}, err
		}
		number++
		doc.Revision = flatRevision(id, DocumentRevision{Number: number, SHA256: digest, OriginalName: filepath.Base(path), Format: format}, true)
		changes = revisionFiles(previous, doc.Revision, staging)
		if previous.Number > 0 {
			// Retire the previous index in the same commit as the new edition.
			retired, err := r.projectionChanges(id, "", nil)
			if err != nil {
				return AddResult{}, err
			}
			changes = append(changes, retired...)
		}
		status = "imported"
		message = fmt.Sprintf("source: add %s r%d", id, number)
	}
	result := AddResult{ID: id, Revision: number, Status: status, Tags: merged}
	// Re-adding a historical edition never changes the active image set.
	if doc.Revision.SHA256 == digest {
		media, edits, err := r.mediaChanges(staging, filepath.Join(staging, "original"), id, doc.Revision)
		if err != nil {
			return AddResult{}, err
		}
		result.Images, result.MediaIndex = media.Images, media.Index
		changes = append(changes, edits...)
	}
	if !exists {
		if err := prepareRevision(staging, path, doc.Revision.Format, result.Images); err != nil {
			return AddResult{}, err
		}
	}
	if exists && sameTags {
		if len(changes) == 0 {
			return result, nil
		}
		message = fmt.Sprintf("project: extract images %s r%d", id, number)
	} else {
		if err := writeJSON(filepath.Join(staging, documentMetadata), doc); err != nil {
			return AddResult{}, err
		}
		changes = append(changes, replacement{meta, filepath.Join(staging, documentMetadata)})
	}
	var paths []string
	for _, f := range changes {
		paths = append(paths, f.path)
	}
	if err := r.clean(paths...); err != nil {
		return AddResult{}, err
	}
	if !exists && previous.Number > 0 && archive != nil {
		pages, err := archive(r.root, id)
		if err != nil {
			return AddResult{}, err
		}
		edits, err := r.generatedChanges(staging, "projections", pages.Next, pages.Previous)
		if err != nil {
			return AddResult{}, err
		}
		changes = append(changes, edits...)
	}
	hash, err := r.replace(message+"\n\nGenesis-Document: "+id, changes)
	if err != nil {
		return AddResult{}, err
	}
	result.Commit = hash
	return result, nil
}

func flatRevision(id string, rev DocumentRevision, markdown bool) DocumentRevision {
	base := "sources/" + id + "/"
	rev.Original = base + "original." + rev.Format
	rev.Extraction = base + "extraction.json"
	rev.Markdown = ""
	if markdown {
		rev.Markdown = base + "content.md"
	}
	return rev
}

func revisionFiles(prev, rev DocumentRevision, dir string) []replacement {
	var files []replacement
	for _, p := range []string{rev.Original, rev.Extraction, rev.Markdown} {
		if p != "" {
			files = append(files, replacement{p, filepath.Join(dir, filepath.Base(p))})
		}
	}
	if prev.Original != "" && prev.Original != rev.Original {
		files = append(files, replacement{prev.Original, ""})
	}
	if prev.Markdown != "" && rev.Markdown == "" {
		files = append(files, replacement{prev.Markdown, ""})
	}
	return files
}
func List(root string, tags []string) ([]DocumentSummary, error) {
	tags, err := normalizeTags(tags)
	if err != nil {
		return nil, err
	}
	sources := filepath.Join(root, "sources")
	entries, err := os.ReadDir(sources)
	if err != nil {
		return nil, err
	}
	result := make([]DocumentSummary, 0)
	for _, entry := range entries {
		if !entry.IsDir() || !documentID.MatchString(entry.Name()) {
			continue
		}
		document, err := readDocument(filepath.Join(sources, entry.Name(), documentMetadata), entry.Name())
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if matchesTags(document.Tags, tags) {
			latest := document.Revision
			result = append(result, DocumentSummary{ID: document.ID, LatestRevision: latest.Number, Tags: document.Tags})
		}
	}
	return result, nil
}

func normalizeTags(tags []string) ([]string, error) {
	normalized := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" || strings.ContainsFunc(tag, unicode.IsControl) {
			return nil, errors.New("tags must contain text and cannot contain control characters")
		}
		normalized = append(normalized, tag)
	}
	slices.Sort(normalized)
	return slices.Compact(normalized), nil
}

func matchesTags(documentTags, required []string) bool {
	for _, tag := range required {
		if !slices.Contains(documentTags, tag) {
			return false
		}
	}
	return true
}

func readDocument(path, id string) (Document, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Document{}, err
	}
	return decodeDocument(data, id)
}

func decodeDocument(data []byte, id string) (Document, error) {
	var doc Document
	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, fmt.Errorf("read metadata for %s: %w", id, err)
	}
	if doc.ID != id || !documentID.MatchString(id) {
		return doc, fmt.Errorf("invalid metadata for %s", id)
	}
	if doc.Tags == nil {
		doc.Tags = []string{}
	}
	if len(doc.Revisions) > 0 {
		doc.Revision = doc.Revisions[len(doc.Revisions)-1]
		return doc, nil
	}
	rev := doc.Revision
	if _, err := hex.DecodeString(rev.SHA256); err != nil || len(rev.SHA256) != 64 || rev.Number < 1 || !documentID.MatchString(rev.Format) || rev != flatRevision(id, rev, rev.Markdown != "") {
		return doc, fmt.Errorf("invalid revision metadata for %s", id)
	}
	return doc, nil
}
func copyAndHash(source, destination string) (string, error) {
	input, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer input.Close()
	output, err := os.Create(destination)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(output, hash), input)
	if err := errors.Join(copyErr, output.Close()); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

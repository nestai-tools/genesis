package workspace

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type HistoryEntry struct {
	Commit     string `json:"commit"`
	Date       string `json:"date"`
	Message    string `json:"message"`
	DocumentID string `json:"document_id,omitempty"`
	Revision   int    `json:"revision,omitempty"`
	SHA256     string `json:"sha256,omitempty"`
}

type record struct {
	DocumentRevision
	commit string
}

// One batch read for the metadata blobs changed on the current branch.
// Tags can change without advancing the document revision.
func (r repository) recorded(id string) ([]record, error) {
	if !documentID.MatchString(id) {
		return nil, errors.New("invalid document ID")
	}
	head, err := r.head()
	if err != nil || head == "" {
		return nil, err
	}
	meta := "sources/" + id + "/" + documentMetadata
	legacy := "sources/" + id + "/metadata.json"
	hashes, err := r.text("log", "--full-history", "--format=%H", head, "--", meta, legacy)
	if err != nil || hashes == "" {
		return nil, err
	}
	commits := strings.Fields(hashes)
	var request strings.Builder
	for _, hash := range commits {
		fmt.Fprintf(&request, "%s:%s\n%s:%s\n", hash, meta, hash, legacy)
	}
	cmd := r.command("cat-file", "--batch")
	cmd.Stdin = strings.NewReader(request.String())
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	reader := bufio.NewReader(bytes.NewReader(output))
	var records []record
	for _, hash := range commits {
		found := false
		for range 2 {
			header, err := reader.ReadString('\n')
			if err != nil {
				return nil, err
			}
			if strings.HasSuffix(header, " missing\n") {
				continue
			} // deletion
			fields := strings.Fields(header)
			if len(fields) != 3 || fields[1] != "blob" {
				return nil, fmt.Errorf("unexpected Git object for %s", meta)
			}
			size, err := strconv.Atoi(fields[2])
			if err != nil || size < 0 || size >= len(output) {
				return nil, errors.New("invalid metadata size from Git")
			}
			blob := make([]byte, size+1)
			if _, err := io.ReadFull(reader, blob); err != nil {
				return nil, err
			}
			if found {
				continue
			}
			found = true
			doc, err := decodeDocument(blob[:size], id)
			if err != nil {
				return nil, fmt.Errorf("commit %s: %w", hash, err)
			}
			if len(doc.Revisions) == 0 {
				records = append(records, record{doc.Revision, hash})
			}
		}
	}
	return records, nil
}

func History(root, id string) ([]HistoryEntry, error) {
	if id == "" {
		return nil, errors.New("document ID required for history, use git log for the workspace")
	}
	r, err := openRepository(root)
	if err != nil {
		return nil, err
	}
	entries := []HistoryEntry{}
	head, err := r.head()
	if err != nil || head == "" {
		return entries, err
	}
	list, err := r.recorded(id)
	if err != nil {
		return nil, err
	}
	records := make(map[string]record, len(list))
	for _, rec := range list {
		records[rec.commit] = rec
	}
	data, err := r.git("log", "-z", "--format=%H%x00%aI%x00%s%x00%(trailers:key=Genesis-Document,valueonly,separator=%x2C)", head)
	if err != nil {
		return nil, err
	}
	fields := strings.Split(string(data), "\x00")
	for len(fields) >= 4 {
		entry := HistoryEntry{Commit: fields[0], Date: fields[1], Message: fields[2], DocumentID: fields[3]}
		fields = fields[4:]
		if rec, ok := records[entry.Commit]; ok {
			entry.DocumentID = id
			entry.Revision = rec.Number
			entry.SHA256 = rec.SHA256
		}
		if entry.DocumentID == id {
			entries = append(entries, entry)
		}
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no committed history for %s", id)
	}
	return entries, nil
}

func resolveRevision(records []record, number int, sha string) (record, error) {
	var found record
	for _, rec := range records {
		if rec.Number != number || (sha != "" && rec.SHA256 != sha) {
			continue
		}
		if found.commit != "" && found.SHA256 != rec.SHA256 {
			return record{}, fmt.Errorf("ambiguous revision r%d on merged branches, specify its SHA-256", number)
		}
		found = rec
	}
	if found.commit == "" {
		return record{}, fmt.Errorf("no committed revision r%d matching this source", number)
	}
	return found, nil
}

// Show reads historical data without checking out or modifying a workspace.
func Show(root, id string, number int, sha, part string) ([]byte, error) {
	r, err := openRepository(root)
	if err != nil {
		return nil, err
	}
	records, err := r.recorded(id)
	if err != nil {
		return nil, err
	}
	rec, err := resolveRevision(records, number, sha)
	if err != nil {
		return nil, err
	}
	var path string
	switch part {
	case "markdown", "":
		path = rec.Markdown
	case "original":
		path = rec.Original
	case "tex":
		path = rec.TeX
		if rec.Format == "tex" {
			path = rec.Original
		}
		if path == "" {
			return nil, fmt.Errorf("r%d has no TeX source", number)
		}
	case "extraction":
		path = rec.Extraction
	case "metadata":
		path = "sources/" + id + "/" + documentMetadata
	default:
		return nil, fmt.Errorf("unknown source part %q", part)
	}
	if path == "" {
		return nil, fmt.Errorf("r%d has no Markdown, use --part extraction", number)
	}
	data, err := r.git("cat-file", "blob", rec.commit+":"+path)
	if err != nil && part == "metadata" {
		data, err = r.git("cat-file", "blob", rec.commit+":sources/"+id+"/metadata.json")
	}
	if err != nil {
		return nil, err
	}
	want := rec.originalDigest()
	if part == "tex" && rec.TeX != "" {
		want = rec.TeXSHA
	}
	if (part == "original" || part == "tex") && fmt.Sprintf("%x", sha256.Sum256(data)) != want {
		return nil, errors.New("historical original does not match SHA-256")
	}
	return data, nil
}

type Difference struct {
	ID         string `json:"id"`
	From       int    `json:"from"`
	To         int    `json:"to"`
	FromCommit string `json:"from_commit"`
	ToCommit   string `json:"to_commit"`
	Patch      string `json:"patch"`
}

func Diff(root, id string, from, to int) (Difference, error) {
	r, err := openRepository(root)
	if err != nil {
		return Difference{}, err
	}
	records, err := r.recorded(id)
	if err != nil {
		return Difference{}, err
	}
	a, err := resolveRevision(records, from, "")
	if err != nil {
		return Difference{}, err
	}
	b, err := resolveRevision(records, to, "")
	if err != nil {
		return Difference{}, err
	}
	left, right := a.Markdown, b.Markdown
	if left == "" || right == "" {
		left, right = a.Extraction, b.Extraction
	}
	patch, err := r.git("diff", "--no-color", "--no-ext-diff", "--no-textconv", a.commit+":"+left, b.commit+":"+right)
	if err != nil {
		return Difference{}, err
	}
	return Difference{id, from, to, a.commit, b.commit, string(patch)}, nil
}

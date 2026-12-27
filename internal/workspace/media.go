package workspace

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	schemas "github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
)

// A file can be reused on many pages or stored under multiple package names.
type MediaImage struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
	MIME   string `json:"mime"`
}

type MediaOccurrence struct {
	Number   int    `json:"number"`
	SHA256   string `json:"sha256"`
	Page     int    `json:"page,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Source   string `json:"source,omitempty"`
	Chapter  string `json:"chapter,omitempty"`
	Position int    `json:"position,omitempty"`
	Alt      string `json:"alt,omitempty"`
	Title    string `json:"title,omitempty"`
	Before   string `json:"heading_before,omitempty"`
	After    string `json:"heading_after,omitempty"`
}

type MediaManifest struct {
	Schema      string            `json:"schema"`
	ID          string            `json:"document_id"`
	Revision    int               `json:"revision"`
	SourceSHA   string            `json:"source_sha256"`
	Format      string            `json:"format"`
	Images      []MediaImage      `json:"images"`
	Occurrences []MediaOccurrence `json:"occurrences"`
	IndexSHA    string            `json:"index_sha256"`
}

type MediaResult struct {
	ID          string `json:"id"`
	Revision    int    `json:"revision"`
	Images      int    `json:"images"`
	Occurrences int    `json:"occurrences"`
	Index       string `json:"index,omitempty"`
	Manifest    string `json:"manifest,omitempty"`
	Commit      string `json:"commit,omitempty"`
}

func mediaBase(id string) string { return "documents/" + id + "/media/" }

const maxMediaBytes = 1 << 30
const maxOccurrences = 10000

type mediaBuilder struct {
	MediaManifest
	dir    string
	seen   map[string]string
	budget int64
}

var imageExt = map[string]string{
	"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif",
	"image/webp": ".webp", "image/bmp": ".bmp", "image/tiff": ".tif",
}

// Stream from the archive into a private directory. No input path becomes an output path.
func (m *mediaBuilder) store(src io.Reader) (string, error) {
	reader := bufio.NewReader(src)
	header, err := reader.Peek(512)
	if err != nil && err != io.EOF {
		return "", err
	}
	mime := http.DetectContentType(header)
	if len(header) >= 4 && (string(header[:4]) == "II*\x00" || string(header[:4]) == "MM\x00*") {
		mime = "image/tiff"
	}
	ext, ok := imageExt[mime]
	if !ok {
		return "", fmt.Errorf("unrecognized raster image (%s)", mime)
	}
	tmp, err := os.CreateTemp(m.dir, "image-")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(reader, m.budget+1))
	if err := errors.Join(err, tmp.Close()); err != nil {
		return "", err
	}
	m.budget -= n
	if m.budget < 0 {
		return "", errors.New("embedded images exceed the 1 GiB limit")
	}
	sha := fmt.Sprintf("%x", h.Sum(nil))
	if _, found := m.seen[sha]; !found {
		name := sha + ext
		if err := os.Rename(tmp.Name(), filepath.Join(m.dir, name)); err != nil {
			return "", err
		}
		m.seen[sha] = name
		m.Images = append(m.Images, MediaImage{name, sha, n, mime})
	}
	return sha, nil
}

func (m *mediaBuilder) add(o MediaOccurrence) error {
	if len(m.Occurrences) >= maxOccurrences {
		return fmt.Errorf("more than %d image occurrences", maxOccurrences)
	}
	o.Number = len(m.Occurrences) + 1
	m.Occurrences = append(m.Occurrences, o)
	return nil
}

func (m *mediaBuilder) finish() (map[string]string, error) {
	if len(m.Images) == 0 {
		return nil, nil
	}
	var index strings.Builder
	fmt.Fprintf(&index, "# Obrazy · %s · r%d\n\n[Manifest](manifest.gfb) · Pliki %d · Wystąpienia %d\n\n", m.ID, m.Revision, len(m.Images), len(m.Occurrences))
	for _, o := range m.Occurrences {
		location := o.Source
		if o.Page > 0 {
			location = fmt.Sprintf("str. %d · %s", o.Page, o.Kind)
		} else if o.Chapter != "" {
			location += fmt.Sprintf(" · %s · #%d", o.Chapter, o.Position)
		}
		// Escape untrusted package names in a Markdown code span.
		location = strings.ReplaceAll(strings.Join(strings.Fields(location), " "), "`", "ʼ")
		fmt.Fprintf(&index, "%d. [%s](%s) · `%s`\n", o.Number, o.SHA256[:12], m.seen[o.SHA256], location)
	}
	data := []byte(index.String())
	m.IndexSHA = fmt.Sprintf("%x", sha256.Sum256(data))
	if err := os.WriteFile(filepath.Join(m.dir, "index.md"), data, 0600); err != nil {
		return nil, err
	}
	data, err := wire.Marshal(m.MediaManifest)
	if err != nil {
		return nil, err
	}

	if err := os.WriteFile(filepath.Join(m.dir, "manifest.gfb"), data, 0600); err != nil {
		return nil, err
	}
	return m.files(data)
}

func (m MediaManifest) files(data []byte) (map[string]string, error) {
	if err := schemas.Validate("media", data); err != nil {
		return nil, err
	}
	if len(m.Occurrences) > maxOccurrences {
		return nil, errors.New("too many image occurrences")
	}
	known := map[string]bool{}
	files := map[string]string{wire.PriorName("manifest.gfb", data): fmt.Sprintf("%x", sha256.Sum256(data)), "index.md": m.IndexSHA}
	for _, img := range m.Images {
		ext, ok := imageExt[img.MIME]
		if !ok || known[img.SHA256] || img.File != img.SHA256+ext {
			return nil, errors.New("invalid media filename or digest")
		}
		files[img.File] = img.SHA256
		known[img.SHA256] = true
	}
	for i, o := range m.Occurrences {
		if o.Number != i+1 || !known[o.SHA256] || (o.Page > 0) == (o.Source != "") {
			return nil, fmt.Errorf("invalid media occurrence %d", i+1)
		}
	}
	return files, nil
}

func CurrentMedia(dir *os.Root, id string, rev DocumentRevision) (MediaManifest, string, error) {
	var m MediaManifest
	if !documentID.MatchString(id) {
		return m, "", errors.New("invalid document ID")
	}
	raw, err := wire.Read(dir, mediaBase(id)+"manifest.gfb")
	if err != nil {
		return m, "", fmt.Errorf("missing image inventory, run genesis project media %s: %w", id, err)
	}
	if err := wire.Decode(raw, &m); err != nil {
		return m, "", err
	}
	if m.ID != id || m.Revision != rev.Number || m.SourceSHA != rev.SHA256 || m.Format != rev.Format {
		return m, "", errors.New("media manifest does not match the current revision")
	}
	files, err := m.files(raw)
	if err != nil {
		return m, "", err
	}
	return m, files[wire.PriorName("manifest.gfb", raw)], nil
}

// Textual associations have their own receipt. A byte-identical rebuild
// leaves them alone. A different edition retires both files with its images.
func (r repository) mediaContextFiles(id, manifestSHA string) (map[string]string, error) {
	data, name, err := r.readViewRecord(mediaBase(id), "context")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var saved struct {
		ManifestSHA string `json:"manifest_sha256"`
		IndexSHA    string `json:"index_sha256"`
		Run         struct {
			ID string `json:"document_id"`
		} `json:"run"`
	}
	if schemas.Decode("media-context", data, &saved) != nil || saved.Run.ID != id || saved.ManifestSHA != manifestSHA {
		return nil, fmt.Errorf("unrecognized or stale %s%s", mediaBase(id), name)
	}
	return map[string]string{name: fmt.Sprintf("%x", sha256.Sum256(data)), "context.md": saved.IndexSHA}, nil
}

func (lock *RevisionLock) SaveMediaContext(manifestSHA string, data, index []byte) (string, string, error) {
	r := lock.repo
	base := mediaBase(lock.id)
	if err := r.checkViewDirs(lock.id, "media"); err != nil {
		return "", "", err
	}
	raw, manifestName, err := r.readViewRecord(base, "manifest")
	if err != nil {
		return "", "", err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != manifestSHA {
		return "", "", errors.New("media changed during analysis, run again")
	}
	var manifest MediaManifest
	if err := wire.Decode(raw, &manifest); err != nil {
		return "", "", err
	}
	for _, img := range manifest.Images {
		if got, err := r.viewFileDigest(base + img.File); err != nil || got != img.SHA256 {
			return "", "", fmt.Errorf("missing or modified image %s%s", base, img.File)
		}
	}
	if r.auto {
		if err := r.clean(base + manifestName); err != nil {
			return "", "", err
		}
	}
	previous, err := r.mediaContextFiles(lock.id, manifestSHA)
	if err != nil {
		return "", "", err
	}
	tmp, err := os.MkdirTemp(filepath.Join(r.root, ".genesis"), "context-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(tmp)
	next := map[string]string{}
	for name, b := range map[string][]byte{"context.gfb": data, "context.md": index} {
		if err := os.WriteFile(filepath.Join(tmp, name), b, 0600); err != nil {
			return "", "", err
		}
		next[name] = fmt.Sprintf("%x", sha256.Sum256(b))
	}
	changes, err := r.viewChanges(base, tmp, next, previous)
	if err != nil {
		return "", "", err
	}
	_, err = r.replace(fmt.Sprintf("media: match text %s r%d\n\nGenesis-Document: %s", lock.id, lock.revision, lock.id), changes)
	return base + "context.gfb", base + "context.md", err
}
func (r repository) mediaChanges(staging, original, id string, rev DocumentRevision) (MediaResult, []replacement, error) {
	result := MediaResult{ID: id, Revision: rev.Number}
	if err := r.checkViewDirs(id, "media"); err != nil {
		return result, nil, err
	}
	base := mediaBase(id)
	var previous map[string]string
	var prior MediaManifest
	data, manifestName, err := r.readViewRecord(base, "manifest")
	if err == nil {
		if wire.Decode(data, &prior) != nil || prior.ID != id {
			return result, nil, fmt.Errorf("unrecognized %s%s", base, manifestName)
		}
		previous, err = prior.files(data)
		if err != nil {
			return result, nil, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return result, nil, err
	}
	m := mediaBuilder{MediaManifest: MediaManifest{Schema: "genesis.media/v1", ID: id, Revision: rev.Number, SourceSHA: rev.SHA256, Format: rev.Format},
		dir: filepath.Join(staging, "media"), seen: map[string]string{}, budget: maxMediaBytes}
	if err := os.Mkdir(m.dir, 0700); err != nil {
		return result, nil, err
	}
	switch rev.Format {
	case "pdf":
		err = m.pdfImages(original)
	case "epub", "docx", "odt", "xlsm", "xlsx", "ods":
		err = m.packageImages(original)
	default:
		err = nil
	}
	if err != nil {
		return result, nil, fmt.Errorf("extract images for %s: %w", id, err)
	}
	next, err := m.finish()
	if err != nil {
		return result, nil, err
	}
	if len(next) != 0 {
		result.Images, result.Occurrences = len(m.Images), len(m.Occurrences)
		result.Index, result.Manifest = base+"index.md", base+"manifest.gfb"
	}
	if previous != nil && previous[manifestName] != next["manifest.gfb"] {
		contextFiles, err := r.mediaContextFiles(id, previous[manifestName])
		if err != nil {
			return result, nil, err
		}
		// The navigation link changes the index digest on a format upgrade.
		// Preserve matches only for identical source, images and occurrences.
		prior.IndexSHA = m.IndexSHA
		if manifestName == "manifest.json" && len(contextFiles) > 0 && reflect.DeepEqual(prior, m.MediaManifest) {
			if err := r.upgradeMediaContext(base, m.dir, contextFiles, next); err != nil {
				return result, nil, err
			}
		}
		for name, digest := range contextFiles {
			previous[name] = digest
		}
	}
	changes, err := r.viewChanges(base, m.dir, next, previous)
	return result, changes, err
}

// Change the two receipt references without asking a model to describe
// unchanged images again. The old bytes remain accessible through Git.
func (r repository) upgradeMediaContext(base, staging string, previous, next map[string]string) error {
	data, _, err := r.readViewRecord(base, "context")
	if err != nil {
		return err
	}
	var record struct {
		Schema      string      `json:"schema"`
		Run         wire.Record `json:"run"`
		ManifestSHA string      `json:"manifest_sha256"`
		IndexSHA    string      `json:"index_sha256"`
		Matches     wire.Record `json:"matches"`
	}
	if err = wire.Decode(data, &record); err != nil {
		return err
	}
	md, err := r.readViewFile(base + "context.md")
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(md)) != previous["context.md"] {
		return fmt.Errorf("preserving local file %scontext.md", base)
	}
	md = bytes.Replace(md, []byte("[Dane](context.json)"), []byte("[Dane](context.gfb)"), 1)
	record.ManifestSHA = next["manifest.gfb"]
	record.IndexSHA = fmt.Sprintf("%x", sha256.Sum256(md))
	data, err = wire.Marshal(record)
	if err != nil {
		return err
	}
	if err = schemas.Validate("media-context", data); err != nil {
		return err
	}
	for name, raw := range map[string][]byte{"context.gfb": data, "context.md": md} {
		if err = os.WriteFile(filepath.Join(staging, name), raw, 0600); err != nil {
			return err
		}
		next[name] = fmt.Sprintf("%x", sha256.Sum256(raw))
	}
	return nil
}

// ProjectMedia rebuilds from the current original, including textless scans.
// It never reimports a document or rewrites extraction offsets.
func ProjectMedia(root, id string, after SourceObserver) (MediaResult, error) {
	if !documentID.MatchString(id) {
		return MediaResult{}, errors.New("invalid document ID")
	}
	r, err := openRepository(root)
	if err != nil {
		return MediaResult{}, err
	}
	lock, err := r.lock()
	if err != nil {
		return MediaResult{}, err
	}
	defer lock.Close()
	dir, err := os.OpenRoot(r.root)
	if err != nil {
		return MediaResult{}, err
	}
	defer dir.Close()
	meta := "sources/" + id + "/" + documentMetadata
	raw, err := wire.Read(dir, meta)
	if err != nil {
		return MediaResult{}, err
	}
	doc, err := decodeDocument(raw, id)
	if err != nil {
		return MediaResult{}, err
	}
	if len(doc.Revisions) > 0 {
		return MediaResult{}, errors.New("run genesis init to migrate legacy sources")
	}
	rev := doc.Revision
	if r.auto {
		if err := r.clean(meta, "sources/"+id+"/metadata.json", rev.Original); err != nil {
			return MediaResult{}, err
		}
	}
	tmp, err := os.MkdirTemp(filepath.Join(r.root, ".genesis"), "media-")
	if err != nil {
		return MediaResult{}, err
	}
	defer os.RemoveAll(tmp)
	source := filepath.Join(r.root, rev.Original)
	if real, err := filepath.EvalSymlinks(source); err != nil || real != source {
		return MediaResult{}, fmt.Errorf("missing or linked original %s", rev.Original)
	}
	original := filepath.Join(tmp, "original."+rev.Format)
	sha, err := copyAndHash(source, original)
	if err != nil {
		return MediaResult{}, err
	}
	if sha != rev.originalDigest() {
		return MediaResult{}, fmt.Errorf("source digest mismatch for %s", id)
	}
	result, changes, err := r.mediaChanges(tmp, original, id, rev)
	if err != nil {
		return MediaResult{}, err
	}
	result.Commit, err = r.replace(fmt.Sprintf("project: extract images %s r%d\n\nGenesis-Document: %s", id, rev.Number, id), changes)
	if err == nil {
		err = after.notify(r.root, "", changes)
	}
	return result, err
}

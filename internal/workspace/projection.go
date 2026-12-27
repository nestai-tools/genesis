package workspace

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/nestai-tools/genesis/internal/wire"
)

var projectionName = regexp.MustCompile(`^(index\.md|validation\.(json|gfb)|content\.md|extraction\.(json|gfb)|sections/[0-9]{4,}\.md)$`)

// PublishProjection commits the reviewed structure and its rendered files as a
// single change. Rebuilding an existing structure only updates the view.
func (lock *RevisionLock) PublishProjection(staging string, files map[string]string, structurePath string, structure []byte, views ProjectionFiles) error {
	r := lock.repo
	changes, err := r.projectionChanges(lock.id, staging, files)
	if err != nil {
		return err
	}
	cards, err := r.generatedChanges(filepath.Join(r.root, staging), "knowledge", views.Cards, views.PriorCards)
	if err != nil {
		return err
	}
	changes = append(changes, cards...)
	pages, err := r.generatedChanges(filepath.Join(r.root, staging), "projections", views.Next, views.Previous)
	if err != nil {
		return err
	}
	changes = append(changes, pages...)
	if structure != nil {
		return lock.saveAnalysis("structure", structurePath, structure, changes)
	}
	if r.auto && len(changes) > 0 {
		if err := r.clean(structurePath); err != nil {
			return err
		}
	}
	message := fmt.Sprintf("project: render %s r%d\n\nGenesis-Document: %s", lock.id, lock.revision, lock.id)
	_, err = r.replace(message, changes)
	return err
}

// Only files named and fingerprinted in the previous Genesis manifest belong
// to the renderer. Preserve notes and refuse to overwrite edited output.
func (r repository) projectionChanges(id, staging string, next map[string]string) ([]replacement, error) {
	base := "documents/" + id + "/"
	if err := r.checkViewDirs(id, "sections"); err != nil {
		return nil, err
	}
	var previous struct {
		Schema string `json:"schema"`
		Run    struct {
			ID string `json:"document_id"`
		} `json:"run"`
		Files map[string]string `json:"files"`
	}
	data, manifest, err := r.readViewRecord(base, "manifest")
	if err == nil {
		if wire.Decode(data, &previous) != nil || previous.Schema != "genesis.edp/v1" || previous.Run.ID != id || previous.Files == nil {
			return nil, fmt.Errorf("unrecognized %s, refusing to replace it", base+manifest)
		}
		for name := range previous.Files {
			if !projectionName.MatchString(name) {
				return nil, fmt.Errorf("unexpected file %q in %s", name, base+manifest)
			}
		}
		previous.Files[manifest] = fmt.Sprintf("%x", sha256.Sum256(data))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return r.viewChanges(base, filepath.Join(r.root, staging), next, previous.Files)
}

func (r repository) checkViewDirs(id, subdir string) error {
	for _, dir := range []string{"documents", "documents/" + id, "documents/" + id + "/" + subdir} {
		info, err := os.Lstat(filepath.Join(r.root, dir))
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("expected a directory at %s", dir)
		}
	}
	return nil
}

func (r repository) openViewFile(name string) (*os.File, error) {
	path := filepath.Join(r.root, name)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected a regular file at %s", name)
	}
	return os.Open(path)
}

func (r repository) readViewFile(name string) ([]byte, error) {
	f, err := r.openViewFile(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// Read a managed view under the same regular-file checks used for its
// replacement. Keep the physical name for ownership, deletion and Git.
func (r repository) readViewRecord(base, stem string) ([]byte, string, error) {
	name := stem + wire.Extension
	data, err := r.readViewFile(base + name)
	if errors.Is(err, fs.ErrNotExist) {
		name = stem + ".json"
		data, err = r.readViewFile(base + name)
	} else if err == nil && !wire.IsFrame(data) {
		return nil, name, fmt.Errorf("unrecognized %s, refusing to replace it", base+name)
	}
	return data, name, err
}

func (r repository) viewFileDigest(name string) (string, error) {
	f, err := r.openViewFile(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (r repository) viewChanges(base, staging string, next, previous map[string]string) ([]replacement, error) {
	var names []string
	for name := range previous {
		if _, ok := next[name]; !ok {
			names = append(names, name)
		}
	}
	for name := range next {
		if name != "index.md" && name != "manifest.gfb" && name != "manifest.json" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	// On publication make the navigation entry available after its targets.
	if _, ok := next["manifest.gfb"]; ok {
		names = append(names, "manifest.gfb", "index.md")
	} else if _, ok := next["manifest.json"]; ok {
		names = append(names, "manifest.json", "index.md")
	}
	var changes []replacement
	var existing []string
	for _, name := range names {
		want, keep := next[name]
		digest, err := r.viewFileDigest(base + name)
		if err == nil {
			if digest == want {
				continue
			}
			if previous[name] != digest {
				return nil, fmt.Errorf("preserving local file %s%s, move or restore it before retrying", base, name)
			}
			existing = append(existing, base+name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		} else if !keep {
			continue
		}
		src := ""
		if keep {
			src = filepath.Join(staging, name)
		}
		changes = append(changes, replacement{base + name, src})
	}
	if r.auto && len(existing) > 0 {
		if err := r.clean(existing...); err != nil {
			return nil, err
		}
	}
	return changes, nil
}

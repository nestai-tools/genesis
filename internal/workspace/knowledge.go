package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// LockKnowledge uses the same workspace lock as add, analysis and projection.
// Never hold it while waiting for a model or a person.
func LockKnowledge(root string) (*RevisionLock, error) {
	r, err := openRepository(root)
	if err != nil {
		return nil, err
	}
	f, err := r.lock()
	if err != nil {
		return nil, err
	}
	return &RevisionLock{File: f, repo: r}, nil
}

type ProjectionFiles struct {
	Next, Previous    map[string][]byte
	Cards, PriorCards map[string][]byte
}

func (lock *RevisionLock) SaveKnowledge(message string, files map[string][]byte) error {
	return lock.PublishKnowledge(message, files, nil, ProjectionFiles{})
}

// PublishKnowledge commits a decision and its derived views in one transaction.
func (lock *RevisionLock) PublishKnowledge(message string, files, previous map[string][]byte, views ProjectionFiles) error {
	r := lock.repo
	tmp, err := os.MkdirTemp(filepath.Join(r.root, ".genesis"), "knowledge-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	edits, err := r.generatedChanges(tmp, "knowledge", files, previous)
	if err != nil {
		return err
	}
	pages, err := r.generatedChanges(tmp, "projections", views.Next, views.Previous)
	if err != nil {
		return err
	}
	_, err = r.replace(message, append(edits, pages...))
	return err
}

// Only files in the prior manifest may be retired. Keep staged user changes
// outside the transaction and reject replacements through symbolic links.
func (r repository) generatedChanges(tmp, scope string, files, previous map[string][]byte) ([]replacement, error) {
	for path := range previous {
		if _, ok := files[path]; !ok {
			files[path] = nil
		}
	}
	var paths []string
	for path := range files {
		if !strings.HasPrefix(path, scope+"/") || !filepath.IsLocal(path) || filepath.ToSlash(filepath.Clean(path)) != path {
			return nil, fmt.Errorf("invalid knowledge path %q", path)
		}
		paths = append(paths, path)
	}
	slices.Sort(paths)
	var changes []replacement
	var check []string
	for i, path := range paths {
		for parent := filepath.Dir(path); parent != "."; parent = filepath.Dir(parent) {
			info, err := os.Lstat(filepath.Join(r.root, parent))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
			if err == nil && !info.IsDir() {
				return nil, fmt.Errorf("expected directory at %s", parent)
			}
		}
		dest := filepath.Join(r.root, path)
		want, managed := previous[path]
		view := scope == "projections"
		if files[path] == nil && !managed {
			return nil, fmt.Errorf("cannot remove unmanaged file %s", path)
		}
		if info, err := os.Lstat(dest); err == nil {
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("expected a regular file at %s", path)
			}
			old, err := os.ReadFile(dest)
			if err != nil {
				return nil, err
			}
			if managed && !bytes.Equal(want, old) {
				return nil, fmt.Errorf("modified knowledge file %s", path)
			}
			if files[path] != nil && bytes.Equal(files[path], old) {
				continue
			}
			if !managed && path != "knowledge/index.md" && (previous != nil || !strings.HasPrefix(path, "knowledge/artifacts/")) {
				return nil, fmt.Errorf("conflicting knowledge file %s", path)
			}
			if !view || r.auto {
				check = append(check, path)
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		} else if managed {
			return nil, fmt.Errorf("missing knowledge file %s", path)
		} else if !view {
			check = append(check, path)
		}
		staged := ""
		if files[path] != nil {
			staged = filepath.Join(tmp, scope+fmt.Sprint(i))
			if err := os.WriteFile(staged, files[path], 0600); err != nil {
				return nil, err
			}
		}
		changes = append(changes, replacement{path, staged})
	}
	if len(check) > 0 {
		if err := r.clean(check...); err != nil {
			return nil, err
		}
	}

	return changes, nil
}

// SaveSchemas uses the workspace transaction and the same ownership checks
// as generated knowledge. Only paths previously emitted by Genesis may change.
func (lock *RevisionLock) SaveSchemas(message string, files, previous, knowledge map[string][]byte) error {
	r := lock.repo
	tmp, err := os.MkdirTemp(filepath.Join(r.root, ".genesis"), "schemas-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	edits, err := r.generatedChanges(tmp, "schemas", files, previous)
	if err != nil {
		return err
	}
	extra, err := r.generatedChanges(tmp, "knowledge", knowledge, nil)
	if err != nil {
		return err
	}
	if len(edits)+len(extra) == 0 {
		return nil
	}
	_, err = r.replace(message, append(edits, extra...))
	return err
}

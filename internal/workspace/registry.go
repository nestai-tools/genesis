package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

const registryVersion = 1

type Registration struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type RegisteredWorkspace struct {
	Registration
	Available bool `json:"available"`
}

type registry struct {
	Version    int               `json:"version"`
	Workspaces map[string]string `json:"workspaces"`
}

func Register(directory, name string) (Registration, error) {
	root, err := filepath.Abs(directory)
	if err != nil {
		return Registration{}, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return Registration{}, err
	}
	if err := readConfig(filepath.Join(root, configFile)); err != nil {
		return Registration{}, err
	}

	path, lock, err := lockRegistry()
	if err != nil {
		return Registration{}, err
	}
	defer lock.Close()
	entries, err := readRegistry(path)
	if err != nil {
		return Registration{}, err
	}

	previous := ""
	for alias, registeredRoot := range entries.Workspaces {
		if registeredRoot == root {
			previous = alias
			break
		}
	}
	if name == "" {
		if previous != "" {
			return Registration{Name: previous, Path: root}, nil
		}
		name = filepath.Base(root)
	}
	if strings.TrimSpace(name) == "" || strings.ContainsFunc(name, unicode.IsControl) {
		return Registration{}, errors.New("workspace name must contain text and cannot contain control characters")
	}
	if name == previous {
		return Registration{Name: name, Path: root}, nil
	}
	if other, ok := entries.Workspaces[name]; ok {
		return Registration{}, fmt.Errorf("workspace name %q is already registered for %s; choose another name with --name", name, other)
	}
	delete(entries.Workspaces, previous)
	entries.Workspaces[name] = root
	if err := writeJSON(path, entries); err != nil {
		return Registration{}, err
	}
	return Registration{Name: name, Path: root}, nil
}

func Unregister(name string) error {
	path, lock, err := lockRegistry()
	if err != nil {
		return err
	}
	defer lock.Close()
	entries, err := readRegistry(path)
	if err != nil {
		return err
	}
	if _, ok := entries.Workspaces[name]; !ok {
		return fmt.Errorf("workspace %q is not registered", name)
	}
	delete(entries.Workspaces, name)
	return writeJSON(path, entries)
}

func ListRegistered(includeUnavailable bool) ([]RegisteredWorkspace, error) {
	entries, err := loadRegistry()
	if err != nil {
		return nil, err
	}
	workspaces := make([]RegisteredWorkspace, 0, len(entries.Workspaces))
	for _, name := range slices.Sorted(maps.Keys(entries.Workspaces)) {
		root := entries.Workspaces[name]
		available := readConfig(filepath.Join(root, configFile)) == nil
		if available || includeUnavailable {
			workspaces = append(workspaces, RegisteredWorkspace{
				Registration: Registration{Name: name, Path: root},
				Available:    available,
			})
		}
	}
	return workspaces, nil
}

func Resolve(name string) (string, error) {
	if name == "" {
		return findRoot()
	}
	entries, err := loadRegistry()
	if err != nil {
		return "", err
	}
	root, ok := entries.Workspaces[name]
	if !ok {
		return "", fmt.Errorf("workspace %q is not registered; see genesis list --workspaces", name)
	}
	if err := readConfig(filepath.Join(root, configFile)); err != nil {
		return "", fmt.Errorf("workspace %q is unavailable: %w", name, err)
	}
	return root, nil
}

func findRoot() (string, error) {
	directory, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		err := readConfig(filepath.Join(directory, configFile))
		if !errors.Is(err, fs.ErrNotExist) {
			return directory, err
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return "", errors.New("no Genesis workspace found; use --workspace or run genesis init")
		}
		directory = parent
	}
}

func registryPath() (string, error) {
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "genesis", "workspaces.json"), nil
}

func lockRegistry() (string, *os.File, error) {
	path, err := registryPath()
	if err != nil {
		return "", nil, err
	}
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", nil, err
	}
	lock, err := lockFile(filepath.Join(directory, "workspaces.lock"))
	return path, lock, err
}

func loadRegistry() (registry, error) {
	path, err := registryPath()
	if err != nil {
		return registry{}, err
	}
	return readRegistry(path)
}

func readRegistry(path string) (registry, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return registry{Version: registryVersion, Workspaces: make(map[string]string)}, nil
	}
	if err != nil {
		return registry{}, err
	}
	var entries registry
	if err := json.Unmarshal(data, &entries); err != nil {
		return registry{}, fmt.Errorf("read %s: %w", path, err)
	}
	if entries.Version != registryVersion || entries.Workspaces == nil {
		return registry{}, fmt.Errorf("%s: invalid or unsupported workspace registry", path)
	}
	for name, directory := range entries.Workspaces {
		if name == "" || !filepath.IsAbs(directory) {
			return registry{}, fmt.Errorf("%s: invalid registration for %q", path, name)
		}
	}
	return entries, nil
}

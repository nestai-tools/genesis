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
	"time"
	"unicode"

	"github.com/google/uuid"
)

const registryVersion = 2

type Registration struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	InstanceID  string `json:"instance_id,omitempty"`
	Space       string `json:"index_space,omitempty"`
}

type RegisterOptions struct{ Move, Copy bool }

type RegisteredWorkspace struct {
	Registration
	Available    bool      `json:"available"`
	Status       string    `json:"status"`
	LastSeen     time.Time `json:"last_seen,omitzero"`
	MissingSince time.Time `json:"missing_since,omitzero"`
	Generation   string    `json:"generation,omitempty"`
	Nodes        int       `json:"nodes"`
	Entries      int       `json:"search_entries"`
}

type registryEntry struct {
	RegisteredWorkspace
	Key      string `json:"directory_key,omitempty"`
	Replaced bool   `json:"replaced,omitempty"`
}

// Detached installations still have a local receipt and may be used directly
// by path. Retain their references independently of the visible alias list.
type registry struct {
	Version    int                      `json:"version"`
	Workspaces map[string]registryEntry `json:"workspaces"`
	Detached   map[string]registryEntry `json:"detached,omitempty"`
	Unused     map[string]time.Time     `json:"unused_since,omitempty"`
}

func (r registry) records() []registryEntry {
	return append(slices.Collect(maps.Values(r.Workspaces)), slices.Collect(maps.Values(r.Detached))...)
}

func (r registry) byPath(root string) (string, registryEntry) {
	for _, e := range r.records() {
		if e.Path == root && !e.Replaced {
			return e.Name, e
		}
	}
	return "", registryEntry{}
}

func (r registry) uses(space string) bool {
	for _, e := range r.records() {
		if e.Space == space {
			return true
		}
	}
	return false
}

func (r *registry) put(e registryEntry) {
	if e.Name != "" {
		r.Workspaces[e.Name] = e
		delete(r.Detached, e.InstanceID)
		return
	}
	if r.Detached == nil {
		r.Detached = map[string]registryEntry{}
	}
	r.Detached[e.InstanceID] = e
}

func (e registryEntry) check() error {
	if e.Replaced {
		return os.ErrNotExist
	}
	id, err := projectID(filepath.Join(e.Path, configFile))
	if err != nil {
		return err
	}
	if e.InstanceID == "" {
		return nil
	} // v1 entry awaiting migration
	m, err := readMarker(e.Path)
	if err != nil {
		return err
	}
	if id != e.WorkspaceID || m.Project != id || m.ID != e.InstanceID {
		return fmt.Errorf("workspace identity conflict at %s; check the folder before registering it", e.Path)
	}
	return nil
}

func Register(directory, name string) (Registration, error) {
	return RegisterWithOptions(directory, name, RegisterOptions{})
}

func RegisterWithOptions(directory, name string, opt RegisterOptions) (Registration, error) {
	return register(directory, name, opt, false)
}

func register(directory, name string, opt RegisterOptions, detached bool) (Registration, error) {
	var zero Registration
	if opt.Copy && opt.Move {
		return zero, errors.New("--copy and --move are mutually exclusive")
	}
	if name != "" && (strings.TrimSpace(name) == "" || strings.ContainsFunc(name, unicode.IsControl)) {
		return zero, errors.New("invalid workspace name")
	}
	root, err := canonical(directory)
	if err != nil {
		return zero, err
	}
	id, err := projectID(filepath.Join(root, configFile))
	if err != nil {
		return zero, err
	}
	if id == "" {
		// Upgrade legacy workspaces without refreshing installed skills.
		r, err := openRepository(root)
		if err != nil {
			return zero, err
		}
		lock, err := r.lock()
		if err != nil {
			return zero, err
		}
		id, err = r.ensureProjectID()
		lock.Close()
		if err != nil {
			return zero, err
		}
	}

	path, lock, err := lockRegistry()
	if err != nil {
		return zero, err
	}
	defer lock.Close()
	entries, err := readRegistry(path)
	if err != nil {
		return zero, err
	}
	m, err := readMarker(root)
	if err != nil {
		return zero, err
	}
	key := directoryKey(root)
	previous, e := entries.byPath(root)
	if name != "" {
		if other, ok := entries.Workspaces[name]; ok && other.Path != root && (other.WorkspaceID != id || opt.Copy) {
			return zero, fmt.Errorf("workspace name %q is already registered for %s; choose another name with --name", name, other.Path)
		}
	}
	if e.InstanceID != "" && (e.WorkspaceID != id || (m.ID != "" && (m.ID != e.InstanceID || m.Project != id)) || (m.ID == "" && key != e.Key)) {
		if previous != "" {
			return zero, fmt.Errorf("workspace identity conflict at %s; verify and unregister alias %q before replacing it", root, previous)
		}
		// A detached instance no longer owns this path. Keep its references
		// for the missing-folder grace period without blocking a new owner.
		e.Replaced = true
		e.observe(time.Now().UTC(), false)
		entries.put(e)
		e = registryEntry{}
	}
	if e.InstanceID != "" {
		if opt.Copy {
			return zero, errors.New("cannot fork an already registered directory in place")
		}
	} else if !opt.Copy {
		// Only a matching marker, a missing old directory and the same
		// filesystem identity justify treating this as a rename automatically.
		var candidates []registryEntry
		for _, old := range entries.records() {
			if old.WorkspaceID != id || old.Path == root && !old.Replaced {
				continue
			}
			if opt.Move && name != "" && old.Name != name {
				continue
			}
			if m.ID != "" && old.InstanceID != m.ID {
				continue
			}
			if m.ID == "" && !opt.Move {
				continue
			}
			_, statErr := os.Stat(old.Path)
			if statErr == nil && !old.Replaced {
				continue
			}
			if !old.Replaced && !os.IsNotExist(statErr) {
				return zero, fmt.Errorf("cannot verify original location: %w", statErr)
			}
			if !opt.Move && (key == "" || key != old.Key) {
				return zero, fmt.Errorf("ambiguous location for %s; use workspace register --move or --copy", old.Path)
			}
			candidates = append(candidates, old)
		}
		if len(candidates) > 1 || opt.Move && len(candidates) != 1 {
			return zero, errors.New("--move requires one matching missing original; use --name to select it")
		}
		if len(candidates) == 1 {
			e = candidates[0]
			previous = e.Name
		}
	}
	newInstance := e.InstanceID == ""
	if newInstance {
		e.InstanceID = uuid.NewString()
		e.WorkspaceID = id
		// The first local instance allocates the namespace. Other installations
		// of the same Git project cannot accidentally retire this user's data.
		e.Space = e.InstanceID
		for _, peer := range entries.records() {
			if peer.WorkspaceID == id {
				e.Space = peer.Space
				break
			}
		}
		// Keep the pre-UUID database namespace when upgrading in place.
		legacy := legacySpace(root)
		if e.Space == e.InstanceID && m.ID == "" && !entries.uses(legacy) {
			if receipt, err := readReceipt(root); err == nil && receipt.Space == legacy && receipt.Generation != "" {
				e.Space = legacy
			}
		}
	}
	if name == "" {
		name = previous
	}
	if name == "" && !detached {
		base := filepath.Base(root)
		name = base
		if old, ok := entries.Workspaces[name]; ok && old.WorkspaceID == id && old.Path != root {
			name = base + "-copy"
			for i := 2; entries.Workspaces[name].Name != ""; i++ {
				name = fmt.Sprintf("%s-copy-%d", base, i)
			}
		}
	}
	if name != "" {
		if strings.TrimSpace(name) == "" || strings.ContainsFunc(name, unicode.IsControl) {
			return zero, errors.New("invalid workspace name")
		}
		if other, ok := entries.Workspaces[name]; ok && name != previous {
			return zero, fmt.Errorf("workspace name %q is already registered for %s; choose another name with --name", name, other.Path)
		}
	}
	e.Name, e.Path, e.Key, e.Replaced = name, root, key, false
	want := marker{id, e.InstanceID}
	if m != want {
		if err := saveMarker(root, want); err != nil {
			return zero, err
		}
	}
	if err := e.check(); err != nil {
		return zero, err
	}
	if newInstance && m.ID == "" {
		if err := entries.attachMatching(e); err != nil {
			return zero, err
		}
	}
	e.observe(time.Now().UTC(), false)
	delete(entries.Workspaces, previous)
	entries.put(e)
	if err := writeJSON(path, entries); err != nil {
		return zero, err
	}
	return e.Registration, nil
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
	e, ok := entries.Workspaces[name]
	if !ok {
		return fmt.Errorf("workspace %q is not registered", name)
	}
	delete(entries.Workspaces, name)
	if e.InstanceID != "" {
		e.Name = ""
		entries.put(e)
	}
	return writeJSON(path, entries)
}

func ListRegistered(includeUnavailable bool) ([]RegisteredWorkspace, error) {
	// Listing must still work when the user registry is read-only.
	path, lock, lockErr := lockRegistry()
	if lockErr == nil {
		defer lock.Close()
	}
	entries, err := loadRegistry()
	if err != nil {
		return nil, err
	}
	changed := false
	out := []RegisteredWorkspace{}
	now := time.Now().UTC()
	for _, name := range slices.Sorted(maps.Keys(entries.Workspaces)) {
		prev := entries.Workspaces[name]
		e := prev
		e.observe(now, true)
		if e.Status != prev.Status || e.Generation != prev.Generation || !e.MissingSince.Equal(prev.MissingSince) || e.LastSeen.Sub(prev.LastSeen) > time.Minute {
			entries.put(e)
			changed = true
		}
		if e.Available || includeUnavailable {
			out = append(out, e.RegisteredWorkspace)
		}
	}
	if changed && lockErr == nil {
		if err := writeJSON(path, entries); err != nil && !os.IsPermission(err) {
			return nil, err
		}
	}
	return out, nil
}

func Resolve(name string) (string, error) {
	if name == "" {
		return findRoot()
	}
	entries, err := loadRegistry()
	if err != nil {
		return "", err
	}
	e, ok := entries.Workspaces[name]
	if !ok {
		return "", fmt.Errorf("workspace %q is not registered; see genesis list --workspaces", name)
	}
	if err := e.check(); err != nil {
		return "", fmt.Errorf("workspace %q is unavailable: %w", name, err)
	}
	return e.Path, nil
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
	entries := registry{Version: registryVersion, Workspaces: map[string]registryEntry{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return entries, nil
	}
	if err != nil {
		return registry{}, err
	}
	var header struct{ Version int }
	if err := json.Unmarshal(data, &header); err != nil {
		return registry{}, err
	}
	switch header.Version {
	case 1:
		var old struct{ Workspaces map[string]string }
		if err := json.Unmarshal(data, &old); err != nil || old.Workspaces == nil {
			return registry{}, fmt.Errorf("%s: invalid legacy registry", path)
		}
		for name, dir := range old.Workspaces {
			if name == "" {
				return registry{}, fmt.Errorf("%s: empty legacy alias", path)
			}
			var e registryEntry
			e.Name, e.Path = name, dir
			entries.put(e)
		}
	case registryVersion:
		if err := json.Unmarshal(data, &entries); err != nil || entries.Workspaces == nil {
			return registry{}, fmt.Errorf("%s: invalid registry", path)
		}
	default:
		return registry{}, fmt.Errorf("%s: unsupported workspace registry", path)
	}
	for name, e := range entries.Workspaces {
		if name == "" || name != e.Name || e.Replaced {
			return registry{}, fmt.Errorf("%s: invalid alias %q", path, name)
		}
	}
	for id, e := range entries.Detached {
		if id == "" || id != e.InstanceID || e.Name != "" {
			return registry{}, fmt.Errorf("%s: invalid detached instance", path)
		}
	}
	paths, ids, owners := map[string]bool{}, map[string]bool{}, map[string]string{}
	for _, e := range entries.records() {
		if !filepath.IsAbs(e.Path) || paths[e.Path] && !e.Replaced {
			return registry{}, fmt.Errorf("%s: invalid or duplicate path %q", path, e.Path)
		}
		if !e.Replaced {
			paths[e.Path] = true
		}
		if e.InstanceID == "" && e.WorkspaceID == "" && e.Space == "" {
			continue
		}
		if !validUUID(e.InstanceID) || !validUUID(e.WorkspaceID) || ids[e.InstanceID] || e.Space == "" ||
			owners[e.Space] != "" && owners[e.Space] != e.WorkspaceID {
			return registry{}, fmt.Errorf("%s: invalid identity at %s", path, e.Path)
		}
		ids[e.InstanceID] = true
		owners[e.Space] = e.WorkspaceID
	}
	return entries, nil
}

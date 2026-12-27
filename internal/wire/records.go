package wire

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Decode accepts existing JSON workspaces and provider responses at their
// boundaries. A GNS1 frame is never passed through encoding/json.
func Decode(data []byte, dst any) error {
	if IsFrame(data) {
		return Unmarshal(data, dst)
	}
	return json.Unmarshal(data, dst)
}

// FromJSON is the one-way import at the model and legacy archive boundary.
// Marshal validates a single complete value and preserves integer precision.
func FromJSON(data []byte) ([]byte, error) { return Marshal(json.RawMessage(data)) }

// SchemaValue exposes native values to a JSON Schema validator without a
// marshal/reparse cycle. NewRawLoader requires json.Number for all numbers.
func SchemaValue(data []byte) (any, error) {
	var value Element
	if err := Unmarshal(data, &value); err != nil {
		return nil, err
	}
	return value.SchemaValue()
}

const Extension = ".gfb"

// Only a missing native file permits a legacy read. Keep bytes and checksums
// from immutable historical revisions intact. Never merge two editions.
func legacy(name string) string { return strings.TrimSuffix(name, Extension) + ".json" }
func Read(dir *os.Root, name string) ([]byte, error) {
	raw, err := dir.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) && strings.HasSuffix(name, Extension) {
		if _, e := dir.Lstat(name); errors.Is(e, fs.ErrNotExist) {
			return dir.ReadFile(legacy(name))
		}
	}
	if err == nil && strings.HasSuffix(name, Extension) && !IsFrame(raw) {
		return nil, fmt.Errorf("%s: %w", name, errInvalid)
	}
	return raw, err
}

// Physical names must be used for ownership checks and the retirement
// side of a transaction. Read handles fallback only on a missing native key.
func PriorName(name string, data []byte) string {
	if strings.HasSuffix(name, Extension) && !IsFrame(data) {
		return legacy(name)
	}
	return name
}

func ReadFile(name string) ([]byte, error) {
	dir, err := os.OpenRoot(filepath.Dir(name))
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return Read(dir, filepath.Base(name))
}

func Stat(dir *os.Root, name string) (fs.FileInfo, error) {
	st, err := dir.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) && strings.HasSuffix(name, Extension) {
		return dir.Lstat(legacy(name))
	}
	return st, err
}

// Records lists the exact filenames in one record directory. Prefer a
// native record even if it is corrupt. Returning physical names saves two
// failing syscalls for every immutable v1 record on large workspaces.
func Records(dir *os.Root, folder string) ([]string, error) {
	entries, err := fs.ReadDir(dir.FS(), folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	byID := make(map[string]string, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		ext := filepath.Ext(name)
		if ext != Extension && ext != ".json" {
			continue
		}
		id := strings.TrimSuffix(name, ext)
		if ext == Extension || byID[id] == "" {
			byID[id] = folder + "/" + name
		}
	}
	names := make([]string, 0, len(byID))
	for _, name := range byID {
		names = append(names, name)
	}
	slices.Sort(names)
	return names, nil
}

// Glob returns logical native names, including keys known only in a v1
// archive. Call Read for the matching bytes, so checksums keep their meaning.
func Glob(dir *os.Root, pattern string) ([]string, error) {
	matches, err := fs.Glob(dir.FS(), pattern)
	if err != nil || !strings.HasSuffix(pattern, Extension) {
		return matches, err
	}
	old, err := fs.Glob(dir.FS(), legacy(pattern))
	if err != nil {
		return nil, err
	}
	for _, name := range old {
		matches = append(matches, strings.TrimSuffix(name, ".json")+Extension)
	}
	slices.Sort(matches)
	return slices.Compact(matches), nil
}

// Frame returns a native checkpoint. This is called after domain validation.
// Model responses are imported only on a cache miss, never on a cache hit.
func Frame(data []byte) ([]byte, error) {
	if IsFrame(data) {
		var e Element
		if err := Unmarshal(data, &e); err != nil {
			return nil, err
		}
		return data, nil
	}
	return FromJSON(data)
}

// Parts separates a parallel submission without turning its children into
// JSON. Each returned record can be validated independently.
func Parts(data []byte) ([][]byte, error) {
	if !IsFrame(data) {
		var parts []json.RawMessage
		if err := json.Unmarshal(data, &parts); err != nil {
			return nil, err
		}
		out := make([][]byte, len(parts))
		for i := range parts {
			out[i] = parts[i]
		}
		return out, nil
	}
	var parts []any
	if err := Unmarshal(data, &parts); err != nil {
		return nil, err
	}
	out := make([][]byte, len(parts))
	for i, v := range parts {
		raw, err := Marshal(v)
		if err != nil {
			return nil, err
		}
		out[i] = raw
	}
	return out, nil
}

// RemoveRecord clears both editions of an explicitly retired local cache.
// Delete the legacy entry first to avoid reviving it after a failed removal.
func RemoveRecord(dir *os.Root, name string) error {
	if strings.HasSuffix(name, Extension) {
		if err := dir.Remove(legacy(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return dir.Remove(name)
}

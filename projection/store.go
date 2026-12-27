package projection

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"strings"

	"github.com/google/uuid"
	"github.com/nestai-tools/genesis/internal/platform"
	"github.com/nestai-tools/genesis/internal/wire"
)

const releaseSchema = "genesis.release/v2"
const legacyReleaseSchema = "genesis.release/v1"
const storage = "projections/runtime/"

var ErrUnpublished = errors.New("projection has no published generation")

// Published pins a single generation. A subsequent publication cannot change
// its files or adapter receipts. Callers must never mix separate opens.
type Published struct {
	Release
	Files Files
}

func (s Release) Directory() string { return storage + s.Target + "/sets/" + s.Generation }
func (s Release) Explain(name string) (Step, error) {
	for _, step := range s.Steps {
		if _, ok := step.Outputs[name]; ok {
			return step, nil
		}
	}
	return Step{}, fmt.Errorf("unknown published output %q", name)
}

func OpenRelease(root, target string) (Published, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return Published{}, err
	}
	defer dir.Close()
	return openRelease(dir, target, true)
}

// ReadRelease checks the pointer without opening the data files. This is
// also useful for recovery when a published file has been deleted locally.
func ReadRelease(dir *os.Root, target string) (Release, error) {
	pub, err := openRelease(dir, target, false)
	return pub.Release, err
}

func openRelease(dir *os.Root, target string, load bool) (Published, error) {
	var empty Published
	if !validID.MatchString(target) {
		return empty, fmt.Errorf("invalid projection %q", target)
	}
	raw, err := wire.Read(dir, storage+target+"/current.gfb")
	if errors.Is(err, fs.ErrNotExist) {
		return empty, ErrUnpublished
	}
	if err != nil {
		return empty, err
	}
	var s Release
	if wire.Decode(raw, &s) != nil || s.Target != target {
		return empty, errors.New("invalid projection release")
	}
	return openManifest(dir, s, load)
}

// OpenPinned reads the files of an earlier publication without consulting current.gfb.
func OpenPinned(root string, s Release) (Published, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return Published{}, err
	}
	defer dir.Close()
	return openManifest(dir, s, true)
}

func openManifest(dir *os.Root, s Release, load bool) (Published, error) {
	var empty Published
	if !validID.MatchString(s.Target) || (s.Schema != releaseSchema && s.Schema != legacyReleaseSchema) || s.Steps[s.Target].Definition.ID != s.Target || uuid.Validate(s.Generation) != nil || s.Commit == "" || s.Snapshot == "" {
		return empty, errors.New("invalid projection release")
	}
	sum := s.Checksum
	s.Checksum = ""
	expected := fingerprint(s)
	if s.Schema == legacyReleaseSchema {
		data, err := json.Marshal(s)
		if err != nil {
			return empty, err
		}
		expected = Hash(data)
	}
	if sum != expected {
		return empty, errors.New("projection manifest checksum mismatch")
	}
	s.Checksum = sum
	out := Published{Release: s, Files: Files{}}
	if !load {
		return out, nil
	}
	for id, step := range s.Steps {
		if id != step.Definition.ID || len(step.Outputs) == 0 {
			return empty, errors.New("invalid release step")
		}
		files := Files{}
		for name := range step.Outputs {
			if !validOutput.MatchString(name) || out.Files[name] != "" {
				return empty, fmt.Errorf("invalid release path %q", name)
			}
			data, err := dir.ReadFile(s.Directory() + "/" + name)
			if err != nil {
				return empty, err
			}
			files[name] = string(data)
		}
		if err := step.check(files); err != nil {
			return empty, err
		}
		maps.Copy(out.Files, files)
	}
	return out, nil
}

// Reject symlinks even when they stay within a workspace. A generated path
// must not redirect a pointer swap into a source or user-maintained directory.
func ensureDirs(dir *os.Root, name string) error {
	p := ""
	for _, part := range strings.Split(name, "/") {
		p = path.Join(p, part)
		if err := dir.Mkdir(p, 0700); err == nil {
			if err := syncFolder(dir, path.Dir(p)); err != nil {
				return err
			}
		} else if !errors.Is(err, fs.ErrExist) {
			return err
		}
		st, err := dir.Lstat(p)
		if err != nil {
			return err
		}
		if !st.IsDir() {
			return fmt.Errorf("expected directory at %s", p)
		}
	}
	return nil
}

func syncFolder(dir *os.Root, name string) error {
	f, err := dir.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return platform.SyncFolder(f)
}

// An interrupted write never truncates the previous checkpoint or pointer.
func writeAtomic(dir *os.Root, name string, raw []byte) error {
	base := path.Dir(name)
	tmp := base + "/.tmp-" + rand.Text()
	f, err := dir.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer dir.Remove(tmp)
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = dir.Rename(tmp, name); err != nil {
		return err
	}
	return syncFolder(dir, base)
}

func lockStore(dir *os.Root, target string) (*os.File, error) {
	if err := ensureDirs(dir, storage+target+"/cache"); err != nil {
		return nil, err
	}
	// Generated generations are local. Only exclude this reserved subtree.
	ignore := storage + ".gitignore"
	if _, err := dir.Lstat(ignore); errors.Is(err, fs.ErrNotExist) {
		f, err := dir.OpenFile(ignore, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			_, err = f.WriteString("/.gitignore\n/*/cache/\n/*/sets/\n/*/build.lock\n/*/current.json\n/*/current.gfb\n/*/.tmp-*\n")
			if err = errors.Join(err, f.Close()); err != nil {
				return nil, err
			}
		} else if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	lockName := storage + target + "/build.lock"
	if st, err := dir.Lstat(lockName); err == nil && !st.Mode().IsRegular() {
		return nil, errors.New("invalid build lock")
	}
	f, err := dir.OpenFile(lockName, os.O_CREATE|os.O_RDWR|platform.NoFollow, 0600)
	if err != nil {
		return nil, err
	}
	if err = platform.Lock(f, true, true); err != nil {
		f.Close()
		return nil, fmt.Errorf("another build owns %q: %w", target, err)
	}
	return f, nil
}

type checkpoint struct {
	Key      string   `json:"key"`
	Checksum string   `json:"checksum"`
	Files    Files    `json:"files,omitempty"`
	Receipt  *Receipt `json:"receipt,omitempty"`
}

type storedCheckpoint struct {
	Key      string     `json:"key"`
	Checksum string     `json:"checksum"`
	Files    wire.Blobs `json:"files,omitempty"`
	Receipt  *Receipt   `json:"receipt,omitempty"`
}

func restore(dir *os.Root, name, key string) checkpoint {
	var c storedCheckpoint
	data, err := wire.Read(dir, name)
	if err != nil || wire.Decode(data, &c) != nil || c.Key != key || c.Checksum != fingerprint([]any{c.Key, c.Files, c.Receipt}) {
		return checkpoint{}
	}
	return checkpoint{Key: c.Key, Checksum: c.Checksum, Files: c.Files.Strings(), Receipt: c.Receipt}
}
func save(dir *os.Root, name string, value checkpoint) error {
	c := storedCheckpoint{Key: value.Key, Files: wire.FileBytes(value.Files), Receipt: value.Receipt}
	c.Checksum = fingerprint([]any{c.Key, c.Files, c.Receipt})
	raw, err := wire.Marshal(c)
	if err != nil {
		return err
	}
	return writeAtomic(dir, name, raw)
}

// SaveFeedback keeps advisory proposals and audits outside the live release.
// The digest and UUID are generated by the host, never by model output.
func SaveFeedback(root, target, name string, raw []byte) (string, error) {
	frame, err := wire.Frame(raw)
	if !ValidName(target) || !ValidName(name) || err != nil {
		return "", errors.New("invalid projection feedback")
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	lock, err := lockStore(dir, target)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	base := storage + target + "/feedback"
	if err := ensureDirs(dir, base); err != nil {
		return "", err
	}
	if err := writeAtomic(dir, base+"/.gitignore", []byte("*\n")); err != nil {
		return "", err
	}
	path := base + "/" + name + ".gfb"
	return path, writeAtomic(dir, path, frame)
}

// A generation is never updated in place. Only immutable regular outputs
// created by the runtime are eligible for linking. A filesystem without
// hard links, a writable legacy file or an edited file needs a fresh copy.
func stageFiles(dir *os.Root, s Release, files Files, prev Published, immutable map[string]bool) (int, error) {
	base := s.Directory()
	if err := ensureDirs(dir, path.Dir(base)); err != nil {
		return 0, err
	}
	if err := dir.Mkdir(base, 0700); err != nil {
		return 0, err
	}
	shared := 0
	for name, body := range files {
		dest := base + "/" + name
		if err := ensureDirs(dir, path.Dir(dest)); err != nil {
			return 0, err
		}
		linked := false
		if prev.Files[name] == body {
			old := prev.Directory() + "/" + name
			if st, err := dir.Lstat(old); err == nil && st.Mode().IsRegular() && st.Mode().Perm() == 0400 {
				linked = dir.Link(old, dest) == nil
			}
		}
		if linked {
			shared++
			if err := syncFolder(dir, path.Dir(dest)); err != nil {
				return 0, err
			}
		} else {
			mode := fs.FileMode(0600)
			if immutable[name] || prev.Files[name] == body {
				mode = 0400
			}
			f, err := dir.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_EXCL, mode)
			if err != nil {
				return 0, err
			}
			if _, err = f.WriteString(body); err == nil {
				err = f.Sync()
			}
			if err = errors.Join(err, f.Close()); err != nil {
				return 0, err
			}
			if err := syncFolder(dir, path.Dir(dest)); err != nil {
				return 0, err
			}
		}
		data, err := dir.ReadFile(dest)
		if err != nil {
			return 0, err
		}
		if !bytes.Equal(data, []byte(body)) {
			return 0, fmt.Errorf("staged output %s changed", name)
		}
	}
	if err := syncFolder(dir, base); err != nil {
		return 0, err
	}
	return shared, syncFolder(dir, path.Dir(base))
}

// TrackRelease opts one embedded projection into versioning. The ignore
// rules for other targets, caches and temporary files remain untouched.
func TrackRelease(root, target string) error {
	if !ValidName(target) {
		return errors.New("invalid projection name")
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	base := storage + target
	if err := ensureDirs(dir, base); err != nil {
		return err
	}
	for name, body := range map[string]string{
		".gitignore":     "!/current.json\n!/current.gfb\n!/sets/\n/cache/\n/build.lock\n/.tmp-*\n",
		".gitattributes": "/current.json -text\n/current.gfb -text\n/sets/** -text\n",
	} {
		f, err := dir.OpenFile(base+"/"+name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.WriteString(body)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	return nil
}

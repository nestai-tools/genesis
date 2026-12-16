package workspace

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/google/uuid"
)

const markerFile = ".genesis/instance.json"

type marker struct {
	Project string `json:"workspace_id"`
	ID      string `json:"instance_id"`
}

func validUUID(id string) bool {
	u, err := uuid.Parse(id)
	return err == nil && u != uuid.Nil && u.String() == id
}

func readMarker(root string) (marker, error) {
	var m marker
	dir, err := os.OpenRoot(root)
	if err != nil {
		return m, err
	}
	defer dir.Close()
	data, err := dir.ReadFile(markerFile)
	if os.IsNotExist(err) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	if json.Unmarshal(data, &m) != nil || !validUUID(m.Project) || !validUUID(m.ID) {
		return marker{}, fmt.Errorf("invalid %s in %s", markerFile, root)
	}
	return m, nil
}

func saveMarker(root string, m marker) error {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := dir.MkdirAll(".genesis", 0700); err != nil {
		return err
	}
	if err := Publish(dir, ".genesis/.gitignore", []byte("*\n"), true); err != nil && !os.IsExist(err) {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return Publish(dir, markerFile, append(data, '\n'), false)
}

// Called under the repository publication lock. Preserve unknown settings,
// including numbers whose precision would be lost decoding into interface{}.
func (r repository) ensureProjectID() (string, error) {
	path := filepath.Join(r.root, configFile)
	id, err := projectID(path)
	if err != nil || id != "" {
		return id, err
	}
	m, err := readMarker(r.root)
	if err != nil {
		return "", err
	}
	id = m.Project
	if id == "" {
		id = uuid.NewString()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var top, fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return "", err
	}
	if err := json.Unmarshal(top["workspace"], &fields); err != nil {
		return "", err
	}
	fields["id"], _ = json.Marshal(id)
	top["workspace"], err = json.Marshal(fields)
	if err != nil {
		return "", err
	}
	updated, err := json.MarshalIndent(top, "", "  ")
	if err != nil {
		return "", err
	}
	// A user may already have edited or staged the config. In that case
	// leave the new UUID in the working tree for their own commit.
	if r.auto {
		dirty, err := r.git("status", "--porcelain", "--ignored=matching", "--", configFile)
		if err != nil {
			return "", err
		}
		if len(dirty) > 0 {
			r.auto = false
		}
	}
	f, err := os.CreateTemp(filepath.Join(r.root, ".genesis"), "identity-")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(updated, '\n'))
	if err = errors.Join(err, f.Close()); err != nil {
		return "", err
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !bytes.Equal(current, data) {
		return "", errors.New("workspace configuration changed during migration")
	}
	_, err = r.replace("workspace: assign persistent project UUID", []replacement{{configFile, f.Name()}})
	return id, err
}

func canonical(directory string) (string, error) {
	root, err := filepath.Abs(directory)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(root)
}

// An inode is only a move hint together with the local UUID and a missing
// prior location. It is never a database key or a permanent project ID.
func directoryKey(root string) string {
	info, err := os.Stat(root)
	if err == nil {
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			return fmt.Sprintf("%d:%d", st.Dev, st.Ino)
		}
	}
	return ""
}

func legacySpace(root string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(root))) }

// IndexBinding obtains the local database namespace from the registry.
// Copied receipts are usable only in the same project after binding.
func IndexBinding(directory string) (Registration, error) {
	root, err := canonical(directory)
	if err != nil {
		return Registration{}, err
	}
	entries, err := loadRegistry()
	if err != nil {
		return Registration{}, err
	}
	_, e := entries.byPath(root)
	id, err := projectID(filepath.Join(root, configFile))
	if err != nil {
		return Registration{}, err
	}
	if e.InstanceID == "" {
		if id == "" && !entries.uses(legacySpace(root)) {
			return Registration{Path: root, Space: legacySpace(root)}, nil
		}
		return Registration{Path: root, WorkspaceID: id}, nil
	}
	if err := e.check(); err != nil {
		return Registration{}, err
	}
	return e.Registration, nil
}

// Standalone index builds also work for local projects without a CLI alias.
func EnsureBinding(root string) (Registration, error) {
	entry, err := IndexBinding(root)
	if err != nil || entry.InstanceID != "" {
		return entry, err
	}
	return register(root, "", RegisterOptions{}, true)
}

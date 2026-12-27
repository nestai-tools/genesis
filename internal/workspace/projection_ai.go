package workspace

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nestai-tools/genesis/internal/wire"
)

// Automatic model access is a per-user decision. A downloaded repository,
// or even a complete copy of a project, cannot grant itself access.
func projectionPermission(root, name string) (string, error) {
	path, err := registryPath()
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	id, err := projectID(filepath.Join(abs, configFile))
	if err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(abs + "\x00" + id + "\x00" + name))
	return filepath.Join(filepath.Dir(path), "projection-ai", fmt.Sprintf("%x.gfb", key)), nil
}
func AllowProjectionAI(root, name, sha string) error {
	path, err := projectionPermission(root, name)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return writeRecord(path, sha)
}
func ProjectionAIAllowed(root, name, sha string) bool {
	path, err := projectionPermission(root, name)
	if err != nil {
		return false
	}
	raw, err := wire.ReadFile(path)
	var allowed string
	return err == nil && wire.Decode(raw, &allowed) == nil && allowed != "" && allowed == sha
}

package workspace

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nestai-tools/genesis/internal/platform"
	"github.com/nestai-tools/genesis/internal/wire"
)

func lockFile(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := acquireLock(file); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func acquireLock(file *os.File) error {
	if err := platform.Lock(file, true, false); err != nil {
		return fmt.Errorf("lock %s: %w", file.Name(), err)
	}
	return nil
}

func writeRecord(path string, value any) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".metadata-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	var writeErr error
	if filepath.Ext(path) == wire.Extension {
		writeErr = wire.Write(file, value)
	} else {
		encoder := json.NewEncoder(file)
		encoder.SetIndent("", "  ")
		writeErr = encoder.Encode(value)
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// Publish one complete file inside the workspace. An exclusive link also
// protects a new file from racing with a local editor.
func Publish(dir *os.Root, path string, data []byte, exclusive bool) error {
	tmp := ".genesis/" + rand.Text()
	f, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer dir.Remove(tmp)
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if exclusive {
		return dir.Link(tmp, path)
	}
	return dir.Rename(tmp, path)
}

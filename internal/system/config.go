// Package system manages settings and optional services of this installation.
package system

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nestai-tools/genesis/internal/platform"
)

type Config struct {
	Version   int    `json:"version"`
	Mode      string `json:"mode"`
	Provider  string `json:"provider"`
	Language  string `json:"language"`
	AutoStart bool   `json:"auto_start"`
}

func Default() Config { return Config{Version: 1, Mode: "ai", Provider: "codex", Language: "pl"} }
func (c Config) Validate() error {
	if c.Version != 1 {
		return errors.New("unsupported Genesis configuration version")
	}
	if c.Mode != "core" && c.Mode != "ai" && c.Mode != "full" {
		return errors.New("mode must be core, ai or full")
	}
	if c.Provider != "codex" && c.Provider != "claude" && c.Provider != "api" {
		return errors.New("provider must be codex, claude or api")
	}
	if c.Language == "" || len(c.Language) > 35 || strings.ContainsAny(c.Language, "\n\r\t") {
		return errors.New("expected a short language name")
	}
	if c.Mode != "full" && c.AutoStart {
		return errors.New("auto-start requires full mode")
	}
	return nil
}
func ConfigPath() (string, error) {
	dir, err := platform.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}
func Load() (Config, error) {
	c := Default()
	path, err := ConfigPath()
	if err != nil {
		return c, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("read %s: %w", path, err)
	}
	if dec.Decode(new(any)) != io.EOF {
		return c, errors.New("expected a single config object")
	}
	return c, c.Validate()
}
func Save(c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(path, append(data, '\n'), false)
}
func writeFile(path string, raw []byte, exclusive bool) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".genesis-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if exclusive {
		return os.Link(f.Name(), path)
	}
	return os.Rename(f.Name(), path)
}

// Package ocr recognizes individual scanned pages independently of text providers.
package ocr

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/nestai-tools/genesis/internal/localconfig"
)

type Config struct {
	Version       int    `json:"schemaVersion"`
	Enabled       bool   `json:"useForDocumentAnalysis"`
	Attachments   *bool  `json:"useForAttachmentAnalysis,omitempty"`
	Engine        string `json:"engine"`
	Pages         string `json:"pages"`
	Languages     string `json:"languages"`
	LocalURL      string `json:"localUrl"`
	LocalModel    string `json:"localModel"`
	LayoutModel   string `json:"layoutModel"`
	ExternalURL   string `json:"externalUrl"`
	ExternalModel string `json:"externalModel"`
	dir           string
}

var languageList = regexp.MustCompile(`^[a-zA-Z0-9_]{1,24}(\+[a-zA-Z0-9_]{1,24}){0,7}$`)
var modelName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/-]{0,127}$`)

func Load(path string) (Config, error) {
	var c Config
	if path == "" || path == "off" {
		return c, nil
	}
	if !filepath.IsAbs(path) {
		return c, errors.New("OCR: provide an absolute --ocr-config path")
	}
	dir := filepath.Dir(path)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return c, errors.New("OCR: invalid settings directory")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return c, err
	}
	defer root.Close()
	data, err := localconfig.File(root, filepath.Base(path))
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(data, &c); err != nil || c.Version != 1 {
		return c, errors.New("OCR: invalid configuration, expected schemaVersion 1")
	}
	if !c.Enabled {
		return Config{}, nil
	}
	c.dir = dir
	if c.Pages == "all" {
		c.Pages = "scans"
	} // Legacy Grantoza settings never opt readable pages into OCR.
	if c.Pages != "scans" {
		return c, errors.New("OCR: only pages=scans is supported")
	}
	switch c.Engine {
	case "tesseract":
		if !languageList.MatchString(c.Languages) {
			return c, errors.New("OCR: invalid Tesseract languages")
		}
	case "local", "external":
		if !modelName.MatchString(c.Model()) || c.Engine == "local" && c.LayoutModel != "" && !modelName.MatchString(c.LayoutModel) {
			return c, errors.New("OCR: invalid model name")
		}
		if c.Engine == "local" && c.LocalURL == "" {
			c.LocalURL = "http://127.0.0.1:8006"
		}
		if err := checkURL(c.endpoint(), c.Engine == "local"); err != nil {
			return c, err
		}
	default:
		return c, errors.New("OCR: select tesseract, local or external")
	}
	return c, nil
}
func checkURL(raw string, local bool) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#") || strings.HasSuffix(u.Host, ":") || len(raw) > 2048 || (u.Scheme != "https" && !(local && u.Scheme == "http")) {
		return errors.New("OCR: invalid endpoint, use HTTPS or a local HTTP server")
	}
	if u.Port() != "" {
		n, e := strconv.ParseUint(u.Port(), 10, 16)
		if e != nil || n == 0 {
			return errors.New("OCR: invalid port")
		}
	}
	if local {
		host := strings.ToLower(u.Hostname())
		addr, _ := netip.ParseAddr(host)
		if host != "localhost" && !addr.IsLoopback() && !addr.IsPrivate() {
			return errors.New("OCR: local endpoint must use localhost or a private IP address")
		}
	}
	return nil
}
func (c Config) Model() string {
	switch c.Engine {
	case "tesseract":
		return c.Languages
	case "local":
		return c.LocalModel
	}
	return c.ExternalModel
}
func (c Config) endpoint() string {
	switch c.Engine {
	case "local":
		return c.LocalURL
	case "external":
		return c.ExternalURL
	}
	return ""
}
func (c Config) URL() string {
	s := c.endpoint()
	if c.Engine == "local" && !strings.HasSuffix(strings.TrimRight(s, "/"), "/layout-parsing") {
		return strings.TrimRight(s, "/") + "/layout-parsing"
	}
	return s
}
func (c Config) key() (string, error) {
	dir, err := os.OpenRoot(c.dir)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	if _, err := dir.Lstat(".env"); os.IsNotExist(err) && c.Engine == "local" {
		return "", nil
	}
	data, err := localconfig.File(dir, ".env")
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("GRANTOZA_OCR_KEY_%X", sha256.Sum256([]byte(c.Engine+":"+c.endpoint())))
	key := localconfig.Key(data, name)
	if key == "" && c.Engine == "external" || len(key) > 8192 || strings.IndexFunc(key, func(r rune) bool { return r <= 32 || r >= 127 }) >= 0 {
		return "", errors.New("OCR: missing or invalid key for selected endpoint")
	}
	return key, nil
}

// CacheKey changes with the reader, rendering settings and model selection.
func (c Config) CacheKey(source string, page int) string {
	layout := ""
	if c.Engine == "local" {
		layout = c.LayoutModel
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("ocr-v1:1800\x00%s\x00%d\x00%s\x00%s\x00%s\x00%s", source, page, c.Engine, c.Model(), layout, c.URL()))))
}

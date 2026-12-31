package ai

import (
	"context"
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
	"time"

	"github.com/nestai-tools/genesis/internal/localconfig"
	"github.com/nestai-tools/genesis/internal/platform"
)

// A binding lives in the user's configuration, never in the workspace.
// Pin the endpoint as well as the model to prevent silent changes of destination.
type apiBinding struct {
	Grantoza string `json:"grantoza"`
	Endpoint string `json:"endpoint_sha256"`
	Model    string `json:"model"`
}

type apiConnection struct {
	base, key, model string
}

func apiPath() (string, error) {
	dir, err := platform.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "api.json"), nil
}

func binding() (apiBinding, error) {
	var b apiBinding
	path, err := apiPath()
	if err != nil {
		return b, err
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &b) != nil || !filepath.IsAbs(b.Grantoza) || b.Endpoint == "" || !validModelName(b.Model) {
		return b, errors.New("api: run genesis ai connect --grantoza <directory> or configure GENESIS_API_BASE_URL, GENESIS_API_KEY and GENESIS_API_MODEL")
	}
	return b, nil
}

var basePattern = regexp.MustCompile(`^[A-Za-z0-9._:/\[\]~-]+$`)

func apiBase(value string) (string, error) {
	invalid := errors.New("api: use an HTTPS base URL or HTTP on localhost or a private IP, without credentials or URL parameters")
	if len(value) > 1024 || !basePattern.MatchString(value) {
		return "", invalid
	}
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") || u.User != nil {
		return "", invalid
	}
	host := strings.ToLower(u.Hostname())
	ip, _ := netip.ParseAddr(host)
	if u.Scheme != "https" && !(u.Scheme == "http" && (host == "localhost" || ip.IsLoopback() || ip.IsPrivate())) {
		return "", invalid
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if p := u.Port(); p != "" {
		port, err := strconv.ParseUint(p, 10, 16)
		if err != nil || port == 0 {
			return "", invalid
		}
		if !(u.Scheme == "http" && port == 80 || u.Scheme == "https" && port == 443) {
			host += ":" + p
		}
	}
	path := strings.TrimRight(u.Path, "/")
	for _, seg := range strings.Split(path, "/") {
		if seg == ".." || seg == "." {
			return "", invalid
		}
	}
	for _, suffix := range []string{"/models", "/chat/completions", "/responses"} {
		if strings.HasSuffix(path, suffix) {
			path = strings.TrimSuffix(path, suffix)
			break
		}
	}
	if path == "" {
		path = "/v1"
	}
	return u.Scheme + "://" + host + path, nil
}

func endpointID(base string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(base))) }

func (c apiConnection) check() error {
	if c.key == "" || len(c.key) > 8192 || strings.HasPrefix(c.key, "sk-admin-") || strings.IndexFunc(c.key, func(r rune) bool { return r <= 32 || r >= 127 }) >= 0 {
		return errors.New("api: missing or invalid key for the selected endpoint")
	}
	return nil
}

func fromGrantoza(b apiBinding) (apiConnection, error) {
	var c apiConnection
	path := filepath.Join(b.Grantoza, ".panel")
	stat, err := os.Lstat(path)
	if err != nil || !stat.IsDir() {
		return c, errors.New("api: Grantoza .panel directory unavailable")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return c, errors.New("api: cannot open Grantoza settings")
	}
	defer root.Close()
	data, err := localconfig.File(root, "model-api.json")
	if err != nil {
		return c, err
	}
	var settings struct {
		BaseURL string `json:"baseUrl"`
	}
	if json.Unmarshal(data, &settings) != nil {
		return c, errors.New("api: invalid Grantoza endpoint configuration")
	}
	c.base, err = apiBase(settings.BaseURL)
	if err != nil {
		return c, err
	}
	hash := endpointID(c.base)
	if b.Endpoint != "" && b.Endpoint != hash {
		return c, errors.New("api: Grantoza endpoint changed, reconnect before sending data")
	}
	name := "GRANTOZA_API_KEY_" + strings.ToUpper(hash)
	if c.base == "https://api.openai.com/v1" {
		name = "GRANTOZA_OPENAI_API_KEY"
	}
	data, err = localconfig.File(root, ".env")
	if err != nil {
		return c, err
	}
	c.key = localconfig.Key(data, name)
	c.model = b.Model
	return c, c.check()
}

func envAPI() bool {
	return os.Getenv("GENESIS_API_BASE_URL") != "" || os.Getenv("GENESIS_API_KEY") != ""
}

// Only consult non-secret settings for offline model plans.
func apiModel() string {
	if panelRun() || envAPI() {
		return os.Getenv("GENESIS_API_MODEL")
	}
	if b, err := binding(); err == nil {
		return b.Model
	}
	return ""
}

// The panel launches each child with a non-secret, per-job reference. Never
// fall back to another provider or an ambient API key for those jobs.
func panelRun() bool {
	return os.Getenv("GENESIS_GRANTOZA_ROOT") != "" || os.Getenv("GENESIS_GRANTOZA_ENDPOINT") != ""
}

func connection() (apiConnection, error) {
	if panelRun() {
		root, id := os.Getenv("GENESIS_GRANTOZA_ROOT"), os.Getenv("GENESIS_GRANTOZA_ENDPOINT")
		if !filepath.IsAbs(root) || id == "" {
			return apiConnection{}, errors.New("api: incomplete Grantoza job configuration")
		}
		return fromGrantoza(apiBinding{Grantoza: root, Endpoint: id, Model: os.Getenv("GENESIS_API_MODEL")})
	}
	if envAPI() {
		base, err := apiBase(os.Getenv("GENESIS_API_BASE_URL"))
		if err != nil {
			return apiConnection{}, err
		}
		c := apiConnection{base, os.Getenv("GENESIS_API_KEY"), os.Getenv("GENESIS_API_MODEL")}
		return c, c.check()
	}
	b, err := binding()
	if err != nil {
		return apiConnection{}, err
	}
	return fromGrantoza(b)
}

// ConnectGrantoza checks the model catalogue before persisting a reference.
// Do not save an address, token or copy of the panel configuration.
func ConnectGrantoza(ctx context.Context, directory, model string) (string, error) {
	if directory == "" || panelRun() || envAPI() {
		return "", errors.New("api: specify --grantoza <directory> and unset GENESIS_API_BASE_URL and GENESIS_API_KEY before connecting")
	}
	dir, err := filepath.Abs(directory)
	if err != nil {
		return "", err
	}
	c, err := fromGrantoza(apiBinding{Grantoza: dir})
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var catalog struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.request(ctx, "/models", nil, &catalog); err != nil {
		return "", err
	}
	if model == "" || model == "default" {
		if len(catalog.Data) != 1 {
			return "", errors.New("api: expected a single model, select one explicitly with --model")
		}
		model = catalog.Data[0].ID
	}
	found := false
	for _, entry := range catalog.Data {
		if entry.ID == model {
			found = true
			break
		}
	}
	if !found || !validModelName(model) || model == "default" || len(model) > 512 || model == c.key {
		return "", errors.New("api: selected model is unavailable")
	}
	path, err := apiPath()
	if err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(apiBinding{dir, endpointID(c.base), model}, "", "  ")
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".genesis-api-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(data, '\n'))
	if err = errors.Join(err, f.Close()); err != nil {
		return "", err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return "", err
	}
	return model, nil
}

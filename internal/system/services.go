package system

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/internal/platform"
)

const Project = "genesis-indexes"

var Assets = []string{"compose.yaml", "deploy/postgres/Dockerfile", "deploy/embeddings/Dockerfile", "deploy/embeddings/fetch.py", "deploy/embeddings/service.py"}
var Names = []string{"pgvector", "neo4j", "embeddings"}
var keys = []string{"GENESIS_PG_PASSWORD", "GENESIS_NEO_PASSWORD", "GENESIS_EMBED_TOKEN"}

type Services struct{ Files fs.FS }
type ServiceReport struct {
	Action     string   `json:"action"`
	State      string   `json:"state"`
	Reason     string   `json:"reason,omitempty"`
	Containers []string `json:"containers,omitempty"`
	Logs       string   `json:"logs,omitempty"`
	Synced     []string `json:"synced,omitempty"`
	Pending    []string `json:"pending,omitempty"`
}

func DockerAddress(ctx context.Context) (string, error) {
	if os.Getenv("DOCKER_CONTEXT") == "" && os.Getenv("DOCKER_HOST") != "" {
		return os.Getenv("DOCKER_HOST"), nil
	}
	b, err := docker(ctx, "context", "inspect", "--format", "{{.Endpoints.docker.Host}}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// Use a fixed local project name and the bundle installed by the application.
// Never take compose files, environment overrides or executable paths from a
// document workspace. Docker contexts targeting remote hosts are unsupported.
func docker(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Dir = os.TempDir()
	for _, s := range os.Environ() {
		k, _, _ := strings.Cut(s, "=")
		k = strings.ToUpper(k)
		if !strings.HasPrefix(k, "COMPOSE_") && !slices.Contains(keys, k) {
			cmd.Env = append(cmd.Env, s)
		}
	}
	cmd.Env = append(cmd.Env, "COMPOSE_DISABLE_ENV_FILE=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		// Docker's diagnostics and build output may include resolved secrets.
		reason := "check Docker permissions and run genesis doctor"
		lower := strings.ToLower(stderr.String())
		switch {
		case errors.Is(err, exec.ErrNotFound):
			reason = "Docker CLI missing, install Docker Desktop or Docker Engine + Compose"
		case strings.Contains(lower, "address already in use") || strings.Contains(lower, "port is already allocated"):
			reason = "local port occupied, check 15432, 17474, 17687 and 18091"
		case strings.Contains(lower, "unhealthy"):
			reason = "container health check failed, run genesis services logs"
		case strings.Contains(lower, "failed to solve"):
			reason = "image build failed, check network and disk space"
		}
		return nil, fmt.Errorf("docker %s failed: %s", args[0], reason)
	}
	return stdout.Bytes(), nil
}
func DockerReady(ctx context.Context) error {
	host, err := DockerAddress(ctx)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(host, "unix:///") && !strings.HasPrefix(strings.ReplaceAll(host, `\`, "/"), "npipe:////./pipe/") {
		return errors.New("select a local Docker socket or Docker Desktop context")
	}
	osType, err := docker(ctx, "info", "--format", "{{.OSType}}")
	if err != nil {
		return fmt.Errorf("start Docker Engine or Docker Desktop in Linux container mode: %w", err)
	}
	if strings.TrimSpace(string(osType)) != "linux" {
		return errors.New("switch Docker Desktop to Linux containers")
	}
	return nil
}
func DockerCompose(ctx context.Context) error {
	_, err := docker(ctx, "compose", "version", "--short")
	if err != nil {
		return fmt.Errorf("install the Docker Compose v2 plugin: %w", err)
	}
	return nil
}

func (s Services) install(base string) (string, error) {
	hash := sha256.New()
	for _, name := range Assets {
		b, err := fs.ReadFile(s.Files, name)
		if err != nil {
			return "", err
		}
		hash.Write(b)
	}
	root := filepath.Join(base, hex.EncodeToString(hash.Sum(nil))[:16])
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	for _, name := range Assets {
		target := filepath.Join(root, filepath.FromSlash(name))
		want, err := fs.ReadFile(s.Files, name)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return "", err
		}
		if _, err = os.Lstat(target); os.IsNotExist(err) {
			if err = writeFile(target, want, true); err != nil {
				return "", err
			}
		}
		info, err := os.Lstat(target)
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("invalid service asset %s", target)
		}
		data, err := os.ReadFile(target)
		if err != nil || !bytes.Equal(data, want) {
			return "", fmt.Errorf("modified service asset %s, move it aside and retry", target)
		}
	}
	return root, nil
}

func credentials(ctx context.Context, path string) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		volumes, err := docker(ctx, "volume", "ls", "--filter", "label=com.docker.compose.project="+Project, "--format", "{{.Name}}")
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(volumes)) != "" {
			return fmt.Errorf("existing database volumes found, restore credentials at %s or set GENESIS_INDEX_ENV", path)
		}
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		var data strings.Builder
		for _, k := range keys {
			var secret [32]byte
			rand.Read(secret[:])
			fmt.Fprintf(&data, "%s=%x\n", k, secret)
		}
		if err := writeFile(path, []byte(data.String()), true); err != nil {
			return err
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	found := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, v, ok := strings.Cut(line, "=")
		if !ok || !slices.Contains(keys, name) || found[name] || v == "" || strings.ContainsAny(v, "$'\" \t") {
			return fmt.Errorf("invalid credentials in %s, expected the three Genesis keys", path)
		}
		found[name] = true
	}
	if len(found) != len(keys) {
		return fmt.Errorf("incomplete credentials in %s", path)
	}
	return nil
}

func (s Services) Run(ctx context.Context, action, service string, tail int) (ServiceReport, error) {
	r := ServiceReport{Action: action}
	if !slices.Contains([]string{"start", "restart", "stop", "status", "logs"}, action) {
		return r, errors.New("unknown service action")
	}
	if service != "" && (action != "logs" || !slices.Contains(Names, service)) {
		return r, errors.New("select pgvector, neo4j or embeddings for logs")
	}
	if tail == 0 {
		tail = 100
	}
	if tail < 1 || tail > 5000 {
		return r, errors.New("tail must be 1..5000")
	}
	probe, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := DockerReady(probe); err != nil {
		if action == "status" && ctx.Err() == nil {
			r.State, r.Reason = "unavailable", err.Error()
			return r, nil
		}
		return r, err
	}
	if action == "status" {
		data, err := docker(probe, "ps", "--all", "--filter", "label=com.docker.compose.project="+Project, "--format", `{{.Label "com.docker.compose.service"}} {{.Status}}`)
		if err != nil {
			return r, err
		}
		r.State = "not_created"
		stopped := true
		healthy := map[string]bool{}
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			if line == "" {
				continue
			}
			r.Containers = append(r.Containers, line)
			name, _, _ := strings.Cut(line, " ")
			if !strings.Contains(line, " Exited ") {
				stopped = false
			}
			if strings.Contains(line, "(healthy)") {
				healthy[name] = true
			}
			r.State = "not_ready"
		}
		if len(r.Containers) > 0 && stopped {
			r.State = "stopped"
		}
		if healthy["pgvector"] && healthy["neo4j"] && healthy["embeddings"] {
			r.State = "healthy"
		}
		return r, nil
	}
	if err := DockerCompose(probe); err != nil {
		return r, err
	}
	base, err := platform.DataDir()
	if err != nil {
		return r, err
	}
	base = filepath.Join(base, "services")
	if err = os.MkdirAll(base, 0700); err != nil {
		return r, err
	}
	lock, err := os.OpenFile(filepath.Join(base, "services.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return r, err
	}
	defer lock.Close()
	if err = platform.Lock(lock, true, true); err != nil {
		return r, fmt.Errorf("another services operation is active: %w", err)
	}
	dir, err := s.install(base)
	if err != nil {
		return r, err
	}
	env, err := platform.EnvFile()
	if err != nil {
		return r, err
	}
	args := []string{"compose", "--project-name", Project, "--project-directory", dir, "--file", filepath.Join(dir, "compose.yaml")}
	if action == "start" || action == "restart" {
		if err := credentials(ctx, env); err != nil {
			return r, err
		}
	} else if _, err = os.Stat(env); os.IsNotExist(err) {
		// Compose still interpolates the environment for read and stop operations.
		env = filepath.Join(base, "offline.env")
		if err := writeFile(env, []byte(strings.Join(keys, "=unused\n")+"=unused\n"), false); err != nil {
			return r, err
		}
	}
	args = append(args, "--env-file", env)
	var cmd []string
	switch action {
	case "start", "restart":
		cmd = []string{"up", "-d", "--build", "--wait", "--wait-timeout", "180"}
		if action == "restart" {
			cmd = append(cmd, "--force-recreate")
		}
		r.State = "healthy"
	case "stop":
		cmd = []string{"stop"}
		r.State = "stopped"
	case "logs":
		cmd = []string{"logs", "--no-color", "--tail", fmt.Sprint(tail)}
		if service != "" {
			cmd = append(cmd, service)
		}
		r.State = "logs"
	}
	output, err := docker(ctx, append(args, cmd...)...)
	if err != nil {
		return r, err
	}
	if action == "logs" {
		r.Logs = string(output)
		if data, err := os.ReadFile(env); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				if _, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && v != "" {
					r.Logs = strings.ReplaceAll(r.Logs, v, "[redacted]")
				}
			}
		}
	}
	return r, nil
}

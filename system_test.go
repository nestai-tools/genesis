package genesis

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/platform"
	"github.com/nestai-tools/genesis/internal/system"
)

// Exercise the actual command boundary without touching the developer's
// Docker daemon, local workspaces, credentials, or model cache.
func fakeDocker(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fixture")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data dir"))
	t.Setenv("GENESIS_INDEX_ENV", "")
	t.Setenv("DOCKER_CONTEXT", "")
	t.Setenv("DOCKER_HOST", "unix:///var/run/docker.sock")
	t.Setenv("COMPOSE_FILE", "untrusted")
	t.Setenv("GENESIS_PG_PASSWORD", "inherited")
	t.Setenv("TEST_LOG", filepath.Join(dir, "commands"))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	const script = `#!/bin/sh
set -eu
[ -z "${COMPOSE_FILE-}${GENESIS_PG_PASSWORD-}" ] || exit 5
echo "$*" >> "$TEST_LOG"
case "$1" in
 info) echo linux ;;
 volume) echo "$TEST_VOLUME" ;;
 ps) printf 'neo4j Up (healthy)\npgvector Up (healthy)\nembeddings Up (healthy)\n' ;;
 compose)
  [ "$2" != version ] || exit 0
  [ "$2" = "--project-name" ] && [ "$3" = "genesis-indexes" ] || exit 3
  [ -f "$5/deploy/postgres/Dockerfile" ] && [ -f "$5/deploy/embeddings/service.py" ] && [ -f "$7" ] && [ -f "$9" ] || exit 4
  case "$*" in *logs*) head -n 1 "$9" ;; esac
  ;;
 *) exit 10 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_VOLUME", "")
	return dir
}
func TestServiceLifecycle(t *testing.T) {
	dir := fakeDocker(t)
	t.Chdir(dir)
	env, _ := platform.EnvFile()
	call := func(action, service string) ServiceReport {
		r, err := Services(t.Context(), action, service, 42)
		if err != nil {
			t.Fatal(action, err)
		}
		return r
	}
	if r := call("status", ""); r.State != "healthy" || len(r.Containers) != 3 {
		t.Fatal(r)
	}
	if _, err := os.Stat(env); !os.IsNotExist(err) {
		t.Fatal("status wrote secrets")
	}
	if r := call("start", ""); r.State != "healthy" {
		t.Fatal(r)
	}
	info, err := os.Stat(env)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	raw, err := os.ReadFile(env)
	if err != nil || bytes.Count(raw, []byte("=")) != 3 {
		t.Fatal("credentials")
	}
	if r := call("logs", "neo4j"); r.Logs != "GENESIS_PG_PASSWORD=[redacted]\n" {
		t.Fatal("credentials exposed")
	}
	call("stop", "")
	call("restart", "")
	if after, err := os.ReadFile(env); err != nil || !bytes.Equal(raw, after) {
		t.Fatal("replaced existing credentials")
	}
	data, _ := os.ReadFile(os.Getenv("TEST_LOG"))
	for _, arg := range []string{"logs --no-color --tail 42 neo4j", "up -d --build --wait", "--force-recreate", " stop\n"} {
		if !strings.Contains(string(data), arg) {
			t.Fatal("missing", arg)
		}
	}
	if strings.Contains(string(data), "down") || strings.Contains(string(data), "inherited") {
		t.Fatal("unsafe command")
	}
	if _, err = Services(t.Context(), "logs", "--all", 10); err == nil {
		t.Fatal("accepted non-service")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "data dir", "genesis", "services", "*", "compose.yaml"))
	if len(files) != 1 {
		t.Fatal(files)
	}
	if err = os.WriteFile(files[0], []byte("altered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = Services(t.Context(), "start", "", 0); err == nil || !strings.Contains(err.Error(), "modified service asset") {
		t.Fatal(err)
	}
}
func TestExistingVolumesAndRemoteDocker(t *testing.T) {
	fakeDocker(t)
	t.Setenv("TEST_VOLUME", "genesis-indexes_neo")
	if _, err := Services(t.Context(), "start", "", 0); err == nil || !strings.Contains(err.Error(), "restore credentials") {
		t.Fatal(err)
	}
	env, _ := platform.EnvFile()
	if _, err := os.Stat(env); !os.IsNotExist(err) {
		t.Fatal("generated new secrets for existing volumes")
	}
	t.Setenv("DOCKER_HOST", "tcp://example.org:2376")
	if _, err := Services(t.Context(), "start", "", 0); err == nil || !strings.Contains(err.Error(), "local Docker") {
		t.Fatal(err)
	}
}
func TestAutoStartRequiresOptInAndDemand(t *testing.T) {
	fakeDocker(t)
	cfg := system.Default()
	cfg.Mode = "full"
	if err := system.Save(cfg); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if _, err := Init(root, "book"); err != nil {
		t.Fatal(err)
	}
	in := Input{Root: root}
	ctx := t.Context()
	if err := ensureServices(ctx, "retrieve", in); err != nil {
		t.Fatal(err)
	}
	cfg.AutoStart = true
	if err := system.Save(cfg); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"plan", "status", "project.status", "list.documents"} {
		if _, err := Invoke(ctx, a, in, nil); err != nil && a != "project.status" {
			t.Fatal(a, err)
		}
	}
	if _, err := Invoke(ctx, "project.indexes", Input{Root: root, IndexStatus: true}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(os.Getenv("TEST_LOG")); !os.IsNotExist(err) {
		t.Fatal("unexpected Docker invocation")
	}
	source := filepath.Join(t.TempDir(), "one.md")
	if err := os.WriteFile(source, []byte("A test"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(root, source, "one", nil); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(os.Getenv("TEST_LOG"))
	if strings.Count(string(data), " up -d") != 1 {
		t.Fatal("expected one startup")
	}
	if _, err := analysis.ProjectIndexes(ctx, root, analysis.IndexOptions{Disable: true}); err != nil {
		t.Fatal(err)
	}
	if err := ensureServices(ctx, "retrieve", in); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(os.Getenv("TEST_LOG"))
	if !bytes.Equal(data, after) {
		t.Fatal("started disabled services")
	}
}

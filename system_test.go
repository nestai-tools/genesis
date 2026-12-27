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
	t.Setenv("GENESIS_NEO_PASSWORD", "inherited")
	t.Setenv("TEST_LOG", filepath.Join(dir, "commands"))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	const script = `#!/bin/sh
set -eu
[ -z "${COMPOSE_FILE-}${GENESIS_NEO_PASSWORD-}" ] || exit 5
echo "$*" >> "$TEST_LOG"
case "$1" in
 info) echo linux ;;
 volume) echo "$TEST_VOLUME" ;;
 ps) printf 'neo4j Up (healthy)\nlegacy Up (healthy)\n' ;;
 compose)
  [ "$2" != version ] || exit 0
  [ "$2" = "--project-name" ] && [ "$3" = "genesis-indexes" ] || exit 3
  [ -f "$5/compose.yaml" ] && [ -f "$7" ] && [ -f "$9" ] || exit 4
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
	if r := call("status", ""); r.State != "healthy" || len(r.Containers) != 1 {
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
	if err != nil || bytes.Count(raw, []byte("=")) != 1 {
		t.Fatal("credentials")
	}
	if r := call("logs", "neo4j"); r.Logs != "GENESIS_NEO_PASSWORD=[redacted]\n" {
		t.Fatal("credentials exposed")
	}
	call("stop", "")
	call("restart", "")
	if after, err := os.ReadFile(env); err != nil || !bytes.Equal(raw, after) {
		t.Fatal("replaced existing credentials")
	}
	data, _ := os.ReadFile(os.Getenv("TEST_LOG"))
	for _, arg := range []string{"logs --no-color --tail 42 neo4j", "up -d --wait", "--force-recreate", " stop\n"} {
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
func TestServiceUpgradeUsesOnlyGraph(t *testing.T) {
	fakeDocker(t)
	env, err := platform.EnvFile()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Dir(env), 0700); err != nil {
		t.Fatal(err)
	}
	raw := []byte("GENESIS_NEO_PASSWORD=local\nGENESIS_PG_PASSWORD=old1\nGENESIS_EMBED_TOKEN=old2\n")
	if err = os.WriteFile(env, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Services(t.Context(), "start", "", 0); err != nil {
		t.Fatal(err)
	}
	if after, err := os.ReadFile(env); err != nil || !bytes.Equal(raw, after) {
		t.Fatal("overwrote user credentials")
	}
	if _, err := Services(t.Context(), "logs", "", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := Services(t.Context(), "logs", "pgvector", 1); err == nil {
		t.Fatal("accepted retired service")
	}
	data, err := os.ReadFile(os.Getenv("TEST_LOG"))
	if err != nil || !bytes.Contains(data, []byte("logs --no-color --tail 1 neo4j")) {
		t.Fatal(string(data), err)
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
	if backend, pending, err := analysis.IndexTarget(root); err != nil || pending || backend != "" {
		t.Fatal("init scheduled external indexes", backend, pending, err)
	}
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
	for _, backend := range []string{"both", "pgvector"} {
		if _, err := Invoke(ctx, "project.indexes", Input{Root: root, Backend: backend}, nil); err == nil {
			t.Fatal("accepted obsolete backend", backend)
		}
		if err := analysis.QueueIndexes(root, backend); err == nil {
			t.Fatal("queued obsolete backend", backend)
		}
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
	if len(data) != 0 {
		t.Fatal("import started Docker", string(data))
	}
	if err := ensureServices(ctx, "project.indexes", Input{Root: root, Backend: "neo4j"}); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(os.Getenv("TEST_LOG"))
	if strings.Count(string(data), " up -d") != 1 {
		t.Fatal("expected an explicit startup", string(data))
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

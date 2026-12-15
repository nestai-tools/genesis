package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestInitCreatesEquivalentWorkspaces(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	parent := t.TempDir()
	withPath := filepath.Join(parent, "demo")
	inDirectory := filepath.Join(t.TempDir(), "demo")
	if err := os.Mkdir(inDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(parent)
	runInitOK(t, "demo")
	t.Chdir(inDirectory)
	runInitOK(t, "--name", "second-demo")

	for _, relative := range []string{"genesis.init.json", ".gitignore", ".git/HEAD"} {
		first := readFile(t, filepath.Join(withPath, relative))
		second := readFile(t, filepath.Join(inDirectory, relative))
		if !bytes.Equal(first, second) {
			t.Errorf("different contents of %s: %q and %q", relative, first, second)
		}
	}
	for _, root := range []string{withPath, inDirectory} {
		for _, name := range []string{"sources", "documents", "knowledge", "projections", ".genesis"} {
			info, err := os.Stat(filepath.Join(root, name))
			if err != nil || !info.IsDir() {
				t.Errorf("expected directory %s in %s: %v", name, root, err)
			}
		}
	}
}

func TestInitPreservesExistingFiles(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	originals := map[string]string{
		"source.pdf": "existing file",
		".gitignore": "custom/\n",
	}
	for path, content := range originals {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runInitOK(t)

	const configPath = "genesis.init.json"
	customConfig := `{"version":1,"workspace":{"name":"custom"},"analysis":{"provider":"claude"}}` + "\n"
	if err := os.WriteFile(configPath, []byte(customConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	originals[configPath] = customConfig
	runInitOK(t, ".")
	for path, expected := range originals {
		if actual := readFile(t, path); string(actual) != expected {
			t.Errorf("%s changed: got %q, want %q", path, actual, expected)
		}
	}
}

func TestInitRejectsUnsupportedSchema(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "genesis.init.json"
	const original = `{"version":2,"workspace":{"name":"future"}}`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"init"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "unsupported workspace schema version 2") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	if actual := string(readFile(t, path)); actual != original {
		t.Fatalf("configuration changed: %q", actual)
	}
}

func TestConcurrentInitPublishesOneWorkspace(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	directory := filepath.Join(t.TempDir(), "demo")
	start := make(chan struct{})
	var callers sync.WaitGroup
	for range 8 {
		callers.Go(func() {
			<-start
			var stderr bytes.Buffer
			if code := Run([]string{"init", directory}, io.Discard, &stderr); code != 0 {
				t.Errorf("init exited with %d: %s", code, stderr.String())
			}
		})
	}
	close(start)
	callers.Wait()
	readFile(t, filepath.Join(directory, "genesis.init.json"))
	readFile(t, filepath.Join(directory, ".git", "HEAD"))
}

func runInitOK(t *testing.T, args ...string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(append([]string{"init"}, args...), &stdout, &stderr); code != 0 {
		t.Fatalf("init %v exited with %d: %s", args, code, stderr.String())
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

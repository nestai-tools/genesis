package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

func TestListShowsHelpWithoutWorkspace(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"list"}, {"list", "--help"}, {"list", "-h"}} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
			t.Fatalf("%v returned %d: %s", args, code, &stderr)
		}
		for _, option := range []string{"--documents", "--workspace <name>", "--tag", "--workspaces --all", "--json"} {
			if !strings.Contains(stdout.String(), option) {
				t.Errorf("%v help is missing %q", args, option)
			}
		}
	}
}

func TestWorkspaceRegistryLifecycle(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "demo1")
	runInitOK(t, "demo2")
	runInitOK(t, "demo1")

	entries := runJSON[[]workspace.RegisteredWorkspace](t, "list", "--workspaces", "--json")
	if len(entries) != 2 || entries[0].Name != "demo1" || entries[1].Name != "demo2" || !entries[0].Available || !entries[1].Available {
		t.Fatalf("registered workspaces: %+v", entries)
	}

	if err := os.Rename("demo2", "demo2-moved"); err != nil {
		t.Fatal(err)
	}
	available := runJSON[[]workspace.RegisteredWorkspace](t, "list", "--workspaces", "--json")
	if len(available) != 1 || available[0].Name != "demo1" {
		t.Fatalf("available workspaces: %+v", available)
	}
	all := runJSON[[]workspace.RegisteredWorkspace](t, "list", "--workspaces", "--all", "--json")
	if len(all) != 2 || all[1].Name != "demo2" || all[1].Available {
		t.Fatalf("all workspaces: %+v", all)
	}
	var stderr bytes.Buffer
	if code := Run([]string{"list", "--workspace", "demo2"}, io.Discard, &stderr); code != 1 || !strings.Contains(stderr.String(), "unavailable") {
		t.Fatalf("unavailable workspace exited with %d: %s", code, &stderr)
	}

	stderr.Reset()
	if code := Run([]string{"workspace", "register", "demo2-moved", "--name", "demo1"}, io.Discard, &stderr); code != 1 || !strings.Contains(stderr.String(), "already registered") {
		t.Fatalf("alias collision exited with %d: %s", code, &stderr)
	}
	runWorkspaceOK(t, "unregister", "demo2")
	runWorkspaceOK(t, "register", "demo2-moved", "--name", "demo2")
	if err := os.Symlink("demo2-moved", "demo2-link"); err != nil {
		t.Fatal(err)
	}
	runWorkspaceOK(t, "register", "demo2-link")
	current := runJSON[[]workspace.RegisteredWorkspace](t, "list", "--workspaces", "--json")
	if len(current) != 2 || current[1].Name != "demo2" || filepath.Base(current[1].Path) != "demo2-moved" {
		t.Fatalf("re-registered workspaces: %+v", current)
	}
	runWorkspaceOK(t, "unregister", "demo2")
	readFile(t, filepath.Join("demo2-moved", "genesis.init.json"))
	if list := runJSON[[]workspace.RegisteredWorkspace](t, "list", "--workspaces", "--all", "--json"); len(list) != 1 {
		t.Fatalf("workspaces after unregister: %+v", list)
	}
}

func TestWorkspaceListAfterRetiredPublication(t *testing.T) {
	isolatedConfig(t)
	t.Chdir(t.TempDir())
	runInitOK(t, "book")
	t.Chdir("book")
	var stdout, stderr bytes.Buffer
	run := func(args ...string) []byte {
		t.Helper()
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, &stdout, &stderr); code != 0 {
			t.Fatalf("%v returned %d: %s", args, code, &stderr)
		}
		return stdout.Bytes()
	}
	run("project", "sqlite")
	binding, err := workspace.IndexBinding(".")
	if err != nil || binding.Space == "" {
		t.Fatal(binding, err)
	}
	stale := fmt.Sprintf(`{"workspace_id":%q,"backend":"both","generation":"051549dc-1840-4cd7-8fa9-a79ef3d8fb9b","nodes":52,"search_entries":40}`, binding.Space)
	for _, name := range []string{"indexes.json", "index-pending.json"} {
		if err := os.WriteFile(filepath.Join(".genesis", name), []byte(stale), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, command := range []string{"workspaces", "--workspaces"} {
		lines := strings.Split(strings.TrimSpace(string(run("list", command, "--all"))), "\n")
		if len(lines) != 2 || strings.Join(strings.Fields(lines[0]), " ") != "WORKSPACE STATUS SQLITE GRAPH LAST SEEN PATH" || !strings.HasPrefix(strings.Join(strings.Fields(lines[1]), " "), "book LOCAL yes – ") {
			t.Fatalf("unexpected workspace table %q", lines)
		}
		for _, mode := range []string{"--json", "--flatbuffers"} {
			var rows []map[string]any
			if err := wire.Decode(run("list", command, "--all", mode), &rows); err != nil || len(rows) != 1 {
				t.Fatal(rows, err)
			}
			row := rows[0]
			if row["status"] != "LOCAL" || row["sqlite"] != true || fmt.Sprint(row["nodes"]) != "0" {
				t.Fatalf("unexpected registry row %v", row)
			}
			for _, name := range []string{"generation", "search_entries", "vectors", "embeddings", "model"} {
				if _, exists := row[name]; exists {
					t.Errorf("%s exposes %q", mode, name)
				}
			}
		}
	}
	var result map[string]any
	if err := wire.Unmarshal(run("project", "indexes", "--status", "--flatbuffers"), &result); err != nil || result["status"] != "disabled" || result["index"] != nil {
		t.Fatal(result, err)
	}
	run("project", "indexes", "--disable")
	for _, name := range []string{"indexes.json", "index-pending.json"} {
		if _, err := os.Stat(filepath.Join(".genesis", name)); !os.IsNotExist(err) {
			t.Fatal(name, err)
		}
	}
}

func TestSelectedWorkspaceUsesCallerRelativePDF(t *testing.T) {
	requirePoppler(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "demo1")
	runInitOK(t, "demo2")
	writePDF(t, "first.pdf", "First edition")

	added := runJSON[workspace.AddResult](t, "add", "first.pdf", "--workspace", "demo2", "--id", "manual", "--tag", "service", "--json")
	if added.ID != "manual" || added.Revision != 1 {
		t.Fatalf("import into demo2: %+v", added)
	}
	documents := runJSON[[]workspace.DocumentSummary](t, "list", "--workspace", "demo2", "--tag", "service", "--json")
	if len(documents) != 1 || documents[0].ID != "manual" {
		t.Fatalf("documents in demo2: %+v", documents)
	}
	if list := runJSON[[]workspace.DocumentSummary](t, "list", "--workspace", "demo1", "--json"); len(list) != 0 {
		t.Fatalf("documents in demo1: %+v", list)
	}
	t.Chdir("demo2")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"list", "--documents"}, &stdout, &stderr); code != 0 || stdout.String() != "manual revision 1 [service]\n" || stderr.Len() != 0 {
		t.Fatalf("list --documents returned %d, stdout %q, stderr %q", code, &stdout, &stderr)
	}
}

func TestConcurrentInitKeepsAllRegisteredWorkspaces(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	start := make(chan struct{})
	var callers sync.WaitGroup
	names := []string{"demo1", "demo2", "demo3", "demo4"}
	for _, name := range names {
		callers.Go(func() {
			<-start
			var stderr bytes.Buffer
			if code := Run([]string{"init", name}, io.Discard, &stderr); code != 0 {
				t.Errorf("init %s exited with %d: %s", name, code, &stderr)
			}
		})
	}
	close(start)
	callers.Wait()

	entries := runJSON[[]workspace.RegisteredWorkspace](t, "list", "--workspaces", "--json")
	if len(entries) != len(names) {
		t.Fatalf("registered workspaces: %+v", entries)
	}
	for i, name := range names {
		if entries[i].Name != name || !entries[i].Available {
			t.Errorf("registration for %s: %+v", name, entries[i])
		}
	}
}

func runWorkspaceOK(t *testing.T, args ...string) {
	t.Helper()
	var stderr bytes.Buffer
	if code := Run(append([]string{"workspace"}, args...), io.Discard, &stderr); code != 0 {
		t.Fatalf("workspace %v exited with %d: %s", args, code, &stderr)
	}
}

func TestWorkspaceLinksAreLocalAndDirect(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	for _, name := range []string{"a", "b", "c"} {
		runInitOK(t, name)
	}
	runWorkspaceOK(t, "link", "b", "--workspace", "a")
	runWorkspaceOK(t, "link", "c", "--workspace", "b")
	if got := runJSON[[]workspace.Link](t, "workspace", "links", "--workspace", "a", "--json"); len(got) != 1 || got[0].Name != "b" {
		t.Fatal(got)
	}
	if scope, err := workspace.Linked("a"); err != nil || len(scope) != 2 || scope[1].Name != "b" {
		t.Fatal(scope, err)
	}
	if scope, err := workspace.Linked("c"); err != nil || len(scope) != 1 {
		t.Fatal(scope, err)
	}
	if _, err := workspace.EditLinks("a", "link", "a"); err == nil {
		t.Fatal("self link")
	}
	runJSON[any](t, "search", "empty", "--with-links", "--workspace", "a", "--json")
	runWorkspaceOK(t, "unregister", "b")
	runInitOK(t, "other")
	runWorkspaceOK(t, "register", "other", "--name", "b")
	if _, err := workspace.Linked("a"); err == nil {
		t.Fatal("replaced target")
	}
	runWorkspaceOK(t, "unlink", "b", "--workspace", "a")
	if scope, err := workspace.Linked("a"); err != nil || len(scope) != 1 {
		t.Fatal(scope, err)
	}
}

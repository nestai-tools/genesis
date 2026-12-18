package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/projection"
)

func TestProjectionLibraries(t *testing.T) {
	home := t.TempDir()
	t.Chdir(home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	run := func(code int, args ...string) string {
		t.Helper()
		var out, stderr strings.Builder
		if got := Run(args, &out, &stderr); got != code {
			t.Fatalf("%v: got %d expected %d %s %s", args, got, code, out.String(), stderr.String())
		}
		return out.String()
	}
	store := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	library := "app/.genesis/projections/"
	base := `{"schema":"genesis.projection/v1","id":"report","version":"1.0.0","description":"cards","outputs":[{"source":"cards","fields":["id","label","facts"],"path":"report.json"}]}`
	child := `{"schema":"genesis.projection/v1","id":"grants.form","version":"1.9.0","profiles":["grants"],"auto":true,"description":"Local form","extends":"report@1.0.0","outputs":[{"source":"entities","path":"list.json"}]}`
	store("config/genesis/projections/grants.form/9.0.0/projection.json", strings.Replace(child, "1.9.0", "9.0.0", 1))
	store("config/genesis/projections/report/projection.json", base)
	store(library+"grants.form/1.9.0/projection.json", child)
	store(library+"grants.form/1.10.0/projection.json", strings.Replace(child, "1.9.0", "1.10.0", 1))
	run(0, "init", "app/calls/first", "--profile", "grants")
	run(0, "init", "app/calls/second", "--profile", "technical")
	if _, err := os.Stat("app/calls/second/projections/definitions"); !os.IsNotExist(err) {
		t.Fatal("unrelated profile installed", err)
	}
	checkPin := func(ws, ref string) {
		t.Helper()
		var entries []analysis.LibraryEntry
		if err := json.Unmarshal([]byte(run(0, "project", "registry", "--workspace", ws, "--json")), &entries); err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.Scope == "local" && e.Selected && e.Ref == ref {
				return
			}
		}
		t.Fatal(entries)
	}
	checkPin("first", "grants.form@1.10.0")
	if !strings.Contains(run(0, "project", "list", "--workspace", "second"), "grants.form v1.10.0") {
		t.Fatal("discovery")
	}
	store(library+"grants.form/2.0.0/projection.json", strings.Replace(child, "1.9.0", "2.0.0", 1))
	run(0, "init", "app/calls/first", "--profile", "grants")
	checkPin("first", "grants.form@1.10.0")
	run(0, "project", "import", "grants.form", "--from", "first", "--workspace", "second")
	run(0, "project", "export", "grants.form", "--workspace", "first", "--out", "move/bundle.json")
	run(1, "project", "export", "grants.form", "--workspace", "first", "--out", "move/bundle.json")
	run(0, "project", "use", "grants.form@2.0.0", "--plan", "--workspace", "first")
	run(1, "project", "use", "grants.form@2.0.0", "--workspace", "first")
	checkPin("first", "grants.form@1.10.0")
	run(0, "project", "use", "grants.form@2.0.0", "--workspace", "first", "--migrate")
	checkPin("first", "grants.form@2.0.0")
	checkPin("second", "grants.form@1.10.0")
	if err := os.Rename("app/.genesis", "app/offline"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	run(0, "init", "standalone")
	run(0, "project", "import", "move/bundle.json", "--workspace", "standalone")
	for _, name := range []string{"first", "second", "standalone"} {
		check := run(0, "project", "export", "grants.form", "--workspace", name)
		var b projection.Bundle
		if json.Unmarshal([]byte(check), &b) != nil || len(b.Definitions) != 2 {
			t.Fatal(check)
		}
		store("book.txt", "hello")
		run(0, "add", "book.txt", "--id", "book", "--workspace", name)
		run(0, "project", "build", "grants.form", "--workspace", name)
		if s := run(0, "project", "read", "grants.form", "report.json", "--workspace", name); strings.TrimSpace(s) != "[]" {
			t.Fatal(s)
		}
	}
	run(2, "project", "design", "new", "--prepare", "--provider", "codex")
	run(2, "project", "review", "test", "--submit", "answer.json")
	run(2, "project", "use", "test", "--allow-ai", "--disable-ai")
}

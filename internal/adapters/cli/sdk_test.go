package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/projection"
)

func TestProjectionCommands(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	var out, errout strings.Builder
	run := func(code int, args ...string) string {
		t.Helper()
		out.Reset()
		errout.Reset()
		if got := Run(args, &out, &errout); got != code {
			t.Fatalf("%v: %d %s %s", args, got, errout.String(), out.String())
		}
		return out.String()
	}
	help := run(0, "project", "--help") + errout.String()
	for _, name := range []string{"list", "build", "status", "read"} {
		if !strings.Contains(help, "genesis project "+name) {
			t.Fatalf("missing help for %s", name)
		}
	}
	var defs []projection.Descriptor
	if json.Unmarshal([]byte(run(0, "project", "list", "--json")), &defs) != nil || len(defs) != 3 {
		t.Fatal(defs)
	}
	runInitOK(t, "library")
	if err := os.WriteFile("source.txt", []byte("An example."), 0600); err != nil {
		t.Fatal(err)
	}
	run(0, "add", "source.txt", "--workspace", "library", "--id", "sample")
	if s := run(0, "project", "build", "--workspace", "library", "knowledge", "--plan"); !strings.Contains(s, "depends") {
		t.Fatal(s)
	}
	if _, err := os.Stat(filepath.Join("library", "projections", "runtime")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	t.Chdir("library")
	var rep projection.Report
	if err := json.Unmarshal([]byte(run(0, "project", "build", "knowledge", "--workers", "2", "--json")), &rep); err != nil || rep.Status != "published" {
		t.Fatal(err, rep)
	}
	if got := run(0, "project", "read", "knowledge", "index.md"); !strings.Contains(got, "[Artefakty](catalog.json)") {
		t.Fatal(got)
	}
	if got := run(0, "project", "status", "knowledge"); !strings.Contains(got, rep.Published.Commit) {
		t.Fatal(got)
	}
	run(1, "project", "read", "knowledge", "--query", "test")
	run(1, "project", "read", "knowledge", "../../source.txt")
	run(1, "project", "build", "../bad")
	run(2, "project", "build", "catalog", "--workers", "0")
	run(2, "project", "read", "knowledge")
	run(2, "project", "read", "knowledge", "index.md", "--query", "test")
}

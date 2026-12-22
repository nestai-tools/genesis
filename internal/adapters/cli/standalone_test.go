package cli

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/instance"
	"github.com/nestai-tools/genesis/projection"
)

func TestStandalonePublicationAndInstance(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"XDG_DATA_HOME", "XDG_CONFIG_HOME", "APPDATA"} {
		t.Setenv(key, home)
	}
	t.Chdir(t.TempDir())
	runInitOK(t, "source")
	runInitOK(t, "other")
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(ok bool, args ...string) {
		t.Helper()
		var stderr bytes.Buffer
		if code := Run(args, io.Discard, &stderr); (code == 0) != ok {
			t.Fatalf("%v: %d %s", args, code, stderr.String())
		}
	}
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Tester", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(dir string) {
		git(dir, "add", ".")
		git(dir, "commit", "-qm", "save")
	}
	const recipe = `{"schema":"genesis.projection/v1","id":"index","version":"1.0.0","description":"List","outputs":[{"source":"entities","path":"items.json","fields":["id","label"]}]}`
	write("sample.txt", "Hello world.")
	for _, ws := range []string{"source", "other"} {
		run(true, "add", "sample.txt", "--workspace", ws, "--id", "sample")
	}
	write("recipe.json", recipe)
	write("schema.json", `{"schema":"genesis.instance/v1","graph_only":true,"fields":{},"extraction":"off"}`)
	head := git("source", "rev-parse", "HEAD")
	run(true, "project", "init", "project", "--from", "recipe.json")
	run(false, "project", "init", "project", "--from", "recipe.json")
	publish := []string{"project", "publish", "project", "--workspace", "source"}
	run(false, publish...)
	commit("project")
	sourceRevision := git("project", "rev-parse", "HEAD")
	release := runJSON[projection.Report](t, publish...)
	if release.Status != "published" || release.Published.ProjectCommit != sourceRevision || release.Published.Commit != head {
		t.Fatal(release)
	}
	commit("project")
	if r := runJSON[projection.Report](t, publish...); r.Status != "current" {
		t.Fatal(r)
	}
	run(false, "project", "publish", "project", "--workspace", "other")
	args := []string{"--workspace", "source", "--project-dir", "project", "--instance-dir", "private"}
	run(false, "instance", "create", "one", "--projection", "index", "--schema", "schema.json", "--workspace", "other", "--project-dir", "project", "--instance-dir", "private")
	do := func(cmd string, options ...string) instance.Result {
		t.Helper()
		return runJSON[instance.Result](t, append(append([]string{"instance", cmd, "one"}, args...), options...)...)
	}
	created := do("create", "--projection", "index", "--schema", "schema.json")
	if created.ProjectCommit != sourceRevision || created.WorkspaceCommit != head || created.Generation != release.Published.Generation {
		t.Fatal(created)
	}
	run(true, append([]string{"instance", "graph", "add-node", "one", "--id", "new", "--type", "Note", "--label", "Private", "--revision", "1"}, args...)...)
	run(false, append([]string{"instance", "record", "one", "--event", "stale", "--revision", "1"}, args...)...)
	run(false, append([]string{"instance", "read", "another"}, args...)...)
	commit("private")
	if git("private", "ls-files", "instance.json") != "instance.json" {
		t.Fatal("missing state")
	}
	write("project/projection.json", strings.Replace(recipe, "1.0.0", "1.1.0", 1))
	run(false, publish...)
	commit("project")
	second := runJSON[projection.Report](t, publish...)
	commit("project")
	for _, name := range []string{"project", "private"} {
		git(".", "clone", "-q", "--no-hardlinks", name, name+"-copy")
	}
	args[3], args[5] = "project-copy", "private-copy"
	read := func() instance.Result {
		return runJSON[instance.Result](t, append([]string{"instance", "graph", "read", "one"}, args...)...)
	}
	if r := read(); r.Generation != created.Generation || len(r.Graph.Nodes) != 1 || r.Graph.Nodes[0].Label != "Private" {
		t.Fatal(r)
	}
	m := do("migrate")
	if m.Status != "planned" || m.Migration.To.Generation != second.Published.Generation {
		t.Fatal(m)
	}
	do("migrate", "--apply", "--revision", "2", "--migration", m.Migration.Token)
	if r := read(); r.Version != "1.1.0" || r.Revision != 3 || len(r.Graph.Nodes) != 1 || r.Graph.Nodes[0].ID != "new" {
		t.Fatal(r)
	}
	if git("source", "rev-parse", "HEAD") != head || git("source", "status", "--porcelain") != "" || git("project-copy", "status", "--porcelain") != "" {
		t.Fatal("instance edits affected another repo")
	}
	run(true, "project", "init", "plain", "--from", "recipe.json", "--no-git")
	run(true, "project", "publish", "plain", "--workspace", "source")
	run(true, "instance", "create", "two", "--workspace", "source", "--project-dir", "plain", "--instance-dir", "local", "--no-git", "--projection", "index", "--schema", "schema.json")
	for _, name := range []string{"plain/.git", "local/.git", "source/.genesis/instances", "source/projections/runtime"} {
		if _, err := os.Stat(filepath.FromSlash(name)); !os.IsNotExist(err) {
			t.Fatal(name, err)
		}
	}
}

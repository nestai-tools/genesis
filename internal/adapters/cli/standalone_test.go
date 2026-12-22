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

const exampleRecipe = `{"schema":"genesis.projection/v1","id":"index","version":"1.0.0","description":"List","outputs":[{"source":"entities","path":"items.json","fields":["id","label"]}]}`

func workspaceFixture(t *testing.T) (func(bool, ...string), func(string, ...string) string, func(string)) {
	t.Helper()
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
	write("sample.txt", "Hello world.")
	for _, ws := range []string{"source", "other"} {
		run(true, "add", "sample.txt", "--workspace", ws, "--id", "sample")
	}
	write("recipe.json", exampleRecipe)
	write("schema.json", `{"schema":"genesis.instance/v1","graph_only":true,"fields":{},"extraction":"off"}`)
	return run, git, commit
}

func TestStandalonePublicationAndInstance(t *testing.T) {
	run, git, commit := workspaceFixture(t)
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
	if err := os.WriteFile("project/projection.json", []byte(strings.Replace(exampleRecipe, "1.0.0", "1.1.0", 1)), 0600); err != nil {
		t.Fatal(err)
	}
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
func TestWorkspaceProjectionAndPrivateRepository(t *testing.T) {
	run, git, commit := workspaceFixture(t)
	before := git("source", "rev-parse", "HEAD")
	run(false, "project", "init", "mismatch", "--workspace", "source", "--from", "recipe.json")
	run(true, "project", "init", "index", "--workspace", "source", "--from", "recipe.json")
	run(false, "project", "import", "recipe.json", "--workspace", "source")
	run(true, "project", "import", "recipe.json", "--workspace", "other")
	run(false, "project", "init", "index", "--workspace", "other", "--from", "recipe.json")
	const folder = "source/projections/index"
	if git(folder, "rev-parse", "--show-toplevel") != git("source", "rev-parse", "--show-toplevel") {
		t.Fatal("nested projection Git")
	}
	publish := []string{"project", "build", "index", "--workspace", "source", "--json"}
	run(false, publish...)
	commit("source")
	code := git("source", "rev-parse", "HEAD")
	if defs := runJSON[[]projection.Descriptor](t, "project", "list", "--workspace", "source", "--json"); len(defs) != 4 || defs[3].ID != "index" {
		t.Fatal(defs)
	}
	r := runJSON[projection.Report](t, publish...)
	if r.Status != "published" || r.Published.ProjectCommit != code || r.Published.Commit != before {
		t.Fatal(r)
	}
	commit("source")
	second := runJSON[projection.Report](t, publish...)
	if second.Status != "current" || second.Published.Generation != r.Published.Generation {
		t.Fatal(second)
	}
	run(true, "instance", "create", "one", "--workspace", "source", "--projection", "index", "--schema", "schema.json")
	run(true, "instance", "create", "offline", "--workspace", "source", "--projection", "index", "--schema", "schema.json", "--no-git")
	run(true, "instance", "graph", "add-node", "one", "--workspace", "source", "--id", "x", "--revision", "1", "--type", "Note", "--label", "Private")
	if list := runJSON[instance.Result](t, "instance", "list", "--workspace", "source"); strings.Join(list.Instances, ",") != "offline,one" {
		t.Fatal(list)
	}
	if _, err := os.Stat("source/instances/offline/.git"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	git("source", "add", ".")
	if git("source", "status", "--porcelain") != "" || git("source", "ls-files", "instances") != "" {
		t.Fatal("private state entered workspace")
	}
	commit("source/instances/one")
	git(".", "clone", "-q", "--no-hardlinks", "source", "copy")
	if _, err := os.Stat("copy/instances/one"); !os.IsNotExist(err) {
		t.Fatal("copied private instance")
	}
	if _, err := projection.OpenRelease("copy", "index"); err != nil {
		t.Fatal(err)
	}
	git(".", "clone", "-q", "--no-hardlinks", "source/instances/one", "copy/instances/one")
	t.Chdir("copy/instances/one")
	read := runJSON[instance.Result](t, "instance", "graph", "read", "one")
	if read.Revision != 2 || len(read.Graph.Nodes) != 1 || read.Graph.Nodes[0].Label != "Private" {
		t.Fatal(read)
	}
}

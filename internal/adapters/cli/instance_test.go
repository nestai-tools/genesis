package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/instance"
)

func TestInstanceCLI(t *testing.T) {
	samples, err := filepath.Abs("../../../docs/examples/grants")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("APPDATA", home)
	t.Setenv("GENESIS_INDEX_ENV", filepath.Join(home, "missing"))
	t.Chdir(t.TempDir())
	runInitOK(t, "demo")
	runJSON[any](t, "add", filepath.Join(samples, "zasady.md"), "--id", "rules", "--workspace", "demo", "--json")
	runJSON[any](t, "project", "build", "knowledge", "--workspace", "demo", "--json")
	do := func(cmd string, args ...string) instance.Result {
		t.Helper()
		return runJSON[instance.Result](t, append([]string{"instance", cmd, "grant", "--workspace", "demo"}, args...)...)
	}
	if r := do("create", "--projection", "knowledge", "--schema", filepath.Join(samples, "instance.json")); r.Revision != 1 {
		t.Fatal(r)
	}
	if r := do("update", "--revision", "1", "--values", filepath.Join(samples, "values.json"), "--complete"); len(r.Findings) != 0 || len(r.Pending) != 13 {
		t.Fatal(r)
	}
	if r := do("validate"); r.Status != "consistent" {
		t.Fatal(r)
	}
	if r := do("impact", "--path", "task/t1"); !slices.Equal(r.Impact, []string{"result/t1", "summary"}) {
		t.Fatal(r)
	}
	if r := do("context", "--path", "summary", "--mode", "hybrid"); r.Context == nil || len(r.Context.Omitted) != 0 {
		t.Fatal(r.Context)
	}
	if r := do("update", "--revision", "2", "--set", `{"total":2000}`); len(r.Findings) != 1 {
		t.Fatal(r)
	}
	task := do("extract", "--pending-only", "--path", "task/t1", "--prepare").Task
	if task == nil {
		t.Fatal("missing agent task")
	}
	if err := os.WriteFile("answer.json", []byte(`{"fields":[{"path":"task/t1","facts":[]}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if r := do("extract", "--pending-only", "--path", "task/t1", "--submit", "answer.json", "--ticket", task.Ticket); r.Revision != 4 {
		t.Fatal(r)
	}
	do("record", "--event", "section.open", "--revision", "4", "--actor", "reader")
	if r := do("history", "--offset", "4"); len(r.Events) != 1 || r.Events[0].Actor != "reader" {
		t.Fatal(r)
	}
	if r := do("read", "--path", "total"); string(r.Values["total"].Data) != "2000" {
		t.Fatal(r)
	}
	if r := do("migrate", "--schema", filepath.Join(samples, "instance.json")); r.Status != "unchanged" {
		t.Fatal(r)
	}
	for _, args := range [][]string{{"extract", "grant", "--watch"}, {"extract", "grant", "--ticket", "abc"}, {"validate", "grant", "--ai", "--prepare"}, {"context", "grant", "--ai"}, {"create", "grant"}} {
		var err bytes.Buffer
		if code := Run(append([]string{"instance"}, args...), io.Discard, &err); code != 2 || !strings.Contains(err.String(), "instance.") {
			t.Fatal(code, err.String())
		}
	}
}

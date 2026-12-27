package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
	if r := do("read", "--path", "total"); r.Values["total"].Data.String() != "2000" {
		t.Fatal(r)
	}
	if r := do("migrate", "--schema", filepath.Join(samples, "instance.json")); r.Status != "unchanged" {
		t.Fatal(r)
	}
	graph := func(cmd string, args ...string) instance.Result {
		t.Helper()
		return runJSON[instance.Result](t, append([]string{"instance", "graph", cmd, "grant", "--workspace", "demo"}, args...)...)
	}
	rev := do("read").Revision
	r := graph("add-node", "--revision", strconv.Itoa(rev), "--id", "new", "--type", "Location", "--label", "Library", "--property", "floor=3", "--actor", "author")
	if r.Revision != rev+1 || r.ElementID != "new" {
		t.Fatal(r)
	}
	g := graph("read", "--view", "extension").Graph
	if len(g.Nodes) != 1 || g.Nodes[0].CreatedBy != "author" || g.Nodes[0].Properties["floor"] != "3" {
		t.Fatal(g)
	}
	if task := runJSON[instance.Result](t, "ask", "What is here?", "--workspace", "demo", "--instance", "grant", "--view", "extension", "--prepare").Task; task == nil || !strings.Contains(task.Prompt, "Library") {
		t.Fatal(task)
	}
	if task := do("generate", "--target", "new", "--intent", "Add a clock", "--prepare").Task; task == nil || !strings.Contains(task.Prompt, "Library") {
		t.Fatal(task)
	}
	if got := runJSON[instance.Result](t, "instance", "impact", "--projection", "knowledge", "--workspace", "demo"); got.Total != 1 || got.Reports[0].Status != "unchanged" {
		t.Fatal(got)
	}
	ex := []string{"instance", "graph", "export", "grant", "--workspace", "demo", "--format", "html", "--out", "graph.html"}
	var errOut bytes.Buffer
	if Run(ex, io.Discard, &errOut) != 0 {
		t.Fatal(errOut.String())
	}
	if Run(ex, io.Discard, &errOut) == 0 {
		t.Fatal("overwrote an existing file")
	}
	if b, err := os.ReadFile("graph.html"); err != nil || !bytes.Contains(b, []byte("Library")) || !bytes.Contains(b, []byte("<!doctype html>")) {
		t.Fatal("invalid HTML", err)
	}
	for _, args := range [][]string{{"extract", "grant", "--watch"}, {"extract", "grant", "--ticket", "abc"}, {"validate", "grant", "--ai", "--prepare"}, {"context", "grant", "--ai"}, {"create", "grant"}} {
		var err bytes.Buffer
		if code := Run(append([]string{"instance"}, args...), io.Discard, &err); code != 2 || !strings.Contains(err.String(), "instance.") {
			t.Fatal(code, err.String())
		}
	}
}

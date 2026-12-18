package instance

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
)

func publish(t *testing.T, e Engine, version string, files projection.Files) {
	t.Helper()
	def := projection.Definition{Descriptor: projection.Descriptor{ID: "form", Version: version, Inputs: []string{"test"}, Outputs: sortedKeys(files)},
		Build:    func(context.Context, projection.Input) (projection.Files, error) { return files, nil },
		Validate: func(context.Context, projection.Input, projection.Files) error { return nil }}
	r := projection.Runtime{Root: e.Root, Definitions: []projection.Definition{def}}
	_, err := r.Run(t.Context(), projection.Snapshot{ID: "test-" + version, Commit: "commit-" + version, Values: map[string]string{"test": version}}, projection.Options{Target: "form"})
	if err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) Engine {
	t.Helper()
	t.Setenv("GENESIS_INDEX_ENV", filepath.Join(t.TempDir(), "missing"))
	root, err := workspace.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := Engine{Root: root}
	publish(t, e, "1", projection.Files{"guide.md": "Original requirements"})
	return e
}

func run(t *testing.T, e Engine, cmd string, q Request) Result {
	t.Helper()
	if q.ID == "" {
		q.ID = "one"
	}
	r, err := e.Run(t.Context(), cmd, q)
	if err != nil {
		t.Fatalf("%s: %v", cmd, err)
	}
	return r
}

func create(t *testing.T, e Engine, d Definition) Result {
	t.Helper()
	return run(t, e, "create", Request{Name: "form", Options: Options{Definition: &d}})
}

func patch(t *testing.T, rev int, raw string) Request {
	t.Helper()
	q := Request{ID: "one", Revision: rev}
	if err := json.Unmarshal([]byte(raw), &q.Values); err != nil {
		t.Fatal(err)
	}
	return q
}

func basic() Definition {
	return Definition{Schema: Schema, Fields: map[string]Field{
		"x":       {Type: "string", Label: "Plan", Sources: []string{"guide.md"}},
		"y":       {Type: "string", Label: "Summary", DependsOn: []string{"x", "private"}},
		"z":       {Type: "string", Label: "Result", DependsOn: []string{"y"}},
		"private": {Type: "string", Label: "Contact", Private: true},
	}}
}

func TestIsolationConcurrentEditsAndEvents(t *testing.T) {
	e := setup(t)
	d := basic()
	a := create(t, e, d)
	if a.Revision != 1 || a.Workspace == "" || a.Version != "1" {
		t.Fatal(a)
	}
	run(t, e, "create", Request{ID: "two", Name: "form", Options: Options{Definition: &d}})
	if got := run(t, e, "list", Request{}).Instances; !slices.Equal(got, []string{"one", "two"}) {
		t.Fatal(got)
	}
	if _, err := e.Run(t.Context(), "create", Request{ID: "one", Name: "form", Options: Options{Definition: &d}}); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	for _, id := range []string{"../no", "UPPER", "foo.bar", "con", "nul", "COM9"} {
		if _, err := e.Run(t.Context(), "read", Request{ID: id}); err == nil || errors.Is(err, ErrNotFound) {
			t.Errorf("accepted id %s", id)
		}
	}
	if _, err := e.Run(t.Context(), "update", patch(t, 1, `{"x":"valid","z":123}`)); err == nil {
		t.Fatal("mixed update")
	}
	errs := make(chan error, 2)
	for _, raw := range []string{`{"x":"A"}`, `{"x":"B"}`} {
		q := patch(t, 1, raw)
		go func() { _, err := e.Run(t.Context(), "update", q); errs <- err }()
	}
	a1, a2 := <-errs, <-errs
	if (a1 == nil) == (a2 == nil) || !errors.Is(errors.Join(a1, a2), ErrConflict) {
		t.Fatal(a1, a2)
	}
	if len(run(t, e, "read", Request{ID: "two"}).Values) != 0 {
		t.Fatal("shared answers")
	}
	one := run(t, e, "read", Request{})
	if one.Revision != 2 || len(one.Values) != 1 {
		t.Fatal(one)
	}
	if got := run(t, e, "update", Request{Revision: 2, Options: Options{Values: map[string]json.RawMessage{"x": one.Values["x"].Data}}}); got.Status != "unchanged" {
		t.Fatal(got)
	}
	run(t, e, "record", Request{Revision: 2, Options: Options{Actor: "reader", Event: "scene.selected", Note: "tea"}})
	h := run(t, e, "history", Request{Offset: 2, Limit: 1})
	if h.Total != 3 || len(h.Events) != 1 || h.Events[0].Actor != "reader" || h.Events[0].Kind != "interaction.scene.selected" {
		t.Fatal(h)
	}
	r := run(t, e, "update", patch(t, 3, `{"x":null}`))
	if !slices.Equal(r.Impact, []string{"y", "z"}) || len(run(t, e, "read", Request{}).Values) != 0 {
		t.Fatal(r)
	}
	if err := exec.Command("git", "-C", e.Root, "check-ignore", "-q", ".genesis/instances/one.json").Run(); err != nil {
		t.Fatal("private state visible to git", err)
	}
	file := filepath.Join(e.Root, ".genesis", "instances", "one.json")
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, []byte(strings.Replace(string(b), "tea", "coffee", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = e.Run(t.Context(), "read", Request{ID: "one"}); err == nil {
		t.Fatal("undetected corruption")
	}
}

func TestPinnedReleasesAndMigration(t *testing.T) {
	e := setup(t)
	d := basic()
	initial := create(t, e, d)
	run(t, e, "update", patch(t, 1, `{"x":"abc"}`))
	publish(t, e, "2", projection.Files{"guide.md": "New guide"})
	if r := run(t, e, "context", Request{Path: "x"}); r.Generation != initial.Generation || !strings.Contains(compact(r.Context), "Original requirements") {
		t.Fatal(r.Context)
	}
	next := basic()
	next.Fields["x"] = Field{Type: "string", Label: "Too short", MaxLength: 1}
	q := Request{ID: "one", Options: Options{Definition: &next}}
	r := run(t, e, "migrate", q)
	if r.Status != "blocked" || !slices.Equal(r.Migration.Blocked, []string{"x"}) {
		t.Fatal(r)
	}
	q.Revision = 2
	q.Apply = true
	q.Migration = r.Migration.Token
	if _, err := e.Run(t.Context(), "migrate", q); err == nil {
		t.Fatal("invalid migration applied")
	}
	next = basic()
	next.Fields["new"] = Field{Type: "boolean", Label: "Approved", Required: true}
	delete(next.Fields, "z")
	q.Apply = false
	plan := run(t, e, "migrate", q)
	if plan.Status != "planned" || len(plan.Migration.Added) != 1 || len(plan.Migration.Removed) != 1 || len(plan.Findings) != 1 {
		t.Fatal(plan)
	}
	q.Apply = true
	if _, err := e.Run(t.Context(), "migrate", q); !errors.Is(err, ErrConflict) {
		t.Fatal("wrong token", err)
	}
	q.Migration = plan.Migration.Token
	if r := run(t, e, "migrate", q); r.Version != "2" || r.Revision != 3 || r.Status != "migrated" {
		t.Fatal(r)
	}
	r = run(t, e, "context", Request{Path: "x"})
	if !strings.Contains(compact(r.Context), "New guide") || !strings.Contains(compact(r.Context), "abc") {
		t.Fatal(r.Context)
	}
}

func TestPublishedSchemaAndTable(t *testing.T) {
	e := setup(t)
	publish(t, e, "2", projection.Files{"fields.json": `[{"id":"name","label":"Name","description":"Example"},{"id":"other","label":"Other"}]`})
	run(t, e, "create", Request{Name: "form"})
	p := compact(run(t, e, "context", Request{Path: "name"}).Context)
	if !strings.Contains(p, "Example") || strings.Contains(p, "Other") {
		t.Fatal(p)
	}
	d := basic()
	publish(t, e, "3", projection.Files{"instance.json": compact(d), "guide.md": "ok"})
	r := run(t, e, "create", Request{ID: "second", Name: "form"})
	if r.DefinitionSHA != hash(d) {
		t.Fatal(r)
	}
	if _, err := e.Run(t.Context(), "create", Request{ID: "third", Name: "form", Options: Options{Definition: &d}}); err == nil {
		t.Fatal("overrode published definition")
	}
}

func TestRulesAndRepeatedPaths(t *testing.T) {
	e := setup(t)
	d, err := ParseDefinition([]byte(`{
 "schema":"genesis.instance/v1","fields":{
 "name":{"label":"Task","type":"string","group":"tasks","min_length":1,"max_length":3,"required":true,"depends_on":["cost"]},
 "cost":{"label":"Cost","type":"number","group":"tasks","min":0,"depends_on":["name"]},
 "total":{"label":"Total","type":"number","max":100},
 "start":{"label":"Start","type":"date"},
 "end":{"label":"End","type":"date"},
 "flag":{"label":"Enabled","type":"boolean"},
 "count":{"label":"Count","type":"integer"},
 "choice":{"label":"Decision","type":"string","enum":["yes","no"]}},
 "rules":[{"kind":"sum","target":"total","inputs":["cost"]},{"kind":"after","target":"end","inputs":["start"]},{"kind":"required_if","target":"count","inputs":["flag"],"equals":true}]
 }`))
	if err != nil {
		t.Fatal(err)
	}
	create(t, e, d)
	for _, raw := range []string{`{"name":"a"}`, `{"cost/a/b":1}`, `{"cost/a":-1}`, `{"count":1.1}`, `{"total":101}`, `{"start":"2025-02-29"}`, `{"choice":"?"}`, `{"name/a":"abcd"}`, `{"total":1e300}`} {
		if _, err := e.Run(t.Context(), "update", patch(t, 1, raw)); err == nil {
			t.Fatal(raw)
		}
	}
	r := run(t, e, "update", patch(t, 1, `{"name/a":"żół","cost/a":0.1,"name/b":"b","cost/b":0.2,"total":0.3,"flag":true,"start":"2026-03-01","end":"2026-01-02"}`))
	if len(r.Findings) != 2 || r.Findings[0].Status != "conflict" || r.Findings[1].Status != "missing" {
		t.Fatal(r.Findings)
	}
	if x := run(t, e, "impact", Request{Path: "name/a"}); !slices.Equal(x.Impact, []string{"cost/a", "total"}) {
		t.Fatal(x)
	}
	run(t, e, "update", patch(t, 2, `{"count":0,"end":"2026-03-02"}`))
	if x := run(t, e, "validate", Request{}); x.Status != "consistent" || x.Revision != 3 {
		t.Fatal(x)
	}
	if x := run(t, e, "update", patch(t, 3, `{"cost/a":0.5}`)); len(x.Findings) != 1 || x.Findings[0].Status != "conflict" {
		t.Fatal(x)
	}
}

func TestContextBudgetPrivacyAndSearch(t *testing.T) {
	e := setup(t)
	create(t, e, basic())
	run(t, e, "update", patch(t, 1, `{"x":"once","y":"second","private":"NEVER"}`))
	run(t, e, "record", Request{Revision: 2, Options: Options{Event: "test", Note: "chapter"}})
	q := Request{ID: "one", Path: "z", Budget: 500}
	p := run(t, e, "context", q).Context
	if strings.Contains(compact(p), "NEVER") || strings.Contains(compact(p), "chapter") || !strings.Contains(compact(p), "once") || p.Tokens < projection.Tokens(compact(p.Items)) {
		t.Fatal(p)
	}
	q.Budget = p.Tokens - 1
	p = run(t, e, "context", q).Context
	if len(p.Omitted) == 0 || p.Tokens > q.Budget {
		t.Fatal(p)
	}
	q.Budget = 1
	if _, err := e.Run(t.Context(), "context", q); err == nil {
		t.Fatal("ignored budget")
	}
	q.Budget = 4000
	q.IncludeHistory = true
	q.Exclude = []string{"x"}
	q.Mode = "agentic"
	w := run(t, e, "context", q)
	if w.Task == nil || strings.Contains(w.Task.Prompt, "NEVER") || strings.Contains(w.Task.Prompt, "once") || !strings.Contains(w.Task.Prompt, "chapter") {
		t.Fatal(w.Task)
	}
	e.Generate = func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		return json.RawMessage(`{"queries":["tea"]}`), nil
	}
	if p := run(t, e, "context", q).Context; !strings.Contains(compact(p.Omitted), "snapshot differs") {
		t.Fatal(p)
	}
}

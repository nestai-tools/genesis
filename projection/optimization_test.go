package projection_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	p "github.com/nestai-tools/genesis/projection"
)

func compileRecipe(t *testing.T, recipe p.Recipe, model string) []p.Definition {
	t.Helper()
	b, err := p.Pack(recipe, nil)
	if err != nil {
		t.Fatal(err)
	}
	defs, err := b.Compile(model)
	if err != nil {
		t.Fatal(err)
	}
	return defs
}

func TestRecipeSelectiveMarkdownAndFiles(t *testing.T) {
	recipe := recipe("atlas")
	recipe.Outputs[0].Types = []string{"Location"}
	recipe.Outputs[0].Markdown = "atlas.md"
	r := p.Runtime{Root: t.TempDir(), Definitions: compileRecipe(t, recipe, "")}
	_, scope, err := r.SourceFilters(recipe.ID)
	if err != nil || scope == nil || scope.Types[0] != "Location" {
		t.Fatal(err, scope)
	}
	run := func(id, rows string, rebuild bool) p.Report {
		t.Helper()
		report, err := r.Run(t.Context(), p.Snapshot{Commit: id, ID: id, Values: map[string]string{"entities": rows}}, p.Options{Target: "atlas", Rebuild: rebuild})
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	a := `{"id":"a","label":"A_1\\n## [2]","type":"Location"}`
	b := `{"id":"b","label":"B","type":"Location"}`
	first := run("one", "["+a+","+b+"]", false)
	if first.Metrics["atlas"].MarkdownRendered != 2 {
		t.Fatal(first.Metrics)
	}
	unrelated := run("two", "["+a+","+strings.Replace(b, "{", `{"hidden":5,`, 1)+`,{"id":"z","type":"Character"}]`, false)
	if unrelated.Actions["atlas"] != "reuse" || unrelated.Metrics["atlas"].MarkdownReused != 2 {
		t.Fatal(unrelated)
	}
	if unrelated.SharedFiles > 0 {
		f1, err := os.Stat(filepath.Join(r.Root, first.Directory, "atlas.md"))
		if err != nil {
			t.Fatal(err)
		}
		f2, err := os.Stat(filepath.Join(r.Root, unrelated.Directory, "atlas.md"))
		if err != nil || !os.SameFile(f1, f2) || f2.Mode().Perm()&0222 != 0 {
			t.Fatal("expected immutable shared file", err)
		}
	}
	changed := "[" + strings.Replace(b, "B", "Changed", 1) + "," + a + "]"
	delta := run("three", changed, false)
	if m := delta.Metrics["atlas"]; m.MarkdownReused != 1 || m.MarkdownRendered != 1 || delta.Actions["atlas"] != "delta" {
		t.Fatal(delta.Metrics)
	}
	before, err := p.OpenRelease(r.Root, "atlas")
	if err != nil {
		t.Fatal(err)
	}
	rebuilt := run("three", changed, true)
	after, err := p.OpenRelease(r.Root, "atlas")
	if err != nil || rebuilt.Metrics["atlas"].MarkdownRendered != 2 || !maps.Equal(before.Files, after.Files) {
		t.Fatal(err, rebuilt)
	}
	deleted := run("four", "["+a+"]", false)
	if m := deleted.Metrics["atlas"]; m.MarkdownRendered != 0 || m.MarkdownReused != 1 {
		t.Fatal(m)
	}
	pinned, err := p.OpenPinned(r.Root, *first.Published)
	if err != nil || !strings.Contains(pinned.Files["atlas.md"], "2 records") {
		t.Fatal(err)
	}
}

func TestRecipeSharesOnlyIdenticalTransforms(t *testing.T) {
	a := recipe("one")
	a.Outputs[0].Markdown = "one.md"
	a.Outputs[0].Enrich = []string{"note"}
	a.Outputs[0].Instructions = "annotate"
	calls := 0
	r := p.Runtime{Root: t.TempDir(), Generate: func(context.Context, string, string, json.RawMessage) (json.RawMessage, error) {
		calls++
		return []byte(`{"items":[{"row":0,"note":"example"}]}`), nil
	}}
	run := func(model string) p.Report {
		t.Helper()
		r.Definitions = compileRecipe(t, a, model)
		rep, err := r.Run(t.Context(), p.Snapshot{Commit: "head", ID: "snap", Values: map[string]string{"entities": `[{"id":"a","label":"A"}]`}}, p.Options{Target: a.ID})
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	if m := run("model-one").Metrics["one"]; m.Calls != 1 || m.PromptBytes == 0 || m.ResponseBytes == 0 {
		t.Fatal(m)
	}
	a.ID = "two"
	a.Outputs[0].Path = "other.json"
	a.Outputs[0].Markdown = "other.md"
	got := run("model-one")
	if calls != 1 || got.Actions["two"] != "shared" || got.Metrics["two"].MarkdownRendered != 0 {
		t.Fatal(got, calls)
	}
	pub, err := p.OpenRelease(r.Root, "two")
	if err != nil || !strings.HasPrefix(pub.Files["other.md"], "# other.json\n") || !strings.Contains(pub.Files["other.json"], "example") {
		t.Fatal(err, pub.Files)
	}
	a.ID = "three"
	run("model-two")
	if calls != 2 {
		t.Fatal("shared across models")
	}
	a.ID = "four"
	a.Outputs[0].Instructions = "another task"
	run("model-two")
	if calls != 3 {
		t.Fatal("shared across prompts")
	}
}

func TestSDKAdapterFileDependencies(t *testing.T) {
	r := library(t.TempDir())
	count := 0
	r.Materializers = []p.Materializer{{
		ID: "graph", Version: "1", Key: "namespace", Inputs: []string{"text.md"},
		Prepare: func(_ context.Context, f p.Files) (json.RawMessage, error) {
			if len(f) != 1 || f["text.md"] == "" {
				return nil, fmt.Errorf("adapter got undeclared data %v", f)
			}
			count++
			return json.Marshal(f["text.md"])
		},
		Validate: func(context.Context, json.RawMessage) error { return nil },
		Discard:  func(context.Context, json.RawMessage) error { return nil },
	}}
	run := func(text, title string) string {
		t.Helper()
		s := snapshot(text)
		s.Values["title"] = title
		s.ID += title
		rep, err := r.Run(t.Context(), s, p.Options{Target: "layout"})
		if err != nil {
			t.Fatal(err)
		}
		return rep.Actions["adapter:graph"]
	}
	if run("a", "A") != "prepare" || run("a", "B") != "reuse" || run("b", "B") != "prepare" || count != 2 {
		t.Fatal(count)
	}
	r.Materializers[0].Inputs = []string{"missing.md"}
	if _, err := r.Run(t.Context(), snapshot("abc"), p.Options{Target: "layout", Plan: true}); err == nil {
		t.Fatal("accepted undeclared input")
	}
}

func TestGoFilteredInputsAndSharedDependency(t *testing.T) {
	r := library(t.TempDir())
	r.Definitions[0].Filters = map[string]p.Filter{"title": {Types: []string{"Person"}, Fields: []string{"label"}}}
	r.Definitions[0].ShareKey = "title-v1"
	run := func(target, data string) p.Report {
		t.Helper()
		s := snapshot("text")
		s.Values["title"] = data
		rep, err := r.Run(t.Context(), s, p.Options{Target: target})
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	key := `[{"label":"A","type":"Person","unrelated":5}]`
	run("title", key)
	if got := run("layout", strings.Replace(key, "5", "8", 1)); got.Actions["title"] != "shared" {
		t.Fatal(got)
	}
	pub, err := p.OpenRelease(r.Root, "layout")
	if err != nil || pub.Files["title.md"] != `[{"label":"A"}]` {
		t.Fatal(pub, err)
	}
}

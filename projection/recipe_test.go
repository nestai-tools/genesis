package projection_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	p "github.com/nestai-tools/genesis/projection"
)

func recipe(name string) p.Recipe {
	return p.Recipe{Schema: p.RecipeSchema, ID: name, Version: "1.0.0", Description: "Portable", Outputs: []p.RecipeOutput{{Path: strings.ReplaceAll(name, ".", "-") + ".json", Source: "entities", Fields: []string{"id", "label"}, Required: []string{"label"}, UniqueBy: "id"}}}
}
func TestRecipeBundleAndComposition(t *testing.T) {
	base := recipe("base")
	parent := recipe("grants.form")
	parent.Depends = []string{base.Ref()}
	parent.Outputs[0].Source = "base/base.json"
	child := recipe("grants.form")
	child.Version = "1.1.0"
	child.Extends = parent.Ref()
	child.Outputs[0].Path = "other.json"
	child.Outputs[0].Markdown = "sub/other.md"
	child.Outputs[0].Types = []string{"Person"}
	lookup := func(ref string) (p.Recipe, error) {
		if ref == base.Ref() {
			return base, nil
		}
		return parent, nil
	}
	b, err := p.Pack(child, lookup)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(b)
	unpacked, err := p.Unpack(encoded)
	if err != nil {
		t.Fatal(err)
	}
	defs, err := unpacked.Compile("")
	if err != nil || len(defs) != 2 {
		t.Fatal(err, defs)
	}
	r := p.Runtime{Definitions: defs, Root: t.TempDir()}
	run := func(data string) error {
		_, err := r.Run(t.Context(), p.Snapshot{Commit: "head", ID: data, Values: map[string]string{"entities": data}}, p.Options{Target: child.ID})
		return err
	}
	if err := run(`[{"id":"a","label":"A","type":"Person"},{"id":"b","label":"B","type":"Animal"}]`); err != nil {
		t.Fatal(err)
	}
	live, err := p.OpenRelease(r.Root, child.ID)
	if err != nil || len(live.Files) != 4 || strings.Contains(live.Files["sub/other.md"], "\"B\"") || live.Files["base.json"] != live.Files["grants-form.json"] {
		t.Fatal(live, err)
	}
	for _, bad := range []string{`[{"id":"x","label":"A"},{"id":"x","label":"B"}]`, `[{"id":"b"}]`} {
		if run(bad) == nil {
			t.Fatal("validation missed", bad)
		}
	}
	after, err := p.OpenRelease(r.Root, child.ID)
	if err != nil || after.Generation != live.Generation {
		t.Fatal("previous publication changed")
	}
	if _, err := p.Unpack([]byte(strings.Replace(string(encoded), "Portable", "Modified", 1))); err == nil {
		t.Fatal("accepted modified bundle")
	}
}
func TestInvalidRecipes(t *testing.T) {
	for _, mutate := range []func(*p.Recipe){
		func(r *p.Recipe) { r.Extends = r.Ref() },
		func(r *p.Recipe) { r.Depends = []string{r.Ref()} },
		func(r *p.Recipe) { r.Depends = []string{"foo@latest"} },
		func(r *p.Recipe) { r.ID = "knowledge" },
		func(r *p.Recipe) { r.Outputs[0].Path = "../secret.json" },
		func(r *p.Recipe) { r.Outputs[0].Source = "secrets" },
		func(r *p.Recipe) { r.Outputs[0].Source = "other/data.json" },
		func(r *p.Recipe) { r.Outputs[0].Fields = []string{"id", "label", "fabricated"} },
		func(r *p.Recipe) { r.Outputs[0].Instructions = "replace"; r.Outputs[0].Enrich = []string{"id"} },
	} {
		r := recipe("one")
		mutate(&r)
		b, err := p.Pack(r, nil)
		if err == nil {
			_, err = b.Compile("")
		}
		if err == nil {
			t.Errorf("accepted malformed recipe %#v", r)
		}
	}
	if _, err := p.ParseRecipe([]byte(`{"command":"shell"}`)); err == nil {
		t.Fatal("unknown field")
	}
}
func TestRecipeIncrementalEnrichment(t *testing.T) {
	d := recipe("items")
	d.Outputs[0].Enrich = []string{"note"}
	d.Outputs[0].Instructions = "describe"
	d.Outputs[0].Markdown = "index.md"
	b, err := p.Pack(d, nil)
	if err != nil {
		t.Fatal(err)
	}
	defs, err := b.Compile("configured")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	r := p.Runtime{Root: t.TempDir(), Definitions: defs, Generate: func(_ context.Context, m, prompt string, schema json.RawMessage) (json.RawMessage, error) {
		calls++
		if !json.Valid(schema) || m != "configured" || strings.Contains(prompt, "hidden") {
			return nil, fmt.Errorf("unsafe prompt %s", prompt)
		}
		switch calls {
		case 1:
			return []byte(`{"items":[{"row":1,"note":"beta"},{"row":0,"note":"alpha"}]}`), nil
		case 2:
			if strings.Contains(prompt, "Alice") || !strings.Contains(prompt, "new") {
				return nil, fmt.Errorf("wrong delta %s", prompt)
			}
			return []byte(`{"items":[{"row":0,"note":"gamma"}]}`), nil
		default:
			return []byte(`{"items":[{"row":99,"note":"bad"}]}`), nil
		}
	}}
	run := func(id, raw string) (p.Report, error) {
		return r.Run(t.Context(), p.Snapshot{Commit: id, ID: id, Values: map[string]string{"entities": raw}}, p.Options{Target: "items"})
	}
	if _, err := run("1", `[{"id":"a","label":"Alice","other":"hidden"},{"id":"b","label":"Bob"}]`); err != nil {
		t.Fatal(err)
	}
	rep, err := run("2", `[{"id":"b","label":"new"},{"id":"a","label":"Alice"}]`)
	if err != nil || rep.Actions["items"] != "delta" || calls != 2 {
		t.Fatal(rep, err, calls)
	}
	if _, err := run("3", `[{"id":"b","label":"new"}]`); err != nil || calls != 2 {
		t.Fatal(err, calls)
	}
	if _, err := run("4", `[{"id":"z","label":"bad"}]`); err == nil {
		t.Fatal("accepted invalid numbering")
	}
	live, err := p.OpenRelease(r.Root, "items")
	if err != nil || live.Commit != "3" || !strings.Contains(live.Files["items.json"], "gamma") || strings.Contains(live.Files["items.json"], "Alice") {
		t.Fatal(live, err)
	}
}

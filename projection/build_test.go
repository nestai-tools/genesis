package projection_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/nestai-tools/genesis/projection"
)

func TestBuildCompositionAndReuse(t *testing.T) {
	ctx := t.Context()
	calls := 0
	page := func(name, value string, deps ...string) projection.Page {
		return projection.Page{Path: name, Version: "1", Input: value, Depends: deps, Render: func(in map[string]projection.Output) (string, error) {
			calls++
			for _, d := range deps {
				value += in[d].Content
			}
			return value, nil
		}}
	}
	defs := func(name string) []projection.Page {
		return []projection.Page{page("index.md", "Index", "a.md", "b.md"), page("a.md", name, "shared.md"), page("b.md", "B", "shared.md"), page("shared.md", "Źródło")}
	}
	g, plan, err := projection.Build(ctx, "v1", defs("A"), projection.Generation{}, false)
	if err != nil || calls != 4 || g.Manifest.Resources["index.md"].Total != plan.Tokens {
		t.Fatal(err, calls, plan)
	}
	g2, p, err := projection.Build(ctx, "v2", defs("changed"), g, false)
	if err != nil || calls != 6 || p.Reused != 2 || p.Built != 2 || len(p.Changed) != 2 {
		t.Fatal(err, calls, p)
	}
	fresh, _, err := projection.Build(ctx, "v2", defs("changed"), projection.Generation{}, true)
	if err != nil || !reflect.DeepEqual(g2, fresh) {
		t.Fatal("incremental differs from rebuild", err)
	}
	_, p, err = projection.Build(ctx, "v2", defs("changed"), g2, false)
	if err != nil || p.Reused != 4 || len(p.Changed) != 0 {
		t.Fatal(p, err)
	}
	if projection.Tokens("Żółć!") == 0 || projection.Tokens("Żółć") != 1 {
		t.Fatal("incorrect Unicode estimate")
	}
	for _, bad := range [][]projection.Page{
		{page("../escape.md", "x")}, {page("x.md", "x"), page("x.md", "x")},
		{page("a.md", "a", "b.md"), page("b.md", "b", "a.md")}, {page("x.md", "x", "missing.md")},
		{{Path: "error.md", Version: "1", Render: func(map[string]projection.Output) (string, error) { return "", fmt.Errorf("abort") }}},
	} {
		if out, _, err := projection.Build(ctx, "v", bad, g, false); err == nil || len(out.Files) > 0 {
			t.Fatal("partial output", bad)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := projection.Build(cancelled, "v", defs("A"), g, false); err == nil {
		t.Fatal("cancelled build succeeded")
	}
}

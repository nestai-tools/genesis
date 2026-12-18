package cli

import (
	"io"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func TestRefinementCLI(t *testing.T) {
	home := t.TempDir()
	t.Setenv("APPDATA", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_DATA_HOME", home)
	t.Chdir(t.TempDir())
	runInitOK(t, "demo")
	if r := runJSON[analysis.RefineResult](t, "refine", "registry"); r.Status != "unconfigured" {
		t.Fatal(r)
	}
	if r := runJSON[analysis.RefineResult](t, "refine", "run", "--mode", "off", "--workspace", "demo"); r.Stop != "off" {
		t.Fatal(r)
	}
	if r := runJSON[analysis.RefineResult](t, "refine", "list", "--workspace", "demo"); r.Status != "complete" {
		t.Fatal(r)
	}
	if r := runJSON[analysis.RefineResult](t, "refine", "discover", "--workspace", "demo", "--prepare"); r.Stop != "no_work" {
		t.Fatal(r)
	}
	for _, args := range [][]string{{"run", "--mode", "auto-apply"}, {"review", "id", "--ai", "--prepare"}, {"accept"}, {"discover", "--submit", "answer.json"}, {"run", "--ai", "--limit", "0"}} {
		if code := Run(append([]string{"refine"}, args...), io.Discard, io.Discard); code != 2 {
			t.Fatal(args, code)
		}
	}
}

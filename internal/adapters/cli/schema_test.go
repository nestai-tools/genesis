package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func TestSchemaSizeWarningInCLI(t *testing.T) {
	w := &analysis.SchemaSizeStats{Bytes: 95992, LimitBytes: 96000, BlockedProposals: 2, TypeNames: 1, Documents: 3}
	proposal := analysis.SchemaProposal{ID: "sample", History: []analysis.SchemaDecision{
		{Actor: "genesis", Decision: "ambiguous", Reason: "schema exceeds 96 KB"},
	}}
	var schema, status bytes.Buffer
	printSchema(&schema, analysis.SchemaResult{Version: 1, SizeWarning: w, State: &analysis.SchemaState{Proposals: []analysis.SchemaProposal{proposal}}})
	showStatus(&status, analysis.WorkspaceStatus{SchemaVersion: 1, SchemaSizeWarning: w})
	for _, out := range []*bytes.Buffer{&schema, &status} {
		if !bytes.Contains(out.Bytes(), []byte("size limit blocked 2 proposals")) || !bytes.Contains(out.Bytes(), []byte("95992/96000 bytes")) {
			t.Fatal(out.String())
		}
	}
	if !bytes.Contains(schema.Bytes(), []byte("ambiguous · size limit")) {
		t.Fatal(schema.String())
	}
}

func TestSchemaCLIProfilesAndPortability(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "nabor", "--profile", "grants,legal")
	runInitOK(t, "copy")
	for _, client := range []string{".agents", ".claude"} {
		readFile(t, filepath.Join("nabor", client, "skills", "genesis-schema", "SKILL.md"))
	}
	first := runJSON[analysis.SchemaResult](t, "schema", "show", "--workspace", "nabor", "--json")
	if first.Version != 1 || first.State.Active.Profiles["legal"] == "" || first.State.Active.Profiles["grants"] == "" {
		t.Fatal(first)
	}
	if r := runJSON[analysis.SchemaResult](t, "schema", "show", "--workspace", "copy", "--json"); r.Status != "disabled" {
		t.Fatal(r)
	}
	raw := runJSON[json.RawMessage](t, "schema", "export", "--workspace", "nabor")
	if bytes.Contains(raw, []byte("proposals")) || bytes.Contains(raw, []byte("history")) {
		t.Fatal("private fields in export")
	}
	if err := os.WriteFile("portable.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
	restored := runJSON[analysis.SchemaResult](t, "schema", "import", "portable.json", "--workspace", "copy", "--json")
	if restored.Hash != first.Hash {
		t.Fatal(restored)
	}
	extra := runJSON[analysis.SchemaResult](t, "schema", "use", "technical", "--workspace", "copy", "--json")
	if extra.Version != 2 || extra.Hash == first.Hash {
		t.Fatal(extra)
	}
	var stdout, stderr bytes.Buffer
	if Run([]string{"init", "invalid", "--profile", "missing"}, &stdout, &stderr) == 0 {
		t.Fatal("invalid profile")
	}
	if _, err := os.Stat("invalid"); !os.IsNotExist(err) {
		t.Fatal("initialized before validating profiles")
	}
	if err := os.WriteFile("portable.json", append([]byte(`{"command":"external",`), raw[1:]...), 0600); err != nil {
		t.Fatal(err)
	}
	if Run([]string{"schema", "import", "portable.json", "--workspace", "copy"}, &stdout, &stderr) == 0 {
		t.Fatal("accepted unknown property")
	}
	if got := runJSON[analysis.SchemaResult](t, "schema", "show", "--workspace", "copy", "--json"); got.Hash != extra.Hash {
		t.Fatal("failed import changed active profile")
	}
}

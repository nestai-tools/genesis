package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/internal/wire"
)

func TestMarkdownFlags(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "doc")
	t.Chdir("doc")
	for _, test := range []struct {
		args string
		code int
		term string
	}{
		{"project sqlite --status", 0, "SQLite"},
		{"project sqlite --rebuild --json", 0, `"built":0`},
		{"project sqlite --status --rebuild", 2, ""},
		{"retrieve tekst --markdown", 0, "No matches."},
		{"context --markdown tekst --json", 0, `"retrieval":"markdown"`},
		{"context tekst --markdown --type Book", 2, ""},
		{"ask tekst --markdown --prepare", 0, "no_matching_blocks"},
		{"ask tekst --markdown --refine", 2, ""},
		{"ask tekst --markdown --with-links", 2, ""},
		{"ask tekst --markdown --instance foo", 2, ""},
	} {
		var out, stderr bytes.Buffer
		if code := Run(strings.Fields(test.args), &out, &stderr); code != test.code || !strings.Contains(out.String(), test.term) {
			t.Errorf("%s returned %d, stdout %q stderr %q", test.args, code, out.String(), stderr.String())
		}
	}
}

func TestBinaryMarkdownAndLiteralFlags(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "doc")
	t.Chdir("doc")
	if err := os.MkdirAll("notes", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("notes/a.md", []byte("# Opcje\n\n--flatbuffers\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"project", "sqlite", "--flatbuffers"},
		{"project", "sqlite", "--status", "--flatbuffers"},
		{"outline", "notes/a.md", "--flatbuffers"},
		{"retrieve", "opcje", "--markdown", "--flatbuffers"},
		{"rg", "--engine", "sqlite", "--flatbuffers", "--", "--flatbuffers"},
		{"status", "--flatbuffers"},
		{"ask", "opcje", "--prepare", "--markdown", "--flatbuffers"},
	} {
		var buf, stderr bytes.Buffer
		var doc map[string]any
		code := Run(args, &buf, &stderr)
		if err := wire.Unmarshal(buf.Bytes(), &doc); err != nil || code != 0 || doc == nil {
			t.Fatal(args, code, stderr.String(), err)
		}
		if args[0] == "rg" && len(doc["matches"].([]any)) != 1 {
			t.Fatal(doc)
		}
	}
	var buf, stderr bytes.Buffer
	if code := Run([]string{"status", "--json", "--flatbuffers"}, &buf, &stderr); code == 0 || buf.Len() > 0 {
		t.Fatal(code, stderr.String())
	}
	if code := Run([]string{"status", "--json"}, &buf, &stderr); code != 0 || !json.Valid(buf.Bytes()) {
		t.Fatal(code, stderr.String())
	}
}

func TestNativeWorkspaceLifecycle(t *testing.T) {
	isolatedConfig(t)
	t.Chdir(t.TempDir())
	run := func(dest any, args ...string) {
		t.Helper()
		var buf, stderr bytes.Buffer
		code := Run(append(args, "--flatbuffers"), &buf, &stderr)
		if err := wire.Unmarshal(buf.Bytes(), dest); err != nil || code != 0 {
			t.Fatal(args, code, stderr.String(), err)
		}
	}
	var info map[string]any
	run(&info, "version")
	if info["version"] != Version {
		t.Fatal(info)
	}
	run(&info, "init", "book", "--profile", "grants")
	id := info["workspace_id"]
	if id == "" || id == nil || info["name"] != "book" {
		t.Fatal(info)
	}
	run(&info, "project", "sqlite", "--workspace", "book")
	var entries []struct {
		SQLite bool   `json:"sqlite"`
		Status string `json:"status"`
	}
	run(&entries, "list", "--workspaces")
	if len(entries) != 1 || !entries[0].SQLite || entries[0].Status != "LOCAL" {
		t.Fatal(entries)
	}
	run(&info, "workspace", "unregister", "book")
	if info["name"] != "book" {
		t.Fatal(info)
	}
	run(&info, "workspace", "register", "book")
	if info["workspace_id"] != id {
		t.Fatal(info)
	}
}

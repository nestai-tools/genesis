package ai

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func TestLocalAdapters(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	const script = `#!/bin/sh
set -eu
case "$1" in
 login) echo 'Logged in using ChatGPT' >&2 ;;
 auth) echo '{"loggedIn":true,"authMethod":"claude.ai","email":"example@example.org"}' ;;
 exec)
  test -s schema.json
  grep -q 'supplied schema'
  echo '{"ok":true}' >answer.json ;;
 -p)
  grep -q 'supplied schema'
  if [ -n "$REJECT" ]; then
    echo '{"is_error":true,"api_error_status":401,"result":"private input"}'
    exit 1
  fi
  echo '{"is_error":false,"structured_output":{"ok":true}}' ;;
 *) exit 2 ;;
esac
`
	for _, provider := range []string{"codex", "claude"} {
		if err := os.WriteFile(filepath.Join(dir, provider), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		status, err := Status(t.Context(), provider)
		if err != nil || !status.LoggedIn || status.Auth == "" {
			t.Fatalf("%+v %v", status, err)
		}
		t.Setenv("REJECT", "")
		if err := Test(t.Context(), analysis.Settings{Provider: provider}); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("REJECT", "1")
	err := Test(t.Context(), analysis.Settings{Provider: "claude"})
	if err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "private") {
		t.Fatal(err)
	}
}

func TestVisualCLIAdapters(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	const script = `#!/bin/sh
set -eu
input=$(cat)
case "$1" in
 exec)
  if test -f page-01.png; then
   test "$(cat page-01.png)" = "abc"
   echo "$*" | grep -q -- '--image=page-01.png'
   echo '{"ok":true}' >answer.json
  else
   grep -q 'request_pages' schema.json
   echo '{"result":{"request_pages":[1]}}' >answer.json
  fi ;;
 -p)
  case "$*" in
   *stream-json*)
    echo "$input" | grep -q '"data":"YWJj"'
    echo '{"type":"system"}'
    echo '{"type":"result","structured_output":{"ok":true}}' ;;
   *) echo '{"structured_output":{"result":{"request_pages":[1]}}}' ;;
  esac ;;
 *)exit 2;;
esac
`
	for _, name := range []string{"codex", "claude"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		gen, err := Local(analysis.Settings{Provider: name})
		if err != nil {
			t.Fatal(err)
		}
		task := analysis.Task{Prompt: "Inspect layout", Schema: []byte(`{"type":"object"}`), Pages: []analysis.PageRef{{Page: 1}}}
		data, err := gen(t.Context(), task)
		if err != nil || strings.TrimSpace(string(data)) != `{"request_pages":[1]}` {
			t.Fatal(name, string(data), err)
		}
		task.Pages = nil
		task.Images = []analysis.PageImage{{PNG: []byte("abc")}}
		data, err = gen(t.Context(), task)
		if err != nil || strings.TrimSpace(string(data)) != `{"ok":true}` {
			t.Fatal(name, string(data), err)
		}
	}
}

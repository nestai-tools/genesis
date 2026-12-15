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

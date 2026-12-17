package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestProjectValidateFlags(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"--help"}, 0, "-commit"},
		{[]string{"--limit", "201"}, 2, "-limit"},
		{[]string{"--limit", "0"}, 2, "-limit"},
		{[]string{"--provider", "codex"}, 2, "flag provided but not defined"},
		{[]string{"--apply"}, 2, "flag provided but not defined"},
	} {
		var out, stderr bytes.Buffer
		code := Run(append([]string{"project", "validate"}, tc.args...), &out, &stderr)
		if code != tc.code || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("%v returned %d %q", tc.args, code, stderr.String())
		}
	}
}

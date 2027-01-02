package ai

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
)

func TestEffortCatalog(t *testing.T) {
	apiFixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/models" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"data":[{"id":"nemochonk-nano","capabilities":{"reasoning_efforts":["max","low","high"]}},{"id":"alternate","supported_reasoning_efforts":[{"effort":"extrahigh"},{"effort":"medium"},{"effort":"low"},{"effort":"high"}]},{"id":"unlisted"},{"id":"disabled","reasoning_efforts":[]},{"id":"other","supported_reasoning_efforts":["unknown"]}]}`)
	}))
	defer server.Close()
	t.Setenv("GENESIS_API_MODEL", "alternate")
	t.Setenv("GENESIS_API_BASE_URL", server.URL+"/v1")
	t.Setenv("GENESIS_API_KEY", "synthetic")
	root := t.TempDir()
	if err := os.WriteFile(root+"/genesis.efforts.json", []byte(`{"api":{"alternate":["max"],"manual":["medium","low"],"disabled":["high"]},"claude":{"unlisted":["high"]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := LoadEfforts(t.Context(), root, "api")
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string][]string{"nemochonk-nano": {"fast", "low", "medium", "high", "extreme"}, "alternate": {"low", "medium", "high", "extrahigh"}, "manual": {"low", "medium"}, "unlisted": nil, "disabled": nil, "other": nil} {
		if !slices.Equal(c[id].Levels, want) {
			t.Fatal(id, c)
		}
	}
	if _, ok := c["unlisted"]; ok {
		t.Fatal("guessed unsupported level")
	}
}

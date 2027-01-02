package ai

import (
	"encoding/json"
	"fmt"
	"github.com/nestai-tools/genesis/analysis"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestEffortRoles(t *testing.T) {
	for _, tc := range []struct {
		provider, profile string
		want              EffortRoles
	}{
		{"api", `["max","high","low"]`, EffortRoles{"low", "low", "high", "high", "max"}},
		{"api", `["none","minimal","low","medium","high","xhigh"]`, EffortRoles{"low", "low", "medium", "high", "xhigh"}},
		{"api", `{"levels":["minimal","low","medium","high","extrahigh"],"roles":{"helper":"minimal","normal":"high"}}`, EffortRoles{"minimal", "low", "high", "high", "extrahigh"}},
		{"api", `["none","minimal","high"]`, EffortRoles{"minimal", "minimal", "high", "high", "high"}},
		{"claude", `["low","medium","high","xhigh","max"]`, EffortRoles{"low", "low", "medium", "high", "max"}},
		{"codex", `["low","medium","high","xhigh","max","ultra"]`, EffortRoles{"low", "low", "medium", "high", "ultra"}},
	} {
		p, err := parseEffortProfile(tc.provider, []byte(tc.profile))
		if err != nil {
			t.Fatal(err)
		}
		s := EffortSet{Levels: p.Levels}
		if err = s.resolveRoles(p.Roles); err != nil || s.Roles == nil || *s.Roles != tc.want {
			t.Fatal(tc, s.Roles, err)
		}
		if tc.provider != "api" {
			catalog := EffortCatalog{"test": s}
			if _, err := catalog.Local(analysis.Settings{Provider: tc.provider, Model: "test", Effort: tc.want.Rescue}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, raw := range []string{`["opaque"]`, `["low","low"]`, `{"levels":["low","high"],"roles":{"normal":"medium"}}`, `{"levels":["low","high"],"roles":{"hard":"low"}}`, `{"levels":["low","high"],"roles":{"typo":"high"}}`, `{"levels":["tiny","deep"],"roles":{"easy":"tiny"}}`} {
		p, err := parseEffortProfile("api", []byte(raw))
		s := EffortSet{Levels: p.Levels}
		if err == nil && s.resolveRoles(p.Roles) == nil {
			t.Error("accepted", raw)
		}
	}
}
func TestEffortCustomLabelsAndConflict(t *testing.T) {
	apiFixture(t)
	root := t.TempDir()
	const cfg = `{"api":{"demo":{"levels":["flash","basic","full","deep"],"roles":{"helper":"flash","easy":"basic","normal":"full","hard":"full","rescue":"deep"}}}}`
	if err := os.WriteFile(root+"/genesis.efforts.json", []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	for _, conflict := range []bool{false, true} {
		calls := make(chan string, 1)
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v1/models" {
				levels := `["full","basic","deep","flash"]`
				if conflict {
					levels = `["full","basic","flash"]`
				}
				fmt.Fprintf(w, `{"data":[{"id":"demo","reasoning_efforts":%s}]}`, levels)
				return
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body["response_format"] != nil && body["max_tokens"] == float64(128) {
				acceptProbe(w)
				return
			}
			calls <- fmt.Sprint(body["reasoning_effort"])
			fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{}"}}]}`)
		}))
		defer api.Close()
		t.Setenv("GENESIS_API_MODEL", "demo")
		t.Setenv("GENESIS_API_BASE_URL", api.URL+"/v1")
		t.Setenv("GENESIS_API_KEY", "synthetic")
		c, err := LoadEfforts(t.Context(), root, "api")
		if conflict {
			if err == nil || len(calls) != 0 {
				t.Fatal("failed to reject missing label")
			}
			continue
		}
		if err != nil || c["demo"].Roles == nil || c["demo"].Roles.Helper != "flash" || c["demo"].RolesSource != "genesis.efforts.json" {
			t.Fatal(c, err)
		}
		gen, err := c.Local(analysis.Settings{Provider: "api", Model: "demo", Effort: c["demo"].Roles.Easy})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = gen(t.Context(), analysis.Task{Schema: []byte(`{"type":"object"}`)}); err != nil {
			t.Fatal(err)
		}
		if len(calls) != 1 || <-calls != "basic" {
			t.Fatal("wrong wire label")
		}
		if _, err = c.Local(analysis.Settings{Provider: "api", Model: "other", Effort: "basic"}); err == nil {
			t.Fatal("leaked model capabilities")
		}
	}
}

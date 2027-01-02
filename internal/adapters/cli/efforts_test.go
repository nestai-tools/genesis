package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

func TestEffortSeparateHelper(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	if err := os.WriteFile(root+"/genesis.init.json", []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/genesis.efforts.json", []byte(`{"claude":{"test":{"levels":["low","medium","high","xhigh","max"],"roles":{"helper":"low","easy":"medium","hard":"xhigh"}}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	in := genesis.Input{Root: root, Settings: analysis.Settings{Provider: "claude", Model: "test", Language: "pl", Effort: "high"}, PreferLow: true, AdaptiveEffort: true, SmartGrouping: true}
	if _, err := prepareProvider("process", &in); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"analyze.knowledge.coverage": "low", "analyze.knowledge.assistant": "low", "knowledge.verify.low": "low", "analyze.knowledge.effort.easy": "medium", "analyze.knowledge.effort.normal": "medium", "analyze.knowledge.effort.hard": "xhigh"} {
		if got := in.Providers[key].Settings.Effort; got != want {
			t.Errorf("%s got %s want %s", key, got, want)
		}
	}
	// A separate backup model takes precedence over same-model rescue.
	if in.Providers["analyze.knowledge.fallback"].Settings.Model == "" || in.Providers["analyze.knowledge.effort.rescue"].Generate != nil {
		t.Fatal("expected separate Claude fallback")
	}
	delete(in.Providers, "analyze.knowledge.fallback")
	if err := configureKnowledgeEfforts(&in, true); err != nil || in.Providers["analyze.knowledge.effort.rescue"].Settings.Effort != "max" {
		t.Fatal("expected same-model max", err)
	}
	one := in.Providers["knowledge.verify"]
	one.Settings.Model = "separate"
	in.Providers["knowledge.verify.system-one"] = one
	if err := configureKnowledgeEfforts(&in, true); err != nil || in.Providers["analyze.knowledge.coverage"].Settings != one.Settings {
		t.Fatal("expected system one", err)
	}
	in.PreferLow = false
	in.AdaptiveEffort = false
	if _, err := prepareProvider("process", &in); err != nil {
		t.Fatal(err)
	}
	if _, ok := in.Providers["analyze.knowledge.effort.easy"]; ok || in.Providers["analyze.knowledge.coverage"].Generate != nil {
		t.Fatal("disabled routing")
	}
}

func TestEffortSelectionByModel(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GENESIS_GRANTOZA_ROOT", "")
	t.Setenv("GENESIS_GRANTOZA_ENDPOINT", "")
	root := t.TempDir()
	if err := os.WriteFile(root+"/genesis.init.json", []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Method != "GET" {
			t.Error("unexpected generation during preflight")
		}
		fmt.Fprint(w, `{"data":[{"id":"nemochonk-nano","reasoning_efforts":["low","high"]},{"id":"three","reasoning_efforts":["low","high","max"]},{"id":"four","supported_reasoning_efforts":["medium","low","extrahigh","high"]},{"id":"no-low","reasoning_efforts":["medium","high"]},{"id":"unknown"}]}`)
	}))
	defer api.Close()
	t.Setenv("GENESIS_API_MODEL", "three")
	t.Setenv("GENESIS_API_BASE_URL", api.URL+"/v1")
	t.Setenv("GENESIS_API_KEY", "synthetic")
	for _, level := range []string{"low", "medium", "high"} {
		in := genesis.Input{Root: root, Settings: analysis.Settings{Provider: "api", Model: "nemochonk-nano", Effort: level, Language: "pl"}, AdaptiveEffort: true, PreferLow: true, SmartGrouping: true}
		if _, err := prepareProvider("process", &in); err != nil {
			t.Fatal(err)
		}
		if got := in.Providers["analyze.knowledge"].Settings.Effort; level == "low" && got != "medium" {
			t.Errorf("low default remained %s", got)
		}
		if got := in.Providers["analyze.structure"].Settings.Effort; got != level {
			t.Errorf("structure changed to %s", got)
		}
		for _, k := range []string{"analyze.knowledge.effort.easy", "analyze.knowledge.effort.normal", "analyze.knowledge.assistant", "analyze.knowledge.coverage"} {
			if v := in.Providers[k]; v.Settings.Effort != "medium" || v.Generate == nil {
				t.Errorf("%s level %s", k, v.Settings.Effort)
			}
		}
		for _, e := range []string{"fast", "low"} {
			if v := in.Providers["analyze.knowledge.effort."+e]; v.Settings.Effort != e || v.Generate == nil {
				t.Errorf("missing adaptive %s", e)
			}
		}
		if in.Providers["knowledge.verify"].Settings.Effort == "low" {
			t.Error("unexpected LOW verification")
		}
	}
	for _, row := range []struct {
		id   string
		want [4]string
	}{
		{"nemochonk-nano", [4]string{"medium", "medium", "high", "extreme"}},
		{"three", [4]string{"low", "high", "high", "max"}},
		{"four", [4]string{"low", "medium", "high", "extrahigh"}},
		{"no-low", [4]string{"medium", "medium", "high", "high"}},
		{"unknown", [4]string{}},
	} {
		for _, prefer := range []bool{false, true} {
			in := genesis.Input{Root: root, Settings: analysis.Settings{Provider: "api", Model: row.id, Effort: "high", Language: "pl"}, AdaptiveEffort: !prefer, PreferLow: prefer, SmartGrouping: true}
			if _, err := prepareProvider("process", &in); err != nil {
				t.Fatal(err)
			}
			for i, key := range []string{"easy", "normal", "hard", "rescue"} {
				p := in.Providers["analyze.knowledge.effort."+key]
				if p.Settings.Effort != row.want[i] || p.Generate != nil && p.Settings.Model != row.id {
					t.Errorf("%s %s got %+v", row.id, key, p.Settings)
				}
			}
			if in.KeepHardEffort != (row.id == "nemochonk-nano") {
				t.Errorf("%s unexpected hard routing policy", row.id)
			}
			if row.id == "nemochonk-nano" {
				for _, name := range []string{"analyze.knowledge.assistant", "knowledge.verify.low"} {
					if got := in.Providers[name].Settings.Effort; got != "medium" {
						t.Errorf("%s got %s", name, got)
					}
				}
				old := in.Providers["analyze.knowledge.reuse"]
				if old.Settings.Effort != "low" || old.Generate != nil {
					t.Error("expected read-only LOW reuse")
				}
			}
			if row.id == "unknown" && (in.Providers["knowledge.verify.low"].Generate != nil || in.Providers["analyze.knowledge.assistant"].Generate != nil) {
				t.Fatal("guessed low on unknown model")
			}
		}
	}
}

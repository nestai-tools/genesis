package cli

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

func TestRecoveryCLI(t *testing.T) {
	for _, args := range [][]string{{"--worker-start=-1"}, {"--worker-start=3", "--workers=2"}, {"--worker-start=1", "--adaptive-workers=false"}, {"--worker-successes=-1"}, {"--worker-cooldown=-1m"}, {"--auto-resume=-1"}, {"--resume-delay=0s"}, {"--resume-delay=-1s"}, {"--auto-resume=2", "--resume-delay=invalid"}} {
		var stderr bytes.Buffer
		if code := Run(append([]string{"process"}, args...), io.Discard, &stderr); code != 2 {
			t.Fatal(args, code, stderr.String())
		}
	}
	var out bytes.Buffer
	Run([]string{"process", "--help"}, &out, &out)
	for _, key := range []string{"auto-resume", "resume-delay", "adaptive-workers", "worker-start", "worker-successes", "worker-cooldown", "fallback-model"} {
		if !strings.Contains(out.String(), key) {
			t.Fatal(out.String())
		}
	}
}

func TestRecoveryProviderChoice(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	if err := os.WriteFile(root+"/genesis.init.json", []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/genesis.models.json", []byte(`{"schema.review":{"codex":{"model":"strong","effort":"high"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ flag, want string }{
		{"", "strong"}, {"preferred", "preferred"}, {"off", ""}, {"small", ""},
	} {
		in := genesis.Input{Root: root, Settings: analysis.Settings{Provider: "codex", Model: "small", Language: "pl"}, FallbackModel: test.flag}
		if _, err := prepareProvider("process", &in); err != nil {
			t.Fatal(err)
		}
		if in.Recovery == nil || in.Recovery.Attempts != 1 || in.Recovery.Delay != 15*time.Minute || !in.Recovery.AdaptiveWorkers || in.Recovery.WorkerSuccesses != 10 || in.Recovery.WorkerCooldown != 5*time.Minute {
			t.Fatal(in.Recovery)
		}
		review := in.Providers["schema.review.fallback"]
		if review.Settings.Model != test.want || test.want != "" && (review.Settings.Provider != "codex" || review.Generate == nil) {
			t.Fatal(review.Settings)
		}
		fb := in.Providers["schema.discover.fallback"]
		if fb.Settings.Model != test.want || test.want != "" && (fb.Settings.Language != "pl" || fb.Settings.Provider != "codex" || fb.Generate == nil) {
			t.Fatal(fb.Settings)
		}
		if in.Providers["schema.discover"].Settings.Model != "small" {
			t.Fatal("primary changed")
		}
	}
}

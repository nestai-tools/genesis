package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/system"
)

func isolatedConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("GENESIS_INDEX_ENV", filepath.Join(dir, "missing"))
}

func TestSetupModesAndDefaults(t *testing.T) {
	isolatedConfig(t)
	type result struct {
		Config system.Config
		Path   string
	}
	old := runJSON[result](t, "setup", "--show", "--json")
	if old.Config != system.Default() {
		t.Fatal(old)
	}
	if _, err := os.Stat(old.Path); !os.IsNotExist(err) {
		t.Fatal("show wrote configuration")
	}
	full := runJSON[result](t, "setup", "--mode", "full", "--provider", "claude", "--language", "en", "--json")
	if full.Config.Mode != "full" || full.Config.AutoStart || full.Path != old.Path {
		t.Fatal(full)
	}
	root := t.TempDir()
	if _, err := genesis.Init(root, "demo"); err != nil {
		t.Fatal(err)
	}
	if b, p, err := analysis.IndexTarget(root); err != nil || p || b != "" {
		t.Fatal(b, p, err)
	}
	if _, err := analysis.ProjectIndexes(t.Context(), root, analysis.IndexOptions{Disable: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := genesis.Init(root, "demo"); err != nil {
		t.Fatal(err)
	}
	if b, p, err := analysis.IndexTarget(root); err != nil || p || b != "" {
		t.Fatal("re-enabled disabled workspace", err)
	}
	for _, args := range [][]string{{"setup", "--mode", "wrong"}, {"setup", "--mode", "ai", "--auto-start"}, {"setup", "--mode", "core", "--start"}, {"setup", "--mode", "ai", "--provider", "wrong"}, {"setup", "--show", "--mode", "full"}, {"setup", "--json"}, {"services", "logs", "--tail", "9999"}, {"services", "unknown"}} {
		if code := Run(args, io.Discard, io.Discard); code == 0 {
			t.Fatal("accepted", args)
		}
	}
	if got := runJSON[result](t, "setup", "--show", "--json"); got != full {
		t.Fatal(got)
	}
	runJSON[result](t, "setup", "--mode", "core", "--provider", "codex", "--json")
	if _, err := genesis.Init(root, "demo"); err != nil {
		t.Fatal(err)
	}
	settings, err := analysis.Defaults(root)
	if err != nil || settings.Provider != "claude" || settings.Language != "en" {
		t.Fatal(settings, err)
	}
	fn, err := configuredModel(settings, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = fn(t.Context(), analysis.Task{}); err == nil || !strings.Contains(err.Error(), "Core mode") {
		t.Fatal(err)
	}
}
func TestDoctorCanRunWithoutTools(t *testing.T) {
	isolatedConfig(t)
	t.Setenv("PATH", t.TempDir())
	d := runJSON[genesis.Diagnosis](t, "doctor", "--json")
	if r := runJSON[genesis.ServiceReport](t, "services", "status", "--json"); r.State != "unavailable" || r.Reason == "" {
		t.Fatal(r)
	}
	if !d.Checks["sqlite_fts5_trigram"] || !d.Capabilities["sqlite"] || d.Capabilities["ripgrep"] || d.Checks["docker"] || d.Capabilities["core"] || d.Capabilities["services"] || d.Capabilities["ai"] || len(d.Suggestions) == 0 {
		t.Fatal(d)
	}
	var stderr bytes.Buffer
	if code := Run([]string{"services", "start"}, io.Discard, &stderr); code == 0 || !strings.Contains(stderr.String(), "Docker CLI missing") {
		t.Fatal(code, stderr.String())
	}
	if _, err := os.Stat(d.Path); !os.IsNotExist(err) {
		t.Fatal("doctor modified settings")
	}
}
func TestSetupTerminal(t *testing.T) {
	m := &installer{cfg: system.Default()}
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 30})
	for _, line := range strings.Split(m.View().Content, "\n") {
		if ansi.StringWidth(line) > 40 {
			t.Fatal(line)
		}
	}
	if !strings.Contains(m.View().Content, "Core") {
		t.Fatal("missing menu")
	}
	key := func(code rune) { m.Update(tea.KeyPressMsg{Code: code}) }
	key(tea.KeyDown)
	key('p')
	key('s')
	key('a')
	key(tea.KeyEnter)
	if !m.save || m.cfg.Mode != "full" || m.cfg.Provider != "claude" || !m.cfg.AutoStart || !m.start {
		t.Fatal(m)
	}
	m.save = false
	key(tea.KeyEsc)
	if m.save {
		t.Fatal("cancel saved changes")
	}
	key('1')
	key(tea.KeyEnter)
	if m.cfg.Mode != "core" || m.cfg.AutoStart || m.start {
		t.Fatal(m)
	}
}

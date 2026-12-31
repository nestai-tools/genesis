package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"
	lg "charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/internal/system"
)

func runSystem(command string, args []string, out, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	f := flag.NewFlagSet("genesis "+command, flag.ContinueOnError)
	f.SetOutput(stderr)
	asJSON := f.Bool("json", false, "Print JSON.")
	usage := "Usage: genesis doctor [--json]"
	var service, action, mode, provider, language string
	var tail int
	var show, start, auto bool
	switch command {
	case "services":
		usage = "Usage: genesis services start|stop|restart|status|sync|logs [neo4j] [--tail N] [--json]"
		if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
			fmt.Fprintln(out, usage)
			return 0
		}
		action, args = args[0], args[1:]
		if !slices.Contains([]string{"start", "stop", "restart", "status", "sync", "logs"}, action) {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		if action == "logs" {
			f.IntVar(&tail, "tail", 100, "Recent lines per service (1..5000).")
			if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
				service, args = args[0], args[1:]
			}
		}
	case "setup":
		usage = "Usage: genesis setup [--show | --mode core|ai|full [--provider codex|claude|api] [--language pl] [--start] [--auto-start]] [--json]"
		f.StringVar(&mode, "mode", "", "Core, AI or Full (lowercase).")
		f.StringVar(&provider, "provider", "", "Default provider for new workspaces.")
		f.StringVar(&language, "language", "", "Default AI language for new workspaces.")
		f.BoolVar(&show, "show", false, "Read the current configuration.")
		f.BoolVar(&start, "start", false, "Start Neo4j after saving Full mode.")
		f.BoolVar(&auto, "auto-start", false, "Start Neo4j on demand in Full mode.")
	}
	f.Usage = func() { fmt.Fprintln(stderr, usage); f.PrintDefaults() }
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if f.NArg() != 0 || action == "logs" && (tail < 1 || tail > 5000) {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	switch command {
	case "doctor":
		d, err := genesis.Doctor(ctx)
		if err != nil {
			return fail(stderr, command, err)
		}
		if *asJSON {
			return writeResultJSON(out, stderr, command, d)
		}
		fmt.Fprintf(out, "GENESIS · %s · %s · %s\n%s\n", d.Platform, d.Config.Mode, d.Config.Provider, d.Path)
		for _, key := range []string{"git", "pdftotext", "pdfimages", "wvWare", "codex", "codex_login", "claude", "claude_login", "api_login", "docker", "compose", "docker_engine", "neo4j"} {
			state := "missing or unavailable"
			if d.Checks[key] {
				state = "OK"
			}
			fmt.Fprintf(out, "  %-16s %s\n", key, state)
		}
		fmt.Fprintln(out, "Available · "+capabilities(d))
		for _, s := range d.Suggestions {
			fmt.Fprintln(out, "  - "+s)
		}
		return 0
	case "services":
		if !*asJSON && (action == "start" || action == "restart") {
			fmt.Fprintln(stderr, "Starting Neo4j. The first start downloads its Docker image.")
		}
		r, err := genesis.Services(ctx, action, service, tail)
		if err != nil {
			return fail(stderr, command, err)
		}
		if *asJSON {
			return writeResultJSON(out, stderr, command, r)
		}
		printServices(out, r)
		return 0
	}
	cfg, err := system.Load()
	if err != nil {
		return fail(stderr, command, err)
	}
	path, err := system.ConfigPath()
	if err != nil {
		return fail(stderr, command, err)
	}
	if show {
		if mode != "" || provider != "" || language != "" || start || auto {
			fmt.Fprintln(stderr, usage)
			return 2
		}
	} else {
		if mode == "" {
			output, ok := out.(*os.File)
			if len(args) != 0 || !ok || !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(output.Fd()) {
				fmt.Fprintln(stderr, "Use genesis setup --mode core|ai|full or run genesis setup in an interactive terminal.")
				return 2
			}
			fmt.Fprintln(stderr, "Checking local tools and services…")
			d, err := genesis.Doctor(ctx)
			if err != nil {
				return fail(stderr, command, err)
			}
			ui := &installer{cfg: cfg, diagnosis: d}
			if _, err = tea.NewProgram(ui, tea.WithContext(ctx), tea.WithOutput(out)).Run(); err != nil {
				return fail(stderr, command, err)
			}
			if !ui.save {
				return 0
			}
			cfg, start = ui.cfg, ui.start
		} else {
			if mode != "full" && start {
				fmt.Fprintln(stderr, usage)
				return 2
			}
			if mode != "full" {
				cfg.AutoStart = false
			}
			cfg.Mode = mode
			f.Visit(func(fl *flag.Flag) {
				if fl.Name == "auto-start" {
					cfg.AutoStart = auto
				}
			})
			if provider != "" {
				cfg.Provider = provider
			}
			if language != "" {
				cfg.Language = language
			}
		}
		if err := system.Save(cfg); err != nil {
			return fail(stderr, command, err)
		}
	}
	result := struct {
		Config   system.Config          `json:"config"`
		Path     string                 `json:"path"`
		Services *genesis.ServiceReport `json:"services,omitempty"`
	}{cfg, path, nil}
	if !*asJSON {
		fmt.Fprintf(out, "Genesis · %s · provider %s · language %s · auto-start %t\n%s\n", cfg.Mode, cfg.Provider, cfg.Language, cfg.AutoStart, path)
		if !show {
			fmt.Fprintln(out, "Run genesis doctor to check dependencies. Existing workspace settings are preserved.")
		}
	}
	if start {
		if !*asJSON {
			fmt.Fprintln(stderr, "Starting Neo4j. The first start downloads its Docker image.")
		}
		r, err := genesis.Services(ctx, "start", "", 0)
		if err != nil {
			return fail(stderr, command, fmt.Errorf("settings saved, services unavailable: %w", err))
		}
		result.Services = &r
		if !*asJSON {
			printServices(out, r)
		}
	}
	if *asJSON {
		return writeResultJSON(out, stderr, command, result)
	}
	return 0
}
func printServices(out io.Writer, r genesis.ServiceReport) {
	if r.Action == "logs" {
		fmt.Fprint(out, r.Logs)
		return
	}
	fmt.Fprintf(out, "Genesis services · %s\n", r.State)
	if r.Reason != "" {
		fmt.Fprintln(out, r.Reason)
	}
	for _, line := range r.Containers {
		fmt.Fprintln(out, "  "+line)
	}
	for _, name := range r.Synced {
		fmt.Fprintln(out, "  Synced · "+name)
	}
	for _, name := range r.Pending {
		fmt.Fprintln(out, "  Pending · "+name)
	}
}
func capabilities(d genesis.Diagnosis) string {
	var ready []string
	for _, key := range []string{"core", "pdf", "doc", "ai", "sqlite", "ripgrep", "services", "graph", "full"} {
		if d.Capabilities[key] {
			ready = append(ready, key)
		}
	}
	if len(ready) == 0 {
		return "none"
	}
	return strings.Join(ready, " · ")
}

type installer struct {
	cfg         system.Config
	diagnosis   genesis.Diagnosis
	start, save bool
	width       int
}

var modes = []string{"core", "ai", "full"}

func (m *installer) Init() tea.Cmd { return nil }
func (m *installer) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = size.Width
	}
	if key, ok := msg.(tea.KeyPressMsg); ok {
		i := slices.Index(modes, m.cfg.Mode)
		switch key.String() {
		case "esc", "ctrl+c", "q":
			return m, tea.Quit
		case "up", "k":
			i = (i + 2) % 3
		case "down", "j":
			i = (i + 1) % 3
		case "1", "2", "3":
			i = int(key.Code - '1')
		case "p", "left", "right":
			providers := []string{"codex", "claude", "api"}
			for i, name := range providers {
				if name == m.cfg.Provider {
					step := 1
					if key.String() == "left" {
						step = len(providers) - 1
					}
					m.cfg.Provider = providers[(i+step)%len(providers)]
					break
				}
			}
		case "a":
			if i == 2 {
				m.cfg.AutoStart = !m.cfg.AutoStart
			}
		case "s":
			if i == 2 {
				m.start = !m.start
			}
		case "enter":
			if i != 2 {
				m.cfg.AutoStart, m.start = false, false
			}
			m.save = true
			return m, tea.Quit
		}
		m.cfg.Mode = modes[i]
	}
	return m, nil
}
func (m *installer) View() tea.View {
	accent := lg.NewStyle().Bold(true).Foreground(lg.Color("#38CCAF"))
	var b strings.Builder
	fmt.Fprintln(&b, accent.Render("◆ GENESIS   /   SETUP")+"   "+m.diagnosis.Platform)
	fmt.Fprintln(&b, "Available · "+capabilities(m.diagnosis))
	for i, line := range []string{"Core   Files, Git, Markdown and local search", "AI     Core + Codex, Claude or API analysis", "Full   AI + optional Neo4j graph publication"} {
		label := fmt.Sprintf("%d   %s", i+1, line)
		if m.cfg.Mode == modes[i] {
			label = accent.Render("› " + label)
		} else {
			label = "  " + label
		}
		fmt.Fprintln(&b, label)
	}
	fmt.Fprintf(&b, "\n[p] Provider · %s   Language · %s\n", m.cfg.Provider, m.cfg.Language)
	if m.cfg.Mode == "full" {
		fmt.Fprintf(&b, "[s] Start now · %t     [a] Start on demand · %t\n", m.start, m.cfg.AutoStart)
		fmt.Fprintln(&b, "First start downloads Neo4j, then syncs pending graphs.")
	}
	for _, s := range m.diagnosis.Suggestions {
		fmt.Fprintln(&b, "  - "+s)
	}
	fmt.Fprintln(&b, "\n↑/↓ Select     Enter Save     Esc Cancel")
	view := b.String()
	if m.width > 0 {
		view = ansi.Wrap(view, m.width, "")
	}
	return tea.NewView(view)
}

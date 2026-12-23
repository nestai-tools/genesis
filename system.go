package genesis

import (
	"context"
	"embed"
	"fmt"
	"os/exec"
	"runtime"
	"sync"
	"time"

	"github.com/nestai-tools/genesis/ai"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/system"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

//go:embed compose.yaml deploy/postgres/Dockerfile deploy/embeddings/Dockerfile deploy/embeddings/fetch.py deploy/embeddings/service.py
var serviceFiles embed.FS

type Installation = system.Config
type ServiceReport = system.ServiceReport
type Diagnosis struct {
	Platform     string          `json:"platform"`
	Path         string          `json:"config_path"`
	Config       Installation    `json:"config"`
	Checks       map[string]bool `json:"checks"`
	Capabilities map[string]bool `json:"capabilities"`
	Suggestions  []string        `json:"suggestions"`
}

func Doctor(ctx context.Context) (Diagnosis, error) {
	d := Diagnosis{Platform: runtime.GOOS + "/" + runtime.GOARCH, Checks: map[string]bool{}, Suggestions: []string{}}
	var err error
	d.Path, err = system.ConfigPath()
	if err != nil {
		return d, err
	}
	d.Config, err = system.Load()
	if err != nil {
		return d, err
	}
	checks := d.Checks
	for _, cmd := range []string{"git", "pdftotext", "pdftoppm", "pdfimages", "wvWare", "docker", "codex", "claude"} {
		_, err := exec.LookPath(cmd)
		checks[cmd] = err == nil
	}
	// A slow Docker daemon must not block checking other independent tools.
	probes := map[string]func(context.Context) bool{
		"docker_engine": func(c context.Context) bool { return system.DockerReady(c) == nil },
		"compose":       func(c context.Context) bool { return system.DockerCompose(c) == nil },
		"codex_login":   func(c context.Context) bool { s, err := ai.Status(c, "codex"); return err == nil && s.LoggedIn },
		"claude_login":  func(c context.Context) bool { s, err := ai.Status(c, "claude"); return err == nil && s.LoggedIn },
		"neo4j":         func(c context.Context) bool { return indexes.Check(c, "neo4j") },
		"pgvector":      func(c context.Context) bool { return indexes.Check(c, "pgvector") },
		"pg_search":     func(c context.Context) bool { return indexes.Check(c, "pg_search") },
		"qwen3":         indexes.EncoderReady,
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	for key, probe := range probes {
		wg.Go(func() {
			c, cancel := context.WithTimeout(ctx, 6*time.Second)
			defer cancel()
			ok := probe(c)
			mu.Lock()
			checks[key] = ok
			mu.Unlock()
		})
	}
	wg.Wait()
	core := checks["git"]
	provider := checks[d.Config.Provider+"_login"]
	vector := checks["pgvector"] && checks["qwen3"]
	graph := checks["neo4j"]
	d.Capabilities = map[string]bool{
		"core": core, "pdf_pages": checks["pdftoppm"], "pdf": core && checks["pdftotext"] && checks["pdfimages"], "doc": core && checks["wvWare"],
		"ai": checks["codex_login"] || checks["claude_login"], "graph": graph, "rag": vector,
		"services": checks["docker_engine"] && checks["compose"], "full": core && provider && vector && graph,
	}
	suggest := func(s string) { d.Suggestions = append(d.Suggestions, s) }
	if !core {
		if runtime.GOOS == "windows" {
			suggest("Install Git for Windows and reopen the terminal.")
		} else {
			suggest("Install Git for workspace initialization and history.")
		}
	}
	if !checks["pdftotext"] || !checks["pdfimages"] {
		suggest("For PDF import, add Poppler (pdftotext and pdfimages) to PATH.")
	}
	if !checks["pdftoppm"] {
		suggest("For original PDF pages, add Poppler (pdftoppm) to PATH.")
	}
	if !checks["wvWare"] {
		suggest("For legacy DOC, install wvWare or convert to DOCX.")
	}
	if !provider {
		if d.Config.Provider == "claude" {
			suggest("For AI, install Claude Code and run claude auth login.")
		} else {
			suggest("For AI, install Codex CLI and run codex login.")
		}
	}
	if !d.Capabilities["services"] {
		if runtime.GOOS == "windows" {
			suggest("For local services, start Docker Desktop with Linux containers.")
		} else if checks["docker"] && checks["compose"] {
			suggest("Start the local Docker engine and check permissions. In WSL, enable Docker Desktop integration for this distribution.")
		} else {
			suggest("For local services, install Docker Engine with Compose v2 and start the daemon.")
		}
	} else if !graph || !vector {
		suggest("For local indexes, run genesis services start.")
	}
	return d, ctx.Err()
}

// Services manages one local stack per Docker engine. Only explicit start,
// restart and sync requests may rebuild other registered workspaces.
func Services(ctx context.Context, action, service string, tail int) (ServiceReport, error) {
	r := ServiceReport{Action: action, State: "synced"}
	if action != "sync" {
		var err error
		r, err = (system.Services{Files: serviceFiles}).Run(ctx, action, service, tail)
		if err != nil || action != "start" && action != "restart" {
			return r, err
		}
	}
	entries, err := ListRegistered(false)
	if err != nil {
		return r, err
	}
	for _, ws := range entries {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		if !ws.Available {
			continue
		}
		backend, pending, err := analysis.IndexTarget(ws.Path)
		if err != nil {
			r.Pending = append(r.Pending, ws.Name+" (check workspace)")
			continue
		}
		if !pending {
			continue
		}
		if p, err := analysis.ReadProgress(ws.Path); err != nil || p != nil && p.Active() {
			r.Pending = append(r.Pending, ws.Name+" (busy or unreadable)")
			continue
		}
		if !indexes.Reachable(ctx, backend) {
			r.Pending = append(r.Pending, ws.Name+" (offline)")
			continue
		}
		_, err = analysis.ProjectIndexes(ctx, ws.Path, analysis.IndexOptions{Backend: backend})
		if err != nil {
			r.Pending = append(r.Pending, fmt.Sprintf("%s (%s)", ws.Name, err))
			continue
		}
		r.Synced = append(r.Synced, ws.Name)
	}
	if len(r.Pending) > 0 && action == "sync" {
		r.State = "pending"
	}
	return r, ctx.Err()
}

// Auto-start is an explicit user-level opt-in. Planning, status, initialization
// and plain file commands never start Docker. Failures are nonfatal only when
// the underlying command can safely continue with canonical files.
func ensureServices(ctx context.Context, action string, in Input) error {
	if in.Plan || in.IndexStatus || in.Disable || in.ValidateOnly || in.Root == "" {
		return nil
	}
	switch action {
	case "project.read":
		if in.Query == "" {
			return nil
		}
	case "project.validate":
		if !in.Indexes {
			return nil
		}
	case "project.indexes", "project.build", "graph", "retrieve", "context", "research", "ask", "add", "process", "analyze.structure", "analyze.knowledge", "knowledge.review", "knowledge.revise", "knowledge.accept", "knowledge.structural-discovery", "knowledge.temporal", "knowledge.discover", "knowledge.reconcile", "knowledge.crosscheck":
	default:
		return nil
	}
	cfg, err := system.Load()
	if err != nil || !cfg.AutoStart {
		return err
	}
	if err := workspace.Check(in.Root); err != nil {
		return err
	}
	var backend string
	var pending bool
	strict := false
	switch action {
	case "project.read", "project.build":
		backend, strict = in.Backend, true
		if backend == "" {
			backend, _, err = analysis.PublishedAdapters(in.Root, in.Name)
		}
	case "project.validate":
		backend, strict = "both", true
	default:
		backend, pending, err = analysis.IndexTarget(in.Root)
	}
	if err != nil {
		return err
	}
	switch action {
	case "project.indexes":
		if in.Backend != "" {
			backend = in.Backend
		}
		if backend == "" {
			backend = "both"
		}
		strict = true
	case "graph":
		if backend == "" || backend == "pgvector" {
			return nil
		}
		if !pending {
			backend = "neo4j"
		}
		strict = true
	case "process", "knowledge.crosscheck":
		if in.Crosscheck == "adaptive" {
			backend = "both"
			strict = true
		}
	}
	if backend != "both" && backend != "pgvector" && backend != "neo4j" {
		return nil
	}
	if !indexes.Reachable(ctx, backend) {
		_, err = (system.Services{Files: serviceFiles}).Run(ctx, "start", "", 0)
		if err != nil && strict {
			return err
		}
	}
	if err == nil && pending && (action == "graph" || action == "retrieve" || action == "context" || action == "research" || action == "ask") {
		err = analysis.RefreshIndexes(ctx, in.Root)
		if err != nil && strict {
			return err
		}
	}
	return ctx.Err()
}

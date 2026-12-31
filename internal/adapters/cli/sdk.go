package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/projection"
)

func runProjections(command string, args []string, out, stderr io.Writer) int {
	var in genesis.Input
	var selected string
	action := "project." + command
	f := flag.NewFlagSet("project "+command, flag.ContinueOnError)
	f.SetOutput(stderr)
	usage := "Usage: genesis project " + command
	var dest, from, submit string
	var prepare, semantic bool
	assisted := command == "design" || command == "review" || command == "enhance"
	if command == "import" {
		usage += " <file or name>"
	} else if command != "list" && command != "registry" {
		usage += " <name>"
	}
	f.StringVar(&selected, "workspace", "", "Registered workspace.")
	if assisted || command == "build" {
		f.StringVar(&in.Provider, "provider", "", "AI provider (codex, claude or api).")
		f.StringVar(&in.Model, "model", "", "Override stage model.")
		f.StringVar(&in.Effort, "effort", "", "Reasoning effort.")
		f.StringVar(&in.Language, "language", "", "Output language.")
	}
	if assisted {
		f.BoolVar(&prepare, "prepare", false, "Return a task for the host agent without a provider call.")
		f.StringVar(&submit, "submit", "", "Agent response file.")
		f.StringVar(&in.Ticket, "ticket", "", "Ticket issued for this response.")
		f.StringVar(&in.Prompt, "prompt", "", "Goal or additional requirements.")
		if command != "review" {
			f.StringVar(&in.Version, "version", "", "New version x.y.z. Design defaults to 1.0.0.")
		}
	}
	switch command {
	case "design":
		f.StringVar(&in.Base, "base", "", "Inherit from a projection version.")
		f.Func("profile", "Comma-separated workspace profiles.", func(s string) error { in.Profiles = append(in.Profiles, profileNames(s)...); return nil })
		f.BoolVar(&in.Auto, "auto", false, "Opt into automatic refresh.")
		f.BoolVar(&in.Apply, "apply", false, "Install the proposal without replacing a different pin.")
	case "review":
		f.IntVar(&in.Workers, "workers", 4, "Concurrent review batches (1..32).")
	case "import", "use":
		if command == "import" {
			f.StringVar(&from, "from", "", "Import the named projection from this registered workspace.")
		}
		f.BoolVar(&in.Plan, "plan", false, "Show version and changes without installation.")
		f.BoolVar(&in.Migrate, "migrate", false, "Replace a different pinned version.")
		f.BoolVar(&in.AllowAI, "allow-ai", false, "Allow automatic provider builds of this exact bundle during process.")
		f.BoolVar(&in.DisableAI, "disable-ai", false, "Revoke automatic provider builds.")
	case "export":
		f.StringVar(&dest, "out", "", "Write a new .gfb binary bundle or a .json export.")
	case "build":
		f.BoolVar(&semantic, "ai", false, "Allow a semantic projection to send selected fields to the provider.")
		f.BoolVar(&in.Plan, "plan", false, "Show dependency order and expected work without building.")
		f.BoolVar(&in.Rebuild, "rebuild", false, "Build fresh outputs instead of reusing the published generation.")
		f.IntVar(&in.Workers, "workers", 4, "Concurrent definitions (1..32).")
		f.StringVar(&in.Backend, "backend", "", "Graph publication: none or neo4j (default previous selection or none).")
	case "read":
		usage += " [file]"
		f.StringVar(&in.Query, "query", "", "Search the published Neo4j graph.")
		f.IntVar(&in.Limit, "limit", 12, "Matches per backend (1..200).")
	}
	asJSON := f.Bool("json", false, "Write JSON.")
	f.Usage = func() { fmt.Fprintln(stderr, usage+" [options]"); f.PrintDefaults() }
	var pos []string
	for {
		if err := f.Parse(args); err != nil {
			return flagExitCode(err)
		}
		if f.NArg() == 0 {
			break
		}
		pos = append(pos, f.Arg(0))
		args = f.Args()[1:]
	}
	want := 1
	if command == "list" || command == "registry" {
		want = 0
	}
	if command == "read" && in.Query == "" {
		want = 2
	}
	agent := prepare || submit != ""
	if len(pos) != want || (command == "build" || command == "review") && (in.Workers < 1 || in.Workers > 32) || command == "read" && (in.Limit < 1 || in.Limit > 200) ||
		prepare && submit != "" || (submit == "") != (in.Ticket == "") || agent && (in.Provider != "" || in.Effort != "") || in.AllowAI && in.DisableAI || command == "build" && !semantic && in.Settings != (analysis.Settings{}) {
		f.Usage()
		return 2
	}
	if len(pos) > 0 {
		in.Name = pos[0]
		if len(pos) > 1 {
			in.Path = pos[1]
		}
	}
	root, err := genesis.Resolve(selected)
	if err != nil && !(command == "list" && selected == "" && strings.Contains(err.Error(), "no Genesis workspace found")) {
		return fail(stderr, action, err)
	}
	in.Root = root
	if command == "import" {
		if from != "" {
			source, err := genesis.Resolve(from)
			if err != nil {
				return fail(stderr, action, err)
			}
			bundle, err := analysis.ExportProjection(source, in.Name)
			if err != nil {
				return fail(stderr, action, err)
			}
			in.Bundle, err = wire.Marshal(bundle)
			if err != nil {
				return fail(stderr, action, err)
			}
		} else {
			in.Bundle, err = os.ReadFile(in.Name)
			if err != nil {
				return fail(stderr, action, err)
			}
		}
	}
	if submit != "" {
		in.Answer, err = os.ReadFile(submit)
		if err != nil {
			return fail(stderr, action, err)
		}
	}
	var generate analysis.Generate
	if assisted && !agent || semantic && !in.Plan {
		defaults, err := analysis.Defaults(root)
		if err != nil {
			return fail(stderr, action, err)
		}
		generate, err = localModel(root, action, &in.Settings, defaults)
		if err != nil {
			return fail(stderr, action, err)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	result, err := genesis.Invoke(ctx, action, in, generate)
	if err != nil {
		return fail(stderr, action, err)
	}
	if dest != "" {
		var raw []byte
		_, binary := out.(frameOutput)
		if binary || strings.EqualFold(filepath.Ext(dest), wire.Extension) {
			if strings.EqualFold(filepath.Ext(dest), ".json") {
				return fail(stderr, action, fmt.Errorf("use a .gfb filename for FlatBuffers"))
			}
			raw, err = wire.Marshal(result)
		} else {
			raw, err = json.MarshalIndent(result, "", "  ")
			raw = append(raw, '\n')
		}
		if err != nil {
			return fail(stderr, action, err)
		}
		if err = os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return fail(stderr, action, err)
		}
		file, err := os.CreateTemp(filepath.Dir(dest), ".projection-*")
		if err != nil {
			return fail(stderr, action, err)
		}
		defer os.Remove(file.Name())
		_, err = file.Write(raw)
		closeErr := file.Close()
		if err == nil {
			err = closeErr
		}
		if err == nil {
			err = os.Link(file.Name(), dest)
		}
		if err != nil {
			return fail(stderr, action, err)
		}
		if !*asJSON {
			fmt.Fprintln(out, printable(dest))
			return 0
		}
	}
	if *asJSON || command == "export" || agent {
		return writeResultJSON(out, stderr, action, result)
	}
	switch r := result.(type) {
	case []analysis.LibraryEntry:
		for _, e := range r {
			mark := " "
			if e.Selected {
				mark = "*"
			}
			fmt.Fprintf(out, "%s %s · %s · profiles=%s · auto=%t · ai=%t · automatic-ai=%t\n", mark, e.Ref, e.Scope, strings.Join(e.Profiles, ","), e.Auto, e.UsesAI, e.AutoAI)
		}
	case analysis.Installation:
		fmt.Fprintf(out, "%s · %s · %s\n", r.Target, r.Status, r.Path)
		if r.Previous != "" {
			fmt.Fprintln(out, "Previous", r.Previous)
		}
		for _, s := range r.Changes {
			fmt.Fprintln(out, s)
		}
	case analysis.ProjectionAdvice:
		fmt.Fprintf(out, "%s · %s\n", r.Status, r.Path)
		if r.Rationale != "" {
			fmt.Fprintln(out, printable(r.Rationale))
		}
		if r.Review != nil {
			fmt.Fprintf(out, "%d parts · %d findings\n", len(r.Review.Parts), r.Review.Findings)
		}
	case []projection.Descriptor:
		for _, d := range r {
			fmt.Fprintf(out, "%s v%s · %s", d.ID, d.Version, strings.Join(d.Outputs, ", "))
			if len(d.Depends) > 0 {
				fmt.Fprintf(out, " · requires %s", strings.Join(d.Depends, ", "))
			}
			fmt.Fprintln(out)
		}
	case projection.Report:
		fmt.Fprintf(out, "%s · %s · HEAD %s\n", printable(r.Target), r.Status, r.Head)
		for _, id := range r.Order {
			fmt.Fprintf(out, "  %-22s %s", id, r.Actions[id])
			if m, ok := r.Metrics[id]; ok && r.Status != "plan" {
				fmt.Fprintf(out, " · %.1f ms", m.ElapsedMS)
				if m.Rows > 0 {
					fmt.Fprintf(out, " · %d rows", m.Rows)
				}
				if m.MarkdownRendered+m.MarkdownReused > 0 {
					fmt.Fprintf(out, " · Markdown %d rendered, %d reused", m.MarkdownRendered, m.MarkdownReused)
				}
				if m.Nodes+m.Edges > 0 {
					fmt.Fprintf(out, " · reused %d/%d nodes, %d/%d edges", m.ReusedNodes, m.Nodes, m.ReusedEdges, m.Edges)
				}
				if m.Calls > 0 {
					fmt.Fprintf(out, " · %d AI calls, %d B in, %d B out", m.Calls, m.PromptBytes, m.ResponseBytes)
				}
			}
			fmt.Fprintln(out)
		}
		if r.InputMS > 0 && r.Status != "plan" {
			action := "selected"
			if r.InputReused {
				action = "reused"
			}
			fmt.Fprintf(out, "Inputs %s · %.1f ms · ", action, r.InputMS)
		}
		if r.ElapsedMS > 0 && r.Status != "plan" {
			fmt.Fprintf(out, "Runtime %.1f ms · %d files shared\n", r.ElapsedMS, r.SharedFiles)
		}
		if p := r.Published; p != nil {
			fmt.Fprintf(out, "Published commit %s\n%s/\n", printable(p.Commit), r.Directory)
		}
	case analysis.ProjectionRead:
		if r.Path != "" {
			if r.Data != nil {
				if _, err := out.Write(r.Data); err != nil {
					fmt.Fprintln(stderr, err)
					return 1
				}
			} else {
				fmt.Fprint(out, r.Content)
			}
			return 0
		}
		fmt.Fprintf(out, "Generation %s · commit %s\n", r.Generation, printable(r.Commit))
		if hits, ok := r.Hits["neo4j"]; ok {
			fmt.Fprintf(out, "neo4j · %d matches\n", len(hits))
			for _, h := range hits {
				fmt.Fprintf(out, "  %s · %s · %s\n", printable(h.Label), printable(h.ID), printable(h.Path))
			}
		}
	}
	return 0
}

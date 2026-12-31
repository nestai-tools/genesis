package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/instance"
	"github.com/nestai-tools/genesis/internal/wire"
)

const instanceUsage = `Usage: genesis instance <command> [id] [options]

  create     Pin a published --projection with an optional --schema file.
  list       List local and legacy instances in this workspace.
  read       Inspect state or a single --path.
  update     Patch --values from a file or --set JSON at --revision.
  record     Append an interaction at --revision.
  history    Read a page of events in revision order.
  impact     Trace --path or compare a new publication for ID or --projection NAME.
  graph-context  Inspect selected --view and optional --target node(s) offline.
  ask        Ask --query about an instance graph. Use --ai or --prepare.
  generate   Propose graph additions or a field answer and review before --apply.
  context    Assemble context for --path in static, hybrid or agentic mode.
  validate   Check local rules or request a semantic review.
  extract    Derive claims for changed answers or watch the pending queue.
  graph      Extend a projection, read, export or sync its graph.
  migrate    Preview a new publication or apply a reviewed plan.

Commands return JSON by default. Use --flatbuffers for binary frames. Use <command> --help for options.`

func graphTargetFlags(f *flag.FlagSet, targets *[]string) {
	f.Func("target", "Focus on this node and its neighbors. Repeat for multiple nodes.", func(id string) error { *targets = append(*targets, id); return nil })
}

func runInstance(args []string, out, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, instanceUsage)
		return 0
	}
	cmd, args := args[0], args[1:]
	if cmd == "graph" {
		if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
			fmt.Fprintln(out, graphUsage)
			return 0
		}
		cmd, args = "graph."+args[0], args[1:]
	}
	action := "instance." + cmd
	var in genesis.Input
	var selected, schema, values, inline, submit, destination, plan string
	var provider, prepare, watch bool
	f := flag.NewFlagSet("instance "+cmd, flag.ContinueOnError)
	f.SetOutput(stderr)
	f.StringVar(&selected, "workspace", "", "Registered workspace.")
	f.StringVar(&in.ProjectDir, "project-dir", "", "Standalone projection directory.")
	f.StringVar(&in.InstanceDir, "instance-dir", "", "Override the default private instances/<id> directory.")
	f.Bool("json", false, "Write JSON (default).")
	switch cmd {
	case "list", "read", "context":
	case "impact":
		f.BoolVar(&in.Semantic, "semantic", false, "Review affected additions and answers for one instance without migrating.")
		f.StringVar(&in.Name, "projection", "", "Compare all instances of this projection with the current publication.")
	case "generate":
		f.StringVar(&in.Type, "target-type", "", "Select original nodes by type in stable ID order.")
		f.IntVar(&in.Limit, "limit", 0, "Maximum number of --target-type nodes in this batch.")
		f.IntVar(&in.Offset, "offset", 0, "Skip this many --target-type nodes.")
		f.StringVar(&in.Intent, "intent", "", "Goal for the draft.")
		f.StringVar(&plan, "plan", "", "JSON output of the draft or reviewed preview.")
		f.BoolVar(&in.Apply, "apply", false, "Commit the reviewed --plan at --revision without another model call.")
	case "ask", "graph-context":
		f.StringVar(&in.View, "view", "merged", "base, extension or merged.")
		f.StringVar(&in.Query, "query", "", "Graph question or context search terms.")
		if cmd == "graph-context" {
			f.IntVar(&in.Budget, "budget", 0, "Context token budget.")
		}
	case "graph.read", "graph.export", "graph.add-node", "graph.add-edge", "graph.annotate", "graph.remove", "graph.sync":
		instanceGraphFlags(f, cmd, &in, &destination)
	case "create":
		f.BoolVar(&in.NoGit, "no-git", false, "Skip Git initialization for this instance.")
		f.StringVar(&in.Name, "projection", "", "Published projection name (required).")
	case "update":
		f.StringVar(&values, "values", "", "Path to a GNS1 or JSON object of answers. Use null to clear.")
		f.StringVar(&inline, "set", "", "Inline JSON object of answers. Prefer --values for sensitive data.")
		f.BoolVar(&in.Complete, "complete", false, "Signal completion and enqueue on-complete extraction.")
	case "record":
		f.StringVar(&in.Event, "event", "", "Interaction kind, e.g. scene.selected.")
		f.StringVar(&in.Note, "note", "", "Optional description.")
	case "history":
		f.IntVar(&in.Offset, "offset", 0, "Events to skip.")
	case "validate":
		f.BoolVar(&in.Semantic, "semantic", false, "Request a semantic review alongside deterministic checks.")
	case "extract":
		f.BoolVar(&in.PendingOnly, "pending-only", false, "Process only queued answers.")
		f.BoolVar(&watch, "watch", false, "Process queued answers until interrupted (requires --ai).")
	case "migrate":
		f.BoolVar(&in.Apply, "apply", false, "Apply the reviewed migration.")
		f.StringVar(&in.Migration, "migration", "", "Token from the migration preview.")
	default:
		fmt.Fprintln(stderr, instanceUsage)
		return 2
	}
	if cmd == "generate" || cmd == "ask" || cmd == "graph-context" {
		graphTargetFlags(f, &in.Targets)
	}
	if cmd == "create" || cmd == "migrate" || cmd == "impact" {
		f.StringVar(&schema, "schema", "", "Instance definition in GNS1 or JSON.")
	}
	if cmd == "extract" || cmd == "history" {
		f.IntVar(&in.Limit, "limit", 0, "Maximum batch or page size (1..1000).")
	}
	if cmd == "generate" || cmd == "read" || cmd == "context" || cmd == "impact" || cmd == "extract" || cmd == "validate" {
		f.StringVar(&in.Path, "path", "", "Field id or field/row-id.")
	}
	if cmd != "list" && cmd != "history" && cmd != "read" && cmd != "impact" {
		if cmd != "context" && cmd != "graph.read" && cmd != "graph.export" && cmd != "graph.sync" {
			f.StringVar(&in.Actor, "actor", "", "Event author.")
		}
		if cmd != "create" {
			f.IntVar(&in.Revision, "revision", 0, "Expected revision. Required on edits and migration apply.")
		}
	}
	if cmd == "context" || cmd == "validate" {
		f.StringVar(&in.Mode, "mode", "", "Static (default), hybrid or agentic (context only).")
		f.StringVar(&in.Intent, "intent", "", "Purpose of the request.")
		f.BoolVar(&in.IncludeHistory, "include-history", false, "Include related actions and interaction notes.")
	}
	if cmd == "impact" || cmd == "generate" || cmd == "ask" || cmd == "context" || cmd == "extract" || cmd == "validate" {
		f.IntVar(&in.Budget, "budget", 0, "Estimated token budget for context items or extraction data.")
		if cmd != "ask" {
			f.Func("exclude", "Exclude a field or row. Repeat to exclude more.", func(s string) error { in.Exclude = append(in.Exclude, s); return nil })
		}
		f.BoolVar(&provider, "ai", false, "Send selected content to the configured provider.")
		f.StringVar(&in.Provider, "provider", "", "AI provider (codex, claude or api).")
		f.StringVar(&in.Model, "model", "", "Override the stage model.")
		f.StringVar(&in.Effort, "effort", "", "Reasoning effort.")
		f.StringVar(&in.Language, "language", "", "Output language.")
		f.BoolVar(&prepare, "prepare", false, "Return a task for the host agent.")
		f.StringVar(&submit, "submit", "", "Agent response file.")
		f.StringVar(&in.Ticket, "ticket", "", "Ticket issued for the response.")
	}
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
	invalid := func(msg string) int { fmt.Fprintln(stderr, action+": "+msg); return 2 }
	batch := cmd == "list" || cmd == "impact" && in.Name != "" && in.Path == ""
	if batch && len(pos) != 0 || !batch && len(pos) != 1 {
		return invalid("expected one instance id except for list or impact --projection")
	}
	if len(pos) > 0 {
		in.ID = pos[0]
	}
	if cmd == "create" && in.Name == "" {
		return invalid("--projection required")
	}

	if cmd == "generate" && in.Apply && (provider || prepare || submit != "" || plan == "") {
		return invalid("--apply requires --plan without a model")
	}
	if plan != "" {
		raw, err := os.ReadFile(plan)
		if err != nil {
			return fail(stderr, action, err)
		}
		var preview struct {
			Plan *instance.GenerationPlan `json:"generation_plan"`
		}
		if err = wire.Decode(raw, &preview); err != nil || preview.Plan == nil {
			return invalid("expected generate output with generation_plan")
		}
		in.GenerationPlan = preview.Plan
	}
	if inline != "" && values != "" {
		return invalid("choose --values or --set")
	}
	if (submit == "") != (in.Ticket == "") || prepare && submit != "" || provider && (prepare || submit != "") {
		return invalid("choose --ai, --prepare or --submit with --ticket")
	}
	if cmd == "context" && (provider || prepare || submit != "") && in.Mode != "agentic" {
		return invalid("AI requires --mode agentic")
	}
	if (cmd == "impact" || cmd == "validate") && (provider || prepare || submit != "") {
		in.Semantic = true
	}
	if watch {
		if !provider || in.Revision != 0 {
			return invalid("--watch requires --ai and a floating revision")
		}
		in.PendingOnly = true
	}
	root, err := genesis.Resolve(selected)
	if err != nil {
		return fail(stderr, action, err)
	}
	in.Root = root
	if schema != "" {
		raw, err := os.ReadFile(schema)
		if err != nil {
			return fail(stderr, action, err)
		}
		d, err := instance.ParseDefinition(raw)
		if err != nil {
			return fail(stderr, action, err)
		}
		in.Definition = &d
	}
	if values != "" || inline != "" {
		raw := []byte(inline)
		if values != "" {
			raw, err = os.ReadFile(values)
			if err != nil {
				return fail(stderr, action, err)
			}
		}
		if wire.Decode(raw, &in.Values) != nil || in.Values == nil {
			return invalid("expected an object keyed by field path")
		}
	}
	if submit != "" {
		in.Answer, err = os.ReadFile(submit)
		if err != nil {
			return fail(stderr, action, err)
		}
	}
	var generate analysis.Generate
	if provider {
		generate, err = prepareProvider(action, &in)
		if err != nil {
			return fail(stderr, action, err)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	for {
		result, err := genesis.Invoke(ctx, action, in, generate)
		if ctx.Err() != nil && watch {
			return 0
		}
		if err != nil && !(watch && errors.Is(err, instance.ErrConflict)) {
			return fail(stderr, action, err)
		}
		if err == nil {
			r := result.(instance.Result)
			if cmd == "graph.export" {
				if err := writeGraph(out, destination, r); err != nil {
					return fail(stderr, action, err)
				}
				return 0
			}
			if !watch || r.Status != "unchanged" {
				if err := writeValue(out, r, !watch); err != nil {
					return fail(stderr, action, err)
				}
			}
			if !watch {
				return 0
			}
			if r.Status == "partial" {
				continue
			}
		}
		select {
		case <-ctx.Done():
			return 0
		case <-time.After(2 * time.Second):
		}
	}
}

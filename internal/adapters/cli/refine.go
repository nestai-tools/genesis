package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

const refineUsage = `Usage: genesis refine <command> [id] [options]

  list [id]                   Show leads, proposals and review history.
  registry                    Inspect the installation's trusted model ratings.
  propose --file change.json  Submit a source-backed suggestion without AI.
  discover                    Inspect the next lead or a public source.
  review ID                   Independently verify a proposal.
  run --mode MODE --ai        Process the queue under a call and token budget.
  accept ID --reason TEXT     Publish a reviewed human decision.
  reject ID --reason TEXT     Retain a rejection and suppress repeat proposals.
  reopen ID --reason TEXT     Return a deferred or rejected item to review.
  withdraw ID --reason TEXT   Remove an active annotation in a new commit.

Modes: off, propose-only (default), auto-review, auto-apply, autonomous.
Use --workspace NAME on any command. Discover and review default to agent mode.`

func printRefinementLeads(w io.Writer, r analysis.AskResult) {
	if r.RefinementWarning != "" {
		fmt.Fprintln(w, r.RefinementWarning)
		return
	}
	fmt.Fprintf(w, "Refinement: %d new source blocks queued\n", r.RefinementLeads)
}

func runRefine(args []string, out, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, refineUsage)
		return 0
	}
	cmd, args := args[0], args[1:]
	action := "refine." + cmd
	var in genesis.Input
	var selected, file, submit string
	var prepare, provider bool
	f := flag.NewFlagSet("refine "+cmd, flag.ContinueOnError)
	f.SetOutput(stderr)
	f.StringVar(&selected, "workspace", "", "Registered workspace.")
	f.Bool("json", false, "Write JSON (default).")
	minPos, maxPos := 0, 0
	switch cmd {
	case "list":
		maxPos = 1
	case "registry":
	case "propose":
		f.StringVar(&file, "file", "", "Proposal in GNS1 or JSON.")
	case "accept", "reject", "reopen", "withdraw":
		minPos, maxPos = 1, 1
		f.StringVar(&in.Reason, "reason", "", "Required explanation for audit.")
	case "discover":
		f.StringVar(&in.Document, "document", "", "Source document ID.")
		f.IntVar(&in.Block, "block", 0, "Current block number within --document.")
		f.StringVar(&in.Focus, "focus", "", "Approved artifact ID.")
		f.StringVar(&in.InstanceID, "instance", "", "Use only the public reference for an instance field.")
		f.StringVar(&in.Path, "path", "", "Non-private field or field/row-id.")
	case "review":
		minPos, maxPos = 1, 1
	case "run":
		f.StringVar(&in.Mode, "mode", "propose-only", "off, propose-only, auto-review, auto-apply or autonomous.")
		f.IntVar(&in.Limit, "limit", 4, "Total model calls (1..64).")
	default:
		fmt.Fprintln(stderr, refineUsage)
		return 2
	}
	if cmd == "discover" || cmd == "review" || cmd == "run" {
		f.BoolVar(&provider, "ai", false, "Send selected public evidence to the configured provider.")
		f.StringVar(&in.Provider, "provider", "", "codex, claude or api.")
		f.StringVar(&in.Model, "model", "", "Model override for this step (discovery for run).")
		f.StringVar(&in.Language, "language", "", "Language for explanations.")
		f.StringVar(&in.Effort, "effort", "", "Reasoning effort.")
		f.IntVar(&in.Budget, "budget", 8000, "Total estimated input tokens.")
		if cmd != "run" {
			f.BoolVar(&prepare, "prepare", false, "Return a task for the host agent.")
			f.StringVar(&submit, "submit", "", "Agent response file.")
			f.StringVar(&in.Ticket, "ticket", "", "Agent task ticket.")
		}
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
	if len(pos) < minPos || len(pos) > maxPos {
		return invalid("check the expected proposal ID with genesis refine --help")
	}
	if len(pos) > 0 {
		in.ID = pos[0]
	}
	if (submit == "") != (in.Ticket == "") || provider && (prepare || submit != "") || prepare && submit != "" {
		return invalid("choose --prepare, --ai or --submit with --ticket")
	}
	if cmd == "run" && in.Mode != "off" && !provider {
		return invalid("queue processing requires --ai")
	}
	if cmd == "run" && in.Limit < 1 || (cmd == "discover" || cmd == "review" || cmd == "run") && in.Budget < 1 {
		return invalid("positive budget and limit required")
	}
	if cmd == "propose" && file == "" {
		return invalid("--file required")
	}
	var err error
	if cmd != "registry" || selected != "" {
		in.Root, err = genesis.Resolve(selected)
		if err != nil {
			return fail(stderr, action, err)
		}
	}
	if file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return fail(stderr, action, err)
		}
		if err = wire.Decode(data, &in.Proposal); err != nil {
			return fail(stderr, action, err)
		}
	}
	if submit != "" {
		in.Answer, err = os.ReadFile(submit)
		if err != nil {
			return fail(stderr, action, err)
		}
	}
	var model analysis.Generate
	if provider && in.Mode != "off" {
		model, err = prepareProvider(action, &in)
		if err != nil {
			return fail(stderr, action, err)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	r, err := genesis.Invoke(ctx, action, in, model)
	if err != nil {
		if result, ok := r.(analysis.RefineResult); ok && result.Published > 0 {
			fmt.Fprintf(stderr, "%d changes already committed\n", result.Published)
		}
		return fail(stderr, action, err)
	}
	return writeResultJSON(out, stderr, action, r)
}

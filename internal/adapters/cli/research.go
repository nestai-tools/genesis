package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

const researchUsage = `Usage: genesis research "<question>" [--workspace <name>] [--rounds 1..6]
  [--budget <source tokens>] [--timeout 5m] [--trace] [--json]
  [--provider codex|claude|api] [--model <id>] [--effort low|medium|high|xhigh|max]
  [--language <language>] [--refine]        Queue cited blocks for later discovery.
  --prepare                                Get a planning task as JSON.
  --state pending.json --submit reply.json  Replay and validate the next step.
  [--ticket <hash>]                        Optionally pin the pending task.
Default mode sends the question, catalog and selected accepted passages to the
configured AI provider. Up to three search rounds by default, then a cited
answer and independent verification. Budget covers sources (default 12000
estimated tokens). No decisions or answers are written to the workspace.`

func runResearch(args []string, stdout, stderr io.Writer) int {
	var opt analysis.ResearchOptions
	f := flag.NewFlagSet("genesis research", flag.ContinueOnError)
	f.SetOutput(stderr)
	f.BoolVar(&opt.Refine, "refine", false, "Queue cited blocks for discovery.")
	f.Usage = func() { fmt.Fprintln(stderr, researchUsage) }
	workspace := f.String("workspace", "", "Registered workspace.")
	outputJSON := f.Bool("json", false, "Write JSON.")
	trace := f.Bool("trace", false, "Show research stages on stderr.")
	prepare := f.Bool("prepare", false, "Request the initial planning task.")
	state := f.String("state", "", "Previous pending result file.")
	submit := f.String("submit", "", "Reply to pending task.")
	timeout := f.Duration("timeout", 5*time.Minute, "Time limit for this invocation.")
	f.StringVar(&opt.Ticket, "ticket", "", "Expected task ticket.")
	f.IntVar(&opt.Rounds, "rounds", 3, "Maximum retrieval rounds.")
	f.IntVar(&opt.Budget, "budget", 12000, "Estimated token budget for sources.")
	f.StringVar(&opt.Provider, "provider", "", "Local provider.")
	f.StringVar(&opt.Model, "model", "", "Model ID.")
	f.StringVar(&opt.Effort, "effort", "", "Reasoning effort.")
	f.StringVar(&opt.Language, "language", "", "Output language.")
	if err := f.Parse(args); err != nil {
		return flagExitCode(err)
	}
	if f.NArg() == 0 {
		f.Usage()
		return 2
	}
	opt.Query = f.Arg(0)
	if err := f.Parse(f.Args()[1:]); err != nil {
		return flagExitCode(err)
	}
	agent := *prepare || *submit != ""
	if f.NArg() != 0 || *timeout <= 0 || opt.Budget <= 0 || opt.Rounds < 1 || opt.Rounds > 6 ||
		(*state == "") != (*submit == "") || *prepare && *submit != "" || *submit == "" && opt.Ticket != "" ||
		agent && (opt.Provider != "" || opt.Model != "" || opt.Effort != "") {
		f.Usage()
		return 2
	}
	root, err := genesis.Resolve(*workspace)
	if err != nil {
		return fail(stderr, "research", err)
	}
	var generate analysis.Generate
	if !agent {
		defaults, err := analysis.Defaults(root)
		if err != nil {
			return fail(stderr, "research", err)
		}
		generate, err = localModel(root, "research", &opt.Settings, defaults)
		if err != nil {
			return fail(stderr, "research", err)
		}
	} else if *submit != "" {
		data, err := os.ReadFile(*state)
		if err != nil {
			return fail(stderr, "research", err)
		}
		var prev analysis.ResearchResult
		if wire.Decode(data, &prev) != nil || prev.Status != "pending" || prev.Task == nil || prev.Task.Ticket == "" || opt.Ticket != "" && opt.Ticket != prev.Task.Ticket {
			return fail(stderr, "research", fmt.Errorf("expected a pending research result and matching ticket"))
		}
		opt.Ticket = prev.Task.Ticket
		opt.History = prev.History
		opt.Answer, err = os.ReadFile(*submit)
		if err != nil {
			return fail(stderr, "research", err)
		}
	}
	if *trace {
		opt.OnStep = func(s analysis.ResearchStep) {
			fmt.Fprintf(stderr, "  %s · %s · %s · %d blocks\n", s.Tool, printable(s.Query), s.Via, len(s.Sources))
		}
		opt.Progress = func(stage string, round, blocks, tokens int) {
			fmt.Fprintf(stderr, "%s · %d/%d rounds completed · %d blocks · ~%d/%d tokens\n", stage, round, opt.Rounds, blocks, tokens, opt.Budget)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	result, err := analysis.Research(ctx, root, opt, generate)
	if err != nil {
		return fail(stderr, "research", err)
	}
	if agent || *outputJSON {
		return writeResultJSON(stdout, stderr, "research", result)
	}
	if opt.Refine {
		printRefinementLeads(stderr, result.AskResult)
	}
	if result.Status == "insufficient" {
		reason := map[string]string{"no_current_knowledge": "No accepted knowledge for current revisions.", "no_matching_blocks": "No matching source passages.", "budget_too_small": "No complete passage fits. Increase --budget.", "unsupported": "No claims supported by the selected passages."}
		fmt.Fprintln(stdout, reason[result.Reason])
		return 0
	}
	if result.Status == "partial" {
		fmt.Fprintln(stdout, "Partial answer")
	}
	fmt.Fprintln(stdout, result.Answer)
	fmt.Fprintf(stderr, "%d rounds · %d blocks · %d verified claims · %d removed · %s\n", result.Rounds, result.Included, len(result.Claims), result.Rejected, result.Stop)
	return 0
}

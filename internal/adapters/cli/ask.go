package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

const askUsage = `Usage: genesis ask "<question>" [--workspace <name>] [--budget <tokens>] [--json]
  [--provider codex|claude] [--model <model>] [--effort low|medium|high|xhigh]
  [--language <language>] [--refine]        Queue cited blocks for later discovery.
  --prepare                                Get a query planning task as JSON.
  --submit plan.json --ticket <hash>        Get an answer task with source text.
  --queries plan.json --submit answer.json --ticket <new-hash>
                                           Verify quotations and return JSON.
Default mode sends the question, catalog labels and selected source passages to
the configured AI provider. The budget covers source JSON (default 12000 estimated tokens).`

func runAsk(args []string, stdout, stderr io.Writer) int {
	var opt analysis.AskOptions
	flags := flag.NewFlagSet("genesis ask", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.BoolVar(&opt.Refine, "refine", false, "Queue cited blocks for discovery.")
	flags.Usage = func() { fmt.Fprintln(stderr, askUsage) }
	selected := flags.String("workspace", "", "Registered workspace.")
	asJSON := flags.Bool("json", false, "Write JSON output.")
	prepare := flags.Bool("prepare", false, "Prepare a planning task.")
	submit := flags.String("submit", "", "Response file.")
	queries := flags.String("queries", "", "Original plan file.")
	flags.StringVar(&opt.Ticket, "ticket", "", "Task ticket.")
	flags.IntVar(&opt.Budget, "budget", 0, "Source token budget.")
	flags.StringVar(&opt.Provider, "provider", "", "Local provider.")
	flags.StringVar(&opt.Model, "model", "", "Model ID.")
	flags.StringVar(&opt.Effort, "effort", "", "Reasoning effort.")
	flags.StringVar(&opt.Language, "language", "", "Output language.")
	if err := flags.Parse(args); err != nil {
		return flagExitCode(err)
	}
	if flags.NArg() == 0 {
		flags.Usage()
		return 2
	}
	opt.Query = flags.Arg(0)
	if err := flags.Parse(flags.Args()[1:]); err != nil {
		return flagExitCode(err)
	}
	agent := *prepare || *submit != ""
	if flags.NArg() != 0 || opt.Budget < 0 || (*submit == "") != (opt.Ticket == "") ||
		*prepare && *submit != "" || *queries != "" && *submit == "" ||
		agent && (opt.Provider != "" || opt.Effort != "") {
		flags.Usage()
		return 2
	}
	root, err := genesis.Resolve(*selected)
	if err != nil {
		return fail(stderr, "ask", err)
	}
	var generate analysis.Generate
	if !agent {
		defaults, err := analysis.Defaults(root)
		if err != nil {
			return fail(stderr, "ask", err)
		}
		if opt.Language == "" {
			opt.Language = defaults.Language
		}
		generate, err = localModel(root, "ask", &opt.Settings, defaults)
		if err != nil {
			return fail(stderr, "ask", err)
		}
	} else if *submit != "" {
		opt.Answer, err = os.ReadFile(*submit)
		if err != nil {
			return fail(stderr, "ask", err)
		}
		if *queries != "" {
			data, err := os.ReadFile(*queries)
			if err != nil {
				return fail(stderr, "ask", err)
			}
			opt.Queries, err = analysis.ParseQueries(data)
			if err != nil {
				return fail(stderr, "ask", err)
			}
		}
	}
	result, err := analysis.Ask(context.Background(), root, opt, generate)
	if err != nil {
		return fail(stderr, "ask", err)
	}
	if agent || *asJSON {
		return writeResultJSON(stdout, stderr, "ask", result)
	}
	if opt.Refine {
		printRefinementLeads(stderr, result)
	}
	switch result.Status {
	case "insufficient":
		reason := map[string]string{
			"no_current_knowledge": "No accepted knowledge for current revisions. Run analysis and review first.",
			"no_matching_blocks":   "No matching source passages. Try a more specific name or topic.",
			"budget_too_small":     "No complete passage fits. Increase --budget.",
			"unsupported":          "The selected passages do not support an answer.",
		}
		fmt.Fprintln(stdout, reason[result.Reason])
		return 0
	case "partial":
		fmt.Fprintln(stdout, "Partial answer")
	}
	fmt.Fprintln(stdout, result.Answer)
	if result.Omitted > 0 {
		fmt.Fprintf(stdout, "\n%d matching blocks omitted. Increase --budget for more context.\n", result.Omitted)
	}
	return 0
}

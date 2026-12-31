package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/instance"
)

const askUsage = `Usage: genesis ask "<question>" [--workspace <name>] [--budget <tokens>] [--json]
  [--provider codex|claude|api] [--model <model>] [--effort low|medium|high|xhigh|max]
  [--language <language>] [--refine]        Queue cited blocks for later discovery.
  --instance ID [--view base|extension|merged] [--target ID]  Ask the pinned graph.
  --with-links                             Include explicitly linked workspaces.
  --markdown                               Use structured sources including drafts in one step.
  --hybrid                                 Plan source-language searches, then cite verified Markdown.
  --expect-sources <sha256>                Pin the source set for --markdown or --hybrid.
  --prepare                                Get a task without calling AI.
  --submit plan.json --ticket <hash>        Get an answer task with source text.
  --queries plan.json --submit answer.json --ticket <new-hash>
                                           Verify quotations and return the result.
Default mode sends the question and selected sources (including private additions in merged view) to
the configured AI provider. The source JSON budget adapts to the plan and matching
documents (up to 12000 estimated tokens). Use --budget for a fixed limit.`

func runAsk(args []string, stdout, stderr io.Writer) int {
	var opt analysis.AskOptions
	var in genesis.Input
	flags := flag.NewFlagSet("genesis ask", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.BoolVar(&opt.Refine, "refine", false, "Queue cited blocks for discovery.")
	flags.StringVar(&opt.ExpectedSources, "expect-sources", "", "SHA-256 of sorted ID/source SHA-256 pairs.")
	flags.BoolVar(&opt.Markdown, "markdown", false, "Use current source blocks before review.")
	flags.BoolVar(&opt.Hybrid, "hybrid", false, "Plan SQLite, Neo4j and Markdown searches.")
	flags.Usage = func() { fmt.Fprintln(stderr, askUsage) }
	flags.StringVar(&in.ID, "instance", "", "Ask an instance graph.")
	flags.StringVar(&in.View, "view", "", "base, extension or merged.")
	flags.StringVar(&in.InstanceDir, "instance-dir", "", "Private instance directory.")
	flags.StringVar(&in.ProjectDir, "project-dir", "", "Standalone projection directory.")
	graphTargetFlags(flags, &in.Targets)
	flags.BoolVar(&opt.WithLinks, "with-links", false, "Also use linked workspaces.")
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
	graphFlags := in.View != "" || len(in.Targets) > 0 || in.InstanceDir != "" || in.ProjectDir != ""
	if opt.ExpectedSources != "" && !opt.Markdown && !opt.Hybrid || in.ID == "" && graphFlags || in.ID != "" && (opt.Refine || *queries != "" || opt.WithLinks) ||
		opt.Hybrid && (opt.Markdown || opt.WithLinks || opt.Refine || in.ID != "") ||
		opt.Markdown && (opt.Refine || opt.WithLinks || in.ID != "" || *queries != "") ||
		opt.WithLinks && opt.Refine || flags.NArg() != 0 || opt.Budget < 0 || (*submit == "") != (opt.Ticket == "") ||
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
		stage := "ask"
		if in.ID != "" {
			stage = "instance.ask"
		}
		generate, err = localModel(root, stage, &opt.Settings, defaults)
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
			if opt.Hybrid {
				opt.HybridPlan, err = analysis.ParseHybridPlan(data)
			} else {
				opt.Queries, err = analysis.ParseQueries(data)
			}
			if err != nil {
				return fail(stderr, "ask", err)
			}
		}
	}
	if in.ID != "" {
		in.Root, in.Settings, in.Query, in.Budget, in.Ticket, in.Answer = root, opt.Settings, opt.Query, opt.Budget, opt.Ticket, opt.Answer
		val, err := genesis.Invoke(context.Background(), "instance.ask", in, generate)
		if err != nil {
			return fail(stderr, "ask", err)
		}
		r := val.(instance.Result)
		if *asJSON || agent {
			return writeResultJSON(stdout, stderr, "ask", r)
		}
		fmt.Fprintln(stdout, r.Status)
		for _, c := range r.Claims {
			fmt.Fprintln(stdout, printable(c.Text))
			for _, ref := range c.Citations {
				label := ref.Origin
				if ref.CreatedBy != "" {
					label += " · " + ref.CreatedBy
				}
				fmt.Fprintf(stdout, "  [%s · %s] %s\n", printable(label), ref.ID, printable(ref.Quote))
			}
		}
		if r.GraphContext.Omitted > 0 {
			fmt.Fprintf(stderr, "%d graph elements omitted. Increase --budget or narrow --target.\n", r.GraphContext.Omitted)
		}
		return 0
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
	if result.Draft {
		fmt.Fprintln(stderr, "Markdown · includes sources awaiting review.")
	}
	if result.GraphStatus != "" {
		fmt.Fprintf(stderr, "SQLite FTS5 + Markdown · Neo4j %s · %d graph blocks\n", result.GraphStatus, result.GraphBlocks)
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

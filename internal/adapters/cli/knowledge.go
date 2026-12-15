package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

const knowledgeUsage = `Usage:
  genesis knowledge review <change-sha256> [--workspace <name>] [--json]
    [--auto [--provider codex|claude] [--model <id>] [--language <lang>] [--effort <level>]]
    [--auto --prepare | --auto --submit <file> --ticket <sha256>]
    [--override <incoming>=<candidate|separate> ... --reason <text>]
  genesis knowledge revise <change-sha256> --patch <file> [--workspace <name>] [--json]
  genesis knowledge accept <change-sha256> [--decisions <file>] [--workspace <name>] [--json]
  genesis knowledge crosscheck [--group-size <n>] [--workers <n>] [--workspace <name>]
    --prepare | --submit <file> --ticket <sha256>
Review checks the current source, evidence and potential identities.
Review --auto resolves all identity conflicts and publishes the proposal.
Without --prepare or --submit it sends identity details and excerpts to the provider.
Review after acceptance shows the decision history. Override updates the published cards.
Revise creates a corrected proposal from a verified cross-check report.
Accept publishes after review. Decisions map incoming UUIDs to target UUIDs.
Crosscheck covers all groups and all structured documents and returns JSON.`

func runKnowledge(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		fmt.Fprintln(stdout, knowledgeUsage)
		return 0
	}
	var in genesis.Input
	flags := flag.NewFlagSet("knowledge", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprintln(stderr, knowledgeUsage) }
	selected := flags.String("workspace", "", "Registered workspace.")
	flags.Bool("json", false, "Return JSON.")
	var filename string
	var prepare bool
	switch args[0] {
	case "revise":
		flags.StringVar(&filename, "patch", "", "Corrections and findings selected from a report.")
	case "accept":
		flags.StringVar(&filename, "decisions", "", "Reviewed identity map.")
	case "review":
		flags.BoolVar(&in.Auto, "auto", false, "Resolve identities with AI and accept.")
		flags.StringVar(&in.Provider, "provider", "", "Local provider.")
		flags.StringVar(&in.Model, "model", "", "Model ID.")
		flags.StringVar(&in.Effort, "effort", "", "Reasoning effort.")
		flags.StringVar(&in.Language, "language", "", "Language of reasons.")
		flags.BoolVar(&prepare, "prepare", false, "Prepare a review for this agent.")
		flags.StringVar(&filename, "submit", "", "Completed identity review.")
		flags.StringVar(&in.Ticket, "ticket", "", "Review ticket.")
		flags.StringVar(&in.Reason, "reason", "", "Reason for the manual correction.")
		flags.Func("override", "Correct an accepted identity decision.", func(value string) error {
			from, to, ok := strings.Cut(value, "=")
			if !ok || from == "" || to == "" || in.Override[from] != "" {
				return fmt.Errorf("expected a unique incoming UUID followed by =<candidate|separate>")
			}
			if in.Override == nil {
				in.Override = map[string]string{}
			}
			in.Override[from] = to
			return nil
		})
	case "crosscheck":
		flags.IntVar(&in.GroupSize, "group-size", 12, "Artifacts per group.")
		flags.IntVar(&in.Workers, "workers", 4, "Concurrent scan workers.")
		flags.BoolVar(&prepare, "prepare", false, "Prepare a full plan.")
		flags.StringVar(&filename, "submit", "", "Completed reviews.")
		flags.StringVar(&in.Ticket, "ticket", "", "Plan ticket.")
	default:
		flags.Usage()
		return 2
	}
	if err := flags.Parse(args[1:]); err != nil {
		return flagExitCode(err)
	}
	if args[0] == "crosscheck" {
		if flags.NArg() != 0 || prepare == (filename != "") || (filename == "") != (in.Ticket == "") || in.Workers < 1 || in.GroupSize < 1 {
			flags.Usage()
			return 2
		}
	} else {
		if flags.NArg() == 0 {
			flags.Usage()
			return 2
		}
		in.Change = flags.Arg(0)
		if err := flags.Parse(flags.Args()[1:]); err != nil {
			return flagExitCode(err)
		}
		if flags.NArg() != 0 {
			flags.Usage()
			return 2
		}
	}
	if args[0] == "revise" && filename == "" {
		flags.Usage()
		return 2
	}
	if args[0] == "review" {
		agent := prepare || filename != ""
		if prepare && filename != "" || (filename == "") != (in.Ticket == "") ||
			agent && (in.Provider != "" || in.Effort != "") ||
			!in.Auto && (agent || in.Settings != (analysis.Settings{})) ||
			in.Auto && (len(in.Override) > 0 || in.Reason != "") ||
			(len(in.Override) > 0) != (strings.TrimSpace(in.Reason) != "") {
			flags.Usage()
			return 2
		}
	}
	if filename != "" {
		data, err := os.ReadFile(filename)
		if err != nil {
			return fail(stderr, "knowledge", err)
		}
		if args[0] == "revise" {
			in.Patch, err = analysis.DecodeKnowledgePatch(data)
			if err != nil {
				return fail(stderr, "knowledge", err)
			}
		} else if args[0] == "accept" {
			if err := json.Unmarshal(data, &in.Decisions); err != nil {
				return fail(stderr, "knowledge", err)
			}
		} else {
			in.Answer = data
		}
	}
	root, err := genesis.Resolve(*selected)
	if err != nil {
		return fail(stderr, "knowledge", err)
	}
	in.Root = root
	var generate analysis.Generate
	if in.Auto && !prepare && filename == "" {
		defaults, err := analysis.Defaults(root)
		if err != nil {
			return fail(stderr, "knowledge", err)
		}
		generate, err = localModel(&in.Settings, defaults)
		if err != nil {
			return fail(stderr, "knowledge", err)
		}
	}
	value, err := genesis.Invoke(context.Background(), "knowledge."+args[0], in, generate)
	if err != nil {
		return fail(stderr, "knowledge", err)
	}
	return writeResultJSON(stdout, stderr, "knowledge", value)
}

package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/nestai-tools/genesis"
)

const linksUsage = "Usage: genesis workspace link <name> | unlink <name> | links [--workspace <owner>] [--json]"
const registerUsage = "Usage: genesis workspace register [directory] [--name <name>] [--move | --copy] [--flatbuffers | --json]"
const unregisterUsage = "Usage: genesis workspace unregister <name> [--flatbuffers | --json]"

func runWorkspace(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(stdout, registerUsage)
		fmt.Fprintln(stdout, unregisterUsage)
		fmt.Fprintln(stdout, linksUsage)
		return 0
	}
	switch args[0] {
	case "link", "unlink", "links":
		f := flag.NewFlagSet("workspace "+args[0], flag.ContinueOnError)
		f.SetOutput(stderr)
		f.Usage = func() { fmt.Fprintln(stderr, linksUsage) }
		target := f.String("workspace", "", "Workspace that may read the other workspace.")
		jsonOutput := f.Bool("json", false, "Print JSON.")
		if err := f.Parse(args[1:]); err != nil {
			return flagExitCode(err)
		}
		name := ""
		if f.NArg() > 0 {
			name = f.Arg(0)
			if err := f.Parse(f.Args()[1:]); err != nil {
				return flagExitCode(err)
			}
		}
		if f.NArg() != 0 || (name == "") != (args[0] == "links") {
			f.Usage()
			return 2
		}
		root, err := genesis.Resolve(*target)
		if err != nil {
			return fail(stderr, args[0], err)
		}
		links, err := genesis.WorkspaceLinks(root, args[0], name)
		if err != nil {
			return fail(stderr, args[0], err)
		}
		if *jsonOutput {
			return writeResultJSON(stdout, stderr, args[0], links)
		}
		for _, l := range links {
			fmt.Fprintf(stdout, "%s  %s\n", printable(l.Name), l.WorkspaceID)
		}
		return 0
	case "register":
		flags := flag.NewFlagSet("genesis workspace register", flag.ContinueOnError)
		flags.SetOutput(stderr)
		flags.Usage = func() { fmt.Fprintln(stderr, registerUsage) }
		name := flags.String("name", "", "Name in the workspace registry.")
		asJSON := flags.Bool("json", false, "Print the registration.")
		move := flags.Bool("move", false, "Reattach a missing instance at a new path.")
		copyFolder := flags.Bool("copy", false, "Register a separate local copy.")
		directory, err := parseDirectory(flags, args[1:])
		if err != nil {
			return flagExitCode(err)
		}
		if *copyFolder && *move {
			flags.Usage()
			return 2
		}
		entry, err := genesis.RegisterWithOptions(directory, *name, genesis.RegisterOptions{Move: *move, Copy: *copyFolder})
		if err != nil {
			fmt.Fprintf(stderr, "genesis workspace register: %v\n", err)
			return 1
		}
		if *asJSON {
			return writeResultJSON(stdout, stderr, "workspace register", entry)
		}
		fmt.Fprintf(stdout, "Registered workspace %s at %s\n", entry.Name, entry.Path)
		return 0
	case "unregister":
		flags := flag.NewFlagSet("genesis workspace unregister", flag.ContinueOnError)
		flags.SetOutput(stderr)
		flags.Usage = func() { fmt.Fprintln(stderr, unregisterUsage) }
		asJSON := flags.Bool("json", false, "Print the removed alias.")
		name, err := parseDirectory(flags, args[1:])
		if err != nil {
			return flagExitCode(err)
		}
		if name == "." {
			flags.Usage()
			return 2
		}
		if err := genesis.Unregister(name); err != nil {
			fmt.Fprintf(stderr, "genesis workspace unregister: %v\n", err)
			return 1
		}
		if *asJSON {
			return writeResultJSON(stdout, stderr, "workspace unregister", map[string]string{"name": name})
		}
		fmt.Fprintf(stdout, "Unregistered workspace %s\n", name)
		return 0
	default:
		fmt.Fprintf(stderr, "genesis workspace: unknown command %q\n", args[0])
		return 2
	}
}

func parseDirectory(flags *flag.FlagSet, args []string) (string, error) {
	if err := flags.Parse(args); err != nil {
		return "", err
	}
	if flags.NArg() == 0 {
		return ".", nil
	}
	directory := flags.Arg(0)
	if err := flags.Parse(flags.Args()[1:]); err != nil {
		return "", err
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return "", errors.New("expected a single directory")
	}
	return directory, nil
}

func runListWorkspaces(stdout, stderr io.Writer, all, asJSON bool) int {
	entries, err := genesis.ListRegistered(all)
	if err != nil {
		fmt.Fprintf(stderr, "genesis list: %v\n", err)
		return 1
	}
	if asJSON {
		return writeResultJSON(stdout, stderr, "list", entries)
	}
	if len(entries) == 0 {
		return 0
	}
	w := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "WORKSPACE\tSTATUS\tSQLITE\tGRAPH\tLAST SEEN\tPATH")
	for _, entry := range entries {
		seen := "–"
		if !entry.LastSeen.IsZero() {
			seen = entry.LastSeen.Local().Format(time.DateTime)
		}
		sqlite, graph := "–", "–"
		if entry.SQLite {
			sqlite = "yes"
		}
		if entry.Generation != "" {
			graph = fmt.Sprint(entry.Nodes)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", printable(entry.Name), entry.Status, sqlite, graph, seen, printable(entry.Path))
	}
	w.Flush()
	return 0
}

func runGC(args []string, out, stderr io.Writer) int {
	f := flag.NewFlagSet("genesis gc", flag.ContinueOnError)
	f.SetOutput(stderr)
	apply := f.Bool("apply", false, "Delete only eligible unused projections.")
	asJSON := f.Bool("json", false, "Write JSON.")
	if err := f.Parse(args); err != nil {
		return flagExitCode(err)
	}
	if f.NArg() != 0 {
		f.Usage()
		return 2
	}
	report, err := genesis.GC(context.Background(), *apply)
	if err != nil {
		return fail(stderr, "gc", err)
	}
	if *asJSON {
		return writeResultJSON(out, stderr, "gc", report)
	}
	fmt.Fprintf(out, "GENESIS GC · %d live generations · %d orphaned spaces\n", report.Retained, report.Orphans)
	for _, item := range report.Items {
		state := "protected"
		if item.Eligible {
			state = "eligible"
		}
		if item.Removed {
			state = "removed"
		}
		fmt.Fprintf(out, "%s %s · %.12s %.12s · %d nodes\n", item.Reason, state, printable(item.Space), printable(item.Generation), item.Nodes)
	}
	fmt.Fprintf(out, "%d eligible · %d removed\n", report.Eligible, report.Removed)
	if !*apply {
		fmt.Fprintln(out, "Report only. Use genesis gc --apply to clean eligible data.")
	}
	return 0
}

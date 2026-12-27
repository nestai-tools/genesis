package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

const schemaUsage = `Usage: genesis schema <command> [--workspace <name>] [--json]
  use <profiles>               Enable auto or comma-separated profiles.
  show                         Show active types and proposal IDs.
  export                       Write a portable profile to stdout as JSON.
  import <file>                Load a portable profile in GNS1 or JSON.
  discover | enrich            Run the next schema stage, or use --prepare.
  review                       Review pending batches and the entire catalog.
  override <id>=<decision> --reason <text>  Accept, reject or mark ambiguous.
Profiles: auto, generic, grants, legal, technical, literature, scientific.`

func profileNames(s string) []string {
	a := strings.Split(s, ",")
	for i, v := range a {
		a[i] = strings.TrimSpace(v)
	}
	return a
}
func printSchemaSizeWarning(out io.Writer, w *analysis.SchemaSizeStats) {
	if w != nil {
		fmt.Fprintf(out, "Schema size limit blocked %d proposals · %d type names · %d documents · active catalog %d/%d bytes · genesis schema show\n",
			w.BlockedProposals, w.TypeNames, w.Documents, w.Bytes, w.LimitBytes)
	}
}

func printSchema(out io.Writer, r analysis.SchemaResult) {
	if r.Status == "disabled" {
		fmt.Fprintln(out, "Schema discovery disabled. Enable with genesis schema use auto or genesis schema use grants.")
		return
	}
	fmt.Fprintf(out, "Schema v%d · %d types · %d pending · %s · %s\n", r.Version, r.Types, r.Pending, r.Status, r.Index)
	printSchemaSizeWarning(out, r.SizeWarning)
	if r.GlobalPending {
		fmt.Fprintln(out, "Global review pending · genesis schema review")
	}
	if g := r.LastGlobal; g != nil {
		fmt.Fprintf(out, "Last global review · %d → %d types · %d applied · %d ambiguous · schemas/global-reviews/%04d.gfb\n", g.Before, g.After, g.Applied, g.Ambiguous, r.GlobalReviews)
	}
	if r.State != nil {
		fmt.Fprintf(out, "Profiles · %s\nTypes · %s\n", strings.Join(slices.Sorted(maps.Keys(r.State.Active.Profiles)), ", "), strings.Join(slices.Sorted(maps.Keys(r.State.Active.Types)), ", "))
		for _, p := range r.State.Proposals {
			status := "pending"
			if n := len(p.History); n > 0 {
				status = p.History[n-1].Decision
			}
			if p.BlockedBySize() {
				status += " · size limit"
			}
			fmt.Fprintf(out, "%s · %s · %s\n", p.ID, p.Definition.Name, printable(status))
		}
	}
}
func runSchema(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(stdout, schemaUsage)
		return 0
	}
	cmd := "schema." + args[0]
	f := flag.NewFlagSet("genesis schema "+args[0], flag.ContinueOnError)
	f.SetOutput(stderr)
	f.Usage = func() { fmt.Fprintln(stderr, schemaUsage) }
	selected := f.String("workspace", "", "Registered workspace.")
	asJSON := f.Bool("json", false, "Write JSON.")
	var in genesis.Input
	switch args[0] {
	case "discover", "review", "enrich":
		return runWorkflow(cmd, args[1:], stdout, stderr)
	case "override":
		f.StringVar(&in.Reason, "reason", "", "Reason for this decision.")
	case "show", "use", "import", "export":
	default:
		f.Usage()
		return 2
	}
	if err := f.Parse(args[1:]); err != nil {
		return flagExitCode(err)
	}
	var param string
	if args[0] != "show" && args[0] != "export" {
		if f.NArg() == 0 {
			f.Usage()
			return 2
		}
		param = f.Arg(0)
		if err := f.Parse(f.Args()[1:]); err != nil {
			return flagExitCode(err)
		}
	}
	if f.NArg() != 0 {
		f.Usage()
		return 2
	}
	root, err := genesis.Resolve(*selected)
	if err != nil {
		return fail(stderr, cmd, err)
	}
	in.Root = root
	switch args[0] {
	case "use":
		in.Profiles = profileNames(param)
	case "override":
		in.Change, in.SchemaDecision, _ = strings.Cut(param, "=")
	case "import":
		file, err := os.Open(param)
		if err != nil {
			return fail(stderr, cmd, err)
		}
		defer file.Close()
		in.Bundle, err = io.ReadAll(io.LimitReader(file, (1<<20)+1))
		if err != nil {
			return fail(stderr, cmd, err)
		}
	}
	result, err := genesis.Invoke(context.Background(), cmd, in, nil)
	if err != nil {
		return fail(stderr, cmd, err)
	}
	if *asJSON || args[0] == "export" {
		return writeResultJSON(stdout, stderr, cmd, result)
	}
	printSchema(stdout, result.(analysis.SchemaResult))
	return 0
}

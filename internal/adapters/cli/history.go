package cli

import (
	"flag"
	"fmt"
	"io"

	"github.com/nestai-tools/genesis"
)

const historyUsage = `Usage:
  genesis history <id> [--workspace <name>] [--json]
  genesis show <id> --revision <n> [--sha256 <hex>] [--part markdown|original|tex|metadata|extraction] [--workspace <name>]
  genesis diff <id> --from <n> --to <n> [--workspace <name>] [--json]
  genesis diff <id> --knowledge [--from <n> --to <n>] [--workspace <name>] [--json]

For workspace history, run git log --oneline in the workspace.
Show writes raw file contents to stdout. Redirect --part original to a file.`

func runHistory(command string, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("genesis "+command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprintln(stderr, historyUsage) }
	selected := flags.String("workspace", "", "Registered workspace.")
	var in genesis.Input
	var asJSON bool
	if command == "show" {
		flags.IntVar(&in.Revision, "revision", 0, "Revision number.")
		flags.StringVar(&in.Part, "part", "markdown", "Source part.")
		flags.StringVar(&in.SHA256, "sha256", "", "Source digest.")
	} else {
		flags.BoolVar(&asJSON, "json", false, "Write JSON output.")
	}
	if command == "diff" {
		flags.IntVar(&in.From, "from", 0, "Older revision.")
		flags.IntVar(&in.To, "to", 0, "Newer revision.")
	}
	if err := flags.Parse(args); err != nil {
		return flagExitCode(err)
	}
	arg := flags.Arg(0)
	if flags.NArg() > 0 {
		if err := flags.Parse(flags.Args()[1:]); err != nil {
			return flagExitCode(err)
		}
	}
	if flags.NArg() > 0 || arg == "" || command == "diff" && (in.From < 1 || in.To < 1) || command == "show" && in.Revision < 1 {
		flags.Usage()
		return 2
	}
	root, err := genesis.Resolve(*selected)
	if err != nil {
		return fail(stderr, command, err)
	}
	var value any
	switch command {
	case "history":
		value, err = genesis.History(root, arg)
	case "diff":
		value, err = genesis.Diff(root, arg, in.From, in.To)
	case "show":
		value, err = genesis.Show(root, arg, in.Revision, in.SHA256, in.Part)
	}
	if err != nil {
		return fail(stderr, command, err)
	}
	if asJSON {
		return writeResultJSON(stdout, stderr, command, value)
	}
	switch v := value.(type) {
	case []genesis.HistoryEntry:
		for _, entry := range v {
			fmt.Fprintf(stdout, "%.12s  %s  %s\n", entry.Commit, entry.Date, entry.Message)
		}
	case genesis.Difference:
		_, err = io.WriteString(stdout, v.Patch)
	case []byte:
		_, err = stdout.Write(v)
	}
	if err != nil {
		return fail(stderr, command, err)
	}
	return 0
}

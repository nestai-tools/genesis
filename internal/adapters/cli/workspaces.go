package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/nestai-tools/genesis"
)

const registerUsage = "Usage: genesis workspace register [directory] [--name <name>]"
const unregisterUsage = "Usage: genesis workspace unregister <name>"

func runWorkspace(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(stdout, registerUsage)
		fmt.Fprintln(stdout, unregisterUsage)
		return 0
	}
	switch args[0] {
	case "register":
		flags := flag.NewFlagSet("genesis workspace register", flag.ContinueOnError)
		flags.SetOutput(stderr)
		flags.Usage = func() { fmt.Fprintln(stderr, registerUsage) }
		name := flags.String("name", "", "Name in the workspace registry.")
		directory, err := parseDirectory(flags, args[1:])
		if err != nil {
			return flagExitCode(err)
		}
		entry, err := genesis.Register(directory, *name)
		if err != nil {
			fmt.Fprintf(stderr, "genesis workspace register: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Registered workspace %s at %s\n", entry.Name, entry.Path)
		return 0
	case "unregister":
		flags := flag.NewFlagSet("genesis workspace unregister", flag.ContinueOnError)
		flags.SetOutput(stderr)
		flags.Usage = func() { fmt.Fprintln(stderr, unregisterUsage) }
		if err := flags.Parse(args[1:]); err != nil {
			return flagExitCode(err)
		}
		if flags.NArg() != 1 {
			flags.Usage()
			return 2
		}
		name := flags.Arg(0)
		if err := genesis.Unregister(name); err != nil {
			fmt.Fprintf(stderr, "genesis workspace unregister: %v\n", err)
			return 1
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
	for _, entry := range entries {
		if entry.Available {
			fmt.Fprintf(stdout, "%s\t%s\n", entry.Name, entry.Path)
		} else {
			fmt.Fprintf(stdout, "%s\t%s (unavailable)\n", entry.Name, entry.Path)
		}
	}
	return 0
}

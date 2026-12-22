package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/projection"
)

func runStandalone(cmd string, args []string, out, stderr io.Writer) int {
	action := "project." + cmd
	var from, selected string
	flags := flag.NewFlagSet("project "+cmd, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&selected, "workspace", "", "Workspace containing the projection.")
	var noGit bool
	var opt projection.Options
	if cmd == "init" {
		flags.StringVar(&from, "from", "", "Self-contained recipe JSON. Omit for a Go SDK project.")
		flags.BoolVar(&noGit, "no-git", false, "Skip git init.")
	} else {

		flags.BoolVar(&opt.Plan, "plan", false, "Show the plan without writing a generation.")
		flags.BoolVar(&opt.Rebuild, "rebuild", false, "Rebuild from scratch.")
	}
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: genesis project %s NAME_OR_DIRECTORY [options]\n", cmd)
		flags.PrintDefaults()
	}
	var dir string
	if len(args) > 0 && len(args[0]) > 0 && args[0][0] != '-' {
		dir, args = args[0], args[1:]
	}
	if err := flags.Parse(args); err != nil {
		return flagExitCode(err)
	}
	if dir == "" && flags.NArg() == 1 && flags.Arg(0) != "" {
		dir = flags.Arg(0)
	} else if flags.NArg() != 0 || dir == "" {
		flags.Usage()
		return 2
	}
	root, err := genesis.Resolve(selected)
	if err != nil && (cmd != "init" || selected != "") {
		return fail(stderr, action, err)
	}
	if root != "" && projection.ValidName(dir) {
		path := filepath.Join(root, "projections", dir)
		if _, e := os.Stat(path); cmd == "init" || e == nil {
			dir = path
		}
	}
	if cmd == "init" {
		var raw []byte
		var err error
		if from != "" {
			raw, err = os.ReadFile(from)
		}
		if err == nil {
			err = analysis.InitProject(dir, raw, noGit)
		}
		if err != nil {
			return fail(stderr, action, err)
		}
		fmt.Fprintln(out, dir)
		return 0
	}
	report, err := analysis.PublishProject(context.Background(), root, dir, opt)
	if err != nil {
		return fail(stderr, action, err)
	}
	if err = json.NewEncoder(out).Encode(report); err != nil {
		return fail(stderr, action, err)
	}
	return 0
}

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
	"github.com/nestai-tools/genesis/projection/indexes"
)

func runIndexes(action string, args []string, out, stderr io.Writer) int {
	var in genesis.Input
	f := flag.NewFlagSet(action, flag.ContinueOnError)
	f.SetOutput(stderr)
	target := f.String("workspace", "", "Registered workspace.")
	asJSON := f.Bool("json", false, "Write JSON.")
	if action == "project.indexes" {
		f.StringVar(&in.Backend, "backend", "", "Local adapters: both, pgvector or neo4j (default last selection or both).")
		f.BoolVar(&in.Rebuild, "rebuild", false, "Replace generation, reusing cached embeddings.")
		f.BoolVar(&in.IndexStatus, "status", false, "Check published generation and adapters.")
		f.BoolVar(&in.Disable, "disable", false, "Detach indexes from this workspace, retaining database contents.")
	} else if action == "graph" {
		graphFlags(f, &in)
	} else {
		f.IntVar(&in.Limit, "limit", 12, "Results (1..200).")
		f.BoolVar(&in.Draft, "draft", false, "Include unapproved source blocks and proposed knowledge.")
	}
	if err := f.Parse(args); err != nil {
		return flagExitCode(err)
	}
	if action == "retrieve" || action == "graph" {
		if f.NArg() == 0 {
			fmt.Fprintf(stderr, "Usage: genesis %s <query> [options]\n", action)
			return 2
		}
		in.Query = f.Arg(0)
		if err := f.Parse(f.Args()[1:]); err != nil {
			return flagExitCode(err)
		}
		if action == "graph" {
			if err := in.GraphOptions().Validate(); err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
		} else if in.Limit < 1 || in.Limit > 200 {
			return 2
		}
	}
	if f.NArg() != 0 || in.IndexStatus && (in.Rebuild || in.Disable || in.Backend != "") || in.Disable && (in.Rebuild || in.Backend != "") {
		f.Usage()
		return 2
	}
	root, err := genesis.Resolve(*target)
	if err != nil {
		return fail(stderr, action, err)
	}
	in.Root = root
	ctx := context.Background()
	if action == "project.indexes" && !in.IndexStatus && !in.Disable {
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
		if !*asJSON {
			ctx = progressContext(ctx, stderr)
		}
	}
	value, err := genesis.Invoke(ctx, action, in, nil)
	if err != nil {
		return fail(stderr, action, err)
	}
	if *asJSON {
		return writeResultJSON(out, stderr, action, value)
	}
	switch r := value.(type) {
	case indexes.GraphResult:
		printGraph(out, r)
	case analysis.IndexResult:
		fmt.Fprint(out, r.Status)
		if s := r.Index; s != nil {
			fmt.Fprintf(out, " · %s · %s · %d nodes · %d edges · %d entries · %d embedded · %d reused\n%s", s.Backend, s.Phase, s.Nodes, s.Edges, s.Entries, s.Embedded, s.Reused, s.Generation)
			if s.ReusedNodes > 0 || s.ReusedEdges > 0 {
				fmt.Fprintf(out, "\nNeo4j reused %d nodes and %d edges", s.ReusedNodes, s.ReusedEdges)
			}
			if s.Backend != "neo4j" {
				fmt.Fprintf(out, " · %s", s.Model)
			}
		}
		fmt.Fprintln(out)
	case analysis.Retrieval:
		if len(r.Hits) == 0 {
			if in.Draft {
				fmt.Fprintln(out, "No matches.")
			} else {
				fmt.Fprintln(out, "No approved matches. Use --draft to include work in progress.")
			}
		}
		for _, h := range r.Hits {
			tag := ""
			if h.Draft {
				tag = " · DRAFT"
			}
			fmt.Fprintf(out, "%s · %s%s · %s · %s\n", h.Via, h.Kind, tag, printable(h.Label), printable(h.ID))
			if h.Kind == "artifact" {
				fmt.Fprintf(out, "  %s\n", printable(h.Path))
			} else if h.Path != "" {
				fmt.Fprintf(out, "  %s · r%d · block %d\n", printable(h.Path), h.Revision, h.Block)
			}
			fmt.Fprintf(out, "  %.310s\n", printable(h.Text))
		}
	}
	return 0
}

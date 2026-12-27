package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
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
		f.StringVar(&in.Backend, "backend", "", "Local graph backend (neo4j).")
		f.BoolVar(&in.AfterAnalysis, "after-analysis", false, "Publish only completed, accepted analysis. Defer while offline.")
		f.StringVar(&in.ExpectedSources, "expect-sources", "", "Pin the final source set with --after-analysis.")
		f.BoolVar(&in.Rebuild, "rebuild", false, "Rebuild the Neo4j graph from the current files.")
		f.BoolVar(&in.IndexStatus, "status", false, "Check the published graph and Neo4j connection.")
		f.BoolVar(&in.Disable, "disable", false, "Disconnect the graph for this workspace and retain data in Neo4j.")
	} else if action == "project.sqlite" {
		f.BoolVar(&in.Rebuild, "rebuild", false, "Rebuild the local Markdown database.")
		f.BoolVar(&in.IndexStatus, "status", false, "Report Markdown coverage without writing.")
	} else if action == "rg" {
		f.IntVar(&in.Limit, "limit", 50, "Maximum matching lines (1..1000).")
		f.StringVar(&in.Backend, "engine", "auto", "auto (ripgrep with Go fallback), rg, sqlite or go.")
	} else if action == "outline" {
		// Only the workspace and output format apply.
	} else if action == "graph" {
		graphFlags(f, &in)
	} else {
		f.IntVar(&in.Limit, "limit", 12, "Results (1..200).")
		f.BoolVar(&in.Draft, "draft", false, "Include unapproved source blocks and proposed knowledge.")
		f.BoolVar(&in.Markdown, "markdown", false, "Search structured sources locally, including drafts.")
	}
	if err := f.Parse(args); err != nil {
		return flagExitCode(err)
	}
	if action == "retrieve" || action == "graph" || action == "rg" || action == "outline" {
		if f.NArg() == 0 {
			fmt.Fprintf(stderr, "Usage: genesis %s <query> [options]\n", action)
			return 2
		}
		if action == "outline" {
			in.Path = f.Arg(0)
		} else {
			in.Query = f.Arg(0)
		}
		if err := f.Parse(f.Args()[1:]); err != nil {
			return flagExitCode(err)
		}
		if action == "graph" {
			if err := in.GraphOptions().Validate(); err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
		} else if action != "outline" && (in.Limit < 1 || in.Limit > 1000 || action != "rg" && in.Limit > 200) {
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
	if (action == "project.indexes" || action == "project.sqlite") && !in.IndexStatus && !in.Disable {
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
	case analysis.MarkdownMatches:
		for _, m := range r.Matches {
			fmt.Fprintf(out, "%s:%d:%s\n", m.Path, m.Line, m.Text)
		}
	case analysis.MDOutline:
		for _, h := range r.Headings {
			fmt.Fprintf(out, "%d %s %s\n", h.Line, strings.Repeat("#", h.Level), h.Title)
		}
		show := func(dir string, links []analysis.MDLink) {
			for _, l := range links {
				target := l.Path
				if l.Fragment != "" {
					target += "#" + l.Fragment
				}
				fmt.Fprintf(out, "%s %s · %d\n", dir, target, l.Line)
			}
		}
		show("→", r.Outgoing)
		show("←", r.Incoming)
	case analysis.SQLiteStatus:
		printSQLite(out, r)
	case analysis.SQLiteResult:
		printSQLite(out, r.SQLiteStatus)
		fmt.Fprintf(out, "%d built · %d reused\n", r.Built, r.Reused)
	case indexes.GraphResult:
		printGraph(out, r)
	case analysis.IndexResult:
		fmt.Fprint(out, r.Status)
		if s := r.Index; s != nil {
			fmt.Fprintf(out, " · %s · %s · %d nodes · %d edges\n%s", s.Backend, s.Phase, s.Nodes, s.Edges, s.Generation)
			if s.ReusedNodes > 0 || s.ReusedEdges > 0 {
				fmt.Fprintf(out, "\nNeo4j reused %d nodes and %d edges", s.ReusedNodes, s.ReusedEdges)
			}
		}
		fmt.Fprintln(out)
	case analysis.Retrieval:
		if len(r.Hits) == 0 {
			if in.Draft || in.Markdown {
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

func printSQLite(out io.Writer, v analysis.SQLiteStatus) {
	fmt.Fprintf(out, "SQLite FTS5 · %d/%d documents · %d sections · %d blocks · %d Markdown files · %d links\n", v.Documents, v.Total, v.Sections, v.Blocks, v.Files, v.Links)
}

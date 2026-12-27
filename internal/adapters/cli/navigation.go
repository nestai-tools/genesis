package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/projection"
)

func runNavigation(action string, args []string, stdout, stderr io.Writer) int {
	var in genesis.Input
	var withLinks bool
	command := strings.ReplaceAll(action, ".", " ")
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	target := flags.String("workspace", "", "Registered workspace.")
	asJSON := flags.Bool("json", false, "Write JSON output.")
	if action == "search" {
		flags.BoolVar(&withLinks, "with-links", false, "Search this workspace and direct read dependencies.")
	}
	arg := "<uuid>"
	build := action == "project.knowledge"
	if build {
		arg = ""
		flags.BoolVar(&in.Plan, "plan", false, "Show changes without publishing.")
		flags.BoolVar(&in.Rebuild, "rebuild", false, "Render every projection from accepted knowledge.")
	} else {
		if action == "search" || action == "context" {
			arg = "<query>"
			flags.StringVar(&in.Type, "type", "", "Restrict artifacts to a type.")
		}
		if action == "context" {
			flags.BoolVar(&in.Markdown, "markdown", false, "Use current source blocks, including drafts. Incompatible with --type.")
			flags.IntVar(&in.Budget, "budget", 4000, "Maximum estimated tokens of Markdown (four Unicode characters per token).")
		} else {
			flags.IntVar(&in.Limit, "limit", 20, "Maximum number of results.")
			flags.IntVar(&in.Offset, "offset", 0, "Skip this many results.")
		}
		if action == "timeline" {
			arg = "[uuid]"
			flags.BoolVar(&in.Chronological, "chronological", false, "Order reviewed events in time (default without UUID).")
			flags.IntVar(&in.From, "from", 0, "Earliest year, inclusive.")
			flags.IntVar(&in.To, "to", 0, "Latest year, inclusive.")
		}
		if action == "relations" {
			flags.IntVar(&in.Depth, "depth", 1, "Maximum number of links to traverse in either direction.")
		}
	}
	flags.Usage = func() { fmt.Fprintf(stderr, "Usage: genesis %s %s [options]\n", command, arg); flags.PrintDefaults() }
	if err := flags.Parse(args); err != nil {
		return flagExitCode(err)
	}
	if !build && (action != "timeline" || flags.NArg() > 0) {
		if flags.NArg() == 0 {
			flags.Usage()
			return 2
		}
		if arg == "<query>" {
			in.Query = flags.Arg(0)
		} else {
			in.ID = flags.Arg(0)
		}
		if err := flags.Parse(flags.Args()[1:]); err != nil {
			return flagExitCode(err)
		}
	}
	badYear := false
	flags.Visit(func(f *flag.Flag) {
		if (f.Name == "from" || f.Name == "to") && f.Value.String() == "0" {
			badYear = true
		}
	})
	if badYear || flags.NArg() != 0 || in.Offset < 0 || !build && action != "context" && in.Limit <= 0 || action == "context" && in.Budget <= 0 || action == "relations" && in.Depth <= 0 || in.Markdown && in.Type != "" {
		flags.Usage()
		return 2
	}
	root, err := genesis.Resolve(*target)
	if err != nil {
		return fail(stderr, command, err)
	}
	if withLinks {
		res, err := analysis.SearchLinked(context.Background(), root, analysis.NavigationOptions{Query: in.Query, Type: in.Type, Limit: in.Limit, Offset: in.Offset})
		if err != nil {
			return fail(stderr, command, err)
		}
		if *asJSON {
			return writeResultJSON(stdout, stderr, command, res)
		}
		for _, h := range res.Hits {
			fmt.Fprintf(stdout, "%s (%s) · %s r%d · %s · %s %s %s\n", printable(h.Workspace), h.WorkspaceID, h.Document, h.Revision, h.Path, h.ID, printable(h.Type), printable(h.Label))
		}
		return 0
	}
	in.Root = root
	value, err := genesis.Invoke(context.Background(), action, in, nil)
	if err != nil {
		return fail(stderr, command, err)
	}
	if *asJSON {
		return writeResultJSON(stdout, stderr, command, value)
	}
	if build {
		p := value.(projection.Plan)
		fmt.Fprintf(stdout, "%s · %d pages · %d rendered · %d reused · %d changed · %d removed\n", p.Index, p.Pages, p.Built, p.Reused, len(p.Changed), len(p.Removed))
		if in.Plan {
			for _, name := range p.Changed {
				fmt.Fprintln(stdout, "+ "+name)
			}
			for _, name := range p.Removed {
				fmt.Fprintln(stdout, "- "+name)
			}
		}
		return 0
	}
	out := value.(analysis.Navigation)
	if p := out.Context; p != nil {
		fmt.Fprint(stdout, p.Content)
		if in.Markdown {
			fmt.Fprintf(stderr, "Markdown · Estimated tokens %d/%d · Source blocks %d/%d\n", p.Tokens, p.Budget, p.Evidence, out.Total)
			return 0
		}
		fmt.Fprintf(stderr, "Estimated tokens %d/%d · Artifacts %d/%d · Evidence %d/%d\n", p.Tokens, p.Budget, p.Included, out.Total, p.Evidence, p.Evidence+p.Unread)
		return 0
	}
	if n := out.Entity; n != nil {
		fmt.Fprintf(stdout, "%s · %s · %s\n%s\n%s\n", n.Label, n.Type, n.ID, n.Description, n.Card)
		if len(n.Aliases) > 0 {
			fmt.Fprintln(stdout, "Aliases · "+strings.Join(n.Aliases, ", "))
		}
		for _, note := range n.Reviews {
			fmt.Fprintf(stdout, "Review · %s · %s → %s · %s\n%s\n", note.Name, note.Incoming, note.Target, note.Reason, note.Audit)
		}
	}
	for _, n := range out.Matches {
		fmt.Fprintf(stdout, "%s  %s  %s\n", n.ID, n.Type, n.Label)
	}
	for _, s := range out.Sections {
		fmt.Fprintf(stdout, "%s  %s\n", s.Path, s.Title)
	}
	for _, e := range out.Events {
		c := e.Source
		fmt.Fprintf(stdout, "%s · %s · %s\n  %s r%d · %s · block %d\n  %s\n", printable(out.Labels[e.Artifact]), printable(e.String()), e.ID, c.DocumentID, c.Revision, c.Path, c.Block, printable(c.Quote))
	}
	for _, l := range out.TimeLinks {
		fmt.Fprintf(stdout, "%s → %s → %s\n  %s · block %d · %s\n", printable(out.EventLabels[l.From]), l.Kind, printable(out.EventLabels[l.To]), l.Source.Path, l.Source.Block, printable(l.Source.Quote))
	}
	for _, f := range out.TemporalFindings {
		fmt.Fprintf(stdout, "Temporal discovery · %s · %s\n  %s\n", printable(f.String()), f.ID, printable(f.Reason))
		for _, id := range f.Events {
			fmt.Fprintf(stdout, "  %s · %s\n", printable(out.EventLabels[id]), id)
		}
	}
	for _, f := range out.Items {
		if f.Kind == "inferred" {
			fmt.Fprintf(stdout, "[%d] %s\n", f.Depth, printable(f.Text))
			for _, c := range f.Sources {
				fmt.Fprintf(stdout, "  %s r%d · %s · block %d\n  %s\n", c.DocumentID, c.Revision, c.Path, c.Block, printable(c.Quote))
			}
			continue
		}
		c := f.Source
		loc := fmt.Sprintf("%s · block %d", c.Path, c.Block)
		if c.Archived {
			loc = "archive · knowledge/evidence/" + c.ID + ".gfb"
		}
		if f.Depth > 0 {
			fmt.Fprintf(stdout, "[%d] ", f.Depth)
		}
		fmt.Fprintf(stdout, "%s\n  %s r%d · %s · %d [%d,%d)\n  %s\n", f.Text, c.DocumentID, c.Revision, loc, c.Fragment, c.Start, c.End, c.Quote)
	}
	fmt.Fprintf(stdout, "Total %d", out.Total)
	if out.More {
		fmt.Fprintf(stdout, " · next --offset %d", out.Offset+in.Limit)
	}
	fmt.Fprintln(stdout)
	return 0
}

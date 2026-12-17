package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/projection/indexes"
)

func graphFlags(f *flag.FlagSet, in *genesis.Input) {
	var defaults indexes.GraphOptions
	defaults.Defaults()
	f.Usage = func() {
		fmt.Fprintln(f.Output(), "Usage: genesis graph <name|alias|uuid> [options]")
		f.PrintDefaults()
	}
	f.IntVar(&in.Depth, "depth", defaults.Depth, "Maximum distance from the root (1..5).")
	f.IntVar(&in.Branches, "branches", defaults.Branches, "Links per parent (1..200).")
	f.IntVar(&in.Limit, "limit", defaults.Limit, "Total links in the tree (1..200).")
	f.StringVar(&in.Kind, "kind", defaults.Kind, "Link kind: all, relation (direct) or inferred.")
	f.StringVar(&in.Direction, "direction", defaults.Direction, "Link direction at each step: both, in or out.")
	f.StringVar(&in.Relation, "relation", "", "Case-insensitive substring of the relation predicate.")
	f.StringVar(&in.Document, "document", "", "Require a source from this document ID. Keep all premises.")
	f.BoolVar(&in.Quotes, "quotes", false, "Show verified quotations and Markdown addresses.")
}

func printGraph(w io.Writer, r indexes.GraphResult) {
	if r.Root == nil {
		if len(r.Matches) == 0 {
			fmt.Fprintln(w, "No approved match. Try genesis search <term> to find the name or UUID.")
			return
		}
		fmt.Fprintln(w, "Multiple matches. Run genesis graph <uuid> with one of these IDs:")
		for _, c := range r.Matches {
			fmt.Fprintf(w, "  %s  %s · %s\n", printable(c.ID), printable(c.Label), printable(c.Type))
		}
		if r.Truncated {
			fmt.Fprintln(w, "More matches available via genesis search <term>.")
		}
		return
	}
	fmt.Fprintf(w, "%s · %s · %s\n", printable(r.Root.Label), printable(r.Root.Type), printable(r.Root.ID))
	numbers := map[string]int{}
	var refs []indexes.GraphSource
	var render func(*indexes.Branch, string)
	render = func(b *indexes.Branch, prefix string) {
		for i, child := range b.Children {
			connector, indent := "├── ", "│   "
			if i == len(b.Children)-1 {
				connector, indent = "└── ", "    "
			}
			arrow := "→"
			if child.Direction == "in" {
				arrow = "←"
			}
			fmt.Fprintf(w, "%s%s%s %s %s %s", prefix, connector, arrow, printable(child.Predicate), arrow, printable(child.Label))
			if child.Kind == "inferred" {
				fmt.Fprint(w, " [inferred]")
			}
			if child.Reference {
				fmt.Fprint(w, " ↩")
			}
			for _, src := range child.Sources {
				if src.Quote == "" {
					continue
				}
				if numbers[src.ID] == 0 {
					refs = append(refs, src)
					numbers[src.ID] = len(refs)
				}
				fmt.Fprintf(w, " [%d]", numbers[src.ID])
			}
			fmt.Fprintln(w)
			render(child, prefix+indent)
		}
	}
	render(r.Root, "")
	if r.Edges == 0 {
		fmt.Fprintln(w, "No matching links.")
	}
	if r.Truncated {
		fmt.Fprintln(w, "Tree limited. Increase --branches or --limit, or narrow the filters.")
	}
	if r.Edges != 0 && len(refs) == 0 {
		fmt.Fprintln(w, "Use --quotes for sources or --json for IDs and paths.")
	}
	for i, src := range refs {
		fmt.Fprintf(w, "\n[%d] %s · r%d · block %d\n", i+1, printable(src.Path), src.Revision, src.Block)
		for _, line := range strings.Split(src.Quote, "\n") {
			fmt.Fprintln(w, "    "+printable(line))
		}
	}
}

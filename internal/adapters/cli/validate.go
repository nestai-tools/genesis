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
)

func runValidation(args []string, out, stderr io.Writer) int {
	f := flag.NewFlagSet("genesis project validate", flag.ContinueOnError)
	f.SetOutput(stderr)
	var in genesis.Input
	selected := f.String("workspace", "", "Registered workspace.")
	asJSON := f.Bool("json", false, "Write JSON.")
	f.BoolVar(&in.Indexes, "indexes", false, "Also build private Neo4j and pgvector generations with local Qwen3 and clean them up.")
	f.IntVar(&in.Limit, "limit", 12, "Compare top hits in order (1..200).")
	f.Func("commit", "Git commit hash or HEAD. Repeat in order. Defaults to accepted knowledge and synthesis checkpoints through HEAD.", func(v string) error { in.Commits = append(in.Commits, v); return nil })
	f.Func("query", "Retrieval probe. Repeat for more queries. Defaults to an accepted label.", func(v string) error { in.Queries = append(in.Queries, v); return nil })
	if err := f.Parse(args); err != nil {
		return flagExitCode(err)
	}
	if f.NArg() != 0 || in.Limit < 1 || in.Limit > 200 {
		f.Usage()
		return 2
	}
	root, err := genesis.Resolve(*selected)
	if err != nil {
		return fail(stderr, "project validate", err)
	}
	in.Root = root
	in.ValidationProgress = func(s string) { fmt.Fprintln(stderr, s) }
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	result, err := genesis.Invoke(ctx, "project.validate", in, nil)
	if err != nil {
		return fail(stderr, "project validate", err)
	}
	r := result.(analysis.ValidationResult)
	if *asJSON {
		if code := writeResultJSON(out, stderr, "project validate", r); code != 0 {
			return code
		}
	} else {
		for _, s := range r.Steps {
			fmt.Fprintf(out, "%.12s · %d pages · %d rendered · %d reused · %d ms\n", s.Commit, s.Pages, s.Built, s.Reused, s.ProjectionMS)
			if i := s.Index; i != nil {
				fmt.Fprintf(out, "  Indexes · %d nodes · %d edges · %d embedded · %d reused · %d ms\n", i.Nodes, i.Edges, i.Embedded, i.Reused, s.IndexMS)
			}
			if s.LostIDs != (analysis.Counts{}) {
				fmt.Fprintf(out, "  Removed IDs · %+v\n", s.LostIDs)
			}
		}
		fmt.Fprintf(out, "Git views · %s · %d artifacts · %d relations · %d active citations\n", r.Published, r.Full.Counts.Artifacts, r.Full.Counts.Relations, r.Full.ActiveEvidence)
		fmt.Fprintf(out, "Full · %d pages · %d ms · repeat %d rendered · unchanged HEAD %t\n", r.Full.Pages, r.Full.ProjectionMS, r.Repeat.Built, r.NoCommit)
		if i := r.Full.Index; i != nil {
			fmt.Fprintf(out, "Neo4j · %d nodes · %d edges · pgvector · %d compared · %d outside tolerance %.4g · max distance %.8g · full indexes %d ms\n", i.Nodes, i.Edges, r.MatchedVectors, r.OutsideTolerance, r.Tolerance, r.MaxDistance, r.Full.IndexMS)
		}
		for _, p := range r.Queries {
			match := "same"
			if p.OtherDigest != "" {
				match = "different"
			}
			fmt.Fprintf(out, "%s · %s · %d hits · %s\n", p.Via, printable(p.Query), p.Hits, match)
		}
		for _, d := range r.Differences {
			fmt.Fprintln(out, "Difference ·", printable(d))
		}
		fmt.Fprintf(out, "Validation %s · %d files · %d differences\n", r.Status, r.Files, len(r.Differences))
	}
	if r.Status != "passed" {
		return 1
	}
	return 0
}

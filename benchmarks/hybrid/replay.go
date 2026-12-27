package main

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

// Save only the query plan and addresses of quotations from the original run.
// No document excerpts or generated responses are required to compare retrieval.
type replayCase struct {
	Question string              `json:"question"`
	Plan     analysis.HybridPlan `json:"plan"`
	Cited    []address           `json:"cited"`
}

type packet struct {
	Sources []address
	Graph   string
	Elapsed time.Duration
}

func retrieve(root string, opt analysis.AskOptions, plan analysis.HybridPlan) packet {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	// Use real task preparation and submission. No provider is connected.
	start := time.Now()
	task, err := analysis.Ask(ctx, root, opt, nil)
	must(err)
	if task.Task == nil || task.Stage != "ask-plan" {
		panic("expected a planning task")
	}
	opt.Ticket = task.Task.Ticket
	opt.Answer, err = json.Marshal(plan)
	must(err)
	result, err := analysis.Ask(ctx, root, opt, nil)
	must(err)
	got := packet{Elapsed: time.Since(start), Graph: result.GraphStatus}
	if result.Task != nil {
		_, input, _ := strings.Cut(result.Task.Prompt, "\nInput JSON\n")
		var data struct{ Sources []address }
		must(json.Unmarshal([]byte(input), &data))
		got.Sources = data.Sources
	}
	if result.Included != len(got.Sources) {
		panic("missing prompt sources")
	}
	return got
}

// Include rank in the digest. A different ordering can change an answer
// even if the number of sources and covered reference groups stays equal.
func addressesDigest(refs []address) string {
	h := sha256.New()
	for _, ref := range refs {
		fmt.Fprintf(h, "%s\t%d\n", ref.Doc, ref.Block)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func missing(refs, packet []address) int {
	n := 0
	for _, r := range refs {
		if !slices.Contains(packet, r) {
			n++
		}
	}
	return n
}

// Toggle only this process's config path, leaving the server and its data alone.
func replay(root, out, file string, questions []question, settings analysis.Settings, budget, rounds int) {
	var fixtures []replayCase
	data, err := os.ReadFile(file)
	must(err)
	must(wire.Unmarshal(data, &fixtures))
	if len(fixtures) != len(questions) {
		panic("unexpected number of plans")
	}
	output, err := os.OpenFile(filepath.Join(out, "replay.csv"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	must(err)
	defer output.Close()
	w := csv.NewWriter(output)
	must(w.Write(strings.Fields("id round offline_ms online_ms offline_blocks online_blocks online_only offline_only groups offline_groups online_groups quotes missed_offline missed_online graph offline_order_sha256 online_order_sha256")))
	env, set := os.LookupEnv("GENESIS_INDEX_ENV")
	online := func() {
		if set {
			must(os.Setenv("GENESIS_INDEX_ENV", env))
		} else {
			must(os.Unsetenv("GENESIS_INDEX_ENV"))
		}
	}
	defer online()
	for round := 0; round < rounds; round++ {
		for i, q := range questions {
			f := fixtures[i]
			if f.Question != q.Q {
				panic("question and saved plan differ")
			}
			opt := analysis.AskOptions{Query: q.Q, Settings: settings, Budget: budget, Hybrid: true, ExpectedSources: pin}
			var off, on packet
			for turn := 0; turn < 2; turn++ {
				if (i+round+turn)%2 == 0 {
					must(os.Setenv("GENESIS_INDEX_ENV", filepath.Join(out, "absent.env")))
					off = retrieve(root, opt, f.Plan)
				} else {
					online()
					on = retrieve(root, opt, f.Plan)
				}
			}
			if !(off.Graph == "offline" && on.Graph == "used" ||
				len(q.Evidence) == 0 && off.Graph == on.Graph && (on.Graph == "skipped" || on.Graph == "no_matches")) {
				panic(fmt.Sprintf("unexpected graph status for %d: %s vs %s", i+1, off.Graph, on.Graph))
			}
			var row []string
			for _, v := range []any{i + 1, round + 1, off.Elapsed.Milliseconds(), on.Elapsed.Milliseconds(), len(off.Sources), len(on.Sources), missing(on.Sources, off.Sources), missing(off.Sources, on.Sources), len(q.Evidence), coverage(q, off.Sources), coverage(q, on.Sources), len(f.Cited), missing(f.Cited, off.Sources), missing(f.Cited, on.Sources), on.Graph, addressesDigest(off.Sources), addressesDigest(on.Sources)} {
				row = append(row, fmt.Sprint(v))
			}
			must(w.Write(row))
			w.Flush()
			must(w.Error())
			fmt.Println(strings.Join(row, " "))
		}
	}
}

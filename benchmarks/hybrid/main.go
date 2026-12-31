// Command hybrid runs the real Ask workflow with and without planning.
// The gold addresses are used only for evaluation, never in the prompt.
package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/ai"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

const pin = "57beaa01323174908cf14e78228925c75eeb030a39090e218ded5241deb7ed85"

type question struct {
	Q        string
	Evidence []map[string][]int
}
type address struct {
	Doc   string `json:"document_id"`
	Block int    `json:"block"`
}

func coverage(q question, refs []address) int {
	count := 0
	for _, group := range q.Evidence {
		hit := false
		for prefix, nums := range group {
			for _, r := range refs {
				if strings.HasPrefix(r.Doc, "SRC-"+prefix) && slices.Contains(nums, r.Block) {
					hit = true
				}
			}
		}
		if hit {
			count++
		}
	}
	return count
}

// A second check outside the timed region compares the final quote and
// its exact byte offsets to the original extraction, independently of FTS.
func citations(root string, result analysis.AskResult) ([]address, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	var refs []address
	for _, s := range result.Sources {
		rev, fragments, _, err := workspace.LatestSource(dir, s.Document)
		if err != nil {
			return nil, err
		}
		if rev.SHA256 != s.SHA || s.Revision != rev.Number || s.Fragment < 1 || s.Fragment > len(fragments) {
			return nil, fmt.Errorf("stale source %s", s.Document)
		}
		text := fragments[s.Fragment-1].Text
		if s.Start < 0 || s.End > len(text) || s.End <= s.Start || text[s.Start:s.End] != s.Quote {
			return nil, fmt.Errorf("citation differs from extraction %s #%d", s.Document, s.Block)
		}
		refs = append(refs, address{s.Document, s.Block})
	}
	return refs, nil
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	root := flag.String("root", "", "GRIEG-v2 workspace")
	out := flag.String("out", "", "new, private output directory")
	provider := flag.String("provider", "", "explicit model provider (codex, claude or api)")
	model := flag.String("model", "gpt-6.2-sol", "model ID")
	effort := flag.String("effort", "medium", "reasoning effort")
	cases := flag.String("cases", "benchmarks/markdown/grieg.json", "local question set")
	budget := flag.Int("budget", 0, "source token limit (default adaptive)")
	mode := flag.String("mode", "both", "both, markdown or hybrid")
	replayFile := flag.String("replay", "", "replay fixed plans from a GNS1 file without a model")
	repeats := flag.Int("repeat", 3, "paired rounds per question for replay")
	flag.Parse()
	if *root == "" || *out == "" || (*provider == "") == (*replayFile == "") || *repeats < 1 ||
		*replayFile != "" && *mode != "both" || !slices.Contains([]string{"markdown", "hybrid", "both"}, *mode) {
		flag.Usage()
		os.Exit(2)
	}
	settings := analysis.Settings{Provider: *provider, Model: *model, Effort: *effort, Language: "pl"}
	raw, err := os.ReadFile(*cases)
	must(err)
	var questions []question
	must(json.Unmarshal(raw, &questions))
	if *mode != "markdown" || *replayFile != "" {
		graph, err := analysis.ProjectIndexes(context.Background(), *root, analysis.IndexOptions{Status: true})
		must(err)
		if graph.Status != "current" || graph.Index == nil || graph.Index.Phase != "accepted" {
			panic("expected current accepted graph before benchmark")
		}
	}
	must(os.Mkdir(*out, 0700))
	if *replayFile != "" {
		replay(*root, *out, *replayFile, questions, settings, *budget, *repeats)
		return
	}
	generate, err := ai.Local(settings)
	must(err)
	file, err := os.OpenFile(filepath.Join(*out, "times.csv"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	must(err)
	defer file.Close()
	w := csv.NewWriter(file)
	must(w.Write(strings.Fields("id mode total_ms plan_ms answer_ms local_ms status graph graph_blocks included omitted tokens reference_groups selected_groups cited_groups verified_quotes")))
	var fixtures []replayCase
	failed := 0
	for i, q := range questions {
		order := []string{"markdown", "hybrid"}
		if i%2 == 1 {
			slices.Reverse(order)
		}
		for _, name := range order {
			if *mode != "both" && *mode != name {
				continue
			}
			var planTime, answerTime time.Duration
			var selected []address
			measure := func(ctx context.Context, t analysis.Task) (json.RawMessage, error) {
				_, input, _ := strings.Cut(t.Prompt, "\nInput JSON\n")
				var payload struct {
					Stage   string
					Sources []address
				}
				if err := json.Unmarshal([]byte(input), &payload); err != nil {
					return nil, err
				}
				start := time.Now()
				reply, err := generate(ctx, t)
				elapsed := time.Since(start)
				if payload.Stage == "ask-plan" {
					planTime += elapsed
				} else {
					answerTime += elapsed
					selected = payload.Sources
				}
				return reply, err
			}
			opt := analysis.AskOptions{Query: q.Q, Settings: settings, Budget: *budget, Markdown: name == "markdown", Hybrid: name == "hybrid", ExpectedSources: pin}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			start := time.Now()
			r, err := analysis.Ask(ctx, *root, opt, measure)
			total := time.Since(start)
			cancel()
			if err != nil {
				fmt.Fprintf(os.Stderr, "%02d %s: %v\n", i+1, name, err)
				failed++
				r.Status = "error"
			}
			if opt.Hybrid && slices.Contains([]string{"offline", "disabled", "stale", "unavailable"}, r.GraphStatus) {
				panic("hybrid graph unavailable, retry benchmark")
			}
			refs, err := citations(*root, r)
			must(err)
			if opt.Hybrid && r.HybridPlan != nil {
				fixtures = append(fixtures, replayCase{Question: q.Q, Plan: *r.HybridPlan, Cited: refs})
			}
			record, err := wire.Marshal(r)
			must(err)
			must(os.WriteFile(filepath.Join(*out, fmt.Sprintf("%02d-%s.gfb", i+1, name)), record, 0600))
			var row []string
			for _, value := range []any{i + 1, name, total.Milliseconds(), planTime.Milliseconds(), answerTime.Milliseconds(), (total - planTime - answerTime).Milliseconds(), r.Status, r.GraphStatus, r.GraphBlocks, r.Included, r.Omitted, r.Tokens, len(q.Evidence), coverage(q, selected), coverage(q, refs), len(refs)} {
				row = append(row, fmt.Sprint(value))
			}
			must(w.Write(row))
			w.Flush()
			must(w.Error())
			fmt.Println(strings.Join(row, " "))
		}
	}
	if len(fixtures) > 0 && len(fixtures) == len(questions) {
		data, err := wire.Marshal(fixtures)
		must(err)
		must(os.WriteFile(filepath.Join(*out, "plans.gfb"), data, 0600))
	}
	if failed > 0 {
		os.Exit(1)
	}
}

package analysis_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func TestOccurrenceHandoff(t *testing.T) {
	for _, combined := range []bool{false, true} {
		t.Run(fmt.Sprintf("combined=%t", combined), func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			root := sample(t, example+"\n\n"+example)
			ctx := t.Context()
			if _, err := analysis.ConfigureSchema(ctx, root, []string{"grants", "technical", "scientific", "literature"}, nil); err != nil {
				t.Fatal(err)
			}
			const hits = `[{"type":"Parameter","blocks":[1,1,77]},{"type":"Formula","blocks":[2]}]`
			calls := 0
			gen := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
				schema := string(task.Schema)
				switch {
				case strings.Contains(schema, "document_type"):
					b, err := onePerBlock(ctx, task)
					if combined {
						if !strings.Contains(schema, `"occurrences"`) {
							return nil, fmt.Errorf("missing combined map contract")
						}
						return []byte(strings.TrimSuffix(string(b), "}") + `,"schema_scan":{"complete":true,"candidates":[],"occurrences":` + hits + `}}`), err
					}
					return b, err
				case strings.Contains(schema, `"proposals"`):
					if combined || !strings.Contains(schema, `"occurrences"`) {
						return nil, fmt.Errorf("unexpected standalone scan")
					}
					return []byte(`{"proposals":[],"occurrences":` + hits + `}`), nil
				}
				calls++
				if calls > 2 {
					return nil, fmt.Errorf("unexpected extraction call")
				}
				want := fmt.Sprintf(`"block_hints":[{"type":"%s","blocks":[%d]}]`, []string{"Parameter", "Formula"}[calls-1], calls)
				if !strings.Contains(task.Prompt, want) || !strings.Contains(task.Prompt, example) {
					return nil, fmt.Errorf("missing %s or source text", want)
				}
				return groupedReply(calls), nil
			}
			if !combined {
				if _, err := analysis.Analyze(ctx, root, analysis.Options{ID: "book", Stage: "structure", Settings: analysis.Settings{Provider: "host"}}, gen); err != nil {
					t.Fatal(err)
				}
			}
			opt := analysis.ProcessOptions{Until: "knowledge", BatchSections: 1}
			if _, err := analysis.Process(ctx, root, opt, gen); err != nil {
				t.Fatal(err)
			}
			state := schemaState(t, root)
			h := state.Occurrences["book"]
			if calls != 2 || len(h) != 2 || h[1].Type != "Parameter" || !slices.Equal(h[1].Blocks, []int{1}) || len(state.Proposals) != 0 || state.Base.Types["Formula"].Name == "" {
				t.Fatal(calls, h)
			}
			if _, err := analysis.Process(ctx, root, opt, func(context.Context, analysis.Task) (json.RawMessage, error) {
				return nil, fmt.Errorf("unchanged run should not require generation")
			}); err != nil {
				t.Fatal(err)
			}
			for _, parallel := range []bool{false, true} {
				prep, err := analysis.Analyze(ctx, root, analysis.Options{ID: "book", Stage: "knowledge", Parallel: parallel}, nil)
				if err != nil || prep.Task == nil {
					t.Fatal("prepare", parallel, err)
				}
				prompt := prep.Task.Prompt
				if !strings.Contains(prompt, `"type":"Parameter","blocks":[1]`) || strings.Contains(prompt, `"type":"Formula","blocks":[2]`) != parallel {
					t.Fatal("wrong hint scope for prepare, parallel", parallel)
				}
			}
		})
	}
}

package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/internal/workspace"
)

func TestSectionRangesKeepWholeBlocks(t *testing.T) {
	s := session{source: &source{}, structure: &structure{}}
	for i, n := range []int{2, 3, 7, 9, 1, 1, 2} {
		s.blocks = append(s.blocks, block{ID: i + 1, End: n})
	}
	s.structure.Sections = []section{{First: 1, Last: 2}, {First: 3, Last: 5}, {First: 6, Last: 6}, {First: 7, Last: 7}}
	for _, test := range []struct {
		start, sections, size int
		want                  []span
	}{
		{0, 2, 100, []span{{0, 5}, {5, 7}}},
		{1, 4, 10, []span{{1, 2}, {2, 3}, {3, 5}, {5, 7}}},
		{2, 4, 3, []span{{2, 3}, {3, 4}, {4, 6}, {6, 7}}},
		{5, 1, 10, []span{{5, 6}, {6, 7}}},
		{7, 1, 5, nil},
	} {
		got := s.ranges(test.start, ProcessOptions{BatchSections: test.sections, BatchBytes: test.size})
		if !slices.Equal(got, test.want) {
			t.Error(got, test)
		}
	}
}

func TestAdaptiveCheckSplitsWithoutSkippingBlocks(t *testing.T) {
	root := t.TempDir()
	doc := CheckDocument{ID: "doc"}
	for i := 1; i <= 5; i++ {
		doc.Blocks = append(doc.Blocks, InputBlock{ID: i, Text: fmt.Sprint("word", i)})
	}
	target := "aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa"
	var findings []Finding
	makeBatch := func() workflowBatch {
		return checkBatch(doc, CheckAnswer{Group: 1, Artifacts: []string{target}}, []artifact{{ID: target}}, doc.Blocks, map[string]bool{target: true}, &findings, true, nil)
	}
	var seen []int
	attempts := 0
	generate := func(ctx context.Context, task Task) (json.RawMessage, error) {
		attempts++
		var in struct{ Blocks []InputBlock }
		_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			return nil, err
		}
		if len(in.Blocks) == 5 {
			return nil, context.DeadlineExceeded
		}
		for _, b := range in.Blocks {
			seen = append(seen, b.ID)
		}
		return []byte(fmt.Sprintf(`{"findings":[{"kind":"mention","block":%d,"quote":%q,"artifact":%q,"name":%q,"predicate":"","target":"","value":"","note":"literal"}]}`, in.Blocks[0].ID, in.Blocks[0].Text, target, in.Blocks[0].Text)), nil
	}
	earlier := Settings{Provider: "codex", Model: "previous", Effort: "medium"}
	for _, opt := range []WorkflowOptions{
		{Workers: 2, Settings: earlier},
		{Workers: 2, Settings: earlier},
		{Workers: 2, Settings: Settings{Provider: "codex", Model: "next", Effort: "low"}, checkPrior: []Settings{{Model: "another"}, earlier}},
	} {
		findings = nil
		_, err := exchanges(t.Context(), root, "crosscheck", "snapshot", opt, generate, []workflowBatch{makeBatch()})
		if err != nil {
			t.Fatal(err)
		}
		if len(findings) != 2 || findings[0].Block != 1 || findings[1].Block != 3 || attempts != 3 || !slices.Equal(seen, []int{1, 2, 3, 4, 5}) {
			t.Fatal(findings, attempts, seen)
		}
	}
}

func TestCorruptBatchFailsClosed(t *testing.T) {
	root := t.TempDir()
	dir, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err := dir.MkdirAll(".genesis/analysis", 0700); err != nil {
		t.Fatal(err)
	}
	if err := workspace.Publish(dir, ".genesis/analysis/test.json", []byte("{}"), true); err != nil {
		t.Fatal(err)
	}
	r := batchRunner{dir, func(context.Context, Task) (json.RawMessage, error) {
		t.Fatal("cache should not invoke provider")
		return nil, nil
	}}
	if _, err := r.run(t.Context(), Task{Ticket: "test"}, true, func(b []byte) error { _, err := expandEvidence(b); return err }); err == nil {
		t.Fatal("accepted corrupt cache")
	}
	for _, i := range []int{-1, 1} {
		if _, err := expandEvidence([]byte(fmt.Sprintf(`{"evidence":[{"block":1,"quote":"text"}],"mentions":[{"artifact":"a","name":"text","evidence":%d}],"artifacts":[],"relations":[],"assertions":[]}`, i))); err == nil {
			t.Fatal(i)
		}
	}
}

func TestLongtableBoundaries(t *testing.T) {
	header := `\Chapter{Index}
\begin{longtable}{l l r}
Year & Author & Article\\
\endhead`
	body := header + "\n"
	for i := 1; i <= 338; i++ {
		body += fmt.Sprintf("%d & Żuk\n& %d\\\\\n", 1600+i, i)
	}
	body += `\end{longtable}`
	rows := parseTable(body)
	if rows == nil || rows.header != header || len(rows.offsets) != 339 || rows.offsets[0] != 0 || rows.offsets[338] != len(body) {
		t.Fatal(rows)
	}
	for i := 1; i < 338; i++ {
		if !strings.HasSuffix(body[:rows.offsets[i]], fmt.Sprintf("& %d\\\\\n", i)) {
			t.Fatal(i)
		}
	}
	for _, s := range []string{header, "A & B\nC & D", `\begin{longtable}{ll}
\begin{matrix}
1 & 2\\
3 & 4\\
\end{matrix}
\end{longtable}`} {
		if parseTable(s) != nil {
			t.Fatal("unsafe row split", s)
		}
	}
}

func TestQueueDoesNotRetryFatalFailures(t *testing.T) {
	for _, failure := range []string{"cancelled", "provider", "cache"} {
		t.Run(failure, func(t *testing.T) {
			root := t.TempDir()
			dir, err := os.OpenRoot(root)
			if err != nil {
				t.Fatal(err)
			}
			defer dir.Close()
			if err := dir.MkdirAll(".genesis/analysis", 0700); err != nil {
				t.Fatal(err)
			}
			if failure == "cache" {
				if err := workspace.Publish(dir, ".genesis/analysis/request.json", []byte("{}"), true); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			r := batchRunner{dir, func(context.Context, Task) (json.RawMessage, error) {
				calls++
				if failure == "cancelled" {
					cancel()
					return nil, context.DeadlineExceeded
				}
				return nil, fmt.Errorf("provider login failed")
			}}
			err = runBatches(ctx, 3, 1, 0, func(ctx context.Context, i int) (bool, error) {
				return r.run(ctx, Task{Ticket: "request"}, false, func([]byte) error { return fmt.Errorf("invalid") })
			})
			if err == nil || calls > 1 || strings.Contains(err.Error(), "blocked") || failure == "cache" && calls != 0 || failure == "cancelled" && err != context.Canceled {
				t.Fatal(calls, err)
			}
		})
	}
}

func TestCheckTableResumesInOrder(t *testing.T) {
	root := t.TempDir()
	doc := CheckDocument{ID: "book", Blocks: []InputBlock{{ID: 1, Text: "| id | name |\n|---|---|\n|1|Anna|\n|2|Bela|"}}}
	target := "aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa"
	var calls []string
	generate := func(ctx context.Context, t Task) (json.RawMessage, error) {
		var in struct {
			Part   *tablePart `json:"table_part"`
			Blocks []InputBlock
		}
		_, raw, _ := strings.Cut(t.Prompt, "Input JSON\n")
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			return nil, err
		}
		if in.Part == nil {
			calls = append(calls, "parent")
			return nil, context.DeadlineExceeded
		}
		name := "Bela"
		if in.Part.FirstRow == 1 {
			name = "Anna"
		}
		calls = append(calls, name)
		if !strings.Contains(in.Blocks[0].Text, name) || !strings.Contains(in.Part.Header, "name") {
			return nil, fmt.Errorf("wrong table slice")
		}
		if len(calls) == 2 {
			name = "Bela"
		} // valid source, wrong slice
		return []byte(fmt.Sprintf(`{"findings":[{"kind":"mention","block":1,"quote":%q,"artifact":%q,"name":%q,"predicate":"","target":"","value":"","note":"literal"}]}`, name, target, name)), nil
	}
	for range 2 {
		var findings []Finding
		b := checkBatch(doc, CheckAnswer{Group: 1, Artifacts: []string{target}}, []artifact{{ID: target}}, doc.Blocks, map[string]bool{target: true}, &findings, true, nil)
		_, err := exchanges(t.Context(), root, "crosscheck", "snapshot", WorkflowOptions{Workers: 2}, generate, []workflowBatch{b})
		if err != nil || !slices.Equal(calls, []string{"parent", "Anna", "Bela", "Anna"}) || len(findings) != 2 || findings[0].Name != "Anna" || findings[1].Name != "Bela" {
			t.Fatal(err, calls, findings)
		}
	}
}

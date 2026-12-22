package analysis_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	schemas "github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/platform"
)

func sample(t *testing.T, body string) string {
	t.Helper()
	// A user's full-mode installation would enqueue indexing on every Init.
	// Keep the service endpoint available for opt-in database tests only.
	if os.Getenv("GENESIS_TEST_INDEXES") == "1" {
		env, err := platform.EnvFile()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("GENESIS_INDEX_ENV", env)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := t.TempDir()
	if _, err := genesis.Init(root, "demo"); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(t.TempDir(), "book.txt")
	if err := os.WriteFile(input, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := genesis.Add(root, input, "book", []string{"Test"}); err != nil {
		t.Fatal(err)
	}
	return root
}

const example = "Łąka. Alicja spotkała Kota."
const sections = `{"document_type":"opowiadanie","sections":[{"first":1,"last":1,"title":"Na łące","kind":"scena","summary":"Spotkanie Alicji z Kotem.","topics":["łąka"],"continues":false}]}`
const knowledge = `{"artifacts":[{"key":"a","label":"Alicja","type":"Person","aliases":[],"description":"Bohaterka"},{"key":"c","label":"Kot","type":"Animal","aliases":["Kota"],"description":"Zwierzę"}],"mentions":[{"artifact":"a","block":1,"quote":"Alicja","name":"Alicja"},{"artifact":"c","block":1,"quote":"Kota","name":"Kota"}],"assertions":[{"subject":"a","predicate":"spotkała","value":"Kota","block":1,"quote":"Alicja spotkała Kota."}],"relations":[{"subject":"a","predicate":"spotkała","target":"c","block":1,"quote":"Alicja spotkała Kota."}]}`

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestAgentWorkflow(t *testing.T) {
	root := sample(t, example)
	o := analysis.Options{ID: "book", Stage: "knowledge"}
	ctx := t.Context()
	if _, err := analysis.Analyze(ctx, root, o, nil); err == nil {
		t.Fatal("knowledge without structure")
	}
	o.Stage = "structure"
	pending, err := analysis.Analyze(ctx, root, o, nil)
	if err != nil || pending.Task == nil || !strings.Contains(pending.Task.Prompt, "Alicja") {
		t.Fatalf("%v %v", pending, err)
	}
	o.Ticket = "stale"
	o.Answer = []byte(sections)
	if _, err := analysis.Analyze(ctx, root, o, nil); err == nil {
		t.Fatal("accepted stale ticket")
	}
	o.Ticket = pending.Task.Ticket
	for _, bad := range []string{`{}`, strings.Replace(sections, `"last":1`, `"last":2`, 1), strings.Replace(sections, "false", "true", 1)} {
		o.Answer = []byte(bad)
		if _, err := analysis.Analyze(ctx, root, o, nil); err == nil {
			t.Fatal("accepted bad section")
		}
	}
	o.Answer = []byte(sections)
	st, err := analysis.Analyze(ctx, root, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != "complete" || st.Batches != 1 || st.Index != "documents/book/index.md" {
		t.Fatalf("%+v", st)
	}
	if err := schemas.Validate("structure", read(t, filepath.Join(root, st.Path))); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(root, st.Index)
	original := read(t, index)
	if !strings.Contains(string(original), "sections/0001.md") || !strings.Contains(string(original), "../../"+st.Path) {
		t.Fatal(string(original))
	}
	file := filepath.Join(filepath.Dir(index), "sections", "0001.md")
	if !strings.Contains(string(read(t, file)), example) {
		t.Fatal("missing source text")
	}
	if err := os.RemoveAll(filepath.Dir(index)); err != nil {
		t.Fatal(err)
	}
	if _, err := analysis.Project(root, "book"); err != nil {
		t.Fatal(err)
	}
	if string(read(t, index)) != string(original) {
		t.Fatal("rebuild drift")
	}
	o = analysis.Options{ID: "book", Stage: "knowledge"}
	pending, err = analysis.Analyze(ctx, root, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	o.Ticket = pending.Task.Ticket
	for _, bad := range []string{strings.Replace(knowledge, `"target":"c"`, `"target":"unknown"`, 1), strings.Replace(knowledge, `"quote":"Alicja"`, `"quote":"Alicja!"`, 1), strings.Replace(knowledge, `"block":1`, `"block":2`, 1)} {
		o.Answer = []byte(bad)
		if _, err := analysis.Analyze(ctx, root, o, nil); err == nil {
			t.Fatal("accepted bad evidence")
		}
	}
	o.Answer = []byte(knowledge)
	k, err := analysis.Analyze(ctx, root, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	data := read(t, filepath.Join(root, k.Path))
	if err := schemas.Validate("delta", data); err != nil {
		t.Fatal(err)
	}
	var delta struct {
		Status                string
		Assertions, Relations []struct{ Evidence string }
		Evidence              []struct {
			Quote string
			Start int `json:"start_byte"`
			End   int `json:"end_byte"`
		}
	}
	if err := json.Unmarshal(data, &delta); err != nil {
		t.Fatal(err)
	}
	// Assertion and relation cite exactly the same bytes.
	if delta.Status != "proposed" || len(delta.Evidence) != 3 || len(delta.Assertions) != 1 || len(delta.Relations) != 1 || delta.Assertions[0].Evidence != delta.Relations[0].Evidence {
		t.Fatal(string(data))
	}
	for _, e := range delta.Evidence {
		if example[e.Start:e.End] != e.Quote {
			t.Fatalf("bad offsets %+v", e)
		}
	}
	cached, err := analysis.Analyze(ctx, root, analysis.Options{ID: "book", Stage: "knowledge"}, nil)
	if err != nil || cached.Path != k.Path {
		t.Fatalf("cache %v %v", cached, err)
	}
	if _, err := os.Stat(filepath.Join(root, "knowledge", "artifacts")); !os.IsNotExist(err) {
		t.Fatal("auto-accepted artifacts")
	}
}

func TestResumeAndContinue(t *testing.T) {
	root := sample(t, strings.Repeat("x", 18000))
	opt := analysis.Options{ID: "book", Settings: analysis.Settings{Provider: "test"}}
	calls := 0
	gen := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		calls++
		switch calls {
		case 1:
			return []byte(strings.Replace(sections, `"last":1`, `"last":8`, 1)), nil
		case 2:
			return nil, fmt.Errorf("offline")
		default:
			if !strings.Contains(task.Prompt, `"previous"`) {
				t.Fatal("missing context")
			}
			return []byte(strings.NewReplacer(`"first":1`, `"first":9`, `"last":1`, `"last":10`, "false", "true").Replace(sections)), nil
		}
	}
	if _, err := analysis.Analyze(t.Context(), root, opt, gen); err == nil || !strings.Contains(err.Error(), "offline") {
		t.Fatalf("expected interruption, got %v", err)
	}
	if _, err := analysis.Project(root, "book"); err == nil {
		t.Fatal("published partial result")
	}
	done, err := analysis.Analyze(t.Context(), root, opt, gen)
	if err != nil || calls != 3 || done.Batches != 2 {
		t.Fatalf("%v %d %v", done, calls, err)
	}
	var st struct{ Sections []struct{ First, Last int } }
	if err := json.Unmarshal(read(t, filepath.Join(root, done.Path)), &st); err != nil || len(st.Sections) != 1 || st.Sections[0].First != 1 || st.Sections[0].Last != 10 {
		t.Fatalf("bad merge %+v %v", st, err)
	}
}

func TestNewRevisionDuringGeneration(t *testing.T) {
	root := sample(t, example)
	other := filepath.Join(t.TempDir(), "update.txt")
	if err := os.WriteFile(other, []byte("Nowe wydanie"), 0600); err != nil {
		t.Fatal(err)
	}
	opt := analysis.Options{ID: "book", Settings: analysis.Settings{Provider: "test"}}
	_, err := analysis.Analyze(t.Context(), root, opt, func(_ context.Context, _ analysis.Task) (json.RawMessage, error) {
		if _, err := genesis.Add(root, other, "book", nil); err != nil {
			t.Fatal(err)
		}
		return []byte(sections), nil
	})
	if err == nil || !strings.Contains(err.Error(), "changed during analysis") {
		t.Fatal(err)
	}
	if _, err := analysis.Project(root, "book"); err == nil {
		t.Fatal("published outdated structure")
	}
}

package analysis_test

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

func TestKnowledgeRoutingAndRebinding(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const fields = " znaków.\n\nImię.\n\nMaks. 40 znaków.\n\nNazwisko.\n\n"
	const exception = "Alicja. Maks. 30 znaków, chyba że regulamin stanowi inaczej."
	root := sample(t, "Alicja. Maks. 50"+fields+exception)
	var metrics analysis.ExtractionProgress
	ctx := analysis.WithProgress(t.Context(), func(p analysis.Progress) {
		if p.Stage == "analyze.knowledge" {
			metrics = p.ExtractionTotals()
		}
	})
	var calls []string
	model := func(name string) analysis.Generate {
		return func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
			_, data, _ := strings.Cut(task.Prompt, "Input JSON\n")
			var v struct {
				Blocks []analysis.InputBlock
				Values map[int][]string
			}
			if err := json.Unmarshal([]byte(data), &v); err != nil {
				return nil, err
			}
			id := v.Blocks[0].ID
			if len(v.Values[id]) != 1 {
				return nil, fmt.Errorf("missing candidate at %d", id)
			}
			calls = append(calls, fmt.Sprintf("%s%d", name, id))
			return []byte(fmt.Sprintf(`{"evidence":[{"block":%d,"quote":"@full"}],"artifacts":[{"key":"a","label":"Alicja","type":"Person","aliases":[],"description":"Osoba"}],"mentions":[{"artifact":"a","name":"Alicja","evidence":0}],"assertions":[{"s":"a","p":"maximum_characters","i":0,"e":0}],"relations":[]}`, id)), nil
		}
	}
	main := analysis.Settings{Provider: "host", Model: "main", Language: "pl"}
	light := main
	light.Model = "light"
	opt := analysis.ProcessOptions{Until: "knowledge",
		Providers: map[string]analysis.StageProvider{
			"analyze.knowledge":        {Settings: main, Generate: model("main")},
			"analyze.knowledge.simple": {Settings: light, Generate: model("light")},
		},
	}
	for rev := 1; rev <= 2; rev++ {
		calls = nil
		want := []string{"light1", "main5"}
		limit := "50"
		if rev == 2 {
			// A wider limit moves the byte offset of the unchanged second batch.
			addText(t, root, "book", "Alicja. Maks. 5000"+fields+exception)
			want = []string{"light1"}
			limit = "5000"
		}
		if _, err := analysis.Process(ctx, root, opt, onePerBlock); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(calls, want) {
			t.Fatal(calls, want)
		}
		if metrics.SimpleCalls != 1 || metrics.SimpleModel != "light" || metrics.RevisionReused != rev-1 {
			t.Fatal("wrong model or reuse counters", metrics)
		}
		paths, err := filepath.Glob(filepath.Join(root, "knowledge", "changes", "*.gfb"))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, path := range paths {
			var d struct {
				Run struct {
					Revision int
					Model    string
					Simple   struct {
						Model   string
						Batches []int
					}
				}
				Assertions []struct{ Value string }
				Evidence   []struct {
					Revision int
					Quote    string
					Start    int `json:"start_byte"`
				}
			}
			if err := wire.Unmarshal(read(t, path), &d); err != nil {
				t.Fatal(err)
			}
			if d.Run.Revision != rev {
				continue
			}
			found = true
			if d.Run.Model != "main" || d.Run.Simple.Model != "light" || !slices.Equal(d.Run.Simple.Batches, []int{1}) {
				t.Fatal(d.Run)
			}
			if len(d.Assertions) != 2 || d.Assertions[0].Value != limit || d.Assertions[1].Value != "30" {
				t.Fatal(d.Assertions)
			}
			if len(d.Evidence) != 2 || d.Evidence[1].Revision != rev || d.Evidence[1].Quote != exception || d.Evidence[1].Start != len("Alicja. Maks. "+limit+fields) {
				t.Fatal(d.Evidence)
			}
		}
		if !found {
			t.Fatal("missing revised proposal", rev)
		}
	}
}

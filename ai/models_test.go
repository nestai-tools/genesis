package ai

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func TestPriorKnowledgeProfile(t *testing.T) {
	root := t.TempDir()
	current := analysis.Settings{Provider: "codex", Model: "next", Effort: "medium", Language: "pl"}
	write := func(s string) (Models, error) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "genesis.models.json"), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
		return LoadModels(root, analysis.Settings{})
	}
	m, err := write(`{"analyze.knowledge":{"codex":{"model":"next","effort":"medium","reuse_from":{"model":"old","effort":"default"}}}}`)
	if err != nil {
		t.Fatal(err)
	}
	want := analysis.Settings{Provider: "codex", Model: "old", Language: "pl"}
	if got, ok := m.PriorKnowledge(current); !ok || got != want || m["analyze.knowledge.simple"]["codex"].ReuseFrom != nil {
		t.Fatal(got, ok)
	}
	for _, other := range []analysis.Settings{
		{Provider: "claude", Model: "next", Effort: "medium"},
		{Provider: "codex", Model: "next", Effort: "low"},
		{Provider: "codex", Model: "another", Effort: "medium"},
	} {
		if _, ok := m.PriorKnowledge(other); ok {
			t.Fatal("inherited opt-in", other)
		}
	}
	for _, bad := range []string{
		`{"schema.discover":{"codex":{"model":"next","effort":"medium","reuse_from":{"model":"old","effort":"medium"}}}}`,
		`{"analyze.knowledge":{"codex":{"model":"next","effort":"medium","reuse_from":{"model":"next","effort":"medium"}}}}`,
		`{"analyze.knowledge":{"codex":{"model":"next","effort":"medium","reuse_from":{"model":"old"}}}}`,
		`{"analyze.knowledge":{"codex":{"model":"next","effort":"medium","reuse_from":{"model":"-bad","effort":"medium"}}}}`,
		`{"analyze.knowledge":{"codex":{"model":"next","effort":"medium","reuse_from":{"model":"old","effort":"low","provider":"claude"}}}}`,
	} {
		if _, err := write(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestModelSelection(t *testing.T) {
	defaults := analysis.Settings{Provider: "codex", Model: "default", Effort: "high", Language: "pl"}
	root := t.TempDir()
	models, err := LoadModels(root, defaults)
	if err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"refine.discover", "refine.review", "instance.impact", "instance.generate", "instance.ask", "instance.context", "instance.extract", "instance.validate", "project.design", "project.build", "project.review", "project.enhance", "analyze.structure", "analyze.knowledge", "analyze.knowledge.fallback", "analyze.media", "knowledge.crosscheck", "knowledge.verify", "knowledge.review", "knowledge.discover", "knowledge.delta", "knowledge.temporal", "knowledge.structural-discovery", "knowledge.temporal-discovery", "knowledge.reconcile", "research", "ask", "status.watch"} {
		for _, provider := range []string{"claude", "codex"} {
			got, err := models.Select(stage, analysis.Settings{Provider: provider}, defaults)
			if err != nil || got.Provider != provider || got.Language != "pl" || got.Model == "" {
				t.Fatal(stage, got, err)
			}
			if _, err = Local(got); err != nil {
				t.Fatal(err)
			}
		}
	}
	codex, err := models.Select("knowledge.crosscheck", analysis.Settings{}, defaults)
	if err != nil || codex.Model != "gpt-6.2-sol" || codex.Effort != "medium" {
		t.Fatal(codex, err)
	}
	got, err := models.Select("knowledge.crosscheck", analysis.Settings{Provider: "claude"}, defaults)
	if err != nil || got.Model != "haiku" || got.Effort != "" {
		t.Fatal(got, err)
	}
	for provider, want := range map[string]string{"codex": "gpt-6.3-astra", "claude": "opus"} {
		fb, err := models.Select("analyze.knowledge.fallback", analysis.Settings{Provider: provider}, defaults)
		if err != nil || fb.Model != want || fb.Effort != "medium" {
			t.Fatal(fb, err)
		}
	}
	for provider, want := range map[string]string{"codex": "gpt-6-luna", "claude": "haiku"} {
		simple, err := models.Select("analyze.knowledge.simple", analysis.Settings{Provider: provider}, defaults)
		if err != nil || simple.Model != want {
			t.Fatal(simple, err)
		}
	}
	defaults.Model = "special"
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "genesis.models.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"analyze.knowledge":{"codex":{"model":"pinned","effort":"medium"}},"knowledge.crosscheck":{"codex":{"model":"custom","effort":"medium"}}}`)
	models, err = LoadModels(root, defaults)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		key           string
		flags         analysis.Settings
		model, effort string
	}{
		{"knowledge.crosscheck", analysis.Settings{}, "custom", "medium"},
		{"analyze.knowledge.simple", analysis.Settings{}, "pinned", "medium"},
		{"analyze.knowledge.simple", analysis.Settings{Model: "explicit", Effort: "low"}, "explicit", "low"},
		{"knowledge.crosscheck", analysis.Settings{Model: "explicit", Effort: "low"}, "explicit", "low"},
		{"analyze.knowledge.fallback", analysis.Settings{Model: "explicit", Effort: "low"}, "explicit", "low"},
		{"knowledge.crosscheck", analysis.Settings{Provider: "claude"}, "haiku", ""},
		{"research", analysis.Settings{}, "special", "high"},
		{"research", analysis.Settings{Effort: "default"}, "special", ""},
	} {
		got, err := models.Select(row.key, row.flags, defaults)
		if err != nil || got.Model != row.model || got.Effort != row.effort {
			t.Fatal(row, got, err)
		}
	}
	for _, bad := range []string{`{}{}`, `null`, `{"typo":{}}`, `{"ask":{"other":{"model":"m","effort":"high"}}}`, `{"ask":{"claude":{"model":"a","effort":"invalid"}}}`, `{"ask":{"codex":{"modle":"m","effort":"high"}}}`} {
		write(bad)
		if _, err := LoadModels(root, defaults); err == nil {
			t.Fatal("accepted invalid settings", bad)
		}
	}
}

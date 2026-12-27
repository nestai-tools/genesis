package analysis_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

func TestParallelStructure(t *testing.T) {
	// Two batches limited by bytes followed by a third. The same unit
	// crosses both boundaries, so its final description must win.
	body := strings.Repeat("ą", 16200)
	root := sample(t, body)
	opt := analysis.Options{ID: "book", Parallel: true}
	prepare, err := analysis.Analyze(t.Context(), root, opt, nil)
	if err != nil || prepare.Task == nil || len(prepare.Task.Parts) != 3 {
		t.Fatalf("plan %+v %v", prepare, err)
	}
	var text strings.Builder
	next := 1
	for i, part := range prepare.Task.Parts {
		if part.Number != i+1 || part.First != next || part.Fragment != 1 || part.Last != part.First+len(part.Blocks)-1 {
			t.Fatalf("bad assignment %d", i)
		}
		for _, b := range part.Blocks {
			if b.ID != next {
				t.Fatalf("block %d, want %d", b.ID, next)
			}
			text.WriteString(b.Text)
			next++
		}
	}
	if text.String() != body || next != 19 {
		t.Fatal("source changed")
	}
	opt.Ticket = prepare.Task.Ticket
	first := strings.Replace(sections, `"last":1`, `"last":8`, 1)
	second := strings.NewReplacer(`"first":1`, `"first":9`, `"last":1`, `"last":16`, "false", "true").Replace(sections)
	third := strings.NewReplacer(`"first":1`, `"first":17`, `"last":1`, `"last":18`, "false", "true", "Na łące", "Cała scena").Replace(sections)
	answer := "[" + first + "," + second + "," + third + "]"
	for label, bad := range map[string]string{
		"incomplete":         "[" + first + "," + second + "]",
		"order":              "[" + second + "," + first + "," + third + "]",
		"overlap":            strings.Replace(answer, `"first":9`, `"first":8`, 1),
		"gap":                strings.Replace(answer, `"first":9`, `"first":10`, 1),
		"overrun":            strings.Replace(answer, `"last":16`, `"last":17`, 1),
		"empty":              strings.Replace(answer, `"Cała scena"`, `"  "`, 1),
		"schema":             strings.Replace(answer, `"continues":true`, `"continues":1`, 1),
		"first continuation": strings.Replace(answer, "false", "true", 1),
		"inconsistent type":  strings.Replace(answer, "opowiadanie", "list", 1),
	} {
		opt.Answer = []byte(bad)
		if _, err := analysis.Analyze(t.Context(), root, opt, nil); err == nil {
			t.Errorf("accepted %s", label)
		}
	}
	opt.Answer = []byte(answer)
	stale := opt
	stale.Language = "en"
	if _, err := analysis.Analyze(t.Context(), root, stale, nil); err == nil || !strings.Contains(err.Error(), "stale ticket") {
		t.Fatalf("changed settings: %v", err)
	}
	opt.ValidateOnly = true
	checked, err := analysis.Analyze(t.Context(), root, opt, nil)
	if err != nil || checked.Status != "valid" || checked.Validation == nil || checked.Index != "" || checked.Path != "" {
		t.Fatalf("check %+v %v", checked, err)
	}
	report := checked.Validation
	if report.Blocks != 18 || report.Sections != 1 || report.SourceBytes != len(body) || report.CoveredBytes != len(body) {
		t.Fatalf("coverage %+v", report)
	}
	for _, path := range []string{"projection-inputs/enhanced-document/book/r1/structure.gfb", "documents/book/index.md"} {
		if _, err := os.Stat(filepath.Join(root, path)); !os.IsNotExist(err) {
			t.Fatalf("premature publication: %s", path)
		}
	}
	opt.ValidateOnly = false
	done, err := analysis.Analyze(t.Context(), root, opt, nil)
	if err != nil || done.Status != "complete" || done.Batches != 3 || done.Validation == nil || *done.Validation != *report {
		t.Fatalf("submit %+v %v", done, err)
	}
	index := filepath.Join(root, done.Index)
	if !strings.Contains(string(read(t, index)), "Cała scena") || !strings.Contains(string(read(t, index)), "bloki 1–18") {
		t.Fatal("lost merged range or metadata")
	}
	var disk analysis.Validation
	if err := wire.Unmarshal(read(t, filepath.Join(filepath.Dir(index), "validation.gfb")), &disk); err != nil || disk != *report {
		t.Fatalf("invalid validation report %+v %v", disk, err)
	}
	check := genesis.Input{Root: root, ID: "book", ValidateOnly: true}
	stored, err := genesis.Invoke(t.Context(), "analyze.structure", check, nil)
	if err != nil || stored.(analysis.Result).Validation == nil || *stored.(analysis.Result).Validation != *report {
		t.Fatalf("stored check %+v %v", stored, err)
	}
	path := filepath.Join(root, done.Path)
	var value map[string]any
	if err := wire.Unmarshal(read(t, path), &value); err != nil {
		t.Fatal(err)
	}
	value["sections"].([]any)[0].(map[string]any)["last"] = 16
	broken, err := wire.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, broken, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := genesis.Invoke(t.Context(), "analyze.structure", check, nil); err == nil || !strings.Contains(err.Error(), "incomplete structure") {
		t.Fatalf("truncated stored structure: %v", err)
	}
}

func TestParallelLimitAndRevision(t *testing.T) {
	root := sample(t, strings.Repeat("a\n\n", 129)+"z")
	input := genesis.Input{Root: root, ID: "book", Parallel: true}
	value, err := genesis.Invoke(t.Context(), "analyze.structure", input, nil)
	if err != nil {
		t.Fatal(err)
	}
	task := value.(analysis.Result).Task
	if task == nil || len(task.Parts) != 2 || task.Parts[0].Last != 128 || task.Parts[1].First != 129 || task.Parts[1].Last != 130 {
		t.Fatal("unexpected block limit")
	}
	other := filepath.Join(t.TempDir(), "update.txt")
	if err := os.WriteFile(other, []byte("revision two"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := genesis.Add(root, other, "book", nil); err != nil {
		t.Fatal(err)
	}
	input.Ticket = task.Ticket
	input.Answer = []byte("[" + sections + "]")
	if _, err := genesis.Invoke(t.Context(), "analyze.structure", input, nil); err == nil || !strings.Contains(err.Error(), "stale ticket") {
		t.Fatalf("revision change: %v", err)
	}
}

package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

func TestAdaptiveEffortReplayAndRescue(t *testing.T) {
	root, o := verificationConfig(t, "Imię.\n\nNazwisko.\n\nData rozpoczęcia projektu 2026-01-31.\n\nTermin wynosi 5 dni, chyba że przepis stanowi inaczej.\n\nAdres.")
	o.Settings.Effort = "high"
	var calls []string
	stopped := errors.New("stop")
	next := false
	provider := func(level string) analysis.StageProvider {
		cfg := o.Settings
		cfg.Effort = level
		return analysis.StageProvider{Settings: cfg, Generate: func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
			if !task.LongExtraction {
				return nil, errors.New("missing long extraction timeout")
			}
			in, err := decodeInput(task)
			if err != nil {
				return nil, err
			}
			id := in.Blocks[0].ID
			if id > 1 && !next {
				return nil, stopped
			}
			calls = append(calls, fmt.Sprintf("%d-%s", id, level))
			if id == 5 && level != "max" {
				return []byte(`{}`), nil
			}
			return []byte(emptyGrouped), nil
		}}
	}
	primary := provider("high").Generate
	if _, err := analysis.Process(t.Context(), root, o, primary); !errors.Is(err, stopped) {
		t.Fatal(err)
	}
	next = true
	for class, effort := range map[string]string{"easy": "low", "normal": "medium", "hard": "high", "rescue": "max"} {
		o.Providers["analyze.knowledge.effort."+class] = provider(effort)
	}
	var counts analysis.ExtractionProgress
	var queued, active bool
	ctx := analysis.WithProgress(t.Context(), func(p analysis.Progress) {
		if p.Stage != "analyze.knowledge" {
			return
		}
		counts = p.ExtractionTotals()
		if counts.EasyStats.Queued > 0 && counts.EasyCalls == 0 {
			queued = true
		}
		for _, task := range p.Tasks {
			for _, w := range task.Active {
				if w.Difficulty == "easy" && w.Effort == "low" && counts.EasyStats.Active == 1 {
					active = true
				}
			}
		}
	})
	r, err := analysis.Process(ctx, root, o, primary)
	if err != nil || !slices.Equal(calls, []string{"1-high", "2-low", "3-medium", "4-high", "5-low", "5-high", "5-max"}) {
		t.Fatal(err, calls)
	}
	if !queued || !active || counts.EasyStats.Queued != 0 || counts.EasyStats.Active != 0 || counts.EasyCalls != 2 || counts.EasyStats.Validated != 1 || counts.EasyStats.Failed != 1 || counts.HardStats.Failed != 1 || counts.RescueStats.Validated != 1 {
		t.Fatal(queued, active, counts.EffortSummary())
	}
	path := filepath.Join(root, "knowledge", "changes", filepath.Base(filepath.Dir(r.Completed[1].Index))+".gfb")
	var saved struct {
		Run struct {
			Efforts []struct {
				Effort  string
				Batches []int
			}
		}
	}
	if err = wire.Decode(read(t, path), &saved); err != nil || len(saved.Run.Efforts) != 3 {
		t.Fatal(err, saved)
	}
	for i, n := range []int{2, 3, 5} {
		if !slices.Equal(saved.Run.Efforts[i].Batches, []int{n}) {
			t.Fatal(saved)
		}
	}
}

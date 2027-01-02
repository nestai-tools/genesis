package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/nestai-tools/genesis/analysis"
	"slices"
	"testing"
)

func TestPreferLowEscalateAndReplay(t *testing.T) {
	for _, easy := range []string{"low", "basic"} {
		t.Run(easy, func(t *testing.T) { checkPreferLowReplay(t, easy) })
	}
}
func checkPreferLowReplay(t *testing.T, easy string) {
	root, o := verificationConfig(t, "Jeżeli dane się zmieniły, należy podać nowy adres.")
	o.Settings.Effort = "high"
	o.PreferLow = true
	var calls []string
	provider := func(level string) analysis.StageProvider {
		cfg := o.Settings
		cfg.Effort = level
		return analysis.StageProvider{Settings: cfg, Generate: func(context.Context, analysis.Task) (json.RawMessage, error) {
			calls = append(calls, level)
			return []byte(emptyGrouped), nil
		}}
	}
	for class, level := range map[string]string{"easy": easy, "normal": "medium", "hard": "high"} {
		o.Providers["analyze.knowledge.effort."+class] = provider(level)
	}
	for i := 0; i < 2; i++ {
		if _, err := analysis.Process(t.Context(), root, o, provider("high").Generate); err != nil || !slices.Equal(calls, []string{easy, "high"}) {
			t.Fatal(i, err, calls)
		}
	}
}

func TestPreserveHardEffortWithCoverage(t *testing.T) {
	for _, body := range []string{
		"Koszty kwalifikowalne nie mogą przekroczyć 15%. Jeżeli dotacja spadnie poniżej 120 000 PLN, projekt nie spełnia kryterium.",
		"Wyjątek stanowi załącznik nr 2.",
		"Kryterium oceny kompletności wniosku.",
	} {
		t.Run(body, func(t *testing.T) {
			root, o := verificationConfig(t, body)
			o.Effort = "medium"
			o.PreferLow = true
			o.KeepHardEffort = true
			stop := errors.New("stop after profile selection")
			var calls []string
			provider := func(level string) analysis.StageProvider {
				cfg := o.Settings
				cfg.Effort = level
				return analysis.StageProvider{Settings: cfg, Generate: func(context.Context, analysis.Task) (json.RawMessage, error) {
					calls = append(calls, level)
					return nil, stop
				}}
			}
			for _, role := range []string{"effort.easy", "effort.normal", "coverage"} {
				o.Providers["analyze.knowledge."+role] = provider("medium")
			}
			o.Providers["analyze.knowledge.effort.hard"] = provider("high")
			if _, err := analysis.Process(t.Context(), root, o, provider("medium").Generate); !errors.Is(err, stop) || !slices.Equal(calls, []string{"high"}) {
				t.Fatal(err, calls)
			}
		})
	}
}

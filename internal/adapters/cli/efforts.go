package cli

import (
	"context"
	"fmt"
	"slices"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/ai"
	"github.com/nestai-tools/genesis/analysis"
)

func configureKnowledgeEfforts(in *genesis.Input, explicit bool) error {
	p := in.Providers
	base := p["analyze.knowledge"]
	if in.Until == "structure" {
		cfg := p["analyze.structure"].Settings
		if !in.AdaptiveEffort || cfg.Provider != "api" || !ai.IsNanoModel(cfg.Model) {
			return nil
		}
		catalog, err := ai.LoadEfforts(context.Background(), in.Root, cfg.Provider)
		if err != nil {
			return err
		}
		in.KeepHardEffort = catalog[cfg.Model].RolesSource == "automatic"
		return nil
	}
	catalog, err := ai.LoadEfforts(context.Background(), in.Root, base.Settings.Provider)
	if err != nil {
		return err
	}
	// A user-pinned level must agree with the model's declared capabilities.
	// Leave unknown profiles alone and never invent a level on their behalf.
	for _, name := range []string{"analyze.knowledge", "analyze.knowledge.simple", "analyze.knowledge.fallback", "knowledge.verify", "knowledge.verify.system-one"} {
		provider, ok := p[name]
		if !ok {
			continue
		}
		settings := provider.Settings
		if set, known := catalog[settings.Model]; known && settings.Effort != "" && !slices.Contains(set.Levels, settings.Effort) {
			return fmt.Errorf("%s: %s/%s does not list effort %q (available %v)", name, settings.Provider, settings.Model, settings.Effort, set.Levels)
		}
	}
	roles := catalog[base.Settings.Model].Roles
	if roles == nil {
		return nil
	}
	provide := func(key, effort string) error {
		cfg := base.Settings
		cfg.Effort = effort
		generate, err := configuredEffortModel(cfg, explicit, catalog)
		if err != nil {
			return err
		}
		p[key] = analysis.StageProvider{Settings: cfg, Generate: generate}
		return nil
	}
	automaticNano := (in.AdaptiveEffort || in.PreferLow) && base.Settings.Provider == "api" && ai.IsNanoModel(base.Settings.Model) && catalog[base.Settings.Model].RolesSource == "automatic"
	in.KeepHardEffort = automaticNano
	if automaticNano {
		levels := catalog[base.Settings.Model].Levels
		if in.PreferLow && in.SmartGrouping && in.Reverify == "" && slices.Contains(levels, "fast") && slices.Contains(levels, "low") && roles.Normal == "medium" && roles.Hard == "high" {
			for _, level := range []string{"fast", "low"} {
				if err := provide("analyze.knowledge.effort."+level, level); err != nil {
					return err
				}
			}
		}
		if base.Settings.Effort == "low" {
			if err := provide("analyze.knowledge", roles.Normal); err != nil {
				return err
			}
			base = p["analyze.knowledge"]
		}
		// Keep the LOW results and the exact partition of an interrupted run.
		// This reuse entry never generates. Adaptive LOW has its own provider.
		if _, configured := p["analyze.knowledge.reuse"]; !configured {
			prior := base.Settings
			prior.Effort = "low"
			p["analyze.knowledge.reuse"] = analysis.StageProvider{Settings: prior}
		}
		if v := p["knowledge.verify"].Settings; v.Model == base.Settings.Model && v.Effort == "low" {
			if err := provide("knowledge.verify", roles.Hard); err != nil {
				return err
			}
		}
	}
	cheap := roles.Helper
	if in.SmartGrouping && in.Reverify == "" {
		if err := provide("analyze.knowledge.assistant", cheap); err != nil {
			return err
		}
	}
	_, one := p["knowledge.verify.system-one"]
	verifier := p["knowledge.verify"].Settings
	if !one && !in.SkipVerification && !in.SkipVerifyLow && cheap != roles.Hard &&
		(base.Settings.Model != verifier.Model || verifier.Effort != cheap) {
		if err := provide("knowledge.verify.low", cheap); err != nil {
			return err
		}
	}
	if !in.AdaptiveEffort && !in.PreferLow {
		return nil
	}
	// Coverage operates on saved drafts and requires a distinct repair level.
	if in.PreferLow && !in.SkipVerification && in.Reverify == "" && roles.Easy != roles.Hard {
		const name = "analyze.knowledge.coverage"
		if one {
			p[name] = p["knowledge.verify.system-one"]
		} else if !in.SkipVerifyLow {
			if err := provide(name, roles.Helper); err != nil {
				return err
			}
		}
	}
	for class, effort := range map[string]string{"easy": roles.Easy, "normal": roles.Normal, "hard": roles.Hard} {
		if err := provide("analyze.knowledge.effort."+class, effort); err != nil {
			return err
		}
	}
	// Preserve a separate configured backup model and explicit fallback opt-out.
	if _, ok := p["analyze.knowledge.fallback"]; !ok && in.FallbackModel == "" {
		if err := provide("analyze.knowledge.effort.rescue", roles.Rescue); err != nil {
			return err
		}
	}
	return nil
}

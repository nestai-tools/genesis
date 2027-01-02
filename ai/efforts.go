package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"time"
)

// Retain the spelling advertised for this exact provider/model. In
// particular, do not translate extrahigh into xhigh on the wire.
var effortOrder = []string{"none", "minimal", "fast", "low", "medium", "high", "xhigh", "extrahigh", "extra_high", "extra-high", "max", "extreme", "ultra"}

func EffortRank(level string) int {
	switch level {
	case "extrahigh", "extra_high", "extra-high":
		level = "xhigh"
	}
	return slices.Index(effortOrder, level)
}

type EffortSet struct {
	Levels      []string     `json:"levels"`
	Source      string       `json:"source"`
	Roles       *EffortRoles `json:"roles,omitempty"`
	RolesSource string       `json:"roles_source,omitempty"`
}
type EffortCatalog map[string]EffortSet

func orderedEfforts(provider string, levels []string) []string {
	var out []string
	for _, level := range effortOrder {
		if slices.Contains(levels, level) && (validModelEffort(provider, level) || provider == "codex" && (level == "max" || level == "ultra")) {
			out = append(out, level)
		}
	}
	return out
}

func advertisedEfforts(item map[string]json.RawMessage, configured []string) ([]string, bool) {
	var caps map[string]json.RawMessage
	_ = json.Unmarshal(item["capabilities"], &caps)
	for _, meta := range []map[string]json.RawMessage{item, caps} {
		for _, key := range []string{"supported_reasoning_efforts", "reasoning_efforts", "reasoning_effort_levels"} {
			if raw, ok := meta[key]; ok {
				var entries []json.RawMessage
				if json.Unmarshal(raw, &entries) != nil {
					return nil, true
				}
				var levels []string
				for _, v := range entries {
					var token string
					if json.Unmarshal(v, &token) != nil {
						var object struct {
							Effort string `json:"effort"`
						}
						if json.Unmarshal(v, &object) != nil {
							continue
						}
						token = object.Effort
					}
					levels = append(levels, token)
				}
				// Only use custom API tokens when the workspace explicitly
				// defines the ordering and the server advertises them.
				if slices.ContainsFunc(configured, func(v string) bool { return EffortRank(v) < 0 }) {
					var matched []string
					for _, v := range configured {
						if slices.Contains(levels, v) {
							matched = append(matched, v)
						}
					}
					return matched, true
				}
				return orderedEfforts("api", levels), true
			}
		}
	}
	return nil, false
}

// A workspace may declare capabilities for adapters with no machine-readable
// catalogue. A model's own listing takes precedence, including an empty list.
func LoadEfforts(ctx context.Context, root, provider string) (EffortCatalog, error) {
	out := EffortCatalog{}
	overrides := map[string]EffortRoles{}
	resolve := func() (EffortCatalog, error) {
		for id, set := range out {
			if err := set.resolveRoles(overrides[id]); err != nil {
				return nil, fmt.Errorf("genesis.efforts.json: %s/%s: %w", provider, id, err)
			}
			// Retain LOW for manual use, but give automatic knowledge work
			// at least MEDIUM. Never replace explicit workspace role choices.
			if provider == "api" && IsNanoModel(id) && set.RolesSource == "automatic" && set.Roles != nil && slices.Contains(set.Levels, "medium") && set.Roles.Easy == "low" {
				set.Roles.Helper = "medium"
				set.Roles.Easy = "medium"
			}
			out[id] = set
		}
		return out, nil
	}
	if root != "" {
		dir, err := os.OpenRoot(root)
		if err != nil {
			return nil, err
		}
		defer dir.Close()
		data, err := dir.ReadFile("genesis.efforts.json")
		if err == nil {
			var profiles map[string]map[string]json.RawMessage
			if json.Unmarshal(data, &profiles) != nil || profiles == nil {
				return nil, errors.New("invalid genesis.efforts.json")
			}
			for model, raw := range profiles[provider] {
				if !validModelName(model) || model == "default" {
					return nil, fmt.Errorf("invalid model for %s", provider)
				}
				profile, err := parseEffortProfile(provider, raw)
				if err != nil {
					return nil, fmt.Errorf("genesis.efforts.json: %s/%s: %w", provider, model, err)
				}
				overrides[model] = profile.Roles
				out[model] = EffortSet{Levels: profile.Levels, Source: "genesis.efforts.json"}
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	if provider != "api" {
		return resolve()
	}
	c, err := connection()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var result struct {
		Data []map[string]json.RawMessage `json:"data"`
	}
	if err = c.request(ctx, "/models", nil, &result); err != nil {
		// Some compatible servers expose only chat/completions. Without
		// explicit capabilities leave the configured effort unchanged.
		if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err()
		}
		return resolve()
	}
	for _, item := range result.Data {
		var id string
		if json.Unmarshal(item["id"], &id) != nil || !validModelName(id) || id == c.key {
			continue
		}
		if IsNanoModel(id) {
			// Application budgets are independent of the two native server levels.
			var levels []string
			for _, level := range effortOrder {
				if _, ok := nanoConfig.Profiles[level]; ok {
					levels = append(levels, level)
				}
			}
			out[id] = EffortSet{Levels: levels, Source: "grantoza-profile"}
			old := overrides[id]
			for _, role := range []*string{&old.Helper, &old.Easy, &old.Normal, &old.Hard, &old.Rescue} {
				if *role == "max" {
					*role = "extreme"
				}
			}
			overrides[id] = old
		} else if levels, ok := advertisedEfforts(item, out[id].Levels); ok {
			out[id] = EffortSet{Levels: levels, Source: "api:/models"}
		}
	}
	return resolve()
}

package ai

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/nestai-tools/genesis/analysis"
)

//go:embed models.json
var builtInModels []byte

type StageModel struct {
	Model     string         `json:"model"`
	Effort    string         `json:"effort"`
	ReuseFrom *PreviousModel `json:"reuse_from,omitempty"`
}

// PreviousModel selects a read-only checkpoint profile, never a provider call.
type PreviousModel struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

type Models map[string]map[string]StageModel

// LoadModels resolves the CLI's stage defaults without logging in, making
// requests, changing providers or writing any workspace files.
func LoadModels(root string, defaults analysis.Settings) (Models, error) {
	var models Models
	if err := json.Unmarshal(builtInModels, &models); err != nil {
		return nil, err
	}
	// All API stages use the selected server model unless explicitly overridden.
	model := apiModel()
	if model == "" {
		model = "default"
	}
	for _, choices := range models {
		choices["api"] = StageModel{Model: model, Effort: "default"}
	}
	// An explicitly pinned workspace model takes precedence over built-ins.
	// Older init files contain "default" and a generic high effort.
	if defaults.Model != "" && defaults.Model != "default" {
		for _, choices := range models {
			if _, ok := choices[defaults.Provider]; ok {
				choices[defaults.Provider] = StageModel{Model: defaults.Model, Effort: defaults.Effort}
			}
		}
	}
	if root == "" {
		return models, nil
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	data, err := dir.ReadFile("genesis.models.json")
	if errors.Is(err, fs.ErrNotExist) {
		return models, nil
	}
	if err != nil {
		return nil, err
	}
	var custom Models
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&custom); err != nil {
		return nil, fmt.Errorf("genesis.models.json: %w", err)
	}
	if custom == nil || dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("expected a single object in genesis.models.json")
	}
	// Older workspace overrides can contain a retired stage. Ignore it on load.
	delete(custom, "knowledge.crosscheck")
	for stage, choices := range custom {
		// Optional decision model. Never infer this role from a general model.
		if stage == "knowledge.verify.system-one" {
			models[stage] = map[string]StageModel{}
			for provider := range choices {
				if _, ok := models["knowledge.verify"][provider]; !ok {
					return nil, fmt.Errorf("invalid System One provider %q", provider)
				}
				models[stage][provider] = StageModel{}
			}
		}
		if _, ok := models[stage]; !ok || len(choices) == 0 {
			return nil, fmt.Errorf("genesis.models.json: invalid or empty stage %q", stage)
		}
		for name, c := range choices {
			if _, ok := models[stage][name]; !ok || !validModelName(c.Model) {
				return nil, fmt.Errorf("genesis.models.json: invalid provider or model for %s/%s", stage, name)
			}
			if !validModelEffort(name, c.Effort) {
				return nil, fmt.Errorf("genesis.models.json: invalid effort for %s/%s", stage, name)
			}
			if old := c.ReuseFrom; old != nil && (stage != "analyze.knowledge" || !validModelName(old.Model) ||
				!validModelEffort(name, old.Effort) || old.Model == c.Model && old.Effort == c.Effort) {
				return nil, fmt.Errorf("genesis.models.json: invalid reuse_from for %s/%s", stage, name)
			}
			models[stage][name] = c
		}
	}
	// Respect workspaces that pinned extraction before the simple stage
	// existed. A separate entry explicitly enables a second model.
	for name, primary := range custom["analyze.knowledge"] {
		if _, ok := custom["analyze.knowledge.simple"][name]; !ok {
			primary.ReuseFrom = nil
			models["analyze.knowledge.simple"][name] = primary
		}
	}
	return models, nil
}

func validModelName(name string) bool {
	return strings.TrimSpace(name) != "" && !strings.HasPrefix(name, "-") && !strings.ContainsAny(name, " \t\r\n")
}

func validModelEffort(provider, effort string) bool {
	if provider == "claude" && effort == "max" {
		return true
	}
	if provider == "api" && EffortRank(effort) >= 0 {
		return true
	}
	switch effort {
	case "default", "low", "medium", "high", "xhigh":
		return true
	}
	return false
}

// PriorKnowledge returns a profile only for its configured destination.
// Explicit model/effort overrides must not inherit a different model's opt-in.
func (m Models) PriorKnowledge(selected analysis.Settings) (analysis.Settings, bool) {
	cfg := m["analyze.knowledge"][selected.Provider]
	if cfg.ReuseFrom == nil || cfg.Model != selected.Model || modelEffort(selected.Provider, cfg.Model, cfg.Effort) != selected.Effort {
		return analysis.Settings{}, false
	}
	selected.Model = cfg.ReuseFrom.Model
	selected.Effort = modelEffort(selected.Provider, selected.Model, cfg.ReuseFrom.Effort)
	return selected, true
}

func normalizeEffort(s string) string {
	if s == "default" {
		return ""
	}
	return s
}

// Select returns settings for the requested provider only. A CLI override
// replaces the corresponding field, never the entire profile.
func (m Models) Select(stage string, flags, defaults analysis.Settings) (analysis.Settings, error) {
	if flags.Provider == "" {
		flags.Provider = defaults.Provider
	}
	if flags.Language == "" {
		flags.Language = defaults.Language
	}
	choice, ok := m[stage][flags.Provider]
	if !ok {
		return flags, fmt.Errorf("no model for stage %q and provider %q", stage, flags.Provider)
	}
	if flags.Model == "" {
		flags.Model = choice.Model
	}
	if flags.Effort == "" {
		flags.Effort = choice.Effort
	}
	flags.Effort = modelEffort(flags.Provider, flags.Model, flags.Effort)
	return flags, nil
}

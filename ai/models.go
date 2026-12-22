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
	// An explicitly pinned workspace model takes precedence over built-ins.
	// Older init files contain "default" and a generic high effort.
	if defaults.Model != "" && defaults.Model != "default" {
		for _, choices := range models {
			if _, ok := choices[defaults.Provider]; ok {
				choices[defaults.Provider] = StageModel{defaults.Model, defaults.Effort}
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
	for stage, choices := range custom {
		if _, ok := models[stage]; !ok || len(choices) == 0 {
			return nil, fmt.Errorf("genesis.models.json: invalid or empty stage %q", stage)
		}
		for name, c := range choices {
			if _, ok := models[stage][name]; !ok || strings.TrimSpace(c.Model) == "" || strings.HasPrefix(c.Model, "-") || strings.ContainsAny(c.Model, " \t\r\n") {
				return nil, fmt.Errorf("genesis.models.json: invalid provider or model for %s/%s", stage, name)
			}
			switch c.Effort {
			case "default", "low", "medium", "high", "xhigh":
			default:
				return nil, fmt.Errorf("genesis.models.json: invalid effort for %s/%s", stage, name)
			}
			models[stage][name] = c
		}
	}
	// Respect workspaces that pinned extraction before the simple stage
	// existed. A separate entry explicitly enables a second model.
	for name, primary := range custom["analyze.knowledge"] {
		if _, ok := custom["analyze.knowledge.simple"][name]; !ok {
			models["analyze.knowledge.simple"][name] = primary
		}
	}
	return models, nil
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
	if flags.Effort == "default" {
		flags.Effort = ""
	}
	return flags, nil
}

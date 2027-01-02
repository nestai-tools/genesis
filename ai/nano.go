package ai

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/nestai-tools/genesis/internal/generation"
)

const nanoWindow = 131072

//go:embed nano_profiles.json
var nanoJSON []byte

type nanoBudget struct {
	Effort   string `json:"reasoning_effort"`
	Thinking int    `json:"thinking_token_budget"`
	Answer   int    `json:"answer_token_budget"`
}

var nanoConfig struct {
	Default  string                `json:"default_profile"`
	Profiles map[string]nanoBudget `json:"profiles"`
}

func init() {
	if err := json.Unmarshal(nanoJSON, &nanoConfig); err != nil {
		panic(err)
	}
}

var nanoID = regexp.MustCompile(`^(nemochonk-nano|mistral-5-nano)(?:$|[-:])`)

// IsNanoModel reports whether the API adapter manages reasoning budgets for this model.
func IsNanoModel(model string) bool { return nanoID.MatchString(strings.ToLower(path.Base(model))) }

func modelEffort(provider, model, effort string) string {
	effort = normalizeEffort(effort)
	if provider == "api" && IsNanoModel(model) {
		switch effort {
		case "":
			return nanoConfig.Default
		case "max":
			return "extreme"
		}
	}
	return effort
}

// Use the server's own chat template and tokenizer, including multimodal inputs.
// Reserve the whole profile before starting generation. Never clip the answer.
func (c apiConnection) applyNano(ctx context.Context, body map[string]any, profile nanoBudget) error {
	countBody := map[string]any{
		"add_generation_prompt": true, "add_special_tokens": false, "reasoning_effort": profile.Effort,
	}
	for _, k := range []string{"model", "messages", "tools", "documents", "chat_template_kwargs"} {
		if v, ok := body[k]; ok {
			countBody[k] = v
		}
	}
	var info struct {
		Count  int  `json:"count"`
		Window *int `json:"max_model_len"`
	}
	if err := c.request(ctx, "/tokenize", countBody, &info); err != nil {
		return fmt.Errorf("api: cannot count prompt before generation: %w", err)
	}
	window := nanoWindow
	if info.Window != nil {
		window = min(window, *info.Window)
	}
	if info.Count <= 0 || window <= 0 {
		return errors.New("api: invalid /tokenize counts, generation skipped")
	}
	total := profile.Thinking + profile.Answer
	if info.Count > window-total {
		return fmt.Errorf("api: %d prompt tokens + %d generation tokens exceeds context window %d: %w", info.Count, total, window, generation.Context)
	}
	body["reasoning_effort"] = profile.Effort
	body["thinking_token_budget"] = profile.Thinking
	body["max_tokens"] = total
	body["temperature"] = 1.0
	body["top_p"] = 1.0
	body["include_reasoning"] = true
	body["stream"] = true
	body["stream_options"] = map[string]bool{"include_usage": true}
	return nil
}

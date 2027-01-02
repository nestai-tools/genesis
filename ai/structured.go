package ai

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/nestai-tools/genesis/analysis"
)

// A 200 response alone is inconclusive: some compatible APIs ignore response_format.
// The marker occurs only in the schema. Scope the result to this generator, so
// switching endpoint, credentials or model cannot inherit another server's answer.
type schemaSupport struct {
	mu                 sync.Mutex
	checked, supported bool
}

var errSchemaRejected = errors.New("api: structured response format rejected")

func responseFormat(schema json.RawMessage) map[string]any {
	return map[string]any{"type": "json_schema", "json_schema": map[string]any{
		"name": "genesis_response", "strict": true, "schema": schema,
	}}
}

func (s *schemaSupport) available(ctx context.Context, c apiConnection, model string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.checked {
		return s.supported, nil
	}
	const probe = `{"type":"object","properties":{"verified_by_grammar":{"type":"string","enum":["structured-9c2"]}},"required":["verified_by_grammar"],"additionalProperties":false}`
	body := map[string]any{
		"model": model, "response_format": responseFormat(json.RawMessage(probe)),
		"messages": []map[string]any{{"role": "system", "content": "Return only a JSON object."}, {"role": "user", "content": "Return a JSON object with the key ok and value true."}},
	}
	if IsNanoModel(model) {
		if err := c.applyNano(ctx, body, nanoBudget{Effort: "low", Thinking: 128, Answer: 154}); err != nil {
			return false, err
		}
	} else {
		// Other compatible endpoints need not expose /tokenize or support
		// provider-specific reasoning parameters.
		body["max_tokens"] = 128
		body["stream"] = false
	}
	var result chatResult
	err := c.request(ctx, "/chat/completions", body, &result)
	if err != nil && !errors.Is(err, errSchemaRejected) {
		return false, err
	}
	if err == nil && result.Error == nil && len(result.Choices) == 1 && result.Choices[0].Finish == "stop" {
		var got map[string]string
		s.supported = json.Unmarshal([]byte(result.Choices[0].Message.Content), &got) == nil && len(got) == 1 && got["verified_by_grammar"] == "structured-9c2"
	}
	s.checked = true
	return s.supported, nil
}

// AnswerTokenBudget is the guaranteed reserve available after maximum reasoning.
// A zero value leaves providers with unknown budgets on their existing plan.
func AnswerTokenBudget(settings analysis.Settings) int {
	if settings.Provider != "api" || !IsNanoModel(settings.Model) {
		return 0
	}
	return nanoConfig.Profiles[modelEffort(settings.Provider, settings.Model, settings.Effort)].Answer
}

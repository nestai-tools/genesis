// Package ai runs analysis through provider CLIs or a Chat Completions endpoint.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/analysis"
)

type ProviderStatus struct {
	Provider  string `json:"provider"`
	Installed bool   `json:"installed"`
	LoggedIn  bool   `json:"logged_in"`
	Auth      string `json:"auth,omitempty"`
}

// Status never returns raw provider output, account details or tokens.
func Status(ctx context.Context, provider string) (ProviderStatus, error) {
	result := ProviderStatus{Provider: provider}
	args := []string{"login", "status"}
	switch provider {
	case "api":
		result.Installed = true
		_, err := connection()
		result.LoggedIn = err == nil
		if err == nil {
			result.Auth = "configured"
		}
		return result, nil
	case "codex":
	case "claude":
		args = []string{"auth", "status", "--json"}
	default:
		return result, fmt.Errorf("unknown provider %q", provider)
	}
	if _, err := exec.LookPath(provider); err != nil {
		return result, nil
	}
	result.Installed = true
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd, err := providerCommand(ctx, provider, args...)
	if err != nil {
		return result, err
	}
	cmd.Dir = os.TempDir()
	if provider == "codex" {
		data, err := cmd.CombinedOutput()
		result.LoggedIn = err == nil
		if result.LoggedIn {
			switch {
			case strings.Contains(string(data), "ChatGPT"):
				result.Auth = "ChatGPT"
			case strings.Contains(string(data), "API key"):
				result.Auth = "API key"
			}
		}
		return result, ctx.Err()
	}
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	var status struct {
		LoggedIn bool   `json:"loggedIn"`
		Auth     string `json:"authMethod"`
	}
	if json.Unmarshal(data, &status) != nil {
		return result, errors.New("could not read claude auth status")
	}
	result.LoggedIn = err == nil && status.LoggedIn
	result.Auth = status.Auth
	return result, nil
}

// Local returns a callback for analysis.Analyze. Keep document text on stdin
// and run in an empty directory outside the selected workspace.
func Local(config analysis.Settings) (analysis.Generate, error) {
	return EffortCatalog(nil).Local(config)
}

// Local permits additional labels only from this model's resolved profile.
func (catalog EffortCatalog) Local(config analysis.Settings) (analysis.Generate, error) {
	declared := false
	if set, ok := catalog[config.Model]; ok && set.Roles != nil {
		declared = slices.Contains(set.Levels, config.Effort) && effortToken.MatchString(config.Effort)
	}
	var generate analysis.Generate
	var err error
	if config.Provider == "api" {
		generate, err = apiGenerator(config, declared)
	} else {
		generate, err = cliGenerator(config, declared)
	}
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		offer := len(task.Pages) > 0
		if offer {
			// Keep strict response formats object-rooted for all adapters.
			task.Schema = json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{"result":{"anyOf":[%s,{"type":"object","properties":{"request_pages":{"type":"array","items":{"type":"integer"}}},"required":["request_pages"],"additionalProperties":false}]}},"required":["result"],"additionalProperties":false}`, task.Schema))
			task.Prompt = "Return the final answer in result. If layout is necessary to resolve ambiguous columns, headings or scope, instead return result containing request_pages with up to six distinct 1-based option numbers. You will then receive the images. Request only necessary pages.\n" + task.Prompt
		}
		answer, err := generate(ctx, task)
		if err != nil {
			return nil, err
		}
		if offer {
			var wrapped struct {
				Result json.RawMessage `json:"result"`
			}
			if err := json.Unmarshal(answer, &wrapped); err != nil || len(wrapped.Result) == 0 {
				return nil, fmt.Errorf("%w: invalid visual response envelope", analysis.ErrInvalidModelResponse)
			}
			return wrapped.Result, nil
		}
		return answer, nil
	}, nil
}

func generationTimeout(task analysis.Task, normal time.Duration) time.Duration {
	if task.LongExtraction {
		return 25 * time.Minute
	}
	return normal
}

func cliGenerator(config analysis.Settings, declared bool) (analysis.Generate, error) {
	if config.Provider != "codex" && config.Provider != "claude" {
		return nil, fmt.Errorf("expected provider codex, claude or api, got %q", config.Provider)
	}
	if config.Effort != "" && (config.Effort == "default" || !validModelEffort(config.Provider, config.Effort) && !(declared && config.Provider == "codex" && (config.Effort == "max" || config.Effort == "ultra"))) {
		return nil, fmt.Errorf("invalid effort %q", config.Effort)
	}
	return func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		dir, err := os.MkdirTemp("", "genesis-ai-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		ctx, cancel := context.WithTimeout(ctx, generationTimeout(task, 10*time.Minute))
		defer cancel()
		stdin := []byte(task.Prompt)
		var args []string
		if config.Provider == "codex" {
			if err := os.WriteFile(filepath.Join(dir, "schema.json"), task.Schema, 0600); err != nil {
				return nil, err
			}
			args = []string{"exec", "--ephemeral", "--skip-git-repo-check", "--ignore-user-config", "--sandbox", "read-only", "--disable", "apps", "--disable", "shell_tool", "-c", `web_search="disabled"`, "--output-schema", "schema.json", "--output-last-message", "answer.json"}
			if config.Effort != "" {
				args = append(args, "-c", fmt.Sprintf("model_reasoning_effort=%q", config.Effort))
			}
		} else {
			args = []string{"-p", "--safe-mode", "--tools", "", "--no-session-persistence", "--json-schema", string(task.Schema)}
			if len(task.Images) == 0 {
				args = append(args, "--output-format", "json")
			}
			if config.Effort != "" {
				args = append(args, "--effort", config.Effort)
			}
		}
		if config.Model != "" && config.Model != "default" {
			args = append(args, "--model", config.Model)
		}
		if config.Provider == "codex" {
			for i, img := range task.Images {
				name := fmt.Sprintf("page-%02d.png", i+1)
				if err := os.WriteFile(filepath.Join(dir, name), img.PNG, 0600); err != nil {
					return nil, err
				}
				args = append(args, "--image="+name)
			}
			args = append(args, "--", "-")
		} else if len(task.Images) > 0 {
			var content []any
			for _, img := range task.Images {
				content = append(content, map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": "image/png", "data": img.PNG}})
			}
			content = append(content, map[string]string{"type": "text", "text": task.Prompt})
			stdin, err = json.Marshal(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": content}})
			if err != nil {
				return nil, err
			}
			stdin = append(stdin, '\n')
			args = append(args, "--input-format", "stream-json", "--output-format", "stream-json", "--verbose")
		}
		cmd, err := providerCommand(ctx, config.Provider, args...)
		if err != nil {
			return nil, err
		}
		cmd.Dir = dir
		cmd.Stdin = bytes.NewReader(stdin)
		output, err := cmd.Output()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Claude can report a cached login even after the service rejected
		// its token. Do not copy raw output (potential document data) to logs.
		var envelope struct {
			Error      bool            `json:"is_error"`
			Status     int             `json:"api_error_status"`
			Structured json.RawMessage `json:"structured_output"`
		}
		if config.Provider == "claude" {
			if len(task.Images) > 0 {
				// Streamed Claude replies include progress events before the final result.
				for line := range bytes.Lines(output) {
					var event struct {
						Type string `json:"type"`
					}
					if json.Unmarshal(line, &event) == nil && event.Type == "result" {
						output = line
						break
					}
				}
			}
			if json.Unmarshal(output, &envelope) == nil && envelope.Status != 0 {
				if envelope.Status == 401 {
					return nil, errors.New("claude: authentication rejected (401), run claude auth login and retry")
				}
				return nil, fmt.Errorf("claude: API error %d", envelope.Status)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w (check genesis ai status, model and provider limits)", config.Provider, err)
		}
		if config.Provider == "codex" {
			envelope.Structured, err = os.ReadFile(filepath.Join(dir, "answer.json"))
			if err != nil {
				return nil, err
			}
		}
		if envelope.Error || len(envelope.Structured) == 0 {
			return nil, errors.New("claude returned no structured_output")
		}
		return envelope.Structured, nil
	}, nil
}

// Test sends only a synthetic request, never workspace content.
func Test(ctx context.Context, config analysis.Settings) error {
	generate, err := Local(config)
	if err != nil {
		return err
	}
	task := analysis.Task{Prompt: `Return the JSON object {"ok":true} using the supplied schema. Do not use any tools.`, Schema: json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}`)}
	data, err := generate(ctx, task)
	if err != nil {
		return err
	}
	var answer map[string]any
	if err := json.Unmarshal(data, &answer); err != nil || len(answer) != 1 || answer["ok"] != true {
		return errors.New("invalid structured test response")
	}
	return nil
}

// npm on Windows creates .cmd shims. Use the actual JS entry point so
// schemas and user-provided arguments never have to pass through cmd.exe.
func providerCommand(ctx context.Context, provider string, args ...string) (*exec.Cmd, error) {
	if runtime.GOOS == "windows" {
		path, err := exec.LookPath(provider)
		if err != nil {
			return nil, err
		}
		if ext := strings.ToLower(filepath.Ext(path)); ext == ".cmd" || ext == ".bat" {
			name := "@openai/codex/bin/codex.js"
			if provider == "claude" {
				name = "@anthropic-ai/claude-code/cli.js"
			}
			js := filepath.Join(filepath.Dir(path), "node_modules", filepath.FromSlash(name))
			if _, err = os.Stat(js); err != nil {
				return nil, fmt.Errorf("install native %s or its npm CLI", provider)
			}
			return exec.CommandContext(ctx, "node", append([]string{js}, args...)...), nil
		}
	}
	return exec.CommandContext(ctx, provider, args...), nil
}

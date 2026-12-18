// Package ai delegates authentication and inference to installed provider CLIs.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	if config.Provider != "codex" && config.Provider != "claude" {
		return nil, fmt.Errorf("expected provider codex or claude, got %q", config.Provider)
	}
	switch config.Effort {
	case "", "low", "medium", "high", "xhigh":
	default:
		return nil, fmt.Errorf("invalid effort %q", config.Effort)
	}
	return func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		dir, err := os.MkdirTemp("", "genesis-ai-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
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
			args = []string{"-p", "--safe-mode", "--tools", "", "--no-session-persistence", "--output-format", "json", "--json-schema", string(task.Schema)}
			if config.Effort != "" {
				args = append(args, "--effort", config.Effort)
			}
		}
		if config.Model != "" && config.Model != "default" {
			args = append(args, "--model", config.Model)
		}
		if config.Provider == "codex" {
			args = append(args, "-")
		}
		cmd, err := providerCommand(ctx, config.Provider, args...)
		if err != nil {
			return nil, err
		}
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(task.Prompt)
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
			return os.ReadFile(filepath.Join(dir, "answer.json"))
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

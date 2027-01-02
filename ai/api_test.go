package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nestai-tools/genesis/analysis"
)

func apiFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"GENESIS_API_BASE_URL", "GENESIS_API_KEY", "GENESIS_API_MODEL", "GENESIS_GRANTOZA_ROOT", "GENESIS_GRANTOZA_ENDPOINT"} {
		t.Setenv(name, "")
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("HOME", dir)
	return dir
}

func TestGrantozaBinding(t *testing.T) {
	dir := apiFixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer current#key" {
				t.Error("wrong credentials for catalogue")
			}
			fmt.Fprint(w, `{"data":[{"id":"test/nano"}]}`)
		case "/v1/chat/completions":
			if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer rotated" {
				t.Error("wrong credentials for completion")
			}
			var req map[string]any
			if json.NewDecoder(r.Body).Decode(&req) != nil {
				t.Error("bad request")
				return
			}
			if req["max_tokens"] == float64(128) && req["response_format"] != nil {
				acceptProbe(w)
				return
			}
			if req["model"] != "test/nano" || req["stream"] != false || req["reasoning_effort"] != "max" || req["tools"] != nil {
				t.Error("invalid completion request")
			}
			fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{\"ok\":true}","reasoning_content":"private"}}]}`)
		default:
			t.Error("unexpected route")
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	root := filepath.Join(dir, "grantoza")
	panel := filepath.Join(root, ".panel")
	if err := os.MkdirAll(panel, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(panel, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	base := server.URL + "/v1"
	name := "GRANTOZA_API_KEY_" + strings.ToUpper(endpointID(base))
	write("model-api.json", `{"baseUrl":"`+base+`"}`)
	write(".env", "GRANTOZA_OPENAI_API_KEY=wrong\n"+name+"=previous\nexport "+name+"='current#key'\n")
	model, err := ConnectGrantoza(t.Context(), root, "")
	if err != nil || model != "test/nano" {
		t.Fatal(model, err)
	}
	path, _ := apiPath()
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), "key") || strings.Contains(string(data), base) {
		t.Fatal("binding must not persist addresses or tokens")
	}
	write(".env", name+"=rotated  # generation\n")
	models, err := LoadModels("", analysis.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	for stage := range models {
		got, err := models.Select(stage, analysis.Settings{Provider: "api"}, analysis.Settings{})
		if err != nil || got.Model != model || got.Effort != "" {
			t.Fatal(stage, got, err)
		}
	}
	if err := Test(t.Context(), analysis.Settings{Provider: "api", Effort: "max"}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GENESIS_GRANTOZA_ROOT", root)
	t.Setenv("GENESIS_GRANTOZA_ENDPOINT", endpointID(base))
	t.Setenv("GENESIS_API_BASE_URL", "https://wrong.example/v1")
	t.Setenv("GENESIS_API_KEY", "wrong")
	if err := Test(t.Context(), analysis.Settings{Provider: "api", Model: model, Effort: "max"}); err != nil {
		t.Fatal(err)
	}
	write("model-api.json", `{"baseUrl":"https://changed.example/v1"}`)
	if _, err := connection(); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatal(err)
	}
	t.Setenv("GENESIS_GRANTOZA_ROOT", "")
	t.Setenv("GENESIS_GRANTOZA_ENDPOINT", "")
	t.Setenv("GENESIS_API_BASE_URL", "")
	t.Setenv("GENESIS_API_KEY", "")
	if _, err := connection(); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatal(err)
	}
}

func TestAPITransport(t *testing.T) {
	apiFixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct{ Content json.RawMessage }
			Format   json.RawMessage `json:"response_format"`
			Model    string
			Effort   string `json:"reasoning_effort"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) != 2 || req.Effort != "" {
			t.Error("invalid chat payload")
			w.WriteHeader(400)
			return
		}
		if strings.Contains(string(req.Messages[1].Content), "key ok and value true") {
			acceptProbe(w)
			return
		}
		switch req.Model {
		case "image":
			if !strings.Contains(string(req.Messages[1].Content), "data:image/png;base64,AQI=") {
				t.Error("missing image")
			}
			fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{\"ok\":true}"}}]}`)
		case "pages":
			if strings.Contains(string(req.Messages[0].Content), "request_pages") || !strings.Contains(string(req.Format), "request_pages") {
				t.Error("missing page contract")
			}
			fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{\"result\":{\"request_pages\":[1]}}"}}]}`)
		case "redirect":
			http.Redirect(w, r, "/private", 302)
		case "length":
			fmt.Fprint(w, `{"choices":[{"finish_reason":"length","message":{"content":"{}"}}]}`)
		case "tool":
			fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{}","tool_calls":[{}]}}]}`)
		case "bad":
			fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"private invalid JSON"}}]}`)
		default:
			http.Error(w, "private error body", 401)
		}
	}))
	defer server.Close()
	t.Setenv("GENESIS_API_BASE_URL", server.URL)
	t.Setenv("GENESIS_API_KEY", "private")
	run := func(ctx context.Context, model string, task analysis.Task) (string, error) {
		g, err := Local(analysis.Settings{Provider: "api", Model: model})
		if err != nil {
			t.Fatal(err)
		}
		answer, err := g(ctx, task)
		return string(answer), err
	}
	task := analysis.Task{Schema: json.RawMessage(`{"type":"object"}`), Prompt: "private material"}
	for model, expect := range map[string]string{"redirect": "302", "unauthorized": "401", "tool": "tool", "length": "length", "bad": "JSON"} {
		data, err := run(t.Context(), model, task)
		if data != "" || err == nil || !strings.Contains(err.Error(), expect) || strings.Contains(err.Error(), "private") {
			t.Error(model, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := run(ctx, "bad", task); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	task.Pages = []analysis.PageRef{{Page: 1}}
	if got, err := run(t.Context(), "pages", task); err != nil || got != `{"request_pages":[1]}` {
		t.Error(got, err)
	}
	task.Pages = nil
	task.Images = []analysis.PageImage{{PNG: []byte{1, 2}}}
	if got, err := run(t.Context(), "image", task); err != nil || got != `{"ok":true}` {
		t.Error(got, err)
	}
}

func TestAPIValidation(t *testing.T) {
	dir := apiFixture(t)
	for _, base := range []string{"http://public.example/v1", "http://127.0.0.1:0", "https://user:pass@example.org", "https://example.org/v1?key=x", "https://example.org/v1/../bad", "file:///tmp"} {
		if _, err := apiBase(base); err == nil {
			t.Error("unsafe address accepted")
		}
	}
	if got, err := apiBase("http://192.168.0.2:8181/v1/chat/completions"); err != nil || got != "http://192.168.0.2:8181/v1" {
		t.Fatal(got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "genesis.models.json"), []byte(`{"ask":{"api":{"model":"nano","effort":"max"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	models, err := LoadModels(dir, analysis.Settings{})
	if err != nil || models["ask"]["api"].Effort != "max" {
		t.Fatal(err)
	}
	if _, err := Local(analysis.Settings{Provider: "codex", Effort: "max"}); err == nil {
		t.Error("max must be API-specific")
	}
}

func TestGenerationTimeout(t *testing.T) {
	for _, normal := range []time.Duration{10 * time.Minute, 15 * time.Minute} {
		if generationTimeout(analysis.Task{}, normal) != normal ||
			generationTimeout(analysis.Task{LongExtraction: true}, normal) != 25*time.Minute {
			t.Fatal("wrong generation timeout")
		}
	}
}

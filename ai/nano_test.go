package ai

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func TestNanoProfiles(t *testing.T) {
	apiFixture(t)
	for _, tc := range []struct {
		level, native   string
		thinking, total int
	}{
		{"", "high", 4915, 8515}, {"fast", "low", 307, 3907},
		{"low", "low", 1229, 4829}, {"medium", "high", 4915, 8515}, {"high", "high", 14400, 18000},
		{"extreme", "high", 38400, 48000}, {"max", "high", 38400, 48000},
	} {
		t.Run("profile_"+tc.level, func(t *testing.T) {
			var counted any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if json.NewDecoder(r.Body).Decode(&body) != nil {
					t.Error("bad request")
					return
				}
				if strings.Contains(fmt.Sprint(body["messages"]), "key ok and value true") {
					if r.URL.Path == "/prefix/tokenize" {
						fmt.Fprint(w, `{"count":64}`)
					} else {
						acceptProbe(w)
					}
					return
				}
				if body["reasoning_effort"] != tc.native || body["model"] != "demo/Mistral-5-Nano:local" {
					t.Error("wrong request")
					w.WriteHeader(400)
					return
				}
				if _, ok := body["answer_token_budget"]; ok {
					t.Error("private answer reserve was sent")
				}
				switch r.URL.Path {
				case "/prefix/tokenize":
					if body["add_generation_prompt"] != true || body["add_special_tokens"] != false || body["messages"] == nil {
						t.Error("missing template input")
					}
					counted = body["messages"]
					fmt.Fprintf(w, `{"count":%d,"max_model_len":131072}`, 131072-tc.total)
				case "/prefix/v1/chat/completions":
					if !reflect.DeepEqual(counted, body["messages"]) || counted == nil || body["stream"] != true ||
						body["include_reasoning"] != true || body["thinking_token_budget"] != float64(tc.thinking) ||
						body["max_tokens"] != float64(tc.total) || body["top_p"] != 1.0 || body["temperature"] != 1.0 ||
						!reflect.DeepEqual(body["stream_options"], map[string]any{"include_usage": true}) {
						t.Error("wrong budget or tokenized messages")
					}
					w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
					fmt.Fprint(w, `data: {"choices":[{"delta":{"reasoning":"private","reasoning_content":"private"}}]}

data: {"choices":[{"delta":{"content":"{\"ok\":"}}]}

data: {"choices":[{"delta":{"content":"true}"},"finish_reason":"stop"}]}

data: {"choices":[],"usage":{"prompt_tokens":42,"completion_tokens":9}}

data: [DONE]

`)
				default:
					t.Error("unexpected route")
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			t.Setenv("GENESIS_API_BASE_URL", server.URL+"/prefix/v1")
			t.Setenv("GENESIS_API_KEY", "synthetic")
			if err := Test(t.Context(), analysis.Settings{Provider: "api", Model: "demo/Mistral-5-Nano:local", Effort: tc.level}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNanoSkipsUnsafeGeneration(t *testing.T) {
	apiFixture(t)
	for _, data := range []string{`{"count":113073,"max_model_len":200000}`, `{"count":1,"max_model_len":18000}`, `{"count":0}`, `{}`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				t.Error("bad request")
				return
			}
			if strings.Contains(fmt.Sprint(body["messages"]), "key ok and value true") {
				if r.URL.Path == "/tokenize" {
					fmt.Fprint(w, `{"count":64}`)
				} else {
					acceptProbe(w)
				}
				return
			}
			if r.URL.Path != "/tokenize" {
				t.Error("attempted generation without enough context")
			}
			fmt.Fprint(w, data)
		}))
		t.Setenv("GENESIS_API_BASE_URL", server.URL+"/v1")
		t.Setenv("GENESIS_API_KEY", "synthetic")
		err := Test(t.Context(), analysis.Settings{Provider: "api", Model: "nemochonk-nano", Effort: "high"})
		server.Close()
		if err == nil || (!strings.Contains(err.Error(), "context window") && !strings.Contains(err.Error(), "tokenize")) {
			t.Fatal(err)
		}
	}
}
func TestNanoStreamRejectsPartialResults(t *testing.T) {
	for _, s := range []string{`data: {"choices":[{"delta":{"content":"{}"},"finish_reason":"stop"}]}`,
		`data: {"choices":[{"delta":{"content":"{}"}}]}
data: [DONE]`, `data: {"error":{"message":"private"}}`,
		`data: {"choices":[{"delta":{"tool_calls":[{}]},"finish_reason":"stop"}]}
data: [DONE]`} {
		if err := readChatStream(strings.NewReader(s), &chatResult{}); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal(err)
		}
	}
}

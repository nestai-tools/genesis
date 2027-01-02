package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	schemas "github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func TestNanoStructuredTransport(t *testing.T) {
	for _, mode := range []string{"supported", "ignored", "rejected", "unsupported-schema", "truncated", "busy", "unauthorized", "context"} {
		t.Run(mode, func(t *testing.T) {
			apiFixture(t)
			var probes, requests, tokenized atomic.Int32
			const schema = `{"type":"object","properties":{"evidence":{"type":"array","items":{"type":"string"}}},"required":["evidence"],"additionalProperties":false}`
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Messages []struct{ Content string }
					Format   *struct {
						Type   string
						Schema struct {
							Strict bool
							Schema json.RawMessage
						} `json:"json_schema"`
					} `json:"response_format"`
					Max      int  `json:"max_tokens"`
					Thinking int  `json:"thinking_token_budget"`
					Answer   *int `json:"answer_token_budget"`
				}
				if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Messages) != 2 {
					t.Error("bad request")
					w.WriteHeader(400)
					return
				}
				if r.URL.Path == "/tokenize" {
					tokenized.Add(1)
					fmt.Fprint(w, `{"count":150}`)
					return
				}
				if body.Format != nil && (body.Format.Type != "json_schema" || !body.Format.Schema.Strict) {
					t.Error("not strict")
				}
				if body.Messages[1].Content != "synthetic block" {
					probes.Add(1)
					if body.Format == nil || strings.Contains(body.Messages[1].Content, "structured-9c2") {
						t.Error("invalid probe")
					}
					switch mode {
					case "rejected":
						w.WriteHeader(400)
						return
					case "ignored":
						fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{\"ok\":true}"}}]}`)
						return
					}
					fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{\"verified_by_grammar\":\"structured-9c2\"}"}}]}`)
					return
				}
				n := requests.Add(1)
				wantMax := 18000
				if mode == "supported" && n == 1 {
					wantMax = 14400 + 8000
				}
				if body.Max != wantMax || body.Thinking != 14400 || body.Answer != nil {
					t.Error("lost budget")
				}
				guided := mode != "ignored" && mode != "rejected" && !(mode == "unsupported-schema" && n%2 == 0)
				if (body.Format != nil) != guided || strings.Contains(body.Messages[0].Content, schema) == guided {
					t.Error("schema missing or duplicated")
				}
				if body.Format != nil && string(body.Format.Schema.Schema) != schema {
					t.Error("different schema")
				}
				switch mode {
				case "unsupported-schema":
					if n%2 != 0 {
						w.WriteHeader(422)
						return
					}
				case "context":
					http.Error(w, "context length exceeded", 400)
					return
				case "busy":
					w.WriteHeader(503)
					return
				case "unauthorized":
					w.WriteHeader(401)
					return
				case "truncated":
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"{"},"finish_reason":"length"}]}`)
					fmt.Fprintln(w, "data: [DONE]")
					return
				}
				fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{\"evidence\":[]}"}}]}`)
			}))
			defer srv.Close()
			t.Setenv("GENESIS_API_KEY", "synthetic")
			t.Setenv("GENESIS_API_BASE_URL", srv.URL+"/v1")
			cfg := analysis.Settings{Provider: "api", Model: "nemochonk-nano", Effort: "high"}
			g, err := Local(cfg)
			if err != nil {
				t.Fatal(err)
			}
			for i := range 2 {
				reserve := 0
				if mode == "supported" && i == 0 {
					reserve = 8000
				}
				raw, err := g(t.Context(), analysis.Task{Prompt: "synthetic block", Schema: json.RawMessage(schema), AnswerTokens: reserve})
				switch mode {
				case "truncated":
					if !errors.Is(err, analysis.ErrOutputLength) || len(raw) != 0 {
						t.Fatal(err)
					}
				case "busy":
					if !errors.Is(err, analysis.ErrTemporaryProvider) {
						t.Fatal(err)
					}
				case "context":
					if err == nil || !strings.Contains(err.Error(), "400") {
						t.Fatal(err)
					}
				case "unauthorized":
					if err == nil || !strings.Contains(err.Error(), "401") {
						t.Fatal(err)
					}
				default:
					if err != nil || string(raw) != `{"evidence":[]}` {
						t.Fatal(string(raw), err)
					}
				}
			}
			want := int32(2)
			if mode == "unsupported-schema" {
				want = 4
			}
			if probes.Load() != 1 || requests.Load() != want || tokenized.Load() != 1+want {
				t.Fatal(probes.Load(), requests.Load(), tokenized.Load())
			}
		})
	}
}

func TestReserveTracksNanoProfile(t *testing.T) {
	for _, tc := range []struct {
		model, effort string
		reserve       int
	}{
		{"nemochonk-nano", "medium", 3600}, {"mistral-5-nano", "high", 3600}, {"nemochonk-nano", "extreme", 9600}, {"generic", "high", 0},
	} {
		if got := AnswerTokenBudget(analysis.Settings{Provider: "api", Model: tc.model, Effort: tc.effort}); got != tc.reserve {
			t.Fatal(tc, got)
		}
	}
}

func acceptProbe(w http.ResponseWriter) {
	fmt.Fprintf(w, `{"choices":[{"finish_reason":"stop","message":{"content":%q}}]}`, `{"verified_by_grammar":"structured-9c2"}`)
}

// Exercise the full set of packaged stage contracts through a plain compatible
// API. The task constructor and the presence of a Nano budget must not matter.
func TestStructuredAllStages(t *testing.T) {
	apiFixture(t)
	paths, err := filepath.Glob("../docs/GenesisSchemas/*/response.schema.json")
	if err != nil || len(paths) == 0 {
		t.Fatal(paths, err)
	}
	contracts := map[string]any{}
	for _, path := range paths {
		name := filepath.Base(filepath.Dir(path))
		if name == "delta" {
			name = "knowledge"
		}
		raw, err := schemas.Response(name)
		if err != nil {
			t.Fatal(name, err)
		}
		var tree any
		if err := json.Unmarshal(raw, &tree); err != nil {
			t.Fatal(name, err)
		}
		contracts[name] = tree
	}
	var probes, requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Messages []struct{ Content string }
			Format   struct {
				Type   string
				Schema struct {
					Name   string
					Strict bool
					Schema any
				} `json:"json_schema"`
			} `json:"response_format"`
		}
		if r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&in) != nil || len(in.Messages) != 2 || !in.Format.Schema.Strict || in.Format.Type != "json_schema" {
			t.Error("wrong route or format")
			w.WriteHeader(400)
			return
		}
		stage := in.Messages[1].Content
		if strings.Contains(stage, "key ok and value true") {
			probes.Add(1)
			acceptProbe(w)
			return
		}
		requests.Add(1)
		if strings.Contains(in.Messages[0].Content, "JSON Schema:") || contracts[stage] == nil || !reflect.DeepEqual(in.Format.Schema.Schema, contracts[stage]) {
			t.Errorf("%s: wrong schema placement", stage)
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{}"}}]}`)
	}))
	defer srv.Close()
	t.Setenv("GENESIS_API_KEY", "synthetic")
	t.Setenv("GENESIS_API_BASE_URL", srv.URL+"/v1")
	g, err := Local(analysis.Settings{Provider: "api", Model: "demo-generic"})
	if err != nil {
		t.Fatal(err)
	}
	for name := range contracts {
		schema, _ := schemas.Response(name)
		if _, err := g(t.Context(), analysis.Task{Prompt: name, Schema: schema}); err != nil {
			t.Fatal(name, err)
		}
	}
	if probes.Load() != 1 || int(requests.Load()) != len(contracts) {
		t.Fatal(probes.Load(), requests.Load())
	}
	t.Logf("%d packaged stage schemas", len(contracts))
}

func TestNanoAdaptiveTransport(t *testing.T) {
	apiFixture(t)
	calls := atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tokenize" {
			fmt.Fprint(w, `{"count":1023}`)
			return
		}
		var b struct {
			Messages []struct{ Content string }
			Thinking int             `json:"thinking_token_budget"`
			Total    int             `json:"max_tokens"`
			Format   json.RawMessage `json:"response_format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil || len(b.Messages) != 2 {
			t.Error("body")
			return
		}
		if b.Messages[1].Content != "test task" {
			acceptProbe(w)
			return
		}
		if len(b.Format) == 0 || strings.Contains(b.Messages[0].Content, "properties") {
			t.Error("bad structured output")
		}
		switch calls.Add(1) {
		case 1:
			if b.Thinking != 4915 || b.Total != 6415 {
				t.Errorf("first %v", b)
			}
			fmt.Fprint(w, `{"choices":[{"finish_reason":"length","message":{"content":"{"}}]}`)
			return
		case 2:
			if b.Thinking != 38400 || b.Total != 48400 {
				t.Errorf("rescue %v", b)
			}
		case 3:
			if b.Thinking != 14400 || b.Total != 18000 {
				t.Errorf("pinned %v", b)
			}
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{}"}}]}`)
	}))
	defer srv.Close()
	t.Setenv("GENESIS_API_KEY", "synthetic")
	t.Setenv("GENESIS_API_BASE_URL", srv.URL+"/v1")
	g, err := Local(analysis.Settings{Provider: "api", Model: "nemochonk-nano", Effort: "high"})
	if err != nil {
		t.Fatal(err)
	}
	task := analysis.Task{Prompt: "test task", Schema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)}.ForStage("ask-plan")
	if _, err := g(analysis.WithTaskPlanning(t.Context(), "nemochonk-nano"), task); err != nil {
		t.Fatal(err)
	}
	if _, err := g(t.Context(), task); err != nil || calls.Load() != 3 {
		t.Fatal(err, calls.Load())
	}
}

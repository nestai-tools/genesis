package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nestai-tools/genesis/ai"
	"github.com/nestai-tools/genesis/analysis"
)

// Exercise the actual OpenAI-compatible adapter, not just malformed bytes
// returned by an SDK callback. Use only a synthetic document and loopback.
func TestProviderRecoveryAPI(t *testing.T) {
	for _, tc := range []struct {
		name           string
		code           int
		broken         int
		calls, resumes int
		succeeds       bool
	}{
		{"malformed", 200, 1, 2, 0, true},
		{"malformed twice", 200, 2, 3, 1, true},
		{"malformed repeatedly", 200, 10, 4, 1, false},
		{"rate limit", 429, 1, 2, 1, true},
		{"unavailable", 503, 5, 2, 1, false},
		{"forbidden", 403, 1, 1, 0, false},
		{"auth", 401, 1, 1, 0, false},
		{"bad request", 400, 1, 1, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, o := verificationConfig(t, "Nazwa produktu.")
			policy := analysis.DefaultRecovery()
			policy.Delay = time.Millisecond
			o.Recovery = &policy
			o.Settings.Provider = "api"
			var n atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request struct{ Messages []struct{ Content string } }
				if json.NewDecoder(r.Body).Decode(&request) != nil || len(request.Messages) != 2 {
					t.Error("bad request")
					w.WriteHeader(400)
					return
				}
				prompt := request.Messages[1].Content
				if strings.Contains(prompt, "key ok and value true") {
					// A server that silently ignores the format. Exercise normal
					// validation and recovery on the compatibility route.
					fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{}"}}]}`)
					return
				}
				idx := int(n.Add(1))
				if strings.Contains(prompt, "PRIVATE_PAYLOAD") {
					t.Error("raw provider payload leaked to retry")
				}
				if tc.code == 200 && idx == 2 && !strings.Contains(prompt, "Regenerate this batch") {
					t.Error("missing repair instructions")
				}
				content := emptyGrouped
				if idx <= tc.broken {
					if tc.code != 200 {
						http.Error(w, "PRIVATE_PAYLOAD", tc.code)
						return
					}
					content = "PRIVATE_PAYLOAD invalid JSON"
				}
				fmt.Fprintf(w, `{"choices":[{"finish_reason":"stop","message":{"content":%q}}]}`, content)
			}))
			defer srv.Close()
			for _, k := range []string{"GENESIS_GRANTOZA_ROOT", "GENESIS_GRANTOZA_ENDPOINT"} {
				t.Setenv(k, "")
			}
			t.Setenv("GENESIS_API_BASE_URL", srv.URL)
			t.Setenv("GENESIS_API_KEY", "test")
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			g, err := ai.Local(o.Settings)
			if err != nil {
				t.Fatal(err)
			}
			var resumed int
			ctx := analysis.WithProgress(t.Context(), func(p analysis.Progress) { resumed = max(resumed, p.AutoResumes) })
			_, err = analysis.Process(ctx, root, o, g)
			if (err == nil) != tc.succeeds || int(n.Load()) != tc.calls || resumed != tc.resumes || strings.Contains(fmt.Sprint(err), "PRIVATE_PAYLOAD") {
				t.Fatalf("calls=%d, resumes=%d, err=%v", n.Load(), resumed, err)
			}
			if tc.code == 503 && !errors.Is(err, analysis.ErrTemporaryProvider) {
				t.Fatal(err)
			}
			if tc.code == 200 && !tc.succeeds && !errors.Is(err, analysis.ErrBlocked) {
				t.Fatal(err)
			}
		})
	}
}

func TestProviderRecoveryLeavesSiblingsAlone(t *testing.T) {
	root, o := verificationConfig(t, "Nazwisko.\n\nAdres.")
	policy := analysis.DefaultRecovery()
	policy.Delay = time.Millisecond
	o.Recovery = &policy
	calls := map[int]int{}
	_, err := analysis.Process(t.Context(), root, o, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		in, err := decodeInput(task)
		if err != nil {
			return nil, err
		}
		id := in.Blocks[0].ID
		calls[id]++
		if id == 2 && calls[id] == 1 {
			return nil, analysis.ErrTemporaryProvider
		}
		return []byte(emptyGrouped), nil
	})
	if err != nil || calls[1] != 1 || calls[2] != 2 {
		t.Fatal(calls, err)
	}
}

func TestProviderRecoveryPlanning(t *testing.T) {
	root := sample(t, "Ala.\n\nOla.")
	addText(t, root, "second", "Dom.\n\nKot.")
	if _, err := analysis.Process(t.Context(), root, analysis.ProcessOptions{Until: "structure"}, onePerBlock); err != nil {
		t.Fatal(err)
	}
	calls := 0
	o := smartOptions(func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		calls++
		if calls == 1 {
			return nil, analysis.ErrTemporaryProvider
		}
		if calls == 2 {
			return nil, analysis.ErrInvalidModelResponse
		}
		return []byte(`{"ends":[2]}`), nil
	})
	policy := analysis.DefaultRecovery()
	policy.Delay = time.Millisecond
	o.Recovery = &policy
	_, err := analysis.Process(t.Context(), root, o, func(context.Context, analysis.Task) (json.RawMessage, error) { return []byte(emptyGrouped), nil })
	if err != nil || calls != 3 {
		t.Fatal(err, calls)
	}
}

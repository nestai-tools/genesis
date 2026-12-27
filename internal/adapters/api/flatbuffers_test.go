package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/internal/wire"
)

func binaryRequest(t *testing.T, s *Server, code int, method, route string, value any) *httptest.ResponseRecorder {
	t.Helper()
	var raw []byte
	var err error
	if b, ok := value.([]byte); ok {
		raw = b
	} else if value != nil {
		raw, err = wire.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, "http://127.0.0.1:7890/v2/"+route, bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", wire.MediaType)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	var got any
	if err = wire.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != code || w.Header().Get("Content-Type") != wire.MediaType {
		t.Fatalf("%s %s: got %d %v %v", method, route, w.Code, got, err)
	}
	return w
}
func TestFlatBuffersAPI(t *testing.T) {
	s := fixture(t, Options{Write: true})
	binaryRequest(t, s, 201, "POST", "workspaces", map[string]string{"name": "books"})
	binaryRequest(t, s, 201, "POST", "workspaces/books/documents?id=book&filename=first.txt", []byte("Witaj świecie"))
	binaryRequest(t, s, 200, "GET", "workspaces/books/status", nil)
	binaryRequest(t, s, 200, "GET", "actions", nil)
	const route = "workspaces/books/actions"
	for _, input := range []any{
		[]byte(`{"action":"status"}`),
		map[string]any{"action": "status", "debug": false},
		map[string]any{"action": "status", "input": map[string]string{"root": "/tmp"}},
		map[string]any{"action": "retrieve", "input": map[string]any{"query": "a", "limit": "123"}},
		map[string]any{"action": "retrieve", "input": map[string]any{"query": nil}},
		map[string]any{"action": "status", "input": []string{"x"}},
	} {
		binaryRequest(t, s, 400, "POST", route, input)
	}
	binaryRequest(t, s, 403, "POST", route, map[string]any{"action": "process", "ai": true})
	v := map[string]any{"action": "project.sqlite", "input": map[string]bool{"index_status": true}}
	w := binaryRequest(t, s, 200, "POST", route, v)
	var state struct {
		Total int `json:"total"`
	}
	if err := wire.Unmarshal(w.Body.Bytes(), &state); err != nil || state.Total != 1 {
		t.Fatal(state, err)
	}
	w = binaryRequest(t, s, 202, "POST", "workspaces/books/runs", v)
	path := w.Header().Get("Location")
	if !strings.HasPrefix(path, "/v2/runs/") {
		t.Fatal(path)
	}
	routeRun := strings.TrimPrefix(path, "/v2/")
	for deadline := time.Now().Add(5 * time.Second); ; {
		w = binaryRequest(t, s, 200, "GET", routeRun, nil)
		var run struct {
			State  string `json:"state"`
			Result struct {
				Total int `json:"total"`
			} `json:"result"`
		}
		if err := wire.Unmarshal(w.Body.Bytes(), &run); err != nil {
			t.Fatal(err)
		}
		if run.State == "complete" && run.Result.Total == 1 {
			break
		}
		if run.State != "running" || time.Now().After(deadline) {
			t.Fatal(run)
		}
		time.Sleep(10 * time.Millisecond)
	}
	w = binaryRequest(t, s, 200, "GET", routeRun+"/events", nil)
	var event struct {
		Event string `json:"event"`
	}
	if err := wire.Unmarshal(w.Body.Bytes(), &event); err != nil || event.Event != "finished" || !w.Flushed {
		t.Fatal(event, err)
	}
}
func TestFlatBuffersAuthAndType(t *testing.T) {
	s := fixture(t, Options{Write: true})
	for _, tc := range []struct {
		code  int
		token string
	}{{401, "invalid"}, {415, token}} {
		r := httptest.NewRequest(http.MethodPost, "http://localhost/v2/workspaces", strings.NewReader("{}"))
		r.Header.Set("Authorization", "Bearer "+tc.token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		var x map[string]string
		if err := wire.Unmarshal(w.Body.Bytes(), &x); err != nil || w.Code != tc.code || x["error"] == "" {
			t.Fatal(w.Code, x, err)
		}
	}
}

func TestActionKeepsNativeSubmissions(t *testing.T) {
	for _, name := range []string{"answer", "bundle"} {
		raw, err := wire.Marshal(map[string]any{"ticket": "t", name: map[string]any{"number": uint64(1<<63 + 41), "rows": []any{nil, "ą"}}})
		if err != nil {
			t.Fatal(err)
		}
		var el wire.Element
		if err := wire.Unmarshal(raw, &el); err != nil {
			t.Fatal(err)
		}
		var in genesis.Input
		if err := decodeActionInput(el, &in); err != nil || in.Ticket != "t" {
			t.Fatal(err, in)
		}
		value := in.Answer
		if name == "bundle" {
			value = in.Bundle
		}
		clear(raw)
		var x struct {
			Number uint64 `json:"number"`
			Rows   []any  `json:"rows"`
		}
		if err := wire.UnmarshalStrict(value, &x); err != nil || x.Number != 1<<63+41 || len(x.Rows) != 2 || x.Rows[0] != nil || x.Rows[1] != "ą" {
			t.Fatal(err, x)
		}
	}
}

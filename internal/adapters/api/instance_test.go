package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

func TestInstanceActions(t *testing.T) {
	root := t.TempDir()
	s := fixture(t, Options{Root: root, Write: true})
	setupBook(t, s)
	call := func(s *Server, code int, body string) string {
		t.Helper()
		return hit(t, s, code, "POST", "workspaces/books/actions", body)
	}
	call(s, 200, `{"action":"project.build","input":{"name":"knowledge"}}`)
	create := `{"action":"instance.create","input":{"id":"a","name":"knowledge","definition":{"schema":"genesis.instance/v1","fields":{"answer":{"label":"Answer","type":"string"}}}}}`
	call(s, 200, create)
	// Local private repositories must not be readable over the workspace API.
	var local struct{ Input json.RawMessage }
	if err := json.Unmarshal([]byte(create), &local); err != nil {
		t.Fatal(err)
	}
	var input genesis.Input
	if err := json.Unmarshal(local.Input, &input); err != nil {
		t.Fatal(err)
	}
	input.ID = "personal"
	input.Root = filepath.Join(root, "books")
	if _, err := genesis.Invoke(t.Context(), "instance.create", input, nil); err != nil {
		t.Fatal(err)
	}
	call(s, 404, `{"action":"instance.read","input":{"id":"personal"}}`)
	if got := call(s, 200, `{"action":"instance.list"}`); strings.Contains(got, "personal") {
		t.Fatal("exposed private instance")
	}

	call(s, 409, create)
	call(s, 404, `{"action":"instance.read","input":{"id":"none"}}`)
	call(s, 400, `{"action":"instance.update","input":{"id":"a","values":{"answer":"test"}}}`)
	update := `{"action":"instance.update","input":{"id":"a","revision":1,"values":{"answer":"test"}}}`
	call(s, 200, update)
	call(s, 409, update)
	call(s, 403, `{"action":"instance.validate","ai":true,"input":{"id":"a"}}`)
	if got := call(s, 200, `{"action":"instance.validate","input":{"id":"a","semantic":true}}`); !strings.Contains(got, "ticket") {
		t.Fatal(got)
	}
	sameRegistry := func(o Options) *Server {
		t.Helper()
		o.Token = token
		server, err := New(t.Context(), o)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = server.Shutdown(context.Background()) })
		return server
	}
	readonly := sameRegistry(Options{Root: root})
	call(readonly, 403, update)
	call(s, 200, strings.Replace(create, `"id":"a"`, `"id":"map"`, 1))
	add := `{"action":"instance.graph.add-node","input":{"id":"map","revision":1,"node":{"id":"compass","label":"Compass","type":"Object"}}}`
	call(readonly, 403, add)
	call(s, 200, add)
	call(s, 409, add)
	call(readonly, 404, `{"action":"instance.ask","input":{"id":"personal","query":"Private state?"}}`)
	call(s, 404, `{"action":"instance.generate","input":{"id":"personal","intent":"Change state"}}`)
	call(readonly, 403, `{"action":"instance.generate","input":{"id":"map","intent":"Change state"}}`)
	call(readonly, 400, `{"action":"search","input":{"query":"test","with_links":true}}`)
	if got := call(readonly, 200, `{"action":"instance.ask","input":{"id":"map","query":"Object?"}}`); !strings.Contains(got, "Compass") || !strings.Contains(got, "ticket") {
		t.Fatal(got)
	}
	if got := call(s, 200, `{"action":"instance.generate","input":{"id":"map","targets":["compass"],"intent":"Describe"}}`); !strings.Contains(got, "Compass") || !strings.Contains(got, "ticket") {
		t.Fatal(got)
	}
	if got := call(readonly, 200, `{"action":"instance.impact","input":{"name":"knowledge"}}`); strings.Contains(got, "personal") || !strings.Contains(got, "unchanged") {
		t.Fatal(got)
	}
	call(readonly, 403, `{"action":"instance.graph.sync","input":{"id":"map"}}`)
	if got := call(readonly, 200, `{"action":"instance.graph.read","input":{"id":"map","view":"extension"}}`); !strings.Contains(got, "Compass") {
		t.Fatal(got)
	}
	if got := call(readonly, 200, `{"action":"instance.graph.export","input":{"id":"map","format":"html"}}`); !strings.Contains(got, "doctype html") || !strings.Contains(got, "Compass") {
		t.Fatal("missing HTML")
	}
	if got := call(readonly, 200, `{"action":"instance.context","input":{"id":"a","path":"answer"}}`); !strings.Contains(got, "test") {
		t.Fatal(got)
	}
	provider := sameRegistry(Options{Root: root, Write: true, AllowAI: true, Prepare: func(stage string, _ *genesis.Input) (analysis.Generate, error) {
		if stage != "instance.validate" {
			t.Fatal(stage)
		}
		return func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
			return json.RawMessage(`{"findings":[{"paths":["answer"],"status":"unverified","reason":"No other evidence."}]}`), nil
		}, nil
	}})
	if got := call(provider, 200, `{"action":"instance.validate","ai":true,"input":{"id":"a","path":"answer"}}`); !strings.Contains(got, "unverified") {
		t.Fatal(got)
	}
}

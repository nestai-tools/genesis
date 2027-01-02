package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/instance"
	"github.com/nestai-tools/genesis/internal/wire"
)

type call struct {
	frame  wire.Element
	Action string          `json:"action"`
	Input  json.RawMessage `json:"input,omitempty"`
	AI     bool            `json:"ai,omitempty"`
}

// Opt in by action ID. Adding a local CLI command never expands the HTTP API.
func readable(id string) bool {
	switch id {
	case "refine.list":
		return true
	case "instance.graph-context", "instance.ask", "instance.graph.read", "instance.graph.export", "instance.list", "instance.read", "instance.history", "instance.impact", "instance.context":
		return true
	case "status", "plan", "list.documents", "history", "show", "diff", "search", "artifact", "relations", "timeline", "context", "retrieve", "rg", "outline", "graph", "ai.models", "schema.show", "schema.export", "project.list", "project.registry", "project.status", "project.read", "project.export":
		return true
	}
	return false
}
func writable(id string) bool {
	switch id {
	case "refine.propose", "refine.review", "refine.discover", "refine.run", "refine.reject", "refine.reopen":
		return true
	case "instance.generate", "instance.graph.add-node", "instance.graph.add-edge", "instance.graph.annotate", "instance.graph.remove", "instance.graph.sync", "instance.create", "instance.update", "instance.record", "instance.migrate", "instance.extract", "instance.validate":
		return true
	case "source.page", "process", "analyze.structure", "analyze.knowledge", "analyze.media", "ask", "research",
		"knowledge.review", "knowledge.accept", "knowledge.revise", "knowledge.discover", "knowledge.delta", "knowledge.structural-discovery", "knowledge.temporal", "knowledge.temporal-discovery", "knowledge.reconcile",
		"schema.use", "schema.import", "schema.override", "schema.discover", "schema.review", "schema.enrich",
		"project.markdown", "project.media", "project.knowledge", "project.indexes", "project.sqlite", "project.use", "project.import", "project.build", "project.validate", "project.design", "project.review", "project.enhance":
		return true
	}
	return false
}

// Instance snapshots have their own optimistic concurrency guard. A slow
// provider call must not lock every other application in the workspace.
func exclusive(id string) bool {
	return writable(id) && !strings.HasPrefix(id, "instance.")
}

func withoutRoot(names []string) []string {
	out := []string{}
	for _, name := range names {
		if name != "root" {
			out = append(out, name)
		}
	}
	return out
}
func (s *Server) work(w http.ResponseWriter, r *http.Request, c call, async bool) {
	a, ok := s.catalog[c.Action]
	if !ok {
		problem(w, 403, "action not enabled for this server")
		return
	}
	if c.AI && !s.opts.AllowAI {
		problem(w, 403, "AI requires --write --allow-ai")
		return
	}
	root := s.resolve(w, r)
	if root == "" {
		return
	}
	var in genesis.Input
	params := map[string]bool{}
	var decodeInput func() error
	if isBinary(w) {
		if c.frame.Valid() {
			fields, err := c.frame.Object()
			if err != nil {
				problem(w, 400, "input must be an object")
				return
			}
			for key, val := range fields {
				params[key] = !val.Missing()
			}
			decodeInput = func() error { return decodeActionInput(c.frame, &in) }
		}
	} else {
		if len(c.Input) == 0 {
			c.Input = json.RawMessage("{}")
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(c.Input, &fields) != nil || fields == nil {
			problem(w, 400, "input must be a JSON object")
			return
		}
		for key, raw := range fields {
			params[key] = string(raw) != "null" && string(raw) != `""`
		}
		decodeInput = func() error {
			dec := json.NewDecoder(bytes.NewReader(c.Input))
			dec.DisallowUnknownFields()
			return dec.Decode(&in)
		}
	}
	for name := range params {
		if !slices.Contains(a.Optional, name) && !slices.Contains(a.Required, name) {
			problem(w, 400, fmt.Sprintf("unsupported field %q", name))
			return
		}
	}
	for _, name := range a.Required {
		if !params[name] {
			problem(w, 400, "missing field "+name)
			return
		}
	}
	if decodeInput != nil && decodeInput() != nil {
		problem(w, 400, "invalid action input")
		return
	}
	if c.Action == "process" && c.AI {
		if !params["adaptive_effort"] {
			in.AdaptiveEffort = true
		}
		in.PreferLow = in.AdaptiveEffort && (!params["prefer_low"] || in.PreferLow)
	}
	in.Root = root
	// A workspace API token does not grant access to local private repositories.
	in.InstanceStore = instance.Files{Root: root}
	in.SkipAutoStart = !s.opts.Write
	if in.Workers < 0 || in.Workers > 32 || in.Limit < 0 || in.Offset < 0 || in.Depth < 0 || in.Budget < 0 {
		problem(w, 400, "invalid bounds for action")
		return
	}
	if (in.AllowAI || in.DiscoveryFallback) && !s.opts.AllowAI {
		problem(w, 403, "AI is disabled")
		return
	}
	if in.Ticket != "" && len(in.Answer) == 0 || len(in.Answer) > 0 && in.Ticket == "" {
		problem(w, 400, "send ticket and answer together")
		return
	}
	var generate analysis.Generate
	if c.AI {
		if c.Action == "instance.context" && in.Mode != "agentic" {
			problem(w, 400, "AI context requires agentic mode")
			return
		}
		if !slices.Contains(a.Optional, "provider") || in.Plan || in.ValidateOnly || in.Parallel || in.Ticket != "" || len(in.Override) > 0 {
			problem(w, 400, "AI requires a provider action without agent, preview or override options")
			return
		}
		if strings.HasPrefix(in.Model, "-") || strings.ContainsAny(in.Model, " \t\n\r") {
			problem(w, 400, "invalid model")
			return
		}
		if c.Action == "knowledge.review" {
			in.Auto = true
		}
		var err error
		generate, err = s.opts.Prepare(c.Action, &in)
		if err != nil {
			problem(w, 422, err.Error())
			return
		}
	} else if in.DiscoveryFallback {
		problem(w, 400, "discovery_fallback requires ai=true")
		return
	}
	run := func(ctx context.Context) (any, error) {
		if generate != nil {
			ctx = analysis.WithWorkerControl(ctx)
		}
		return genesis.Invoke(ctx, c.Action, in, generate)
	}
	// Markdown asks only read sources and recheck selected revisions after generation.
	claim := exclusive(c.Action) && !(c.Action == "ask" && (in.Markdown || in.Hybrid) && !in.Refine)
	if async {
		s.start(w, r, c, root, claim, run)
		return
	}
	if claim {
		if !s.claim(root) {
			problem(w, 409, "workspace busy")
			return
		}
		defer s.release(root)
	}
	result, err := run(r.Context())
	if err != nil {
		status := 422
		if errors.Is(err, instance.ErrConflict) {
			status = 409
		} else if errors.Is(err, instance.ErrNotFound) {
			status = 404
		}
		problem(w, status, err.Error())
		return
	}
	respond(w, 200, result)
}

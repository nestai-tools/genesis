package projection_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	p "github.com/nestai-tools/genesis/projection"
)

// Two host-owned projections and a composed one, using only the public SDK.
func library(root string) p.Runtime {
	export := func(id string) p.Definition {
		return p.Definition{Descriptor: p.Descriptor{ID: id, Version: "1", Inputs: []string{id}, Outputs: []string{id + ".md"}},
			Build: func(_ context.Context, i p.Input) (p.Files, error) {
				return p.Files{id + ".md": strings.TrimSpace(i.Values[id])}, nil
			},
			Validate: func(_ context.Context, i p.Input, files p.Files) error {
				if files[id+".md"] != strings.TrimSpace(i.Values[id]) {
					return errors.New("bad output")
				}
				return nil
			},
		}
	}
	combined := p.Definition{Descriptor: p.Descriptor{ID: "layout", Version: "1", Depends: []string{"text", "title"}, Outputs: []string{"book/index.md"}},
		Build: func(_ context.Context, i p.Input) (p.Files, error) {
			return p.Files{"book/index.md": i.Dependencies["title"]["title.md"] + "\n" + i.Dependencies["text"]["text.md"]}, nil
		},
		Validate: func(_ context.Context, _ p.Input, f p.Files) error {
			if !strings.Contains(f["book/index.md"], "\n") {
				return errors.New("missing title")
			}
			return nil
		},
	}
	return p.Runtime{Root: root, Definitions: []p.Definition{export("title"), export("text"), combined}}
}
func snapshot(text string) p.Snapshot {
	return p.Snapshot{Commit: "commit-" + text, ID: "v-" + text, Values: map[string]string{"title": "Once", "text": text}}
}

func TestSDKCompositionAndDelta(t *testing.T) {
	r := library(t.TempDir())
	o := p.Options{Target: "layout"}
	run := func(text string) p.Report {
		t.Helper()
		got, err := r.Run(t.Context(), snapshot(text), o)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	first := run("a")
	if first.Status != "published" || first.Order[2] != "layout" {
		t.Fatal(first)
	}
	initial, err := p.OpenRelease(r.Root, "layout")
	if err != nil || initial.Files["book/index.md"] != "Once\na" {
		t.Fatal(initial, err)
	}
	if got := run("a"); got.Status != "current" || got.Published.Generation != initial.Generation || got.Actions["layout"] != "reuse" {
		t.Fatal(got)
	}
	r.Definitions[1].ApplyDelta = func(ctx context.Context, in p.Input, old p.Previous) (p.Files, error) {
		if in.Values["text"] == "c" {
			return nil, p.ErrRebuild
		}
		if old.Files["text.md"] == "" || old.Step.Inputs["text"] == "" {
			return nil, errors.New("missing previous state")
		}
		return r.Definitions[1].Build(ctx, in)
	}
	if got := run("a "); got.Actions["text"] != "delta" || got.Actions["layout"] != "reuse" {
		t.Fatal(got)
	}
	if got := run("b"); got.Actions["title"] != "reuse" || got.Actions["text"] != "delta" || got.Actions["layout"] != "build" {
		t.Fatal(got)
	}
	if got := run("c"); got.Actions["text"] != "build" {
		t.Fatal(got)
	}
	r.Definitions[1].Version = "2"
	if got := run("c"); got.Actions["text"] != "build" || got.Actions["layout"] != "reuse" {
		t.Fatal(got)
	}
	o.Rebuild = true
	got := run("c")
	for _, action := range got.Actions {
		if action != "build" {
			t.Fatal(got)
		}
	}
	if initial.Files["book/index.md"] != "Once\na" {
		t.Fatal("mixed generations")
	}
	raw, err := os.ReadFile(filepath.Join(r.Root, initial.Directory(), "book/index.md"))
	if err != nil || string(raw) != "Once\na" {
		t.Fatal("old result overwritten", err)
	}
}

func TestSDKCrashAndResume(t *testing.T) {
	o := p.Options{Target: "layout", Workers: 2}
	if root := os.Getenv("GENESIS_CRASH_TEST_ROOT"); root != "" {
		r := library(root)
		r.Definitions[2].Build = func(context.Context, p.Input) (p.Files, error) { os.Exit(75); return nil, nil }
		_, err := r.Run(t.Context(), snapshot("new"), o)
		t.Fatal("crash hook not reached", err)
	}
	r := library(t.TempDir())
	old, err := r.Run(t.Context(), snapshot("old"), o)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestSDKCrashAndResume$")
	cmd.Env = append(os.Environ(), "GENESIS_CRASH_TEST_ROOT="+r.Root)
	if err := cmd.Run(); err == nil || cmd.ProcessState.ExitCode() != 75 {
		t.Fatal(err)
	}
	if pub, err := p.OpenRelease(r.Root, "layout"); err != nil || pub.Generation != old.Published.Generation || pub.Files["text.md"] != "old" {
		t.Fatal(pub, err)
	}
	// Resume after the OS has released the dead process's file lock.
	r.Definitions[1].Build = func(context.Context, p.Input) (p.Files, error) { return nil, errors.New("repeated a completed step") }
	next, err := r.Run(t.Context(), snapshot("new"), o)
	if err != nil || next.Actions["text"] != "resume" || next.Actions["layout"] != "build" || next.Published.Generation == old.Published.Generation {
		t.Fatal(next, err)
	}
}

func TestSDKMaterializationFailure(t *testing.T) {
	r := library(t.TempDir())
	o := p.Options{Target: "layout"}
	counts := map[string]int{}
	failed := false
	discarded := 0
	adapter := func(name string) p.Materializer {
		return p.Materializer{ID: name, Version: "1", Key: "db",
			Prepare: func(_ context.Context, files p.Files) (json.RawMessage, error) {
				counts[name]++
				return json.Marshal(files["text.md"])
			},
			Validate: func(_ context.Context, receipt json.RawMessage) error {
				if failed && name == "second" && string(receipt) == `"new"` {
					return errors.New("incomplete")
				}
				return nil
			},
			Discard: func(context.Context, json.RawMessage) error { discarded++; return nil },
		}
	}
	r.Materializers = []p.Materializer{adapter("first"), adapter("second")}
	if _, err := r.Run(t.Context(), snapshot("old"), o); err != nil {
		t.Fatal(err)
	}
	verify := func(text string) {
		t.Helper()
		pub, err := p.OpenRelease(r.Root, "layout")
		if err != nil || pub.Files["text.md"] != text || len(pub.Adapters) != 2 {
			t.Fatal(pub, err)
		}
		for _, rec := range pub.Adapters {
			if string(rec.Data) != fmt.Sprintf("%q", text) {
				t.Fatal("mixed generations", pub)
			}
		}
	}
	failed = true
	if _, err := r.Run(t.Context(), snapshot("new"), o); err == nil || discarded != 1 {
		t.Fatal(err, discarded)
	}
	verify("old")
	failed = false
	r.Guard = func() (io.Closer, error) { verify("old"); return nil, errors.New("HEAD changed") }
	if _, err := r.Run(t.Context(), snapshot("new"), o); err == nil {
		t.Fatal("ignored guard")
	}
	verify("old")
	r.Guard = nil
	next, err := r.Run(t.Context(), snapshot("new"), o)
	if err != nil || counts["first"] != 2 || counts["second"] != 3 || next.Actions["adapter:second"] != "resume" {
		t.Fatal(err, counts, next)
	}
	verify("new")
}

func TestSDKRejectsUnsafeOrInvalidBuilds(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*p.Runtime)
	}{
		{"cycle", func(r *p.Runtime) { r.Definitions[0].Depends = []string{"layout"} }},
		{"missing", func(r *p.Runtime) { r.Definitions[0].Depends = []string{"other"} }},
		{"duplicate", func(r *p.Runtime) { r.Definitions[0].Outputs = []string{"text.md"} }},
		{"escape", func(r *p.Runtime) { r.Definitions[0].Outputs = []string{"../outside.md"} }},
		{"missing input", func(r *p.Runtime) { r.Definitions[0].Inputs = []string{"unknown"} }},
		{"wrong output", func(r *p.Runtime) {
			r.Definitions[0].Build = func(context.Context, p.Input) (p.Files, error) { return p.Files{"other.md": "oops"}, nil }
		}},
		{"validation", func(r *p.Runtime) {
			r.Definitions[0].Validate = func(context.Context, p.Input, p.Files) error { return errors.New("broken") }
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := library(t.TempDir())
			test.change(&r)
			if _, err := r.Run(t.Context(), snapshot("a"), p.Options{Target: "layout"}); err == nil {
				t.Fatal("invalid build succeeded")
			}
			if _, err := p.OpenRelease(r.Root, "layout"); !errors.Is(err, p.ErrUnpublished) {
				t.Fatal(err)
			}
		})
	}
}

func TestSDKParallelAndSingleWriter(t *testing.T) {
	r := library(t.TempDir())
	ready := make(chan bool, 2)
	release := make(chan bool)
	for i := range 2 {
		f := r.Definitions[i].Build
		r.Definitions[i].Build = func(ctx context.Context, in p.Input) (p.Files, error) {
			ready <- true
			select {
			case <-release:
				return f(ctx, in)
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := r.Run(ctx, snapshot("a"), p.Options{Target: "layout", Workers: 2}); done <- err }()
	for range 2 {
		select {
		case <-ready:
		case <-ctx.Done():
			t.Fatal("independent nodes did not overlap")
		}
	}
	if _, err := library(r.Root).Run(ctx, snapshot("b"), p.Options{Target: "layout"}); err == nil {
		t.Fatal("concurrent writer")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSDKGeneratorPinAndCorruptCheckpoint(t *testing.T) {
	r := library(t.TempDir())
	r.Definitions[1].Model = "model-v1"
	r.Definitions[1].Build = func(ctx context.Context, in p.Input) (p.Files, error) {
		raw, err := in.Generate(ctx, in.Values["text"], nil)
		return p.Files{"text.md": string(raw)}, err
	}
	var calls atomic.Int32
	r.Generate = func(_ context.Context, model, prompt string, _ json.RawMessage) (json.RawMessage, error) {
		calls.Add(1)
		return []byte(prompt), nil
	}
	o := p.Options{Target: "layout"}
	r.Guard = func() (io.Closer, error) { return nil, context.Canceled }
	if _, err := r.Run(t.Context(), snapshot("123"), o); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	file := filepath.Join(r.Root, "projections/runtime/layout/cache/node-text.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, []byte(strings.ReplaceAll(string(raw), "123", "999")), 0600); err != nil {
		t.Fatal(err)
	}
	r.Guard = nil
	if _, err := r.Run(t.Context(), snapshot("123"), o); err != nil || calls.Load() != 2 {
		t.Fatal(err, calls.Load())
	}
	r.Generate = nil
	if _, err := r.Run(t.Context(), snapshot("123"), o); err != nil {
		t.Fatal("cache should not require model", err)
	}
	r.Definitions[1].Model = "model-v2"
	if _, err := r.Run(t.Context(), snapshot("123"), o); err == nil {
		t.Fatal("accepted old model output")
	}
}

func TestSDKReleaseIntegrityAndRepair(t *testing.T) {
	r := library(t.TempDir())
	o := p.Options{Target: "layout"}
	first, err := r.Run(t.Context(), snapshot("abc"), o)
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(r.Root, first.Directory, "text.md")
	if err := os.WriteFile(old, []byte("local edits"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := p.OpenRelease(r.Root, "layout"); err == nil {
		t.Fatal("read modified file")
	}
	if _, err := r.Run(t.Context(), snapshot("abc"), o); err == nil {
		t.Fatal("reused invalid data")
	}
	o.Rebuild = true
	fixed, err := r.Run(t.Context(), snapshot("abc"), o)
	if err != nil || first.Directory == fixed.Directory {
		t.Fatal(fixed, err)
	}
	if raw, err := os.ReadFile(old); err != nil || string(raw) != "local edits" {
		t.Fatal("overwrote user changes", err)
	}
	o.ExpectedGeneration = &first.Published.Generation
	if _, err := r.Run(t.Context(), snapshot("def"), o); err == nil {
		t.Fatal("stale writer")
	}
	name := filepath.Join(r.Root, "projections/runtime/layout/current.json")
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(strings.Replace(string(raw), "commit-abc", "commit-def", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := p.OpenRelease(r.Root, "layout"); err == nil {
		t.Fatal("corrupt pointer accepted")
	}
}

func TestSDKRejectsSymlink(t *testing.T) {
	r := library(t.TempDir())
	if err := os.Mkdir(filepath.Join(r.Root, "data"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("data", filepath.Join(r.Root, "projections")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(t.Context(), snapshot("abc"), p.Options{Target: "layout"}); err == nil {
		t.Fatal("followed symlink")
	}
	if entries, err := os.ReadDir(filepath.Join(r.Root, "data")); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

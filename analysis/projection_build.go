package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nestai-tools/genesis/internal/generation"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
)

// BuildNamedProjection keeps recipes and builtins on the same publication
// path. Unpinned shared recipes must be explicitly installed before use.
func BuildNamedProjection(ctx context.Context, root string, opt projection.Options, backend string, settings Settings, generate Generate) (projection.Report, error) {
	switch opt.Target {
	case "catalog", "relations", "knowledge":
		return BuildProjections(ctx, root, projection.Runtime{Definitions: BuiltinProjections()}, opt, backend)
	}
	l, err := loadLibrary(root, true)
	if err != nil {
		return projection.Report{}, err
	}
	b, ok := l.selected[opt.Target]
	if !ok {
		dir, err := workspaceRecipe(root, opt.Target)
		if err != nil {
			return projection.Report{}, err
		}
		if dir != "" {
			if backend != "" && backend != "none" {
				return projection.Report{}, errors.New("workspace file recipes only support --backend none")
			}
			return PublishProject(ctx, root, dir, opt)
		}
		if localProjectName(opt.Target) {
			if _, err := os.Stat(filepath.Join(root, "projections", opt.Target, "go.mod")); err == nil {
				return projection.Report{}, fmt.Errorf("run the trusted SDK application in projections/%s to publish it", opt.Target)
			}
		}
		return projection.Report{}, fmt.Errorf("unknown local projection %q, run genesis project use first", opt.Target)
	}
	return buildRecipe(ctx, root, b, opt, backend, settings, generate)
}
func buildRecipe(ctx context.Context, root string, b projection.Bundle, opt projection.Options, backend string, settings Settings, generate Generate) (projection.Report, error) {
	model := strings.Join([]string{settings.Provider, settings.Model, settings.Effort, settings.Language}, "/")
	defs, err := b.Compile(model)
	if err != nil {
		return projection.Report{}, err
	}
	r := projection.Runtime{Definitions: defs}
	if usesAI(defs) && !opt.Plan && generate == nil {
		return projection.Report{}, errors.New("projection uses AI, supply a generator or project build --ai")
	}
	if generate != nil {
		r.Generate = func(ctx context.Context, _ string, prompt string, schema json.RawMessage) (json.RawMessage, error) {
			if err := checkpoint(ctx); err != nil {
				return nil, err
			}
			batch := generation.Rows(ctx)
			w := workload{stage: "projection.enrich", model: settings.Model, units: batch.Rows, managed: batch.Rows > 1}
			if batch.Rows > 0 {
				w.expected = 300 + batch.Rows*(50+batch.Fields*150)
			}
			return generate(ctx, Task{work: w, Prompt: "Answer in " + settings.Language + ".\n" + prompt, Schema: schema})
		}
	}
	return buildProjections(ctx, root, r, opt, backend, &b, "")
}

// Automatic execution only considers installed recipes. Adding a file to a
// library never changes a running project or authorizes sending its data.
func automaticSteps(root string, dir *os.Root, lock *workspace.RevisionLock) ([]Step, error) {
	l, err := loadLibrary(root, true)
	if err != nil {
		return nil, err
	}
	var steps []Step
	var head string
	for _, e := range l.entries {
		if !e.Auto || e.UsesAI && !e.AutoAI {
			continue
		}
		b := l.bundles[e.Ref]
		id := b.Root().ID
		if head == "" {
			head, err = lock.Head()
			if err != nil {
				return nil, err
			}
		}
		pub, err := projection.ReadRelease(dir, id)
		if err != nil && !errors.Is(err, projection.ErrUnpublished) {
			return nil, err
		}
		// A release bound to a service stays untouched until an explicit
		// project build. Processing must neither contact the service nor
		// silently detach the previously published generation from it.
		if len(pub.Adapters) != 0 {
			continue
		}
		defs, _ := b.Compile("")
		if pub.Commit != head || pub.Steps[id].Definition.Config != defs[len(defs)-1].Config {
			steps = append(steps, Step{Action: "project.build", ID: id, Change: b.SHA})
		}
	}
	return steps, nil
}

func buildLocalRecipe(ctx context.Context, root string, b projection.Bundle, opt projection.Options, settings Settings, generate Generate) (projection.Report, error) {
	backend, generation, err := PublishedAdapters(root, opt.Target)
	if err != nil {
		return projection.Report{}, err
	}
	if backend != "" {
		return projection.Report{}, errors.New("projection adapters changed, replan")
	}
	opt.ExpectedGeneration = &generation
	return buildRecipe(ctx, root, b, opt, "none", settings, generate)
}

func runAutomatic(ctx context.Context, root string, s Step, opt WorkflowOptions, generate Generate) (projection.Report, error) {
	l, err := loadLibrary(root, true)
	if err != nil {
		return projection.Report{}, err
	}
	b, ok := l.selected[s.ID]
	if !ok || b.SHA != s.Change || !b.Root().Auto {
		return projection.Report{}, errors.New("projection plan changed, replan")
	}
	defs, _ := b.Compile("")
	if usesAI(defs) && (!hasAIGrant(root, b) || generate == nil) {
		return projection.Report{}, errors.New("automatic AI projection needs a provider and local permission with project use --allow-ai")
	}
	return buildLocalRecipe(ctx, root, b, projection.Options{Target: s.ID, Workers: opt.Workers}, opt.Settings, generate)
}

// Standalone knowledge commands refresh local, deterministic recipes. AI
// work remains visible in the process queue for its dedicated provider.
func RefreshRecipes(ctx context.Context, root string) error {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	lock, err := workspace.LockKnowledge(root)
	if err != nil {
		return err
	}
	steps, err := automaticSteps(root, dir, lock)
	lock.Close()
	if err != nil {
		return err
	}
	if len(steps) == 0 {
		return nil
	}
	l, err := loadLibrary(root, true)
	if err != nil {
		return err
	}
	for _, s := range steps {
		b, ok := l.selected[s.ID]
		if !ok || b.SHA != s.Change {
			return errors.New("projection changed during refresh")
		}
		defs, _ := b.Compile("")
		if usesAI(defs) {
			continue
		}
		if _, err := buildLocalRecipe(ctx, root, b, projection.Options{Target: s.ID}, Settings{}, nil); err != nil {
			return fmt.Errorf("change saved, refresh projection %s: %w", s.ID, err)
		}
	}
	return nil
}

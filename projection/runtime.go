package projection

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
)

type result struct {
	step   Step
	files  Files
	action string
	err    error
}

// Run executes independent definitions concurrently in topological layers.
// A checkpoint is durable before downstream work starts. A failed stage
// leaves current.json untouched, including all its external generation IDs.
func (r Runtime) Run(ctx context.Context, s Snapshot, o Options) (Report, error) {
	report := Report{Head: s.Commit, Target: o.Target, Actions: map[string]string{}}
	if s.Commit == "" || s.ID == "" || !validID.MatchString(o.Target) {
		return report, errors.New("projection requires a target, snapshot and commit")
	}
	if o.Workers == 0 {
		o.Workers = 4
	}
	if o.Workers < 1 || o.Workers > 32 {
		return report, errors.New("workers must be 1..32")
	}
	defs, layers, err := r.schedule(o.Target)
	if err != nil {
		return report, err
	}
	if err = ctx.Err(); err != nil {
		return report, err
	}
	dir, err := os.OpenRoot(r.Root)
	if err != nil {
		return report, err
	}
	defer dir.Close()
	if !o.Plan {
		lock, err := lockStore(dir, o.Target)
		if err != nil {
			return report, err
		}
		defer lock.Close()
	}
	prev, err := openRelease(dir, o.Target, !o.Rebuild)
	if err != nil && !errors.Is(err, ErrUnpublished) {
		return report, err
	}
	if o.ExpectedGeneration != nil && prev.Generation != *o.ExpectedGeneration {
		return report, errors.New("published generation changed, retry the build")
	}
	if prev.Generation != "" {
		report.Published = &prev.Release
		report.Directory = prev.Directory()
	}
	next := Release{Schema: releaseSchema, Target: o.Target, Generation: uuid.NewString(), Commit: s.Commit, Snapshot: s.ID, Steps: map[string]Step{}, Adapters: map[string]Receipt{}}
	base := storage + o.Target + "/"
	files := Files{}
	results := map[string]result{}
	// A checkpoint is scoped to its exact attempt, unlike content reuse from
	// a validated previous release (which may cross input commits).
	attempt := fingerprint([]any{releaseSchema, o.Target, s.Commit, s.ID, prev.Generation, o.Rebuild})
	for _, ids := range layers {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		work := make([]result, len(ids))
		var wg sync.WaitGroup
		for i := range min(o.Workers, len(ids)) {
			wg.Go(func() {
				for j := i; j < len(ids); j += o.Workers {
					id := ids[j]
					work[j] = r.compute(ctx, dir, defs[id], s, o, prev, results, attempt)
				}
			})
		}
		wg.Wait()
		for i, id := range ids {
			res := work[i]
			if res.err != nil {
				return report, fmt.Errorf("%s: %w", id, res.err)
			}
			results[id] = res
			report.Order = append(report.Order, id)
			report.Actions[id] = res.action
			next.Steps[id] = res.step
			maps.Copy(files, res.files)
		}
	}
	for _, a := range r.Materializers {
		name := "adapter:" + a.ID
		report.Order = append(report.Order, name)
		if o.Plan {
			report.Actions[name] = "verify-or-prepare"
			continue
		}
		key := fingerprint([]any{a.ID, a.Version, a.Key, next.Snapshot, next.Steps})
		rec, action, err := materialize(ctx, dir, base+"cache/adapter-"+a.ID+".json", a, prev.Adapters[a.ID], attempt, key, files, o.Rebuild)
		if err != nil {
			return report, fmt.Errorf("%s: %w", name, err)
		}
		next.Adapters[a.ID] = rec
		report.Actions[name] = action
	}
	if o.Plan {
		report.Status = "plan"
		return report, nil
	}
	if err := ctx.Err(); err != nil {
		return report, err
	}
	identical := !o.Rebuild && prev.Commit == next.Commit && prev.Snapshot == next.Snapshot && fingerprint(prev.Steps) == fingerprint(next.Steps) && fingerprint(prev.Adapters) == fingerprint(next.Adapters)
	if !identical {
		if err := stageFiles(dir, next, files); err != nil {
			return report, err
		}
	}
	// Required adapters must all be readable immediately before activation.
	for _, a := range r.Materializers {
		if err := a.Validate(ctx, next.Adapters[a.ID].Data); err != nil {
			return report, fmt.Errorf("final validation of %s: %w", a.ID, err)
		}
	}
	if r.Guard != nil {
		lease, err := r.Guard()
		if err != nil {
			return report, err
		}
		if lease != nil {
			defer lease.Close()
		}
	}
	if err := ctx.Err(); err != nil {
		return report, err
	}
	if identical {
		report.Status = "current"
		return report, nil
	}
	next.Checksum = fingerprint(next)
	raw, err := json.Marshal(next)
	if err != nil {
		return report, err
	}
	if err = writeAtomic(dir, base+"current.json", append(raw, '\n')); err != nil {
		return report, err
	}
	report.Status = "published"
	report.Published = &next
	report.Directory = next.Directory()
	return report, nil
}

func (r Runtime) compute(ctx context.Context, dir *os.Root, d Definition, s Snapshot, o Options, prev Published, done map[string]result, attempt string) (out result) {
	if err := ctx.Err(); err != nil {
		return result{err: err}
	}
	step := Step{Definition: d.Descriptor, Inputs: map[string]string{}, Upstream: map[string]string{}, Outputs: map[string]string{}}
	input := Input{Values: map[string]string{}, Dependencies: map[string]Files{}}
	for _, k := range d.Inputs {
		value, ok := s.Values[k]
		if !ok {
			return result{err: fmt.Errorf("missing selector %q", k)}
		}
		input.Values[k] = value
		step.Inputs[k] = Hash([]byte(value))
	}
	unresolved := false
	for _, dep := range d.Depends {
		up := done[dep]
		if up.files == nil {
			unresolved = true
		}
		input.Dependencies[dep] = up.files
		step.Upstream[dep] = fingerprint(up.step.Outputs)
	}
	if d.Model != "" && r.Generate != nil {
		input.Generate = func(ctx context.Context, prompt string, schema json.RawMessage) (json.RawMessage, error) {
			return r.Generate(ctx, d.Model, prompt, schema)
		}
	}
	old := prev.Steps[d.ID]
	compatible := fingerprint(step.Definition) == fingerprint(old.Definition)
	unchanged := compatible && !unresolved && maps.Equal(step.Inputs, old.Inputs) && maps.Equal(step.Upstream, old.Upstream)
	previous := Files{}
	for p := range old.Outputs {
		previous[p] = prev.Files[p]
	}
	cache := storage + o.Target + "/cache/node-" + d.ID + ".json"
	key := fingerprint([]any{attempt, step})
	var cached checkpoint
	if !unchanged || o.Rebuild {
		cached = restore(dir, cache, key)
	}
	switch {
	case unchanged && !o.Rebuild:
		out.action = "reuse"
		out.files = previous
	case cached.Files != nil && !unresolved:
		out.action = "resume"
		out.files = cached.Files
	case unresolved && o.Plan:
		out.action = "depends"
	case compatible && !o.Rebuild && d.ApplyDelta != nil:
		out.action = "delta"
	default:
		out.action = "build"
	}
	if o.Plan {
		out.step = old
		return out
	}
	if out.files == nil {
		if d.Model != "" && input.Generate == nil {
			return result{err: fmt.Errorf("host must supply a generator for %q", d.Model)}
		}
		if out.action == "delta" {
			out.files, out.err = d.ApplyDelta(ctx, input.clone(), Previous{old, previous})
			if errors.Is(out.err, ErrRebuild) {
				out.action = "build"
			}
		}
		if out.action == "build" {
			out.files, out.err = d.Build(ctx, input.clone())
		}
		if out.err != nil {
			return out
		}
	}
	for name, data := range out.files {
		step.Outputs[name] = Hash([]byte(data))
	}
	out.step = step
	if err := step.check(out.files); err != nil {
		return result{err: err}
	}
	// Validation runs even on cache hits and must never bill a second model call.
	input.Generate = nil
	if err := d.Validate(ctx, input.clone(), maps.Clone(out.files)); err != nil {
		return result{err: fmt.Errorf("validation: %w", err)}
	}
	if out.action == "build" || out.action == "delta" {
		out.err = save(dir, cache, checkpoint{Key: key, Files: out.files})
	}
	return out
}

func materialize(ctx context.Context, dir *os.Root, name string, a Materializer, old Receipt, attempt, key string, files Files, rebuild bool) (Receipt, string, error) {
	if err := ctx.Err(); err != nil {
		return Receipt{}, "", err
	}
	if !rebuild && old.Key == key && a.Validate(ctx, old.Data) == nil {
		return old, "reuse", nil
	}
	checkpointKey := fingerprint([]string{attempt, key})
	c := restore(dir, name, checkpointKey)
	if c.Receipt != nil && c.Receipt.Key == key && a.Validate(ctx, c.Receipt.Data) == nil {
		return *c.Receipt, "resume", nil
	}
	if err := ctx.Err(); err != nil {
		return Receipt{}, "", err
	}
	data, err := a.Prepare(ctx, maps.Clone(files))
	if err != nil {
		return Receipt{}, "", err
	}
	rec := Receipt{Key: key, Data: slices.Clone(data)}
	if !json.Valid(data) {
		err = errors.New("invalid adapter receipt")
	} else {
		err = a.Validate(ctx, data)
	}
	if err == nil {
		err = save(dir, name, checkpoint{Key: checkpointKey, Receipt: &rec})
	}
	if err != nil {
		clean, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return Receipt{}, "", errors.Join(err, a.Discard(clean, data))
	}
	return rec, "prepare", nil
}

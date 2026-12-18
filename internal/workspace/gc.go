package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/projection"
)

// Only projection adapters implement this interface. The collector has no
// operation capable of deleting a directory, a Git object or an AI answer.
type ProjectionStore interface {
	Inventory(context.Context) ([]ProjectionUsage, error)
	Retire(context.Context, ProjectionUsage) error
}

type ProjectionUsage struct {
	Space      string `json:"index_space"`
	Generation string `json:"generation,omitempty"`
	Nodes      int64  `json:"nodes,omitempty"`
	Entries    int64  `json:"search_entries,omitempty"`
	Unused     int64  `json:"unused_vectors,omitempty"`
	Bytes      int64  `json:"estimated_bytes,omitempty"`
}

type Garbage struct {
	ProjectionUsage
	Reason   string    `json:"reason"`
	Since    time.Time `json:"since,omitzero"`
	Eligible bool      `json:"eligible"`
	Removed  bool      `json:"removed"`
}

type GCReport struct {
	Apply    bool      `json:"apply"`
	Orphans  int       `json:"orphaned_spaces"`
	Retained int       `json:"live_generations"`
	Eligible int       `json:"eligible"`
	Removed  int       `json:"removed"`
	Unused   int64     `json:"unused_vectors"`
	Bytes    int64     `json:"estimated_reclaimable_bytes"`
	Items    []Garbage `json:"items"`
}

func Collect(ctx context.Context, store ProjectionStore, apply bool) (GCReport, error) {
	out := GCReport{Apply: apply, Items: []Garbage{}}
	if apply {
		guard, err := ProjectionGuard(true)
		if err != nil {
			return out, err
		}
		defer guard.Close()
	}
	path, lock, err := lockRegistry()
	if err != nil {
		return out, err
	}
	defer lock.Close()
	entries, err := readRegistry(path)
	if err != nil {
		return out, err
	}
	usage, err := store.Inventory(ctx)
	if err != nil {
		return out, err
	}
	now := time.Now().UTC()
	spaces := map[string][]registryEntry{}
	for _, e := range entries.records() {
		e.observe(now, false)
		entries.put(e)
		key := e.Space
		if key == "" {
			key = legacySpace(e.Path)
		}
		spaces[key] = append(spaces[key], e)
	}

	slices.SortFunc(usage, func(a, b ProjectionUsage) int {
		return strings.Compare(a.Space+"/"+a.Generation, b.Space+"/"+b.Generation)
	})
	orphans := map[string]bool{}
	unused := map[string]time.Time{}
	for _, v := range usage {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		refs := spaces[v.Space]
		reason, since, grace := retention(v, refs, now)
		if reason == "LIVE" {
			out.Retained++
			continue
		}
		if reason == "ORPHANED" {
			orphans[v.Space] = true
		}
		key := v.Space + "/" + v.Generation
		item := Garbage{ProjectionUsage: v, Reason: reason}
		if grace > 0 {
			if since.IsZero() {
				since = entries.Unused[key]
				if since.IsZero() {
					since = now
				}
			}
			unused[key] = since
			item.Since = since
			item.Eligible = now.Sub(since) >= grace
		}
		if item.Eligible {
			out.Eligible++
			out.Bytes += item.Bytes
		}
		out.Unused += item.Unused
		out.Items = append(out.Items, item)
	}
	out.Orphans = len(orphans)
	entries.Unused = unused
	// Persist first observations even during a report. Retention starts
	// when absence was observed, never from an old index creation date.
	if err := writeJSON(path, entries); err != nil {
		return out, err
	}
	if apply {
		for i, item := range out.Items {
			if !item.Eligible {
				continue
			}
			// A missing mount may have reappeared during the database scan.
			for _, e := range spaces[item.Space] {
				before := e.RegisteredWorkspace
				e.observe(now, false)
				if before != e.RegisteredWorkspace {
					return out, fmt.Errorf("workspace state changed at %s; rerun gc", e.Path)
				}
			}
			if err := store.Retire(ctx, item.ProjectionUsage); err != nil {
				return out, err
			}
			out.Items[i].Removed = true
			out.Removed++
			delete(entries.Unused, item.Space+"/"+item.Generation)
		}
		if out.Removed > 0 {
			err = writeJSON(path, entries)
		}
	}
	return out, err
}

func retention(v ProjectionUsage, refs []registryEntry, now time.Time) (string, time.Time, time.Duration) {
	var zero time.Time
	if len(refs) == 0 {
		return "ORPHANED", zero, 0
	}
	if v.Space == "" || (v.Generation != "" && !validUUID(v.Generation)) || (v.Generation == "" && v.Unused <= 0) {
		return "CONFLICT", zero, 0
	}
	var missing time.Time
	for _, e := range refs {
		if e.InstanceID == "" || e.Status == "CONFLICT" {
			return "CONFLICT", zero, 0
		}
		if e.Status == "MISSING" {
			// An unavailable instance may still own the only receipt.
			if e.MissingSince.After(missing) {
				missing = e.MissingSince
			}
			continue
		}
		if e.Generation == v.Generation && v.Generation != "" {
			return "LIVE", zero, 0
		}
		if v.Generation != "" {
			pinned, err := releasePinned(e.Path, v.Space, v.Generation)
			if err != nil {
				return "CONFLICT", zero, 0
			}
			if pinned {
				return "LIVE", zero, 0
			}
		}
		if e.Status == "PROCESSING" || processing(e.Path, now) {
			return "PROCESSING", zero, 0
		}
		if _, err := os.Stat(e.Path); err != nil {
			return "UNAVAILABLE", zero, 0
		}
	}
	if !missing.IsZero() {
		return "MISSING", missing, 30 * 24 * time.Hour
	}
	if v.Generation == "" {
		return "UNUSED_VECTORS", zero, 24 * time.Hour
	}
	return "OBSOLETE", zero, 24 * time.Hour
}

// Published SDK generations have independent database receipts. GC holds
// the exclusive projection guard so none can be switched during deletion.
func releasePinned(root, space, generation string) (bool, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return false, err
	}
	defer dir.Close()
	entries, err := dir.Open("projections/runtime")
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer entries.Close()
	names, err := entries.ReadDir(-1)
	if err != nil {
		return false, err
	}
	for _, name := range names {
		if !name.IsDir() {
			continue
		}
		s, err := projection.ReadRelease(dir, name.Name())
		if err == projection.ErrUnpublished {
			continue
		}
		if err != nil {
			return false, err
		}
		for _, id := range []string{"neo4j", "pgvector"} {
			a, ok := s.Adapters[id]
			if !ok {
				continue
			}
			var ref receiptInfo
			if json.Unmarshal(a.Data, &ref) != nil || ref.Space == "" || !validUUID(ref.Generation) {
				return false, fmt.Errorf("invalid %s receipt", id)
			}
			if ref.Space == space && ref.Generation == generation {
				return true, nil
			}
		}
	}
	return false, nil
}

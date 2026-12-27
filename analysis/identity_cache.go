package analysis

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

// Cache one first-pass choice independently of batch boundaries and
// unrelated edits to the catalog. Review the dependency graph on every run.
type identityMemo struct {
	Choice   Decision `json:"choice"`
	Checksum string   `json:"checksum"`
}

func (policy reviewPolicy) identityKey(part DecisionLog, links map[string][]relation) string {
	relevant := map[string][]relation{}
	for id := range part.Profiles {
		if len(links[id]) != 0 {
			relevant[id] = links[id]
		}
	}
	values := []any{policy.key, part.Matches, part.Profiles, relevant}
	if len(policy.neighbors) > 0 {
		hints := map[string][]string{}
		for id := range part.Profiles {
			hints[id] = policy.neighbors[id]
		}
		values = append(values, hints)
	}
	raw, _ := wire.Marshal(values)
	return digest(raw)
}

func memoDigest(key string, choice Decision) string {
	raw, _ := wire.Marshal(choice)
	return digest(append([]byte(key), raw...))
}

func memoChoice(dir *os.Root, key string, part DecisionLog) (Decision, bool) {
	var saved identityMemo
	raw, err := wire.Read(dir, ".genesis/analysis/"+key+".identity")
	if err != nil || wire.Decode(raw, &saved) != nil || memoDigest(key, saved.Choice) != saved.Checksum {
		return Decision{}, false
	}
	raw, _ = wire.Marshal(map[string]any{"decisions": []Decision{saved.Choice}})
	_, err = part.validateChoices(raw)
	return saved.Choice, err == nil
}

func saveMemo(dir *os.Root, key string, c Decision) {
	raw, _ := wire.Marshal(identityMemo{c, memoDigest(key, c)})
	// The normal batch checkpoint remains authoritative on write failure.
	_ = workspace.Publish(dir, ".genesis/analysis/"+key+".identity", raw, false)
}

// Inspect old batch boundaries before repacking pending identities. A saved
// full-UUID answer must match the original ticket and pass current rules.
func (r Review) legacyChoices(dir *os.Root, settings Settings, plan identityPlan, pending []string) (map[string]Decision, error) {
	want := map[string]bool{}
	for _, id := range pending {
		want[id] = true
	}
	found := map[string]Decision{}
	for batch := range slices.Chunk(plan.ids, reviewBatchSize) {
		if !slices.ContainsFunc(batch, func(id string) bool { return want[id] }) {
			continue
		}
		part := r.part(batch, plan.all)
		old := r.Task
		if len(plan.ids) > reviewBatchSize {
			var err error
			old, err = part.task(settings, r.Task.Ticket)
			if err != nil {
				return nil, err
			}
		}
		filtered, older, err := part.typedTask(old, settings)
		if err != nil {
			return nil, err
		}
		for _, ticket := range append([]string{filtered.Ticket}, older...) {
			raw, err := wire.Read(dir, ".genesis/analysis/"+ticket+".gfb")
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			cs, err := part.validateChoices(raw)
			if err != nil || len(cs) != len(batch) {
				return nil, fmt.Errorf("invalid cached identity batch")
			}
			valid := r.part(batch, plan.eligible)
			for _, c := range cs {
				if want[c.Incoming] && valid.allowed(c.Incoming, c.Target) {
					found[c.Incoming] = c
				}
			}
			break
		}
	}
	return found, nil
}

// Older constrained reviews included the rejected candidates in the full
// snapshot. Reconstruct their ticket with the exact current target list.
func (r Review) legacyRecheck(settings Settings, check mergeCheck) ([]string, error) {
	if r.Task == nil || len(r.Matches) == 0 {
		return nil, nil
	}
	id := check.original.Incoming
	var original []Match
	for _, m := range r.Matches {
		if m.Incoming == id {
			original = append(original, m)
		}
	}
	part := r.part([]string{id}, map[string][]Match{id: original})
	task, err := part.task(settings, r.Task.Ticket)
	if err != nil {
		return nil, err
	}
	prefix := "Re-evaluate this identity. A prior target would create a chained merge or collapse a relation. The only eligible targets are " + strings.Join(check.allowed, ", ") + ".\n"
	return []string{digest([]byte(task.Ticket + prefix + task.Prompt))}, nil
}

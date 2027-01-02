package analysis

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/projection"
)

// A fact may have several independent citations. Identity decisions are
// already applied by catalog, including later corrections.
type claimKey struct {
	Subject   string `json:"subject"`
	Predicate string `json:"predicate"`
	Value     string `json:"value,omitempty"`
	Target    string `json:"target,omitempty"`
}
type DeltaClaim struct {
	claimKey
	ID          string     `json:"id"`
	Label       string     `json:"label"`
	TargetLabel string     `json:"target_label,omitempty"`
	Evidence    []evidence `json:"evidence"`
}
type comparison struct {
	ID      string        `json:"document_id"`
	From    int           `json:"from"`
	To      int           `json:"to"`
	FromSHA string        `json:"from_sha256,omitempty"`
	ToSHA   string        `json:"to_sha256"`
	Before  []*DeltaClaim `json:"before"`
	After   []*DeltaClaim `json:"after"`
}

func (c comparison) key() string {
	data, _ := json.Marshal(c)
	return digest(append([]byte("genesis.knowledge-delta/v1\n"), data...))
}
func (inv *inventory) comparison(id string, from, to int) (comparison, error) {
	var c comparison
	doc := inv.current[id]
	if doc == nil {
		return c, fmt.Errorf("unknown document %q", id)
	}
	if to == 0 {
		to = doc.Revision
	}
	if from == 0 {
		from = inv.previous(id, to)
	}
	versions := inv.editions[id]
	if from < 0 || to <= from || versions[to] == "" || from > 0 && versions[from] == "" || to == doc.Revision && doc.KnowledgeRevision != to {
		return c, fmt.Errorf("expected accepted revisions in ascending order for %s (r%d to r%d), run genesis plan", id, from, to)
	}
	c = comparison{ID: id, From: from, To: to, FromSHA: versions[from], ToSHA: versions[to]}
	// A source revision number greater than one can still be the first
	// accepted knowledge revision. It has no baseline to compare against.
	if from == 0 {
		return c, nil
	}
	g := inv.graph
	sources := map[string]evidence{}
	labels := map[string]string{}
	for _, e := range g.Evidence {
		if e.DocumentID == id && (e.Revision == from && e.SourceSHA == c.FromSHA || e.Revision == to && e.SourceSHA == c.ToSHA) {
			sources[e.ID] = e
		}
	}
	for _, a := range g.Artifacts {
		labels[a.ID] = a.Label
	}
	type versionedClaim struct {
		revision int
		claimKey
	}
	seen := map[versionedClaim]*DeltaClaim{}
	add := func(key claimKey, record, source string) {
		e, ok := sources[source]
		if !ok {
			return
		}
		k := versionedClaim{e.Revision, key}
		f := seen[k]
		if f == nil {
			f = &DeltaClaim{claimKey: key, ID: record, Label: labels[key.Subject], TargetLabel: labels[key.Target]}
			if e.Revision == from {
				c.Before = append(c.Before, f)
			} else {
				c.After = append(c.After, f)
			}
			seen[k] = f
		}
		f.Evidence = append(f.Evidence, e)
	}
	for _, a := range g.Assertions {
		add(claimKey{Subject: a.Subject, Predicate: a.Predicate, Value: a.Value}, a.ID, a.Evidence)
	}
	for _, r := range g.Relations {
		add(claimKey{Subject: r.Subject, Predicate: r.Predicate, Target: r.Target}, r.ID, r.Evidence)
	}
	return c, nil
}

type comparisonJob struct {
	Mode    string        `json:"mode"`
	Left    []*DeltaClaim `json:"left"`
	Right   []*DeltaClaim `json:"right"`
	matches []matchPair
}
type matchPair struct {
	left, right  *DeltaClaim
	kind, reason string
}

func (j *comparisonJob) apply(raw []byte) error {
	var answer struct {
		Reviews []struct {
			ID      string
			Matches []struct{ Other, Kind, Reason string }
		}
	}
	if err := wire.Decode(raw, &answer); err != nil {
		return err
	}
	left, right := map[string]*DeltaClaim{}, map[string]*DeltaClaim{}
	for _, f := range j.Left {
		left[f.ID] = f
	}
	for _, f := range j.Right {
		right[f.ID] = f
	}
	var matches []matchPair
	for _, r := range answer.Reviews {
		a := left[r.ID]
		if a == nil {
			return fmt.Errorf("unknown or repeated left claim %s", r.ID)
		}
		delete(left, r.ID)
		seen := map[string]bool{}
		for _, m := range r.Matches {
			b := right[m.Other]
			if b == nil || seen[m.Other] || blank(m.Reason) || a.claimKey == b.claimKey && m.Kind != "equivalent" ||
				m.Kind != "equivalent" && m.Kind != "changed" && m.Kind != "uncertain" ||
				m.Kind == "changed" && a.Target != "" ||
				m.Kind == "equivalent" && a.Target != b.Target {
				return fmt.Errorf("invalid %s comparison for %s and %s", m.Kind, r.ID, m.Other)
			}
			seen[m.Other] = true
			matches = append(matches, matchPair{a, b, m.Kind, m.Reason})
		}
	}
	if len(left) > 0 {
		return fmt.Errorf("missing reviews for %d claims", len(left))
	}
	j.matches = matches
	return nil
}
func byKey(facts []*DeltaClaim) map[claimKey]*DeltaClaim {
	out := map[claimKey]*DeltaClaim{}
	for _, f := range facts {
		out[f.claimKey] = f
	}
	return out
}
func unmatched(left, right []*DeltaClaim) []*DeltaClaim {
	known := byKey(right)
	var out []*DeltaClaim
	for _, f := range left {
		if known[f.claimKey] == nil {
			out = append(out, f)
		}
	}
	return out
}
func (c comparison) jobs() []*comparisonJob {
	var out []*comparisonJob
	group := func(facts []*DeltaClaim) map[string][]*DeltaClaim {
		groups := map[string][]*DeltaClaim{}
		for _, f := range facts {
			k := f.Subject
			if f.Target != "" {
				k += "/relation"
			}
			groups[k] = append(groups[k], f)
		}
		return groups
	}
	removed := group(unmatched(c.Before, c.After))
	added := group(unmatched(c.After, c.Before))
	for _, k := range slices.Sorted(maps.Keys(removed)) {
		for x := range slices.Chunk(removed[k], 8) {
			for y := range slices.Chunk(added[k], 8) {
				out = append(out, &comparisonJob{Mode: "revisions", Left: x, Right: y})
			}
		}
	}
	return out
}

// Every left claim must be compared against the entire opposite set.
func (j *comparisonJob) batch(adaptive bool) workflowBatch {
	pieces := map[int][]matchPair{}
	var window func(int, int, string) workflowBatch
	window = func(lo, hi int, path string) workflowBatch {
		part := *j
		part.Left = j.Left[lo:hi:hi]
		b := workflowBatch{input: &part, adaptive: adaptive, partID: path, units: hi - lo, expected: 300 + (hi-lo)*(75+len(j.Right)*75), apply: func(raw []byte) error {
			if err := part.apply(raw); err != nil {
				return err
			}
			pieces[lo] = part.matches
			j.matches = nil
			for _, start := range slices.Sorted(maps.Keys(pieces)) {
				j.matches = append(j.matches, pieces[start]...)
			}
			return nil
		}}
		if hi-lo > 1 {
			b.split = func() (workflowBatch, workflowBatch) {
				mid := (lo + hi) / 2
				return window(lo, mid, path+"L"), window(mid, hi, path+"R")
			}
		}
		return b
	}
	return window(0, len(j.Left), "")
}
func (c comparison) estimate() int {
	tokens := 0
	for _, j := range c.jobs() {
		raw, _ := json.Marshal(j)
		tokens += projection.Tokens(string(raw))
	}
	return tokens
}

type Operation struct {
	Kind    string        `json:"kind"`
	Before  *DeltaClaim   `json:"before,omitempty"`
	After   *DeltaClaim   `json:"after,omitempty"`
	Support []*DeltaClaim `json:"other_support,omitempty"` // Read older v1 reports.
	Reason  string        `json:"reason,omitempty"`
}

func (c comparison) operations(jobs []*comparisonJob) []Operation {
	var links []matchPair
	ops := []Operation{}
	used := map[string]bool{}
	for _, job := range jobs {
		links = append(links, job.matches...)
	}
	// Never choose between incompatible pairings from separate batches.
	degree := map[string]int{}
	for _, m := range links {
		degree[m.left.ID]++
		degree[m.right.ID]++
	}
	for _, m := range links {
		kind := "AssertionChanged"
		switch {
		case degree[m.left.ID] != 1 || degree[m.right.ID] != 1 || m.kind == "uncertain":
			kind = "ReviewRequired"
		case m.kind == "equivalent":
			kind = "Reworded"
		}
		used[m.left.ID] = true
		used[m.right.ID] = true
		ops = append(ops, Operation{Kind: kind, Before: m.left, After: m.right, Reason: m.reason})
	}
	for _, f := range unmatched(c.Before, c.After) {
		if used[f.ID] {
			continue
		}
		kind := "AssertionInvalidated"
		if f.Target != "" {
			kind = "RelationRemoved"
		}
		ops = append(ops, Operation{Kind: kind, Before: f})
	}
	for _, f := range unmatched(c.After, c.Before) {
		if used[f.ID] {
			continue
		}
		kind := "AssertionAdded"
		if f.Target != "" {
			kind = "RelationCreated"
		}
		ops = append(ops, Operation{Kind: kind, After: f})
	}
	return ops
}

func (f DeltaClaim) markdown(dir *os.Root) string {
	value := f.Value
	if f.Target != "" {
		value = f.TargetLabel
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s · %s", plain(f.Label), plain(f.Predicate), plain(value))
	for _, e := range f.Evidence {
		fmt.Fprintf(&b, " [%s r%d](../../evidence/%s%s)", plain(e.DocumentID), e.Revision, e.ID, evidenceFormat(dir, e.ID).ext())
	}
	return b.String()
}

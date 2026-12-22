package analysis

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

type indexContextKey struct{}

func signals(ctx context.Context) *indexes.Signals {
	v, _ := ctx.Value(indexContextKey{}).(*indexes.Signals)
	return v
}

// Compare typed neighbor labels even when draft IDs still differ between
// documents. These hints never enlarge the list of eligible targets.
func identityNeighbors(ctx context.Context, profiles map[string]*identityProfile) map[string][]string {
	sig := signals(ctx)
	if sig == nil {
		return nil
	}
	out := map[string][]string{}
	for id := range profiles {
		var names []string
		for _, n := range sig.Neighbors[id] {
			if s := strings.TrimSpace(sig.Labels[n]); s != "" {
				names = append(names, fmt.Sprintf("%.60s / %.100s", sig.Types[n], s))
			}
		}
		if len(names) == 0 {
			continue
		}
		slices.Sort(names)
		names = slices.Compact(names)
		out[id] = names[:min(8, len(names))]
	}
	return out
}

func withIndexes(ctx context.Context, root, step string) (context.Context, error) {
	switch step {
	case "analyze.knowledge", "knowledge.review", "knowledge.discover", "knowledge.temporal", "knowledge.reconcile":
	default:
		return ctx, nil
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return ctx, err
	}
	defer dir.Close()
	s, err := readIndex(dir)
	if err != nil || s.Generation == "" || s.Format != indexes.Format || s.Head == "" || s.Head != workspace.ProjectionHead(root) {
		return ctx, err
	}
	r, err := indexes.Open(ctx, s.Backend)
	if err != nil {
		return ctx, err
	}
	defer r.Close()
	if err = r.Validate(ctx, s); err != nil {
		return ctx, fmt.Errorf("run genesis project indexes: %w", err)
	}
	m, err := r.Signals(ctx, s)
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, indexContextKey{}, m), nil
}

// Enrichment can affect retrieval order only. Source text and all addresses
// are resolved in the canonical snapshot again before a citation is allowed.
func (v *View) retrievePassages(ctx context.Context, root, question string) (string, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	state, err := readIndex(dir)
	if err != nil || state.Generation == "" {
		return "", err
	}
	if state.Accepted != v.Snapshot || state.Format != indexes.Format || state.Model != indexes.Model || state.Head != workspace.ProjectionHead(root) {
		return "stale", nil
	}
	hits, err := searchGeneration(ctx, state, question, 24, false)
	if err != nil {
		return "", err
	}
	if err := hydrate(dir, hits, false); err != nil {
		return "", err
	}
	byID := map[blockID]passage{}
	for _, blocks := range v.passages {
		for _, b := range blocks {
			byID[blockID{b.Document, b.Block}] = b
		}
	}
	for _, h := range hits {
		b, ok := byID[blockID{h.Doc, h.Block}]
		switch h.Kind {
		case "block":
			if !h.Draft && ok && b.revision == h.Revision && b.path == h.Path && b.Text == h.Text {
				b.Text = h.Text
				v.retrieved = append(v.retrieved, b)
			}
		case "section":
			if ok && b.revision == h.Revision && b.path == h.Path {
				v.retrieved = append(v.retrieved, v.passages[h.Path]...)
			}
		case "artifact":
			if state.Backend == "pgvector" {
				for _, f := range v.Rows[h.ID] {
					if c := f.Source; c != nil && !c.Archived {
						if block, ok := byID[blockID{c.DocumentID, c.Block}]; ok {
							v.retrieved = append(v.retrieved, block)
						}
					}
				}
			}
		}
	}
	return state.Backend, nil
}

func (s *source) rankedCandidates(known []artifact, text string, blocks []InputBlock) []artifact {
	if s.index == nil || len(known) <= 40 {
		return candidates(known, text)
	}
	m := s.index
	// Preserve literal matches and prefer relevant approved entities for the
	// remaining slots. Compute one query centroid per batch, not per artifact.
	center := make([]float32, indexes.Dimensions)
	for _, b := range blocks {
		for i, x := range m.Sections[indexes.Block{Doc: s.id, Number: b.ID}] {
			center[i] += x
		}
	}
	if !slices.ContainsFunc(center, func(x float32) bool { return x != 0 }) {
		return candidates(known, text)
	}
	scores := map[string]float32{}
	for _, a := range known {
		scores[a.ID] = indexes.Similarity(center, m.Artifacts[a.ID])
	}
	list := slices.Clone(known)
	slices.SortStableFunc(list, func(a, b artifact) int { return cmp.Compare(scores[a.ID], scores[b.ID]) })
	return candidates(list, text)
}

func (r *Review) semanticCandidates(m *indexes.Signals, known, incoming []artifact) {
	if m == nil || len(m.Artifacts) == 0 {
		return
	}
	matched := map[string]bool{}
	for _, item := range r.Matches {
		matched[item.Incoming] = true
	}
	for _, a := range incoming {
		if matched[a.ID] {
			continue
		}
		best := float32(.94)
		var candidate string
		for _, other := range known {
			if !strings.EqualFold(other.Type, a.Type) || a.ID == other.ID {
				continue
			}
			score := indexes.Similarity(m.Artifacts[a.ID], m.Artifacts[other.ID])
			if score > best {
				best = score
				candidate = other.ID
			}
		}
		if candidate != "" {
			r.Matches = append(r.Matches, Match{a.ID, candidate, "semantic candidate only"})
		}
	}
}

// Hints contain labels only and cannot serve as new evidence.
func nearby(m *indexes.Signals, ids map[string]string) []string {
	if m == nil {
		return nil
	}
	ranks := map[string]float32{}
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		for _, n := range m.Neighbors[id] {
			if _, already := ids[n]; already {
				continue
			}
			ranks[n] = max(ranks[n], 0.01+indexes.Similarity(m.Artifacts[id], m.Artifacts[n]))
		}
	}
	keys := slices.Sorted(maps.Keys(ranks))
	slices.SortStableFunc(keys, func(a, b string) int { return cmp.Compare(ranks[b], ranks[a]) })
	var labels []string
	for _, k := range keys[:min(6, len(keys))] {
		labels = append(labels, fmt.Sprintf("%.100s", m.Labels[k]))
	}
	return labels
}

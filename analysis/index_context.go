package analysis

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/workspace"
)

// Only labels already attached to the supplied relations are used for
// reviewing identities. No index or other document is required.
func (r Review) identityNeighbors() map[string][]string {
	out := map[string][]string{}
	include := func(id, other string) {
		profile := r.Profiles[other]
		if profile != nil && strings.TrimSpace(profile.Artifact.Label) != "" {
			out[id] = append(out[id], fmt.Sprintf("%.60s / %.100s", profile.Artifact.Type, strings.TrimSpace(profile.Artifact.Label)))
		}
	}
	for _, rel := range r.relations {
		include(rel.Subject, rel.Target)
		include(rel.Target, rel.Subject)
	}
	for id, names := range out {
		slices.Sort(names)
		names = slices.Compact(names)
		out[id] = names[:min(8, len(names))]
	}
	return out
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
	if state.Accepted != v.Snapshot || !state.Readable() || state.Head != workspace.ProjectionHead(root) {
		return "stale", nil
	}
	hits, backend, err := searchGeneration(ctx, state, question, 24, false)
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
	var expanded []passage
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
				expanded = append(expanded, v.passages[h.Path]...)
			}

		}
	}
	v.retrieved = append(v.retrieved, expanded...)
	return backend, nil
}

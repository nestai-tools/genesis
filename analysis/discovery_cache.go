package analysis

import (
	"os"
	"slices"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/skills"
)

// The batch checkpoint handles interrupted calls and fallback provenance.
// These additional entries survive repacking and unrelated catalog changes.
type comparisonCache struct {
	dir    *os.Root
	policy string
}

func openComparisonCache(root string, settings Settings) (*comparisonCache, error) {
	skill, err := skills.Instructions("genesis-discover")
	if err != nil {
		return nil, err
	}
	contract, err := schemas.Response("discovery-pack")
	if err != nil {
		return nil, err
	}
	raw, _ := wire.Marshal([]any{"comparison-v1", settings, skill, contract, discoveryGuidance})
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	return &comparisonCache{dir, digest(raw)}, nil
}

// Include original IDs and source addresses even though the provider sees
// short IDs. Inference IDs alone are snapshot-specific and regenerated
// before independent review. The ordered proposals themselves stay in scope.
func (g discoveryGroup) cacheScope() string {
	g.Proposals = slices.Clone(g.Proposals)
	for i := range g.Proposals {
		g.Proposals[i].ID = ""
	}
	type origin struct {
		Evidence evidence
		Section  string
		Block    int
	}
	var origins []origin
	for _, f := range g.Premises {
		c := f.Source
		origins = append(origins, origin{c.evidence, c.Section, c.Block})
	}
	raw, _ := wire.Marshal([]any{"discovery-v1", g, origins})
	return digest(raw)
}

type comparisonEntry struct {
	Answer   []byte `json:"answer"`
	Checksum string `json:"checksum"`
}

func (c *comparisonCache) restore(key, snapshot string, part discoveryGroup) ([]Inference, bool) {
	raw, err := wire.Read(c.dir, ".genesis/analysis/"+key+".comparison")
	var entry comparisonEntry
	if err != nil || wire.Decode(raw, &entry) != nil || digest(append([]byte(key), entry.Answer...)) != entry.Checksum {
		return nil, false
	}
	part.refs = nil
	if schemas.Validate("discovery.response", entry.Answer) != nil || part.propose(snapshot, entry.Answer) != nil {
		return nil, false
	}
	return part.Proposals, true
}

func (c *comparisonCache) save(key string, proposals []Inference) {
	items := make([]PremiseRelation, len(proposals))
	for i, p := range proposals {
		items[i] = p.PremiseRelation
	}
	answer, _ := wire.Marshal(map[string]any{"proposals": items})
	// A split can yield more proposals than one unsplit response permits.
	if schemas.Validate("discovery.response", answer) != nil {
		return
	}
	raw, _ := wire.Marshal(comparisonEntry{answer, digest(append([]byte(key), answer...))})
	_ = workspace.Publish(c.dir, ".genesis/analysis/"+key+".comparison", raw, false)
}

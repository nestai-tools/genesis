package analysis

import (
	"os"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

// A secondary index points to an ordinary validated response, never a delta.
// Prompt includes exact block IDs, text, page numbers, headings, layout,
// section summaries, known IDs, literal values and scoped vocabulary.
type revisionBatch struct {
	path     string
	revision int
	visual   bool
}

type batchReference struct {
	Revision int    `json:"revision"`
	Ticket   string `json:"ticket"`
	SHA      string `json:"sha256"`
}

func revisionKey(r run, t Task) *revisionBatch {
	identity, _ := wire.Marshal([]any{"knowledge-reuse-v1", r.DocumentID, r.Settings, r.SkillSHA, r.SchemaSHA, r.DomainSHA, digest([]byte(t.Prompt))})
	return &revisionBatch{path: ".genesis/analysis/" + digest(identity) + ".reuse", revision: r.Revision}
}

// Treat stale references, missing files and changed bytes as cache misses.
// Never use this path to bypass the current ticket's normal cache checks.
func (b *revisionBatch) previous(dir *os.Root) []byte {
	if b.revision < 2 {
		return nil
	}
	meta, err := wire.Read(dir, b.path)
	var ref batchReference
	if err != nil || wire.Decode(meta, &ref) != nil || ref.Revision < 1 || ref.Revision >= b.revision || !changeID.MatchString(ref.Ticket) {
		return nil
	}
	raw, err := wire.Read(dir, ".genesis/analysis/"+ref.Ticket+".gfb")
	if err != nil || digest(raw) != ref.SHA {
		return nil
	}
	return raw
}

func (b *revisionBatch) remember(dir *os.Root, ticket string, raw []byte) {
	if b.visual {
		return
	}
	ref, _ := wire.Marshal(batchReference{b.revision, ticket, digest(raw)})
	// An unavailable optional index must not invalidate an already saved answer.
	_ = workspace.Publish(dir, b.path, ref, false)
}

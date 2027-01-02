package analysis

import (
	"fmt"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/nestai-tools/genesis/internal/wire"
)

func loadArtifacts(dir *os.Root) ([]artifact, error) {
	return records[artifact](dir, "artifact", "artifacts")
}

const candidateLimit = 40

// Limit the context. Prefer label/alias matches, then recent candidates.
// Matching is a hint only. The model must explicitly reference an ID.
func candidates(known []artifact, text string) []artifact {
	text = strings.ToLower(text)
	selected := []artifact{}
	for _, matches := range []bool{true, false} {
		for i := len(known) - 1; i >= 0 && len(selected) < candidateLimit; i-- {
			a := known[i]
			hit := strings.Contains(text, strings.ToLower(a.Label))
			for _, alias := range a.Aliases {
				hit = hit || strings.Contains(text, strings.ToLower(alias))
			}
			if hit == matches {
				selected = append(selected, a)
			}
		}
	}
	return selected
}

type citation struct {
	Block int
	Quote string
}
type proposal struct {
	Artifacts []struct {
		Key, Type, Label, Description string
		Aliases                       []string
	}
	Mentions []struct {
		Artifact, Name string
		citation
	}
	Assertions []struct {
		Subject, Predicate, Value string
		citation
	}
	Relations []struct {
		Subject, Predicate, Target string
		citation
	}
}

func (d *delta) extend(s *source, batch []block, known []artifact, ticket string, data []byte, ids map[string]string) error {
	return d.extendWithBindings(s, batch, known, ticket, data, ids, nil)
}

// Only a private draft can defer literal matching. All type, reference,
// block and domain checks still run before writing its checkpoint.
func (d *delta) extendWithBindings(s *source, batch []block, known []artifact, ticket string, data []byte, ids map[string]string, bindings draftBindings) error {
	var p proposal
	if err := wire.Decode(data, &p); err != nil {
		return err
	}
	// Replaying the same validated task and response yields the same identifiers.
	namespace := uuid.NewSHA1(uuid.NameSpaceURL, []byte("urn:genesis:"+ticket+":"+digest(data)))
	newID := func(kind string, n int) string {
		return uuid.NewSHA1(namespace, []byte(fmt.Sprintf("%s/%d", kind, n))).String()
	}
	if ids == nil {
		ids = map[string]string{}
	}
	missing := map[string]bool{}
	for _, a := range known {
		ids[a.ID] = a.ID
	}
	for i, a := range p.Artifacts {
		if blank(a.Key) || ids[a.Key] != "" || uuid.Validate(a.Key) == nil {
			return knowledgeIssue("artifacts", i, "expected a unique, non-UUID local key")
		}
		if blank(a.Type, a.Label, a.Description) || blank(a.Aliases...) {
			return knowledgeIssue("artifacts", i, "empty type, label, description or alias")
		}
		id := newID("artifact", i)
		ids[a.Key] = id
		missing[a.Key] = true
		d.Artifacts = append(d.Artifacts, artifact{"genesis.artifact/v1", id, a.Type, a.Label, a.Aliases, a.Description})
	}
	cite := func(kind string, i int, c citation) (string, error) {
		if c.Block < batch[0].ID || c.Block > batch[len(batch)-1].ID || blank(c.Quote) {
			return "", knowledgeIssue(kind, i, "expected a nonempty quotation from a block in this batch")
		}
		if bindings != nil {
			id := newID("evidence", len(d.Evidence))
			owned := batch[c.Block-batch[0].ID]
			bindings.bind(id, kind, i, owned)
			d.Evidence = append(d.Evidence, evidence{Schema: "genesis.evidence/v1", ID: id, DocumentID: s.id, Revision: s.rev.Number, SourceSHA: s.rev.SHA256, Fragment: owned.Fragment, Start: -1, End: -1, Quote: c.Quote})
			return id, nil
		}
		b := s.blocks[c.Block-1]
		text := s.text(b)
		offset := strings.Index(text, c.Quote)
		if offset < 0 {
			return "", knowledgeIssue(kind, i, "expected a unique verbatim quote in block %d, text not found", c.Block)
		}
		if strings.LastIndex(text, c.Quote) != offset {
			return "", knowledgeIssue(kind, i, "expected a unique verbatim quote in block %d, multiple matches", c.Block)
		}
		start := b.Start + offset
		owned := batch[c.Block-batch[0].ID]
		if start < owned.Start || start+len(c.Quote) > owned.End {
			return "", knowledgeIssue(kind, i, "quote outside assigned rows in block %d", c.Block)
		}
		id := newID("evidence", len(d.Evidence))
		d.Evidence = append(d.Evidence, evidence{Schema: "genesis.evidence/v1", ID: id, DocumentID: s.id, Revision: s.rev.Number, SourceSHA: s.rev.SHA256, Fragment: b.Fragment, Start: start, End: start + len(c.Quote), Quote: c.Quote})
		return id, nil
	}
	for i, m := range p.Mentions {
		if ids[m.Artifact] == "" {
			return knowledgeIssue("mentions", i, "unknown artifact reference")
		}
		if blank(m.Name) || bindings == nil && !strings.Contains(m.Quote, m.Name) {
			return knowledgeIssue("mentions", i, "name must be a nonempty literal substring of the cited quote")
		}
		e, err := cite("mentions", i, m.citation)
		if err != nil {
			return err
		}
		delete(missing, m.Artifact)
		d.Mentions = append(d.Mentions, mention{"genesis.mention/v1", newID("mention", i), ids[m.Artifact], m.Name, e})
	}
	for i, a := range p.Artifacts {
		if missing[a.Key] {
			return knowledgeIssue("artifacts", i, "each new artifact needs a mention")
		}
	}
	for i, a := range p.Assertions {
		if ids[a.Subject] == "" {
			return knowledgeIssue("assertions", i, "unknown subject reference")
		}
		if blank(a.Predicate, a.Value) {
			return knowledgeIssue("assertions", i, "empty predicate or value")
		}
		e, err := cite("assertions", i, a.citation)
		if err != nil {
			return err
		}
		d.Assertions = append(d.Assertions, assertion{"genesis.assertion/v1", newID("assertion", i), ids[a.Subject], a.Predicate, a.Value, e})
	}
	for i, r := range p.Relations {
		if ids[r.Subject] == "" || ids[r.Target] == "" {
			return knowledgeIssue("relations", i, "unknown subject or target reference")
		}
		if blank(r.Predicate) {
			return knowledgeIssue("relations", i, "empty predicate")
		}
		e, err := cite("relations", i, r.citation)
		if err != nil {
			return err
		}
		d.Relations = append(d.Relations, relation{"genesis.relation/v1", newID("relation", i), ids[r.Subject], r.Predicate, ids[r.Target], e})
	}
	return s.domain.validateFacts(d, known)
}

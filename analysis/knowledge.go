package analysis

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/google/uuid"
)

func loadArtifacts(dir *os.Root) ([]artifact, error) {
	paths, err := fs.Glob(dir.FS(), "knowledge/artifacts/*.json")
	if err != nil {
		return nil, err
	}
	var known []artifact
	for _, path := range paths {
		data, err := dir.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var a artifact
		if err := validate("artifact", data, &a); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if path != "knowledge/artifacts/"+a.ID+".json" {
			return nil, fmt.Errorf("artifact filename does not match id in %s", path)
		}
		known = append(known, a)
	}
	return known, nil
}

// Limit the context. Prefer label/alias matches, then recent candidates.
// Matching is a hint only. The model must explicitly reference an ID.
func candidates(known []artifact, text string) []artifact {
	text = strings.ToLower(text)
	selected := []artifact{}
	for _, matches := range []bool{true, false} {
		for i := len(known) - 1; i >= 0 && len(selected) < 40; i-- {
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
	var p proposal
	if err := json.Unmarshal(data, &p); err != nil {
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
		if blank(a.Key, a.Type, a.Label, a.Description) || blank(a.Aliases...) || ids[a.Key] != "" || uuid.Validate(a.Key) == nil {
			return fmt.Errorf("invalid or duplicate local artifact key %q or empty metadata", a.Key)
		}
		id := newID("artifact", i)
		ids[a.Key] = id
		missing[a.Key] = true
		d.Artifacts = append(d.Artifacts, artifact{"genesis.artifact/v1", id, a.Type, a.Label, a.Aliases, a.Description})
	}
	cite := func(c citation) (string, error) {
		if c.Block < batch[0].ID || c.Block > batch[len(batch)-1].ID || blank(c.Quote) {
			return "", errors.New("expected a quotation from the current batch")
		}
		b := s.blocks[c.Block-1]
		text := s.text(b)
		offset := strings.Index(text, c.Quote)
		if offset < 0 || strings.LastIndex(text, c.Quote) != offset {
			return "", fmt.Errorf("expected a unique verbatim quote in block %d", c.Block)
		}
		start := b.Start + offset
		owned := batch[c.Block-batch[0].ID]
		if start < owned.Start || start+len(c.Quote) > owned.End {
			return "", fmt.Errorf("quote outside assigned rows in block %d", c.Block)
		}
		id := newID("evidence", len(d.Evidence))
		d.Evidence = append(d.Evidence, evidence{"genesis.evidence/v1", id, s.id, s.rev.Number, s.rev.SHA256, b.Fragment, start, start + len(c.Quote), c.Quote})
		return id, nil
	}
	for i, m := range p.Mentions {
		if ids[m.Artifact] == "" || blank(m.Name) || !strings.Contains(m.Quote, m.Name) {
			return fmt.Errorf("invalid mention for %q", m.Artifact)
		}
		e, err := cite(m.citation)
		if err != nil {
			return err
		}
		delete(missing, m.Artifact)
		d.Mentions = append(d.Mentions, mention{"genesis.mention/v1", newID("mention", i), ids[m.Artifact], m.Name, e})
	}
	if len(missing) > 0 {
		return errors.New("each new artifact needs a mention")
	}
	for i, a := range p.Assertions {
		if ids[a.Subject] == "" || blank(a.Predicate, a.Value) {
			return fmt.Errorf("invalid assertion about %q", a.Subject)
		}
		e, err := cite(a.citation)
		if err != nil {
			return err
		}
		d.Assertions = append(d.Assertions, assertion{"genesis.assertion/v1", newID("assertion", i), ids[a.Subject], a.Predicate, a.Value, e})
	}
	for i, r := range p.Relations {
		if ids[r.Subject] == "" || ids[r.Target] == "" || blank(r.Predicate) {
			return fmt.Errorf("invalid relation from %q to %q", r.Subject, r.Target)
		}
		e, err := cite(r.citation)
		if err != nil {
			return err
		}
		d.Relations = append(d.Relations, relation{"genesis.relation/v1", newID("relation", i), ids[r.Subject], r.Predicate, ids[r.Target], e})
	}
	return s.domain.validateFacts(d, known)
}

package analysis

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/nestai-tools/genesis/evolution"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

func (p RefinementProposal) slot() string {
	c := p.Change
	key := []any{c.Kind, c.Subject, p.Evidence[0].SourceSHA, p.Evidence[0].Revision}
	switch c.Kind {
	case "navigation":
		key = append(key, p.Evidence[0].Block)
	case "summary":
	default:
		key = append(key, normalizeQuery(c.Predicate), normalizeQuery(c.Value), c.Target)
	}
	return refinementHash(key)
}

func (p RefinementProposal) normalized() string {
	c := p.Change
	return refinementHash(p.slot(), normalizeQuery(c.Predicate), normalizeQuery(c.Value), c.Target)
}

func (p RefinementProposal) fingerprint() string {
	return refinementHash(p.normalized(), p.Anchor, p.Evidence)
}

func (p RefinementProposal) valid() bool {
	if len(p.History) == 0 || len(p.Evidence) == 0 || len(p.Evidence) != len(p.Change.Sources) || len(p.Evidence) > 2 {
		return false
	}
	return p.Change.check() == nil && p.ID == p.fingerprint()
}

func (p RefinementProposal) supported() bool {
	switch p.Change.Kind {
	case "navigation", "summary", "assertion", "relation":
		return true
	}
	return false
}

func (v *View) anchor(c Refinement) string {
	a, ok := v.ByID[c.Subject]
	if !ok {
		return ""
	}
	b := v.ByID[c.Target]
	if c.Target != "" && b.ID == "" {
		return ""
	}
	return refinementHash(a.ID, a.Label, a.Type, a.Description, b.ID, b.Label, b.Type)
}

func (v *View) blockFor(doc string, block int) (passage, bool) {
	for _, s := range v.Sections {
		if s.Document != doc {
			continue
		}
		group := v.passages[s.Path]
		if len(group) == 0 || block < group[0].Block || block > group[len(group)-1].Block {
			continue
		}
		for _, p := range group {
			if p.Block == block {
				return p, true
			}
		}
	}
	return passage{}, false
}

func refinementCitation(b passage, quote string) (Citation, error) {
	if strings.TrimSpace(quote) == "" || len(quote) > 4096 || !utf8.ValidString(quote) || strings.Count(b.Text, quote) != 1 {
		return Citation{}, errors.New("expected a unique, literal quote in the indicated block")
	}
	start := b.start + strings.Index(b.Text, quote)
	e := evidence{Schema: "genesis.evidence/v1", ID: synthesisID("refinement", b.Document, b.revision, b.sha, b.fragment, start, quote), DocumentID: b.Document, Revision: b.revision, SourceSHA: b.sha, Fragment: b.fragment, Start: start, End: start + len(quote), Quote: quote}
	return Citation{evidence: e, Block: b.Block, Section: b.Section, Path: b.path}, nil
}

func (v *View) checkEvidence(p RefinementProposal) ([]passage, error) {
	if !p.valid() || v.anchor(p.Change) != p.Anchor || p.Anchor == "" {
		return nil, errors.New("artifact or definition changed")
	}
	var blocks []passage
	for i, s := range p.Change.Sources {
		b, ok := v.blockFor(s.Document, s.Block)
		if !ok {
			return nil, errors.New("source block no longer current")
		}
		c, err := refinementCitation(b, s.Quote)
		if err != nil || c != p.Evidence[i] {
			return nil, errors.New("stale or invalid evidence")
		}
		blocks = append(blocks, b)
	}
	return blocks, nil
}

func (v *View) loadRefinements(dir *os.Root) error {
	l, _, err := readLedger(dir)
	if err != nil {
		return err
	}
	v.coreSnapshot = v.Snapshot
	v.setRefinements(l)
	return nil
}

// Leave discovery and chronology keyed by the original approved graph.
// An annotation changes public views without invalidating expensive reports.
func (v *View) setRefinements(l refinementLedgerData) {
	v.Snapshot = v.coreSnapshot
	v.annotations = nil
	latest := l.latest()
	for _, key := range slices.Sorted(maps.Keys(latest)) {
		p := latest[key].Proposal
		if p.state() != "published" || !p.supported() {
			continue
		}
		if _, err := v.checkEvidence(p); err != nil {
			continue
		}
		v.annotations = append(v.annotations, p)
		v.Snapshot = refinementHash(v.Snapshot, p.ID)
	}
}

func (v *View) refined() *View {
	v = v.withStructure()
	if len(v.annotations) == 0 {
		return v
	}
	x := *v
	x.annotations = nil
	x.Entities = slices.Clone(v.Entities)
	x.ByID = maps.Clone(v.ByID)
	x.Rows = maps.Clone(v.Rows)
	x.Sections = slices.Clone(v.Sections)
	touched := map[string]bool{}
	for _, p := range v.annotations {
		c := p.Change
		src := p.Evidence[0]
		f := Fact{ID: synthesisID("refinement", p.ID), Kind: c.Kind, Subject: c.Subject, Target: c.Target, Predicate: c.Predicate, Value: c.Value, Source: &src, Reason: c.Reason, Refinement: p.ID}
		for _, id := range []string{c.Subject, c.Target} {
			if id == "" {
				continue
			}
			if !touched[id] {
				x.Rows[id] = slices.Clone(v.Rows[id])
				touched[id] = true
			}
			n := x.ByID[id]
			if !slices.ContainsFunc(x.Rows[id], func(old Fact) bool { return old.Source.ID == src.ID }) {
				n.Counts.Evidence++
			}
			switch c.Kind {
			case "relation":
				n.Counts.Relations++
			case "assertion":
				n.Counts.Assertions++
			case "navigation", "summary":
				n.Description += " · " + c.Value
			}
			x.Rows[id] = append(x.Rows[id], f)
			x.ByID[id] = n
			for i, sec := range x.Sections {
				if sec.Path == src.Path && !slices.Contains(sec.Entities, id) {
					x.Sections[i].Entities = append(slices.Clone(sec.Entities), id)
					slices.Sort(x.Sections[i].Entities)
				}
			}
		}
	}
	for i, n := range x.Entities {
		if touched[n.ID] {
			x.Entities[i] = x.ByID[n.ID]
			slices.SortFunc(x.Rows[n.ID], compareFact)
		}
	}
	return &x
}

func (w *refinementWork) publish(ctx context.Context, p RefinementProposal, gate evolution.Gate, registry *evolution.Registry) error {
	if !gate.Allowed || !p.supported() || !p.valid() {
		return errors.New("publication not authorized")
	}
	if !w.lock.AutoCommit() {
		return errors.New("refinement publication requires workspace Git auto_commit")
	}
	if workspace.ProjectionHead(w.dir.Name()) == "" {
		return errors.New("commit workspace inputs before publishing refinements")
	}
	if p.state() == "published" {
		blocks, err := w.v.checkEvidence(p)
		if err != nil {
			return err
		}
		if err = verifyPassages(w.dir.Name(), blocks); err != nil {
			return err
		}
	}
	prior := map[string][]byte{}
	if w.previous != nil {
		expected := w.ledger.markdown()
		prior[wire.PriorName(refinementLedger, w.previous)] = w.previous
		if !wire.IsFrame(w.previous) {
			expected = bytes.Replace(expected, []byte("](ledger.gfb)"), []byte("](ledger.json)"), 1)
		}
		raw, err := w.dir.ReadFile(refinementIndex)
		if err != nil || !bytes.Equal(raw, expected) {
			return errors.New("modified refinement index, restore it before publishing")
		}
		prior[refinementIndex] = raw
	}
	w.ledger.Log = append(w.ledger.Log, refinementReceipt{p, registry, gate, evolution.Policy})
	w.ledger.SHA = refinementHash(w.ledger.Log)
	data, err := wire.Marshal(w.ledger)
	if err != nil {
		return err
	}
	files := map[string][]byte{refinementLedger: data, refinementIndex: w.ledger.markdown()}
	if err = navigation(w.dir, files); err != nil {
		return err
	}
	w.v.setRefinements(w.ledger)
	_, next, old, err := prepareViews(ctx, w.dir, w.v, false)
	if err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return publishLocal(ctx, w.dir, w.lock, fmt.Sprintf("refine: %s %s %s", p.state(), p.Change.Kind, p.ID[:12]), files, prior, workspace.ProjectionFiles{Next: next, Previous: old})
}

package analysis

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

type SchemaProof struct {
	Document  string `json:"document_id"`
	Revision  int    `json:"revision"`
	SHA       string `json:"source_sha256"`
	Structure string `json:"structure_sha256"`
	Block     int    `json:"block"`
	Quote     string `json:"quote"`
}
type SchemaDecision struct {
	Decision string   `json:"decision"`
	Target   string   `json:"target"`
	Reason   string   `json:"reason"`
	Actor    string   `json:"actor"`
	Model    Settings `json:"model"`
}
type SchemaProposal struct {
	ID         string           `json:"id"`
	Definition SchemaType       `json:"definition"`
	Reason     string           `json:"reason"`
	Proofs     []SchemaProof    `json:"proofs"`
	Model      Settings         `json:"model"`
	Base       string           `json:"base_sha256"`
	History    []SchemaDecision `json:"history"`
}

// BlockedBySize distinguishes a catalog limit from uncertainty in the
// evidence. A subsequent decision supersedes the block.
func (p SchemaProposal) BlockedBySize() bool {
	if len(p.History) == 0 {
		return false
	}
	last := p.History[len(p.History)-1]
	return last.Actor == "genesis" && last.Decision == "ambiguous" && last.Reason == schemaSizeReason
}

// SchemaSizeStats reports the current catalog size and the proposals
// whose latest decision records a size limit.
type SchemaSizeStats struct {
	Bytes            int `json:"bytes"`
	LimitBytes       int `json:"limit_bytes"`
	BlockedProposals int `json:"blocked_proposals"`
	TypeNames        int `json:"type_names"`
	Documents        int `json:"documents"`
}

func (s *SchemaState) sizeWarning() *SchemaSizeStats {
	names, docs := map[string]bool{}, map[string]bool{}
	var count int
	for _, p := range s.Proposals {
		if !p.BlockedBySize() {
			continue
		}
		count++
		names[p.Definition.Name] = true
		for _, proof := range p.Proofs {
			docs[proof.Document] = true
		}
	}
	if count == 0 {
		return nil
	}
	raw, _ := json.Marshal(s.Active)
	return &SchemaSizeStats{
		Bytes: len(raw), LimitBytes: schemaByteLimit,
		BlockedProposals: count, TypeNames: len(names), Documents: len(docs),
	}
}

type SchemaState struct {
	legacy        bool
	GlobalReviews []GlobalReview              `json:"global_reviews,omitempty"`
	Version       int                         `json:"version"`
	Hash          string                      `json:"sha256"`
	Base          SchemaBundle                `json:"base"`
	Active        SchemaBundle                `json:"active"`
	Proposals     []SchemaProposal            `json:"proposals"`
	Scanned       map[string]string           `json:"scanned"`
	Occurrences   map[string][]TypeOccurrence `json:"occurrences,omitempty"`
	Observed      map[string]bool             `json:"observed"`
	Backfill      map[string][]string         `json:"backfill"`
}
type SchemaResult struct {
	SizeWarning   *SchemaSizeStats `json:"schema_size_warning,omitempty"`
	LastGlobal    *GlobalStats     `json:"last_global,omitempty"`
	GlobalPending bool             `json:"global_pending,omitempty"`
	GlobalReviews int              `json:"global_reviews,omitempty"`
	Status        string           `json:"status"`
	Index         string           `json:"index,omitempty"`
	Version       int              `json:"version"`
	Hash          string           `json:"sha256,omitempty"`
	Types         int              `json:"types"`
	Pending       int              `json:"pending"`
	Task          *Task            `json:"task,omitempty"`
	State         *SchemaState     `json:"state,omitempty"`
}

func (s *SchemaState) result() SchemaResult {
	if s.Version == 0 {
		return SchemaResult{Status: "disabled"}
	}
	var last *GlobalStats
	if n := len(s.GlobalReviews); n > 0 {
		last = s.GlobalReviews[n-1].stats()
	}
	return SchemaResult{
		SizeWarning: s.sizeWarning(), LastGlobal: last, GlobalPending: s.needsGlobalReview(),
		GlobalReviews: len(s.GlobalReviews), Status: "complete", Index: "schemas/index.md",
		Hash: s.Hash, Version: s.Version, Types: len(s.Active.Types), Pending: len(s.pending()),
	}
}
func (s *SchemaState) pending() []SchemaProposal {
	var result []SchemaProposal
	for _, p := range s.Proposals {
		if len(p.History) == 0 {
			result = append(result, p)
		}
	}
	return result
}
func (s *SchemaState) compile() (SchemaBundle, error) {
	b := s.Base
	var err error
	// Replay each round exactly where it was applied. Later proposals may
	// extend a canonical type chosen by a previous global review.
	round := 0
	for i, p := range s.Proposals {
		if len(p.History) > 0 {
			d := p.History[len(p.History)-1]
			if d.Decision == "accept" || d.Decision == "merge" {
				b, err = b.add(p.Definition, d.Target)
				if err != nil {
					return s.Base, fmt.Errorf("proposal %s: %w", p.ID, err)
				}
			}
		}
		if round < len(s.GlobalReviews) && s.GlobalReviews[round].Through == i+1 {
			r := s.GlobalReviews[round]
			if !changeID.MatchString(r.Input) || !changeID.MatchString(r.Output) || blank(r.Summary) {
				return s.Base, errors.New("invalid global review")
			}
			for _, d := range r.Decisions {
				switch d.Status {
				case "applied":
					b, err = s.applyGlobal(b, d.SchemaOperation)
					if err != nil {
						return s.Base, fmt.Errorf("global review %d: %w", round+1, err)
					}
				case "ambiguous", "keep_separate":
				default:
					return s.Base, errors.New("invalid global review decision")
				}
			}
			round++
		}
	}
	if round != len(s.GlobalReviews) {
		return s.Base, errors.New("invalid global review order")
	}
	return b, nil
}
func readSchema(dir *os.Root) (SchemaState, error) {
	var s SchemaState
	raw, err := wire.Read(dir, "schemas/state.gfb")
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err = strictJSON(raw, &s); err != nil {
		return s, err
	}
	s.legacy = !wire.IsFrame(raw)
	if s.Version < 1 || s.Scanned == nil || s.Observed == nil || s.Backfill == nil || s.Active.fingerprint() != s.Hash {
		return s, errors.New("invalid domain schema state")
	}
	if err = s.Base.check(); err != nil {
		return s, err
	}
	if _, err := readSchemaVersion(dir, s.Hash); err != nil {
		return s, err
	}
	seen := map[string]bool{}
	for _, p := range s.Proposals {
		if seen[p.ID] || !changeID.MatchString(p.Base) || digest(schemaJSON([]any{p.Base, p.Definition})) != p.ID || len(p.Proofs) == 0 || p.Definition.check() != nil {
			return s, errors.New("invalid schema proposal")
		}
		seen[p.ID] = true
		for _, proof := range p.Proofs {
			if proof.Block < 1 || proof.Revision < 1 || blank(proof.Document, proof.Quote) || !changeID.MatchString(proof.SHA) || !changeID.MatchString(proof.Structure) {
				return s, errors.New("invalid schema evidence")
			}
		}
		for _, d := range p.History {
			if blank(d.Reason) || !slices.Contains([]string{"genesis", "manual", "ai"}, d.Actor) || !slices.Contains([]string{"accept", "merge", "reject", "ambiguous"}, d.Decision) || (d.Decision == "merge") != (d.Target != "") || d.Target != "" && !typeIdent.MatchString(d.Target) {
				return s, errors.New("invalid schema decision")
			}
		}
	}
	compiled, err := s.compile()
	if err != nil {
		return s, err
	}
	if compiled.fingerprint() != s.Hash {
		return s, errors.New("domain schema disagrees with decision history")
	}
	return s, nil
}

func readSchemaVersion(dir *os.Root, hash string) (SchemaBundle, error) {
	var b SchemaBundle
	if !changeID.MatchString(hash) {
		return b, errors.New("invalid domain schema fingerprint")
	}
	raw, err := wire.Read(dir, "schemas/versions/"+hash+".gfb")
	if err != nil {
		return b, err
	}
	if err = strictJSON(raw, &b); err != nil {
		return b, err
	}
	if b.fingerprint() != hash {
		return b, errors.New("domain schema checksum mismatch")
	}
	return b, b.check()
}

// Reviewing an extension must not invalidate an in-flight knowledge draft.
// Alias normalization happens on a copy, preserving the original proposal.
func (b SchemaBundle) checkDrafts(inv *inventory) error {
	for _, id := range slices.Sorted(maps.Keys(inv.pending)) {
		d := inv.pending[id]
		d.Artifacts = slices.Clone(d.Artifacts)
		d.Assertions = slices.Clone(d.Assertions)
		d.Relations = slices.Clone(d.Relations)
		if err := b.validateFacts(&d, inv.graph.Artifacts); err != nil {
			return fmt.Errorf("incompatible with draft %s: %w", id, err)
		}
	}
	return nil
}

func schemaJSON(v any) []byte  { raw, _ := json.MarshalIndent(v, "", "  "); return append(raw, '\n') }
func schemaFrame(v any) []byte { raw, _ := wire.Marshal(v); return raw }
func (s SchemaState) recordFormat() (func(any) []byte, string) {
	if s.legacy {
		return schemaJSON, ".json"
	}
	return schemaFrame, wire.Extension
}
func (s SchemaState) files() map[string][]byte {
	// Render the exact prior edition for ownership checks, even on the first
	// publication from an older workspace.
	render, ext := s.recordFormat()

	files := map[string][]byte{}
	if s.Version == 0 {
		return files
	}
	files["schemas/state"+ext] = render(s)
	files["schemas/profiles/base"+ext] = render(s.Base)
	var b strings.Builder
	fmt.Fprintf(&b, "# Schemat projektu · v%d\n\n[Aktywny profil](versions/%s%s) · [Historia i źródła](state%s)\n\n", s.Version, s.Hash, ext, ext)
	for _, n := range slices.Sorted(maps.Keys(s.Active.Profiles)) {
		fmt.Fprintf(&b, "- `%s`\n", n)
	}
	b.WriteString("\n## Typy i pola\n\n")
	for _, name := range slices.Sorted(maps.Keys(s.Active.Types)) {
		d := s.Active.Types[name]
		raw := render(d)
		if string(raw) != string(render(s.Base.Types[name])) {
			files["schemas/extensions/"+name+ext] = raw
			fmt.Fprintf(&b, "### [%s](extensions/%s%s)\n\n", name, name, ext)
		} else {
			fmt.Fprintf(&b, "### %s\n\n", name)
		}
		fmt.Fprintf(&b, "%s · %s", plain(d.Description), d.Profile)
		if d.Extends != "" {
			fmt.Fprintf(&b, " · dziedziczy po %s", d.Extends)
		}
		b.WriteString("\n\n")
		for _, f := range d.Fields {
			fmt.Fprintf(&b, "- `%s` (%s) — %s", f.Name, f.Kind, plain(f.Description))
			if len(f.Values) > 0 {
				fmt.Fprintf(&b, " · %s", plain(strings.Join(f.Values, ", ")))
			}
			b.WriteByte('\n')
		}
		for _, r := range d.Relations {
			fmt.Fprintf(&b, "- Relacja `%s`\n", r)
		}
		b.WriteByte('\n')
	}
	s.globalFiles(files, &b, render, ext)
	b.WriteString("## Propozycje i decyzje\n\n")
	for _, p := range s.Proposals {
		entry := p
		entry.History = nil
		files["schemas/proposals/"+p.ID+ext] = render(entry)
		status := "pending"
		if len(p.History) > 0 {
			status = p.History[len(p.History)-1].Decision
			files["schemas/decisions/"+p.ID+ext] = render(p.History)
		}
		fmt.Fprintf(&b, "### %s · %s\n\n[%s](proposals/%s%s) · %s\n\n", p.Definition.Name, status, p.ID, p.ID, ext, plain(p.Reason))
		for _, pr := range p.Proofs {
			fmt.Fprintf(&b, "- %s r%d · blok %d · %s\n", plain(pr.Document), pr.Revision, pr.Block, plain(pr.Quote))
		}
		for _, d := range p.History {
			fmt.Fprintf(&b, "- [%s · %s](decisions/%s%s) %s — %s\n", d.Actor, d.Decision, p.ID, ext, d.Target, plain(d.Reason))
		}
		b.WriteByte('\n')
	}
	files["schemas/index.md"] = []byte(b.String())
	return files
}
func (s *SchemaState) save(ctx context.Context, dir *os.Root, lock *workspace.RevisionLock, prev map[string][]byte, inv *inventory, action string, knowledge map[string][]byte) error {
	b, err := s.compile()
	if err != nil {
		return err
	}
	hash := b.fingerprint()
	if hash != s.Hash {
		if err := b.checkDrafts(inv); err != nil {
			return err
		}
		var terms []string
		for _, d := range b.Types {
			old := s.Active.Types[d.Name]
			if !reflect.DeepEqual(d, old) {
				terms = append(terms, d.Terms...)
				terms = append(terms, d.Name)
				for _, f := range d.Fields {
					terms = append(terms, strings.ReplaceAll(f.Name, "_", " "))
				}
			}
		}
		for _, doc := range inv.Documents {
			if doc.KnowledgeRevision == doc.Revision && doc.Blocks > 0 && len(terms) > 0 {
				all := append(s.Backfill[doc.ID], terms...)
				slices.Sort(all)
				s.Backfill[doc.ID] = slices.Compact(all)
			}
		}
		s.Version++
		s.Hash = hash
		s.Active = b
	}
	s.legacy = false
	files := s.files()
	files["schemas/versions/"+s.Hash+".gfb"] = schemaFrame(s.Active)
	for path, data := range files {
		if len(data) == 0 {
			return fmt.Errorf("cannot encode %s", path)
		}
	}
	for path, data := range prev {
		if strings.HasSuffix(path, ".json") {
			files[path] = data
		}
	}
	if err := lock.SaveSchemas("schema: "+action, files, prev, knowledge); err != nil {
		return err
	}
	// Initial profile configuration can precede the first document. Start the
	// projection on structure publication, then keep the schema page in sync.
	if len(knowledge) == 0 {
		if exists, err := checkDBPath(dir, markdownDB); err != nil || !exists {
			return err
		}
	}
	return updateMarkdown(ctx, dir, changedPages(files, prev), knowledge)
}

// ValidateProfiles checks names before the workspace is initialized.
func ValidateProfiles(names []string) error {
	_, err := domainBundle(names)
	return err
}

// ConfigureSchema imports data only. Reusing the same profile is idempotent.
func ConfigureSchema(ctx context.Context, root string, names []string, raw []byte) (SchemaResult, error) {
	var result SchemaResult
	if len(names) == 0 && len(raw) == 0 {
		return result, errors.New("select a profile or import a bundle")
	}
	b, err := domainBundle(names)
	if err != nil {
		return result, err
	}
	if len(raw) > 0 {
		b = SchemaBundle{}
		if len(names) > 0 || len(raw) > 1<<20 {
			return result, errors.New("invalid profile import")
		}
		if err = schemas.Validate("profile", raw); err != nil {
			return result, err
		}
		if err = strictJSON(raw, &b); err != nil {
			return result, err
		}
	}
	if err = b.check(); err != nil {
		return result, err
	}
	err = inspect(ctx, root, func(dir *os.Root, lock *workspace.RevisionLock, inv *inventory) error {
		s, err := readSchema(dir)
		if err != nil {
			return err
		}
		prev := s.files()
		if s.Version == 0 {
			s.Base = b
			s.Scanned = map[string]string{}
			s.Observed = map[string]bool{}
			s.Backfill = map[string][]string{}
		} else {
			if b.fingerprint() == s.Hash {
				result = s.result()
				return nil
			}
			if len(s.pending()) > 0 {
				return errors.New("review pending schema proposals first")
			}
			for n, h := range b.Profiles {
				if v, ok := s.Base.Profiles[n]; ok && v != h {
					return fmt.Errorf("conflicting profile %s", n)
				}
				s.Base.Profiles[n] = h
			}
			// Install new types together so references are independent of map
			// iteration order. Existing types admit only compatible extensions.
			var extensions []SchemaType
			for _, n := range slices.Sorted(maps.Keys(b.Types)) {
				d := b.Types[n]
				if old, ok := s.Base.Types[n]; ok {
					if old.Profile != d.Profile || old.Extends != d.Extends || old.Description != d.Description {
						return fmt.Errorf("incompatible base type %s", n)
					}
					extensions = append(extensions, d)
				} else {
					s.Base.Types[n] = d
				}
			}
			for _, d := range extensions {
				s.Base, err = s.Base.add(d, "")
				if err != nil {
					return err
				}
			}
			for k, v := range b.Aliases {
				if old := s.Base.Aliases[k]; old != "" && old != v {
					return fmt.Errorf("conflicting alias %s", k)
				}
				s.Base.Aliases[k] = v
			}
			for k, v := range b.PredicateAliases {
				if s.Base.PredicateAliases == nil {
					s.Base.PredicateAliases = map[string]string{}
				}
				if old := s.Base.PredicateAliases[k]; old != "" && old != v {
					return fmt.Errorf("conflicting field alias %s", k)
				}
				s.Base.PredicateAliases[k] = v
			}
			for child, rule := range b.Hierarchy {
				if s.Base.Hierarchy == nil {
					s.Base.Hierarchy = map[string]HierarchyRule{}
				}
				if old, ok := s.Base.Hierarchy[child]; ok && (old.Predicate != rule.Predicate || !slices.Equal(old.Parents, rule.Parents)) {
					return fmt.Errorf("conflicting hierarchy rule for %s", child)
				}
				s.Base.Hierarchy[child] = rule
			}
			if err = s.Base.check(); err != nil {
				return err
			}
			render, ext := s.recordFormat()
			if !bytes.Equal(render(s.Base), prev["schemas/profiles/base"+ext]) {
				s.Scanned = map[string]string{}
				s.Occurrences = nil
			}
		}
		if err = s.save(ctx, dir, lock, prev, inv, "configure profiles", nil); err != nil {
			return err
		}
		result = s.result()
		return nil
	})
	return result, err
}

func ShowSchema(root string) (SchemaResult, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return SchemaResult{}, err
	}
	defer dir.Close()
	s, err := readSchema(dir)
	if err != nil {
		return SchemaResult{}, err
	}
	r := s.result()
	r.State = &s
	return r, nil
}

func CorrectSchema(ctx context.Context, root, id, decision, reason string) (SchemaResult, error) {
	var r SchemaResult
	if !changeID.MatchString(id) || blank(reason) || !slices.Contains([]string{"accept", "reject", "ambiguous"}, decision) {
		return r, errors.New("expected proposal SHA, accept, reject or ambiguous, and a reason")
	}
	err := inspect(ctx, root, func(dir *os.Root, lock *workspace.RevisionLock, inv *inventory) error {
		s, err := readSchema(dir)
		if err != nil {
			return err
		}
		prev := s.files()
		for i, p := range s.Proposals {
			if p.ID != id {
				continue
			}
			if decision == "accept" && !currentProof(inv, p) {
				return errors.New("source changed, rediscover the proposal")
			}
			s.Proposals[i].History = append(p.History, SchemaDecision{Decision: decision, Actor: "manual", Reason: reason})
			if err = s.save(ctx, dir, lock, prev, inv, "manual review", nil); err != nil {
				return err
			}
			r = s.result()
			return nil
		}
		return errors.New("unknown schema proposal")
	})
	return r, err
}

func currentProof(inv *inventory, p SchemaProposal) bool {
	for _, proof := range p.Proofs {
		d := inv.current[proof.Document]
		if d != nil && d.Revision == proof.Revision && d.SHA == proof.SHA && d.StructureSHA == proof.Structure {
			return true
		}
	}
	return false
}

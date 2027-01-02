package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/nestai-tools/genesis/internal/workspace"
)

// Raw replies live only in .genesis/analysis. These bindings preserve table
// ownership and the exact occurrence selected by a compact value reference.
type draftBinding struct {
	owned    block
	required literal
}
type draftBindings map[string]draftBinding

func (b draftBindings) require(i int, h literal) {
	b[strconv.Itoa(i)] = draftBinding{required: h}
}
func (b draftBindings) bind(id, kind string, i int, owned block) {
	a := draftBinding{owned: owned}
	if kind == "assertions" {
		a.required = b[strconv.Itoa(i)].required
	}
	b[id] = a
}

type verificationDocument struct {
	previous string
	draft    *delta
	groups   []draftBindings
}

type VerificationProgress struct {
	Verified      int `json:"verified,omitempty"`
	Corrected     int `json:"corrected,omitempty"`
	Ambiguous     int `json:"ambiguous,omitempty"`
	Contradicted  int `json:"contradicted,omitempty"`
	Unsupported   int `json:"unsupported,omitempty"`
	LowCalls      int `json:"verify_low_calls,omitempty"`
	DecisionCalls int `json:"system_one_calls,omitempty"`
	VerifyCalls   int `json:"verify_calls,omitempty"`
	Escalations   int `json:"verification_fallback_calls,omitempty"`
	VerifyReused  int `json:"verify_reused,omitempty"`
	LocalMatches  int `json:"local_matches,omitempty"`
}

func (v *VerificationProgress) add(w VerificationProgress) {
	v.Verified += w.Verified
	v.Corrected += w.Corrected
	v.Ambiguous += w.Ambiguous
	v.Contradicted += w.Contradicted
	v.Unsupported += w.Unsupported
	v.LowCalls += w.LowCalls
	v.DecisionCalls += w.DecisionCalls
	v.VerifyCalls += w.VerifyCalls
	v.Escalations += w.Escalations
	v.VerifyReused += w.VerifyReused
	v.LocalMatches += w.LocalMatches
}

type verificationRun struct {
	documents []verificationDocument
	models    []verifyModel
}
type verifyModel struct {
	StageProvider
	role string
}

func newVerification(opt ProcessOptions, generate Generate, slots callPool, n int) (*verificationRun, error) {
	v := &verificationRun{documents: make([]verificationDocument, n)}
	first := "knowledge.verify.system-one"
	if _, ok := opt.Providers[first]; !ok {
		first = "knowledge.verify.low"
	}
	rescue := "analyze.knowledge.fallback"
	if _, ok := opt.Providers[rescue]; !ok {
		rescue = "analyze.knowledge.effort.rescue"
	}
	for _, role := range []string{first, "knowledge.verify", rescue} {
		model, ok := opt.Providers[role]
		if !ok {
			if role != "knowledge.verify" {
				continue
			}
			model = StageProvider{opt.Settings, generate}
		} else {
			if model.Generate == nil || blank(model.Settings.Model) || model.Settings.Provider != opt.Provider || model.Settings.Language != opt.Language {
				return nil, fmt.Errorf("%s requires a model with the extraction provider and language", role)
			}
			model.Generate = slots.wrap(model.Generate)
		}
		if slices.ContainsFunc(v.models, func(m verifyModel) bool { return m.Settings == model.Settings }) {
			continue
		}
		v.models = append(v.models, verifyModel{model, role})
	}
	return v, nil
}

func (v *verificationRun) run(ctx context.Context, root string, t *progressTracker, opt ProcessOptions, steps []Step, state *WorkspaceStatus, done []CompletedStep, check func() error) error {
	verify := slices.Clone(steps)
	for i := range verify {
		verify[i].Action = "knowledge.verify"
		verify[i].Tokens = 0
	}
	t.model(v.models[0].Settings)
	t.stageWithPlan(verify, state)
	return runStage(t.task(ctx, 0), t, opt, verify, check, nil, func(ctx context.Context, i int) error {
		ctx = t.task(ctx, i)
		index, err := v.documents[i].verify(ctx, root, v.models, opt.Workers)
		if err != nil {
			return fmt.Errorf("knowledge.verify %s: %w", verify[i].ID, err)
		}
		done[i] = CompletedStep{Step: verify[i], Index: index}
		reportTask(ctx, func(p *TaskProgress) { p.Finished = true })
		return nil
	})
}

func (doc *verificationDocument) verify(ctx context.Context, root string, models []verifyModel, limit int) (string, error) {
	d := doc.draft
	if d == nil {
		return "", errors.New("missing extracted document")
	}
	r := d.Run
	s, err := openSource(root, r.DocumentID)
	if err != nil {
		return "", err
	}
	defer s.dir.Close()
	if s.rev.Number != r.Revision || s.rev.SHA256 != r.SourceSHA || s.extractionSHA != r.ExtractionSHA {
		return "", errors.New("source changed before verification")
	}
	known, err := loadArtifacts(s.dir)
	if err != nil {
		return "", err
	}
	bindings := draftBindings{}
	for _, g := range doc.groups {
		maps.Copy(bindings, g)
	}
	items, err := verificationItems(s, d, known, bindings)
	if err != nil {
		return "", err
	}
	packs := verificationPacks(items)
	reportTask(ctx, func(p *TaskProgress) { p.Revision = r.Revision; p.StructureSHA = d.StructureSHA })
	reportTotal(ctx, len(packs))
	err = runBatches(ctx, len(packs), limit, 0, func(ctx context.Context, i int) (bool, error) {
		return verifyPack(ctx, s, d, packs[i], models)
	})
	if err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	clean, report := verifiedDelta(d, items)
	report.Snapshot, err = saveExtracted(s, d, bindings)
	if err != nil {
		return "", err
	}
	reportExtracted(ctx, &clean, Counts{})
	reportTask(ctx, func(p *TaskProgress) { p.Extraction.VerificationProgress.add(report.Totals) })
	lock, err := workspace.LockRevision(s.dir, s.id, s.rev, s.extractionSHA)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	schema, err := readSchema(s.dir)
	if err != nil {
		return "", err
	}
	if schema.Hash != r.DomainSHA || schema.needsReview() {
		return "", errors.New("schema changed during verification")
	}
	s.domain = schema.Active
	result := Result{Stage: "knowledge", ID: s.id, Revision: r.Revision, Batches: len(r.Batches)}
	audit, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	// The ordinary proposal validator still checks byte offsets, the frozen
	// schema and every graph edge. Only the filtered subset reaches review.
	clean.Run.Batches = verifiedBatches(d.Run.Batches, audit)
	var amend *amendment
	if doc.previous != "" {
		if err := pendingVerification(s.dir, doc.previous); err != nil {
			return "", err
		}
		amend = &amendment{Previous: doc.previous}
	}
	result, err = s.prepareProposal(&clean, result, false, amend, func(message string, files map[string][]byte) error {
		for name := range files {
			if strings.HasPrefix(name, "knowledge/changes/") && strings.HasSuffix(name, ".gfb") {
				id := strings.TrimSuffix(strings.TrimPrefix(name, "knowledge/changes/"), ".gfb")
				base := "knowledge/reviews/" + id + "/"
				files[base+"verification.json"] = audit
				files[base+"index.md"] = append(files[base+"index.md"], []byte("\n[Weryfikacja źródeł](verification.json)\n")...)
				break
			}
		}
		return publishLocal(ctx, s.dir, lock, message, files, nil, workspace.ProjectionFiles{})
	})
	return result.Index, err
}

type verifyClaim struct {
	ID          int      `json:"id"`
	Kind        string   `json:"kind"`
	Subject     string   `json:"subject"`
	Type        string   `json:"type"`
	Description string   `json:"description,omitempty"`
	Aliases     []string `json:"aliases,omitempty"`
	Name        string   `json:"name,omitempty"`
	Predicate   string   `json:"predicate,omitempty"`
	Value       string   `json:"value,omitempty"`
	Block       int      `json:"block"`
	Quote       string   `json:"quote"`
}
type verifyItem struct {
	claim    verifyClaim
	source   string
	binding  draftBinding
	evidence evidence
	decision verificationRecord
}
type verificationRecord struct {
	ID       string      `json:"record"`
	Kind     string      `json:"kind"`
	Block    int         `json:"block"`
	Status   string      `json:"status"`
	Role     string      `json:"role,omitempty"`
	Model    string      `json:"model,omitempty"`
	Ticket   string      `json:"verification_ticket,omitempty"`
	Reason   string      `json:"reason,omitempty"`
	Original verifyClaim `json:"extracted"`
	Quote    string      `json:"verified_quote,omitempty"`
	Name     string      `json:"verified_name,omitempty"`
}
type verificationReport struct {
	Snapshot  string               `json:"snapshot_sha256"`
	Document  string               `json:"document"`
	Revision  int                  `json:"revision"`
	SourceSHA string               `json:"source_sha256"`
	Totals    VerificationProgress `json:"totals"`
	Records   []verificationRecord `json:"records"`
}

func verificationItems(s *source, d *delta, known []artifact, bindings draftBindings) ([]*verifyItem, error) {
	objects := map[string]artifact{}
	for _, a := range known {
		objects[a.ID] = a
	}
	for _, a := range d.Artifacts {
		objects[a.ID] = a
	}
	evidenceByID := map[string]evidence{}
	for _, e := range d.Evidence {
		evidenceByID[e.ID] = e
	}
	var items []*verifyItem
	appendItem := func(id, eid, subject string, c verifyClaim) error {
		e := evidenceByID[eid]
		b, ok := bindings[eid]
		if !ok {
			// Sequential checkpoints from earlier versions already carry a range.
			n := s.evidenceBlock(e)
			if n == 0 {
				return errors.New("missing draft source binding")
			}
			b.owned = s.blocks[n-1]
		}
		if err := validateBinding(s, b); err != nil {
			return err
		}
		a := objects[subject]
		c.ID = len(items) + 1
		c.Block = b.owned.ID
		c.Subject = a.Label
		c.Type = a.Type
		c.Quote = e.Quote
		if c.Kind == "mention" {
			c.Description = a.Description
			c.Aliases = a.Aliases
		}
		item := &verifyItem{claim: c, binding: b, source: s.text(b.owned), evidence: e,
			decision: verificationRecord{ID: id, Kind: c.Kind, Block: c.Block, Original: c, Status: "extracted"}}
		item.prepare()
		items = append(items, item)
		return nil
	}
	for _, m := range d.Mentions {
		if err := appendItem(m.ID, m.Evidence, m.Artifact, verifyClaim{Kind: "mention", Name: m.Name}); err != nil {
			return nil, err
		}
	}
	for _, a := range d.Assertions {
		if err := appendItem(a.ID, a.Evidence, a.Subject, verifyClaim{Kind: "assertion", Predicate: a.Predicate, Value: a.Value}); err != nil {
			return nil, err
		}
	}
	for _, r := range d.Relations {
		if err := appendItem(r.ID, r.Evidence, r.Subject, verifyClaim{Kind: "relation", Predicate: r.Predicate, Value: objects[r.Target].Label}); err != nil {
			return nil, err
		}
	}
	slices.SortStableFunc(items, func(a, b *verifyItem) int {
		if a.claim.Block != b.claim.Block {
			return a.claim.Block - b.claim.Block
		}
		return a.binding.owned.Start - b.binding.owned.Start
	})
	return items, nil
}

// Filter dependencies after every pack has completed. In particular a rejected
// mention cannot leave behind a new identity, a dangling edge or orphan evidence.
func verifiedDelta(d *delta, items []*verifyItem) (delta, verificationReport) {
	byID := map[string]*verifyItem{}
	for _, it := range items {
		byID[it.decision.ID] = it
	}
	clean := delta{Schema: d.Schema, Run: d.Run, StructureSHA: d.StructureSHA, Status: d.Status, Artifacts: []artifact{}, Mentions: []mention{}, Assertions: []assertion{}, Relations: []relation{}, Evidence: []evidence{}}
	report := verificationReport{Document: d.Run.DocumentID, Revision: d.Run.Revision, SourceSHA: d.Run.SourceSHA, Records: []verificationRecord{}}
	missing := map[string]bool{}
	for _, a := range d.Artifacts {
		missing[a.ID] = true
	}
	keep := func(id string, depends ...string) bool {
		it := byID[id]
		if it.decision.Status != "verified" && it.decision.Status != "corrected" {
			return false
		}
		for _, dep := range depends {
			if missing[dep] {
				it.decision.Status = "ambiguous"
				it.decision.Reason = "unverified dependency"
				return false
			}
		}
		clean.Evidence = append(clean.Evidence, it.evidence)
		return true
	}
	for _, m := range d.Mentions {
		if keep(m.ID) {
			m.Name = byID[m.ID].decision.Name
			clean.Mentions = append(clean.Mentions, m)
			delete(missing, m.Artifact)
		}
	}
	for _, a := range d.Artifacts {
		if !missing[a.ID] {
			clean.Artifacts = append(clean.Artifacts, a)
		}
	}
	for _, a := range d.Assertions {
		if keep(a.ID, a.Subject) {
			clean.Assertions = append(clean.Assertions, a)
		}
	}
	for _, r := range d.Relations {
		if keep(r.ID, r.Subject, r.Target) {
			clean.Relations = append(clean.Relations, r)
		}
	}
	for _, it := range items {
		v := &report.Totals
		switch it.decision.Status {
		case "verified":
			v.Verified++
		case "corrected":
			v.Corrected++
		case "contradicted":
			v.Contradicted++
		case "unsupported":
			v.Unsupported++
		default:
			it.decision.Status = "ambiguous"
			v.Ambiguous++
		}
		report.Records = append(report.Records, it.decision)
	}
	return clean, report
}

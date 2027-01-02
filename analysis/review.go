package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

type Counts struct {
	Artifacts  int `json:"artifacts"`
	Mentions   int `json:"mentions"`
	Assertions int `json:"assertions"`
	Relations  int `json:"relations"`
	Evidence   int `json:"evidence"`
}

func (d *delta) counts() Counts {
	return Counts{len(d.Artifacts), len(d.Mentions), len(d.Assertions), len(d.Relations), len(d.Evidence)}
}

type Match struct {
	Incoming  string `json:"incoming"`
	Candidate string `json:"candidate"`
	Name      string `json:"name"`
}
type Review struct {
	DecisionLog
	relations []relation
	Status    string `json:"status"`
	Index     string `json:"index"`
	Audit     string `json:"audit,omitempty"`
	Counts    Counts `json:"counts"`
	Task      *Task  `json:"task,omitempty"`
}

var changeID = regexp.MustCompile("^[0-9a-f]{64}$")

func (a artifact) recordID() string  { return a.ID }
func (a mention) recordID() string   { return a.ID }
func (a relation) recordID() string  { return a.ID }
func (a assertion) recordID() string { return a.ID }
func (a evidence) recordID() string  { return a.ID }

func records[T interface{ recordID() string }](dir *os.Root, kind, folder string) ([]T, error) {
	paths, err := wire.Records(dir, "knowledge/"+folder)
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	out := make([]T, len(paths))
	read := func(i int) error {
		path := paths[i]
		data, err := wire.Read(dir, path)
		if err != nil {
			return err
		}
		if err := validate(kind, data, &out[i]); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if filepath.Base(path) != out[i].recordID()+filepath.Ext(path) {
			return fmt.Errorf("id mismatch at %s", path)
		}
		return nil
	}
	if err := readOrdered(len(paths), 256, read); err != nil {
		return nil, err
	}
	return out, nil
}

// The canonical collection and the proposal share record schemas. Only the
// proposal has a single run, document and revision.
func catalog(dir *os.Root) (delta, error) {
	var g delta
	var err error
	if g.Artifacts, err = loadArtifacts(dir); err != nil {
		return g, err
	}
	if g.Mentions, err = records[mention](dir, "mention", "mentions"); err != nil {
		return g, err
	}
	if g.Assertions, err = records[assertion](dir, "assertion", "assertions"); err != nil {
		return g, err
	}
	if g.Relations, err = records[relation](dir, "relation", "relations"); err != nil {
		return g, err
	}
	if g.Evidence, err = records[evidence](dir, "evidence", "evidence"); err != nil {
		return g, err
	}
	return g, g.references(nil)
}

func (d *delta) references(known []artifact) error {
	ids := map[string]bool{}
	add := func(id string) error {
		if ids[id] {
			return fmt.Errorf("duplicate record %s", id)
		}
		ids[id] = true
		return nil
	}
	objects := map[string]bool{}
	for _, a := range append(slices.Clone(known), d.Artifacts...) {
		if err := add(a.ID); err != nil {
			return err
		}
		objects[a.ID] = true
	}
	quotes := map[string]string{}
	for _, e := range d.Evidence {
		if err := add(e.ID); err != nil {
			return err
		}
		quotes[e.ID] = e.Quote
	}
	seen := map[string]bool{}
	for _, m := range d.Mentions {
		if err := add(m.ID); err != nil {
			return err
		}
		if !objects[m.Artifact] || !strings.Contains(quotes[m.Evidence], m.Name) {
			return fmt.Errorf("invalid mention %s", m.ID)
		}
		seen[m.Artifact] = true
	}
	if d.Status == "proposed" {
		for _, a := range d.Artifacts {
			if !seen[a.ID] {
				return fmt.Errorf("missing mention for %s", a.ID)
			}
		}
	}
	for _, a := range d.Assertions {
		if err := add(a.ID); err != nil {
			return err
		}
		if !objects[a.Subject] || quotes[a.Evidence] == "" {
			return fmt.Errorf("invalid assertion %s", a.ID)
		}
	}
	for _, r := range d.Relations {
		if err := add(r.ID); err != nil {
			return err
		}
		if !objects[r.Subject] || !objects[r.Target] || quotes[r.Evidence] == "" {
			return fmt.Errorf("invalid relation %s", r.ID)
		}
	}
	return nil
}

// Validate against the live extraction, even when a proposal was prepared
// outside this process or the user switched branches since generation.
func (s *source) checkDelta(d *delta, known []artifact) error {
	return s.validateDelta(d, known, false)
}

func (s *source) validateDelta(d *delta, known []artifact, addContext bool) error {
	st, report, err := s.readStructure()
	if err != nil {
		return err
	}
	r := d.Run
	assigned := map[int]bool{}
	for name, choice := range map[string]*extractionModel{"simple": r.Simple, "fallback": r.Fallback, "reused_from": r.ReusedFrom} {
		if choice == nil {
			continue
		}
		if choice.Provider != r.Provider || choice.Language != r.Language ||
			choice.Model == r.Model && (name != "reused_from" || choice.Effort == r.Effort) {
			return fmt.Errorf("invalid knowledge %s settings", name)
		}
		last := 0
		for _, batch := range choice.Batches {
			if batch <= last || batch > len(r.Batches) || assigned[batch] {
				return fmt.Errorf("invalid knowledge %s batch number", name)
			}
			assigned[batch] = true
			last = batch
		}
	}
	for _, profile := range r.Efforts {
		if profile.Model != r.Model || profile.Provider != r.Provider || profile.Language != r.Language || blank(profile.Effort) || profile.Effort == r.Effort || len(profile.Batches) == 0 {
			return fmt.Errorf("invalid adaptive effort profile")
		}
		last := 0
		for _, n := range profile.Batches {
			if n <= last || n > len(r.Batches) || assigned[n] {
				return fmt.Errorf("invalid adaptive batch index")
			}
			last = n
			assigned[n] = true
		}
	}
	if r.Stage != "knowledge" || r.DocumentID != s.id || r.Revision != s.rev.Number || r.SourceSHA != s.rev.SHA256 || r.ExtractionSHA != s.extractionSHA || report.StructureSHA != d.StructureSHA {
		return fmt.Errorf("proposal for %s is stale, analyze the current revision again", s.id)
	}
	for i := range d.Evidence {
		e := &d.Evidence[i]
		if e.DocumentID != s.id || e.Revision != r.Revision || e.SourceSHA != r.SourceSHA || e.Fragment < 1 || e.Fragment > len(s.fragments) {
			return fmt.Errorf("invalid evidence origin %s", e.ID)
		}
		text := s.fragments[e.Fragment-1].Text
		if e.Start < 0 || e.End <= e.Start || e.End > len(text) || text[e.Start:e.End] != e.Quote {
			return fmt.Errorf("invalid source quotation %s", e.ID)
		}
		if addContext || e.Section != "" || e.Group != "" {
			section, group := s.identityContext(st, *e)
			if addContext {
				e.Section, e.Group = section, group
			} else if e.Section != section || e.Group != group {
				return fmt.Errorf("invalid source context %s", e.ID)
			}
		}
	}
	if r.DomainSHA != "" {
		frozen, err := readSchemaVersion(s.dir, r.DomainSHA)
		if err != nil {
			return err
		}
		draft := *d
		draft.Artifacts = slices.Clone(d.Artifacts)
		draft.Assertions = slices.Clone(d.Assertions)
		draft.Relations = slices.Clone(d.Relations)
		if err = frozen.validateFacts(&draft, known); err != nil {
			return err
		}
	}
	return d.references(known)
}

func readChange(dir *os.Root, id string) (delta, error) {
	var d delta
	if !changeID.MatchString(id) {
		return d, fmt.Errorf("expected a full SHA-256 change ID")
	}
	raw, err := wire.Read(dir, "knowledge/changes/"+id+".gfb")
	if err != nil {
		return d, err
	}
	if digest(raw) != id {
		return d, fmt.Errorf("change %s failed checksum verification", id)
	}
	err = validate("delta", raw, &d)
	return d, err
}

func (s *source) propose(lock *workspace.RevisionLock, d *delta, result Result, dry bool, amendment *amendment) (Result, error) {
	return s.prepareProposal(d, result, dry, amendment, func(message string, files map[string][]byte) error {
		return publishLocal(context.Background(), s.dir, lock, message, files, nil, workspace.ProjectionFiles{})
	})
}

func (s *source) prepareProposal(d *delta, result Result, dry bool, amendment *amendment, save func(string, map[string][]byte) error) (Result, error) {
	known, err := loadArtifacts(s.dir)
	if err != nil {
		return Result{}, err
	}
	if err = s.domain.validateFacts(d, known); err != nil {
		return Result{}, err
	}
	if err = s.validateDelta(d, known, true); err != nil {
		return Result{}, err
	}
	d.compact()
	data, err := encode("delta", d)
	if err != nil {
		return Result{}, err
	}
	counts := d.counts()
	result.Knowledge = &counts
	if dry {
		result.Status = "valid"
		return result, nil
	}
	id := digest(data)
	if amendment != nil && amendment.Previous == id {
		result.Status = "proposed"
		result.Index = "knowledge/reviews/" + id + "/index.md"
		result.Path = "knowledge/changes/" + id + ".gfb"
		return result, nil
	}
	result.Status = "proposed"
	result.Path = "knowledge/changes/" + id + ".gfb"
	files := map[string][]byte{result.Path: data}
	review := newReview(id, d, known)
	result.Index = review.Index
	if status, err := closedChange(s.dir, id, nil); err != nil {
		return Result{}, err
	} else if status != "" {
		result.Status = status
		result.Index = "knowledge/index.md"
		return result, nil
	}
	preview := *d
	// Include referenced known identities without copying unrelated cards.
	used := map[string]bool{}
	for _, m := range d.Mentions {
		used[m.Artifact] = true
	}
	for _, a := range d.Assertions {
		used[a.Subject] = true
	}
	for _, r := range d.Relations {
		used[r.Subject] = true
		used[r.Target] = true
	}
	for _, m := range review.Matches {
		used[m.Candidate] = true
	}
	preview.Artifacts = slices.Clone(d.Artifacts)
	for _, a := range known {
		if used[a.ID] {
			preview.Artifacts = append(preview.Artifacts, a)
		}
	}
	if err := renderKnowledge(s.dir, files, preview, review); err != nil {
		return Result{}, err
	}
	if amendment != nil {
		amendment.Next = id
		raw, err := wire.Marshal(amendment)
		if err != nil {
			return Result{}, err
		}
		files["knowledge/superseded/"+amendment.Previous+".gfb"] = raw
		files[result.Index] = append(files[result.Index], []byte(fmt.Sprintf("\n## Historia korekty\n\n[Poprzednia propozycja](../%s/index.md) · [Zastosowane zmiany](../../superseded/%s.gfb)\n", amendment.Previous, amendment.Previous))...)
	}
	if err := navigation(s.dir, files); err != nil {
		return Result{}, err
	}
	action := "analyze"
	if amendment != nil {
		action = "revise"
	}
	return result, save(fmt.Sprintf("knowledge: %s %s r%d\n\nGenesis-Document: %s", action, s.id, s.rev.Number, s.id), files)
}

func newReview(id string, d *delta, known []artifact) Review {
	out := Review{DecisionLog: DecisionLog{Change: id, Matches: []Match{}}, Status: "proposed", Index: "knowledge/reviews/" + id + "/index.md", Counts: d.counts()}
	names := map[string][]string{}
	for i, a := range append(slices.Clone(known), d.Artifacts...) {
		seen := map[string]bool{}
		for _, n := range append([]string{a.Label}, a.Aliases...) {
			key := strings.ToLower(strings.Join(strings.Fields(n), " "))
			if i >= len(known) {
				for _, other := range names[key] {
					if other != a.ID && !seen[other] {
						out.Matches = append(out.Matches, Match{a.ID, other, n})
						seen[other] = true
					}
				}
			}
			names[key] = append(names[key], a.ID)
		}
	}
	return out
}

// ReviewChange retains the manual review and acceptance API.
func ReviewChange(ctx context.Context, root, id string, accept bool, decisions map[string]string) (Review, error) {
	return reviewLocked(ctx, root, id, ReviewOptions{}, accept, decisions)
}

type ReviewOptions struct {
	Settings
	automatic map[string]bool
	process   bool
	workers   int
	Auto      bool
	Ticket    string
	Answer    json.RawMessage
	Override  map[string]string
	Reason    string
}

// ReviewKnowledge inspects, automatically resolves, or overrides identities.
// The model runs outside the lock. Rebuild and compare the ticket on return.
func ReviewKnowledge(ctx context.Context, root, id string, opt ReviewOptions, generate Generate) (Review, error) {
	if !opt.Auto {
		if opt.Ticket != "" || len(opt.Answer) != 0 || (len(opt.Override) > 0) != (strings.TrimSpace(opt.Reason) != "") {
			return Review{}, fmt.Errorf("review requires --auto for submissions or --override and --reason together")
		}
		return reviewLocked(ctx, root, id, opt, false, nil)
	}
	if len(opt.Override) > 0 || opt.Reason != "" || (opt.Ticket == "") != (len(opt.Answer) == 0) || generate != nil && opt.Ticket != "" {
		return Review{}, fmt.Errorf("automatic review requires a model callback or a ticketed response, without overrides")
	}
	if blank(opt.Language) {
		config, err := Defaults(root)
		if err != nil {
			return Review{}, err
		}
		opt.Language = config.Language
	}
	if blank(opt.Model) {
		opt.Model = "default"
	}
	if generate == nil {
		opt.Provider = "agent"
		opt.Effort = ""
	} else if blank(opt.Provider) {
		opt.Provider = "host"
	}
	out, err := reviewLocked(ctx, root, id, opt, false, nil)
	if err != nil || generate == nil || out.Task == nil {
		return out, err
	}
	opt.workers = max(1, opt.workers)
	opt.automatic = map[string]bool{}
	return standalone(ctx, root, Step{Action: "knowledge.review"}, opt.Settings, opt.workers, generate, func(ctx context.Context, generate Generate) (Review, error) {
		opt.Ticket = out.Task.Ticket
		opt.Answer, err = out.generateChoices(ctx, root, opt, generate)
		if err != nil {
			return Review{}, err
		}
		return reviewLocked(ctx, root, id, opt, false, nil)
	})
}

func reviewLocked(ctx context.Context, root, id string, opt ReviewOptions, accept bool, decisions map[string]string) (Review, error) {
	var out Review
	if err := ctx.Err(); err != nil {
		return out, err
	}
	lock, err := workspace.LockKnowledge(root)
	if err != nil {
		return out, err
	}
	defer lock.Close()
	dir, err := os.OpenRoot(root)
	if err != nil {
		return out, err
	}
	defer dir.Close()
	d, err := readChange(dir, id)
	if err != nil {
		return out, err
	}
	status, err := closedChange(dir, id, nil)
	if err != nil {
		return out, err
	}
	out.Change, out.Status, out.Counts, out.Index = id, status, d.counts(), "knowledge/index.md"
	if status == "accepted" {
		out.DecisionLog, err = readLog(dir, id)
		if err != nil {
			return Review{}, err
		}
		if len(out.History) > 0 {
			out.Audit = "knowledge/accepted/" + id + ".md"
		}
		if len(opt.Override) > 0 {
			return overrideReview(ctx, dir, lock, out, d, opt)
		}
		g, err := catalog(dir)
		if err != nil {
			return Review{}, err
		}
		out.Counts = g.counts()
		if opt.Ticket != "" && (len(out.History) == 0 || out.History[0].Ticket != opt.Ticket) {
			return Review{}, fmt.Errorf("stale review ticket, proposal already accepted")
		}
		return out, nil
	}
	if len(opt.Override) > 0 {
		return Review{}, fmt.Errorf("only accepted changes can be overridden")
	}
	if status == "superseded" {
		if accept || opt.Auto {
			return Review{}, fmt.Errorf("proposal %s was superseded, see knowledge/index.md", id)
		}
		return out, nil
	}
	g, err := catalog(dir)
	if err != nil {
		return Review{}, err
	}
	s, err := openSource(root, d.Run.DocumentID)
	if err != nil {
		return Review{}, err
	}
	defer s.dir.Close()
	if err = s.checkDelta(&d, g.Artifacts); err != nil {
		return Review{}, err
	}
	out = newReview(id, &d, g.Artifacts)
	if opt.Auto {
		out.relations = d.Relations
	}
	out.Process = opt.process
	out.Decisions = decisions
	out.capture(g, d)
	if opt.Auto {
		snapshot, err := wire.Marshal(g)
		if err != nil {
			return Review{}, err
		}
		task, err := out.task(opt.Settings, digest(snapshot))
		if err != nil {
			return Review{}, err
		}
		if opt.Ticket == "" {
			out.Status, out.Task = "pending", task
			return out, nil
		}
		if task.Ticket != opt.Ticket {
			return Review{}, fmt.Errorf("stale review ticket, prepare again")
		}
		choices, err := out.validateChoices(opt.Answer)
		if err != nil {
			return Review{}, err
		}
		if len(choices) == len(opt.automatic) {
			out.record("automatic", choices, nil, opt.Ticket)
		} else {
			out.record("ai", choices, &opt.Settings, opt.Ticket)
		}
		out.History[0].Automatic = slices.Sorted(maps.Keys(opt.automatic))
	} else if !accept {
		return out, nil
	} else {
		out.manual()
	}
	for _, match := range out.Matches {
		if out.Decisions[match.Incoming] == "" {
			return Review{}, fmt.Errorf("missing identity decision for %s (%s), use --decisions or review --auto", match.Incoming, match.Name)
		}
	}
	if err := g.merge(d, out.Decisions); err != nil {
		return Review{}, err
	}
	paths, err := wire.Glob(dir, "knowledge/accepted/*.gfb")
	if err != nil {
		return Review{}, err
	}
	out.Sequence = len(paths) + 1
	return publishReview(ctx, dir, lock, out, d, g, nil)
}

func publishReview(ctx context.Context, dir *os.Root, lock *workspace.RevisionLock, out Review, d, g delta, previous map[string][]byte) (Review, error) {
	out.Index = "knowledge/index.md"
	out.Status = "accepted"
	out.Counts = g.counts()
	files, err := canonicalFiles(g)
	if err != nil {
		return Review{}, err
	}
	base := "knowledge/accepted/" + out.Change
	out.Audit = base + ".md"
	out.Schema = "genesis.review/v1"
	data, err := encode("review", out.DecisionLog)
	if err != nil {
		return Review{}, err
	}
	files[base+".gfb"] = data
	files[out.Audit] = out.markdown(d)
	if err = renderKnowledge(dir, files, g, out); err != nil {
		return Review{}, err
	}
	if err = navigation(dir, files); err != nil {
		return Review{}, err
	}
	// A v1 catalog can be read throughout a run. At the first approval
	// replace its materialized records atomically. Immutable proposals and
	// all historical revisions keep their original names and checksums.
	override := previous != nil
	previous, err = priorCatalog(dir, g, files, previous)
	if err != nil {
		return Review{}, err
	}
	if err = ctx.Err(); err != nil {
		return Review{}, err
	}
	action := "accept"
	if override {
		action = "override"
	}
	message := fmt.Sprintf("knowledge: %s %s r%d\n\nGenesis-Document: %s", action, d.Run.DocumentID, d.Run.Revision, d.Run.DocumentID)
	view, err := makeView(ctx, dir, g, &out.DecisionLog, edition{}, nil)
	if err != nil {
		return Review{}, err
	}
	for id := range view.Inferred {
		file := view.ByID[id].Card
		files[file] = append(files[file], inferenceMarker+view.inferenceMarkdown(id)...)
	}
	_, nextViews, priorViews, err := prepareViews(ctx, dir, view, false)
	if err != nil {
		return Review{}, err
	}
	if err = ctx.Err(); err != nil {
		return Review{}, err
	}
	if err = publishLocal(ctx, dir, lock, message, files, previous, workspace.ProjectionFiles{Next: nextViews, Previous: priorViews}); err != nil {
		return Review{}, err
	}
	return out, nil
}

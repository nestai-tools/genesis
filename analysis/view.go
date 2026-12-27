package analysis

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

// View is a read-only snapshot for navigation and custom projections.
// The ordering of Rows is textual within each document, not historical time.
type View struct {
	coreSnapshot          string
	annotations           []RefinementProposal
	Snapshot              string
	base                  string
	catalogFormat         viewFormat
	relationSnapshot      string
	Structural            *StructuralReport
	structuralFingerprint string
	layouts               map[string][]layoutItem
	structuralSchema      SchemaBundle
	structural            *structuralLayer
	Temporal              *TemporalReport
	TemporalDiscovery     *TemporalDiscoveryReport
	timeProfiles          []string
	Reconcile             *ReconcileReport
	Events                []Event
	TimeLinks             []TemporalLink
	Compared              map[string]ReconcileFact
	discovery             *DiscoveryReport
	Inferred              map[string][]Fact
	Entities              []Entity
	ByID                  map[string]Entity
	Rows                  map[string][]Fact
	Sections              []TopicSection
	// Indexed by visible section. Kept in memory for questions about the
	// passages surrounding an accepted fact. Never serialized as facts.
	passages    map[string][]passage
	reviewHints []reviewContext
	retrieved   []passage
}
type Entity struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	Label       string         `json:"label"`
	Aliases     []string       `json:"aliases"`
	Description string         `json:"description"`
	Card        string         `json:"card"`
	Counts      Counts         `json:"counts"`
	Reviews     []IdentityNote `json:"reviews,omitempty"`
}
type IdentityNote struct {
	Change     string `json:"change"`
	Name       string `json:"name"`
	Incoming   string `json:"incoming"`
	Target     string `json:"target"`
	Actor      string `json:"actor"`
	Confidence string `json:"confidence,omitempty"`
	Reason     string `json:"reason,omitempty"`
	Audit      string `json:"audit,omitempty"`
}
type TopicSection struct {
	Document string   `json:"document"`
	Revision int      `json:"revision"`
	Number   int      `json:"section"`
	Path     string   `json:"path"`
	Title    string   `json:"title"`
	Topics   []string `json:"topics"`
	Entities []string `json:"entities"`
}
type Citation struct {
	evidence
	archiveFormat viewFormat
	Block         int    `json:"block,omitempty"`
	Section       string `json:"section,omitempty"`
	Path          string `json:"path,omitempty"`
	Archived      bool   `json:"archived"`
}
type Fact struct {
	StructuralIndex string      `json:"structural_index,omitempty"`
	Refinement      string      `json:"refinement,omitempty"`
	ID              string      `json:"id"`
	Kind            string      `json:"kind"`
	Subject         string      `json:"subject"`
	Predicate       string      `json:"predicate,omitempty"`
	Value           string      `json:"value,omitempty"`
	Target          string      `json:"target,omitempty"`
	Source          *Citation   `json:"source,omitempty"`
	Sources         []*Citation `json:"sources,omitempty"`
	Reason          string      `json:"reason,omitempty"`
	Confidence      string      `json:"confidence,omitempty"`
}

func KnowledgeView(ctx context.Context, root string) (*View, error) {
	return readView(ctx, root, nil)
}

func readView(ctx context.Context, root string, passages map[string][]passage) (*View, error) {
	lock, err := workspace.LockKnowledge(root)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	g, err := catalog(dir)
	if err != nil {
		return nil, err
	}
	v, err := makeView(ctx, dir, g, nil, edition{}, passages)
	if err != nil {
		return nil, err
	}
	return v.refined(), nil
}

type edition struct {
	id        string
	structure *structure
}

func makeView(ctx context.Context, dir *os.Root, g delta, pending *DecisionLog, update edition, passages map[string][]passage) (*View, error) {
	return buildView(ctx, dir, g, pending, update, passages, nil, nil)
}

// readInventory already validated these receipts under this revision lock.
// Reuse that data only for the corresponding immutable inventory.
func (inv *inventory) view(ctx context.Context, dir *os.Root) (*View, error) {
	return inv.viewWithSchema(ctx, dir, nil)
}
func (inv *inventory) viewWithSchema(ctx context.Context, dir *os.Root, schema *SchemaBundle) (*View, error) {
	return buildView(ctx, dir, inv.graph, nil, edition{}, nil, inv.receipts, schema)
}

func buildView(ctx context.Context, dir *os.Root, g delta, pending *DecisionLog, update edition, passages map[string][]passage, receipts map[string]DecisionLog, schema *SchemaBundle) (*View, error) {
	if passages == nil {
		passages = map[string][]passage{}
	}
	v := &View{ByID: map[string]Entity{}, Rows: map[string][]Fact{}, passages: passages}
	for _, a := range g.Artifacts {
		v.ByID[a.ID] = Entity{ID: a.ID, Type: a.Type, Label: a.Label, Aliases: a.Aliases, Description: a.Description, Card: "knowledge/artifacts/" + a.ID + ".md"}
	}
	// Work from accepted evidence only, even when a pending document shares a name.
	quotes := map[string]*Citation{}
	byDoc := map[string][]*Citation{}
	for _, e := range g.Evidence {
		c := &Citation{evidence: e, Archived: true}
		quotes[e.ID] = c
		byDoc[e.DocumentID] = append(byDoc[e.DocumentID], c)
	}
	docs, err := workspace.List(dir.Name(), nil)
	if err != nil {
		return nil, err
	}
	for _, doc := range docs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		list := byDoc[doc.ID]
		if len(list) == 0 {
			continue
		}
		var staged *structure
		if doc.ID == update.id {
			if update.structure == nil {
				continue
			}
			staged = update.structure
		}
		if err := v.locate(dir, doc.ID, list, staged); err != nil {
			return nil, err
		}
	}
	// A review publishes all materialized evidence in the native format.
	// A source replacement alone leaves the original catalog untouched.
	if pending == nil {
		for _, c := range quotes {
			if c.Archived {
				c.archiveFormat = evidenceFormat(dir, c.ID)
			}
		}
	}
	related := map[string]map[string]bool{}
	add := func(id string, f Fact) {
		v.Rows[id] = append(v.Rows[id], f)
		if p := f.Source.Path; p != "" {
			// Bind participants while visiting the accepted evidence. This includes
			// both ends of a relation and excludes obsolete editions.
			section := v.passages[p]
			if !f.Source.Archived && len(section) > 0 {
				b := &section[f.Source.Block-section[0].Block]
				if b.participants == nil {
					b.participants = map[string]string{}
				}
				b.participants[id] = v.ByID[id].Label
			}
			if related[p] == nil {
				related[p] = map[string]bool{}
			}
			related[p][id] = true
		}
	}
	for _, m := range g.Mentions {
		add(m.Artifact, Fact{ID: m.ID, Kind: "mention", Subject: m.Artifact, Value: m.Name, Source: quotes[m.Evidence]})
	}
	for _, a := range g.Assertions {
		add(a.Subject, Fact{ID: a.ID, Kind: "assertion", Subject: a.Subject, Predicate: a.Predicate, Value: a.Value, Source: quotes[a.Evidence]})
	}
	for _, r := range g.Relations {
		f := Fact{ID: r.ID, Kind: "relation", Subject: r.Subject, Predicate: r.Predicate, Target: r.Target, Source: quotes[r.Evidence]}
		add(r.Subject, f)
		if r.Subject != r.Target {
			add(r.Target, f)
		}
	}
	if err := v.reviews(dir, pending, receipts); err != nil {
		return nil, err
	}
	for id, n := range v.ByID {
		rows := v.Rows[id]
		slices.SortFunc(rows, compareFact)
		seen := map[string]bool{}
		for _, f := range rows {
			seen[f.Source.ID] = true
			switch f.Kind {
			case "mention":
				n.Counts.Mentions++
			case "assertion":
				n.Counts.Assertions++
			case "relation":
				n.Counts.Relations++
			}
		}
		n.Counts.Artifacts = 1
		n.Counts.Evidence = len(seen)
		v.Entities = append(v.Entities, n)
		v.ByID[id] = n
	}
	slices.SortFunc(v.Entities, func(a, b Entity) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label)), strings.Compare(a.ID, b.ID))
	})
	for i, s := range v.Sections {
		for id := range related[s.Path] {
			v.Sections[i].Entities = append(v.Sections[i].Entities, id)
		}
		slices.Sort(v.Sections[i].Entities)
	}
	// A review publishes the complete canonical catalog in one transaction.
	// Keep snapshot keys for unmigrated catalogs so that existing reviews,
	// events and chronology remain addressable until the next acceptance.
	if pending == nil && len(g.Evidence) > 0 {
		v.catalogFormat = evidenceFormat(dir, g.Evidence[0].ID)
	}
	v.base, err = v.snapshotDigest([]any{v.Entities, v.Rows, v.Sections})
	if err != nil {
		return nil, err
	}
	v.Snapshot = v.base
	if err := v.loadDiscovery(dir); err != nil {
		return nil, err
	}
	if err := v.loadSynthesisWithSchema(dir, "", nil, schema); err != nil {
		return nil, err
	}
	return v, nil
}

func (v *View) snapshotDigest(value any) (string, error) {
	if v.catalogFormat == legacyViews {
		raw, err := json.Marshal(value)
		return digest(raw), err
	}
	return wire.Digest(value)
}

func compareFact(a, b Fact) int {
	x, y := a.Source, b.Source
	return cmp.Or(cmp.Compare(x.DocumentID, y.DocumentID), cmp.Compare(x.Revision, y.Revision), cmp.Compare(x.Fragment, y.Fragment), cmp.Compare(x.Start, y.Start), cmp.Compare(x.End, y.End), cmp.Compare(x.ID, y.ID), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID))
}

func (v *View) locate(dir *os.Root, id string, list []*Citation, staged *structure) error {
	s, err := openSource(dir.Name(), id)
	if errors.Is(err, errNoText) {
		return nil
	}
	if err != nil {
		return err
	}
	defer s.dir.Close()
	current := false
	for _, c := range list {
		if c.SourceSHA == s.rev.SHA256 && c.Revision == s.rev.Number {
			current = true
		}
	}
	if !current {
		return nil
	}
	var st structure
	if staged != nil {
		st = *staged
	} else {
		st, _, err = s.readStructure()
		if err != nil {
			return err
		}
	}
	sectionByBlock := make([]int, len(s.blocks)+1)
	offset := len(v.Sections)
	for i, sec := range st.Sections {
		file := fmt.Sprintf("documents/%s/sections/%04d.md", id, i+1)
		if _, err := dir.Stat(file); staged == nil && err != nil {
			return fmt.Errorf("%w, rebuild with genesis project markdown %s", err, id)
		}
		v.Sections = append(v.Sections, TopicSection{id, s.rev.Number, i + 1, file, sec.Title, sec.Topics, nil})
		if len(sec.Layout) > 0 && v.passages != nil {
			if v.layouts == nil {
				v.layouts = map[string][]layoutItem{}
			}
			v.layouts[file] = sec.Layout
		}
		for _, b := range s.blocks[sec.First-1 : sec.Last] {
			sectionByBlock[b.ID] = i
			if v.passages != nil {
				var page int
				if s.rev.Format == "pdf" && s.rev.TeX == "" {
					page = s.fragments[b.Fragment-1].Page
				}
				v.passages[file] = append(v.passages[file], passage{
					Document: id, Section: sec.Title, Block: b.ID, Text: s.text(b),
					page: page, path: file, revision: s.rev.Number, sha: s.rev.SHA256, fragment: b.Fragment, start: b.Start,
				})
			}
		}
	}
	for _, c := range list {
		if c.SourceSHA != s.rev.SHA256 || c.Revision != s.rev.Number {
			continue
		}
		block := s.evidenceBlock(c.evidence)
		if block == 0 {
			return fmt.Errorf("cannot locate accepted evidence %s in %s", c.ID, id)
		}
		sec := v.Sections[offset+sectionByBlock[block]]
		c.Block, c.Section, c.Path, c.Archived = block, sec.Title, sec.Path, false
	}
	return nil
}

func (v *View) reviews(dir *os.Root, pending *DecisionLog, receipts map[string]DecisionLog) error {
	files, err := wire.Glob(dir, "knowledge/accepted/*.gfb")
	if err != nil {
		return err
	}
	if pending != nil {
		files = append(files, "knowledge/accepted/"+pending.Change+".gfb")
	}
	slices.Sort(files)
	for _, file := range slices.Compact(files) {
		id := strings.TrimSuffix(path.Base(file), ".gfb")
		if !changeID.MatchString(id) {
			return fmt.Errorf("invalid receipt %s", file)
		}
		var log DecisionLog
		if pending != nil && pending.Change == id {
			log = *pending
		} else if cached, ok := receipts[id]; ok {
			log = cached
		} else {
			log, err = readLog(dir, id)
			if err != nil {
				return err
			}
		}
		latest := map[string]IdentityNote{}
		for _, b := range log.History {
			for _, c := range b.Choices {
				latest[c.Incoming] = IdentityNote{Change: id, Incoming: c.Incoming, Target: c.Target, Actor: b.Actor, Confidence: c.Confidence, Reason: c.Reason, Audit: "knowledge/accepted/" + id + ".md"}
			}
		}
		for _, m := range log.Matches {
			note := latest[m.Incoming]
			note.Name = m.Name
			for _, key := range []string{note.Target, m.Candidate} {
				if n, ok := v.ByID[key]; ok && !slices.Contains(n.Reviews, note) {
					n.Reviews = append(n.Reviews, note)
					v.ByID[key] = n
				}
			}
		}
	}
	return nil
}

func (v *View) statement(f Fact) string {
	name := v.ByID[f.Subject].Label
	switch f.Kind {
	case "navigation", "summary":
		return name + " · " + f.Value
	case "inferred":
		return "[inferred] " + name + " → " + f.Predicate + " → " + v.ByID[f.Target].Label + " · " + f.Reason
	case "mention":
		return name + " · „" + f.Value + "”"
	case "assertion":
		return name + " · " + f.Predicate + " · " + f.Value
	default:
		return name + " → " + f.Predicate + " → " + v.ByID[f.Target].Label
	}
}
func evidenceFormat(dir *os.Root, id string) viewFormat {
	file, err := wire.Stat(dir, "knowledge/evidence/"+id+wire.Extension)
	if err == nil && strings.HasSuffix(file.Name(), ".json") {
		return legacyViews
	}
	return nativeViews
}

func (c Citation) address(prefix string) string {
	address := fmt.Sprintf("%s r%d · fragment %d · bajty %d–%d", plain(c.DocumentID), c.Revision, c.Fragment, c.Start, c.End)
	if c.Archived {
		return fmt.Sprintf("[%s · archiwum](%sknowledge/evidence/%s%s)", address, prefix, c.ID, c.archiveFormat.ext())
	}
	return fmt.Sprintf("[%s · blok %d](%s%s)", address, c.Block, prefix, c.Path)
}

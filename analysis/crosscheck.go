package analysis

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/skills"
)

// The reverse pass is opt-in. It never writes into accepted knowledge.
type CheckOptions struct {
	ReuseFrom string `json:"reuse_from,omitempty"`
	model     *Settings
	prior     []Settings
	Mode      string          `json:"mode,omitempty"`
	GroupSize int             `json:"group_size"`
	Workers   int             `json:"workers"`
	Ticket    string          `json:"ticket,omitempty"`
	Answer    json.RawMessage `json:"answer,omitempty"`
}

type CheckDocument struct {
	ID           string       `json:"document_id"`
	Revision     int          `json:"revision"`
	StructureSHA string       `json:"structure_sha256"`
	SourceSHA    string       `json:"source_sha256"`
	Sections     []section    `json:"sections"`
	Blocks       []InputBlock `json:"blocks,omitempty"`
	addresses    []block
}
type CheckJob struct {
	Group    int              `json:"group"`
	Document string           `json:"document_id"`
	Matches  map[string][]int `json:"candidate_blocks"`
}
type Finding struct {
	Artifact  string `json:"artifact"`
	Kind      string `json:"kind"`
	Block     int    `json:"block"`
	Quote     string `json:"quote"`
	Note      string `json:"note"`
	Name      string `json:"name,omitempty"`
	Predicate string `json:"predicate,omitempty"`
	Value     string `json:"value,omitempty"`
	Target    string `json:"target,omitempty"`
}
type CheckAnswer struct {
	compact   bool
	Group     int       `json:"group"`
	Document  string    `json:"document_id"`
	Artifacts []string  `json:"reviewed_artifacts"`
	Sections  []int     `json:"reviewed_sections"`
	Findings  []Finding `json:"findings"`
}
type CheckPlan struct {
	strictBatches  int
	FullDocuments  []string      `json:"full_documents,omitempty"`
	Mode           string        `json:"mode,omitempty"`
	Windows        []CheckWindow `json:"selected_windows,omitempty"`
	IndexSHA       string        `json:"index_sha256,omitempty"`
	knownRelations map[relationKey]bool
	Groups         [][]artifact    `json:"groups"`
	Documents      []CheckDocument `json:"documents"`
	Jobs           []CheckJob      `json:"jobs"`
	Changes        []string        `json:"pending_changes"`
	Skipped        []string        `json:"skipped"`
	KnowledgeSHA   string          `json:"knowledge_sha256"`
	SkillSHA       string          `json:"skill_sha256"`
}
type CheckResult struct {
	Model         *Settings  `json:"model,omitempty"`
	ReuseFrom     []Settings `json:"reuse_from,omitempty"`
	StrictBatches int        `json:"strict_batches,omitempty"`
	FullDocuments []string   `json:"full_documents,omitempty"`
	Mode          string     `json:"mode,omitempty"`
	Selected      int        `json:"selected_artifact_blocks,omitempty"`
	Possible      int        `json:"possible_artifact_blocks,omitempty"`
	Batches       int        `json:"selected_batches,omitempty"`
	Status        string     `json:"status"`
	Ticket        string     `json:"ticket"`
	Artifacts     int        `json:"artifacts"`
	Documents     int        `json:"documents"`
	Groups        int        `json:"groups"`
	Checks        int        `json:"checks"`
	Pairs         int        `json:"artifact_document_pairs"`
	Sections      int        `json:"artifact_section_pairs"`
	Findings      int        `json:"findings"`
	Skipped       []string   `json:"skipped"`
	Index         string     `json:"index,omitempty"`
	Path          string     `json:"path,omitempty"`
	Plan          *CheckPlan `json:"plan,omitempty"`
}

func checkPlan(ctx context.Context, dir *os.Root, size int) (CheckPlan, error) {
	plan := CheckPlan{Skipped: []string{}, Changes: []string{}}
	skill, err := skills.Instructions("genesis-crosscheck")
	if err != nil {
		return plan, err
	}
	plan.SkillSHA = digest([]byte(skill))
	g, err := catalog(dir)
	if err != nil {
		return plan, err
	}
	docs, err := workspace.List(dir.Name(), nil)
	if err != nil {
		return plan, err
	}
	active := map[string]string{}
	for _, doc := range docs {
		if err := ctx.Err(); err != nil {
			return plan, err
		}
		s, err := openSource(dir.Name(), doc.ID)
		if errors.Is(err, errNoText) {
			plan.Skipped = append(plan.Skipped, fmt.Sprintf("%s r%d · brak tekstu", doc.ID, doc.LatestRevision))
			continue
		}
		if err != nil {
			return plan, err
		}
		st, report, err := s.readStructure()
		s.dir.Close()
		if errors.Is(err, fs.ErrNotExist) {
			plan.Skipped = append(plan.Skipped, fmt.Sprintf("%s r%d · brak struktury", doc.ID, doc.LatestRevision))
			continue
		}
		if err != nil {
			return plan, fmt.Errorf("structure %s: %w", doc.ID, err)
		}
		active[s.id] = report.StructureSHA
		blocks := s.inputBlocks(s.blocks)
		for i, sec := range st.Sections {
			page := fmt.Sprintf("documents/%s/sections/%04d.md", s.id, i+1)
			raw, err := dir.ReadFile(page)
			if err != nil {
				return plan, err
			}
			text := string(raw)
			for k := sec.First - 1; k < sec.Last; k++ {
				value, err := verifiedBlock(page, text, blocks[k].ID, blocks[k].Text)
				if err != nil {
					return plan, err
				}
				blocks[k].Text = value
			}
		}
		plan.Documents = append(plan.Documents, CheckDocument{ID: s.id, Revision: s.rev.Number, SourceSHA: s.rev.SHA256, StructureSHA: report.StructureSHA, Sections: st.Sections, Blocks: blocks, addresses: s.blocks})
	}
	if len(plan.Documents) == 0 {
		return plan, errors.New("no documents with current structure")
	}
	paths, err := fs.Glob(dir.FS(), "knowledge/changes/*.json")
	if err != nil {
		return plan, err
	}
	plan.knownRelations = make(map[relationKey]bool)
	plan.rememberRelations(g.Relations)
	known := slices.Clone(g.Artifacts)
	seen := map[string]bool{}
	for _, a := range known {
		seen[a.ID] = true
	}
	for _, path := range paths {
		id := strings.TrimSuffix(filepath.Base(path), ".json")
		if closed, err := closedChange(dir, id, nil); err != nil {
			return plan, err
		} else if closed != "" {
			continue
		}
		d, err := readChange(dir, id)
		if err != nil {
			return plan, err
		}
		if active[d.Run.DocumentID] != d.StructureSHA {
			plan.Skipped = append(plan.Skipped, id+" · nieaktualna propozycja")
			continue
		}
		s, err := openSource(dir.Name(), d.Run.DocumentID)
		if err != nil {
			return plan, err
		}
		err = s.checkDelta(&d, known)
		s.dir.Close()
		if err != nil {
			return plan, err
		}
		plan.rememberRelations(d.Relations)
		plan.Changes = append(plan.Changes, id)
		for _, a := range d.Artifacts {
			if !seen[a.ID] {
				g.Artifacts = append(g.Artifacts, a)
				seen[a.ID] = true
			}
		}
	}
	if len(g.Artifacts) == 0 {
		return plan, errors.New("no accepted or currently proposed artifacts")
	}
	slices.SortFunc(g.Artifacts, func(a, b artifact) int {
		return cmp.Or(cmp.Compare(a.Type, b.Type), cmp.Compare(a.Label, b.Label), cmp.Compare(a.ID, b.ID))
	})
	encoded, err := json.Marshal(g)
	if err != nil {
		return plan, err
	}
	plan.KnowledgeSHA = digest(encoded)
	for group := range slices.Chunk(g.Artifacts, size) {
		plan.Groups = append(plan.Groups, group)
		for _, doc := range plan.Documents {
			plan.Jobs = append(plan.Jobs, CheckJob{Group: len(plan.Groups), Document: doc.ID})
		}
	}
	return plan, nil
}

// Names are recall hints only. Scan every block, with Unicode boundaries, even
// for groups without a single literal hit. The host still reads the full text.
func Crosscheck(ctx context.Context, root string, opt CheckOptions) (CheckResult, error) {
	var result CheckResult
	opt.GroupSize = checkGroupSize(opt.Mode, opt.GroupSize)
	if opt.Workers == 0 {
		opt.Workers = 4
	}
	if opt.GroupSize < 1 || opt.GroupSize > 100 || opt.Workers < 1 || (len(opt.Answer) == 0) != (opt.Ticket == "") {
		return result, errors.New("expected group size 1..100 and positive workers, submit with ticket")
	}
	lock, err := workspace.LockKnowledge(root)
	if err != nil {
		return result, err
	}
	defer lock.Close()
	dir, err := os.OpenRoot(root)
	if err != nil {
		return result, err
	}
	defer dir.Close()
	p, err := checkPlan(ctx, dir, opt.GroupSize)
	if err != nil {
		return result, err
	}
	if err = p.scan(ctx, opt.Workers); err != nil {
		return result, err
	}
	if opt.Mode == "adaptive" {
		if err := p.selectWindows(ctx, dir, opt.Workers); err != nil {
			return result, err
		}
	} else if opt.Mode != "" && opt.Mode != "strict" {
		return result, errors.New("expected strict or adaptive cross-check")
	}
	key, err := json.Marshal(p)
	if err != nil {
		return result, err
	}
	result.Ticket = digest(key)
	result.Status = "pending"
	result.Documents = len(p.Documents)
	result.Groups = len(p.Groups)
	result.Checks = len(p.Jobs)
	result.Skipped = p.Skipped
	for _, g := range p.Groups {
		result.Artifacts += len(g)
	}
	result.Pairs = result.Artifacts * result.Documents
	for _, d := range p.Documents {
		result.Sections += len(d.Sections) * result.Artifacts
		result.Possible += len(d.Blocks) * result.Artifacts
		if p.Mode != "adaptive" {
			size := 0
			for i, b := range d.Blocks {
				if i == 0 || size+len(b.Text) > checkWindowBytes {
					result.StrictBatches += len(p.Groups)
					size = 0
				}
				size += len(b.Text)
			}
		}
	}
	if p.Mode == "adaptive" {
		result.Mode = p.Mode
		result.Batches = len(p.Windows)
		result.StrictBatches = p.strictBatches
		result.FullDocuments = p.FullDocuments
		result.Sections = 0
		for _, w := range p.Windows {
			result.Selected += len(w.Artifacts) * (w.Last - w.First + 1)
		}
	}
	if opt.Ticket == "" {
		result.Plan = &p
		return result, nil
	}
	if result.Ticket != opt.Ticket {
		return CheckResult{}, errors.New("stale crosscheck ticket, prepare again")
	}
	answers, err := p.validate(opt.Answer)
	if err != nil {
		return CheckResult{}, err
	}
	for _, a := range answers {
		result.Findings += len(a.Findings)
	}
	result.Status = "reviewed"
	result.Model, result.ReuseFrom = opt.model, opt.prior
	type address struct {
		Group    int    `json:"group"`
		Finding  int    `json:"finding"`
		Document string `json:"document_id"`
		Fragment int    `json:"fragment"`
		Start    int    `json:"start_byte"`
		End      int    `json:"end_byte"`
	}
	locators := []address{}
	for i, a := range answers {
		doc := p.Documents[i%result.Documents]
		for j, f := range a.Findings {
			b := doc.addresses[f.Block-1]
			start := b.Start + strings.Index(doc.Blocks[f.Block-1].Text, f.Quote)
			locators = append(locators, address{a.Group, j + 1, doc.ID, b.Fragment, start, start + len(f.Quote)})
		}
	}
	for i := range p.Documents {
		p.Documents[i].Blocks = nil
	}
	report := struct {
		Schema    string        `json:"schema"`
		Coverage  CheckResult   `json:"coverage"`
		Plan      CheckPlan     `json:"plan"`
		Answers   []CheckAnswer `json:"answers"`
		Addresses []address     `json:"addresses"`
	}{"genesis.crosscheck/v1", result, p, answers, locators}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return CheckResult{}, err
	}
	data = append(data, '\n')
	base := "knowledge/crosschecks/" + digest(data) + "/"
	result.Path = base + "report.json"
	result.Index = base + "index.md"
	if err = ctx.Err(); err != nil {
		return CheckResult{}, err
	}
	files := map[string][]byte{
		result.Path: data, result.Index: p.markdown(result, answers),
	}
	if err := navigation(dir, files); err != nil {
		return CheckResult{}, err
	}
	err = lock.SaveKnowledge("knowledge: crosscheck workspace", files)
	return result, err
}

func (p CheckPlan) validate(data []byte) ([]CheckAnswer, error) {
	var replies []CheckAnswer
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if !json.Valid(data) {
		return nil, errors.New("invalid crosscheck JSON")
	}
	if err := dec.Decode(&replies); err != nil {
		return nil, err
	}
	if len(replies) != len(p.Jobs) {
		return nil, fmt.Errorf("expected %d checks, got %d", len(p.Jobs), len(replies))
	}
	targets := p.targets()
	for i, j := range p.Jobs {
		doc := p.Documents[i%len(p.Documents)]
		group := p.Groups[j.Group-1]
		answer := replies[i]
		bad := fmt.Errorf("incomplete or out-of-order review of group %d and %s", j.Group, doc.ID)
		if answer.Group != j.Group || answer.Document != doc.ID || len(answer.Artifacts) != len(group) || len(answer.Sections) != p.sectionCount(doc) || answer.Findings == nil {
			return nil, bad
		}
		for n, a := range group {
			if answer.Artifacts[n] != a.ID {
				return nil, bad
			}
		}
		for n, sec := range answer.Sections {
			if sec != n+1 {
				return nil, bad
			}
		}
		if p.Mode == "adaptive" {
			for _, f := range answer.Findings {
				if !p.Covers(doc.ID, f.Artifact, f.Block) {
					return nil, errors.New("finding outside selected cross-check windows")
				}
			}
		}
		if err := validateFindings(answer, doc, targets); err != nil {
			return nil, err
		}
	}
	return replies, nil
}

func (p CheckPlan) targets() map[string]bool {
	targets := map[string]bool{}
	for _, group := range p.Groups {
		for _, a := range group {
			targets[a.ID] = true
		}
	}
	return targets
}

func validateFindings(answer CheckAnswer, doc CheckDocument, targets map[string]bool) error {
	seen := map[Finding]bool{}
	for _, f := range answer.Findings {
		if !slices.Contains(answer.Artifacts, f.Artifact) || f.Block < 1 || f.Block > len(doc.Blocks) || blank(f.Quote, f.Note) || seen[f] {
			return fmt.Errorf("invalid or duplicate finding in group %d for %s", answer.Group, doc.ID)
		}
		seen[f] = true
		text := doc.Blocks[f.Block-1].Text
		if i := strings.Index(text, f.Quote); i < 0 || strings.LastIndex(text, f.Quote) != i {
			return fmt.Errorf("expected unique quotation in %s block %d", doc.ID, f.Block)
		}
		valid := false
		switch f.Kind {
		case "mention":
			valid = !blank(f.Name) && strings.Contains(f.Quote, f.Name) && f.Target == "" && f.Value == "" && f.Predicate == ""
		case "assertion":
			valid = !blank(f.Predicate, f.Value) && f.Target == "" && f.Name == ""
		case "relation":
			valid = !blank(f.Predicate) && targets[f.Target] && f.Name == "" && f.Value == ""
		case "ambiguous", "conflict":
			valid = f.Name == "" && f.Value == "" && f.Target == "" && f.Predicate == ""
		}
		if !valid {
			return fmt.Errorf("invalid %s finding at block %d", f.Kind, f.Block)
		}
	}
	return nil
}

func (p CheckPlan) markdown(c CheckResult, replies []CheckAnswer) []byte {
	var out strings.Builder
	fmt.Fprintf(&out, "# Kontrola wiedzy w dokumentach\n\n[Indeks wiedzy](../../index.md) · [Raport JSON](report.json) · Do przeglądu\n\n| Artefakty | Dokumenty | Grupy | Pary artefakt–sekcja | Uwagi |\n|---|---|---|---|---|\n| %d | %d | %d | %d | %d |\n\n", c.Artifacts, c.Documents, c.Groups, c.Sections, c.Findings)
	if p.Mode == "adaptive" {
		fmt.Fprintf(&out, "**Kontrola selektywna** · %d z %d par artefakt–blok · %d partii. Zakres określa `selected_windows` w raporcie JSON. Zero w kolumnie sekcji oznacza brak deklaracji pełnego przeglądu sekcji.\n\n", c.Selected, c.Possible, c.Batches)
	}
	kinds := map[string]string{"assertion": "Twierdzenie", "mention": "Wzmianka", "relation": "Relacja", "ambiguous": "Niejednoznaczność", "conflict": "Możliwa nieścisłość"}
	counts := map[string]int{}
	for _, r := range replies {
		for _, f := range r.Findings {
			counts[f.Kind]++
		}
	}
	for _, k := range []string{"conflict", "ambiguous", "mention", "assertion", "relation"} {
		fmt.Fprintf(&out, "- %s · %d\n", kinds[k], counts[k])
	}
	for _, id := range p.Changes {
		fmt.Fprintf(&out, "- [Sprawdzona propozycja %s](../../reviews/%s/index.md)\n", id[:12], id)
	}
	for _, skip := range p.Skipped {
		fmt.Fprintf(&out, "- Poza zakresem · %s\n", plain(skip))
	}
	labels := map[string]string{}
	for _, g := range p.Groups {
		for _, a := range g {
			labels[a.ID] = plain(a.Label)
		}
	}
	number := 0
	for i, r := range replies {
		doc := p.Documents[i%len(p.Documents)]
		fmt.Fprintf(&out, "\n## Grupa %d · [%s r%d](../../../documents/%s/index.md)\n\n", r.Group, plain(doc.ID), doc.Revision, doc.ID)
		var names []string
		for _, id := range r.Artifacts {
			names = append(names, labels[id])
		}
		fmt.Fprintf(&out, "%s\n\n", strings.Join(names, ", "))
		if len(r.Findings) == 0 {
			out.WriteString("Brak nowych ustaleń.\n\n")
		}
		for _, f := range r.Findings {
			n, _ := slices.BinarySearchFunc(doc.Sections, f.Block, func(s section, b int) int { return cmp.Compare(s.Last, b) })
			number++
			detail := labels[f.Artifact]
			switch f.Kind {
			case "assertion":
				detail += " · " + plain(f.Predicate) + " · " + plain(f.Value)
			case "relation":
				detail += " → " + plain(f.Predicate) + " → " + labels[f.Target]
			case "mention":
				detail += " · " + plain(f.Name)
			}
			fmt.Fprintf(&out, "### %d. %s · %s\n\n[Blok %d](../../../documents/%s/sections/%04d.md) · %s\n\n> %s\n\n", number, kinds[f.Kind], detail, f.Block, doc.ID, n+1, plain(f.Note), plain(f.Quote))
		}
	}
	return []byte(out.String())
}

package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/nestai-tools/genesis/internal/workspace"
)

type scanResult struct {
	document    string
	proposals   []SchemaProposal
	occurrences []TypeOccurrence
}

type schemaJob struct {
	inventory   *inventory
	state       SchemaState
	before      map[string][]byte
	snapshot    string
	batches     []workflowBatch
	proposed    []scanResult
	scanCatalog json.RawMessage
	decisions   []SchemaDecision
	pending     []int
	additions   []*delta
	files       map[string][]byte
	document    string
}

func schemaStamp(s SchemaState, inv *inventory) string {
	// The same version can receive further proposals. Include the queue, the
	// document editions, all pending change IDs and the accepted catalog.
	return digest(schemaJSON([]any{s, inv.Documents, inv.graph}))
}

func (s SchemaState) needsScan(d DocumentStatus) bool {
	return d.Blocks > 0 && d.StructureSHA != "" && s.Scanned[d.ID] != d.StructureSHA
}

// An unknown type or predicate in a knowledge draft can reveal a dimension
// the initial scan missed. Only revisit its evidence, once per draft.
func (s SchemaState) novel(d delta, known []artifact) map[string][]string {
	kinds := map[string]string{}
	for _, a := range known {
		kinds[a.ID] = s.Active.canonical(a.Type)
	}
	for _, a := range d.Artifacts {
		kinds[a.ID] = s.Active.canonical(a.Type)
	}
	hints := map[string][]string{}
	for _, m := range d.Mentions {
		typ := kinds[m.Artifact]
		if s.Active.Types[typ].Name == "" {
			hints[m.Evidence] = append(hints[m.Evidence], typ)
		}
	}
	check := func(id, pred, proof string) {
		typ := kinds[id]
		for n := typ; n != ""; n = s.Active.Types[n].Extends {
			t := s.Active.Types[n]
			if slices.Contains(t.Relations, pred) || slices.ContainsFunc(t.Fields, func(f SchemaField) bool { return f.Name == pred }) {
				return
			}
		}
		hints[proof] = append(hints[proof], typ+"."+pred)
	}
	for _, a := range d.Assertions {
		check(a.Subject, a.Predicate, a.Evidence)
	}
	for _, r := range d.Relations {
		check(r.Subject, r.Predicate, r.Evidence)
	}
	return hints
}

// A partially extracted document must keep the same vocabulary on resume.
// Discoveries from other drafts can be processed after extraction.
func (s SchemaState) prerequisites(inv *inventory) Step {
	if s.Version == 0 {
		return Step{}
	}
	if s.needsReview() {
		return Step{Action: "schema.review", Change: s.Hash}
	}
	for _, d := range inv.Documents {
		if s.needsScan(d) {
			return Step{Action: "schema.discover", Change: s.Hash}
		}
	}
	return Step{}
}

func (s SchemaState) next(inv *inventory) Step {
	if step := s.prerequisites(inv); s.Version == 0 || step.Action != "" {
		return step
	}
	for _, id := range slices.Sorted(maps.Keys(inv.pending)) {
		if !s.Observed[id] && len(s.novel(inv.pending[id], inv.graph.Artifacts)) > 0 {
			return Step{Action: "schema.discover", Change: s.Hash}
		}
	}
	for _, d := range inv.Documents {
		if len(s.Backfill[d.ID]) > 0 && len(d.Changes) == 0 && d.StructureSHA != "" && d.KnowledgeRevision == d.Revision {
			return Step{Action: "schema.enrich", ID: d.ID, Change: s.Hash}
		}
	}
	return Step{}
}

func (j *schemaJob) addScan(doc DocumentStatus, st structure, blocks []InputBlock, hints []string, settings Settings) {
	if j.scanCatalog == nil {
		j.scanCatalog, _ = json.Marshal(j.state.Active.forPrompt(nil))
	}
	var sections []section
	start := 0
	for _, sec := range st.Sections {
		for start < len(blocks) && blocks[start].ID < sec.First {
			start++
		}
		if start == len(blocks) {
			break
		}
		if blocks[start].ID <= sec.Last {
			sections = append(sections, sec)
		}
	}
	slices.Sort(hints)
	input := struct {
		DocumentType string          `json:"document_type"`
		Sections     []section       `json:"sections"`
		Schema       json.RawMessage `json:"active"`
		Document     string          `json:"document"`
		Revision     int             `json:"revision"`
		Hints        []string        `json:"draft_hints,omitempty"`
		Blocks       []InputBlock    `json:"blocks"`
	}{st.DocumentType, sections, j.scanCatalog, doc.ID, doc.Revision, slices.Compact(hints), blocks}
	i := len(j.proposed)
	j.proposed = append(j.proposed, scanResult{})
	j.batches = append(j.batches, workflowBatch{input: input, adaptive: true, apply: func(data []byte) error {
		var response struct {
			Proposals   []schemaCandidate
			Occurrences []TypeOccurrence
		}
		if err := json.Unmarshal(data, &response); err != nil {
			return err
		}
		if err := validateCandidates(blocks, response.Proposals); err != nil {
			return err
		}
		j.proposed[i] = scanResult{doc.ID, j.proposals(doc, settings, response.Proposals),
			scanOccurrences(blocks, response.Occurrences, response.Proposals)}
		return nil
	}})
}

func (j *schemaJob) proposals(doc DocumentStatus, settings Settings, items []schemaCandidate) []SchemaProposal {
	var proposals []SchemaProposal
	for _, p := range items {
		proof := SchemaProof{doc.ID, doc.Revision, doc.SHA, doc.StructureSHA, p.Block, p.Quote}
		id := digest(schemaJSON([]any{j.state.Hash, p.Definition}))
		proposals = append(proposals, SchemaProposal{ID: id, Base: j.state.Hash, Definition: p.Definition, Reason: p.Reason, Model: settings, Proofs: []SchemaProof{proof}})
	}
	return proposals
}

func (j *schemaJob) prepareScan(dir *os.Root, inv *inventory, settings Settings) error {
	for _, doc := range inv.Documents {
		scan := j.state.needsScan(doc)
		novel := map[int][]string{}
		if doc.StructureSHA == "" || (!scan && len(doc.Changes) == 0) {
			continue
		}
		src, err := openSource(dir.Name(), doc.ID)
		if err != nil {
			return err
		}
		for _, id := range doc.Changes {
			if j.state.Observed[id] {
				continue
			}
			j.state.Observed[id] = true
			d := inv.pending[id]
			hints := j.state.novel(d, inv.graph.Artifacts)
			for _, e := range d.Evidence {
				if h := hints[e.ID]; len(h) > 0 {
					for _, b := range src.blocks {
						if b.Fragment == e.Fragment && e.Start >= b.Start && e.End <= b.End {
							novel[b.ID] = append(novel[b.ID], h...)
							break
						}
					}
				}
			}
		}
		if scan || len(novel) > 0 {
			st, _, err := src.readStructure()
			if err != nil {
				src.dir.Close()
				return err
			}
			covered := map[int]bool{}
			if scan {
				delete(j.state.Occurrences, doc.ID)
			}
			if scan && st.Run.DomainSHA == j.state.Hash {
				for _, part := range st.Scans {
					j.proposed = append(j.proposed, scanResult{doc.ID, j.proposals(doc, st.Run.Settings, part.Candidates), part.Occurrences})
					for i := part.First; i <= part.Last; i++ {
						covered[i] = true
					}
				}
			}
			for start := 0; start < len(src.blocks); {
				batch := src.batch(start, len(src.blocks), false)
				start += len(batch)
				var selected []block
				var names []string
				for _, b := range batch {
					if (scan && !covered[b.ID]) || len(novel[b.ID]) > 0 {
						selected = append(selected, b)
						names = append(names, novel[b.ID]...)
					}
				}
				if len(selected) > 0 {
					j.addScan(doc, st, src.inputBlocks(selected), names, settings)
				}
			}
			j.state.Scanned[doc.ID] = doc.StructureSHA
		}
		src.dir.Close()
	}
	return nil
}

func (j *schemaJob) collect() {
	seen := map[string]int{}
	s := &j.state
	for i, p := range s.Proposals {
		seen[p.ID] = i
	}
	touched := map[string]bool{}
	for _, batch := range j.proposed {
		if len(batch.occurrences) > 0 {
			if s.Occurrences == nil {
				s.Occurrences = map[string][]TypeOccurrence{}
			}
			touched[batch.document] = true
			s.Occurrences[batch.document] = append(s.Occurrences[batch.document], batch.occurrences...)
		}
		for _, p := range batch.proposals {
			if i, ok := seen[p.ID]; ok {
				prev := &s.Proposals[i]
				if !slices.Contains(prev.Proofs, p.Proofs[0]) {
					prev.Proofs = append(prev.Proofs, p.Proofs[0])
				}
				continue
			}
			seen[p.ID] = len(s.Proposals)
			s.Proposals = append(s.Proposals, p)
		}
	}
	for doc := range touched {
		s.Occurrences[doc] = mergeOccurrences(s.Occurrences[doc])
	}
}

func (j *schemaJob) prepareReview(inv *inventory, settings Settings) {
	var pending []SchemaProposal
	for i, p := range j.state.Proposals {
		if len(p.History) > 0 {
			continue
		}
		if !currentProof(inv, p) {
			j.state.Proposals[i].History = []SchemaDecision{{Actor: "genesis", Decision: "ambiguous", Reason: "Source edition changed before review."}}
			continue
		}
		pending = append(pending, p)
		j.pending = append(j.pending, i)
	}
	j.decisions = make([]SchemaDecision, len(pending))
	for start := 0; start < len(pending); start += 20 {
		part := pending[start:min(start+20, len(pending))]
		input := struct {
			Active    SchemaBundle     `json:"active"`
			Proposals []SchemaProposal `json:"proposals"`
		}{j.state.Active, part}
		j.batches = append(j.batches, workflowBatch{input: input, adaptive: true, apply: func(data []byte) error {
			var response struct {
				Decisions []struct{ ID, Decision, Target, Reason string }
			}
			if err := json.Unmarshal(data, &response); err != nil {
				return err
			}
			if len(response.Decisions) != len(part) {
				return errors.New("review every schema proposal once")
			}
			byID := map[string]SchemaDecision{}
			for _, d := range response.Decisions {
				if blank(d.Reason) || len(d.Reason) > 1600 || byID[d.ID].Actor != "" || (d.Decision == "merge") != (d.Target != "") || d.Target != "" && !typeIdent.MatchString(d.Target) {
					return errors.New("invalid or duplicate schema decision")
				}
				byID[d.ID] = SchemaDecision{d.Decision, d.Target, d.Reason, "ai", settings}
			}
			for k, p := range part {
				d, ok := byID[p.ID]
				if !ok {
					return errors.New("review is missing a schema proposal")
				}
				j.decisions[start+k] = d
			}
			return nil
		}})
	}
}
func (j *schemaJob) reconcile(inv *inventory) {
	active := j.state.Active
	for k, i := range j.pending {
		p := &j.state.Proposals[i]
		d := j.decisions[k]
		if d.Decision == "accept" || d.Decision == "merge" {
			next, err := active.add(p.Definition, d.Target)
			if err == nil {
				err = next.checkDrafts(inv)
			}
			if err != nil {
				p.History = append(p.History, d)
				d = SchemaDecision{Decision: "ambiguous", Actor: "genesis", Reason: err.Error()}
			} else {
				active = next
			}
		}
		p.History = append(p.History, d)
	}
}

// RunSchema reads under the shared lock, runs all agents outside it, then
// compares the complete input snapshot before publishing any results.
func RunSchema(ctx context.Context, root, action string, opt WorkflowOptions, generate Generate) (SchemaResult, error) {
	return runSchema(ctx, root, action, opt, generate, false)
}

func runSchema(ctx context.Context, root, action string, opt WorkflowOptions, generate Generate, local bool) (SchemaResult, error) {
	var j schemaJob
	var out SchemaResult
	if err := opt.defaults(root, generate); err != nil {
		return out, err
	}
	stage := map[string]string{"schema.discover": "schema-discovery", "schema.review": "schema-review", "schema.enrich": "schema-enrich"}[action]
	if stage == "" {
		return out, errors.New("unknown schema stage")
	}
	err := inspect(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock, inv *inventory) error {
		s, err := readSchema(dir)
		if err != nil {
			return err
		}
		if s.Version == 0 {
			return errors.New("enable a schema profile first")
		}
		next := s.next(inv)
		if next.Action == "" {
			if opt.Ticket != "" {
				return errors.New("stale schema ticket, prepare again")
			}
			out = s.result()
			out.Status = "up_to_date"
			return nil
		}
		if action != next.Action {
			return fmt.Errorf("next schema step is %s", next.Action)
		}
		j = schemaJob{state: s, before: s.files(), snapshot: schemaStamp(s, inv), document: next.ID}
		switch action {
		case "schema.discover":
			return j.prepareScan(dir, inv, opt.Settings)
		case "schema.review":
			j.inventory = inv
			j.prepareReview(inv, opt.Settings)
		}
		return nil
	})
	if err != nil || out.Status != "" {
		return out, err
	}
	if local && len(j.batches) > 0 {
		return out, errors.New("schema coverage changed before local collection, run again")
	}
	phase := "failed"
	if _, nested := ctx.Value(taskKey{}).(taskReporter); !nested && generate != nil {
		tracker, err := beginProgress(ctx, root, "step")
		if err != nil {
			return out, err
		}
		defer func() { tracker.close(phase) }()
		tracker.snapshot.Workers = opt.Workers
		tracker.model(opt.Settings)
		tracker.stage([]Step{{Action: action, ID: j.document}})
		ctx = tracker.task(ctx, 0)
		generate = limitCalls(generate, opt.Workers)
	}
	if action == "schema.enrich" {
		if err := j.prepareEnrichment(ctx, root); err != nil {
			return out, err
		}
	}
	var task *Task
	if action == "schema.review" {
		task, err = j.review(ctx, root, opt, generate)
	} else if action == "schema.discover" && len(j.batches) == 0 {
		if opt.Ticket != "" {
			return out, errors.New("stale schema ticket, prepare again")
		}
	} else {
		task, err = exchanges(ctx, root, stage, j.snapshot, opt, generate, j.batches)
	}
	if errors.Is(err, ErrBlocked) {
		phase = "blocked"
	}
	if err != nil {
		return out, err
	}
	if task != nil {
		return SchemaResult{Status: "pending", Task: task, Hash: j.state.Hash, Version: j.state.Version}, nil
	}
	err = inspect(ctx, root, func(dir *os.Root, lock *workspace.RevisionLock, inv *inventory) error {
		latest, err := readSchema(dir)
		if err != nil {
			return err
		}
		if j.snapshot != schemaStamp(latest, inv) {
			return errors.New("schema or documents changed during analysis, prepare again")
		}
		switch action {
		case "schema.discover":
			j.collect()
		case "schema.enrich":
			if err := j.publishEnrichment(dir, inv, opt.Settings); err != nil {
				return err
			}
		}
		if err := j.state.save(lock, j.before, inv, action, j.files); err != nil {
			return err
		}
		out = j.state.result()
		phase = "complete"
		return nil
	})
	return out, err
}

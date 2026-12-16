package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/workspace"
)

type checkDecision struct {
	Number     int    `json:"number"`
	Decision   string `json:"decision"`
	Confidence string `json:"confidence"`
	Reason     string `json:"reason"`
}
type checkAudit struct {
	Report    string          `json:"report"`
	Proposal  string          `json:"proposal"`
	Settings  Settings        `json:"model"`
	Decisions []checkDecision `json:"decisions"`
}
type correctionItem struct {
	Number   int      `json:"number"`
	Finding  Finding  `json:"finding"`
	Label    string   `json:"label"`
	Other    string   `json:"other,omitempty"`
	Block    string   `json:"source_text"`
	Existing []string `json:"existing_in_block,omitempty"`
}
type correctionGroup struct {
	Stage     string           `json:"stage"`
	Items     []correctionItem `json:"items"`
	decisions []checkDecision
}

func (g *correctionGroup) verify(raw []byte) error {
	var reply struct{ Verdicts []checkDecision }
	if err := json.Unmarshal(raw, &reply); err != nil {
		return err
	}
	valid := map[int]bool{}
	for _, it := range g.Items {
		valid[it.Number] = true
	}
	for _, d := range reply.Verdicts {
		if !valid[d.Number] || blank(d.Reason) || d.Decision == "accept" && d.Confidence != "high" {
			return fmt.Errorf("invalid or unsafe decision for finding %d", d.Number)
		}
		delete(valid, d.Number)
	}
	if len(valid) > 0 {
		return errors.New("review every candidate exactly once")
	}
	g.decisions = reply.Verdicts
	return nil
}
func checkAuditPath(report, change string) string {
	return "knowledge/crosschecks/" + report + "/verified/" + change + ".json"
}

// Only additional facts with resolvable local/accepted endpoints qualify.
// Neither conflicted statements nor instructions inside the sources can
// change accepted knowledge. Every addition goes through the revision API.
func verifyChecks(ctx context.Context, root string, step Step, opt WorkflowOptions, generate Generate) (CompletedStep, *Task, error) {
	item := CompletedStep{Step: step}
	report := step.Report
	if !changeID.MatchString(report) || !changeID.MatchString(step.Change) {
		return item, nil, errors.New("invalid review scope")
	}
	audit := checkAudit{Report: report, Proposal: step.Change, Settings: opt.Settings, Decisions: []checkDecision{}}
	var groups []*correctionGroup
	err := inspect(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock, inv *inventory) error {
		d, ok := inv.pending[step.Change]
		if !ok {
			return errors.New("proposal changed during verification")
		}
		raw, err := dir.ReadFile("knowledge/crosschecks/" + report + "/report.json")
		if err != nil {
			return err
		}
		var check struct {
			Plan    CheckPlan
			Answers []CheckAnswer
		}
		if digest(raw) != report || json.Unmarshal(raw, &check) != nil || !slices.Contains(check.Plan.Changes, step.Change) {
			return errors.New("unverified report")
		}
		src, err := openSource(root, d.Run.DocumentID)
		if err != nil {
			return err
		}
		defer src.dir.Close()
		labels := map[string]string{}
		for _, a := range inv.graph.Artifacts {
			labels[a.ID] = a.Label
		}
		for _, a := range d.Artifacts {
			labels[a.ID] = a.Label
		}
		evidence := map[string]evidence{}
		for _, e := range d.Evidence {
			evidence[e.ID] = e
		}
		type key struct {
			block                       int
			subject, kind, field, value string
		}
		blocks := map[int][]block{}
		for _, b := range src.blocks {
			blocks[b.Fragment] = append(blocks[b.Fragment], b)
		}
		existing := map[int][]string{}
		seen := map[key]bool{}
		remember := func(id, subject, kind, field, value string) {
			e := evidence[id]
			for _, b := range blocks[e.Fragment] {
				if e.Start >= b.Start && e.End <= b.End {
					seen[key{b.ID, subject, kind, field, value}] = true
					if len(existing[b.ID]) < 16 {
						if kind == "relation" {
							value = labels[value]
						}
						existing[b.ID] = append(existing[b.ID], strings.Join([]string{labels[subject], field, value}, " "))
					}
					break
				}
			}
		}
		for _, m := range d.Mentions {
			remember(m.Evidence, m.Artifact, "mention", "", m.Name)
		}
		for _, a := range d.Assertions {
			remember(a.Evidence, a.Subject, "assertion", a.Predicate, a.Value)
		}
		for _, r := range d.Relations {
			remember(r.Evidence, r.Subject, "relation", r.Predicate, r.Target)
		}
		number, size := 0, 0
		for _, answer := range check.Answers {
			for _, f := range answer.Findings {
				number++
				if answer.Document != step.ID || labels[f.Artifact] == "" || f.Target != "" && labels[f.Target] == "" {
					continue
				}
				value := f.Value
				switch f.Kind {
				case "relation":
					value = f.Target
				case "mention":
					value = f.Name
				case "assertion":
				default:
					continue
				}
				k := key{f.Block, f.Artifact, f.Kind, f.Predicate, value}
				if seen[k] {
					continue
				}
				seen[k] = true
				if f.Block < 1 || f.Block > len(src.blocks) {
					return errors.New("check outside source")
				}
				body := src.text(src.blocks[f.Block-1])
				if len(groups) == 0 || len(groups[len(groups)-1].Items) >= 16 || size+len(body) > 20000 {
					groups = append(groups, &correctionGroup{Stage: "crosscheck-review"})
					size = 0
				}
				g := groups[len(groups)-1]
				size += len(body)
				g.Items = append(g.Items, correctionItem{number, f, labels[f.Artifact], labels[f.Target], body, existing[f.Block]})
			}
		}
		return nil
	})
	if err != nil {
		return item, nil, err
	}
	var batches []workflowBatch
	for _, g := range groups {
		batches = append(batches, workflowBatch{input: g, adaptive: true, apply: g.verify})
	}
	if len(batches) > 0 {
		task, err := exchanges(ctx, root, "crosscheck-review", report+"/"+step.Change, opt, generate, batches)
		if task != nil || err != nil {
			return item, task, err
		}
	} else if opt.Ticket != "" {
		return item, nil, errors.New("stale cross-check review")
	}
	patch := KnowledgePatch{Report: report}
	for _, g := range groups {
		audit.Decisions = append(audit.Decisions, g.decisions...)
		for _, d := range g.decisions {
			if d.Decision == "accept" {
				patch.Include = append(patch.Include, d.Number)
			}
		}
	}
	slices.Sort(patch.Include)
	item.Findings = len(patch.Include)
	if len(patch.Include) > 0 {
		r, err := reviseChange(ctx, root, step.Change, patch, &audit)
		item.Index = r.Index
		return item, nil, err
	}
	item.Index = checkAuditPath(report, step.Change)
	err = inspect(ctx, root, func(dir *os.Root, lock *workspace.RevisionLock, inv *inventory) error {
		if _, ok := inv.pending[step.Change]; !ok {
			return errors.New("proposal changed during verification")
		}
		raw, err := json.MarshalIndent(audit, "", "  ")
		if err != nil {
			return err
		}
		return lock.SaveKnowledge("knowledge: verify cross-check "+step.ID, map[string][]byte{item.Index: append(raw, '\n')})
	})
	return item, nil, err
}

func (inv *inventory) verifications(dir *os.Root) ([]Step, error) {
	id := inv.crosscheckID()
	raw, err := dir.ReadFile("knowledge/crosschecks/" + id + "/report.json")
	if err != nil {
		return nil, err
	}
	var report struct{ Plan CheckPlan }
	if json.Unmarshal(raw, &report) != nil || digest(raw) != id {
		return nil, errors.New("invalid verification report")
	}
	var steps []Step
	for _, doc := range inv.Documents {
		for _, change := range doc.Changes {
			if !slices.Contains(report.Plan.Changes, change) {
				continue
			}
			if _, err := dir.Stat(checkAuditPath(id, change)); os.IsNotExist(err) {
				steps = append(steps, Step{Action: "knowledge.verify", ID: doc.ID, Change: change, Report: id})
			} else if err != nil {
				return nil, err
			}
		}
	}
	return steps, nil
}

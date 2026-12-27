package analysis

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/nestai-tools/genesis/internal/wire"
)

type ReconcileCase struct {
	ID         string     `json:"id"`
	Subject    string     `json:"subject"`
	Left       string     `json:"left"`
	Right      string     `json:"right"`
	Confidence string     `json:"confidence"`
	History    []Judgment `json:"history"`
}
type ReconcileReport struct {
	SynthesisHeader
	Cases []ReconcileCase `json:"cases"`
}
type ReconcileFact struct {
	ID        string    `json:"id"`
	Subject   string    `json:"subject"`
	Kind      string    `json:"kind"`
	Statement string    `json:"statement"`
	Source    *Citation `json:"source"`
}

type reconcileGroup struct {
	Context []string        `json:"related_labels_not_evidence,omitempty"`
	Stage   string          `json:"stage"`
	Subject string          `json:"subject"`
	Left    []ReconcileFact `json:"left"`
	Right   []ReconcileFact `json:"right"`
	cases   []ReconcileCase
}

// Keep source addressing in the audit. Send only the material needed for
// comparison to the model, with the shared subject once per group.
func (g reconcileGroup) MarshalJSON() ([]byte, error) {
	type source struct {
		Document string `json:"document_id"`
		Revision int    `json:"revision"`
		Quote    string `json:"quote"`
	}
	type claim struct {
		ID        string `json:"id"`
		Kind      string `json:"kind"`
		Statement string `json:"statement"`
		Source    source `json:"source"`
	}
	compact := func(facts []ReconcileFact) []claim {
		out := make([]claim, len(facts))
		for i, f := range facts {
			out[i] = claim{f.ID, f.Kind, f.Statement, source{f.Source.DocumentID, f.Source.Revision, f.Source.Quote}}
		}
		return out
	}
	return json.Marshal(struct {
		Stage   string   `json:"stage"`
		Subject string   `json:"subject"`
		Left    []claim  `json:"left"`
		Right   []claim  `json:"right"`
		Context []string `json:"related_labels_not_evidence,omitempty"`
	}{g.Stage, g.Subject, compact(g.Left), compact(g.Right), g.Context})
}

func (v *View) reconcileFacts() map[string]ReconcileFact {
	facts := map[string]ReconcileFact{}
	for _, n := range v.Entities {
		for _, f := range v.Rows[n.ID] {
			if f.Kind == "mention" || f.Subject != n.ID || f.Source.Archived {
				continue
			}
			facts[f.ID] = ReconcileFact{f.ID, n.ID, f.Kind, v.statement(f), f.Source}
		}
	}
	for _, e := range v.Events {
		facts[e.ID] = ReconcileFact{e.ID, e.Artifact, "temporal", v.eventText(e), e.Source}
	}
	return facts
}

// Compare each pair of current documents for a resolved subject. Predicate
// spelling is not a join key: paraphrases and negations may use other words.
func (v *View) eachReconcileGroup(yield func(reconcileGroup)) {
	bySubject := map[string]map[string][]ReconcileFact{}
	facts := v.reconcileFacts()
	for _, id := range slices.Sorted(maps.Keys(facts)) {
		f := facts[id]
		if bySubject[f.Subject] == nil {
			bySubject[f.Subject] = map[string][]ReconcileFact{}
		}
		doc := f.Source.DocumentID
		bySubject[f.Subject][doc] = append(bySubject[f.Subject][doc], f)
	}
	for _, subject := range slices.Sorted(maps.Keys(bySubject)) {
		byDoc := bySubject[subject]
		docs := slices.Sorted(maps.Keys(byDoc))
		for i, a := range docs {
			for _, b := range docs[i+1:] {
				for left := range slices.Chunk(byDoc[a], 12) {
					for right := range slices.Chunk(byDoc[b], 12) {
						yield(reconcileGroup{Stage: "reconcile", Subject: subject, Left: left, Right: right})
					}
				}
			}
		}
	}
}
func (g *reconcileGroup) assess(raw []byte) error {
	var reply struct {
		Assessments []struct {
			ID      string
			Matches []struct{ Other, Kind, Confidence, Reason string }
		}
	}
	if err := wire.Decode(raw, &reply); err != nil {
		return err
	}
	left, right := map[string]bool{}, map[string]bool{}
	for _, fact := range g.Left {
		left[fact.ID] = true
	}
	for _, fact := range g.Right {
		right[fact.ID] = true
	}
	var issues []ReconcileCase
	for _, a := range reply.Assessments {
		if !left[a.ID] {
			return fmt.Errorf("unknown or repeated left claim %s", a.ID)
		}
		delete(left, a.ID)
		seen := map[string]bool{}
		for _, m := range a.Matches {
			if !right[m.Other] || seen[m.Other] || blank(m.Reason) {
				return fmt.Errorf("invalid match for %s", a.ID)
			}
			if m.Kind == "conflict" && m.Confidence != "high" {
				return fmt.Errorf("mark an uncertain conflict ambiguous")
			}
			seen[m.Other] = true
			item := ReconcileCase{ID: synthesisID("case", g.Subject, a.ID, m.Other), Subject: g.Subject, Left: a.ID, Right: m.Other, Confidence: m.Confidence, History: []Judgment{judgment("ai", m.Kind, m.Reason)}}
			issues = append(issues, item)
		}
	}
	if len(left) > 0 {
		return fmt.Errorf("missing assessments for %d claims", len(left))
	}
	g.cases = issues
	return nil
}

func (v *View) checkCases(r *ReconcileReport) error {
	facts := v.reconcileFacts()
	seen := map[string]bool{}
	v.Compared = map[string]ReconcileFact{}
	for _, c := range r.Cases {
		a, b := facts[c.Left], facts[c.Right]
		if a.ID == "" || b.ID == "" || a.Subject != c.Subject || b.Subject != c.Subject || a.Source.DocumentID >= b.Source.DocumentID ||
			c.ID != synthesisID("case", c.Subject, c.Left, c.Right) || seen[c.ID] || !validHistory(c.History) ||
			c.History[0].Decision == "unrelated" || c.History[0].Decision == "conflict" && c.Confidence != "high" {
			return fmt.Errorf("invalid reconciliation case %s", c.ID)
		}
		seen[c.ID] = true
		v.Compared[a.ID], v.Compared[b.ID] = a, b
	}
	return nil
}

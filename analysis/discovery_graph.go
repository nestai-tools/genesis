package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/google/uuid"
)

type PremiseRelation struct {
	Subject    string   `json:"subject"`
	Predicate  string   `json:"predicate"`
	Target     string   `json:"target"`
	Evidence   []string `json:"evidence"`
	Reason     string   `json:"reason"`
	Confidence string   `json:"confidence"`
}
type Inference struct {
	PremiseRelation
	ID      string             `json:"id"`
	Kind    string             `json:"kind"`
	Via     string             `json:"via,omitempty"`
	History []RelationDecision `json:"history,omitempty"`
}
type RelationDecision struct {
	Actor    string `json:"actor"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func (p Inference) verdict() string {
	return p.History[len(p.History)-1].Decision
}

func (p PremiseRelation) key() relationKey {
	return relationKey{p.Subject, normalizeQuery(p.Predicate), p.Target}
}
func (p PremiseRelation) id(snapshot string) string {
	k := p.key()
	data, _ := json.Marshal([]string{snapshot, k.subject, k.predicate, k.target})
	return uuid.NewSHA1(uuid.NameSpaceURL, append([]byte("urn:genesis:inferred:"), data...)).String()
}

// Only first-hand, current relations may form a bridge. Inferred relations
// live outside Rows, so they cannot become premises on subsequent runs.
func neighbor(f Fact, via string) string {
	if f.Subject == via {
		return f.Target
	}
	return f.Subject
}
func (p PremiseRelation) support(via string, facts []Fact) ([]*Citation, error) {
	if via != "" && (p.Subject == via || p.Target == via) {
		return nil, validationIssue("inferred endpoint is the shared artifact (via)")
	}
	if blank(p.Subject, p.Target, p.Predicate, p.Reason) {
		return nil, validationIssue("missing inferred relation endpoint, predicate or reason")
	}
	if p.Subject == p.Target {
		return nil, validationIssue("inferred relation has identical endpoints")
	}
	byID := map[string][]Fact{}
	for _, id := range p.Evidence {
		if _, ok := byID[id]; ok {
			return nil, validationIssue("repeated premise ID")
		}
		byID[id] = nil
	}
	for _, f := range facts {
		if _, ok := byID[f.Source.ID]; !ok {
			continue
		}
		if f.Kind == "relation" && !f.Source.Archived {
			byID[f.Source.ID] = append(byID[f.Source.ID], f)
		}
	}
	docs := map[string]map[string]bool{}
	var sources []*Citation
	for _, id := range p.Evidence {
		matches := byID[id]
		if len(matches) == 0 {
			return nil, validationIssue("unknown premise ID")
		}
		delete(byID, id)
		related := false
		for _, f := range matches {
			other := neighbor(f, via)
			if other != p.Subject && other != p.Target {
				continue
			}
			related = true
			if docs[other] == nil {
				docs[other] = map[string]bool{}
			}
			docs[other][f.Source.DocumentID] = true
		}
		if !related {
			return nil, validationIssue("unrelated premise for the proposed endpoints")
		}
		sources = append(sources, matches[0].Source)
	}
	for a := range docs[p.Subject] {
		for b := range docs[p.Target] {
			if a != b {
				return sources, nil
			}
		}
	}
	return nil, validationIssue("inference requires both endpoints supported across different documents")
}

type discoveryFinding struct {
	Document string `json:"document_id"`
	Finding
}
type discoveryGroup struct {
	usedFallback bool
	refs         *localRefs
	parts        []discoveryGroup
	Comparisons  []comparisonWindow `json:"comparisons,omitempty"`
	Context      []string           `json:"related_labels_not_evidence,omitempty"`
	Stage        string             `json:"stage"`
	Via          string             `json:"via,omitempty"`
	Labels       map[string]string  `json:"labels,omitempty"`
	Premises     []Fact             `json:"premises"`
	Existing     []Fact             `json:"existing,omitempty"`
	Findings     []discoveryFinding `json:"crosscheck"`
	Proposals    []Inference        `json:"proposals,omitempty"`
}

// The ticketed agent protocol retains UUIDs and the full source context.
func (g discoveryGroup) MarshalJSON() ([]byte, error) {
	return g.payload(nil, true)
}

func (g discoveryGroup) payload(refs *localRefs, includeContext bool) ([]byte, error) {
	type quote struct {
		ID       string `json:"id"`
		Document string `json:"document_id,omitempty"`
		Quote    string `json:"quote,omitempty"`
		Section  string `json:"section,omitempty"`
		Group    string `json:"group,omitempty"`
	}
	type edge struct {
		Subject   string `json:"subject"`
		Predicate string `json:"predicate"`
		Target    string `json:"target"`
		Source    *quote `json:"source,omitempty"`
	}
	type group discoveryGroup
	payload := struct {
		group
		Premises []edge `json:"premises"`
		Existing []edge `json:"existing,omitempty"`
	}{group: group(g)}
	quoted := map[string]bool{}
	for _, f := range g.Premises {
		c := f.Source
		q := &quote{ID: refs.encode(c.ID)}
		if refs == nil || !quoted[c.ID] {
			q.Document, q.Quote = c.DocumentID, c.Quote
			if includeContext {
				q.Section, q.Group = c.evidence.Section, c.Group
				if q.Section == "" {
					q.Section = c.Section
				}
			}
			quoted[c.ID] = true
		}
		payload.Premises = append(payload.Premises, edge{refs.encode(f.Subject), f.Predicate, refs.encode(f.Target), q})
	}
	seen := map[edge]bool{}
	for _, f := range g.Existing {
		e := edge{Subject: refs.encode(f.Subject), Predicate: f.Predicate, Target: refs.encode(f.Target)}
		if !seen[e] {
			payload.Existing = append(payload.Existing, e)
			seen[e] = true
		}
	}
	if refs != nil {
		payload.group = group(refs.shorten(g))
	}
	return json.Marshal(payload)
}

func (v *View) findings(dir *os.Root, check string) (map[string][]discoveryFinding, error) {
	if check == "" {
		return nil, nil
	}
	data, err := dir.ReadFile("knowledge/crosschecks/" + check + "/report.json")
	if err != nil {
		return nil, err
	}
	var report struct {
		Schema  string
		Answers []CheckAnswer
	}
	if digest(data) != check || json.Unmarshal(data, &report) != nil || report.Schema != "genesis.crosscheck/v1" {
		return nil, fmt.Errorf("invalid discovery cross-check")
	}
	// The cross-check precedes identity decisions. Translate its incoming
	// references to the accepted identities before exposing them to the model.
	ids := map[string]string{}
	for _, n := range v.Entities {
		for _, note := range n.Reviews {
			ids[note.Incoming] = note.Target
		}
	}
	index := map[string][]discoveryFinding{}
	for _, a := range report.Answers {
		for _, f := range a.Findings {
			if id := ids[f.Artifact]; id != "" {
				f.Artifact = id
			}
			if id := ids[f.Target]; id != "" {
				f.Target = id
			}
			if f.Kind == "conflict" || f.Kind == "ambiguous" || f.Kind == "relation" || f.Kind == "assertion" {
				index[f.Artifact] = append(index[f.Artifact], discoveryFinding{a.Document, f})
			}
		}
	}
	return index, nil
}

// Keep whole quotations intact. Very long quotations get their own window.
func premiseWindows(rows []Fact) [][]Fact {
	var windows [][]Fact
	for len(rows) > 0 {
		end, size := 0, 0
		for end < min(12, len(rows)) {
			n := len(rows[end].Source.Quote)
			if end > 0 && size+n > 16000 {
				break
			}
			size += n
			end++
		}
		windows = append(windows, rows[:end:end])
		rows = rows[end:]
	}
	return windows
}

// Cross windows rather than individual artifact pairs. Every pair of
// adjacent edges from distinct documents shares at least one window.
func (v *View) eachDiscoveryGroup(ctx context.Context, dir *os.Root, crosscheck string, yield func(discoveryGroup)) error {
	var findings map[string][]discoveryFinding
	for _, n := range v.Entities {
		byDoc := map[string][]Fact{}
		for _, f := range v.Rows[n.ID] {
			if f.Kind == "relation" && !f.Source.Archived && f.Subject != f.Target {
				byDoc[f.Source.DocumentID] = append(byDoc[f.Source.DocumentID], f)
			}
		}
		if len(byDoc) < 2 {
			continue
		}
		var documents [][][]Fact
		for _, id := range slices.Sorted(maps.Keys(byDoc)) {
			documents = append(documents, premiseWindows(byDoc[id]))
		}
		for i, a := range documents {
			for _, b := range documents[i+1:] {
				for _, left := range a {
					for _, right := range b {
						if err := ctx.Err(); err != nil {
							return err
						}
						if !canInfer(n.ID, left, right) {
							continue
						}
						facts := slices.Concat(left, right)
						labels := map[string]string{n.ID: n.Label}
						for _, f := range facts {
							id := neighbor(f, n.ID)
							labels[id] = v.ByID[id].Label
						}
						if findings == nil && crosscheck != "" {
							var err error
							findings, err = v.findings(dir, crosscheck)
							if err != nil {
								return err
							}
						}
						group := discoveryGroup{Stage: "discovery", Via: n.ID, Labels: labels, Premises: facts, Findings: []discoveryFinding{}}
						group.addContext(v, findings)
						group.Context = nearby(signals(ctx), group.Labels)
						yield(group)
					}
				}
			}
		}
	}
	return nil
}

func (g *discoveryGroup) addContext(v *View, findings map[string][]discoveryFinding) {
	// Preserve ambiguity, contradictions and explicit links. Auxiliary
	// assertions only accompany premises from their own source block.
	blocks := map[string]map[int]bool{}
	for _, f := range g.Premises {
		c := f.Source
		if blocks[c.DocumentID] == nil {
			blocks[c.DocumentID] = map[int]bool{}
		}
		blocks[c.DocumentID][c.Block] = true
	}
	for _, id := range slices.Sorted(maps.Keys(g.Labels)) {
		for _, f := range findings[id] {
			if f.Kind == "assertion" && !blocks[f.Document][f.Block] {
				continue
			}
			if f.Target == "" || g.Labels[f.Target] != "" {
				g.Findings = append(g.Findings, f)
			}
		}
		if id == g.Via {
			continue
		}
		for _, f := range v.Rows[id] {
			if f.Kind == "relation" && !f.Source.Archived && f.Subject == id && f.Target != g.Via && g.Labels[f.Target] != "" {
				g.Existing = append(g.Existing, f)
			}
		}
	}
}

func (g discoveryGroup) direct(p PremiseRelation) bool {
	for _, f := range g.Existing {
		if f.Kind == "relation" && !f.Source.Archived && f.Subject == p.Subject && f.Target == p.Target && normalizeQuery(f.Predicate) == p.key().predicate {
			return true
		}
	}
	for _, f := range g.Findings {
		if f.Kind == "relation" && f.Artifact == p.Subject && f.Target == p.Target && normalizeQuery(f.Predicate) == p.key().predicate {
			return true
		}
	}
	return false
}

func (g *discoveryGroup) propose(snapshot string, raw []byte) error {
	if len(g.parts) > 0 {
		return g.proposePack(snapshot, raw)
	}
	var out struct{ Proposals []PremiseRelation }
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	var proposals []Inference
	for _, p := range out.Proposals {
		p.Subject, p.Target = g.refs.decode(p.Subject), g.refs.decode(p.Target)
		for i, id := range p.Evidence {
			p.Evidence[i] = g.refs.decode(id)
		}
		p.Predicate = strings.Join(strings.Fields(p.Predicate), " ")
		if _, err := p.support(g.Via, g.Premises); err != nil {
			return err
		}
		proposals = append(proposals, Inference{PremiseRelation: p, ID: p.id(snapshot), Via: g.Via, Kind: "inferred"})
	}
	g.Proposals = proposals
	return nil
}

func (g *discoveryGroup) review(raw []byte) error {
	var out struct {
		Verdicts []struct{ ID, Decision, Reason string }
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	if len(out.Verdicts) != len(g.Proposals) {
		return validationIssue("review every proposed relation exactly once")
	}
	decisions := map[string]RelationDecision{}
	for _, d := range out.Verdicts {
		d.ID = g.refs.decode(d.ID)
		if blank(d.ID, d.Reason) || decisions[d.ID].Actor != "" {
			return validationIssue("invalid or duplicate verdict")
		}
		decisions[d.ID] = RelationDecision{"ai", d.Decision, d.Reason}
	}
	for i, p := range g.Proposals {
		d, ok := decisions[p.ID]
		if !ok {
			return validationIssue("missing review for a proposed relation ID")
		}
		if d.Decision == "accept" && (p.Confidence != "high" || g.direct(p.PremiseRelation)) {
			return validationIssue("only high-confidence, non-explicit relations may be accepted")
		}
		g.Proposals[i].History = []RelationDecision{d}
	}
	return nil
}

package analysis

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/evolution"
	"github.com/nestai-tools/genesis/internal/platform"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

const (
	refinementLedger = "knowledge/refinements/ledger.gfb"
	refinementIndex  = "knowledge/refinements/index.md"
	refinementQueue  = "refinements.gfb"
)

type RefinementSource struct {
	Document string `json:"document"`
	Block    int    `json:"block"`
	Quote    string `json:"quote"`
}

type Refinement struct {
	Kind      string             `json:"kind"`
	Subject   string             `json:"subject"`
	Predicate string             `json:"predicate"`
	Value     string             `json:"value"`
	Target    string             `json:"target"`
	Reason    string             `json:"reason"`
	Sources   []RefinementSource `json:"sources"`
}

type RefinementEvent struct {
	Status string    `json:"status"`
	Reason string    `json:"reason"`
	Actor  string    `json:"actor"`
	Time   time.Time `json:"time"`
	Model  *Settings `json:"model,omitempty"`
	Ticket string    `json:"ticket,omitempty"`
	Tokens int       `json:"estimated_tokens,omitempty"`
}

type RefinementProposal struct {
	ID       string            `json:"id"`
	Change   Refinement        `json:"change"`
	Base     string            `json:"base"`
	Commit   string            `json:"base_commit"`
	Before   string            `json:"previous_sha256"`
	Anchor   string            `json:"anchor_sha256"`
	Evidence []Citation        `json:"evidence"`
	History  []RefinementEvent `json:"history"`
}

func (p RefinementProposal) state() string { return p.History[len(p.History)-1].Status }
func (p *RefinementProposal) record(status, reason, actor string, model *Settings, ticket string, tokens int) {
	p.History = append(p.History, RefinementEvent{status, reason, actor, time.Now().UTC(), model, ticket, tokens})
}

func refinementHash(v ...any) string { raw, _ := json.Marshal(v); return digest(raw) }

type RefinementLead struct {
	Document string `json:"document"`
	Revision int    `json:"revision"`
	SHA      string `json:"source_sha256"`
	Block    int    `json:"block"`
	Focus    string `json:"focus,omitempty"`
}

func (l RefinementLead) key() string { return refinementHash(l) }

type refinementQueueData struct {
	Leads   []RefinementLead     `json:"leads"`
	Scanned map[string]string    `json:"scanned"`
	Items   []RefinementProposal `json:"items"`
}

type refinementReceipt struct {
	Proposal RefinementProposal  `json:"proposal"`
	Registry *evolution.Registry `json:"registry,omitempty"`
	Gate     evolution.Gate      `json:"gate"`
	Policy   string              `json:"policy"`
}

type refinementLedgerData struct {
	Log []refinementReceipt `json:"log"`
	SHA string              `json:"sha256"`
}

func readLedger(dir *os.Root) (refinementLedgerData, []byte, error) {
	var l refinementLedgerData
	data, err := wire.Read(dir, refinementLedger)
	if os.IsNotExist(err) {
		return l, nil, nil
	}
	if err != nil {
		return l, nil, err
	}
	if wire.Decode(data, &l) != nil || l.SHA != refinementHash(l.Log) {
		return l, nil, errors.New("invalid refinement ledger checksum")
	}
	for _, entry := range l.Log {
		p := entry.Proposal
		if !p.valid() || (p.state() != "published" && p.state() != "withdrawn") || entry.Policy != evolution.Policy {
			return l, nil, errors.New("invalid refinement receipt")
		}
	}
	return l, data, nil
}

func (l refinementLedgerData) latest() map[string]refinementReceipt {
	out := map[string]refinementReceipt{}
	for _, e := range l.Log {
		out[e.Proposal.slot()] = e
	}
	return out
}

func (l refinementLedgerData) markdown() []byte {
	var b strings.Builder
	b.WriteString("# Historia udoskonaleń wiedzy\n\n[Rejestr decyzji](ledger.gfb) · [Wiedza](../index.md)\n\n")
	for _, e := range l.Log {
		p := e.Proposal
		h := p.History[len(p.History)-1]
		fmt.Fprintf(&b, "## %s · %s · %s\n\n%s · %s · %s\n\n%s\n\n", h.Status, plain(p.Change.Kind), p.ID, plain(p.Change.Subject), plain(p.Change.Predicate), plain(p.Change.Value+" "+p.Change.Target), plain(h.Reason))
		for _, c := range p.Evidence {
			fmt.Fprintf(&b, "- %s r%d · blok %d · %s\n", plain(c.DocumentID), c.Revision, c.Block, plain(c.Quote))
		}
		b.WriteString("\n")
	}
	return []byte(b.String())
}

// Local work never enters a source commit. The committed ledger is the
// authoritative receipt after a crash between publication and queue cleanup.
func readRefinementQueue(dir *os.Root, l refinementLedgerData) (refinementQueueData, error) {
	var q refinementQueueData
	name := ".genesis/" + refinementQueue
	if st, err := wire.Stat(dir, name); err == nil && !st.Mode().IsRegular() {
		return q, errors.New("unsafe refinement queue")
	}
	raw, err := wire.Read(dir, name)
	if err == nil {
		var file struct {
			Data refinementQueueData `json:"data"`
			SHA  string              `json:"sha256"`
		}
		if wire.Decode(raw, &file) != nil || file.SHA != refinementHash(file.Data) {
			return q, errors.New("invalid refinement queue checksum")
		}
		q = file.Data
	} else if !os.IsNotExist(err) {
		return q, err
	}
	if q.Scanned == nil {
		q.Scanned = map[string]string{}
	}
	ids := map[string]int{}
	for i, p := range q.Items {
		if !p.valid() {
			return q, errors.New("invalid refinement proposal")
		}
		ids[p.ID] = i
	}
	for _, e := range l.Log {
		if i, ok := ids[e.Proposal.ID]; ok {
			q.Items[i] = e.Proposal
		} else {
			ids[e.Proposal.ID] = len(q.Items)
			q.Items = append(q.Items, e.Proposal)
		}
	}
	return q, nil
}

func (q *refinementQueueData) save(dir *os.Root) error {
	data, err := wire.Marshal(map[string]any{"data": q, "sha256": refinementHash(q)})
	if err != nil {
		return err
	}
	d, err := dir.OpenRoot(".genesis")
	if err != nil {
		return err
	}
	defer d.Close()
	tmp := ".refine-" + rand.Text()
	f, err := d.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer d.Remove(tmp)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = d.Rename(tmp, refinementQueue); err != nil {
		return err
	}
	handle, err := d.Open(".")
	if err != nil {
		return err
	}
	defer handle.Close()
	return platform.SyncFolder(handle)
}

func (q *refinementQueueData) addLead(l RefinementLead) bool {
	if _, done := q.Scanned[l.key()]; done {
		return false
	}
	for _, old := range q.Leads {
		if old == l {
			return false
		}
	}
	q.Leads = append(q.Leads, l)
	return true
}

type refinementWork struct {
	dir      *os.Root
	lock     *workspace.RevisionLock
	ledger   refinementLedgerData
	previous []byte
	queue    refinementQueueData
	v        *View
	head     string
}

func withRefinements(ctx context.Context, root string, view bool, fn func(*refinementWork) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	lock, err := workspace.LockKnowledge(root)
	if err != nil {
		return err
	}
	defer lock.Close()
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	if st, err := dir.Lstat(".genesis"); err != nil || !st.IsDir() {
		return errors.New("invalid Genesis private directory")
	}
	l, raw, err := readLedger(dir)
	if err != nil {
		return err
	}
	q, err := readRefinementQueue(dir, l)
	if err != nil {
		return err
	}
	w := &refinementWork{dir: dir, lock: lock, ledger: l, previous: raw, queue: q}
	if view {
		g, err := catalog(dir)
		if err != nil {
			return err
		}
		w.v, err = makeView(ctx, dir, g, nil, edition{}, nil)
		if err != nil {
			return err
		}
		w.head, err = lock.Head()
		if err != nil {
			return err
		}
	}
	return fn(w)
}

func captureRefinements(ctx context.Context, root string, out *AskResult) {
	if (out.Status != "answered" && out.Status != "partial") || len(out.Sources) == 0 {
		return
	}
	err := withRefinements(ctx, root, false, func(w *refinementWork) error {
		for _, s := range out.Sources {
			if w.queue.addLead(RefinementLead{s.Document, s.Revision, s.SHA, s.Block, ""}) {
				out.RefinementLeads++
			}
		}
		if out.RefinementLeads == 0 {
			return nil
		}
		return w.queue.save(w.dir)
	})
	if err != nil {
		out.RefinementLeads = 0
		out.RefinementWarning = "unable to persist discovery leads: " + err.Error()
	}
}

// Trust is installed locally. Neither a workspace nor an HTTP request picks
// the registry path or supplies scores.
func RefinementRegistry() (evolution.Registry, string, error) {
	var r evolution.Registry
	base, err := platform.ConfigDir()
	if err != nil {
		return r, "", err
	}
	file := filepath.Join(base, "evolution.json")
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return r, file, nil
	}
	if err != nil {
		return r, file, err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if !json.Valid(data) || d.Decode(&r) != nil {
		return r, file, errors.New("invalid evolution registry")
	}
	if err := r.Validate(); err != nil {
		return r, file, err
	}
	// Verify the archived benchmark bytes before trusting a rating. The
	// administrator owns the mapping from a model version to its measured score.
	verified := map[string]bool{}
	for _, rating := range r.Models {
		if verified[rating.SHA] {
			continue
		}
		snapshot, err := os.ReadFile(filepath.Join(base, "benchmarks", rating.SHA))
		if err != nil || digest(snapshot) != rating.SHA {
			return r, file, fmt.Errorf("missing or changed benchmark snapshot %s", rating.SHA)
		}
		verified[rating.SHA] = true
	}
	return r, file, nil
}

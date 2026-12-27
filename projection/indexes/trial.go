package indexes

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/nestai-tools/genesis/internal/wire"
)

// Trial owns one random private space. It never accepts a receipt, workspace
// key or generation ID from the caller. No generation is published.
type Trial struct {
	runtime *Runtime
	space   string
	states  []State
}

func NewTrial(ctx context.Context) (*Trial, error) {
	r, err := Open(ctx, Backend)
	if err != nil {
		return nil, err
	}
	return &Trial{runtime: r, space: "validation-" + rand.Text()}, nil
}

func (t *Trial) Build(ctx context.Context, data *Dataset) (State, error) {
	if t.runtime == nil || data == nil {
		return State{}, errors.New("validation requires an open trial and a dataset")
	}
	s := State{Space: t.space, Backend: Backend, Format: Format}
	copy := *data
	copy.validation = true
	err := t.runtime.Build(ctx, &s, &copy)
	t.states = append(t.states, s)
	if err == nil && len(t.states) > 1 {
		err = t.runtime.Drop(ctx, t.states[0])
		if err == nil {
			t.states = t.states[1:]
		}
	}
	return s, err
}

func (t *Trial) Close() error {
	if t.runtime == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	defer func() { t.runtime.Close(); t.runtime = nil }()
	var err error
	for _, s := range t.states {
		err = errors.Join(err, t.runtime.Drop(ctx, s))
	}
	return err
}

type Fingerprint struct {
	Nodes string `json:"nodes_sha256"`
	Edges string `json:"edges_sha256"`
}

func (t *Trial) ready() bool {
	return t != nil && t.runtime != nil && len(t.states) == 1 && !t.states[0].Built.IsZero()
}

var errNoTrial = errors.New("validation trial requires a completed build")

// Fingerprint hashes the materialized records, including edge properties,
// evidence and multiplicity. Space and generation are intentionally omitted.
func (t *Trial) Fingerprint(ctx context.Context) (Fingerprint, error) {
	if !t.ready() {
		return Fingerprint{}, errNoTrial
	}
	s := t.states[len(t.states)-1]
	var f Fingerprint
	for _, q := range []struct {
		out   *string
		query string
	}{
		{&f.Nodes, `MATCH (a:Genesis {space:$space,generation:$gen})
 RETURN a.id,a.kind,a.doc,a.block,a.revision,a.label,a.names,a.keys,a.tokens,a.type,a.path,a.draft ORDER BY a.id`},
		{&f.Edges, `MATCH (a:Genesis {space:$space,generation:$gen})-[r:LINK]->(b:Genesis {space:$space,generation:$gen})
 RETURN a.id,b.id,r.kind,r.predicate,r.evidence ORDER BY a.id,b.id,r.kind,r.predicate,r.evidence`},
	} {
		rows, err := t.runtime.graph.query(ctx, s, q.query, nil)
		if err != nil {
			return f, err
		}
		h := sha256.New()
		for _, row := range rows {
			if err := wire.Write(h, row.Values); err != nil {
				return f, err
			}
		}
		*q.out = fmt.Sprintf("%x", h.Sum(nil))
	}
	return f, nil
}

func (t *Trial) Search(ctx context.Context, q string, limit int) ([]Hit, error) {
	if !t.ready() {
		return nil, errNoTrial
	}
	return t.runtime.Search(ctx, t.states[0], q, limit, false)
}

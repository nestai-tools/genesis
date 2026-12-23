package indexes

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Trial owns one random private space. It never accepts a receipt, workspace
// key or generation ID from the caller. No generation is published.
type Trial struct {
	runtime *Runtime
	space   string
	states  []State
}

func NewTrial(ctx context.Context) (*Trial, error) {
	r, err := Open(ctx, "both")
	if err != nil {
		return nil, err
	}
	return &Trial{runtime: r, space: "validation-" + rand.Text()}, nil
}

func (t *Trial) Build(ctx context.Context, data *Dataset) (State, error) {
	if t.runtime == nil || data == nil {
		return State{}, errors.New("validation requires an open trial and a dataset")
	}
	s := State{Space: t.space, Backend: "both", Model: Model, Format: Format}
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
	// A failed embedding batch may have committed vectors but no node rows.
	if t.space != "" {
		_, e := t.runtime.vectors.db.Exec(ctx, "DELETE FROM genesis_vectors WHERE space=$1", t.space)
		err = errors.Join(err, e)
	}
	return err
}

type Fingerprint struct {
	Nodes   string `json:"nodes_sha256"`
	Edges   string `json:"edges_sha256"`
	Entries string `json:"entries_sha256"`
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
		enc := json.NewEncoder(h)
		for _, row := range rows {
			if err := enc.Encode(row.Values); err != nil {
				return f, err
			}
		}
		*q.out = fmt.Sprintf("%x", h.Sum(nil))
	}
	rows, err := t.runtime.vectors.db.Query(ctx, `SELECT id,kind,doc,block,revision,path,label,body,draft,hash FROM genesis_nodes WHERE space=$1 AND generation=$2 ORDER BY id`, t.space, s.Generation)
	if err != nil {
		return f, err
	}
	defer rows.Close()
	h := sha256.New()
	enc := json.NewEncoder(h)
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return f, err
		}
		if err = enc.Encode(values); err != nil {
			return f, err
		}
	}
	f.Entries = fmt.Sprintf("%x", h.Sum(nil))
	return f, rows.Err()
}

const VectorTolerance = 0.0001

// The incremental and clean lanes may encode the same text in different
// batches, so compare cosine distance rather than serialized floating points.
func (t *Trial) CompareVectors(ctx context.Context, other *Trial) (matched, outside int, maxDistance float64, err error) {
	if !t.ready() || !other.ready() {
		return 0, 0, 0, errNoTrial
	}
	a, b := t.states[len(t.states)-1], other.states[len(other.states)-1]
	err = t.runtime.vectors.db.QueryRow(ctx, `SELECT count(*),count(*) FILTER (WHERE distance > $5),coalesce(max(distance),0)
 FROM (SELECT va.embedding <=> vb.embedding AS distance
 FROM genesis_nodes a JOIN genesis_nodes b ON b.id=a.id AND b.hash=a.hash
 JOIN genesis_vectors va ON va.space=a.space AND va.hash=a.hash
 JOIN genesis_vectors vb ON vb.space=b.space AND vb.hash=b.hash
 WHERE a.space=$1 AND a.generation=$2 AND b.space=$3 AND b.generation=$4) AS pairs`, a.Space, a.Generation, b.Space, b.Generation, VectorTolerance).Scan(&matched, &outside, &maxDistance)
	return
}

func (t *Trial) Search(ctx context.Context, q string, limit int, vectorsOnly bool) ([]Hit, error) {
	if !t.ready() {
		return nil, errNoTrial
	}
	s := t.states[len(t.states)-1]
	if vectorsOnly {
		return (Retriever{Index: t.runtime.vectors}).Search(ctx, s, q, limit, false)
	}
	return t.runtime.Search(ctx, s, q, limit, false)
}

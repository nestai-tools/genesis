package indexes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

type Semantic struct {
	db    *pgx.Conn
	token string
}

const paradeAvailable = `EXISTS (
 SELECT FROM pg_available_extensions WHERE name='pg_search'
   AND coalesce(installed_version,default_version) LIKE '0.28.%'
)`

// All workspaces share one schema. Serialize first-time DDL independently
// of the longer per-space lock held while computing embeddings.
const schema = `SELECT pg_advisory_xact_lock(19471, 5);
CREATE EXTENSION IF NOT EXISTS vector;
CREATE TABLE IF NOT EXISTS genesis_vectors (
 space text NOT NULL, hash text NOT NULL, embedding vector NOT NULL, PRIMARY KEY(space,hash)
);
-- A live E5 generation and its Qwen replacement must coexist until publish.
-- Hash keys already include the encoder version. Validate width per generation.
DO $$
BEGIN
 IF EXISTS (SELECT FROM pg_attribute WHERE attrelid='genesis_vectors'::regclass
            AND attname='embedding' AND atttypmod >= 0) THEN
   ALTER TABLE genesis_vectors ALTER COLUMN embedding TYPE vector;
 END IF;
END $$;
CREATE TABLE IF NOT EXISTS genesis_nodes (
 space text NOT NULL, generation text NOT NULL, id text NOT NULL, kind text NOT NULL,
 doc text NOT NULL, block int NOT NULL, revision int NOT NULL, path text NOT NULL,
 label text NOT NULL, body text NOT NULL, draft boolean NOT NULL, hash text NOT NULL,
 search tsvector GENERATED ALWAYS AS (to_tsvector('simple',label||' '||body)) STORED,
 PRIMARY KEY(space,generation,id)
);
CREATE INDEX IF NOT EXISTS genesis_text_idx ON genesis_nodes USING gin(search);
CREATE INDEX IF NOT EXISTS genesis_kind_idx ON genesis_nodes(space,generation,kind);` + textIndex

const textIndex = `
DO $$
BEGIN
 IF to_regclass('genesis_bm25_idx') IS NULL AND ` + paradeAvailable + ` THEN
   CREATE EXTENSION IF NOT EXISTS pg_search;
   ALTER TABLE genesis_nodes ADD COLUMN IF NOT EXISTS search_id bigint GENERATED ALWAYS AS IDENTITY;
   CREATE UNIQUE INDEX IF NOT EXISTS genesis_search_id_idx ON genesis_nodes(search_id);
   CREATE INDEX genesis_bm25_idx ON genesis_nodes USING paradedb
     (search_id,body,(space::pdb.literal),(generation::pdb.literal),draft,(id::pdb.literal));
 END IF;
END $$;`

// EnsureTextIndex upgrades a current generation after the PostgreSQL image
// changes. Only an explicit build may request DDL, never status or retrieval.
func (r *Runtime) EnsureTextIndex(ctx context.Context) error {
	if r.vectors == nil {
		return nil
	}
	_, err := r.vectors.db.Exec(ctx, "SELECT pg_advisory_xact_lock(19471, 5);"+textIndex)
	return err
}

func openSemantic(ctx context.Context, password, token string) (*Semantic, error) {
	if password == "" || token == "" {
		return nil, errors.New("missing Genesis PostgreSQL or embedding credentials")
	}
	cfg, err := pgx.ParseConfig("postgres://genesis@127.0.0.1:15432/genesis?sslmode=disable&connect_timeout=6")
	if err != nil {
		return nil, err
	}
	cfg.Password = password
	db, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect local pgvector: %w", err)
	}
	return &Semantic{db, token}, nil
}
func (v *Semantic) Close() { v.db.Close(context.Background()) }

var localHTTP = &http.Client{Timeout: 120 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (v *Semantic) embed(ctx context.Context, texts []string, query bool) ([]string, error) {
	body, err := json.Marshal(map[string]any{"texts": texts, "query": query})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "http://127.0.0.1:18091/embed", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+v.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := localHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%w: local Qwen3 returned %s", ErrUnavailable, resp.Status)
	}
	var reply struct {
		Model   string
		Vectors [][]float32
	}
	if err = json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return nil, err
	}
	if reply.Model != Model {
		return nil, fmt.Errorf("incompatible local encoder: expected %s, got %q, update the embeddings service with genesis services start", Model, reply.Model)
	}
	if len(reply.Vectors) != len(texts) {
		return nil, errors.New("unexpected embedding vector count")
	}
	out := make([]string, len(texts))
	for i, x := range reply.Vectors {
		if err := validateVector(x); err != nil {
			return nil, fmt.Errorf("embedding %d: %w", i, err)
		}
		data, err := json.Marshal(x)
		if err != nil {
			return nil, err
		}
		out[i] = string(data)
	}
	return out, nil
}

func validateVector(x []float32) error {
	if len(x) != Dimensions {
		return fmt.Errorf("expected %d values, got %d", Dimensions, len(x))
	}
	var sum float64
	for _, f := range x {
		sum += float64(f) * float64(f)
	}
	if math.IsNaN(sum) || math.Abs(sum-1) > 0.001 {
		return errors.New("expected a normalized embedding")
	}
	return nil
}

// Protect per-workspace vector reuse and garbage collection across concurrent publishers.
func (v *Semantic) lock(ctx context.Context, space string) (func(), error) {
	if _, err := v.db.Exec(ctx, "SELECT pg_advisory_lock(hashtextextended($1, 0))", space); err != nil {
		return nil, err
	}
	return func() {
		_, _ = v.db.Exec(context.Background(), "SELECT pg_advisory_unlock(hashtextextended($1, 0))", space)
	}, nil
}
func (v *Semantic) Build(ctx context.Context, s *State, d *Dataset) error {
	unlock, err := v.lock(ctx, s.Space)
	if err != nil {
		return err
	}
	defer unlock()
	if !d.validation {
		if _, err := v.db.Exec(ctx, schema); err != nil {
			return err
		}
	}
	rows, err := v.db.Query(ctx, "SELECT hash FROM genesis_vectors WHERE space=$1 AND vector_dims(embedding)=$2", s.Space, Dimensions)
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			rows.Close()
			return err
		}
		known[key] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	entries := make([]Node, 0, s.Entries)
	for _, n := range d.Nodes {
		if n.Entry() {
			entries = append(entries, n)
		}
	}
	var keys []string
	inputs := map[string]string{}
	hashes := make([]string, len(entries))
	for i, n := range entries {
		if n.Text == "" {
			continue
		}
		k := Hash(Model + "\x00" + n.Text)
		hashes[i] = k
		if known[k] || inputs[k] != "" {
			s.Reused++
			continue
		}
		inputs[k] = n.Text
		keys = append(keys, k)
	}
	// Commit verified embeddings in small batches. Restarting a failed build
	// reuses vectors even when the visible generation has not changed yet.
	batches := embeddingBatches(keys, inputs)
	if d.Progress != nil {
		d.Progress(0, len(batches))
	}
	for i, batch := range batches {
		if err := d.checkpoint(ctx); err != nil {
			return err
		}
		texts := make([]string, len(batch))
		for i, k := range batch {
			texts[i] = inputs[k]
		}
		vecs, err := v.embed(ctx, texts, false)
		if err != nil {
			return err
		}
		_, err = v.db.Exec(ctx, `INSERT INTO genesis_vectors SELECT $1,k,e::vector FROM unnest($2::text[],$3::text[]) u(k,e) ON CONFLICT (space,hash) DO UPDATE SET embedding=EXCLUDED.embedding WHERE vector_dims(genesis_vectors.embedding)<>vector_dims(EXCLUDED.embedding)`, s.Space, batch, vecs)
		if err != nil {
			return err
		}
		s.Embedded += len(batch)
		if d.Progress != nil {
			d.Progress(i+1, len(batches))
		}
	}
	_, err = v.db.CopyFrom(ctx, pgx.Identifier{"genesis_nodes"}, []string{"space", "generation", "id", "kind", "doc", "block", "revision", "path", "label", "body", "draft", "hash"}, pgx.CopyFromSlice(len(entries), func(i int) ([]any, error) {
		n := entries[i]
		return []any{s.Space, s.Generation, n.ID, n.Kind, n.Doc, n.Block, n.Revision, n.Path, n.Label, n.Text, n.Draft, hashes[i]}, nil
	}))
	return err
}

// Limit the amount of work per HTTP call. Sorting by length reduces padding
// in the encoder, especially for the last batch of long section summaries.
func embeddingBatches(keys []string, inputs map[string]string) [][]string {
	slices.SortStableFunc(keys, func(a, b string) int { return len(inputs[a]) - len(inputs[b]) })
	var batches [][]string
	for len(keys) > 0 {
		count, size := 1, len(inputs[keys[0]])
		for count < min(len(keys), 64) && size+len(inputs[keys[count]]) <= 8192 {
			size += len(inputs[keys[count]])
			count++
		}
		batches = append(batches, keys[:count:count])
		keys = keys[count:]
	}
	return batches
}

func (v *Semantic) Validate(ctx context.Context, s State) error {
	if s.Model != Model {
		return errors.New("embedding model changed, run genesis project indexes")
	}
	var n int
	err := v.db.QueryRow(ctx, `SELECT count(*) FROM genesis_nodes n LEFT JOIN genesis_vectors v USING(space,hash) WHERE n.space=$1 AND n.generation=$2 AND (n.hash='' OR vector_dims(v.embedding)=$3)`, s.Space, s.Generation, Dimensions).Scan(&n)
	if err == nil && n != s.Entries {
		return fmt.Errorf("pgvector generation incomplete: %d of %d entries", n, s.Entries)
	}
	return err
}
func (v *Semantic) Drop(ctx context.Context, s State) error {
	unlock, err := v.lock(ctx, s.Space)
	if err != nil {
		return err
	}
	defer unlock()
	tag, err := v.db.Exec(ctx, "DELETE FROM genesis_nodes WHERE space=$1 AND generation=$2", s.Space, s.Generation)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	// Only prune after retiring a generation, never on a partial model run.
	_, err = v.db.Exec(ctx, `DELETE FROM genesis_vectors v WHERE v.space=$1
      AND NOT EXISTS(SELECT FROM genesis_nodes n WHERE n.space=v.space AND n.hash=v.hash)`, s.Space)
	return err
}

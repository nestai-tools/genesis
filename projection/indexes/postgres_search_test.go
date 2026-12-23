package indexes

import (
	"crypto/rand"
	"os"
	"testing"
)

// Exercise the actual PG17 migrations, pgx prepared statements, encoder and
// filters with a separate random namespace. No workspace receipt is touched.
func TestPostgresCandidateIsolation(t *testing.T) {
	if os.Getenv("GENESIS_TEST_INDEXES") != "1" {
		t.Skip("requires local PostgreSQL and Qwen3")
	}
	ctx := t.Context()
	r, err := Open(ctx, "pgvector")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	v := r.vectors
	var states []State
	defer func() {
		for _, s := range states {
			if err := r.Drop(ctx, s); err != nil {
				t.Error(err)
			}
		}
	}()
	for i, id := range []string{"current", "retired", "unrelated"} {
		s := State{Space: "test-" + rand.Text(), Format: Format, Model: Model, Backend: "pgvector"}
		if i == 1 {
			s.Space = states[0].Space
		}
		d := Dataset{Nodes: []Node{
			{ID: id, Kind: "block", Text: "wysokość opłaty administracyjnej", Doc: "doc", Block: 2},
			{ID: "draft", Kind: "assertion", Text: "opłaty", Doc: "doc", Block: 3, Draft: true},
		}}
		if err := r.Build(ctx, &s, &d); err != nil {
			t.Fatal(err)
		}
		states = append(states, s)
	}
	s := states[0]
	var bm25 bool
	if err = v.db.QueryRow(ctx, "SELECT to_regclass('genesis_bm25_idx') IS NOT NULL").Scan(&bm25); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("GENESIS_TEST_PARADEDB") == "1" && !bm25 {
		t.Fatal("missing ParadeDB index")
	}
	for i := range 8 {
		draft := i%2 == 1
		hits, err := v.lexical(ctx, s, "opłaty", 50, draft)
		if err != nil || len(hits) == 0 || (hits[0].Via == "bm25") != bm25 || !draft && (len(hits) != 1 || hits[0].ID != "current") || draft && len(hits) != 2 {
			t.Fatal(i, hits, err)
		}
	}
	fts, err := v.candidates(ctx, s, ftsSQL, "fts", "opłaty OR inne", 10, false)
	if err != nil || len(fts) != 1 || fts[0].ID != "current" {
		t.Fatal(fts, err)
	}
	found, err := v.Candidates(ctx, s, "opłaty", 1, false)
	if err != nil || len(found.Lexical) != 1 || found.Lexical[0].ID != "current" || len(found.Vector) != 1 || found.Vector[0].ID != "current" {
		t.Fatal(found, err)
	}
	// The lexical route can still return a verified address during encoder downtime.
	offline := Semantic{db: v.db, token: "invalid-test-token"}
	found, err = offline.Candidates(ctx, s, "opłaty", 1, false)
	if err != nil || len(found.Lexical) != 1 || len(found.Vector) != 0 {
		t.Fatal(found, err)
	}
}

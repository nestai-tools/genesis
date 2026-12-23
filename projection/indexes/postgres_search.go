package indexes

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Scope both ordered scans before LIMIT. The literal columns and C collation
// let ParadeDB push the tie-break into its Top K scan.
const bm25SQL = `SELECT id,kind,doc,block,revision,path,label,body,draft,pdb.score(search_id) AS score
 FROM genesis_nodes
 WHERE space=$1 AND generation=$2 AND body ||| $3 AND ($4 OR NOT draft)
 ORDER BY score DESC,id COLLATE "C" LIMIT $5`

const ftsSQL = `SELECT id,kind,doc,block,revision,path,label,body,draft,ts_rank_cd(search,q,32) AS score
 FROM genesis_nodes, websearch_to_tsquery('simple',$3) q
 WHERE space=$1 AND generation=$2 AND search @@ q AND ($4 OR NOT draft)
 ORDER BY score DESC,id COLLATE "C" LIMIT $5`

const vectorSQL = `SELECT id,kind,doc,block,revision,path,label,body,draft,1-(embedding <=> $3::vector) AS score
 FROM genesis_nodes JOIN genesis_vectors USING(space,hash)
 WHERE space=$1 AND generation=$2 AND ($4 OR NOT draft)
 ORDER BY score DESC,id COLLATE "C" LIMIT $5`

func (v *Semantic) candidates(ctx context.Context, s State, sql, via, query string, limit int, draft bool) ([]Hit, error) {
	// A generic prepared plan can drop the ParadeDB scan after five calls,
	// leaving pdb.score without an executor. Bind parameters on each search.
	rows, err := v.db.Query(ctx, sql, pgx.QueryExecModeExec, s.Space, s.Generation, query, draft, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Hit
	for rows.Next() {
		h := Hit{Via: via}
		if err := rows.Scan(&h.ID, &h.Kind, &h.Doc, &h.Block, &h.Revision, &h.Path, &h.Label, &h.Text, &h.Draft, &h.Score); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (v *Semantic) lexical(ctx context.Context, s State, q string, limit int, draft bool) ([]Hit, error) {
	var bm25 bool
	if err := v.db.QueryRow(ctx, "SELECT to_regclass('genesis_bm25_idx') IS NOT NULL").Scan(&bm25); err != nil {
		return nil, err
	}
	if bm25 {
		return v.candidates(ctx, s, bm25SQL, "bm25", q, limit, draft)
	}
	// Older PG17 installations have the same GIN column as new builds.
	terms := strings.Join(strings.Fields(norm(q)), " OR ")
	return v.candidates(ctx, s, ftsSQL, "fts", terms, limit, draft)
}

func (v *Semantic) Candidates(ctx context.Context, s State, q string, limit int, draft bool) (Candidates, error) {
	var found Candidates
	if s.Model != Model {
		return found, errors.New("embedding model changed, run genesis project indexes")
	}
	var err error
	found.Lexical, err = v.lexical(ctx, s, q, limit, draft)
	if err != nil {
		return found, err
	}
	vec, err := v.embed(ctx, []string{q}, true)
	if err != nil {
		if ctx.Err() != nil {
			return Candidates{}, ctx.Err()
		}
		if len(found.Lexical) > 0 {
			return found, nil
		}
		return found, err
	}
	found.Vector, err = v.candidates(ctx, s, vectorSQL, "vector", vec[0], limit, draft)
	return found, err
}

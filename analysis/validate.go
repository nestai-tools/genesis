package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

type ValidateOptions struct {
	Commits, Queries []string
	Indexes          bool
	Limit            int
	Progress         func(string)
}

// ValidationIndex reports work done in a disposable generation. Never return
// a database receipt that could be mistaken for an active workspace index.
type ValidationIndex struct {
	Model    string `json:"model"`
	Nodes    int    `json:"nodes"`
	Edges    int    `json:"edges"`
	Entries  int    `json:"search_entries"`
	Embedded int    `json:"embedded"`
	Reused   int    `json:"reused"`
}

type ValidationStep struct {
	Commit         string           `json:"commit"`
	Snapshot       string           `json:"snapshot_sha256"`
	Counts         Counts           `json:"counts"`
	LostIDs        Counts           `json:"removed_ids"`
	ActiveEvidence int              `json:"active_evidence"`
	Pages          int              `json:"pages"`
	Built          int              `json:"built"`
	Reused         int              `json:"reused"`
	Changed        int              `json:"changed"`
	Removed        int              `json:"removed"`
	RestoreMS      int64            `json:"restore_ms"`
	DocumentsMS    int64            `json:"document_build_ms"`
	ProjectionMS   int64            `json:"projection_ms"`
	IndexMS        int64            `json:"index_ms,omitempty"`
	Index          *ValidationIndex `json:"index,omitempty"`
}
type QueryCheck struct {
	Query       string   `json:"query"`
	Via         string   `json:"via"`
	Hits        int      `json:"hits"`
	First       string   `json:"first_id,omitempty"`
	Digest      string   `json:"results_sha256"`
	OtherDigest string   `json:"full_results_sha256,omitempty"`
	IDs         []string `json:"ids,omitempty"`
	FullIDs     []string `json:"full_ids,omitempty"`
}
type ValidationResult struct {
	Status           string               `json:"status"`
	Steps            []ValidationStep     `json:"incremental"`
	Full             ValidationStep       `json:"full"`
	Repeat           ValidationStep       `json:"repeat"`
	NoCommit         bool                 `json:"unchanged_head"`
	Published        string               `json:"published_views"`
	Files            int                  `json:"files"`
	Documents        int                  `json:"document_files"`
	Digest           string               `json:"files_sha256"`
	FullDigest       string               `json:"full_files_sha256"`
	Fingerprint      *indexes.Fingerprint `json:"indexes,omitempty"`
	FullFingerprint  *indexes.Fingerprint `json:"full_indexes,omitempty"`
	MatchedVectors   int                  `json:"matched_vectors,omitempty"`
	OutsideTolerance int                  `json:"vectors_outside_tolerance"`
	Tolerance        float64              `json:"cosine_tolerance,omitempty"`
	MaxDistance      float64              `json:"max_cosine_distance"`
	Limit            int                  `json:"query_limit"`
	Queries          []QueryCheck         `json:"queries,omitempty"`
	Differences      []string             `json:"differences"`
}

type replayLane struct {
	*workspace.Replay
	trial   *indexes.Trial
	prev    delta
	dataset *indexes.Dataset
}

func (l *replayLane) close() error {
	var err error
	if l.trial != nil {
		err = l.trial.Close()
	}
	return errors.Join(err, l.Replay.Close())
}

func buildKnowledge(ctx context.Context, r *workspace.Replay, full bool, step *ValidationStep) error {
	start := time.Now()
	p, err := ProjectKnowledge(ctx, r.Root(), false, full)
	step.ProjectionMS = time.Since(start).Milliseconds()
	step.Snapshot, step.Pages, step.Built, step.Reused = p.Snapshot, p.Pages, p.Built, p.Reused
	step.Changed, step.Removed = len(p.Changed), len(p.Removed)
	return err
}

func (l *replayLane) apply(ctx context.Context, sha string, full bool, opts ValidateOptions) (ValidationStep, error) {
	s := ValidationStep{Commit: sha}
	start := time.Now()
	if err := l.Restore(ctx, sha, full); err != nil {
		return s, err
	}
	s.RestoreMS = time.Since(start).Milliseconds()
	dir, err := os.OpenRoot(l.Root())
	if err != nil {
		return s, err
	}
	defer dir.Close()
	if full {
		start = time.Now()
		docs, err := workspace.List(l.Root(), nil)
		if err != nil {
			return s, err
		}
		for _, doc := range docs {
			if err = ctx.Err(); err != nil {
				return s, err
			}
			name := fmt.Sprintf("projection-inputs/enhanced-document/%s/r%d/structure.json", doc.ID, doc.LatestRevision)
			if _, err := dir.Stat(name); os.IsNotExist(err) {
				continue
			} else if err != nil {
				return s, err
			}
			if _, err = Project(l.Root(), doc.ID); err != nil {
				return s, err
			}
		}
		s.DocumentsMS = time.Since(start).Milliseconds()
	}
	if err = buildKnowledge(ctx, l.Replay, full, &s); err != nil {
		return s, err
	}
	inv, err := readInventory(ctx, dir)
	if err != nil {
		return s, err
	}
	if len(inv.graph.Artifacts) == 0 {
		return s, errors.New("no committed accepted artifacts at this checkpoint")
	}
	for _, d := range inv.Documents {
		if d.StructureSHA != "" && !d.Markdown {
			return s, fmt.Errorf("missing or stale document Markdown for %s", d.ID)
		}
	}
	v, err := makeView(ctx, dir, inv.graph, nil, edition{}, nil)
	if err != nil {
		return s, err
	}
	if v.Snapshot != s.Snapshot {
		return s, errors.New("snapshot changed during validation")
	}
	s.Counts, s.ActiveEvidence = inv.Counts, inv.ActiveEvidence
	s.LostIDs = countRemoved(l.prev, inv.graph)
	l.prev = inv.graph
	l.dataset, err = indexData(ctx, dir, inv, v)
	if err != nil {
		return s, err
	}
	if opts.Indexes {
		if l.trial == nil {
			l.trial, err = indexes.NewTrial(ctx)
			if err != nil {
				return s, err
			}
		}
		if opts.Progress != nil {
			opts.Progress(fmt.Sprintf("  Neo4j · %d nodes · %d edges", len(l.dataset.Nodes), len(l.dataset.Edges)))
			l.dataset.Progress = func(done, total int) {
				if total > 0 && (done == 0 || done == total || done*10/total != (done-1)*10/total) {
					opts.Progress(fmt.Sprintf("  Qwen3 · %d/%d batches", done, total))
				}
			}
		}
		start = time.Now()
		idx, err := l.trial.Build(ctx, l.dataset)
		if err != nil {
			return s, err
		}
		s.IndexMS = time.Since(start).Milliseconds()
		s.Index = &ValidationIndex{Model: idx.Model, Nodes: idx.Nodes, Edges: idx.Edges, Entries: idx.Entries, Embedded: idx.Embedded, Reused: idx.Reused}
	}
	return s, nil
}

func missingIDs[T any](before, after []T, id func(T) string) int {
	existing := map[string]bool{}
	for _, v := range after {
		existing[id(v)] = true
	}
	n := 0
	for _, v := range before {
		if !existing[id(v)] {
			n++
		}
	}
	return n
}

// Retirements between editions may be intentional. Mismatches between
// builds of the same edition are always errors.
func countRemoved(a, b delta) Counts {
	return Counts{
		Artifacts:  missingIDs(a.Artifacts, b.Artifacts, func(x artifact) string { return x.ID }),
		Mentions:   missingIDs(a.Mentions, b.Mentions, func(x mention) string { return x.ID }),
		Assertions: missingIDs(a.Assertions, b.Assertions, func(x assertion) string { return x.ID }),
		Relations:  missingIDs(a.Relations, b.Relations, func(x relation) string { return x.ID }),
		Evidence:   missingIDs(a.Evidence, b.Evidence, func(x evidence) string { return x.ID }),
	}
}

func fileHashes(root string) (map[string]string, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	out := map[string]string{}
	for _, folder := range []string{"projections", "documents"} {
		err = fs.WalkDir(dir.FS(), folder, func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if folder == "documents" {
				p := strings.SplitN(name, "/", 3)
				if len(p) < 3 {
					return nil
				}
				switch p[2] {
				case "manifest.json", "content.md", "extraction.json", "validation.json", "index.md":
				default:
					if path.Dir(p[2]) != "sections" || !strings.HasSuffix(name, ".md") {
						return nil
					}
				}
			}
			raw, err := dir.ReadFile(name)
			if err != nil {
				return err
			}
			out[name] = digest(raw)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func compareFiles(a, b map[string]string, r *ValidationResult) {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	r.Files, r.Digest, r.FullDigest = len(a), digest(left), digest(right)
	for name, hash := range a {
		if strings.HasPrefix(name, "documents/") {
			r.Documents++
		}
		if b[name] != hash {
			r.Differences = append(r.Differences, name)
		}
	}
	for name := range b {
		if _, ok := a[name]; !ok {
			r.Differences = append(r.Differences, name)
		}
	}
	slices.Sort(r.Differences)
}

func (l *replayLane) probe(ctx context.Context, q, via string, n int) (QueryCheck, error) {
	result := QueryCheck{Query: q, Via: via}
	var hits []indexes.Hit
	var err error
	if via == "markdown" {
		hits = l.dataset.Lookup(q, n, false)
	} else {
		hits, err = l.trial.Search(ctx, q, n, via == "pgvector")
	}
	if err != nil {
		return result, err
	}
	dir, err := os.OpenRoot(l.Root())
	if err != nil {
		return result, err
	}
	defer dir.Close()
	if err = hydrate(dir, hits, false); err != nil {
		return result, err
	}
	result.Hits = len(hits)
	if len(hits) > 0 {
		result.First = hits[0].ID
	}
	for i := range hits {
		result.IDs = append(result.IDs, hits[i].ID)
		hits[i].Score = 0
	}
	raw, err := json.Marshal(hits)
	result.Digest = digest(raw)
	return result, err
}

func (r *ValidationResult) compare(ctx context.Context, a, b *replayLane, opts ValidateOptions) error {
	files, err := fileHashes(a.Root())
	if err != nil {
		return err
	}
	fresh, err := fileHashes(b.Root())
	if err != nil {
		return err
	}
	compareFiles(files, fresh, r)
	last := r.Steps[len(r.Steps)-1]
	var pages []string
	for p := range fresh {
		if strings.HasPrefix(p, "projections/") {
			pages = append(pages, p)
		}
	}
	slices.Sort(pages)
	found, diff, err := b.PublishedDiff(last.Commit, pages)
	if err != nil {
		return err
	}
	switch {
	case !found:
		r.Published = "absent"
	case len(diff) > 0:
		r.Published = "different"
		r.Differences = append(r.Differences, diff...)
	default:
		r.Published = "current"
	}
	if last.Counts != r.Full.Counts || last.Snapshot != r.Full.Snapshot || last.ActiveEvidence != r.Full.ActiveEvidence {
		r.Differences = append(r.Differences, "knowledge snapshot")
	}
	modes := []string{"markdown"}
	if opts.Indexes {
		modes = append(modes, "pgvector", "both")
		left, err := a.trial.Fingerprint(ctx)
		if err != nil {
			return err
		}
		right, err := b.trial.Fingerprint(ctx)
		if err != nil {
			return err
		}
		r.Fingerprint, r.FullFingerprint = &left, &right
		if left.Nodes != right.Nodes {
			r.Differences = append(r.Differences, "Neo4j nodes")
		}
		if left.Edges != right.Edges {
			r.Differences = append(r.Differences, "Neo4j edges")
		}
		if left.Entries != right.Entries {
			r.Differences = append(r.Differences, "pgvector entries")
		}
		r.Tolerance = indexes.VectorTolerance
		r.MatchedVectors, r.OutsideTolerance, r.MaxDistance, err = a.trial.CompareVectors(ctx, b.trial)
		if err != nil {
			return err
		}
		if r.MatchedVectors != last.Index.Entries || r.MatchedVectors != r.Full.Index.Entries || math.IsNaN(r.MaxDistance) || r.OutsideTolerance > 0 {
			r.Differences = append(r.Differences, "pgvector embeddings")
		}
	}
	if len(opts.Queries) == 0 {
		opts.Queries = []string{a.prev.Artifacts[0].Label}
	}
	for _, q := range opts.Queries {
		for _, via := range modes {
			x, err := a.probe(ctx, q, via, opts.Limit)
			if err != nil {
				return err
			}
			y, err := b.probe(ctx, q, via, opts.Limit)
			if err != nil {
				return err
			}
			if x.Digest != y.Digest {
				x.OtherDigest = y.Digest
				x.FullIDs = y.IDs
				r.Differences = append(r.Differences, via+" query: "+q)
			} else {
				x.IDs = nil
			}
			r.Queries = append(r.Queries, x)
		}
	}
	head, err := a.Head()
	if err != nil {
		return err
	}
	r.Repeat = ValidationStep{Commit: last.Commit, Counts: last.Counts, ActiveEvidence: last.ActiveEvidence}
	if err = buildKnowledge(ctx, a.Replay, false, &r.Repeat); err != nil {
		return err
	}
	after, err := a.Head()
	if err != nil {
		return err
	}
	r.NoCommit = head == after
	again, err := fileHashes(a.Root())
	if err != nil {
		return err
	}
	if !r.NoCommit || r.Repeat.Built != 0 || r.Repeat.Reused != last.Pages || r.Repeat.Changed+r.Repeat.Removed != 0 || !maps.Equal(files, again) {
		r.Differences = append(r.Differences, "non-idempotent repeat")
	}
	return nil
}

// ValidateProjections compares an ordered replay against an independent
// rebuild at the final commit. Neither lane invokes an AI provider.
func ValidateProjections(ctx context.Context, root string, opts ValidateOptions) (r ValidationResult, err error) {
	if opts.Limit == 0 {
		opts.Limit = 12
	}
	if opts.Limit < 1 || opts.Limit > 200 {
		return r, fmt.Errorf("expected limit 1..200")
	}
	for _, q := range opts.Queries {
		if strings.TrimSpace(q) == "" {
			return r, fmt.Errorf("empty query")
		}
	}
	refs, err := workspace.ValidationHistory(root, opts.Commits)
	if err != nil {
		return r, err
	}
	r.Status, r.Limit, r.Differences = "running", opts.Limit, []string{}
	a, b := &replayLane{}, &replayLane{}
	for _, lane := range []*replayLane{a, b} {
		lane.Replay, err = workspace.NewReplay(root)
		if err != nil {
			return r, err
		}
		defer func() { err = errors.Join(err, lane.close()) }()
	}
	for i, sha := range refs {
		if opts.Progress != nil {
			opts.Progress(fmt.Sprintf("Replay %d/%d · %.12s", i+1, len(refs), sha))
		}
		step, e := a.apply(ctx, sha, false, opts)
		if e != nil {
			return r, fmt.Errorf("replay %.12s: %w", sha, e)
		}
		r.Steps = append(r.Steps, step)
	}
	sha := refs[len(refs)-1]
	if opts.Progress != nil {
		opts.Progress(fmt.Sprintf("Full rebuild · %.12s", sha))
	}
	r.Full, err = b.apply(ctx, sha, true, opts)
	if err != nil {
		return r, fmt.Errorf("rebuild %.12s: %w", sha, err)
	}
	if opts.Progress != nil {
		opts.Progress("Comparing outputs and testing repeat build")
	}
	if err = r.compare(ctx, a, b, opts); err != nil {
		return r, err
	}
	r.Status = "passed"
	if len(r.Differences) > 0 {
		r.Status = "failed"
	}
	return r, nil
}

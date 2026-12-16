package analysis

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nestai-tools/genesis/internal/workspace"
)

// Progress describes one stage of one process invocation. It contains no
// source text, model output, prompts or tickets. A batch counts after validation.
type Progress struct {
	Model        *Settings      `json:"model,omitempty"`
	RunID        string         `json:"run_id"`
	Phase        string         `json:"phase"`
	Stage        string         `json:"stage"`
	Started      time.Time      `json:"started_at,omitzero"`
	StageStarted time.Time      `json:"stage_started_at,omitzero"`
	LastBatchAt  time.Time      `json:"last_batch_at,omitzero"`
	Updated      time.Time      `json:"updated_at"`
	Tasks        []TaskProgress `json:"tasks"`
	Workers      int            `json:"workers,omitempty"`
}

type WorkerProgress struct {
	ID        int       `json:"id"`
	Batch     int       `json:"batch"`
	Started   time.Time `json:"started_at"`
	Block     int       `json:"block,omitempty"`
	FirstRow  int       `json:"first_row,omitempty"`
	LastRow   int       `json:"last_row,omitempty"`
	TotalRows int       `json:"total_rows,omitempty"`
}

type TaskProgress struct {
	GlobalTypes  int               `json:"global_schema_types,omitempty"`
	Revision     int               `json:"revision,omitempty"`
	StructureSHA string            `json:"structure_sha256,omitempty"`
	Extracted    Counts            `json:"extracted,omitzero"`
	Check        CheckProgress     `json:"crosscheck,omitzero"`
	Synthesis    SynthesisProgress `json:"synthesis,omitzero"`
	Discovery    DiscoveryProgress `json:"discovery,omitzero"`
	Review       ReviewProgress    `json:"review,omitzero"`
	ID           string            `json:"document_id,omitempty"`
	Total        int               `json:"total_batches"`
	Done         int               `json:"validated_batches"`
	Reused       int               `json:"reused_batches"`
	Sections     int               `json:"draft_sections,omitempty"`
	Finished     bool              `json:"finished"`
	Cells        string            `json:"batches,omitempty"`
	Active       []WorkerProgress  `json:"active,omitempty"`
	Retries      int               `json:"retries,omitempty"`
	Splits       int               `json:"splits,omitempty"`
	Blocked      []BlockedBatch    `json:"blocked,omitempty"`
}

// MergeReview returns the dependent checks of identity review. Its eventual
// number of extra calls depends on earlier answers, so no batch ETA is known.
func (p *Progress) MergeReview() *TaskProgress {
	if p == nil || p.Stage != "knowledge.review" || len(p.Tasks) != 1 {
		return nil
	}
	t := &p.Tasks[0]
	if t.Review.Rechecks <= 0 || t.Review.Rechecks >= t.Total {
		return nil
	}
	return t
}

func (t TaskProgress) Rechecked() int {
	return max(0, t.Review.Rechecks-(t.Total-t.Done))
}

// Older producers appended a retry tile for every merge recheck, even on
// its first attempt. Only adjust complete first passes with that exact layout.
func (p *Progress) readLegacyReview() {
	if p.Stage != "knowledge.review" || len(p.Tasks) != 1 {
		return
	}
	t := &p.Tasks[0]
	r := &t.Review
	if r.Rechecks != 0 || r.Candidates <= 0 || r.Reviewed != r.Candidates || len(t.Cells) != t.Total {
		return
	}
	const oldBatchSize = 12
	base := 1 + (r.Candidates-1)/oldBatchSize
	extra := t.Total - base
	if extra <= 0 || extra > r.Candidates || t.Retries < extra || t.Done < t.Total-1 || strings.Trim(t.Cells[:base], "cd") != "" {
		return
	}
	r.Rechecks = extra
	t.Retries -= extra
	if t.Cells[t.Total-1] == '!' {
		state := "q"
		if len(t.Active) > 0 {
			state = "r"
		}
		t.Cells = t.Cells[:t.Total-1] + state
	}
}

type progressKey struct{}
type taskKey struct{}

// WithProgress delivers serialized snapshots, including when several documents
// are being processed concurrently. Consumers should return promptly.
func WithProgress(ctx context.Context, observe func(Progress)) context.Context {
	return context.WithValue(ctx, progressKey{}, observe)
}

type progressTracker struct {
	mu       sync.Mutex
	snapshot Progress
	observe  func(Progress)
	dir      *os.Root
}
type taskReporter struct {
	tracker *progressTracker
	index   int
}

const progressPath = ".genesis/progress.json"

// ReadProgress is cheap enough for a terminal to poll without holding the
// publication lock or rebuilding the knowledge graph on every tick.
func ReadProgress(root string) (*Progress, error) {
	return WorkspaceStatus{}.LiveProgress(root)
}

// LiveProgress reuses validated batch totals from Status when a supervisor
// only supplies a count of knowledge replies for the whole workspace.
func (s WorkspaceStatus) LiveProgress(root string) (*Progress, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	raw, err := dir.ReadFile(progressPath)
	var p Progress
	if errors.Is(err, fs.ErrNotExist) {
		p = s.supervisedProgress(dir)
		if p.Updated.IsZero() {
			return nil, nil
		}
	} else if err != nil {
		return nil, err
	} else if err = json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	p.readLegacyReview()
	if p.Phase == "running" && time.Since(p.Updated) > 12*time.Minute {
		p.Phase = "stale"
	}
	return &p, nil
}

type supervisedRecord struct {
	Phase     string         `json:"phase"`
	Updated   time.Time      `json:"updated"`
	Done      int            `json:"validated_batches"`
	Total     int            `json:"structure_batches_total"`
	Cache     map[string]int `json:"cache_by_response"`
	Published int            `json:"structure_published"`
	Proposals int            `json:"proposals"`
}

// Older, externally supervised processes only report aggregate counters.
// Prefer the latest run. Its cache spans stages, so only use the sections
// counter against the structure total and never infer per-document progress.
func (s WorkspaceStatus) supervisedProgress(dir *os.Root) Progress {
	var latest Progress
	files, _ := fs.Glob(dir.FS(), ".genesis/runs/*/progress.json")
	for _, name := range files {
		var run supervisedRecord
		raw, err := dir.ReadFile(name)
		if err != nil || json.Unmarshal(raw, &run) != nil || run.Phase == "" || !run.Updated.After(latest.Updated) || run.Cache == nil {
			continue
		}
		stage := "process"
		task := TaskProgress{Done: run.Done}
		sections, artifacts := run.Cache["sections"], run.Cache["artifacts"]
		switch {
		case run.Total > 0 && sections == run.Total && run.Published > run.Proposals && run.Done == sections+artifacts && (artifacts > 0 || run.Published == len(s.Documents)):
			stage = "analyze.knowledge"
			task.Done = artifacts
			if run.Published == len(s.Documents) && s.structureBatches == sections && artifacts <= s.knowledgeBatches {
				task.Total = s.knowledgeBatches
			}
		case run.Total > 0 && sections <= run.Total && run.Done == sections:
			stage = "analyze.structure"
			task.Total = run.Total
		}
		latest = Progress{RunID: path.Base(path.Dir(name)), Phase: run.Phase, Updated: run.Updated, Stage: stage, Tasks: []TaskProgress{task}}
	}
	if latest.Stage == "analyze.structure" || latest.Stage == "analyze.knowledge" {
		if prev := s.Progress; prev != nil && prev.RunID == latest.RunID && prev.Stage == latest.Stage && len(prev.Tasks) == 1 && prev.Tasks[0].Done == latest.Tasks[0].Done && !latest.Updated.Before(prev.Updated) {
			latest.StageStarted, latest.LastBatchAt = prev.StageStarted, prev.LastBatchAt
		} else {
			latest.readStageTimes(dir, len(s.Documents))
		}
	}
	return latest
}

// A supervisor refreshes "updated" even with no new work. Recover the actual
// stage boundary and most recent advance, ignoring retries and heartbeats.
func (p *Progress) readStageTimes(dir *os.Root, documents int) {
	f, err := dir.Open(path.Join(".genesis/runs", p.RunID, "run.log"))
	if err != nil {
		return
	}
	defer f.Close()
	scan := bufio.NewScanner(io.LimitReader(f, 4<<20))
	done := -1
	for scan.Scan() {
		stamp, body, ok := strings.Cut(scan.Text(), " ")
		if !ok || !strings.HasPrefix(body, "{") {
			continue
		}
		at, err := time.Parse(time.RFC3339, stamp)
		var row supervisedRecord
		if err != nil || at.After(p.Updated) || json.Unmarshal([]byte(body), &row) != nil || row.Cache == nil || row.Total <= 0 {
			continue
		}
		n := row.Cache["sections"]
		if p.Stage == "analyze.knowledge" {
			if n != row.Total || row.Published != documents {
				continue
			}
			n = row.Cache["artifacts"]
		}
		if n <= done || n > p.Tasks[0].Done {
			continue
		}
		done = n
		if n == 0 {
			p.StageStarted = at
		} else {
			p.LastBatchAt = at
		}
		if n == p.Tasks[0].Done {
			return
		}
	}
	// A truncated or incomplete log cannot anchor the current counters.
	p.StageStarted, p.LastBatchAt = time.Time{}, time.Time{}
}

func startProgress(ctx context.Context, root string, persist bool) *progressTracker {
	observe, _ := ctx.Value(progressKey{}).(func(Progress))
	if !persist && observe == nil {
		return nil
	}
	now := time.Now().UTC()
	t := &progressTracker{snapshot: Progress{RunID: rand.Text(), Phase: "running", Started: now}, observe: observe}
	if persist {
		// Reporting must not cause the analysis to fail or lose a valid result.
		t.dir, _ = os.OpenRoot(root)
	}
	return t
}

func (t *progressTracker) emit() {
	t.snapshot.Updated = time.Now().UTC()
	if t.dir != nil {
		raw, err := json.Marshal(t.snapshot)
		if err == nil {
			_ = workspace.Publish(t.dir, progressPath, append(raw, '\n'), false)
		}
	}
	if t.observe != nil {
		value := t.snapshot
		value.Tasks = slices.Clone(value.Tasks)
		for i := range value.Tasks {
			value.Tasks[i].Active = slices.Clone(value.Tasks[i].Active)
			value.Tasks[i].Blocked = slices.Clone(value.Tasks[i].Blocked)
		}
		t.observe(value)
	}
}

func (p Progress) ModelLabel() string {
	if p.Model == nil {
		return ""
	}
	s := p.Model.Provider + " / " + p.Model.Model
	if p.Model.Effort != "" {
		s += " · " + p.Model.Effort
	}
	return s
}

func (t *progressTracker) model(settings Settings) {
	if t != nil {
		t.snapshot.Model = &settings
	}
}

func (t *progressTracker) stage(steps []Step) {
	if t == nil {
		return
	}
	t.snapshot.Stage = steps[0].Action
	t.snapshot.StageStarted = time.Now().UTC()
	t.snapshot.LastBatchAt = time.Time{}
	t.snapshot.Tasks = make([]TaskProgress, len(steps))
	for i, s := range steps {
		t.snapshot.Tasks[i].ID = s.ID
	}
	t.emit()
}

func (t *progressTracker) task(ctx context.Context, i int) context.Context {
	if t == nil {
		return ctx
	}
	return context.WithValue(ctx, taskKey{}, taskReporter{t, i})
}

func (t *progressTracker) close(phase string) {
	if t == nil {
		return
	}
	if t.snapshot.Stage != "" {
		t.snapshot.Phase = phase
		for i := range t.snapshot.Tasks {
			p := &t.snapshot.Tasks[i]
			p.Active = nil
			p.Cells = strings.NewReplacer("r", "q", "!", "q").Replace(p.Cells)
		}
		t.emit()
	}
	if t.dir != nil {
		t.dir.Close()
	}
}

func reportTask(ctx context.Context, update func(*TaskProgress)) {
	current, ok := ctx.Value(taskKey{}).(taskReporter)
	if !ok {
		return
	}
	t := current.tracker
	t.mu.Lock()
	defer t.mu.Unlock()
	p := &t.snapshot.Tasks[current.index]
	before := *p
	update(p)
	if p.Done > before.Done && p.Reused == before.Reused {
		t.snapshot.LastBatchAt = time.Now().UTC()
	}
	t.emit()
}

func reportTotal(ctx context.Context, total int) {
	reportTask(ctx, func(p *TaskProgress) {
		p.Total = total
		p.Cells = strings.Repeat("q", total)
	})
}

func reportBatch(ctx context.Context, cached bool, sections int) {
	reportTask(ctx, func(p *TaskProgress) {
		i, ok := ctx.Value(batchKey{}).(int)
		if !ok {
			i = p.Done
		}
		state := byte('d')
		if cached {
			state = 'c'
		}
		p.mark(i, state)
		p.Done++
		if cached {
			p.Reused++
		}
		if sections > 0 {
			p.Sections = sections
		}
	})
}

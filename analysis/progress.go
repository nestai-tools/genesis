package analysis

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

// Progress describes one stage of one process invocation. It contains no
// source text, model output, prompts or tickets. A batch counts after validation.
type Progress struct {
	ResumeAt         time.Time      `json:"resume_at,omitzero"`
	ResumeAttempt    int            `json:"resume_attempt,omitempty"`
	AutoResumes      int            `json:"auto_resumes,omitempty"`
	WorkerReductions int            `json:"worker_reductions,omitempty"`
	WorkerIncreases  int            `json:"worker_increases,omitempty"`
	WorkerCeiling    int            `json:"worker_ceiling,omitempty"`
	ReviewNumber     int            `json:"review_number,omitempty"`
	ReviewTotal      int            `json:"review_total,omitempty"`
	RateBaseline     int            `json:"rate_baseline,omitempty"`
	RateElapsed      time.Duration  `json:"rate_elapsed_ns,omitempty"`
	WorkerControl    bool           `json:"worker_control,omitempty"`
	Mode             string         `json:"mode,omitempty"`
	PausedAt         time.Time      `json:"paused_at,omitzero"`
	PausedFor        time.Duration  `json:"stage_paused_ns,omitempty"`
	PausedSinceBatch time.Duration  `json:"paused_since_batch_ns,omitempty"`
	Model            *Settings      `json:"model,omitempty"`
	RunID            string         `json:"run_id"`
	Phase            string         `json:"phase"`
	Stage            string         `json:"stage"`
	PlanningBatches  bool           `json:"planning_batches,omitempty"`
	Started          time.Time      `json:"started_at,omitzero"`
	StageStarted     time.Time      `json:"stage_started_at,omitzero"`
	LastBatchAt      time.Time      `json:"last_batch_at,omitzero"`
	Updated          time.Time      `json:"updated_at"`
	Tasks            []TaskProgress `json:"tasks"`
	Workers          int            `json:"workers,omitempty"`
}

type WorkerProgress struct {
	AnswerTokens int       `json:"answer_tokens,omitempty"`
	Effort       string    `json:"effort,omitempty"`
	Difficulty   string    `json:"difficulty,omitempty"`
	ID           int       `json:"id"`
	Batch        int       `json:"batch"`
	Started      time.Time `json:"started_at"`
	Block        int       `json:"block,omitempty"`
	FirstRow     int       `json:"first_row,omitempty"`
	LastRow      int       `json:"last_row,omitempty"`
	TotalRows    int       `json:"total_rows,omitempty"`
}

// BatchPlanCounts reports only documents whose boundaries are already known.
// While PlanningBatches is true the batch count is a subtotal, not an ETA basis.
func (p *Progress) BatchPlanCounts() (documents, batches int) {
	for _, task := range p.Tasks {
		if task.Total > 0 {
			documents++
			batches += task.Total
		}
	}
	return documents, batches
}

// StageElapsed excludes pauses, even when a control update refreshes Updated
// while the run is paused.
func (p *Progress) StageElapsed(at time.Time) time.Duration {
	if !p.PausedAt.IsZero() {
		at = p.PausedAt
	}
	return max(0, at.Sub(p.StageStarted)-p.PausedFor)
}

// ProjectionProgress contains counters only. No prompts, file contents or responses.
type ProjectionProgress struct {
	InputReused   bool    `json:"input_reused,omitempty"`
	InputMS       float64 `json:"input_ms,omitempty"`
	Stage         string  `json:"stage,omitempty"`
	Action        string  `json:"action,omitempty"`
	ElapsedMS     float64 `json:"elapsed_ms,omitempty"`
	Calls         int64   `json:"ai_calls,omitempty"`
	PromptBytes   int64   `json:"prompt_bytes,omitempty"`
	ResponseBytes int64   `json:"response_bytes,omitempty"`
	Rendered      int     `json:"markdown_rendered,omitempty"`
	Reused        int     `json:"markdown_reused,omitempty"`
	Nodes         int     `json:"nodes,omitempty"`
	Edges         int     `json:"edges,omitempty"`
	ReusedNodes   int     `json:"reused_nodes,omitempty"`
	ReusedEdges   int     `json:"reused_edges,omitempty"`
	SharedFiles   int     `json:"shared_files,omitempty"`
}
type TaskProfile struct {
	Stage     string `json:"stage"`
	Effort    string `json:"effort"`
	Validated int    `json:"validated"`
	Rejected  int    `json:"rejected"`
	Limited   int    `json:"limited"`
}

type TaskProgress struct {
	Profiles     []TaskProfile      `json:"task_profiles,omitempty"`
	OCRPages     []int              `json:"ocr_pages,omitempty"`
	Projection   ProjectionProgress `json:"projection,omitzero"`
	GlobalTypes  int                `json:"global_schema_types,omitempty"`
	Revision     int                `json:"revision,omitempty"`
	StructureSHA string             `json:"structure_sha256,omitempty"`
	Extracted    Counts             `json:"extracted,omitzero"`
	Synthesis    SynthesisProgress  `json:"synthesis,omitzero"`
	Discovery    DiscoveryProgress  `json:"discovery,omitzero"`
	Extraction   ExtractionProgress `json:"extraction,omitzero"`
	Indexing     IndexProgress      `json:"indexing,omitzero"`
	Review       ReviewProgress     `json:"review,omitzero"`
	ID           string             `json:"document_id,omitempty"`
	Total        int                `json:"total_batches"`
	Done         int                `json:"validated_batches"`
	Reused       int                `json:"reused_batches"`
	Sections     int                `json:"draft_sections,omitempty"`
	Finished     bool               `json:"finished"`
	Cells        string             `json:"batches,omitempty"`
	Active       []WorkerProgress   `json:"active,omitempty"`
	Retries      int                `json:"retries,omitempty"`
	Splits       int                `json:"splits,omitempty"`
	Blocked      []BlockedBatch     `json:"blocked,omitempty"`
}

type ExtractionProgress struct {
	FastStats         EffortStats `json:"fast_stats,omitzero"`
	FastEffort        string      `json:"fast_effort,omitempty"`
	FastCalls         int         `json:"fast_calls,omitempty"`
	LowStats          EffortStats `json:"light_stats,omitzero"`
	LowEffort         string      `json:"light_effort,omitempty"`
	LightCalls        int         `json:"light_calls,omitempty"`
	SampleChecks      int         `json:"sample_checks,omitempty"`
	Promoted          int         `json:"promoted,omitempty"`
	PartialRepairs    int         `json:"partial_repairs,omitempty"`
	HelperStats       EffortStats `json:"coverage_stats,omitzero"`
	HelperEffort      string      `json:"coverage_effort,omitempty"`
	HelperCalls       int         `json:"coverage_calls,omitempty"`
	CheckedDrafts     int         `json:"checked_drafts,omitempty"`
	GapBlocks         int         `json:"gap_blocks,omitempty"`
	SupplementalFacts int         `json:"supplemental_facts,omitempty"`
	CoverageReused    int         `json:"coverage_reused,omitempty"`
	DismissedBlocks   int         `json:"dismissed_blocks,omitempty"`
	EasyStats         EffortStats `json:"easy_stats,omitzero"`
	NormalStats       EffortStats `json:"normal_stats,omitzero"`
	HardStats         EffortStats `json:"hard_stats,omitzero"`
	RescueStats       EffortStats `json:"rescue_stats,omitzero"`
	EasyEffort        string      `json:"easy_effort,omitempty"`
	NormalEffort      string      `json:"normal_effort,omitempty"`
	HardEffort        string      `json:"hard_effort,omitempty"`
	RescueEffort      string      `json:"rescue_effort,omitempty"`
	EasyCalls         int         `json:"easy_calls,omitempty"`
	NormalCalls       int         `json:"normal_calls,omitempty"`
	HardCalls         int         `json:"hard_calls,omitempty"`
	RescueCalls       int         `json:"rescue_calls,omitempty"`
	VerificationProgress
	OutlineCalls     int `json:"outline_calls,omitempty"`
	OutlineReused    int `json:"outline_reused,omitempty"`
	OutlineFallbacks int `json:"outline_fallbacks,omitempty"`
	CitationCalls    int `json:"citation_calls,omitempty"`
	CitationFixes    int `json:"citation_fixes,omitempty"`

	SimpleModel       string `json:"simple_model,omitempty"`
	SimpleCalls       int    `json:"simple_calls,omitempty"`
	RevisionReused    int    `json:"revision_reused,omitempty"`
	FallbackModel     string `json:"fallback_model,omitempty"`
	FallbackCalls     int    `json:"fallback_calls,omitempty"`
	FallbackValidated int    `json:"fallback_validated,omitempty"`
	FallbackReused    int    `json:"fallback_reused,omitempty"`
}

// EffortSummary distinguishes pending attempts from started calls.
func (e ExtractionProgress) EffortSummary() string {
	var parts []string
	for _, v := range []struct {
		class, level string
		count        int
		stats        EffortStats
	}{
		{"fast", e.FastEffort, e.FastCalls, e.FastStats},
		{"low", e.LowEffort, e.LightCalls, e.LowStats},
		{"easy", e.EasyEffort, e.EasyCalls, e.EasyStats},
		{"helper", e.HelperEffort, e.HelperCalls, e.HelperStats},
		{"normal", e.NormalEffort, e.NormalCalls, e.NormalStats},
		{"hard", e.HardEffort, e.HardCalls, e.HardStats},
		{"rescue", e.RescueEffort, e.RescueCalls, e.RescueStats},
	} {
		s := v.stats
		if v.count == 0 && s.Queued == 0 {
			continue
		}
		label := fmt.Sprintf("%s %s ×%d", v.class, v.level, v.count)
		if s != (EffortStats{}) {
			label += fmt.Sprintf(" [q%d active%d ok%d fail%d", s.Queued, s.Active, s.Validated, s.Failed)
			if s.Timeouts > 0 {
				label += fmt.Sprintf(" timeout%d", s.Timeouts)
			}
			if s.Cancelled > 0 {
				label += fmt.Sprintf(" cancelled%d", s.Cancelled)
			}
			if n := s.Validated + s.Failed; n > 0 {
				label += fmt.Sprintf(" avg%.1fs", float64(s.ElapsedMS)/1000/float64(n))
			}
			label += "]"
		}
		parts = append(parts, label)
	}
	if e.CheckedDrafts > 0 {
		parts = append(parts, fmt.Sprintf("coverage %d checked · %d flagged blocks · %d added facts · %d dismissed", e.CheckedDrafts, e.GapBlocks, e.SupplementalFacts, e.DismissedBlocks))
	}
	return strings.Join(parts, " · ")
}

// ExtractionTotals combines model and reuse counters for all documents in this stage.
func (p *Progress) ExtractionTotals() ExtractionProgress {
	var total ExtractionProgress
	for _, task := range p.Tasks {
		e := task.Extraction
		if e.SimpleModel != "" {
			total.SimpleModel = e.SimpleModel
		}
		total.FastStats.add(e.FastStats)
		total.FastCalls += e.FastCalls
		if e.FastEffort != "" {
			total.FastEffort = e.FastEffort
		}
		total.LowStats.add(e.LowStats)
		total.LightCalls += e.LightCalls
		if e.LowEffort != "" {
			total.LowEffort = e.LowEffort
		}
		total.SampleChecks += e.SampleChecks
		total.Promoted += e.Promoted
		total.PartialRepairs += e.PartialRepairs
		if e.EasyEffort != "" || e.EasyCalls > 0 {
			total.EasyStats.add(e.EasyStats)
			total.EasyEffort = e.EasyEffort
			total.EasyCalls += e.EasyCalls
		}
		if e.NormalEffort != "" || e.NormalCalls > 0 {
			total.NormalStats.add(e.NormalStats)
			total.NormalEffort = e.NormalEffort
			total.NormalCalls += e.NormalCalls
		}
		if e.HardEffort != "" || e.HardCalls > 0 {
			total.HardStats.add(e.HardStats)
			total.HardEffort = e.HardEffort
			total.HardCalls += e.HardCalls
		}
		if e.RescueEffort != "" || e.RescueCalls > 0 {
			total.RescueStats.add(e.RescueStats)
			total.RescueEffort = e.RescueEffort
			total.RescueCalls += e.RescueCalls
		}
		total.HelperStats.add(e.HelperStats)
		if e.HelperEffort != "" {
			total.HelperEffort = e.HelperEffort
		}
		total.HelperCalls += e.HelperCalls
		total.CheckedDrafts += e.CheckedDrafts
		total.GapBlocks += e.GapBlocks
		total.SupplementalFacts += e.SupplementalFacts
		total.CoverageReused += e.CoverageReused
		total.DismissedBlocks += e.DismissedBlocks
		total.OutlineCalls += e.OutlineCalls
		total.OutlineReused += e.OutlineReused
		total.OutlineFallbacks += e.OutlineFallbacks
		total.CitationCalls += e.CitationCalls
		total.CitationFixes += e.CitationFixes
		total.VerificationProgress.add(e.VerificationProgress)
		total.SimpleCalls += e.SimpleCalls
		total.RevisionReused += e.RevisionReused
		if e.FallbackModel != "" {
			total.FallbackModel = e.FallbackModel
		}
		total.FallbackCalls += e.FallbackCalls
		total.FallbackValidated += e.FallbackValidated
		total.FallbackReused += e.FallbackReused
	}
	return total
}

// MergeReview returns the dependent checks of identity review. Its eventual
// number of extra calls depends on earlier answers, so no batch ETA is known.
func (p *Progress) MergeReview() *TaskProgress {
	if p == nil || p.Stage != "knowledge.review" || len(p.Tasks) != 1 {
		return nil
	}
	t := &p.Tasks[0]
	if t.Review.Rechecks <= 0 || t.Review.Rechecks > t.Total || t.Review.Rechecks == t.Total && t.Review.Reused == 0 {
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
	freshResult bool
	recovery    RecoveryPolicy
	live        *liveWorkers
	nextModel   *Settings
	lock        *os.File
	ctx         context.Context
	mu          sync.Mutex
	snapshot    Progress
	observe     func(Progress)
	dir         *os.Root
}
type taskReporter struct {
	tracker *progressTracker
	index   int
}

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
	var p Progress
	err = workspace.LoadProgress(dir, &p)
	if errors.Is(err, fs.ErrNotExist) {
		p = s.supervisedProgress(dir, time.Time{})
		if p.Updated.IsZero() {
			return nil, nil
		}
	} else if err != nil {
		return nil, err
	}
	if p.Stage == "knowledge.crosscheck" || p.Stage == "knowledge.verify" && p.RunID == "" {
		return nil, nil
	}
	p.readLegacyReview()
	if err := controlStatus(dir, &p); err != nil {
		return nil, err
	}
	// Older supervisors may publish the next stage after a standalone command.
	// Their timestamps have second precision. Never mask a live controlled run.
	if p.Mode == "step" && !p.Active() {
		if newer := s.supervisedProgress(dir, p.Updated.Truncate(time.Second)); !newer.Updated.IsZero() {
			p = newer
		}
	}
	if p.Mode == "" && p.Phase == "running" && time.Since(p.Updated) > 12*time.Minute {
		p.Phase = "stale"
	}
	// Do not resurrect a publication from an obsolete service after an upgrade.
	if build := p.IndexBuild(); build != nil && build.Backend != "" && build.Backend != indexes.Backend {
		return nil, nil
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
func (s WorkspaceStatus) supervisedProgress(dir *os.Root, since time.Time) Progress {
	var latest Progress
	files, _ := fs.Glob(dir.FS(), ".genesis/runs/*/progress.json")
	for _, name := range files {
		var run supervisedRecord
		raw, err := dir.ReadFile(name)
		if err != nil || json.Unmarshal(raw, &run) != nil || run.Phase == "" || run.Updated.Before(since) || !run.Updated.After(latest.Updated) || run.Cache == nil {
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
	t := &progressTracker{ctx: ctx, snapshot: Progress{RunID: rand.Text(), Phase: "running", Started: now}, observe: observe}
	if persist {
		// Reporting must not cause the analysis to fail or lose a valid result.
		t.dir, _ = os.OpenRoot(root)
	}
	return t
}

func (t *progressTracker) emit() {
	t.snapshot.Updated = time.Now().UTC()
	if t.dir != nil {
		raw, err := wire.Marshal(t.snapshot)
		if err == nil {
			_ = workspace.Publish(t.dir, workspace.ProgressPath, raw, false)
		}
	}
	if t.observe != nil {
		value := t.snapshot
		value.Tasks = slices.Clone(value.Tasks)
		for i := range value.Tasks {
			value.Tasks[i].Active = slices.Clone(value.Tasks[i].Active)
			value.Tasks[i].Profiles = slices.Clone(value.Tasks[i].Profiles)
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
		t.nextModel = &settings
	}
}

func (t *progressTracker) stage(steps []Step) { t.stageWithPlan(steps, nil) }

func (t *progressTracker) stageWithPlan(steps []Step, state *WorkspaceStatus) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.startWorkerControl()
	t.freshResult = false
	t.snapshot.ResumeAttempt = 0
	t.snapshot.Model = t.nextModel
	t.snapshot.Stage = steps[0].Action
	t.snapshot.PlanningBatches = len(steps) > 1 && steps[0].Action != "knowledge.verify"
	if t.snapshot.ReviewTotal > 0 && t.snapshot.Stage == "knowledge.review" {
		t.snapshot.ReviewNumber++
	}
	t.snapshot.StageStarted = time.Now().UTC()
	t.snapshot.RateBaseline = 0
	t.snapshot.RateElapsed = 0
	t.snapshot.PausedFor = 0
	t.snapshot.PausedSinceBatch = 0
	t.snapshot.LastBatchAt = time.Time{}
	t.snapshot.Tasks = make([]TaskProgress, len(steps))
	for i, s := range steps {
		t.snapshot.Tasks[i].ID = s.ID
	}
	if state != nil {
		t.publishWatchPlan(*state)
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
	t.stopWorkerControl()
	if t.snapshot.Stage != "" {
		if phase == "failed" && t.ctx != nil && t.ctx.Err() != nil {
			phase = "stopped"
		}
		if !t.snapshot.PausedAt.IsZero() {
			t.snapshot.PausedFor += time.Since(t.snapshot.PausedAt)
			t.snapshot.PausedAt = time.Time{}
		}
		t.snapshot.ResumeAt = time.Time{}
		t.snapshot.Phase = phase
		t.snapshot.PlanningBatches = false
		for i := range t.snapshot.Tasks {
			p := &t.snapshot.Tasks[i]
			p.Active = nil
			p.Cells = strings.NewReplacer("r", "q", "!", "q").Replace(p.Cells)
		}
		t.emit()
	}
	if t.lock != nil {
		if pauseRequested(t.dir, t.snapshot.RunID) {
			_ = t.dir.Remove(pausePath(t.snapshot.RunID))
		}
		t.lock.Close()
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
		t.snapshot.PausedSinceBatch = 0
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

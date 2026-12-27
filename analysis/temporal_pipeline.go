package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
)

const temporalPackBytes = 40000
const temporalReviewLimit = 24

// Only join two original windows. A single large window still goes through
// the ordinary adaptive retry path, with no truncation.
func pairTemporal(a, b temporalGroup) (temporalGroup, bool) {
	if a.Document != b.Document || a.Stage != b.Stage || a.second != nil || b.second != nil || len(a.Blocks) == 0 || len(b.Blocks) == 0 {
		return temporalGroup{}, false
	}
	x, y := a.Blocks[len(a.Blocks)-1], b.Blocks[0]
	if x.Block >= y.Block || x.passage.revision != y.passage.revision || x.passage.sha != y.passage.sha {
		return temporalGroup{}, false
	}
	if a.Stage == "temporal" {
		size := 0
		for _, blocks := range [][]*temporalBlock{a.Blocks, b.Blocks} {
			for _, p := range blocks {
				size += len(p.Text)
			}
		}
		if size > 16000 {
			return temporalGroup{}, false
		}
	} else if len(a.Events)+len(a.Links)+len(b.Events)+len(b.Links) > temporalReviewLimit {
		return temporalGroup{}, false
	}
	a.second = &temporalBoundary{y.Block, b.Context}
	a.Blocks = slices.Concat(a.Blocks, b.Blocks)
	a.Events = slices.Concat(a.Events, b.Events)
	a.Links = slices.Concat(a.Links, b.Links)
	data, _ := json.Marshal(newLocalRefs().temporalRequest(a))
	return a, len(data) <= temporalPackBytes
}

func (g temporalGroup) secondIndex() int {
	i, _ := slices.BinarySearchFunc(g.Blocks, g.second.First, func(b *temporalBlock, x int) int { return b.Block - x })
	return i
}

func (g temporalGroup) separate() (temporalGroup, temporalGroup) {
	mid := g.secondIndex()
	a := temporalGroup{Stage: g.Stage, Document: g.Document, Context: g.Context, Blocks: g.Blocks[:mid]}
	b := temporalGroup{Stage: g.Stage, Document: g.Document, Context: g.second.Context, Blocks: g.Blocks[mid:]}
	for _, e := range g.Events {
		if e.Source.Block < g.second.First {
			a.Events = append(a.Events, e)
		} else {
			b.Events = append(b.Events, e)
		}
	}
	for _, l := range g.Links {
		if l.Source.Block < g.second.First {
			a.Links = append(a.Links, l)
		} else {
			b.Links = append(b.Links, l)
		}
	}
	return a, b
}

type temporalJob struct {
	input   temporalGroup
	targets []*temporalGroup
	slot    int
	cached  bool
	blocked bool
}

// This job owns its input until the provider and all split retries finish.
// Only the scheduler writes to the original groups and their cache entries.
func (j *temporalJob) run(ctx context.Context, root, snapshot string, opt WorkflowOptions, generate Generate) error {
	var b workflowBatch
	switch {
	case j.cached:
		reportBatch(withBatch(ctx, j.slot), true, 0)
		return nil
	case j.input.Stage == "temporal":
		b = temporalBatch(ctx, &j.input)
	default:
		b = temporalReviewBatch(ctx, &j.input)
	}
	b.scheduled = true
	_, err := exchangePhase(ctx, root, j.input.Stage, snapshot, &opt, generate, []workflowBatch{b}, j.slot)
	return err
}

func (j *temporalJob) commit(c *temporalCache, keys map[*temporalGroup]string) {
	if j.cached {
		return
	}
	if j.input.Stage == "temporal-review" {
		for _, g := range j.targets {
			g.copyReviews(j.input)
			g.components(c.saveReview)
		}
		return
	}
	if len(j.targets) == 2 {
		*j.targets[0], *j.targets[1] = j.input.separate()
	} else {
		*j.targets[0] = j.input
	}
	for _, g := range j.targets {
		raw, _ := wire.Marshal(g.claims())
		c.write(keys[g], raw)
	}
}

func (c *temporalCache) pair(a, b *temporalJob) bool {
	if a.cached || b.cached {
		return false
	}
	g, ok := pairTemporal(a.input, b.input)
	if !ok || c.checkpoint(a.input) || c.checkpoint(b.input) {
		return false
	}
	a.input = g
	a.targets = append(a.targets, b.targets...)
	return true
}

type temporalCompletion struct {
	job *temporalJob
	err error
}

// The scheduler serializes result publication. Window order within a document
// determines review pairs, independently of provider completion order.
type temporalDocument struct {
	queue   []*temporalJob
	ready   map[*temporalJob]bool
	waiting *temporalJob
}

func (d *temporalDocument) reviews(ctx context.Context, c *temporalCache, job *temporalJob) []*temporalJob {
	d.ready[job] = true
	var jobs []*temporalJob
	flush := func() {
		if d.waiting != nil {
			jobs = append(jobs, d.waiting)
			d.waiting = nil
		}
	}
	for len(d.queue) > 0 && d.ready[d.queue[0]] {
		next := d.queue[0]
		d.queue = d.queue[1:]
		if next.blocked {
			// Other windows in this document can still finish and checkpoint.
			flush()
			continue
		}
		for _, g := range next.targets {
			if len(g.Events) == 0 {
				continue
			}
			pending := c.pendingReview(ctx, g)
			current := &temporalJob{input: pending, targets: []*temporalGroup{g}, cached: len(pending.Events) == 0}
			if d.waiting != nil {
				paired := c.pair(d.waiting, current)
				flush()
				if paired {
					continue
				}
			}
			d.waiting = current
			if current.cached || len(pending.Events)+len(pending.Links) >= temporalReviewLimit {
				flush()
			}
		}
	}
	if len(d.queue) == 0 {
		flush()
	}
	return jobs
}

func runTemporalPipeline(ctx context.Context, root, snapshot string, groups []temporalGroup, opt WorkflowOptions, generate Generate) (int, error) {
	cache, err := openTemporalCache(root, snapshot, opt.Settings)
	if err != nil {
		return 0, err
	}
	defer cache.dir.Close()
	docs := map[string]*temporalDocument{}
	keys := map[*temporalGroup]string{}
	var jobs []*temporalJob
	for i := range groups {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		g := &groups[i]
		keys[g] = cache.key(*g)
		cached := cache.restoreExtraction(g, keys[g])
		if cached {
			reportTask(ctx, func(p *TaskProgress) {
				p.Synthesis.ReusedWindows++
				p.Synthesis.Events += len(g.Events)
				p.Synthesis.Links += len(g.Links)
			})
		}
		job := &temporalJob{input: *g, targets: []*temporalGroup{g}, slot: len(jobs), cached: cached}
		if len(jobs) > 0 && cache.pair(jobs[len(jobs)-1], job) {
			continue
		}
		jobs = append(jobs, job)
		doc := docs[g.Document]
		if doc == nil {
			doc = &temporalDocument{ready: map[*temporalJob]bool{}}
			docs[g.Document] = doc
		}
		doc.queue = append(doc.queue, job)
	}
	// Each job enters exchangePhase independently. Prepare the shared
	// checkpoint directory once, before workers can race on a fresh workspace.
	if len(jobs) > 0 && opt.retryCheck == nil {
		if err := cache.dir.MkdirAll(".genesis/analysis", 0700); err != nil {
			return 0, err
		}
	}
	count, total := len(jobs), len(jobs)
	reportTotal(ctx, total)
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	done := make(chan temporalCompletion)
	var blocked error
	active := 0
	var readyReviews []*temporalJob
	for len(jobs)+len(readyReviews) > 0 || active > 0 {
		capacity, changed := workerCapacity(ctx, opt.Workers)
		for len(jobs)+len(readyReviews) > 0 && active < capacity && ctx.Err() == nil {
			var job *temporalJob
			if len(readyReviews) > 0 {
				job, readyReviews = readyReviews[0], readyReviews[1:]
			} else {
				job, jobs = jobs[0], jobs[1:]
			}
			active++
			go func() { done <- temporalCompletion{job, job.run(ctx, root, snapshot, opt, generate)} }()
		}
		if active == 0 {
			break
		}
		select {
		case <-changed:
			continue
		case result := <-done:
			active--
			job := result.job
			if errors.Is(result.err, ErrBlocked) {
				blocked = errors.Join(blocked, result.err)
				job.blocked = true
			} else if result.err != nil {
				cancel(result.err)
				continue
			}
			if ctx.Err() != nil {
				continue
			}
			if !job.blocked {
				job.commit(cache, keys)
			}
			if job.input.Stage != "temporal" {
				continue
			}
			reviews := docs[job.input.Document].reviews(ctx, cache, job)
			for _, review := range reviews {
				review.slot = total
				total++
			}
			if len(reviews) > 0 {
				reportTask(ctx, func(p *TaskProgress) {
					p.Total = total
					p.Cells += strings.Repeat("q", len(reviews))
				})
				readyReviews = append(readyReviews, reviews...)
			}
		}
	}
	if err := context.Cause(ctx); err != nil {
		return count, err
	}
	return count, blocked
}

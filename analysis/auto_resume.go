package analysis

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nestai-tools/genesis/internal/generation"
)

// ErrInvalidModelResponse is a malformed completion. Handle it locally
// like any other failed response validation, before considering a stage retry.
var ErrInvalidModelResponse = generation.Invalid

// ErrOutputLength distinguishes a truncated answer from invalid JSON on a normal stop.
var ErrOutputLength = generation.Length

// ErrTemporaryProvider marks a transient service failure, not a bad document.
// Back off once for the stage instead of splitting or resending each batch.
var ErrTemporaryProvider = errors.New("temporary provider error")

// RecoveryPolicy applies to one live provider process. An SDK caller can
// retain fail-fast behaviour by leaving ProcessOptions.Recovery nil.
type RecoveryPolicy struct {
	Attempts        int
	Delay           time.Duration
	AdaptiveWorkers bool
	WorkerStart     int // zero starts at the configured ceiling
	WorkerSuccesses int // consecutive validated provider replies, zero disables increases
	WorkerCooldown  time.Duration
}

func DefaultRecovery() RecoveryPolicy {
	return RecoveryPolicy{Attempts: 1, Delay: 15 * time.Minute, AdaptiveWorkers: true, WorkerSuccesses: 10, WorkerCooldown: 5 * time.Minute}
}

func (r RecoveryPolicy) ValidateForWorkers(ceiling int) error {
	if r.WorkerStart > ceiling {
		return errors.New("worker-start cannot exceed workers")
	}
	return r.Validate()
}

func (r RecoveryPolicy) Validate() error {
	if r.WorkerStart < 0 || r.WorkerStart > 32 || r.WorkerStart > 0 && !r.AdaptiveWorkers {
		return errors.New("worker-start requires adaptive workers and a value between 0 and 32")
	}
	if r.WorkerSuccesses < 0 || r.WorkerCooldown < 0 {
		return errors.New("worker successes and cooldown must be nonnegative")
	}
	if r.Attempts < 0 || r.Delay < 0 || r.Attempts > 0 && r.Delay == 0 {
		return errors.New("auto-resume requires a nonnegative attempt count and a positive delay when enabled")
	}
	return nil
}

// Run only unfinished documents again. Keep the run lock, the model
// selection, the step boundary and the other documents' completed results.
func runStage(ctx context.Context, t *progressTracker, opt ProcessOptions, steps []Step, check, prepare func() error, work func(context.Context, int) error) error {
	var attempts int
	for {
		var err error
		if prepare != nil {
			err = prepare()
		}
		if err == nil {
			err = workers(ctx, len(steps), opt.Workers, func(ctx context.Context, i int) error {
				if attempts > 0 {
					t.mu.Lock()
					finished := t.snapshot.Tasks[i].Finished
					t.mu.Unlock()
					if finished {
						return nil
					}
				}
				return work(ctx, i)
			})
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if generation.Limited(err) {
			return err
		}
		recoverable := errors.Is(err, ErrBlocked) || errors.Is(err, ErrTemporaryProvider) || errors.Is(err, ErrInvalidModelResponse)
		if !recoverable || t == nil || opt.Recovery == nil || opt.Recovery.Attempts == 0 || t.lock == nil {
			return err
		}
		t.mu.Lock()
		if t.freshResult {
			attempts = 0
		}
		t.freshResult = false
		if attempts >= opt.Recovery.Attempts {
			t.mu.Unlock()
			return err
		}
		attempts++
		t.snapshot.ResumeAttempt = attempts
		t.snapshot.ResumeAt = time.Now().UTC().Add(opt.Recovery.Delay)
		t.emit()
		t.mu.Unlock()
		if err := waitForResume(ctx, opt.Recovery.Delay); err != nil {
			return err
		}
		if err := check(); err != nil {
			return fmt.Errorf("auto-resume: %w", err)
		}
		t.mu.Lock()
		t.snapshot.ResumeAt = time.Time{}
		t.snapshot.AutoResumes++
		for i, step := range steps {
			if !t.snapshot.Tasks[i].Finished {
				t.snapshot.Tasks[i] = TaskProgress{ID: step.ID}
			}
		}
		t.snapshot.RateElapsed = t.snapshot.StageElapsed(time.Now())
		t.snapshot.RateBaseline = 0
		for _, task := range t.snapshot.Tasks {
			t.snapshot.RateBaseline += task.Done - task.Reused
		}
		t.emit()
		t.mu.Unlock()
	}
}

func waitForResume(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return checkpoint(ctx)
	}
}

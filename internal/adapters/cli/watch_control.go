package cli

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/platform"
	"github.com/nestai-tools/genesis/internal/watchui"
)

// Only keyboard actions in an interactive terminal can reach these callbacks.
// No stage name, shell command, or path is accepted from a layout or a source.
func watchControls(root, provider string, workers int) watchui.Controls {
	workers = max(1, workers)
	next := func(series bool) func(string, int) error {
		return func(token string, workers int) error {
			if token == "" {
				return errors.New("no step selected")
			}
			args := []string{"process", "--next", "--expect-step", token, "--adaptive-batching", "--workers", strconv.Itoa(workers)}
			if series {
				args = append(args, "--review-series")
			}
			return startWatchStep(root, args...)
		}
	}
	return watchui.Controls{
		Provider: provider, Workers: workers,
		Pause:      func(runID string, paused bool) error { return analysis.SetPaused(root, runID, paused) },
		SetWorkers: func(runID string, n int) error { return analysis.SetWorkers(root, runID, n) },
		RunNext:    next(false),
		RunReviews: next(true),
		RetryBlocked: func(runID string, workers int) error {
			if runID == "" {
				return errors.New("no blocked run selected")
			}
			return startWatchStep(root, "knowledge", "temporal-discovery", "--retry-blocked", "--expect-run", runID, "--workers", strconv.Itoa(workers))
		},
	}
}

func startWatchStep(root string, args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	path := ".genesis/step-" + rand.Text() + ".log"
	log, err := dir.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	// A new session keeps the step alive after q or a terminal disconnect.
	cmd := exec.Command(exe, args...)
	cmd.Dir = root
	platform.Detach(cmd)
	cmd.Stderr = log
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("Step failed · see %s", path)
	}
	_ = dir.Remove(path)
	return nil
}

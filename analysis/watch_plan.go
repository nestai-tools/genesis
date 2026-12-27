package analysis

import (
	"os"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

const watchPlanPath = ".genesis/watch-plan.gfb"

// Save only the status that Process already computed. A dashboard must not
// reopen tens of thousands of records under the publication lock just to
// show the queue. Live task counters are published separately, every tick.
func (t *progressTracker) publishWatchPlan(state WorkspaceStatus) {
	if t.dir == nil || t.lock == nil || state.WorkspaceID == "" {
		return
	}
	p := t.snapshot
	state.PlanAt = p.StageStarted
	state.Progress = &Progress{RunID: p.RunID, Stage: p.Stage, StageStarted: p.StageStarted, Mode: p.Mode, Phase: p.Phase}
	if raw, err := wire.Marshal(state); err == nil {
		_ = workspace.Publish(t.dir, watchPlanPath, raw, false)
	}
}

// WatchPlan is a stage-start snapshot for display only. Callers must get p
// from LiveProgress, which checks that the publisher still owns its lock.
// Planning, approvals, and the non-watch status command never consume it.
func WatchPlan(root string, p *Progress) (WorkspaceStatus, bool) {
	var state WorkspaceStatus
	if !p.Active() || p.Mode == "" || p.RunID == "" || p.StageStarted.IsZero() {
		return state, false
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return state, false
	}
	defer dir.Close()
	data, err := dir.ReadFile(watchPlanPath)
	if err != nil || wire.Unmarshal(data, &state) != nil || state.Progress == nil {
		return WorkspaceStatus{}, false
	}
	ref := state.Progress
	if ref.RunID != p.RunID || ref.Stage != p.Stage || !ref.StageStarted.Equal(p.StageStarted) ||
		!state.PlanAt.Equal(p.StageStarted) || ref.Mode != p.Mode {
		return WorkspaceStatus{}, false
	}
	id, err := workspace.ProjectID(root)
	if err != nil || id == "" || state.WorkspaceID != id {
		return WorkspaceStatus{}, false
	}
	return state.WithProgress(p), true
}

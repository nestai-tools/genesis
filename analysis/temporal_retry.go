package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/nestai-tools/genesis/internal/wire"
)

// Temporal Discovery is optional. Its blocked batches belong to a specific
// run even when the ordinary workspace queue is completely empty.
func (p *Progress) CanRetryTimeDiscovery() bool {
	return p != nil && p.Phase == "blocked" && p.Stage == "knowledge.temporal-discovery" &&
		p.RunID != "" && p.Model != nil && len(p.Tasks) == 1 && len(p.Tasks[0].Blocked) > 0
}

type timeRetryCheck struct {
	total                int
	pending              []BlockedBatch
	findings, restricted int
}

// A match requires the regenerated ticket (snapshot, group, instructions,
// model and input), not merely the position of a batch on screen.
func (c *timeRetryCheck) missing(dir *os.Root, ticket, stage string, number int, b workflowBatch) error {
	i := slices.IndexFunc(c.pending, func(x BlockedBatch) bool { return x.Batch == number && x.Part == b.partID })
	if i < 0 {
		return fmt.Errorf("batch %d has no validated cache and was not blocked, retry cancelled", number)
	}
	var failures []batchFailure
	raw, err := dir.ReadFile(".genesis/analysis/" + ticket + ".failures")
	if err != nil || wire.Decode(raw, &failures) != nil || !slices.ContainsFunc(failures, func(f batchFailure) bool {
		return f.Stage == stage && f.Batch == number && f.Part == b.partID && f.Attempt == c.pending[i].Attempts
	}) {
		return fmt.Errorf("batch %d no longer matches the blocked ticket, retry cancelled", number)
	}
	c.pending = slices.Delete(c.pending, i, i+1)
	if group, ok := b.input.(timeGroup); ok {
		for _, f := range group.Findings {
			c.findings++
			if f.Confidence != "high" {
				c.restricted++
			}
		}
	}
	return nil
}

// Replay successful batches on a disposable copy. No calls, writes or progress
// replacement until every missing leaf can be accounted for. The caller holds
// the run lock on a live retry. A preview never acquires it.
func (in timeDiscoveryInput) checkRetry(ctx context.Context, root string, header SynthesisHeader, runID string, preview bool) (map[string]int, error) {
	p, err := ReadProgress(root)
	if err != nil {
		return nil, err
	}
	if !p.CanRetryTimeDiscovery() || p.RunID != runID {
		return nil, errors.New("blocked temporal discovery run changed, refresh status")
	}
	if !preview && header.Model != *p.Model {
		return nil, errors.New("retry requires the original temporal discovery model settings")
	}
	task := p.Tasks[0]
	check := &timeRetryCheck{total: task.Total, pending: slices.Clone(task.Blocked)}
	in.groups = slices.Clone(in.groups)
	opt := WorkflowOptions{Settings: *p.Model, Workers: 1, retryCheck: check}
	_, _, err = in.run(ctx, root, header, opt, func(context.Context, Task) (json.RawMessage, error) {
		return nil, errors.New("provider unavailable during retry preview")
	})
	if err != nil {
		return nil, err
	}
	if len(check.pending) != 0 {
		return nil, errors.New("blocked tickets changed, refresh status")
	}
	return map[string]int{"batches": task.Total, "validated": task.Done, "blocked": len(task.Blocked), "findings": check.findings, "restricted": check.restricted}, nil
}

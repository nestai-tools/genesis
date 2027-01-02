package analysis

import (
	"context"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

type DeltaOptions struct {
	WorkflowOptions
	ID       string
	From, To int
}
type DeltaReport struct {
	Schema     string         `json:"schema"`
	ID         string         `json:"document_id"`
	From       int            `json:"from"`
	To         int            `json:"to"`
	FromSHA    string         `json:"from_sha256,omitempty"`
	ToSHA      string         `json:"to_sha256"`
	Snapshot   string         `json:"snapshot_sha256"`
	Model      *Settings      `json:"model,omitempty"`
	Batches    int            `json:"batches"`
	Counts     map[string]int `json:"counts"`
	Operations []Operation    `json:"operations"`
}
type DeltaResult struct {
	DeltaReport
	Status string `json:"status"`
	Task   *Task  `json:"task,omitempty"`
	Path   string `json:"path,omitempty"`
	Index  string `json:"index,omitempty"`
}

func readReports(dir *os.Root) (map[string]DeltaResult, error) {
	paths, err := wire.Glob(dir, "knowledge/deltas/*/report.gfb")
	if err != nil {
		return nil, err
	}
	reports := map[string]DeltaResult{}
	for _, name := range paths {
		data, err := wire.Read(dir, name)
		if err != nil {
			return nil, err
		}
		var r DeltaReport
		if digest(data) != path.Base(path.Dir(name)) {
			return nil, fmt.Errorf("invalid knowledge delta %s", name)
		}
		if err := validate("knowledge-delta", data, &r); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		reports[r.Snapshot] = DeltaResult{Status: "complete", DeltaReport: r, Path: wire.PriorName(name, data), Index: path.Dir(name) + "/index.md"}
	}
	return reports, nil
}
func (r DeltaReport) markdown(dir *os.Root) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s · r%d → r%d\n\n[Indeks wiedzy](../../index.md) · [Raport FlatBuffers](report.gfb)\n\nPorównanie zatwierdzonych twierdzeń i relacji dwóch wydań dokumentu. Brak potwierdzenia w wydaniu nie dowodzi fałszu.\n\n", plain(r.ID), r.From, r.To)
	if len(r.Operations) == 0 {
		b.WriteString("Brak zmian.\n")
	}
	for _, op := range r.Operations {
		fmt.Fprintf(&b, "## %s\n\n", op.Kind)
		for _, claim := range []*DeltaClaim{op.Before, op.After} {
			if claim == nil {
				continue
			}
			fmt.Fprintf(&b, "- Wydanie r%d · %s\n", claim.Evidence[0].Revision, claim.markdown(dir))
		}
		if op.Reason != "" {
			fmt.Fprintf(&b, "\n%s\n", plain(op.Reason))
		}
		b.WriteString("\n")
	}
	return []byte(b.String())
}

// KnowledgeDelta compares approved claims, leaving their immutable sources intact.
func KnowledgeDelta(ctx context.Context, root string, opt DeltaOptions, generate Generate) (DeltaResult, error) {
	if err := opt.defaults(root, generate); err != nil {
		return DeltaResult{}, err
	}
	return standalone(ctx, root, Step{Action: "knowledge.delta", ID: opt.ID}, opt.Settings, opt.Workers, generate, func(ctx context.Context, generate Generate) (DeltaResult, error) {
		return knowledgeDelta(ctx, root, opt, generate, false)
	})
}

func knowledgeDelta(ctx context.Context, root string, opt DeltaOptions, generate Generate, adaptive bool) (DeltaResult, error) {
	var result DeltaResult
	if err := opt.defaults(root, generate); err != nil {
		return result, err
	}
	var c comparison
	load := func(dir *os.Root, inv *inventory) error {
		data, err := inv.comparison(opt.ID, opt.From, opt.To)
		if err != nil {
			return err
		}
		if data.From == 0 {
			if opt.Ticket != "" || c.ID != "" {
				return fmt.Errorf("no previous accepted revision, stale delta comparison")
			}
			result = DeltaResult{Status: "no_previous_revision", DeltaReport: DeltaReport{
				ID: data.ID, To: data.To, ToSHA: data.ToSHA, Counts: map[string]int{}, Operations: []Operation{},
			}}
			return nil
		}
		if c.ID != "" && c.key() != data.key() {
			return fmt.Errorf("knowledge changed during comparison, prepare again")
		}
		c = data
		reports, err := readReports(dir)
		if err != nil {
			return err
		}
		if r, ok := reports[c.key()]; ok {
			if opt.Ticket != "" {
				return fmt.Errorf("stale ticket, comparison already saved")
			}
			result = r
		}
		return nil
	}
	err := inspect(ctx, root, func(dir *os.Root, _ *workspace.RevisionLock, inv *inventory) error { return load(dir, inv) })
	if err != nil || result.Status != "" {
		return result, err
	}
	jobs := c.jobs()
	r := DeltaReport{Schema: "genesis.knowledge-delta/v1", ID: c.ID, From: c.From, To: c.To, FromSHA: c.FromSHA, ToSHA: c.ToSHA, Snapshot: c.key(), Counts: map[string]int{}, Batches: len(jobs)}
	batches := make([]workflowBatch, len(jobs))
	for i, j := range jobs {
		batches[i] = j.batch(adaptive || ctx.Value(planningKey{}) != nil)
		if adaptive {
			batches[i].cacheScope = r.Snapshot
		}
	}
	if len(jobs) > 0 {
		r.Model = &opt.Settings
	}
	task, err := exchanges(ctx, root, "knowledge-delta", r.Snapshot, opt.WorkflowOptions, generate, batches)
	if err != nil {
		return result, err
	}
	if task != nil {
		return DeltaResult{Status: "pending", Task: task, DeltaReport: r}, nil
	}
	r.Operations = c.operations(jobs)
	for _, op := range r.Operations {
		r.Counts[op.Kind]++
	}
	raw, err := encode("knowledge-delta", r)
	if err != nil {
		return result, err
	}
	base := "knowledge/deltas/" + digest(raw) + "/"
	err = inspect(ctx, root, func(dir *os.Root, lock *workspace.RevisionLock, inv *inventory) error {
		if err := load(dir, inv); err != nil {
			return err
		}
		if result.Status == "complete" {
			return nil
		}
		files := map[string][]byte{base + "report.gfb": raw, base + "index.md": r.markdown(dir)}
		if err := navigation(dir, files); err != nil {
			return err
		}
		if err := publishLocal(ctx, dir, lock, fmt.Sprintf("knowledge: delta %s r%d to r%d", c.ID, c.From, c.To), files, nil, workspace.ProjectionFiles{}); err != nil {
			return err
		}
		result = DeltaResult{Status: "complete", DeltaReport: r, Path: base + "report.gfb", Index: base + "index.md"}
		return nil
	})
	return result, err
}

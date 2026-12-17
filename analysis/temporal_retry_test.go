package analysis_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func TestTemporalDiscoveryRetryProposal(t *testing.T) {
	root := timeDiscoveryFixture(t)
	ctx := t.Context()
	opt := analysis.SynthesisOptions{}
	_, err := analysis.TemporalDiscovery(ctx, root, opt, func(context.Context, analysis.Task) (json.RawMessage, error) {
		return []byte(`{"findings":null}`), nil
	})
	if !errors.Is(err, analysis.ErrBlocked) {
		t.Fatal(err)
	}
	p, err := analysis.ReadProgress(root)
	if err != nil || !p.CanRetryTimeDiscovery() || p.Tasks[0].Total != 1 {
		t.Fatal(p, err)
	}
	opt.RetryRun = p.RunID
	opt.Plan = true
	preview, err := analysis.TemporalDiscovery(ctx, root, opt, nil)
	if err != nil || preview.Counts["blocked"] != 1 || preview.Counts["validated"] != 0 || preview.Counts["findings"] != 0 {
		t.Fatal(preview, err)
	}
	opt.Plan = false
	got, err := analysis.TemporalDiscovery(ctx, root, opt, timeDiscoveryModel)
	if err != nil || got.Status != "complete" || got.Counts["accept"] != 3 {
		t.Fatal(got.Status, err)
	}
}

func TestTemporalDiscoveryRetryBlocked(t *testing.T) {
	root := timeDiscoveryFixture(t)
	ctx := t.Context()
	opt := analysis.SynthesisOptions{}
	opt.Workers = 3
	var proposal string
	bad := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		raw, err := timeDiscoveryModel(ctx, task)
		if bytes.Contains(raw, []byte(`"findings"`)) {
			proposal = task.Ticket
			raw = bytes.Replace(raw, []byte(`"confidence":"high"`), []byte(`"confidence":"medium"`), 1)
		}
		return raw, err
	}
	if _, err := analysis.TemporalDiscovery(ctx, root, opt, bad); !errors.Is(err, analysis.ErrBlocked) {
		t.Fatal(err)
	}
	p, err := analysis.ReadProgress(root)
	if err != nil || !p.CanRetryTimeDiscovery() || len(p.Tasks[0].Blocked) != 1 {
		t.Fatal(p, err)
	}
	task := p.Tasks[0]
	if task.Done != 1 || task.Total != 2 || task.Splits != 2 || task.Blocked[0].Part != "LL" || !strings.Contains(task.Blocked[0].Detail, "ambiguous or reject") {
		t.Fatal(task)
	}
	progress := filepath.Join(root, ".genesis", "progress.json")
	before := read(t, progress)
	opt.RetryRun = p.RunID
	opt.Plan = true
	preview, err := analysis.TemporalDiscovery(ctx, root, opt, nil)
	if err != nil || preview.Status != "planned" || preview.Counts["restricted"] != 1 || preview.Counts["blocked"] != 1 || preview.Counts["findings"] != 1 || !bytes.Equal(before, read(t, progress)) {
		t.Fatal(preview, err)
	}
	opt.Plan = false
	calls := 0
	fix := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		calls++
		if !strings.Contains(task.Prompt, "ORIGINAL confidence") || strings.Contains(string(task.Schema), `"accept"`) {
			return nil, errors.New("missing guidance for medium confidence")
		}
		raw, err := timeDiscoveryModel(ctx, task)
		return bytes.ReplaceAll(raw, []byte(`"accept"`), []byte(`"ambiguous"`)), err
	}
	stale := opt
	stale.RetryRun = "old"
	if _, err = analysis.TemporalDiscovery(ctx, root, stale, fix); err == nil {
		t.Fatal("retried stale run")
	}
	wrong := opt
	wrong.Model = "other"
	if _, err = analysis.TemporalDiscovery(ctx, root, wrong, fix); err == nil {
		t.Fatal("changed the original model")
	}
	file := filepath.Join(root, ".genesis", "analysis", proposal+".json")
	saved := read(t, file)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, err = analysis.TemporalDiscovery(ctx, root, opt, fix); err == nil || calls != 0 || !bytes.Equal(before, read(t, progress)) {
		t.Fatal("missing unaffected cache entry", calls, err)
	}
	if err := os.WriteFile(file, saved, 0600); err != nil {
		t.Fatal(err)
	}
	res, err := analysis.TemporalDiscovery(ctx, root, opt, fix)
	if err != nil || calls != 1 || res.Status != "complete" || len(res.TemporalDiscovery.Findings) != 4 {
		t.Fatal(calls, res.Status, err)
	}
	f := res.TemporalDiscovery.Findings[0]
	if f.Confidence != "medium" || f.History[0].Decision != "ambiguous" {
		t.Fatal(f)
	}
	p, err = analysis.ReadProgress(root)
	if err != nil || p.Phase != "complete" || p.Tasks[0].Done != 2 || p.Tasks[0].Synthesis.Reviewed != 4 || p.Tasks[0].Reused != 1 {
		t.Fatal(p, err)
	}
}

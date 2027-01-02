package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/internal/wire"
)

func reviewFixture(t *testing.T, n int) (*schemaJob, WorkflowOptions) {
	t.Helper()
	b, err := domainBundle([]string{"grants"})
	if err != nil {
		t.Fatal(err)
	}
	inv := &inventory{current: map[string]*DocumentStatus{"sample": {Revision: 1, SHA: digest([]byte("source")), StructureSHA: digest([]byte("structure"))}}}
	j := &schemaJob{inventory: inv, state: SchemaState{Active: b, Base: b, Hash: b.fingerprint(), Proposals: syntheticProposals(b, n)}}
	opt := WorkflowOptions{Workers: 1, Settings: Settings{Provider: "api", Model: "primary", Language: "pl"}}
	j.prepareReview(inv, opt.Settings)
	return j, opt
}

func reviewReply(task Task, short bool) (schemaReviewInput, []byte, error) {
	_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
	var in schemaReviewInput
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return in, nil, err
	}
	var ds []map[string]string
	for i, p := range in.Proposals {
		if short && p.ID != fmt.Sprintf("P%d", i+1) || !short && len(p.ID) != 64 {
			return in, nil, errors.New("unexpected ID format")
		}
		ds = append(ds, map[string]string{"id": p.ID, "decision": "reject", "target": "", "reason": p.Definition.Description})
	}
	slices.Reverse(ds)
	answer, err := json.Marshal(map[string]any{"decisions": ds})
	return in, answer, err
}

func TestReviewAPILegacyAndCompactReplay(t *testing.T) {
	j, opt := reviewFixture(t, 179)
	root := t.TempDir()
	// Seed exactly eight successful checkpoints in the earlier full-ID format.
	legacy := slices.Clone(j.batches[1:])
	for i := range legacy {
		in := legacy[i].input.(schemaReviewInput)
		legacy[i].input = struct {
			Active    SchemaBundle     `json:"active"`
			Proposals []SchemaProposal `json:"proposals"`
		}{in.Active, in.Proposals}
	}
	model := func(_ context.Context, task Task) (json.RawMessage, error) {
		_, reply, err := reviewReply(task, false)
		return reply, err
	}
	if _, err := exchanges(t.Context(), root, "schema-review", "test", opt, model, legacy); err != nil {
		t.Fatal(err)
	}
	calls := 0
	gen := func(_ context.Context, task Task) (json.RawMessage, error) {
		calls++
		in, reply, err := reviewReply(task, true)
		if err == nil && (len(in.Proposals) != 20 || in.Proposals[0].Definition.Description != "Definition 0") {
			return nil, errors.New("wrong batch repeated")
		}
		return reply, err
	}
	for range 2 {
		clear(j.decisions)
		if _, err := exchanges(t.Context(), root, "schema-review", "test", opt, gen, j.batches); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Fatal(calls)
		}
		for i, d := range j.decisions {
			if d.Reason != j.state.Proposals[i].Definition.Description || len(j.state.Proposals[i].ID) != 64 {
				t.Fatal(i, d)
			}
		}
	}
}

func TestReviewAPISplitsIsolateAndResume(t *testing.T) {
	j, opt := reviewFixture(t, 20)
	root := t.TempDir()
	var sizes []int
	resume := false
	gen := func(_ context.Context, task Task) (json.RawMessage, error) {
		in, reply, err := reviewReply(task, true)
		if err != nil {
			return nil, err
		}
		sizes = append(sizes, len(in.Proposals))
		if in.Proposals[0].Definition.Name == "Candidate000" && !resume {
			if len(in.Proposals) > 1 {
				return []byte(`{"decisions":[]}`), nil
			}
			return []byte(`{"decisions":[{"id":"private-id","decision":"reject","reason":"private-reason","target":""}]}`), nil
		}
		return reply, nil
	}
	run := func() error {
		_, err := exchanges(t.Context(), root, "schema-review", "test", opt, gen, j.batches)
		return err
	}
	err := run()
	if !errors.Is(err, ErrBlocked) || !strings.Contains(err.Error(), "part 1-1") || !strings.Contains(err.Error(), "local ID") || strings.Contains(err.Error(), "private") {
		t.Fatal(err)
	}
	if !slices.Equal(sizes, []int{20, 20, 10, 10, 5, 5, 1, 1, 1, 1, 1, 5, 10, 1}) {
		t.Fatal(sizes)
	}
	files, _ := filepath.Glob(filepath.Join(root, ".genesis", "analysis", "*.failures"))
	if len(files) != 4 {
		t.Fatal(files)
	}
	for _, name := range files {
		data, e := os.ReadFile(name)
		var failures []batchFailure
		if e != nil || wire.Decode(data, &failures) != nil || len(failures) != 2 || failures[0].Stage != "schema-review" || failures[0].Detail == "" || strings.Contains(string(data), "private") {
			t.Fatal(name, e, failures)
		}
	}
	sizes = nil
	resume = true
	clear(j.decisions)
	if err := run(); err != nil || !slices.Equal(sizes, []int{1}) {
		t.Fatal(err, sizes)
	}
	for i, d := range j.decisions {
		if d.Reason != j.state.Proposals[i].Definition.Description {
			t.Fatal(i, d)
		}
	}
}

func TestReviewAPIFallbackAndReplay(t *testing.T) {
	j, opt := reviewFixture(t, 1)
	root := t.TempDir()
	calls, backup := 0, 0
	primary := func(_ context.Context, task Task) (json.RawMessage, error) {
		calls++
		return []byte(`{"decisions":[{"id":"P1","decision":"merge","reason":"private-reason","target":""}]}`), nil
	}
	opt.schemaFallback = &StageProvider{Settings: Settings{Provider: "api", Model: "strong", Language: "pl"}, Generate: func(_ context.Context, task Task) (json.RawMessage, error) {
		backup++
		if !strings.Contains(task.Prompt, "merge requires a target") || strings.Contains(task.Prompt, "private-reason") {
			return nil, errors.New("unsafe or missing diagnostics")
		}
		_, reply, err := reviewReply(task, true)
		return reply, err
	}}
	for range 2 {
		clear(j.decisions)
		_, err := exchanges(t.Context(), root, "schema-review", "test", opt, primary, j.batches)
		if err != nil || calls != 2 || backup != 1 || j.decisions[0].Model.Model != "strong" {
			t.Fatal(err, calls, backup, j.decisions)
		}
	}
}

func TestReviewContractDiagnostics(t *testing.T) {
	for _, test := range []struct{ raw, want string }{
		{`{"decisions":[{"id":"P1","decision":"reject","target":""}]}`, "decisions.0.reason"},
		{`{"decisions":[{"id":"P1","decision":"private","target":"","reason":"because"}]}`, "decisions.0.decision"},
		{`{"private":"secret"}`, "schema"},
	} {
		_, err := checkedResponse("schema-review", []byte(test.raw))
		issue := reviewSchemaIssue(err).Error()
		if err == nil || !strings.Contains(issue, test.want) || strings.Contains(issue, "private") || strings.Contains(issue, "secret") {
			t.Fatal(err, issue)
		}
	}
}

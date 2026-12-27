package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nestai-tools/genesis/internal/workspace"
)

func syntheticProposals(b SchemaBundle, n int) []SchemaProposal {
	var proposals []SchemaProposal
	for i := range n {
		d := SchemaType{Name: fmt.Sprintf("Candidate%03d", i%78), Profile: "grants", Description: fmt.Sprintf("Definition %d", i), Fields: []SchemaField{}, Terms: []string{}, Relations: []string{}}
		p := SchemaProposal{Base: b.fingerprint(), Definition: d, Proofs: []SchemaProof{{Document: "sample", SHA: digest([]byte("source")), Structure: digest([]byte("structure")), Revision: 1, Block: 1, Quote: "PRIVATE PASSAGE"}}}
		p.ID = digest(schemaJSON([]any{p.Base, d}))
		proposals = append(proposals, p)
	}
	return proposals
}
func globalAnswer(b SchemaBundle, ops ...SchemaOperation) []byte {
	return schemaJSON(map[string]any{"reviewed_types": slices.Sorted(maps.Keys(b.Types)), "summary": "Global comparison", "operations": append([]SchemaOperation{}, ops...)})
}

func TestSchemaReviewShortIDsAndResume(t *testing.T) {
	b, _ := domainBundle([]string{"grants"})
	inv := &inventory{current: map[string]*DocumentStatus{"sample": {Revision: 1, SHA: digest([]byte("source")), StructureSHA: digest([]byte("structure"))}}}
	j := schemaJob{state: SchemaState{Active: b, Hash: b.fingerprint(), Proposals: syntheticProposals(b, 23)}}
	opt := WorkflowOptions{Workers: 1, Settings: Settings{Provider: "codex", Model: "review", Language: "pl"}}
	j.prepareReview(inv, opt.Settings)
	root := t.TempDir()
	var calls int
	model := func(_ context.Context, task Task) (json.RawMessage, error) {
		calls++
		_, payload, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var in schemaReviewInput
		if err := json.Unmarshal([]byte(payload), &in); err != nil {
			return nil, err
		}
		var ds []map[string]string
		for i, p := range in.Proposals {
			if (calls == 1 && len(p.ID) != 64) || (calls == 2 && p.ID != fmt.Sprintf("P%d", i+1)) || calls > 2 {
				return nil, fmt.Errorf("wrong transport ID or unexpected call %d", calls)
			}
			ds = append(ds, map[string]string{"id": p.ID, "decision": "accept", "target": "", "reason": p.Definition.Name})
		}
		slices.Reverse(ds)
		return json.Marshal(map[string]any{"decisions": ds})
	}
	// Generate a checkpoint using the old wire shape for the first 20.
	legacy := j.batches[0]
	legacy.input = struct {
		Active    SchemaBundle     `json:"active"`
		Proposals []SchemaProposal `json:"proposals"`
	}{b, j.state.Proposals[:20]}
	for _, batches := range [][]workflowBatch{{legacy}, j.batches, j.batches} {
		clear(j.decisions)
		if _, err := exchanges(t.Context(), root, "schema-review", "snapshot", opt, model, batches); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
	for i, p := range j.state.Proposals {
		if len(p.ID) != 64 || j.decisions[i].Reason != p.Definition.Name {
			t.Fatal("wrong proposal for decision", i)
		}
	}
	batch := j.batches[1].input.(schemaReviewInput).compact(j.batches[1])
	for _, bad := range []string{"P4", "P1", j.state.Proposals[22].ID} {
		reply := fmt.Sprintf(`{"decisions":[{"id":"P1","decision":"accept","target":"","reason":"a"},{"id":"P2","decision":"accept","target":"","reason":"b"},{"id":%q,"decision":"reject","target":"","reason":"c"}]}`, bad)
		if batch.apply([]byte(reply)) == nil {
			t.Fatal("accepted duplicate or unknown proposal reference")
		}
	}
}

func TestSchemaGlobalAcrossThirteenBatches(t *testing.T) {
	b, _ := domainBundle([]string{"grants"})
	inv := &inventory{current: map[string]*DocumentStatus{"sample": {Revision: 1, SHA: digest([]byte("source")), StructureSHA: digest([]byte("structure"))}}}
	j := schemaJob{inventory: inv, state: SchemaState{Active: b, Base: b, Hash: b.fingerprint(), Proposals: syntheticProposals(b, 256)}}
	opt := WorkflowOptions{Workers: 8, Settings: Settings{Provider: "fake", Model: "review", Language: "pl"}}
	j.prepareReview(inv, opt.Settings)
	if len(j.batches) != 13 {
		t.Fatalf("expected 13 local batches, got %d", len(j.batches))
	}
	var locals, globals atomic.Int32
	model := func(ctx context.Context, task Task) (json.RawMessage, error) {
		_, raw, _ := strings.Cut(task.Prompt, "Input JSON\n")
		if strings.Contains(string(task.Schema), "reviewed_types") {
			globals.Add(1)
			var in globalInput
			if err := json.Unmarshal([]byte(raw), &in); err != nil {
				return nil, err
			}
			if strings.Contains(raw, "PRIVATE PASSAGE") || strings.Contains(raw, "proofs") || len(in.Active.Types) != 90 || locals.Load() != 13 {
				return nil, fmt.Errorf("wrong global input or order")
			}
			return globalAnswer(in.Active, SchemaOperation{"merge_type", "Candidate077", "Candidate000", "Same meaning in two groups."}), nil
		}
		var part struct{ Proposals []SchemaProposal }
		if err := json.Unmarshal([]byte(raw), &part); err != nil {
			return nil, err
		}
		var ds []map[string]string
		for _, p := range part.Proposals {
			ds = append(ds, map[string]string{"id": p.ID, "decision": "accept", "target": "", "reason": "Evidence checked."})
		}
		locals.Add(1)
		return json.Marshal(map[string]any{"decisions": ds})
	}
	ctx := t.Context()
	root := t.TempDir()
	task, err := j.review(ctx, root, opt, model)
	if err != nil || task != nil {
		t.Fatal(task, err)
	}
	if locals.Load() != 13 || globals.Load() != 1 || j.state.needsReview() {
		t.Fatal(locals.Load(), globals.Load())
	}
	got, err := j.state.compile()
	if err != nil || len(got.Types) != 89 || got.Aliases["Candidate077"] != "Candidate000" || j.state.GlobalReviews[0].Output != got.fingerprint() {
		t.Fatal("failed replay", err)
	}
	// Later batches are compiled against the already consolidated catalog.
	d := SchemaType{Name: "Candidate000", Profile: "grants", Description: "extra", Relations: []string{"refers_to"}}
	j.state.Proposals = append(j.state.Proposals, SchemaProposal{Definition: d, History: []SchemaDecision{{Decision: "accept", Actor: "ai"}}})
	got, err = j.state.compile()
	if err != nil || !slices.Contains(got.Types[d.Name].Relations, "refers_to") || !j.state.needsGlobalReview() {
		t.Fatal(err)
	}
}

func TestSchemaGlobalLegacyWorkspace(t *testing.T) {
	ctx := t.Context()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root, err := workspace.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ConfigureSchema(ctx, root, []string{"grants"}, nil); err != nil {
		t.Fatal(err)
	}
	err = inspect(ctx, root, func(dir *os.Root, l *workspace.RevisionLock, inv *inventory) error {
		s, err := readSchema(dir)
		if err != nil {
			return err
		}
		prev := s.files()
		s.Proposals = syntheticProposals(s.Active, 256)
		for i := range s.Proposals {
			choice := "accept"
			if i >= 78 {
				choice = "reject"
			}
			s.Proposals[i].History = []SchemaDecision{{Actor: "ai", Reason: "Previously reviewed", Decision: choice}}
		}
		return s.save(ctx, dir, l, prev, inv, "legacy review", nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	before, err := ShowSchema(root)
	if err != nil || !before.GlobalPending || before.Pending != 0 || before.Types != 90 {
		t.Fatal(before, err)
	}
	plan, err := Plan(ctx, root, PlanOptions{})
	if err != nil || plan.Next == nil || plan.Next.Action != "schema.review" || !plan.SchemaGlobalPending {
		t.Fatal(plan.Next, err)
	}
	var calls int
	run := func() (SchemaResult, error) {
		return RunSchema(ctx, root, "schema.review", WorkflowOptions{Workers: 8}, func(ctx context.Context, task Task) (json.RawMessage, error) {
			calls++
			if !strings.Contains(string(task.Schema), "reviewed_types") {
				return nil, fmt.Errorf("reran local batches")
			}
			return globalAnswer(before.State.Active, SchemaOperation{"merge_type", "Candidate077", "Candidate000", "Synonym"}), nil
		})
	}
	r, err := run()
	if err != nil || r.Types != 89 || r.Version != before.Version+1 || r.GlobalReviews != 1 || r.GlobalPending {
		t.Fatal(r, err)
	}
	again, err := run()
	if err != nil || again.Status != "up_to_date" || calls != 1 {
		t.Fatal(again, err, calls)
	}
	for _, path := range []string{"schemas/global-reviews/0001.gfb", "schemas/versions/" + before.Hash + ".gfb", "schemas/versions/" + r.Hash + ".gfb"} {
		if _, err = os.Stat(root + "/" + path); err != nil {
			t.Fatal(err)
		}
	}
}
func TestSchemaGlobalOperationsAndSafety(t *testing.T) {
	b, _ := domainBundle([]string{"grants"})
	s := SchemaState{Base: b}
	add := func(name, parent string, fields []SchemaField, rel ...string) {
		var err error
		b, err = b.add(SchemaType{Name: name, Extends: parent, Profile: "grants", Description: "test", Fields: fields, Relations: rel}, "")
		if err != nil {
			t.Fatal(err)
		}
	}
	add("Item", "", []SchemaField{{Name: "amount", Kind: "number", Description: "Amount"}}, "linked_to")
	add("LineItem", "", []SchemaField{{Name: "cost", Kind: "number", Description: "Cost"}, {Name: "title", Kind: "text", Description: "Title"}}, "connected_to")
	add("SubItem", "LineItem", nil)
	add("Published", "", nil)
	frozen := b.fingerprint()
	p := SchemaProposal{Definition: SchemaType{Name: "Deadline", Profile: "grants", Description: "Time", Fields: []SchemaField{{Name: "due_time", Kind: "text", Description: "Time"}}}, Proofs: []SchemaProof{{Document: "d", Revision: 1}}, History: []SchemaDecision{{Actor: "ai", Decision: "merge", Target: "Deadline"}, {Actor: "genesis", Decision: "ambiguous"}}}
	s.Proposals = []SchemaProposal{p}
	inv := &inventory{current: map[string]*DocumentStatus{"d": {Revision: 1}}, graph: delta{Artifacts: []artifact{{ID: "a", Type: "Published"}}}}
	batch := s.globalBatch(inv, s.globalInput(b, inv), Settings{})
	if err := batch.apply([]byte(`{"reviewed_types":["Item","Item"],"operations":[],"summary":"partial"}`)); err == nil || len(s.GlobalReviews) != 0 {
		t.Fatal("incomplete coverage accepted")
	}
	answer := globalAnswer(b,
		SchemaOperation{"merge_type", "LineItem", "Item", "Same class"},
		SchemaOperation{"merge_field", "Item.cost", "Item.amount", "Same amount"},
		SchemaOperation{"merge_relation", "Item.connected_to", "Item.linked_to", "Same link"},
		SchemaOperation{"set_parent", "Item", "Object", "An item is an object"},
		SchemaOperation{"include", "P1.due_time", "Deadline", "Recovered time field"},
		SchemaOperation{"merge_type", "Deadline", "Item", "Protected base"},
		SchemaOperation{"merge_field", "Item.title", "Item.amount", "Incompatible"},
		SchemaOperation{"set_parent", "Item", "SubItem", "Cycle"},
		SchemaOperation{"merge_type", "Published", "Item", "Existing facts"},
		SchemaOperation{"include", "P1.hallucination", "Deadline", "Invented field"},
		SchemaOperation{"keep_separate", "Item", "Published", "Different concepts"})
	if err := batch.apply(answer); err != nil {
		t.Fatal(err)
	}
	round := s.GlobalReviews[0]
	if b.fingerprint() != frozen {
		t.Fatal("mutated input")
	}
	for i, d := range round.Decisions {
		if i < 5 {
			if d.Status != "applied" {
				t.Fatalf("operation %d: %+v", i, d)
			}
			var err error
			b, err = s.applyGlobal(b, d.SchemaOperation)
			if err != nil {
				t.Fatal(err)
			}
		} else if i < 10 && (d.Status != "ambiguous" || d.Issue == "") {
			t.Fatal(d)
		}
	}
	if round.Output != b.fingerprint() || b.Types["SubItem"].Extends != "Item" || b.Types["Item"].Extends != "Object" || b.member("Deadline", "due_time").Kind != "text" {
		t.Fatal("bad catalog")
	}
	fact := delta{Artifacts: []artifact{{ID: "a", Type: "LineItem"}, {ID: "b", Type: "SubItem"}}, Assertions: []assertion{{Subject: "a", Predicate: "cost", Value: "12"}}, Relations: []relation{{Subject: "b", Predicate: "connected_to"}}}
	if err := b.validateFacts(&fact, nil); err != nil || fact.Artifacts[0].Type != "Item" || fact.Assertions[0].Predicate != "amount" || fact.Relations[0].Predicate != "linked_to" {
		t.Fatal(fact, err)
	}
}

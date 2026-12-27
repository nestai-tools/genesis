package analysis

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/internal/workspace"
)

func TestSchemaSizeWarningSurvivesReload(t *testing.T) {
	ctx := t.Context()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root, err := workspace.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	initial, err := ConfigureSchema(ctx, root, []string{"grants"}, nil)
	if err != nil || initial.SizeWarning != nil || bytes.Contains(schemaJSON(initial), []byte("schema_size_warning")) {
		t.Fatal(initial, err)
	}
	var blocked []string
	err = inspect(ctx, root, func(dir *os.Root, l *workspace.RevisionLock, inv *inventory) error {
		s, err := readSchema(dir)
		if err != nil {
			return err
		}
		prev := s.files()
		s.Proposals = syntheticProposals(s.Active, 75)
		j := schemaJob{state: s}
		for i := range j.state.Proposals {
			p := &j.state.Proposals[i]
			p.Definition.Description += strings.Repeat("ą", 750)
			p.ID = digest(schemaJSON([]any{p.Base, p.Definition}))
			j.pending = append(j.pending, i)
			j.decisions = append(j.decisions, SchemaDecision{Actor: "ai", Decision: "accept", Reason: "Reviewed"})
		}
		j.reconcile(inv)
		for _, p := range j.state.Proposals {
			if p.BlockedBySize() {
				blocked = append(blocked, p.ID)
			}
		}
		return j.state.save(ctx, dir, l, prev, inv, "size test", nil)
	})
	if err != nil || len(blocked) < 2 || len(blocked) == 75 {
		t.Fatal(err, len(blocked))
	}
	after, err := ShowSchema(root)
	if err != nil || after.Pending != 0 || after.SizeWarning == nil {
		t.Fatal(after, err)
	}
	raw, err := json.Marshal(after.State.Active)
	want := SchemaSizeStats{Bytes: len(raw), LimitBytes: 96_000, BlockedProposals: len(blocked), TypeNames: len(blocked), Documents: 1}
	if err != nil || *after.SizeWarning != want || len(raw) > want.LimitBytes {
		t.Fatal(after.SizeWarning, want, err)
	}
	status, err := Status(ctx, root)
	if err != nil || status.SchemaSizeWarning == nil || *status.SchemaSizeWarning != want || status.SchemaPending != 0 {
		t.Fatal(status.SchemaSizeWarning, status.SchemaPending, err)
	}
	if !bytes.Contains(schemaJSON(status), []byte(`"schema_size_warning"`)) {
		t.Fatal("warning missing from status JSON")
	}
	fixed, err := CorrectSchema(ctx, root, blocked[0], "reject", "Reviewed manually")
	if err != nil || fixed.SizeWarning == nil || fixed.SizeWarning.BlockedProposals != len(blocked)-1 || fixed.Hash != after.Hash {
		t.Fatal(fixed.SizeWarning, err)
	}
}

func TestSchemaSizeWarningUsesOnlyFinalGenesisDecisions(t *testing.T) {
	block := SchemaDecision{Actor: "genesis", Decision: "ambiguous", Reason: "schema exceeds 96 KB"}
	model := SchemaDecision{Actor: "ai", Decision: "ambiguous", Reason: block.Reason}
	other := SchemaDecision{Actor: "genesis", Decision: "ambiguous", Reason: "draft conflict"}
	s := SchemaState{Proposals: []SchemaProposal{
		{},
		{History: []SchemaDecision{model}},
		{History: []SchemaDecision{block, other}},
	}}
	if s.sizeWarning() != nil {
		t.Fatal("pending, model or superseded decisions must not trigger the limit warning")
	}
	p := SchemaProposal{Definition: SchemaType{Name: "Foo"}, History: []SchemaDecision{block},
		Proofs: []SchemaProof{{Document: "one"}, {Document: "one"}, {Document: "two"}}}
	s.Proposals = append(s.Proposals, p, p)
	if w := s.sizeWarning(); w == nil || w.BlockedProposals != 2 || w.TypeNames != 1 || w.Documents != 2 {
		t.Fatal(w)
	}
}

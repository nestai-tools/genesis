package analysis_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func TestSchemaRecoveryRetainsValidSiblingAndOrder(t *testing.T) {
	const left, right = "Wymagane 5 lat pracy.", "Minimalne doświadczenie to 4 lata."
	root := sample(t, left+"\n\n"+right)
	enableGrants(t, root)
	opt := analysis.WorkflowOptions{Workers: 2}
	ctx := t.Context()
	if _, err := analysis.Process(ctx, root, analysis.ProcessOptions{Until: "structure", WorkflowOptions: opt}, onePerBlock); err != nil {
		t.Fatal(err)
	}
	good := func(b int, quote string) []byte {
		raw := proposeField("SpecialistRequirement", "Requirement", "minimum_experience", "duration", "pracy", quote)
		return []byte(strings.Replace(string(raw), `"block":1`, fmt.Sprintf(`"block":%d`, b), 1))
	}
	var roots, first, second int
	resume := false
	answer := func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		_, payload, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var in struct{ Blocks []analysis.InputBlock }
		if err := json.Unmarshal([]byte(payload), &in); err != nil {
			return nil, err
		}
		if len(in.Blocks) == 2 {
			roots++
			if roots == 2 && !strings.Contains(task.Prompt, "unique verbatim quote in assigned block 1") {
				return nil, errors.New("missing repair instructions")
			}
			return good(1, "Untrusted invented text"), nil
		}
		if len(in.Blocks) != 1 || !strings.Contains(task.Prompt, "Reserved field") {
			return nil, errors.New("bad child assignment")
		}
		if in.Blocks[0].ID == 2 {
			second++
			return good(2, right), nil
		}
		first++
		if resume {
			return good(1, left), nil
		}
		// The sibling has this exact quote. A child cannot cite it.
		return good(2, right), nil
	}
	_, err := analysis.RunSchema(ctx, root, "schema.discover", opt, answer)
	if !errors.Is(err, analysis.ErrBlocked) || roots != 2 || first != 2 || second != 1 {
		t.Fatalf("unexpected failure %v, calls %d %d %d", err, roots, first, second)
	}
	if len(schemaState(t, root).Proposals) != 0 {
		t.Fatal("partial discovery published")
	}
	resume = true
	if _, err = analysis.RunSchema(ctx, root, "schema.discover", opt, answer); err != nil {
		t.Fatal(err)
	}
	state := schemaState(t, root)
	if roots != 2 || first != 3 || second != 1 || len(state.Proposals) != 1 {
		t.Fatalf("unnecessary repetition: %d %d %d; proposals %d", roots, first, second, len(state.Proposals))
	}
	proofs := state.Proposals[0].Proofs
	if len(proofs) != 2 || proofs[0].Block != 1 || proofs[0].Quote != left || proofs[1].Block != 2 || proofs[1].Quote != right {
		t.Fatal(proofs)
	}
}

func TestSchemaRecoveryRedactsInvalidField(t *testing.T) {
	root := structuredGrants(t, false)
	calls := 0
	_, err := analysis.RunSchema(t.Context(), root, "schema.discover", analysis.WorkflowOptions{}, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		calls++
		if calls == 2 && (strings.Contains(task.Prompt, "secret-field") || !strings.Contains(task.Prompt, "check field names")) {
			return nil, errors.New("unsafe or missing diagnostic")
		}
		return proposeField("SpecialistRequirement", "Requirement", "secret-field", "duration", "pracy", personnel), nil
	})
	if !errors.Is(err, analysis.ErrBlocked) || calls != 2 || strings.Contains(err.Error(), "secret-field") {
		t.Fatal(calls, err)
	}
	files, err := filepath.Glob(filepath.Join(root, ".genesis/analysis/*.failures"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil || strings.Contains(string(data), "secret-field") || !strings.Contains(string(data), "check field names") {
		t.Fatal(err, string(data))
	}
}

package analysis_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

func validationGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=Genesis", "-c", "user.email=genesis@localhost"}, args...)...)
	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s (%v)", args, raw, err)
	}
	return strings.TrimSpace(string(raw))
}

func TestValidateProjections(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	accept := func(id, reply string) {
		t.Helper()
		modelRun(t, root, id, "structure", sections)
		proposal := modelRun(t, root, id, "knowledge", reply)
		if _, err := analysis.ReviewChange(ctx, root, proposalID(proposal), true, nil); err != nil {
			t.Fatal(err)
		}
	}
	accept("book", knowledge)
	head := func() string { return validationGit(t, root, "rev-parse", "HEAD") }
	first := head()
	v, err := analysis.KnowledgeView(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	var cat string
	for _, a := range v.Entities {
		if a.Label == "Kot" {
			cat = a.ID
		}
	}
	addText(t, root, "other", "Kot spotkał mysz.")
	accept("other", fmt.Sprintf(`{"artifacts":[{"key":"m","label":"Mysz","type":"Animal","aliases":[],"description":"Małe zwierzę"}],"mentions":[{"artifact":"m","name":"mysz","block":1,"quote":"mysz"},{"artifact":"%s","name":"Kot","block":1,"quote":"Kot spotkał mysz."}],"assertions":[],"relations":[{"subject":"%s","target":"m","predicate":"spotkał","block":1,"quote":"Kot spotkał mysz."}]}`, cat, cat))
	last := head()
	// Only committed snapshots are read. Preserve both the working tree and index.
	p := filepath.Join(root, "projections", "index.md")
	if err := os.WriteFile(p, []byte("local edit"), 0600); err != nil {
		t.Fatal(err)
	}
	validationGit(t, root, "add", "--", "projections/index.md")
	before := validationGit(t, root, "status", "--porcelain")
	input := genesis.Input{Root: root, Queries: []string{"Kot", "Mysz"}, Limit: 3}
	raw, err := genesis.Invoke(ctx, "project.validate", input, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := raw.(analysis.ValidationResult)
	if r.Status != "passed" || r.Published != "current" || !r.NoCommit || r.Repeat.Built != 0 || r.Digest != r.FullDigest || len(r.Steps) != 2 || r.Steps[0].Commit != first || r.Steps[1].Commit != last || r.Steps[1].LostIDs != (analysis.Counts{}) || r.Full.Counts.Artifacts != 3 || r.Full.Counts.Relations != 2 || r.Full.Built != r.Full.Pages || r.Steps[1].Reused == 0 || r.Documents == 0 || len(r.Queries) != 2 || r.Queries[0].First != cat {
		t.Fatalf("unexpected result %+v", r)
	}
	if head() != last || before != validationGit(t, root, "status", "--porcelain") || string(read(t, p)) != "local edit" {
		t.Fatal("validation modified the original repository")
	}
	// The independent renders still agree. A damaged tracked page must fail.
	validationGit(t, root, "commit", "-qm", "edited index")
	r, err = analysis.ValidateProjections(ctx, root, analysis.ValidateOptions{Commits: []string{first[:9], "HEAD"}})
	if err != nil || r.Status != "failed" || r.Published != "different" || len(r.Differences) != 1 || r.Differences[0] != "Git: projections/index.md" {
		t.Fatalf("edited page missed: %v %+v", err, r)
	}
	for _, ids := range [][]string{{last, first}, {first, first}, {"--output=/tmp/unwanted"}, {"HEAD~1"}} {
		if _, e := analysis.ValidateProjections(ctx, root, analysis.ValidateOptions{Commits: ids}); e == nil {
			t.Errorf("accepted invalid commits %v", ids)
		}
	}
}

func TestValidationRejectsEmptyOrUnsafeSnapshot(t *testing.T) {
	root := sample(t, example)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	if _, err := analysis.ValidateProjections(t.Context(), root, analysis.ValidateOptions{}); err == nil {
		t.Fatal("expected an error before approval")
	}
	if err := os.Symlink("../genesis.init.json", filepath.Join(root, "sources", "link")); err != nil {
		t.Skip(err)
	}
	validationGit(t, root, "add", "--", "sources/link")
	validationGit(t, root, "commit", "-qm", "link")
	if _, err := analysis.ValidateProjections(t.Context(), root, analysis.ValidateOptions{}); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("link %v", err)
	}
	if entries, err := os.ReadDir(tmp); err != nil || len(entries) != 0 {
		t.Fatalf("private files left behind %v %v", entries, err)
	}
}

func TestValidationWithoutPublishedViews(t *testing.T) {
	root := sample(t, example)
	modelRun(t, root, "book", "structure", sections)
	p := modelRun(t, root, "book", "knowledge", knowledge)
	if _, err := analysis.ReviewChange(t.Context(), root, proposalID(p), true, nil); err != nil {
		t.Fatal(err)
	}
	// Older workspaces have accepted inputs but no tracked projections.
	validationGit(t, root, "rm", "-r", "--cached", "--", "projections")
	validationGit(t, root, "commit", "-qm", "legacy layout")
	var messages []string
	result, err := analysis.ValidateProjections(t.Context(), root, analysis.ValidateOptions{
		Commits: []string{"HEAD"}, Progress: func(msg string) { messages = append(messages, msg) },
	})
	if err != nil || result.Status != "passed" || result.Published != "absent" || len(result.Steps) != 1 || len(messages) < 3 || len(result.Queries) != 1 || result.Queries[0].Hits == 0 || result.Limit != 12 {
		t.Fatal(err, result, messages)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := analysis.ValidateProjections(ctx, root, analysis.ValidateOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled replay, got %v", err)
	}
}

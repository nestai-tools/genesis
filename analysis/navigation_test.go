package analysis_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/projection"
)

func TestNavigationAcrossDocuments(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	modelRun(t, root, "book", "structure", strings.Replace(sections, `"topics":[]`, `"topics":["łąka"]`, 1))
	proposal := modelRun(t, root, "book", "knowledge", knowledge)
	invoke := func(action string, in genesis.Input) analysis.Navigation {
		t.Helper()
		in.Root = root
		raw, err := genesis.Invoke(ctx, action, in, nil)
		if err != nil {
			t.Fatal(err)
		}
		return raw.(analysis.Navigation)
	}
	if invoke("search", genesis.Input{Query: "Kot"}).Total != 0 {
		t.Fatal("leaked pending knowledge")
	}
	if _, err := analysis.ReviewChange(ctx, root, proposalID(proposal), true, nil); err != nil {
		t.Fatal(err)
	}
	match := invoke("search", genesis.Input{Query: "KOTA", Type: "animal"})
	if match.Total != 1 || match.Matches[0].Label != "Kot" {
		t.Fatal(match)
	}
	cat := match.Matches[0].ID
	alice := invoke("search", genesis.Input{Query: "Alicja", Type: "Person"}).Matches[0].ID
	first := invoke("artifact", genesis.Input{ID: alice})
	if first.Total != 1 || first.Items[0].Source.Block != 1 || first.Items[0].Source.Archived {
		t.Fatal(first)
	}
	if hit := invoke("search", genesis.Input{Query: "ŁĄKA"}); len(hit.Sections) != 1 {
		t.Fatal(hit)
	}
	dir := filepath.Join(root, "projections")
	manifest := filepath.Join(dir, "manifest.gfb")
	initial := read(t, manifest)
	var m projection.Manifest
	if err := wire.Unmarshal(initial, &m); err != nil || m.Snapshot != first.Snapshot {
		t.Fatal("inconsistent snapshots", err)
	}
	for path, meta := range m.Resources {
		data := read(t, filepath.Join(dir, path))
		if projection.Hash(data) != meta.Hash || projection.Tokens(string(data)) != meta.Tokens {
			t.Fatal("invalid resource", path)
		}
	}
	addText(t, root, "other", "Kot spotkał mysz.")
	modelRun(t, root, "other", "structure", sections)
	added := modelRun(t, root, "other", "knowledge", fmt.Sprintf(`{"artifacts":[{"key":"m","label":"Mysz","type":"Animal","aliases":[],"description":"Małe zwierzę"}],"mentions":[{"artifact":"m","name":"mysz","block":1,"quote":"mysz"},{"artifact":"%s","name":"Kot","block":1,"quote":"Kot spotkał mysz."}],"assertions":[],"relations":[{"subject":"%s","target":"m","predicate":"spotkał","block":1,"quote":"Kot spotkał mysz."}]}`, cat, cat))
	if !bytes.Equal(initial, read(t, manifest)) {
		t.Fatal("proposal changed projections")
	}
	if _, err := analysis.ReviewChange(ctx, root, proposalID(added), true, nil); err != nil {
		t.Fatal(err)
	}
	one := invoke("relations", genesis.Input{ID: alice, Depth: 1})
	two := invoke("relations", genesis.Input{ID: alice, Depth: 2})
	if one.Total != 1 || two.Total != 2 || two.Items[1].Depth != 2 || two.Items[1].Subject != cat || two.Items[1].Source.DocumentID != "other" {
		t.Fatal(one, two)
	}
	timeline := invoke("timeline", genesis.Input{ID: cat})
	if timeline.Items[0].Source.DocumentID != "book" || timeline.Items[timeline.Total-1].Source.DocumentID != "other" {
		t.Fatal(timeline)
	}
	partial := invoke("timeline", genesis.Input{ID: cat, Limit: 1, Offset: 1})
	if !partial.More || partial.Items[0].ID != timeline.Items[1].ID || partial.Snapshot != timeline.Snapshot {
		t.Fatal(partial)
	}
	for _, budget := range []int{1, 20, 100, 1000} {
		out := invoke("context", genesis.Input{Query: cat, Budget: budget})
		p := out.Context
		if p.Tokens > budget || p.Tokens != projection.Tokens(p.Content) || p.Evidence+p.Unread != timeline.Entity.Counts.Evidence {
			t.Fatal(p)
		}
		if budget == 1 && (!out.More || p.Content != "") {
			t.Fatal(p)
		}
		if budget == 1000 && (out.More || strings.Count(p.Content, "Kot spotkał mysz.") != 1 || !strings.Contains(p.Content, "documents/other/sections/0001.md")) {
			t.Fatal(p)
		}
	}
	now := read(t, manifest)
	if bytes.Equal(now, initial) {
		t.Fatal("missing automatic refresh")
	}
	before, err := analysis.ProjectKnowledge(ctx, root, true, false)
	if err != nil || before.Reused != before.Pages || before.Built != 0 || len(before.Changed) != 0 {
		t.Fatal(before, err)
	}
	fresh, err := analysis.ProjectKnowledge(ctx, root, false, true)
	if err != nil || fresh.Reused != 0 || fresh.Built != fresh.Pages || !bytes.Equal(now, read(t, manifest)) {
		t.Fatal("different full build", fresh, err)
	}
	addText(t, root, "book", "Kolejne wydanie.")
	after := invoke("timeline", genesis.Input{ID: cat})
	if !after.Items[0].Source.Archived || after.Items[0].Source.Path != "" || after.Snapshot == timeline.Snapshot {
		t.Fatal(after)
	}
	plan, err := analysis.ProjectKnowledge(ctx, root, true, false)
	if err != nil || len(plan.Removed) != 0 || len(plan.Changed) != 0 || plan.Reused != plan.Pages || bytes.Equal(now, read(t, manifest)) {
		t.Fatal(plan, err)
	}
	if _, err := analysis.ProjectKnowledge(ctx, root, false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "topics/book.md")); !os.IsNotExist(err) {
		t.Fatal("obsolete topics remain")
	}
}

func TestProjectionOwnershipAndRebuild(t *testing.T) {
	ctx := t.Context()
	root, id := identityPair(t)
	dir := filepath.Join(root, "projections")
	name := filepath.Join(dir, "index.md")
	generated := read(t, name)
	note := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(note, []byte("Keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	p, err := analysis.ProjectKnowledge(ctx, root, false, false)
	if err != nil || p.Built != 1 || !bytes.Equal(read(t, name), generated) || string(read(t, note)) != "Keep" {
		t.Fatal(p, err)
	}
	if err := os.WriteFile(name, []byte("Edited"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := analysis.ProjectKnowledge(ctx, root, false, true); err == nil {
		t.Fatal("clobbered edited index")
	}
	review, err := analysis.ReviewChange(ctx, root, id, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	choices := map[string]string{}
	for _, m := range review.Matches {
		choices[m.Incoming] = m.Incoming
	}
	if _, err := analysis.ReviewChange(ctx, root, id, true, choices); err == nil {
		t.Fatal("accepted over local edits")
	}
	if _, err := os.Stat(filepath.Join(root, "knowledge/accepted", id+".gfb")); !os.IsNotExist(err) {
		t.Fatal("partial acceptance")
	}
	if string(read(t, name)) != "Edited" {
		t.Fatal("overwritten edit")
	}
}

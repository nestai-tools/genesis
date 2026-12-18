package analysis

import (
	"os"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/projection/indexes"
)

func TestGraphMarkdownCitations(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	for _, p := range []string{"knowledge/artifacts", "knowledge/evidence", "documents/story/sections"} {
		if err := dir.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, text string) {
		t.Helper()
		if err := dir.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const id = "d744c961-12b6-5499-8b3a-a586f9d0ef90"
	c := indexes.GraphSource{ID: id, Document: "story", Path: "documents/story/sections/0001.md", Block: 4, Revision: 2}
	root := &indexes.Branch{GraphCard: indexes.GraphCard{ID: "a", Label: "A", Path: "knowledge/artifacts/a.md"}}
	write(root.Path, "# A\n\n`a`\n\nText\n")
	write(c.Path, "# Chapter\n\n### Blok 4 · fragment 1 · [40, 48)\n\n    Żółw!\n\n")
	raw := `{"schema":"genesis.evidence/v1","document_id":"story","revision":2,"id":"` + id + `","fragment":1,"start_byte":40,"end_byte":47,"quote":"Żółw"}`
	write("knowledge/evidence/"+id+".json", raw)
	root.Sources = []indexes.GraphSource{c}
	out := indexes.GraphResult{Root: root}
	if err := graphMarkdown(dir, &out, false); err != nil || root.Sources[0].Quote != "" {
		t.Fatal(err, root)
	}
	if err := graphMarkdown(dir, &out, true); err != nil || root.Sources[0].Quote != "Żółw" {
		t.Fatal(err, root)
	}
	for _, bad := range []string{strings.Replace(raw, "Żółw", "Żółt", 1), strings.Replace(raw, "40", "41", 1), strings.Replace(raw, "story", "other", 1), strings.Replace(raw, "revision\":2", "revision\":3", 1)} {
		write("knowledge/evidence/"+id+".json", bad)
		if graphMarkdown(dir, &out, true) == nil {
			t.Fatal("accepted incorrect evidence", bad)
		}
	}
	root.Sources[0].Path = "documents/story/../../other.md"
	if graphMarkdown(dir, &out, false) == nil {
		t.Fatal("accepted invalid path")
	}
}

func TestStructuralGraphMarkdown(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	base := "knowledge/structural-discovery/" + strings.Repeat("a", 64) + "/"
	for _, path := range []string{base, "knowledge/structural-discovery/evidence", "documents/story/sections"} {
		if err := dir.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	id := "d744c961-12b6-5499-8b3a-a586f9d0ef90"
	c := indexes.GraphSource{ID: id, Document: "story", Path: "documents/story/sections/0001.md", Block: 4, Revision: 2}
	node := structuralNode{Entity: Entity{ID: "section", Type: "Chapter", Label: "Żółw", Card: base + "section.md"}, source: &Citation{evidence: evidence{ID: id, Quote: "Żółw"}}}
	for path, body := range map[string]string{
		node.Card: string(node.markdown()),
		c.Path:    "# Chapter\n\n### Blok 4 · fragment 1 · [40, 48)\n\n    Żółw!\n\n",
		"knowledge/structural-discovery/evidence/" + id + ".json": `{"schema":"genesis.evidence/v1","document_id":"story","revision":2,"id":"` + id + `","fragment":1,"start_byte":40,"end_byte":47,"quote":"Żółw"}`,
	} {
		if err := dir.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	root := &indexes.Branch{GraphCard: indexes.GraphCard{ID: node.ID, Label: node.Label, Path: node.Card}, Sources: []indexes.GraphSource{c}}
	out := indexes.GraphResult{Root: root}
	if err := graphMarkdown(dir, &out, true); err != nil || root.Sources[0].Quote != "Żółw" {
		t.Fatal(root, err)
	}
	root.Path = "knowledge/structural-discovery/bad/section.md"
	if graphMarkdown(dir, &out, true) == nil {
		t.Fatal("accepted invalid report path")
	}
}

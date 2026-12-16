package analysis

import (
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/projection/indexes"
)

func TestSectionMarkdownPreservesVerbatimSource(t *testing.T) {
	body := "  start\n\n### Blok 2 · fragment 1\n    code\nend  \n"
	section := "# Title\n\n### Blok 1 · fragment 1 · [0, 100)\n\n    " + strings.ReplaceAll(body, "\n", "\n    ") + "\n\n### Blok 2 · fragment 2\n\n    second\n\n"
	for i, want := range []string{body, "second"} {
		if actual, err := verifiedBlock("0001.md", section, i+1, want); err != nil || actual != want {
			t.Fatalf("%q %v", actual, err)
		}
	}
	for _, page := range []string{strings.Replace(section, "start", "changed", 1), strings.Replace(section, "\n\n    ", "\n\n", 1), section} {
		if _, err := verifiedBlock("0001.md", page, 1, "second"); err == nil {
			t.Fatal("wrong citation accepted")
		}
	}
	if _, err := markdownBlock(section, 3); err == nil {
		t.Fatal("missing block accepted")
	}
}

func TestIndexedContextCitesOnlyMatchingMarkdown(t *testing.T) {
	const file = "documents/demo/sections/0001.md"
	const address = " · [demo · r1 · fragment 1 · bajty 0–10 · blok 2](../../" + file + ")"
	hits := []indexes.Hit{
		{Kind: "artifact", Label: "A", Path: "card.md"},
		{Kind: "section", Label: "Chapter", Path: file},
		{Kind: "block", Doc: "demo", Revision: 1, Block: 2, Path: file, Text: "A met B."},
	}
	attachStatements(hits, map[string]string{"card.md": "- **wrong**" + strings.Replace(address, "r1", "r2", 1) + "\n- [A](947f652f-8114-53e1-bf0e-853a87bebf27.md) → **met** → B" + address})
	p := indexedPacket(hits, 200)
	if p.Included != 1 || p.Evidence != 1 || !strings.Contains(p.Content, "A → **met** → B") || strings.Contains(p.Content, "wrong") || !strings.Contains(p.Content, "A met B.") {
		t.Fatal(p)
	}
	if p := indexedPacket(hits, 3); p.Evidence != 0 || p.Unread != 1 || p.Tokens > 3 || strings.Contains(p.Content, "**met**") {
		t.Fatal(p)
	}
}

package analysis

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/internal/wire"
)

func TestLocalKnowledgeValues(t *testing.T) {
	blocks := []InputBlock{
		{ID: 1, Text: "Min. 500 do maks. 1000 znaków. Maksymalnie 320 000 PLN, min. 15,00%."},
		{ID: 2, Text: "Budżet 2\u00a0000,50 zł do 29.02.2024 lub 2025-01-03."},
		{ID: 3, Text: "31.02.2024 2023-02-29 1,000 PLN -20% 12/24 nr 007 art. 30a"},
		{ID: 4, Text: "at most 17 characters, 4.5% and 50 USD"},
		{ID: 5, Text: strings.Repeat("20% ", 33)},
	}
	b := findLiterals(blocks)
	if len(b.values) != 3 || !slices.Equal(b.values[1], []string{"500", "1000", "320000", "15.00"}) ||
		!slices.Equal(b.values[2], []string{"2000.50", "2024-02-29", "2025-01-03"}) || !slices.Equal(b.values[4], []string{"17", "4.5", "50"}) {
		t.Fatal(b.values)
	}

	const reply = `{"artifacts":[],"mentions":[],"relations":[],"evidence":[{"block":1,"quote":"@full"}],"assertions":[{"s":"a","p":"minimum","i":0,"e":0},{"s":"a","p":"maximum","i":1,"e":0}]}`
	raw, err := b.expandEvidence([]byte(reply))
	var p proposal
	if err != nil || wire.Unmarshal(raw, &p) != nil || len(p.Assertions) != 2 || p.Assertions[0].Value != "500" || p.Assertions[1].Value != "1000" || p.Assertions[0].Quote != blocks[0].Text {
		t.Fatal(string(raw), err)
	}
	for _, bad := range []string{
		strings.Replace(reply, `"i":0`, `"i":4`, 1),
		strings.Replace(reply, `"e":0`, `"e":1`, 1),
		strings.Replace(reply, "@full", "Min. 500", 1),
		strings.Replace(reply, `"block":1`, `"block":9`, 1),
		strings.Replace(reply, `"i":0`, `"i":0,"value":"999"`, 1),
	} {
		if _, err := b.expandEvidence([]byte(bad)); err == nil {
			t.Error("accepted invalid confirmation", bad)
		}
	}
	if _, err := findLiterals([]InputBlock{{ID: 1, Text: strings.Repeat("a", 601) + blocks[0].Text}}).expandEvidence([]byte(reply)); err == nil {
		t.Error("oversize @full")
	}
	if !simpleKnowledge(blocks[:1], nil, b) || simpleKnowledge([]InputBlock{{ID: 1, Text: "Maks. 500 znaków, chyba że jest inaczej."}}, nil, b) ||
		simpleKnowledge(blocks[:1], []section{{Layout: []layoutItem{{Kind: "diagram"}}}}, b) {
		t.Error("incorrect route")
	}
}

func TestRevisionCacheBoundaries(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err = dir.MkdirAll(".genesis/analysis", 0700); err != nil {
		t.Fatal(err)
	}
	r := run{Revision: 1, DocumentID: "book", Settings: Settings{Model: "strong"}, DomainSHA: "one"}
	task := Task{Ticket: digest([]byte("original")), Prompt: "context"}
	raw, err := wire.Marshal("answer")
	if err != nil {
		t.Fatal(err)
	}
	path := ".genesis/analysis/" + task.Ticket + ".gfb"
	if err := dir.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	cache := revisionKey(r, task)
	cache.visual = true
	cache.remember(dir, task.Ticket, raw)
	next := r
	next.Revision++
	if revisionKey(next, task).previous(dir) != nil {
		t.Fatal("reused visual answer")
	}
	cache.visual = false
	cache.remember(dir, task.Ticket, raw)
	if cache.previous(dir) != nil || !slices.Equal(revisionKey(next, task).previous(dir), raw) {
		t.Fatal("wrong revision")
	}
	for _, change := range []func(*run){
		func(r *run) { r.Model = "light" }, func(r *run) { r.Language = "en" }, func(r *run) { r.DomainSHA = "two" }, func(r *run) { r.SkillSHA = "changed" },
		func(r *run) { r.SchemaSHA = "new" }, func(r *run) { r.DocumentID = "other" },
	} {
		v := next
		change(&v)
		if revisionKey(v, task).previous(dir) != nil {
			t.Fatal("stale metadata", v)
		}
	}
	if revisionKey(next, Task{Prompt: "new context"}).previous(dir) != nil {
		t.Fatal("stale prompt")
	}
	if err := dir.WriteFile(path, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if revisionKey(next, task).previous(dir) != nil {
		t.Fatal("reused corrupt answer")
	}
}

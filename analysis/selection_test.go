package analysis

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/projection/indexes"
)

func TestCrosscheckScanUnicodeAliasesAndBoundaries(t *testing.T) {
	p := CheckPlan{
		Groups: [][]artifact{{{ID: "first", Label: "KOT", Aliases: []string{"Łódź", "a+b", "SK", "Dwa słowa"}}, {ID: "second", Label: "kot"}}},
		Documents: []CheckDocument{{ID: "book", Blocks: []InputBlock{
			{ID: 1, Text: "kotka, 3kot, kotą, aab."},
			{ID: 2, Text: "KoT! Kot i łÓDŹ."},
			{ID: 3, Text: "ſk"},
			{ID: 4, Text: "(A+B)"},
			{ID: 5, Text: "Dwa\n  słowa"},
		}}},
		Jobs: []CheckJob{{Group: 1, Document: "book"}},
	}
	if err := p.scan(t.Context(), 2); err != nil {
		t.Fatal(err)
	}
	hits := p.Jobs[0].Matches
	if !slices.Equal(hits["first"], []int{2, 3, 4, 5}) || !slices.Equal(hits["second"], []int{2}) {
		t.Fatal(hits)
	}
}

func TestWordPostingsRequireNearbyTerms(t *testing.T) {
	postings := wordPostings{"rotating": {1, 2}, "sphere": {1, 3}, "ellipticity": {4, 5, 6}}
	offsets := []int{0, 0, 1, 1, 2, 2, 2}
	selected := make([]bool, 3)
	postings.include("sphere rotating", offsets, selected)
	postings.include("ellipticity", offsets, selected)
	if !slices.Equal(selected, []bool{true, false, true}) {
		t.Fatal(selected)
	}
}

func TestAdaptiveWindowsDeterministicAndBounded(t *testing.T) {
	sig := &indexes.Signals{
		Sections:  map[indexes.Block][]float32{},
		Artifacts: map[string][]float32{},
		Anchors:   map[string][]indexes.Block{"a0": {{Doc: "big", Number: 7}}},
	}
	var groups [][]artifact
	for i := range 10 {
		id := fmt.Sprintf("a%d", i)
		sig.Artifacts[id] = []float32{1}
		groups = append(groups, []artifact{{ID: id, Label: id}})
	}
	big := CheckDocument{ID: "big"}
	for i := range 10 {
		big.Blocks = append(big.Blocks, InputBlock{ID: i + 1, Text: strings.Repeat("x", 33000)})
		sig.Sections[indexes.Block{Doc: "big", Number: i + 1}] = []float32{float32(10-i) / 10}
	}
	small := CheckDocument{ID: "small", Blocks: []InputBlock{{ID: 1, Text: "one"}}}
	sig.Sections[indexes.Block{Doc: "small", Number: 1}] = []float32{1}
	run := func(workers int) CheckPlan {
		p := CheckPlan{Documents: []CheckDocument{big, small}, Groups: groups, Jobs: make([]CheckJob, 20)}
		p.Jobs[0].Matches = map[string][]int{"a0": {8}}
		if err := p.choose(t.Context(), workers, sig); err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := run(1)
	if !reflect.DeepEqual(p, run(4)) {
		t.Fatal("worker count changed selection")
	}
	for _, b := range []int{1, 2, 7, 8} {
		if !p.Covers("big", "a0", b) {
			t.Errorf("missing required block %d", b)
		}
	}
	if len(p.Windows) >= p.strictBatches || p.strictBatches != 110 || !slices.Equal(p.FullDocuments, []string{"small"}) {
		t.Fatal(p.strictBatches, len(p.Windows), p.FullDocuments)
	}
	if p.Covers("other", "a0", 1) || p.Covers("big", "a0", 11) {
		t.Fatal("invented coverage")
	}
}

func TestCompactCheckBindsLocalIDsAndRange(t *testing.T) {
	doc := CheckDocument{ID: "book", Blocks: []InputBlock{{ID: 1, Text: "X"}, {ID: 2, Text: "X"}}}
	answer := CheckAnswer{compact: true, Group: 1, Artifacts: []string{"first", "second"}}
	var got []Finding
	b := checkBatch(doc, answer, []artifact{{ID: "first"}, {ID: "second"}}, doc.Blocks[1:], map[string]bool{"first": true, "second": true}, &got, true, nil)
	raw := `{"findings":[{"kind":"relation","artifact":"1","target":"2","predicate":"knows","block":2,"quote":"X","note":"explicit"}]}`
	for _, bad := range []string{strings.Replace(raw, `"1"`, `"first"`, 1), strings.Replace(raw, `"2"`, `"3"`, 1), strings.Replace(raw, ":2,", ":1,", 1)} {
		if b.apply([]byte(bad)) == nil {
			t.Fatal("accepted out-of-scope finding")
		}
	}
	if err := b.apply([]byte(raw)); err != nil || len(got) != 1 || got[0].Artifact != "first" || got[0].Target != "second" {
		t.Fatal(err, got)
	}
}

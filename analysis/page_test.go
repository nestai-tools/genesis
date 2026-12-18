package analysis

import (
	"testing"

	"github.com/nestai-tools/genesis/internal/workspace"
)

func TestVisualLayoutValidation(t *testing.T) {
	src := &source{fragments: []workspace.SourceFragment{{Text: "Head"}, {Text: "Row"}}, blocks: []block{{ID: 1, Fragment: 1, End: 4}, {ID: 2, Fragment: 2, End: 3}}}
	heading := layoutItem{Block: 1, Kind: "heading", Label: "Head"}
	group := layoutItem{Block: 2, Kind: "group", Label: "Row", Depth: 1}
	sec := section{First: 1, Last: 2, Layout: []layoutItem{heading, group}}
	if err := sec.validateLayout(src); err != nil {
		t.Fatal(err)
	}
	for _, items := range [][]layoutItem{
		{group},
		{heading, {Block: 3, Kind: "column", Label: "Row", Depth: 1}},
		{heading, {Block: 2, Kind: "column", Label: "Head", Depth: 1}},
		{heading, {Block: 2, Kind: "column", Label: "Row", Depth: 2}},
		{heading, group, heading},
	} {
		sec.Layout = items
		if err := sec.validateLayout(src); err == nil {
			t.Fatal("invalid layout", items)
		}
	}
	var st structure
	first := []byte(`{"document_type":"form","sections":[{"first":1,"last":1,"kind":"table","title":"Header","summary":"Fields","topics":["Data"],"continues":false,"layout":[{"block":1,"kind":"heading","label":"Head","depth":0}]}]}`)
	next := []byte(`{"document_type":"form","sections":[{"first":2,"last":2,"kind":"table","title":"Full table","summary":"Fields","topics":["Data"],"continues":true,"layout":[{"block":2,"kind":"group","label":"Row","depth":0}]}]}`)
	if err := st.extend(first, src.blocks[:1], true); err != nil {
		t.Fatal(err)
	}
	if err := st.extend(next, src.blocks[1:], true); err != nil {
		t.Fatal(err)
	}
	if len(st.Sections) != 1 || len(st.Sections[0].Layout) != 2 || st.Sections[0].Layout[0] != heading || st.Sections[0].validateLayout(src) != nil {
		t.Fatal(st.Sections)
	}
}

package analysis

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/internal/workspace"
)

func groupingSample(texts []string) *session {
	src := &source{}
	st := &structure{}
	for i, text := range texts {
		src.fragments = append(src.fragments, workspace.SourceFragment{Text: text})
		src.blocks = append(src.blocks, block{i + 1, i + 1, 0, len(text)})
		st.Sections = append(st.Sections, section{First: i + 1, Last: i + 1, Topics: []string{"test"}})
	}
	return &session{source: src, structure: st}
}

func TestSmartGrouping(t *testing.T) {
	opts := ProcessOptions{SmartGrouping: true, BatchSections: 16, BatchBytes: 16000}
	texts := strings.Fields("a b c d e f g h i j k l m n o p")
	want := func(s *session, opt ProcessOptions, expected ...span) {
		t.Helper()
		if got := s.ranges(0, opt); !slices.Equal(got, expected) {
			t.Fatalf("got %v, want %v", got, expected)
		}
	}
	t.Run("short sections and fallback", func(t *testing.T) {
		s := groupingSample(texts)
		want(s, opts, span{0, 16})
		want(s, ProcessOptions{BatchSections: 4, BatchBytes: 16000}, span{0, 4}, span{4, 8}, span{8, 12}, span{12, 16})
	})
	t.Run("topic and exception", func(t *testing.T) {
		s := groupingSample(texts)
		for i := 4; i < 16; i++ {
			s.structure.Sections[i].Topics = []string{"drugi"}
		}
		want(s, opts, span{0, 4}, span{4, 16})
		x := slices.Clone(texts)
		x[4] = "Wyjątek od ogólnej zasady."
		s = groupingSample(x)
		s.structure.Sections[4].Topics = []string{"inny"}
		want(s, opts, span{0, 5}, span{5, 16})
	})
	t.Run("table alone", func(t *testing.T) {
		s := groupingSample(texts)
		s.structure.Sections[6].Layout = []layoutItem{{Kind: "table", Block: 7}}
		want(s, opts, span{0, 6}, span{6, 7}, span{7, 16})
	})
	t.Run("many values", func(t *testing.T) {
		x := slices.Clone(texts)
		for i := range x {
			x[i] = fmt.Sprintf("Limit %d%% do 400 PLN.", i+1)
		}
		s := groupingSample(x)
		want(s, opts, span{0, 8}, span{8, 16})
	})
	t.Run("hard limits and resume through split sections", func(t *testing.T) {
		s := groupingSample(texts)
		s.structure.Sections = []section{{First: 1, Last: 8}, {First: 9, Last: 12}, {First: 13, Last: 16}}
		opt := opts
		opt.BatchBytes = 3
		want(s, opt, span{0, 3}, span{3, 6}, span{6, 8}, span{8, 11}, span{11, 12}, span{12, 15}, span{15, 16})
		if !slices.Equal(s.ranges(6, opt), s.ranges(0, opt)[2:]) {
			t.Fatal("resume changed spans")
		}
		opt = opts
		opt.BatchSections = 1
		want(s, opt, span{0, 8}, span{8, 12}, span{12, 16})
	})
}

func TestCitationScope(t *testing.T) {
	for _, test := range []struct {
		a, b  string
		valid bool
	}{
		{"Fundacja Tryton", "Fundacji Tryton", true},
		{"portal Fala", "portalu Fala", true},
		{"raport końcowego", "raportu końcowego", true},
		{"55% kosztów", "45% kosztów", false},
		{"Próg 2027", "Próg 2028", false},
		{"Fundacja Tryton", "Fundacji Fala", false},
	} {
		p := citationProblem{key: "name", previous: test.a, source: "Test – " + test.b + "."}
		if p.allowed(test.b, false) != test.valid {
			t.Fatal(test)
		}
		p.source += " " + test.b
		if p.allowed(test.b, true) {
			t.Fatal("ambiguous mention", test)
		}
	}
}

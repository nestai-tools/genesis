package analysis

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestBudgetMatchesProviderPayload(t *testing.T) {
	var controls strings.Builder
	for i := 0; i <= 127; i++ {
		controls.WriteByte(byte(i))
	}
	text := controls.String() + "Zażółć <tekst> & \"ć\" 😃 \u2028\u2029\ufffd \xff\xfa"
	for _, input := range []interface{ promptRunes() int }{
		passage{}, passage{Workspace: "Księga", WorkspaceID: "w012", Number: 17, Document: "SRC", Section: "I", Block: 128, Text: text, Draft: true, Facts: []string{"", text, "ok"}},
		inferenceHint{}, inferenceHint{Sources: []int{}}, inferenceHint{Kind: "temporal", ID: "evt", Statement: text, Sources: []int{1, 2, 1145}},
	} {
		body, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		if n, want := input.promptRunes(), utf8.RuneCount(body); n != want {
			t.Fatalf("%T size %d, want %d in %s", input, n, want, body)
		}
	}
}

func BenchmarkPassageBudget(b *testing.B) {
	p := passage{Document: "SRC", Number: 100, Block: 123, Section: "Art. 2", Text: strings.Repeat("Wynik oraz dokument. Oświadczenie <A> \n", 20), Draft: true}
	b.Run("encode", func(b *testing.B) {
		for b.Loop() {
			data, _ := json.Marshal(p)
			_ = utf8.RuneCount(data)
		}
	})
	b.Run("count", func(b *testing.B) {
		for b.Loop() {
			_ = p.promptRunes()
		}
	})
}

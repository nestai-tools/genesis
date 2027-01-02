package analysis

import (
	"strings"
	"unicode"

	"github.com/nestai-tools/genesis/internal/wire"
)

// Only recover whitespace lost in transport (e.g. NBSP or a wrapped line).
// Preserve every other byte, reject ambiguity, and store the exact source span.
func exactSpacing(source, quote string) string {
	if quote == "" || len(quote) > 4096 || strings.Contains(source, quote) {
		return ""
	}
	needle := strings.Join(strings.Fields(quote), " ")
	if needle == "" {
		return ""
	}
	var normalized strings.Builder
	offsets := make([]int, 0, len(source)+1)
	space := false
	for i, r := range source {
		if unicode.IsSpace(r) {
			if space {
				continue
			}
			r = ' '
			space = true
		} else {
			space = false
		}
		n, _ := normalized.WriteRune(r)
		for range n {
			offsets = append(offsets, i)
		}
	}
	offsets = append(offsets, len(source))
	text := normalized.String()
	i := strings.Index(text, needle)
	if i < 0 || i != strings.LastIndex(text, needle) {
		return ""
	}
	return source[offsets[i]:offsets[i+len(needle)]]
}

// Called only for a fresh, schema-checked response. The caller runs the full
// validator again, including literal uniqueness within the assigned block.
func repairSchemaSpacing(frame []byte, blocks []InputBlock) ([]byte, int) {
	var data map[string][]map[string]any
	if wire.Decode(frame, &data) != nil {
		return nil, 0
	}
	count := 0
	for _, p := range data["proposals"] {
		id, ok := literalIndex(p["block"])
		if !ok {
			continue
		}
		quote, _ := p["quote"].(string)
		for _, b := range blocks {
			if b.ID != id {
				continue
			}
			if exact := exactSpacing(b.Text, quote); exact != "" {
				p["quote"] = exact
				count++
			}
			break
		}
	}
	if count == 0 {
		return nil, 0
	}
	out, err := wire.Marshal(data)
	if err != nil {
		return nil, 0
	}
	return out, count
}

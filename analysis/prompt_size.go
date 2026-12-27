package analysis

import (
	"strconv"
	"unicode/utf8"
)

// Measure the exact text sent to a provider without encoding and allocating
// every candidate (including those that won't fit). Count Unicode characters
// after the provider's JSON escaping. Surrounding quotes count as two.
func quotedRunes(s string) int {
	n := 2
	for i := 0; i < len(s); {
		switch c := s[i]; c {
		case '"', '\\', '\b', '\f', '\n', '\r', '\t':
			n += 2
		case '<', '>', '&':
			n += 6
		default:
			if c < 0x20 {
				n += 6
			} else if c >= utf8.RuneSelf {
				r, width := utf8.DecodeRuneInString(s[i:])
				if r == '\u2028' || r == '\u2029' || (r == utf8.RuneError && width == 1) {
					n += 6
				} else {
					n++
				}
				i += width
				continue
			} else {
				n++
			}
		}
		i++
	}
	return n
}

func intRunes(n int) int {
	var buf [20]byte
	return len(strconv.AppendInt(buf[:0], int64(n), 10))
}

func (p passage) promptRunes() int {
	n := len(`{"number":,"document_id":,"section":,"block":,"text":}`) +
		intRunes(p.Number) + quotedRunes(p.Document) + quotedRunes(p.Section) +
		intRunes(p.Block) + quotedRunes(p.Text)
	if p.Workspace != "" {
		n += len(`,"workspace":`) + quotedRunes(p.Workspace)
	}
	if p.WorkspaceID != "" {
		n += len(`,"workspace_id":`) + quotedRunes(p.WorkspaceID)
	}
	if p.Draft {
		n += len(`,"draft":true`)
	}
	if len(p.Facts) > 0 {
		n += len(`,"facts":[]`) + len(p.Facts) - 1
		for _, f := range p.Facts {
			n += quotedRunes(f)
		}
	}
	return n
}

func (h inferenceHint) promptRunes() int {
	n := len(`{"kind":,"id":,"statement":,"sources":}`) + quotedRunes(h.Kind) + quotedRunes(h.ID) + quotedRunes(h.Statement)
	if h.Sources == nil {
		return n + len("null")
	}
	n += 2 + max(0, len(h.Sources)-1)
	for _, s := range h.Sources {
		n += intRunes(s)
	}
	return n
}

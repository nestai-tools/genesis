package analysis

import (
	"sort"
	"strings"
)

// Locate labels in reading order. Both directions must select the same
// occurrences, even when two groups use the same label in one block.
func layoutOffsets(text string, items []layoutItem) []int {
	offsets := make([]int, len(items))
	start := 0
	for i, item := range items {
		at := strings.Index(text[start:], item.Label)
		if at < 0 {
			return nil
		}
		offsets[i] = start + at
		start = offsets[i] + len(item.Label)
	}
	end := len(text)
	for i := len(items) - 1; i >= 0; i-- {
		end = strings.LastIndex(text[:end], items[i].Label)
		if end != offsets[i] {
			return nil
		}
	}
	return offsets
}

// Bind each quotation to the validated source layout. A label shared by
// several fields is not a reliable way to recover the parent of a field.
func (s *source) identityContext(st structure, e evidence) (string, string) {
	i := sort.Search(len(st.Blocks), func(i int) bool {
		b := st.Blocks[i]
		return b.Fragment > e.Fragment || b.Fragment == e.Fragment && b.End > e.Start
	})
	if i == len(st.Blocks) {
		return "", ""
	}
	b := st.Blocks[i]
	if b.Fragment != e.Fragment || e.Start < b.Start || e.End > b.End {
		return "", ""
	}
	j := sort.Search(len(st.Sections), func(j int) bool { return st.Sections[j].Last >= b.ID })
	if j == len(st.Sections) {
		return "", ""
	}
	sec := st.Sections[j]
	first := sort.Search(len(sec.Layout), func(i int) bool { return sec.Layout[i].Block >= b.ID })
	end := sort.Search(len(sec.Layout), func(i int) bool { return sec.Layout[i].Block > b.ID })
	offsets := layoutOffsets(s.text(b), sec.Layout[first:end])
	if offsets == nil {
		return sec.Title, ""
	}
	var parents []layoutItem
	for k, item := range sec.Layout[:end] {
		parent := false
		switch item.Kind {
		case "group", "repeating_group", "table", "heading":
			parent = true
		}
		if item.Block == b.ID {
			at := b.Start + offsets[k-first]
			if at > e.Start {
				// A quote spanning two groups has no single parent.
				if at < e.End && (parent || len(parents) > 0 && item.Depth <= parents[len(parents)-1].Depth) {
					return sec.Title, ""
				}
				continue
			}
		}
		for len(parents) > 0 && parents[len(parents)-1].Depth >= item.Depth {
			parents = parents[:len(parents)-1]
		}
		if parent {
			parents = append(parents, item)
		}
	}
	var path []string
	for _, p := range parents {
		if p.Label != sec.Title {
			path = append(path, p.Label)
		}
	}
	return sec.Title, strings.Join(path, " › ")
}

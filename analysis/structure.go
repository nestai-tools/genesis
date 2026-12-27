package analysis

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

// Blocks are addresses only. The model decides which belong together.
func blocksFor(fragments []workspace.SourceFragment) []block {
	return splitBlocks(fragments, true)
}

func splitBlocks(fragments []workspace.SourceFragment, preformatted bool) []block {
	var blocks []block
	for i, f := range fragments {
		// Keep TeX paragraphs and their equations together when they fit
		// in a single analysis batch.
		if (f.Source == "source.tex" || f.Source == "original.tex") && len(f.Text) > 0 && len(f.Text) <= 16000 {
			blocks = append(blocks, block{len(blocks) + 1, i + 1, 0, len(f.Text)})
			continue
		}
		for start := 0; start < len(f.Text); {
			rest := f.Text[start:]
			n := min(len(rest), 1800)
			// Indented Markdown from <pre> keeps four spaces on blank
			// lines. Treat a run as one paragraph boundary, keeping bytes intact.
			p := strings.Index(rest[:n], "\n\n")
			const gap = "\n    \n"
			if q := strings.Index(rest[:n], gap); preformatted && q >= 0 && (p < 0 || q < p) {
				end := q + len(gap)
				for strings.HasPrefix(rest[end:n], "    \n") {
					end += 5
				}
				n = end
			} else if p >= 0 {
				n = p + 2
			} else if n < len(rest) {
				if p := strings.LastIndexAny(rest[:n], " \n\t"); p > n/2 {
					n = p + 1
				}
				for !utf8.RuneStart(rest[n]) {
					n--
				}
			}
			blocks = append(blocks, block{len(blocks) + 1, i + 1, start, start + n})
			start += n
		}
	}
	return blocks
}

func (s *source) text(b block) string {
	return s.fragments[b.Fragment-1].Text[b.Start:b.End]
}

// Blocks are ordered by fragment and byte range. Resolve the address in
// logarithmic time, then require an exact quote inside that single block.
// Zero is never a valid block ID.
func (s *source) evidenceBlock(e evidence) int {
	i := sort.Search(len(s.blocks), func(i int) bool {
		b := s.blocks[i]
		return b.Fragment > e.Fragment || b.Fragment == e.Fragment && b.End > e.Start
	})
	if i >= len(s.blocks) {
		return 0
	}
	b := s.blocks[i]
	if e.Fragment != b.Fragment || e.Start < b.Start || e.End > b.End || e.Start >= e.End ||
		s.text(b)[e.Start-b.Start:e.End-b.Start] != e.Quote {
		return 0
	}
	return b.ID
}

func (s *source) readStructure() (structure, *Validation, error) {
	var st structure
	data, err := wire.Read(s.dir, s.base+"/structure.gfb")
	if err != nil {
		return st, nil, fmt.Errorf("run structure analysis for %s r%d first: %w", s.id, s.rev.Number, err)
	}
	if err := validate("structure", data, &st); err != nil {
		return st, nil, err
	}
	report, err := s.checkStructure(st, digest(data))
	return st, report, err
}

func (s *source) checkStructure(st structure, sha string) (*Validation, error) {
	r := st.Run
	if r.Stage != "structure" || r.DocumentID != s.id || r.Revision != s.rev.Number || r.SourceSHA != s.rev.SHA256 || r.ExtractionSHA != s.extractionSHA || !slices.Equal(st.Blocks, s.blocks) {
		return nil, fmt.Errorf("structure does not match the current source")
	}
	prev := 0
	for _, scan := range st.Scans {
		if r.DomainSHA == "" || scan.First <= prev || scan.Last < scan.First || scan.Last > len(s.blocks) {
			return nil, fmt.Errorf("invalid schema scan range")
		}
		if err := validateCandidates(s.inputBlocks(s.blocks[scan.First-1:scan.Last]), scan.Candidates); err != nil {
			return nil, err
		}
		for _, occurrence := range scan.Occurrences {
			for _, id := range occurrence.Blocks {
				if id < scan.First || id > scan.Last {
					return nil, fmt.Errorf("schema occurrence outside scan at block %d", id)
				}
			}
		}
		prev = scan.Last
	}
	report := &Validation{StructureSHA: sha, Fragments: len(s.fragments), Blocks: len(s.blocks), Sections: len(st.Sections)}
	for _, f := range s.fragments {
		report.SourceBytes += len(f.Text)
	}
	first := 1
	for i, sec := range st.Sections {
		if sec.First != first || sec.Last < first || sec.Last > len(s.blocks) {
			return nil, fmt.Errorf("section %d: expected block %d, got range %d–%d", i+1, first, sec.First, sec.Last)
		}
		if err := sec.validateLayout(s); err != nil {
			return nil, err
		}
		for _, b := range s.blocks[sec.First-1 : sec.Last] {
			report.CoveredBytes += b.End - b.Start
		}
		first = sec.Last + 1
	}
	if first != len(s.blocks)+1 || report.CoveredBytes != report.SourceBytes {
		return nil, fmt.Errorf("incomplete structure: covered %d of %d blocks and %d of %d bytes", first-1, report.Blocks, report.CoveredBytes, report.SourceBytes)
	}
	return report, nil
}

func (st *structure) extend(data []byte, batch []block, requireSameType bool) error {
	var reply struct {
		DocumentType string `json:"document_type"`
		Sections     []struct {
			section
			Continues bool `json:"continues"`
		} `json:"sections"`
	}
	if err := wire.Decode(data, &reply); err != nil {
		return err
	}
	if strings.TrimSpace(reply.DocumentType) == "" {
		return validationIssue("document_type is empty")
	}
	if st.DocumentType == "" {
		st.DocumentType = reply.DocumentType
	} else if requireSameType && st.DocumentType != reply.DocumentType {
		return fmt.Errorf("expected document_type %q, got %q", st.DocumentType, reply.DocumentType)
	}
	first, last := batch[0].ID, batch[len(batch)-1].ID
	for i, next := range reply.Sections {
		if next.First != first || next.Last < first || next.Last > last {
			return validationIssue(fmt.Sprintf("expected a section starting at block %d and ending by %d", first, last))
		}
		if blank(next.Title, next.Kind, next.Summary) || blank(next.Topics...) {
			return validationIssue(fmt.Sprintf("empty section metadata at block %d", first))
		}
		if err := next.section.validateLayout(nil); err != nil {
			return err
		}
		first = next.Last + 1
		if next.Continues {
			if i != 0 || len(st.Sections) == 0 {
				return validationIssue(fmt.Sprintf("invalid continuation at block %d", next.First))
			}
			prev := len(st.Sections) - 1
			next.First = st.Sections[prev].First
			next.Layout = append(slices.Clone(st.Sections[prev].Layout), next.Layout...)
			st.Sections[prev] = next.section
		} else {
			st.Sections = append(st.Sections, next.section)
		}
	}
	if first != last+1 {
		return validationIssue(fmt.Sprintf("missing coverage from block %d to %d", first, last))
	}
	return nil
}

func blank(values ...string) bool {
	for _, v := range values {
		if strings.TrimSpace(v) == "" {
			return true
		}
	}
	return false
}

func strictLayoutSchema(schema json.RawMessage) (json.RawMessage, error) {
	var root map[string]any
	if err := wire.Decode(schema, &root); err != nil {
		return nil, err
	}
	props, _ := root["properties"].(map[string]any)
	if scan, ok := props["schema_scan"].(map[string]any); ok {
		keys, ok := root["required"].([]any)
		if !ok {
			return nil, fmt.Errorf("structure schema missing required keys")
		}
		root["required"] = append(keys, "schema_scan")
		scan["required"] = []string{"complete", "candidates", "occurrences"}
	}
	items := root
	for _, key := range []string{"properties", "sections", "items"} {
		var ok bool
		items, ok = items[key].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("structure schema missing %s", key)
		}
	}
	required, ok := items["required"].([]any)
	if !ok {
		return nil, fmt.Errorf("structure schema missing required section keys")
	}
	items["required"] = append(required, "layout")
	return json.Marshal(root)
}

func (sec section) validateLayout(s *source) error {
	if len(sec.Layout) > 256 {
		return validationIssue(fmt.Sprintf("too many layout entries in section at block %d", sec.First))
	}
	depth, block := -1, sec.First
	for _, item := range sec.Layout {
		switch {
		case item.Block < block || item.Block > sec.Last:
			return validationIssue(fmt.Sprintf("layout block %d must be in %d..%d in source order", item.Block, block, sec.Last))
		case item.Depth < 0 || item.Depth > min(8, depth+1):
			return validationIssue(fmt.Sprintf("layout depth %d at block %d must be in 0..%d", item.Depth, item.Block, min(8, depth+1)))
		case blank(item.Label) || len(item.Label) > 500:
			return validationIssue(fmt.Sprintf("layout label at block %d must be nonempty and at most 500 bytes", item.Block))
		}
		if s != nil && !strings.Contains(s.text(s.blocks[item.Block-1]), item.Label) {
			return validationIssue(fmt.Sprintf("layout label must occur literally in block %d", item.Block))
		}
		depth, block = item.Depth, item.Block
	}
	return nil
}

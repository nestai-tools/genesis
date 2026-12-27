package analysis

import (
	"cmp"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
)

// Only link to a current section when it still contains the cited edition.
type sourceLinks struct {
	sha      string
	revision int
	sections map[int][]blockLink
}
type blockLink struct {
	block
	section int
}

func linksFor(root, id string) sourceLinks {
	s, err := openSource(root, id)
	if err != nil {
		return sourceLinks{}
	}
	defer s.dir.Close()
	st, _, err := s.readStructure()
	if err != nil {
		return sourceLinks{}
	}
	links := sourceLinks{s.rev.SHA256, s.rev.Number, map[int][]blockLink{}}
	for i, sec := range st.Sections {
		for _, b := range s.blocks[sec.First-1 : sec.Last] {
			links.sections[b.Fragment] = append(links.sections[b.Fragment], blockLink{b, i + 1})
		}
	}
	return links
}

func (l sourceLinks) cite(prefix string, e evidence) string {
	ref := fmt.Sprintf("%s · r%d · fragment %d · bajty %d–%d", plain(e.DocumentID), e.Revision, e.Fragment, e.Start, e.End)
	if e.SourceSHA == l.sha && e.Revision == l.revision {
		for _, b := range l.sections[e.Fragment] {
			if b.Start <= e.Start && e.End <= b.End {
				return fmt.Sprintf("[%s · blok %d](%sdocuments/%s/sections/%04d.md)", ref, b.ID, prefix, e.DocumentID, b.section)
			}
		}
	}
	return ref + " · wydanie archiwalne"
}

func cardHeader(a artifact, title string) string {
	return fmt.Sprintf("# %s\n\n[Indeks](../index.md) · %s · %s\n\n`%s`\n\n", plain(a.Label), title, plain(a.Type), a.ID)
}

func renderKnowledge(dir *os.Root, files map[string][]byte, g delta, review Review) error {
	preview := review.Status == "proposed"
	base := path.Dir(review.Index)
	title := "Baza wiedzy"
	if preview {
		title = "Propozycja wiedzy do przeglądu"
	}
	var index strings.Builder
	c := g.counts()
	fmt.Fprintf(&index, "# %s\n\nArtefakty %d · Wzmianki %d · Twierdzenia %d · Relacje %d · Dowody %d\n\n", title, c.Artifacts, c.Mentions, c.Assertions, c.Relations, c.Evidence)
	if preview {
		fmt.Fprintf(&index, "[Propozycja FlatBuffers](../../changes/%s.gfb) · [%s r%d](../../../documents/%s/index.md)\n\n", review.Change, plain(g.Run.DocumentID), g.Run.Revision, g.Run.DocumentID)
	}
	items := slices.Clone(g.Artifacts)
	slices.SortFunc(items, func(a, b artifact) int {
		return cmp.Or(cmp.Compare(a.Type, b.Type), cmp.Compare(a.Label, b.Label), cmp.Compare(a.ID, b.ID))
	})
	labels := map[string]string{}
	for _, a := range items {
		labels[a.ID] = plain(a.Label)
	}
	link := func(id string) string { return fmt.Sprintf("[%s](%s.md)", labels[id], id) }
	if preview && len(review.Matches) > 0 {
		index.WriteString("## Nazwy wymagające decyzji\n\n")
		for _, m := range review.Matches {
			fmt.Fprintf(&index, "- %s · [%s](artifacts/%s.md) i [%s](artifacts/%s.md)\n", plain(m.Name), labels[m.Incoming], m.Incoming, labels[m.Candidate], m.Candidate)
		}
		index.WriteString("\n")
	}
	docs := map[string]sourceLinks{}
	quotes := map[string]string{}
	prefix := strings.Repeat("../", strings.Count(base, "/")+2)
	for _, e := range g.Evidence {
		if _, ok := docs[e.DocumentID]; !ok {
			docs[e.DocumentID] = linksFor(dir.Name(), e.DocumentID)
		}
		quotes[e.ID] = fmt.Sprintf("%s\n\n  > %s", docs[e.DocumentID].cite(prefix, e), plain(e.Quote))
	}
	type details struct{ assertions, relations, mentions []string }
	cards := map[string]*details{}
	for _, a := range items {
		cards[a.ID] = &details{}
	}
	for _, m := range g.Mentions {
		card := cards[m.Artifact]
		card.mentions = append(card.mentions, fmt.Sprintf("**%s** · %s", plain(m.Name), quotes[m.Evidence]))
	}
	for _, a := range g.Assertions {
		card := cards[a.Subject]
		card.assertions = append(card.assertions, fmt.Sprintf("**%s** · %s · %s", plain(a.Predicate), plain(a.Value), quotes[a.Evidence]))
	}
	for _, r := range g.Relations {
		line := fmt.Sprintf("%s → **%s** → %s · %s", link(r.Subject), plain(r.Predicate), link(r.Target), quotes[r.Evidence])
		cards[r.Subject].relations = append(cards[r.Subject].relations, line)
		if r.Subject != r.Target {
			cards[r.Target].relations = append(cards[r.Target].relations, line)
		}
	}
	lastType := ""
	for _, a := range items {
		if a.Type != lastType {
			fmt.Fprintf(&index, "\n## %s\n\n", plain(a.Type))
			lastType = a.Type
		}
		fmt.Fprintf(&index, "- [%s](artifacts/%s.md) · %s\n", plain(a.Label), a.ID, plain(a.Description))
		var body strings.Builder
		body.WriteString(cardHeader(a, title) + plain(a.Description) + "\n\n")
		if len(a.Aliases) > 0 {
			fmt.Fprintf(&body, "**Inne nazwy** · %s\n\n", plain(strings.Join(a.Aliases, ", ")))
		}
		if !preview {
			fmt.Fprintf(&body, "[Artefakt FlatBuffers](%s.gfb)\n\n", a.ID)
		}
		list := func(heading string, lines []string) {
			if len(lines) == 0 {
				return
			}
			slices.Sort(lines)
			fmt.Fprintf(&body, "## %s\n\n", heading)
			for _, l := range lines {
				fmt.Fprintf(&body, "- %s\n\n", l)
			}
		}
		card := cards[a.ID]
		list("Twierdzenia", card.assertions)
		list("Relacje", card.relations)
		list("Wzmianki", card.mentions)
		files[base+"/artifacts/"+a.ID+".md"] = []byte(body.String())
	}
	files[review.Index] = []byte(index.String())
	return nil
}

const inferenceMarker = "\n<!-- genesis:inferred -->\n"

func (v *View) inferenceMarkdown(id string) string {
	if len(v.Inferred[id]) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n## Wnioski · inferred\n\n")
	if slices.ContainsFunc(v.Inferred[id], func(f Fact) bool { return f.StructuralIndex == "" }) {
		fmt.Fprintf(&b, "[Decyzje i uzasadnienia](../../%sindex.md)\n\n", discoveryPath(v.base))
	}
	for _, f := range v.Inferred[id] {
		if f.StructuralIndex != "" {
			fmt.Fprintf(&b, "[Structural Discovery](../../%s)\n\n", f.StructuralIndex)
			break
		}
	}
	for _, f := range v.Inferred[id] {
		fmt.Fprintf(&b, "- **[inferred]** %s → %s → %s · %s · %s\n\n", plain(v.ByID[f.Subject].Label), plain(f.Predicate), plain(v.ByID[f.Target].Label), f.Confidence, plain(f.Reason))
		for _, c := range f.Sources {
			fmt.Fprintf(&b, "  - %s · %s\n", c.address("../../"), plain(c.Quote))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// Change only the generated footer. Revisions remove the footer in the
// same transaction as the old edition's projection links.
func (v *View) inferenceCards(dir *os.Root, files, previous map[string][]byte) error {
	originals := v.Entities
	v = v.withStructure()
	for _, n := range originals {
		old, err := wire.Read(dir, n.Card)
		if err != nil {
			return err
		}
		head, _, has := strings.Cut(string(old), inferenceMarker)
		if !has && len(v.Inferred[n.ID]) == 0 {
			continue
		}
		if !strings.HasPrefix(head, cardHeader(artifact{Label: n.Label, ID: n.ID, Type: n.Type}, "Baza wiedzy")) {
			return fmt.Errorf("unrecognized card %s", n.Card)
		}
		if len(v.Inferred[n.ID]) > 0 {
			head += inferenceMarker + v.inferenceMarkdown(n.ID)
		}
		if head != string(old) {
			previous[n.Card], files[n.Card] = old, []byte(head)
		}
	}
	return nil
}

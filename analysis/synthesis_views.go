package analysis

import (
	"fmt"
	"strings"
	"time"
)

func (v *View) eventText(e Event) string {
	return v.ByID[e.Artifact].Label + " · " + e.String()
}
func (f TemporalFinding) String() string {
	description := f.Label
	if f.Kind == "narrower" {
		description = (EventTime{Label: f.Label, Axis: "constraint", Start: f.Start, End: f.End}).String()
	}
	return f.Kind + " · " + description
}

func (v *View) findingDetails(b *strings.Builder, f TemporalFinding, events map[string]Event, prefix string) {
	fmt.Fprintf(b, "%s · %s\n\n", f.Confidence, plain(f.Reason))
	for _, id := range f.Events {
		e := events[id]
		fmt.Fprintf(b, "- [%s](%sprojections/chronology/%s.md) · %s · `%s`\n\n  > %s\n\n", plain(v.eventText(e)), prefix, e.Artifact, e.Source.address(prefix), id, plain(e.Source.Quote))
	}
}
func (v *View) caseText(c ReconcileCase) string {
	return v.Compared[c.Left].Statement + " ↔ " + v.Compared[c.Right].Statement + " · " + current(c.History).Reason
}

func (v *View) synthesisMarkdown(stage string) string {
	var b strings.Builder
	history := func(id string, items []Judgment) {
		fmt.Fprintf(&b, "\n`%s`\n\n", id)
		for _, j := range items {
			fmt.Fprintf(&b, "- **%s · %s** · %s · %s\n", j.Actor, j.Decision, j.At.Format(time.RFC3339), plain(j.Reason))
		}
	}
	cite := func(c *Citation) { fmt.Fprintf(&b, "\n%s\n\n> %s\n", c.address("../../../"), plain(c.Quote)) }
	if stage == structuralStage {
		v.structuralMarkdown(&b, history, cite)
		return b.String()
	}
	if stage == "temporal-discovery" {
		r := v.TemporalDiscovery
		fmt.Fprintf(&b, "# Temporal Discovery · %d propozycji\n\n[Indeks wiedzy](../../index.md) · [Raport](report.json)\n\nProfile · %s\n", len(r.Findings), plain(strings.Join(r.Profiles, ", ")))
		events := v.eventMap()
		for _, f := range r.Findings {
			fmt.Fprintf(&b, "\n## %s · %s\n\n", current(f.History).Decision, plain(f.String()))
			v.findingDetails(&b, f, events, "../../../")
			history(f.ID, f.History)
		}
	} else if stage == "temporal" {
		fmt.Fprintf(&b, "# Temporal · %d zdarzeń · %d powiązań\n\n[Indeks wiedzy](../../index.md) · [Raport](report.json)\n", len(v.Temporal.Events), len(v.Temporal.Links))
		names := map[string]string{}
		for _, e := range v.Temporal.Events {
			names[e.ID] = plain(v.eventText(e))
			fmt.Fprintf(&b, "\n## %s · %s\n\n%s · %s\n", current(e.History).Decision, names[e.ID], e.Confidence, plain(e.Reason))
			cite(e.Source)
			history(e.ID, e.History)
		}
		for _, l := range v.Temporal.Links {
			fmt.Fprintf(&b, "\n## %s · %s → %s → %s\n\n%s\n", current(l.History).Decision, names[l.From], l.Kind, names[l.To], plain(l.Reason))
			cite(l.Source)
			history(l.ID, l.History)
		}
	} else {
		fmt.Fprintf(&b, "# Reconcile · %d porównań\n\n[Indeks wiedzy](../../index.md) · [Raport](report.json)\n", len(v.Reconcile.Cases))
		if v.Temporal != nil {
			fmt.Fprintf(&b, "\n[Źródło dat](../../../%sindex.md)\n", v.reportPath("temporal"))
		}
		for _, c := range v.Reconcile.Cases {
			fmt.Fprintf(&b, "\n## %s · %s · %s\n", current(c.History).Decision, plain(v.ByID[c.Subject].Label), c.Confidence)
			for _, id := range []string{c.Left, c.Right} {
				f := v.Compared[id]
				fmt.Fprintf(&b, "\n**%s** · `%s`\n", plain(f.Statement), f.ID)
				cite(f.Source)
			}
			history(c.ID, c.History)
		}
	}
	return b.String()
}

type synthesisPage struct{ path, title, body string }

func (v *View) synthesisPages() []synthesisPage {
	var pages []synthesisPage
	if v.Temporal != nil {
		var index strings.Builder
		index.WriteString(heading("Chronologia zdarzeń"))
		fmt.Fprintf(&index, "[Wszystkie decyzje](../../%sindex.md)\n\nOtwarte granice i znak ≈ oznaczają niepełną lub przybliżoną datę. Kolejność wpisów o nakładających się lub nieznanych datach może być nieustalona.\n\n", v.reportPath("temporal"))
		byArtifact := map[string]*strings.Builder{}
		events := map[string]Event{}
		for _, e := range v.Events {
			events[e.ID] = e
			n := v.ByID[e.Artifact]
			if byArtifact[e.Artifact] == nil {
				b := &strings.Builder{}
				b.WriteString(heading("Chronologia · " + n.Label))
				fmt.Fprintf(b, "[Chronologia workspace](index.md) · %s\n\n", entryLink(n, "context"))
				byArtifact[e.Artifact] = b
			}
			row := fmt.Sprintf("%s · %s · %s\n", plain(e.String()), e.Confidence, e.Source.address("../../"))
			fmt.Fprintf(&index, "- [%s](%s.md) · %s", plain(n.Label), n.ID, row)
			fmt.Fprintf(byArtifact[n.ID], "- %s\n  > %s\n\n", row, plain(e.Source.Quote))
		}
		for _, l := range v.TimeLinks {
			a, b := events[l.From], events[l.To]
			row := fmt.Sprintf("\n- %s → **%s** → %s · %s\n", plain(v.eventText(a)), l.Kind, plain(v.eventText(b)), l.Source.address("../../"))
			index.WriteString(row)
			byArtifact[a.Artifact].WriteString(row)
			if a.Artifact != b.Artifact {
				byArtifact[b.Artifact].WriteString(row)
			}
		}
		if r := v.TemporalDiscovery; r != nil {
			var b strings.Builder
			b.WriteString(heading("Temporal Discovery"))
			fmt.Fprintf(&b, "[Wszystkie decyzje](../../%sindex.md) · [Chronologia](index.md)\n\nPrzyjęte wnioski. Ograniczenia dat dotyczą pierwszego zdarzenia na liście. Wspólny wątek nie ustala kolejności wydarzeń.\n", v.reportPath("temporal-discovery"))
			index.WriteString("\n[Wnioski i wątki Temporal Discovery](discovery.md)\n")
			for _, f := range r.Findings {
				if !accepted(f.History) {
					continue
				}
				fmt.Fprintf(&b, "\n## %s\n\n`%s`\n\n", plain(f.String()), f.ID)
				v.findingDetails(&b, f, events, "../../")
				for _, id := range f.Artifacts {
					fmt.Fprintf(byArtifact[id], "\n- [Temporal Discovery](discovery.md) · %s · `%s`\n", plain(f.String()), f.ID)
				}
			}
			pages = append(pages, synthesisPage{"chronology/discovery.md", "Wnioski i wątki Temporal Discovery", b.String()})
		}
		pages = append(pages, synthesisPage{"chronology/index.md", "Chronologia zdarzeń", index.String()})
		for _, n := range v.Entities {
			if b := byArtifact[n.ID]; b != nil {
				pages = append(pages, synthesisPage{"chronology/" + n.ID + ".md", "", b.String()})
			}
		}
	}
	if v.Reconcile != nil {
		var b strings.Builder
		b.WriteString(heading("Zgodność i sprzeczności między źródłami"))
		fmt.Fprintf(&b, "[Wszystkie decyzje](../../%sindex.md)\n\n", v.reportPath("reconcile"))
		for _, c := range v.Reconcile.Cases {
			if current(c.History).Decision == "unrelated" {
				continue
			}
			fmt.Fprintf(&b, "- **%s** · %s · %s · %s\n", current(c.History).Decision, plain(v.caseText(c)), v.Compared[c.Left].Source.address("../../"), v.Compared[c.Right].Source.address("../../"))
		}
		pages = append(pages, synthesisPage{"reconcile/index.md", "Porównanie źródeł", b.String()})
	}
	return pages
}

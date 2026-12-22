package watchui

import (
	"fmt"
	"strconv"
	"strings"

	lg "charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/nestai-tools/genesis/analysis"
)

func number(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + " " + s[i:]
	}
	return s
}

// KnowledgeRows is shared by the plain status command and the dashboard.
// Transpose the table on narrow terminals to keep all five measurements.
func KnowledgeRows(s analysis.WorkspaceStatus, width int, styled bool) []string {
	title, label, extracted, approved := blue, muted, bold, mint
	if !styled {
		title, label, extracted, approved = lg.Style{}, lg.Style{}, lg.Style{}, lg.Style{}
	}
	x, a := s.Extracted, s.Counts
	columns := []struct {
		name            string
		draft, accepted int
	}{
		{"Artifacts", x.Artifacts, a.Artifacts},
		{"Mentions", x.Mentions, a.Mentions},
		{"Assertions", x.Assertions, a.Assertions},
		{"Relations", x.Relations, a.Relations},
		{"Evidence", x.Evidence, a.Evidence},
	}
	var rows []string
	if width >= 74 {
		size := min(17, (width-10)/len(columns))
		top, draft, final := "KNOWLEDGE ", "EXTRACTED ", "APPROVED  "
		for _, c := range columns {
			top += fmt.Sprintf("%*s", size, strings.ToUpper(c.name))
			draft += fmt.Sprintf("%*s", size, number(c.draft))
			final += fmt.Sprintf("%*s", size, number(c.accepted))
		}
		rows = append(rows, title.Render(top[:10])+label.Render(top[10:]), extracted.Render(draft), approved.Render(final))
	} else {
		size := min(16, (width-10)/2)
		rows = append(rows, title.Render("KNOWLEDGE ")+label.Render(fmt.Sprintf("%*s", size, "EXTRACTED"))+approved.Render(fmt.Sprintf("%*s", size, "APPROVED")))
		for _, c := range columns {
			rows = append(rows, label.Render(fmt.Sprintf("%-10s", c.name))+extracted.Render(fmt.Sprintf("%*s", size, number(c.draft)))+approved.Render(fmt.Sprintf("%*s", size, number(c.accepted))))
		}
	}
	line := func(name string, values ...string) {
		s := title.Render(name) + "  " + strings.Join(values, " · ")
		rows = append(rows, strings.Split(ansi.Wrap(s, width, ""), "\n")...)
	}
	if a.Evidence != s.ActiveEvidence {
		line("CURRENT", number(s.ActiveEvidence)+" active evidence")
	}
	if p := s.Progress; p != nil && len(p.Tasks) > 0 {
		task := p.Tasks[0]
		switch p.Stage {
		case "knowledge.structural-discovery":
			d := task.Synthesis
			if d.ReusedPaths > 0 {
				line("LOCAL", number(d.ReusedPaths)+" paths reused")
			}
			if d.GlobalItems > 0 {
				line("GLOBAL REVIEW", number(d.GlobalItems)+" items", number(d.GlobalChanges)+" proposed changes", number(d.PageImages)+" page images")
			} else {
				line("STRUCTURAL", number(d.Cases)+" proposed", number(d.Reviewed)+" reviewed", number(d.PageImages)+" page images")
			}
		case "knowledge.temporal-discovery":
			d := task.Synthesis
			line("TIME DISCOVERY", number(d.Cases)+" proposed", number(d.Reviewed)+" reviewed")
		case "knowledge.crosscheck":
			c := task.Check
			if c.Artifacts > 0 {
				line("CROSS-CHECK", number(c.Checked)+"/"+number(c.Artifacts)+" checked", number(c.Findings)+" findings", number(c.NewRelations)+" new relations", number(c.Conflicts)+" conflicts", number(c.Ambiguous)+" ambiguous")
			}
		case "knowledge.temporal":
			d := task.Synthesis
			if d.ReusedWindows > 0 || d.ReusedVerdicts > 0 {
				line("LOCAL", number(d.ReusedWindows)+" windows reused", number(d.ReusedVerdicts)+" verdicts reused")
			}
			line("TEMPORAL", number(d.Events)+" events", number(d.Links)+" links", number(d.Reviewed)+" reviewed", number(d.Ambiguous)+" ambiguous")
		case "knowledge.reconcile":
			d := task.Synthesis
			line("RECONCILE", number(d.Cases)+" comparisons", number(d.Conflicts)+" conflicts", number(d.Ambiguous)+" ambiguous")
		case "knowledge.discover":
			d := task.Discovery
			if d.ReusedComparisons > 0 {
				line("LOCAL", number(d.ReusedComparisons)+" comparisons reused")
			}
			if d.Proposed > 0 {
				line("AUTO REVIEW", number(d.Reviewed)+"/"+number(d.Proposed)+" reviewed", number(d.Accepted)+" accepted", number(d.Rejected)+" rejected", number(d.Ambiguous)+" ambiguous", number(d.Explicit)+" explicit")
			}
		case "knowledge.review":
			r := task.Review
			line("REVIEW", clean(task.ID), number(r.Reviewed)+"/"+number(r.Candidates)+" candidates reviewed", number(r.Merges)+" merges", number(r.Uncertain)+" uncertain")
			if r.Automatic > 0 || r.Reused > 0 {
				line("LOCAL", number(r.Automatic)+" kept by rules", number(r.Reused)+" reused")
			}
			if r.RecheckWorkers > 0 && r.Rechecks > 0 {
				line("MERGE CHECKS", number(r.Resolved)+"/"+number(r.Candidates)+" resolved", number(r.Waiting)+" waiting on dependencies")
				line("DECISIONS", number(r.Confirmed)+" confirmed", number(r.Separate)+" kept separate", number(r.Redirected)+" redirected")
			} else if r.Rechecks > 0 {
				info := []string{number(task.Rechecked()) + " rechecked"}
				if r.Resolved > 0 {
					info = append(info, number(r.Resolved)+"/"+number(r.Candidates)+" identities resolved")
				}
				line("MERGE CHECKS", info...)
			}
		}
	}
	if h := s.Hierarchy; h != nil {
		line("HIERARCHY", number(h.Direct+h.Inferred)+"/"+number(h.Checked)+" linked", number(h.Missing)+" missing", number(h.Groups)+" pending groups")
	}
	if s.DiscoveryGroups > 0 && s.Discovery == "" {
		line("DISCOVERY", number(s.DiscoveryComparisons)+" comparisons", number(s.DiscoveryGroups)+" candidate groups")
	}
	if s.Discovery != "" {
		line("DISCOVERY", number(s.Inferred)+" inferred", number(s.AmbiguousRelations)+" ambiguous")
	}
	if s.Temporal != "" && (!s.Progress.Active() || s.Progress.Stage != "knowledge.temporal") {
		line("CHRONOLOGY", number(s.Events)+" events", number(s.TimeLinks)+" links", number(s.TemporalAmbiguous)+" ambiguous")
	}
	if s.StructuralDiscovery != "" && (!s.Progress.Active() || s.Progress.Stage != "knowledge.structural-discovery") {
		f := s.StructuralFindings
		if f["global_pending"] > 0 {
			line("GLOBAL REVIEW", "pending")
		} else if f["global_reviewed"] > 0 {
			line("GLOBAL REVIEW", number(f["global_accept"])+" changes accepted", number(f["global_ambiguous"])+" ambiguous")
		}
		line("STRUCTURAL", number(f["accept"])+" accepted", number(f["containers"])+" containers", number(f["links"])+" links", number(f["ambiguous"])+" ambiguous")
	}
	if s.TemporalDiscovery != "" && (!s.Progress.Active() || s.Progress.Stage != "knowledge.temporal-discovery") {
		f := s.TemporalFindings
		line("TIME DISCOVERY", number(f["accept"])+" accepted", number(f["thread"])+" threads", number(f["conflict"])+" conflicts", number(f["ambiguous"])+" ambiguous")
	}
	if s.Reconcile != "" && (!s.Progress.Active() || s.Progress.Stage != "knowledge.reconcile") {
		line("SOURCES", number(s.Comparisons)+" comparisons", number(s.Conflicts)+" conflicts", number(s.Unresolved)+" ambiguous")
	}
	if s.Status == "ready" && a.Artifacts > 0 {
		line("PUBLISHED", number(a.Artifacts)+" unique artifacts")
	}
	return rows
}

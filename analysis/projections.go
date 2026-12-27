package analysis

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/projection"
)

func (v *View) summary(n Entity, prefix string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**[%s](%s%s)** · %s · `%s`\n\n%s\n\n", plain(n.Label), prefix, n.Card, plain(n.Type), n.ID, plain(n.Description))
	if len(n.Aliases) > 0 {
		fmt.Fprintf(&b, "Inne nazwy · %s\n\n", plain(strings.Join(n.Aliases, ", ")))
	}
	for _, r := range n.Reviews {
		verdict := "oddzielne obiekty"
		if r.Target != r.Incoming {
			verdict = "scalenie z " + r.Target
		}
		fmt.Fprintf(&b, "[Decyzja dla „%s”](%s%s) · %s · %s\n\n", plain(r.Name), prefix, r.Audit, verdict, plain(r.Reason))
	}
	return b.String()
}

func heading(title string) string {
	return "# " + plain(title) + "\n\n[Wszystkie projekcje](../index.md)\n\n"
}
func entryLink(n Entity, folder string) string {
	return fmt.Sprintf("[%s](../%s/%s.md)", plain(n.Label), folder, n.ID)
}
func estimated(r projection.Resource) string { return fmt.Sprintf("~%d tok.", r.Tokens) }

func groupPaths(folder string, keys []string) map[string]string {
	count := map[string]int{}
	for _, key := range keys {
		count[strings.ToLower(key)]++
	}
	names := map[string]string{}
	for _, key := range keys {
		slug := strings.ToLower(key)
		if count[slug] > 1 || len(slug) > 128 || slug == "index" || strings.HasPrefix(slug, "group-") || strings.Contains(slug, "/") || !projection.ValidPath(slug+".md") {
			slug = "group-" + digest([]byte(key))[:16]
		}
		names[key] = folder + "/" + slug + ".md"
	}
	return names
}

// Pages exposes the built-in definitions so hosts can compose additional
// projections with them before calling projection.Build.
func (v *View) Pages() []projection.Page { return v.pages(nativeViews) }
func (v *View) pages(format viewFormat) []projection.Page {
	v = v.refined()
	var pages []projection.Page
	page := func(name string, input any, needs []string, render func(map[string]projection.Output) string) {
		pages = append(pages, projection.Page{Path: name, Version: "1.1", Input: input, Depends: needs, Render: func(deps map[string]projection.Output) (string, error) { return render(deps), nil }})
	}
	dated := map[string]bool{}
	for _, e := range v.Events {
		dated[e.Artifact] = true
	}
	types := map[string][]Entity{}
	for _, n := range v.Entities {
		types[n.Type] = append(types[n.Type], n)
		id := n.ID
		rows := v.Rows[id]
		var edges []Fact
		labels := map[string]string{}
		for _, f := range rows {
			labels[f.Subject] = v.ByID[f.Subject].Label
			if f.Kind == "relation" {
				edges = append(edges, f)
				labels[f.Target] = v.ByID[f.Target].Label
			}
		}
		inferred := v.Inferred[id]
		for _, f := range inferred {
			labels[f.Subject] = v.ByID[f.Subject].Label
			labels[f.Target] = v.ByID[f.Target].Label
		}
		relations, timeline := "relationships/"+id+".md", "timeline/"+id+".md"
		relationInput := []any{n.Label, edges, labels}
		timelineInput := []any{n.Label, rows, labels}
		// A later catalog migration can change link extensions without
		// changing the cited facts. Keep those links in the render input.
		if format == nativeViews {
			var oldLinks []string
			for _, f := range rows {
				if f.Source.archiveFormat == legacyViews {
					oldLinks = append(oldLinks, f.Source.ID)
				}
			}
			for _, f := range inferred {
				for _, c := range f.Sources {
					if c.archiveFormat == legacyViews {
						oldLinks = append(oldLinks, c.ID)
					}
				}
			}
			if len(oldLinks) > 0 {
				timelineInput = append(timelineInput, oldLinks)
				relationInput = append(relationInput, oldLinks)
			}
		}
		if len(inferred) > 0 {
			relationInput = append(relationInput, inferred)
		}
		page(relations, relationInput, nil, func(_ map[string]projection.Output) string {
			var b strings.Builder
			b.WriteString(heading("Relacje · " + n.Label))
			fmt.Fprintf(&b, "%s · Liczba relacji %d\n\n", entryLink(n, "context"), len(edges))
			for _, f := range edges {
				fmt.Fprintf(&b, "- %s → **%s** → %s · %s\n", entryLink(v.ByID[f.Subject], "context"), plain(f.Predicate), entryLink(v.ByID[f.Target], "context"), f.Source.address("../../"))
			}
			b.WriteString(v.inferenceMarkdown(id))
			return b.String()
		})
		page(timeline, timelineInput, nil, func(_ map[string]projection.Output) string {
			var b strings.Builder
			b.WriteString(heading("Kolejność w tekście · " + n.Label))
			fmt.Fprintf(&b, "%s · Kolejność wystąpień w każdym źródle może różnić się od czasu zdarzeń.\n", entryLink(n, "context"))
			last, title := "", ""
			for _, f := range rows {
				c := f.Source
				if last != c.ID {
					next := fmt.Sprintf("%s · r%d · %s", plain(c.DocumentID), c.Revision, plain(c.Section))
					if c.Archived {
						next += "wydanie archiwalne"
					}
					if title != next {
						fmt.Fprintf(&b, "\n## %s\n", next)
						title = next
					}
					fmt.Fprintf(&b, "\n%s\n\n", c.address("../../"))
					last = c.ID
				}
				fmt.Fprintf(&b, "- %s\n", plain(v.statement(f)))
			}
			return b.String()
		})
		contextPages := []string{relations, timeline}
		chronology := "chronology/" + id + ".md"
		if dated[id] {
			contextPages = append(contextPages, chronology)
		}
		page("context/"+id+".md", n, contextPages, func(deps map[string]projection.Output) string {
			var dates string
			if dated[id] {
				dates = fmt.Sprintf("[Chronologia zdarzeń](../%s) · %s\n\n", chronology, estimated(deps[chronology].Resource))
			}
			return heading(n.Label) + v.summary(n, "../../") + dates + fmt.Sprintf("Wzmianki %d · Twierdzenia %d · Relacje %d · Dowody %d\n\n[Relacje](../%s) · %s\n\n[Wystąpienia w tekście](../%s) · %s\n\n`genesis context %s --budget 1200`\n", n.Counts.Mentions, n.Counts.Assertions, n.Counts.Relations, n.Counts.Evidence, relations, estimated(deps[relations].Resource), timeline, estimated(deps[timeline].Resource), id)
		})
	}
	var catalogs []string
	names := slices.Sorted(maps.Keys(types))
	typePaths := groupPaths("entities", names)
	for _, kind := range names {
		group := types[kind]
		name := typePaths[kind]
		catalogs = append(catalogs, name)
		page(name, group, nil, func(_ map[string]projection.Output) string {
			var b strings.Builder
			b.WriteString(heading("Typ · " + kind))
			for _, n := range group {
				fmt.Fprintf(&b, "- %s · %s", entryLink(n, "context"), plain(n.Description))
				if len(n.Aliases) > 0 {
					fmt.Fprintf(&b, " · %s", plain(strings.Join(n.Aliases, ", ")))
				}
				b.WriteString("\n")
			}
			return b.String()
		})
	}
	page("entities/index.md", names, catalogs, func(deps map[string]projection.Output) string {
		var b strings.Builder
		b.WriteString(heading("Artefakty według typu"))
		for i, kind := range names {
			fmt.Fprintf(&b, "- [%s](../%s) · %d · %s\n", plain(kind), catalogs[i], len(types[kind]), estimated(deps[catalogs[i]].Resource))
		}
		return b.String()
	})
	for _, folder := range []string{"context", "relationships", "timeline"} {
		var paths []string
		for _, n := range v.Entities {
			paths = append(paths, folder+"/"+n.ID+".md")
		}
		title := map[string]string{"context": "Skróty i decyzje", "relationships": "Relacje", "timeline": "Wystąpienia w kolejności tekstu"}[folder]
		page(folder+"/index.md", []any{title, v.Entities}, paths, func(deps map[string]projection.Output) string {
			var b strings.Builder
			b.WriteString(heading(title))
			for i, n := range v.Entities {
				fmt.Fprintf(&b, "- %s · %s · %s\n", entryLink(n, folder), plain(n.Type), estimated(deps[paths[i]].Resource))
			}
			return b.String()
		})
	}
	byDoc := map[string][]TopicSection{}
	for _, s := range v.Sections {
		byDoc[s.Document] = append(byDoc[s.Document], s)
	}
	docs := slices.Sorted(maps.Keys(byDoc))
	docPaths := groupPaths("topics", docs)
	var topics []string
	for _, doc := range docs {
		sections := byDoc[doc]
		name := docPaths[doc]
		topics = append(topics, name)
		labels := map[string]string{}
		for _, sec := range sections {
			for _, id := range sec.Entities {
				labels[id] = v.ByID[id].Label
			}
		}
		page(name, []any{sections, labels}, nil, func(_ map[string]projection.Output) string {
			var b strings.Builder
			b.WriteString(heading("Tematy · " + doc))
			index := map[string][]int{}
			for i, sec := range sections {
				for _, term := range sec.Topics {
					index[term] = append(index[term], i)
				}
			}
			for _, term := range slices.Sorted(maps.Keys(index)) {
				fmt.Fprintf(&b, "- **%s**", plain(term))
				for _, i := range slices.Compact(index[term]) {
					fmt.Fprintf(&b, " · [%d](../../%s)", i+1, sections[i].Path)
				}
				b.WriteString("\n")
			}
			for _, sec := range sections {
				fmt.Fprintf(&b, "\n## [%d · %s](../../%s)\n\n%s\n\n", sec.Number, plain(sec.Title), sec.Path, plain(strings.Join(sec.Topics, ", ")))
				var links []string
				for _, id := range sec.Entities {
					links = append(links, entryLink(v.ByID[id], "context"))
				}
				slices.Sort(links)
				b.WriteString(strings.Join(links, " · ") + "\n")
			}
			return b.String()
		})
	}
	page("topics/index.md", docs, topics, func(deps map[string]projection.Output) string {
		var b strings.Builder
		b.WriteString(heading("Tematy w bieżących wydaniach"))
		for i, id := range docs {
			fmt.Fprintf(&b, "- [%s](../%s) · sekcje %d · %s\n", plain(id), topics[i], len(byDoc[id]), estimated(deps[topics[i]].Resource))
		}
		return b.String()
	})
	roots := []string{"entities/index.md", "relationships/index.md", "timeline/index.md", "topics/index.md", "context/index.md"}
	titles := []string{"Artefakty według typu", "Relacje", "Kolejność wystąpień", "Tematy i sekcje", "Skróty i decyzje"}
	for _, section := range v.synthesisPages() {
		name := section.path
		page(name, section.body, nil, func(_ map[string]projection.Output) string { return section.body })
		if section.title != "" {
			roots = append(roots, name)
			titles = append(titles, section.title)
		}
	}
	input := []any{v.Snapshot, titles}
	if format != legacyViews {
		input = append(input, "manifest"+format.ext())
	}
	page("index.md", input, roots, func(deps map[string]projection.Output) string {
		var b strings.Builder
		fmt.Fprintf(&b, "# Nawigacja po wiedzy\n\nArtefakty %d · Sekcje %d · [Manifest](manifest%s)\n\n", len(v.Entities), len(v.Sections), format.ext())
		for i, p := range roots {
			fmt.Fprintf(&b, "- [%s](%s) · %s\n", titles[i], p, estimated(deps[p].Resource))
		}
		b.WriteString("\nZacznij od `genesis search \"fraza\"`. Użyj `genesis context \"fraza\" --budget 1200`, aby dobrać cytaty do pytania. Koszty są szacunkowe.\n")
		if len(v.Entities) > 0 {
			b.WriteString("\n[Pełne karty i historia przeglądów](../knowledge/index.md)\n")
		}
		return b.String()
	})
	return pages
}

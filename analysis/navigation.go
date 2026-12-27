package analysis

import (
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
)

// Keep a stable entry point even before the first approval. The review links
// and accepted records are separate so a pending card never appears accepted.
func navigation(dir *os.Root, files map[string][]byte) error {
	const root = "knowledge/index.md"
	const header = "# Baza wiedzy\n\n"
	const marker = "<!-- genesis:catalog -->\n"
	body := "Brak zatwierdzonych artefaktów.\n"
	if data, ok := files[root]; ok {
		body = strings.TrimPrefix(string(data), header)
	} else if data, err := wire.Read(dir, root); err == nil {
		_, tail, ok := strings.Cut(string(data), marker)
		if !ok {
			return fmt.Errorf("unrecognized %s, preserving existing contents", root)
		}
		body = tail
	} else if !os.IsNotExist(err) {
		return err
	}
	var out strings.Builder
	out.WriteString(header)
	if _, ok := files[refinementIndex]; ok {
		out.WriteString("[Historia udoskonaleń](refinements/index.md)\n\n")
	} else if _, err := dir.Stat(refinementIndex); err == nil {
		out.WriteString("[Historia udoskonaleń](refinements/index.md)\n\n")
	}
	for _, folder := range []string{"reviews", "accepted", "crosschecks", "discoveries", structuralStage, "temporal", "temporal-discovery", "reconcile", "deltas"} {
		pattern := "knowledge/" + folder + "/*/index.md"
		if folder == "accepted" {
			pattern = "knowledge/accepted/*.md"
		}
		paths, err := wire.Glob(dir, pattern)
		if err != nil {
			return err
		}
		for name := range files {
			if ok, _ := path.Match(pattern, name); ok {
				paths = append(paths, name)
			}
		}
		slices.Sort(paths)
		var list strings.Builder
		for _, name := range slices.Compact(paths) {
			id := path.Base(path.Dir(name))
			if folder == "accepted" {
				id = strings.TrimSuffix(path.Base(name), ".md")
			}
			if !changeID.MatchString(id) {
				continue
			}
			title := "Kontrola " + id[:12]
			if folder == "accepted" || folder == "deltas" || folder == "discoveries" || folder == structuralStage || folder == "temporal" || folder == "temporal-discovery" || folder == "reconcile" {
				body, ok := files[name]
				if !ok {
					body, err = wire.Read(dir, name)
					if err != nil {
						return err
					}
				}
				line, _, _ := strings.Cut(string(body), "\n")
				title = plain(strings.TrimPrefix(line, "# ")) + " · " + id[:12]
			}
			if folder == "reviews" {
				if closed, err := closedChange(dir, id, files); err != nil {
					return err
				} else if closed != "" {
					continue
				}
				filename := "knowledge/changes/" + id + ".gfb"
				var d delta
				if data, ok := files[filename]; ok {
					if err := validate("delta", data, &d); err != nil {
						return err
					}
				} else {
					d, err = readChange(dir, id)
					if err != nil {
						return err
					}
				}
				title = fmt.Sprintf("%s · r%d · %s", plain(d.Run.DocumentID), d.Run.Revision, id[:12])
			}
			fmt.Fprintf(&list, "- [%s](%s)\n", title, strings.TrimPrefix(name, "knowledge/"))
		}
		if list.Len() > 0 {
			heading := "Propozycje do przeglądu"
			if folder == "accepted" {
				heading = "Decyzje po zatwierdzeniu"
			}
			if folder == "crosschecks" {
				heading = "Kontrole między dokumentami"
			}
			if folder == "discoveries" {
				heading = "Relacje wnioskowane · historia"
			}
			if folder == structuralStage {
				heading = "Structural Discovery · historia"
			}
			if folder == "temporal" {
				heading = "Analiza czasu · historia"
			}
			if folder == "temporal-discovery" {
				heading = "Temporal Discovery · historia"
			}
			if folder == "reconcile" {
				heading = "Porównania źródeł · historia"
			}
			if folder == "deltas" {
				heading = "Zmiany wiedzy między wydaniami"
			}
			fmt.Fprintf(&out, "## %s\n\n%s\n", heading, list.String())
		}
	}
	out.WriteString("## Zatwierdzona wiedza\n\n" + marker + body)
	files[root] = []byte(out.String())
	return nil
}

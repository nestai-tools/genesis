package cli

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/workspace"
)

func TestTeXCompanion(t *testing.T) {
	requirePoppler(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := t.TempDir()
	t.Chdir(root)
	runInitOK(t)
	const prose = "The following expression describes the figure of the earth"
	const eq = `\[\frac{a^2}{r^2} = 1 + kx^2 + kp_1\]`
	const tex = `\documentclass{book}
\begin{document}
The following expression describes the figure of the earth
\[\frac{a^2}{r^2} = 1 + kx^2 + kp_1\]

\input{not-found.tex}
\end{document}
`
	writePDF(t, "book.pdf", prose)
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile("book.tex", []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(tex)
	pdf, err := os.ReadFile("book.pdf")
	if err != nil {
		t.Fatal(err)
	}
	add := func(flags ...string) workspace.AddResult {
		return runJSON[workspace.AddResult](t, append([]string{"add", "book.pdf", "--id", "book", "--json"}, flags...)...)
	}
	if add().Revision != 1 {
		t.Fatal("missing initial revision")
	}
	rev := add("--tex", "book.tex")
	if rev.Revision != 2 || rev.TeX != "sources/book/source.tex" || rev.Commit == "" {
		t.Fatal(rev)
	}
	if add("--tex", "book.tex").Commit != "" || add().Revision != 2 {
		t.Fatal("duplicated edition")
	}
	var extraction struct {
		PageCount int                        `json:"page_count"`
		PDF       []workspace.SourceFragment `json:"pdf_fragments"`
		Fragments []workspace.SourceFragment
	}
	readRecord(t, "sources/book/extraction.gfb", &extraction)
	if extraction.PageCount != 2 || len(extraction.PDF) != 1 || len(extraction.Fragments) != 2 {
		t.Fatal(extraction)
	}
	f := extraction.Fragments[0]
	if !strings.Contains(f.Text, eq) || f.Page != 0 || !strings.Contains(f.Section, "PDF ≈ 1") || f.Source != "source.tex" {
		t.Fatal(f)
	}
	md, err := os.ReadFile("sources/book/content.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(md[f.StartByte:f.EndByte]) != f.Text || !bytes.Contains(md, []byte("../../sources/book/original.pdf#page=1")) {
		t.Fatal(string(md))
	}
	a := runJSON[analysis.Result](t, "analyze", "book", "--prepare", "--parallel")
	if !strings.Contains(a.Task.Parts[0].Blocks[0].Text, eq) {
		t.Fatal("raw math missing from task")
	}
	if _, err = genesis.ProjectMedia(root, "book"); err != nil {
		t.Fatal(err)
	}
	write(strings.Replace(tex, "kp_1", "kp_2", 1))
	if add("--tex", "book.tex").Revision != 3 {
		t.Fatal("updated formula not imported")
	}
	write(tex)
	if r := add("--tex", "book.tex"); r.Status != "existing" || r.Revision != 2 || r.Commit != "" {
		t.Fatal(r)
	}
	if err = os.WriteFile("note.txt", []byte("New book."), 0600); err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"add", "note.txt", "--id", "book", "--tex", "book.tex"}, io.Discard, io.Discard); code == 0 {
		t.Fatal("accepted a non-PDF pair")
	}
	if _, err := genesis.Add(root, "note.txt", "book", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(rev.TeX); !os.IsNotExist(err) {
		t.Fatal("stale TeX source")
	}
	for part, want := range map[string][]byte{"original": pdf, "tex": []byte(tex)} {
		var buf bytes.Buffer
		if code := Run([]string{"show", "book", "--revision", "2", "--part", part}, &buf, io.Discard); code != 0 || !bytes.Equal(buf.Bytes(), want) {
			t.Fatal(part, code)
		}
	}
}

func TestStandaloneTeXAction(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := t.TempDir()
	t.Chdir(root)
	runInitOK(t)
	const raw = `\begin{document}\[x_{1}^2\]\end{document}`
	if err := os.WriteFile("x.tex", []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	v, err := genesis.Invoke(t.Context(), "add", genesis.Input{Root: root, Path: "x.tex", ID: "one"}, nil)
	if err != nil || v.(genesis.AddResult).TeX != "sources/one/original.tex" {
		t.Fatal(v, err)
	}
	md, err := genesis.Show(root, "one", 1, "", "markdown")
	if err != nil || !strings.Contains(string(md), `\[x_{1}^2\]`) || strings.Contains(string(md), "document}") {
		t.Fatal(err, string(md))
	}
	if err = os.WriteFile("x.tex", []byte{0xff}, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := genesis.Add(root, "x.tex", "one", nil); err == nil {
		t.Fatal("accepted invalid TeX encoding")
	}
}

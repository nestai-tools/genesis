package analysis_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/wire"
)

func TestSQLiteEditionsAndAcceptance(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	addText(t, root, "other", "Protokół GRIEG-8237.")
	db := filepath.Join(root, ".genesis", "markdown.sqlite")
	state, err := analysis.SQLiteState(ctx, root)
	if err != nil || state.Total != 2 || state.Documents != 0 {
		t.Fatal(state, err)
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Fatal("status created a database")
	}
	modelRun(t, root, "book", "structure", sections)
	st, err := analysis.SQLiteState(ctx, root)
	if err != nil || st.Documents != 1 || st.Total != 2 || st.Blocks != 1 || st.Sections != 1 || st.SourceSet != state.SourceSet {
		t.Fatal(st, err)
	}
	if _, err := analysis.Ask(ctx, root, analysis.AskOptions{Query: "Alicja", Markdown: true, ExpectedSources: st.SourceSet}, nil); err == nil {
		t.Fatal("pinned question used a partial corpus")
	}
	check := func(draft bool) {
		t.Helper()
		r, err := analysis.RetrieveMarkdown(ctx, root, "ŁĄKA", 5)
		if err != nil || len(r.Hits) != 1 {
			t.Fatal(r, err)
		}
		b := r.Hits[0]
		if b.Doc != "book" || b.Block != 1 || b.Fragment != 1 || b.Revision != 1 || b.Text != example || b.End-b.Start != len(example) || b.Draft != draft {
			t.Fatal(b)
		}
	}
	check(true)
	modelRun(t, root, "other", "structure", sections)
	check(true)
	for _, q := range []string{"GRIEG-8237", "82", "7"} {
		r, err := analysis.RetrieveMarkdown(ctx, root, q, 5)
		if err != nil || len(r.Hits) != 1 || r.Hits[0].Doc != "other" {
			t.Fatal(q, r, err)
		}
	}
	if r, err := analysis.RetrieveMarkdown(ctx, root, "Protokół GRIEG-8120", 5); err != nil || len(r.Hits) > 0 {
		t.Fatal(r, err)
	}
	pending, err := analysis.Ask(ctx, root, analysis.AskOptions{Query: "Kogo spotkała Alicja?", Markdown: true, ExpectedSources: st.SourceSet}, nil)
	if err != nil || pending.Task == nil || !pending.Draft || pending.Stage != "ask" {
		t.Fatal(pending, err)
	}
	proposal := modelRun(t, root, "book", "knowledge", knowledge)
	check(true)
	if _, err := analysis.ReviewChange(ctx, root, proposalID(proposal), true, nil); err != nil {
		t.Fatal(err)
	}
	check(false)
	if _, err = analysis.Project(root, "book"); err != nil {
		t.Fatal(err)
	}
	check(false)
	report, err := analysis.ProjectSQLite(ctx, root, false)
	if err != nil || report.Reused != 2 || report.Built != 0 || report.UpdatedFiles != 0 || report.RemovedFiles != 0 {
		t.Fatal(report, err)
	}
	if _, err := analysis.ProjectSQLite(ctx, root, true); err != nil {
		t.Fatal(err)
	}
	check(false)
	addText(t, root, "book", "Nowy tekst.")
	// The archive pages and all previous block addresses have already
	// changed under the import lock, before an explicit refresh.
	removed, err := analysis.SQLiteState(ctx, root)
	if err != nil || removed.Documents != 1 {
		t.Fatal(removed, err)
	}
	r, err := analysis.RetrieveMarkdown(ctx, root, "Alicja", 5)
	if err != nil || len(r.Hits) > 0 {
		t.Fatal("superseded text was returned", r, err)
	}
	if _, err = analysis.Ask(ctx, root, analysis.AskOptions{Query: "Protokół", Markdown: true, ExpectedSources: st.SourceSet}, nil); err == nil {
		t.Fatal("stale pin used after source change")
	}
	synced, err := analysis.ProjectSQLite(ctx, root, false)
	if err != nil || synced.Built != 0 || synced.UpdatedFiles != 0 || synced.RemovedFiles != 0 {
		t.Fatal("incomplete import projection", synced, err)
	}
	if matches, err := filepath.Glob(filepath.Join(root, ".genesis", "*rag*")); err != nil || len(matches) > 0 {
		t.Fatal(matches, err)
	}
	for _, name := range []string{"indexes.gfb", "indexes.json", "index-pending.gfb", "index-pending.json"} {
		if _, err = os.Stat(filepath.Join(root, ".genesis", name)); !os.IsNotExist(err) {
			t.Fatal("external build requested", name)
		}
	}
}

func TestSQLiteImportReportsFailureAfterSavingSource(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	modelRun(t, root, "book", "structure", sections)
	db := filepath.Join(root, ".genesis", "markdown.sqlite")
	if err := os.WriteFile(db, []byte("damaged local projection"), 0600); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "changed.txt")
	if err := os.WriteFile(source, []byte("Nowe wydanie."), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := genesis.Add(root, source, "book", nil)
	if err != nil || result.Revision != 2 || !strings.Contains(result.IndexWarning, "genesis project sqlite") {
		t.Fatal("lost import status or recovery instruction", result, err)
	}
	docs, err := genesis.List(root, nil)
	if err != nil || len(docs) != 1 || docs[0].LatestRevision != 2 {
		t.Fatal(docs, err)
	}
	report, err := analysis.ProjectSQLite(ctx, root, true)
	if err != nil || report.Total != 1 || report.Documents != 0 || report.Blocks != 0 {
		t.Fatal("recovery restored obsolete data", report, err)
	}
}

func TestSQLiteLiteralParityAndLinks(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	write := func(name, body string) {
		t.Helper()
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("notes/a.md", "# Żółw\n\n### Wniosek\n\n[Łącze](b%20test.MD#pole) · [obca](https://example.org/a.md)\n\n    [tekst](no.md)\n\n~~~\n## kod\n[cytat](none.md)\n~~~\n\n--opcja\nA+B \"kot\" 10% ŁÓDŹ 🐢\n")
	write("notes/b test.MD", "# Pole\n\n#### Potomek\n\nŁódź\r\n")
	write("notes/.private/secret.md", "Łódź")
	write(".genesis/hidden.md", "Łódź")
	write("sources/secret.md", "Łódź")
	if err := os.Symlink("../sources/secret.md", filepath.Join(root, "notes/link.md")); err != nil {
		t.Log(err)
	}
	if _, err := analysis.MarkdownOutline(ctx, root, "../notes/a.md"); err == nil {
		t.Fatal("traversal accepted")
	}
	first, err := analysis.ProjectSQLite(ctx, root, false)
	if err != nil || first.UpdatedFiles != 2 || first.Files != 2 || first.Headings != 4 || first.Links != 1 {
		t.Fatal(first, err)
	}
	a, err := analysis.MarkdownOutline(ctx, root, "notes/a.md")
	if err != nil || len(a.Headings) != 2 || a.Headings[1].Parent != 1 || a.Headings[1].Line != 3 || len(a.Outgoing) != 1 || a.Outgoing[0].Line != 5 || a.Outgoing[0].Path != "notes/b test.MD" || a.Outgoing[0].Fragment != "pole" {
		t.Fatal(a, err)
	}
	b, err := analysis.MarkdownOutline(ctx, root, "notes/b test.MD")
	if err != nil || len(b.Incoming) != 1 || b.Incoming[0].Path != "notes/a.md" {
		t.Fatal(b, err)
	}
	engines := []string{"sqlite", "auto"}
	if _, err := exec.LookPath("rg"); err == nil {
		engines = append(engines, "rg")
	}
	for _, q := range []string{"Łódź", "dź", "Ż", "🐢", "--opcja", `A+B "kot"`, "10%", `" OR *`, "absent"} {
		direct, err := analysis.FindMarkdown(ctx, root, q, "go", 20)
		if err != nil {
			t.Fatal(err)
		}
		if q == "Łódź" && len(direct.Matches) != 2 {
			t.Fatal("hidden or linked source leaked", direct)
		}
		for _, engine := range engines {
			got, err := analysis.FindMarkdown(ctx, root, q, engine, 20)
			if err != nil || !reflect.DeepEqual(got.Matches, direct.Matches) {
				t.Fatalf("%s %q got %v, want %v, err %v", engine, q, got, direct, err)
			}
		}
	}
	for _, q := range []string{"", "   ", "\n", "a\x00b"} {
		if _, err := analysis.FindMarkdown(ctx, root, q, "auto", 1); err == nil {
			t.Fatal("accepted", q)
		}
	}
	write("notes/a.md", "# Nowy tekst\n")
	if _, err := analysis.FindMarkdown(ctx, root, "Wniosek", "sqlite", 1); err == nil {
		t.Fatal("used stale file")
	}
	if _, err := analysis.MarkdownOutline(ctx, root, "notes/a.md"); err == nil {
		t.Fatal("stale outline")
	}
	sync, err := analysis.ProjectSQLite(ctx, root, false)
	if err != nil || sync.UpdatedFiles != 1 || sync.RemovedFiles != 0 || sync.Links != 0 {
		t.Fatal(sync, err)
	}
	b, err = analysis.MarkdownOutline(ctx, root, "notes/b test.MD")
	if err != nil || len(b.Incoming) != 0 {
		t.Fatal("stale backlinks", b, err)
	}
	if err := os.Remove(filepath.Join(root, "notes/b test.MD")); err != nil {
		t.Fatal(err)
	}
	sync, err = analysis.ProjectSQLite(ctx, root, false)
	if err != nil || sync.RemovedFiles != 1 || sync.Files != 1 || sync.Headings != 1 {
		t.Fatal(sync, err)
	}
	if r, err := analysis.FindMarkdown(ctx, root, "Łódź", "sqlite", 10); err != nil || len(r.Matches) != 0 {
		t.Fatal("deleted files in FTS", r, err)
	}
}

func TestSQLiteRejectsStaleAndCorruptInput(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	pub := modelRun(t, root, "book", "structure", sections)
	db := filepath.Join(root, ".genesis", "markdown.sqlite")
	before := read(t, db)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := analysis.ProjectSQLite(canceled, root, true); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if !bytes.Equal(before, read(t, db)) {
		t.Fatal("cancelled rebuild modified snapshot")
	}
	page := filepath.Join(root, "documents/book/sections/0001.md")
	for _, file := range []string{page, filepath.Join(root, pub.Path), filepath.Join(root, "sources/book/extraction.gfb")} {
		original := read(t, file)
		if err := os.WriteFile(file, bytes.Replace(original, []byte("Alicja"), []byte("Ewelka"), 1), 0600); err != nil {
			t.Fatal(err)
		}
		if file == filepath.Join(root, pub.Path) {
			if err := os.WriteFile(file, original[:len(original)-1], 0600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := analysis.RetrieveMarkdown(ctx, root, "Alicja", 5); err == nil {
			t.Fatal("accepted modified evidence", file)
		}
		if _, err := analysis.ProjectSQLite(ctx, root, true); err == nil {
			t.Fatal("replaced database from damaged source", file)
		}
		if !bytes.Equal(before, read(t, db)) {
			t.Fatal("failed rebuild replaced snapshot")
		}
		if err := os.WriteFile(file, original, 0600); err != nil {
			t.Fatal(err)
		}
	}
	conn, err := sql.Open("sqlite", db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec("UPDATE blocks SET address=x'ffffffff474d4231'"); err != nil {
		t.Fatal(err)
	}
	if err = conn.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := analysis.RetrieveMarkdown(ctx, root, "Alicja", 5); err == nil {
		t.Fatal("corrupt GMB1 accepted")
	}
	if _, err := analysis.ProjectSQLite(ctx, root, true); err != nil {
		t.Fatal(err)
	}
	if r, err := analysis.RetrieveMarkdown(ctx, root, "Alicja", 1); err != nil || len(r.Hits) != 1 {
		t.Fatal(r, err)
	}
	hidden := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(hidden, []byte("protected"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(hidden, db+"-journal"); err == nil {
		if _, err := analysis.ProjectSQLite(ctx, root, true); err == nil || string(read(t, hidden)) != "protected" {
			t.Fatal("unsafe sidecar")
		}
	}
}

func TestSQLiteTableKeepsDistinctEqualCells(t *testing.T) {
	body := "Czas trwania projektów\n\nMinimalny\n\nMaksymalny\n\n36 miesięcy\n\n36 miesięcy"
	root := sample(t, body)
	modelRun(t, root, "book", "structure", strings.Replace(sections, `"last":1`, `"last":5`, 1))
	r, err := analysis.RetrieveMarkdown(t.Context(), root, "Czas trwania projektów w miesiącach", 5)
	if err != nil {
		t.Fatal(err)
	}
	var cells []int
	for _, h := range r.Hits {
		if strings.TrimSpace(h.Text) == "36 miesięcy" {
			cells = append(cells, h.Block)
		}
	}
	if !slices.Equal(cells, []int{4, 5}) {
		t.Fatal(cells, r)
	}
}

func TestNativeCheckpointsAndReplies(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	for _, part := range []struct{ stage, response string }{{"structure", sections}, {"knowledge", knowledge}} {
		opt := analysis.Options{ID: "book", Stage: part.stage}
		ready, err := analysis.Analyze(ctx, root, opt, nil)
		if err != nil || ready.Task == nil {
			t.Fatal(ready, err)
		}
		opt.Ticket = ready.Task.Ticket
		opt.Answer, err = wire.FromJSON([]byte(part.response))
		if err != nil {
			t.Fatal(err)
		}
		done, err := analysis.Analyze(ctx, root, opt, nil)
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(root, ".genesis/analysis", opt.Ticket+".gfb")
		if !bytes.Equal(read(t, file), opt.Answer) || !wire.IsFrame(read(t, filepath.Join(root, done.Path))) {
			t.Fatal("not a native checkpoint", done.Path)
		}
		opt.Answer = nil
		opt.Ticket = ""
		replay, err := analysis.Analyze(ctx, root, opt, nil)
		if err != nil || replay.Path != done.Path || replay.Task != nil {
			t.Fatal("replay changed digest", replay, err)
		}
	}
}

func TestSQLiteLiteralRangesAndLargeLine(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	page := filepath.Join(root, "notes/wiersze.md")
	if err := os.MkdirAll(filepath.Dir(page), 0700); err != nil {
		t.Fatal(err)
	}
	line := strings.Repeat("znak 🌍", 3000) + "Wyjątek (9%) i źródło" + strings.Repeat("ż", 42000)
	body := "Wyjątek (9%) i źródło\r\n" + strings.Repeat("Bez wyniku\n", 2048) + line + "\r\n" + strings.Repeat("Bez wyniku\n", 2048) + "Wyjątek (9%) i źródło"
	if err := os.WriteFile(page, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := analysis.ProjectSQLite(ctx, root, false); err != nil || got.Files != 1 {
		t.Fatal(got, err)
	}
	for _, engine := range []string{"go", "auto", "sqlite"} {
		for _, limit := range []int{1, 2, 3, 4} {
			got, err := analysis.FindMarkdown(ctx, root, "WYJĄTEK (9%) i ŹRÓDŁO", engine, limit)
			if err != nil || len(got.Matches) != min(limit, 3) {
				t.Fatalf("%s %d matches: %d %v", engine, limit, len(got.Matches), err)
			}
			for i, h := range got.Matches {
				if h.Line != []int{1, 2050, 4099}[i] || h.Path != "notes/wiersze.md" || h.Text != []string{"Wyjątek (9%) i źródło", line, "Wyjątek (9%) i źródło"}[i] {
					t.Fatalf("%s %d line %d", engine, limit, h.Line)
				}
			}
		}
	}
	if err := os.WriteFile(page, []byte("Nowy plik"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := analysis.ProjectSQLite(ctx, root, false); err != nil || got.UpdatedFiles != 1 {
		t.Fatal(got, err)
	}
	if got, err := analysis.FindMarkdown(ctx, root, "Wyjątek", "sqlite", 1); err != nil || len(got.Matches) != 0 {
		t.Fatal("obsolete range", err)
	}
	t.Run("no ripgrep", func(t *testing.T) {
		bin := t.TempDir()
		git, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(git, filepath.Join(bin, filepath.Base(git))); err != nil {
			t.Skip(err)
		}
		t.Setenv("PATH", bin)

		if got, err := analysis.FindMarkdown(ctx, root, "Nowy", "auto", 1); err != nil || got.Engine != "go" || len(got.Matches) != 1 {
			t.Fatal(got, err)
		}
		if _, err := analysis.FindMarkdown(ctx, root, "Nowy", "rg", 1); err == nil {
			t.Fatal("explicit rg silently fell back")
		}
	})
}

func TestSQLitePrefersExactPhraseOverSingleTableCell(t *testing.T) {
	body := "Limit\n\nRodzaj wydatku\n\nDojazdy\n\n600 zł\n\nWnioskodawca może zwiększyć limit dojazdów po uzyskaniu zgody. Warunek dotyczy wniosku złożonego na czas."
	root := sample(t, body)
	modelRun(t, root, "book", "structure", strings.Replace(sections, `"last":1`, `"last":5`, 1))
	got, err := analysis.RetrieveMarkdown(t.Context(), root, "Kiedy można podnieść limit dojazdów?", 1)
	if err != nil || len(got.Hits) != 1 || got.Hits[0].Block != 5 {
		t.Fatal(got, err)
	}
}

func TestRipgrepAndSQLiteFileOrder(t *testing.T) {
	root := sample(t, example)
	ctx := t.Context()
	if err := os.MkdirAll(filepath.Join(root, "notes/a"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"a/x.md":      "Żółw w folderze\n",
		"a.md":        "Żółw w pliku\r\n",
		"b.Md":        "\ufeffŻółw z BOM\n",
		"c.md":        "Żółw\r\r\n",
		".private.md": "Żółw w ukrytym pliku\n",
	} {
		if err := os.WriteFile(filepath.Join(root, "notes", name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := analysis.ProjectSQLite(ctx, root, false); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"żółw", "ół"} {
		for _, limit := range []int{1, 20} {
			want, err := analysis.FindMarkdown(ctx, root, q, "go", limit)
			if err != nil || len(want.Matches) != min(limit, 4) || want.Matches[0].Path != "notes/a/x.md" {
				t.Fatal(err, want)
			}
			for _, engine := range []string{"sqlite", "auto"} {
				got, err := analysis.FindMarkdown(ctx, root, q, engine, limit)
				if err != nil || !reflect.DeepEqual(got.Matches, want.Matches) {
					t.Fatalf("%s %q %d = %v, want %v, err %v", engine, q, limit, got, want, err)
				}
			}
		}
	}
}

func TestSQLiteSchemaPageFollowsPublication(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	if _, err := analysis.ProjectSQLite(ctx, root, false); err != nil {
		t.Fatal(err)
	}
	if _, err := analysis.ConfigureSchema(ctx, root, []string{"grants"}, nil); err != nil {
		t.Fatal(err)
	}
	const q = "Schemat projektu"
	live, err := analysis.FindMarkdown(ctx, root, q, "auto", 1)
	if err != nil || len(live.Matches) != 1 || live.Matches[0].Path != "schemas/index.md" {
		t.Fatal(live, err)
	}
	got, err := analysis.FindMarkdown(ctx, root, q, "sqlite", 1)
	if err != nil || !reflect.DeepEqual(got.Matches, live.Matches) {
		t.Fatal(got, err)
	}
	if state, err := analysis.ProjectSQLite(ctx, root, false); err != nil || state.UpdatedFiles != 0 {
		t.Fatal(state, err)
	}
}

func TestSQLiteEmptyHeadings(t *testing.T) {
	ctx, root := t.Context(), sample(t, example)
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0700); err != nil {
		t.Fatal(err)
	}
	name := "notes/outline.md"
	if err := os.WriteFile(filepath.Join(root, name), []byte("Wstęp\n\n#\n##\n### Podtytuł\n\nNagłówek\n========\n##"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := analysis.ProjectSQLite(ctx, root, false); err != nil {
		t.Fatal(err)
	}
	out, err := analysis.MarkdownOutline(ctx, root, name)
	if err != nil || len(out.Headings) != 5 {
		t.Fatal(out, err)
	}
	for i, expected := range [][2]int{{3, 0}, {4, 3}, {5, 4}, {7, 0}, {9, 7}} {
		h := out.Headings[i]
		if h.Line != expected[0] || h.Parent != expected[1] {
			t.Fatal(out.Headings)
		}
	}
}

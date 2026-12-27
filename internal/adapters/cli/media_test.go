package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/workspace"
)

func sampleJPEG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 20, 30)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func imagePDF(t *testing.T, name string, jpg []byte, mixed bool) {
	t.Helper()
	stream := func(attrs string, data string) string {
		return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", attrs, len(data), data)
	}
	draw := "q 200 0 0 300 40 400 cm /J Do Q"
	second := draw
	if mixed {
		second += " BT /F1 14 Tf 50 350 Td (Table 7. Revenue) Tj ET q 30 0 0 20 50 200 cm /P Do Q"
	}
	writePDFObjects(t, name, []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 /MediaBox [0 0 612 792] /Resources << /XObject << /J 7 0 R /P 8 0 R >> /Font << /F1 9 0 R >> >> >>",
		"<< /Type /Page /Parent 2 0 R /Contents 5 0 R >>",
		"<< /Type /Page /Parent 2 0 R /Contents 6 0 R >>",
		stream("", draw), stream("", second),
		stream("/Type /XObject /Subtype /Image /Width 20 /Height 30 /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /DCTDecode", string(jpg)),
		stream("/Type /XObject /Subtype /Image /Width 2 /Height 2 /ColorSpace /DeviceGray /BitsPerComponent 8", "\x00\xff\xff\x00"),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	})
}

func mediaWorkspace(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	runInitOK(t, "library")
	t.Chdir("library")
}

func mediaFailure(t *testing.T, want string, args ...string) {
	t.Helper()
	var stderr bytes.Buffer
	if code := Run(args, io.Discard, &stderr); code != 1 || !strings.Contains(stderr.String(), want) {
		t.Fatalf("%v failed %d %q", args, code, stderr.String())
	}
}

func mediaGit(t *testing.T, args ...string) []byte {
	t.Helper()
	b, err := exec.Command("git", args...).Output()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPDFImagesAndTextlessScan(t *testing.T) {
	requirePoppler(t)
	mediaWorkspace(t)
	jpg := sampleJPEG(t)
	imagePDF(t, "../scan.pdf", jpg, false)
	add := runJSON[genesis.AddResult](t, "add", "../scan.pdf", "--id", "scan", "--json")
	const base = "documents/scan/media/"
	assertMediaIndex := func(heading string) {
		t.Helper()
		view, err := analysis.MarkdownOutline(t.Context(), ".", base+"index.md")
		if err != nil || len(view.Headings) != 1 || view.Headings[0].Title != heading {
			t.Fatal("media outline after publication", view, err)
		}
	}
	assertMediaIndex("Obrazy · scan · r1")
	var m workspace.MediaManifest
	readRecord(t, base+"manifest.gfb", &m)
	if add.Images != 1 || add.MediaIndex != base+"index.md" || len(m.Images) != 1 || len(m.Occurrences) != 2 || m.Occurrences[0].Page != 1 || m.Occurrences[1].Page != 2 || m.Images[0].MIME != "image/jpeg" {
		t.Fatalf("%+v %+v", add, m)
	}
	file := base + m.Images[0].File
	if !bytes.Equal(readFile(t, file), jpg) || !bytes.Equal(mediaGit(t, "show", add.Commit+":"+file), jpg) {
		t.Fatal("original JPEG was modified")
	}
	mediaFailure(t, "no text", "analyze", "scan", "--prepare")
	in := genesis.Input{Root: ".", ID: "scan"}
	out, err := genesis.Invoke(t.Context(), "analyze.media", in, func(_ context.Context, _ analysis.Task) (json.RawMessage, error) {
		t.Fatal("provider called without text")
		return nil, nil
	})
	if err != nil || out.(analysis.Result).Status != "no_context" {
		t.Fatal(out, err)
	}
	again := runJSON[genesis.MediaResult](t, "project", "media", "scan", "--json")
	if again.Images != 1 || again.Commit != "" || again.Occurrences != 2 {
		t.Fatal(again)
	}
	imagePDF(t, "../mixed.pdf", jpg, true)
	newer := runJSON[genesis.AddResult](t, "add", "../mixed.pdf", "--id", "scan", "--json")
	assertMediaIndex("Obrazy · scan · r2")
	readRecord(t, base+"manifest.gfb", &m)
	if newer.Images != 2 || newer.Revision != 2 || m.Revision != 2 || len(m.Occurrences) != 3 || m.Images[1].MIME != "image/png" || m.Occurrences[2].Page != 2 {
		t.Fatalf("%+v %+v", newer, m)
	}
	pending := runJSON[analysis.Result](t, "analyze", "scan", "--stage", "media", "--prepare")
	if pending.Task == nil || !strings.Contains(pending.Task.Prompt, "Table 7. Revenue") || strings.Contains(pending.Task.Prompt, m.Images[0].File) || !strings.Contains(pending.Task.Prompt, `"number":2`) || strings.Contains(pending.Task.Prompt, `"number":1`) {
		t.Fatal(pending.Task)
	}
	older := runJSON[genesis.AddResult](t, "add", "../scan.pdf", "--id", "scan", "--json")
	if older.Revision != 1 || older.Commit != "" || older.MediaIndex != "" {
		t.Fatal(older)
	}
	readRecord(t, base+"manifest.gfb", &m)
	if m.Revision != 2 {
		t.Fatal("historical import replaced current images")
	}
	assertMediaIndex("Obrazy · scan · r2")
}

func bookImages(t *testing.T, name string, image []byte, body string) {
	t.Helper()
	writeArchiveFixture(t, name, map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="Book/book.opf"/></rootfiles></container>`,
		"Book/book.opf":          `<package><manifest><item id="c" href="Text/c.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="c"/></spine></package>`,
		"Book/Text/c.xhtml":      "<html><body>" + body + "</body></html>",
		"Book/Images/x y.JPEG":   string(image), "Book/Other.jpg": string(image),
		"Book/tune.mid": "MThd", "Book/music.xml": "<score/>",
	})
}

func TestMediaProvenanceAndAnalysis(t *testing.T) {
	mediaWorkspace(t)
	jpg := sampleJPEG(t)
	bookImages(t, "../book.epub", jpg, `<h1>Introduction</h1><img alt="Little crocodile" src="../Images/x%20y.JPEG"/><h2>Crocodile</h2><svg><image xlink:href="../Images/x%20y.JPEG"/></svg><img src="https://invalid.example/linked.jpg"/>`)
	add := runJSON[genesis.AddResult](t, "add", "../book.epub", "--id", "book", "--json")
	const base = "documents/book/media/"
	var m workspace.MediaManifest
	readRecord(t, base+"manifest.gfb", &m)
	sha := fmt.Sprintf("%x", sha256.Sum256(jpg))
	if len(m.Images) != 1 || len(m.Occurrences) != 3 || m.Images[0].SHA256 != sha || m.Occurrences[0].After != "Crocodile" || m.Occurrences[1].Before != "Crocodile" || m.Occurrences[2].Chapter != "" || m.Occurrences[0].Alt != "Little crocodile" {
		t.Fatalf("%+v %+v", add, m)
	}
	if entries, err := os.ReadDir(base); err != nil || len(entries) != 3 {
		t.Fatal(entries, err)
	}
	src := readFile(t, "sources/book/extraction.gfb")
	again, err := genesis.Invoke(t.Context(), "project.media", genesis.Input{Root: ".", ID: "book"}, nil)
	if err != nil || again.(genesis.MediaResult).Commit != "" {
		t.Fatal(again, err)
	}
	pending := runJSON[analysis.Result](t, "analyze", "book", "--stage", "media", "--prepare")
	args := []string{"analyze", "book", "--stage", "media", "--submit", "../result.json", "--ticket", pending.Task.Ticket}
	answer := `{"matches":[{"number":1,"field":"heading_after","quote":"Crocodile","confidence":"high","reason":"Caption points to the next title."},{"number":2,"field":"unresolved","quote":"","confidence":"low","reason":"Insufficient detail."}]}`
	write := func(s string) {
		if err := os.WriteFile("../result.json", []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(strings.Replace(answer, "Crocodile", "Made up", 1))
	mediaFailure(t, "quote not found", args...)
	write(strings.Replace(answer, `"number":2`, `"number":1`, 1))
	mediaFailure(t, "expected an explained", args...)
	write(answer)
	done := runJSON[analysis.Result](t, args...)
	if done.Status != "complete" || !strings.Contains(string(readFile(t, done.Index)), "**Crocodile**") || !bytes.Equal(src, readFile(t, "sources/book/extraction.gfb")) {
		t.Fatal(done)
	}
	before := mediaGit(t, "rev-parse", "HEAD")
	repeat := runJSON[analysis.Result](t, "analyze", "book", "--stage", "media", "--prepare")
	if done.Path != repeat.Path || !bytes.Equal(before, mediaGit(t, "rev-parse", "HEAD")) {
		t.Fatal(repeat)
	}
	checkLegacyImageUpgrade(t, base)
	note := base + "note.md"
	if err := os.WriteFile(note, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(base+sha+".jpg", []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	mediaFailure(t, "preserving local file", "project", "media", "book")
	write("New plain text")
	if err := os.Rename("../result.json", "../book.txt"); err != nil {
		t.Fatal(err)
	}
	mediaFailure(t, "preserving local file", "add", "../book.txt", "--id", "book")
	if err := os.Remove(base + sha + ".jpg"); err != nil {
		t.Fatal(err)
	}
	runJSON[genesis.MediaResult](t, "project", "media", "book", "--json")
	if !bytes.Equal(jpg, readFile(t, base+sha+".jpg")) {
		t.Fatal("missing image not restored")
	}
	runJSON[genesis.AddResult](t, "add", "../book.txt", "--id", "book", "--json")
	for _, name := range []string{done.Index, done.Path} {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("stale context %s", name)
		}
	}
	if _, err := os.Stat(base + "manifest.gfb"); !os.IsNotExist(err) || string(readFile(t, note)) != "private" || !bytes.Equal(jpg, mediaGit(t, "show", add.Commit+":"+base+sha+".jpg")) {
		t.Fatal("bad revision cleanup", err)
	}
}

// Exercise the v1 filenames, links and receipt hashes together. Rebuilding
// the same media must not invalidate previously checked text matches.
func checkLegacyImageUpgrade(t *testing.T, base string) {
	t.Helper()
	hash := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	var oldManifest, oldContext []byte
	for _, file := range []struct{ record, page string }{{"manifest", "index"}, {"context", "context"}} {
		var data map[string]any
		readRecord(t, base+file.record+".gfb", &data)
		page := base + file.page + ".md"
		md := bytes.Replace(readFile(t, page), []byte(file.record+".gfb"), []byte(file.record+".json"), 1)
		data["index_sha256"] = hash(md)
		if file.record == "context" {
			data["manifest_sha256"] = hash(oldManifest)
		}
		raw, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if file.record == "manifest" {
			oldManifest = raw
		} else {
			oldContext = raw
		}
		if err = os.WriteFile(page, md, 0600); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(base+file.record+".json", raw, 0600); err != nil {
			t.Fatal(err)
		}
		if err = os.Remove(base + file.record + ".gfb"); err != nil {
			t.Fatal(err)
		}
	}
	mediaGit(t, "add", "-A", "--", base)
	mediaGit(t, "-c", "user.name=Genesis", "-c", "user.email=genesis@example.invalid", "commit", "-m", "v1 media")
	if _, err := analysis.ProjectSQLite(t.Context(), ".", false); err != nil {
		t.Fatal(err)
	}
	result, err := genesis.ProjectMedia(".", "book")
	if err != nil || result.Commit == "" {
		t.Fatal(result, err)
	}
	if !bytes.Equal(oldContext, mediaGit(t, "show", "HEAD^:"+base+"context.json")) {
		t.Fatal("lost original text matches")
	}
	for _, file := range []string{"context.json", "manifest.json"} {
		if _, err := os.Stat(base + file); !os.IsNotExist(err) {
			t.Fatalf("unexpected live legacy record %s", file)
		}
	}
	var data map[string]any
	readRecord(t, base+"context.gfb", &data)
	md := readFile(t, base+"context.md")
	if data["manifest_sha256"] != hash(readFile(t, base+"manifest.gfb")) || data["index_sha256"] != hash(md) ||
		!bytes.Contains(md, []byte("(context.gfb)")) || !bytes.Contains(md, []byte("**Crocodile**")) {
		t.Fatal("incorrect migrated image context")
	}
	hits, err := analysis.FindMarkdown(t.Context(), ".", "(context.gfb)", "sqlite", 10)
	if err != nil || len(hits.Matches) != 1 || hits.Matches[0].Path != base+"context.md" {
		t.Fatal("stale index after media migration", hits, err)
	}
}

func TestMediaPackageSafety(t *testing.T) {
	mediaWorkspace(t)
	jpg := sampleJPEG(t)
	bookImages(t, "../empty.epub", jpg, `<img src="../Images/x%20y.JPEG"/>`)
	if out := runJSON[genesis.AddResult](t, "add", "../empty.epub", "--id", "empty", "--json"); out.Images != 1 || len(readFile(t, "sources/empty/content.md")) != 0 {
		t.Fatal(out)
	}
	mediaFailure(t, "no text", "analyze", "empty", "--prepare")
	dir := t.TempDir()
	if err := os.Symlink(dir, filepath.Join("documents", "empty", "media", "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, filepath.Join("documents", "bad")); err != nil {
		t.Fatal(err)
	}
	mediaFailure(t, "expected a directory", "add", "../empty.epub", "--id", "bad")
	for _, test := range []struct{ path, data, msg string }{
		{"word/media/../x.jpg", string(jpg), "invalid or duplicate"},
		{"word/media/x.jpg", "<script>ignored</script>", "unrecognized raster"},
		{"word/media/x.jpg", string(jpg), ""},
	} {
		writeArchiveFixture(t, "../office.docx", map[string]string{"word/document.xml": "<document><p><t>Hello</t></p></document>", test.path: test.data})
		if test.msg != "" {
			mediaFailure(t, test.msg, "add", "../office.docx", "--id", "office")
			if _, err := os.Stat("sources/office/metadata.gfb"); !os.IsNotExist(err) {
				t.Fatal(err)
			}
		} else if out := runJSON[genesis.AddResult](t, "add", "../office.docx", "--id", "office", "--json"); out.Images != 1 || out.Revision != 1 {
			t.Fatal(out)
		}
	}
}

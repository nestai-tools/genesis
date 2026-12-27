package workspace

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// ValidationHistory pins the commits before any rendering starts. No checkout,
// index update or workspace registration is performed in the source repository.
func ValidationHistory(root string, refs []string) ([]string, error) {
	r, err := openRepository(root)
	if err != nil {
		return nil, err
	}
	head, err := r.head()
	if err != nil {
		return nil, err
	}
	if head == "" {
		return nil, fmt.Errorf("validation requires a committed workspace")
	}
	if len(refs) == 0 {
		raw, err := r.text("rev-list", "--reverse", "--first-parent", head, "--", "knowledge/accepted", "knowledge/discoveries", "knowledge/structural-discovery", "knowledge/temporal", "knowledge/temporal-discovery", "knowledge/reconcile", "knowledge/refinements/ledger.gfb", "knowledge/refinements/ledger.json")
		if err != nil {
			return nil, err
		}
		ids := strings.Fields(raw)
		if len(ids) == 0 || ids[len(ids)-1] != head {
			ids = append(ids, head)
		}
		return ids, nil
	}
	var ids []string
	for _, ref := range refs {
		if ref == "HEAD" {
			ref = head
		}
		if !commitRef.MatchString(ref) {
			return nil, fmt.Errorf("expected a commit hash or HEAD, got %q", ref)
		}
		id, err := r.text("rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
		if err != nil {
			return nil, err
		}
		if n := len(ids); n > 0 {
			if _, err := r.git("merge-base", "--is-ancestor", ids[n-1], id); err != nil || ids[n-1] == id {
				return nil, fmt.Errorf("expected distinct commits in ancestor order at %s", ref)
			}
		}
		ids = append(ids, id)
	}
	return ids, nil
}

var commitRef = regexp.MustCompile("^[0-9a-fA-F]{4,64}$")

// Replay owns a private, unregistered Git repository. Only the renderer can
// populate projections/ here. Older, committed generations cannot seed a test.
type Replay struct {
	source, scratch repository
	// Only the format of a recorded view is used as input. Its content must
	// be reconstructed independently, even on a legacy commit.
	manifests map[string]bool
}

func NewReplay(root string) (*Replay, error) {
	src, err := openRepository(root)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "genesis-validate-")
	if err != nil {
		return nil, err
	}
	r := &Replay{source: src, scratch: repository{root: dir, auto: true}}
	if _, err = r.scratch.git("init", "--quiet", "--template="); err == nil {
		_, err = r.scratch.git("config", "core.hooksPath", filepath.Join(dir, ".git", "disabled-hooks"))
	}
	if err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}
func (r *Replay) Root() string          { return r.scratch.root }
func (r *Replay) Close() error          { return os.RemoveAll(r.scratch.root) }
func (r *Replay) Head() (string, error) { return r.scratch.head() }

// LegacyView reports the serialization at a particular checkpoint. It is
// used solely to reproduce historic bytes in a disposable validation lane.
func (r *Replay) LegacyView(folder string) bool {
	return r.manifests[folder+"/manifest.json"] && !r.manifests[folder+"/manifest.gfb"]
}

// Restore reads raw Git blobs, avoiding smudge filters, attributes and links.
// Keep only our own projections and Git history between input snapshots.
func (r *Replay) Restore(ctx context.Context, commit string, fresh bool) error {
	if r.Root() == "" || !commitRef.MatchString(commit) {
		return fmt.Errorf("invalid validation commit")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	dirs := []string{configFile, "sources", "projection-inputs", "documents", "knowledge", "schemas"}
	r.manifests = map[string]bool{}
	paths := append(dirs, "projections/manifest.json", "projections/manifest.gfb")
	out, err := r.source.text(append([]string{"ls-tree", "-rz", commit, "--"}, paths...)...)
	if err != nil {
		return err
	}
	var names []string
	var input strings.Builder
	for line := range strings.SplitSeq(out, "\x00") {
		if line == "" {
			continue
		}
		meta, name, _ := strings.Cut(line, "\t")
		m := strings.Fields(meta)
		if len(m) != 3 || m[1] != "blob" || m[0] == "120000" || !fs.ValidPath(name) || !filepath.IsLocal(name) {
			return fmt.Errorf("expected a regular file in validation input: %q", name)
		}
		if filepath.Base(name) == ".gitattributes" || filepath.Base(name) == ".gitignore" {
			continue
		}
		if strings.HasSuffix(name, "/manifest.json") || strings.HasSuffix(name, "/manifest.gfb") {
			r.manifests[name] = true
			if strings.HasPrefix(name, "projections/") {
				continue
			}
		}
		// The full build keeps media but reconstructs all generated document views.
		if fresh && strings.HasPrefix(name, "documents/") {
			parts := strings.SplitN(name, "/", 3)
			if len(parts) < 3 || !strings.HasPrefix(parts[2], "media/") {
				continue
			}
		}
		names = append(names, name)
		input.WriteString(m[2] + "\n")
	}
	dir, err := os.OpenRoot(r.Root())
	if err != nil {
		return err
	}
	defer dir.Close()
	for _, name := range dirs {
		if err := dir.RemoveAll(name); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	cmd := r.source.command("cat-file", "--batch")
	cmd.Stdin = strings.NewReader(input.String())
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	reader := bufio.NewReader(stdout)
	for _, name := range names {
		if err = ctx.Err(); err != nil {
			break
		}
		if err = copyReplayBlob(reader, dir, name); err != nil {
			break
		}
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	if err = cmd.Wait(); err != nil {
		return err
	}
	if err = Check(r.Root()); err != nil {
		return err
	}
	if fresh {
		// Document publication requires a clean source and structure in Git.
		if _, err = r.scratch.git("add", "--force", "--", "sources", "projection-inputs"); err != nil {
			return err
		}
		_, err = r.scratch.git(append(r.scratch.identity(), "commit", "--no-gpg-sign", "-qm", "validation inputs")...)
	}
	return err
}

func copyReplayBlob(in *bufio.Reader, dir *os.Root, name string) error {
	line, err := in.ReadString('\n')
	if err != nil {
		return err
	}
	fields := strings.Fields(line)
	if len(fields) != 3 || fields[1] != "blob" {
		return fmt.Errorf("invalid Git object for %s", name)
	}
	size, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil || size < 0 {
		return fmt.Errorf("invalid Git size for %s", name)
	}
	if err = dir.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return err
	}
	f, err := dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.CopyN(f, in, size)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if b, err := in.ReadByte(); err != nil || b != '\n' {
		return fmt.Errorf("truncated Git object for %s", name)
	}
	return nil
}

// PublishedDiff checks tracked, generated pages against the fresh render.
// Ignore user files outside the expected set. Early projects may predate views.
func (r *Replay) PublishedDiff(commit string, paths []string) (bool, []string, error) {
	if !commitRef.MatchString(commit) {
		return false, nil, fmt.Errorf("invalid validation commit")
	}
	tree, err := r.source.text("ls-tree", "-rz", commit, "--", "projections")
	if err != nil {
		return false, nil, err
	}
	tracked := map[string]string{}
	for line := range strings.SplitSeq(tree, "\x00") {
		if line == "" {
			continue
		}
		meta, p, _ := strings.Cut(line, "\t")
		fields := strings.Fields(meta)
		if len(fields) == 3 && fields[1] == "blob" && fields[0] != "120000" {
			tracked[p] = fields[2]
		}
	}
	if len(tracked) == 0 {
		return false, nil, nil
	}
	var list strings.Builder
	for _, p := range paths {
		if !fs.ValidPath(p) || !strings.HasPrefix(p, "projections/") || strings.ContainsAny(p+r.Root(), "\n\r") {
			return false, nil, fmt.Errorf("invalid page path %q", p)
		}
		list.WriteString(filepath.Join(r.Root(), p) + "\n")
	}
	// Compute blob IDs using the source repository's Git object format. No -w.
	out, err := r.source.gitInput(list.String(), "hash-object", "--no-filters", "--stdin-paths")
	if err != nil {
		return false, nil, err
	}
	hashes := strings.Fields(string(out))
	if len(hashes) != len(paths) {
		return false, nil, fmt.Errorf("incomplete projection digest list")
	}
	var diff []string
	for i, p := range paths {
		if tracked[p] != hashes[i] {
			diff = append(diff, "Git: "+p)
		}
	}
	return true, diff, nil
}

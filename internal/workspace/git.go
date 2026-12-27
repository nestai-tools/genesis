package workspace

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type gitSettings struct {
	AutoCommit bool `json:"auto_commit"`
}

type repository struct {
	root  string
	index string
	auto  bool
}

// Do not inherit the directory or index of a Git process that invoked Genesis.
func (r repository) command(args ...string) *exec.Cmd {
	return r.gitCommand(append([]string{"--literal-pathspecs"}, args...)...)
}

func (r repository) gitCommand(args ...string) *exec.Cmd {
	cmd := exec.Command("git", append([]string{"-c", "core.autocrlf=false", "-c", "core.longpaths=true", "-c", "protocol.ext.allow=never"}, args...)...)
	cmd.Dir = r.root
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_PREFIX", "GIT_NAMESPACE", "GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS":
			continue
		}
		cmd.Env = append(cmd.Env, entry)
	}
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	if r.index != "" {
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+r.index)
	}
	return cmd
}

func (r repository) git(args ...string) ([]byte, error) {
	return r.gitInput("", args...)
}

func (r repository) gitInput(input string, args ...string) ([]byte, error) {
	cmd := r.command(args...)
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("git %s: %w", args[0], err)
	}
	return out, nil
}

func (r repository) text(args ...string) (string, error) {
	out, err := r.git(args...)
	return strings.TrimRight(string(out), "\r\n"), err
}

// Head pins the commit while a workspace operation holds the publication lock.
func (lock *RevisionLock) Head() (string, error) { return lock.repo.head() }

func (lock *RevisionLock) AutoCommit() bool { return lock.repo.auto }

func (r repository) head() (string, error) {
	h, err := r.text("rev-parse", "--verify", "--quiet", "HEAD")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", nil
	}
	return h, err
}

func openRepository(root string) (repository, error) {
	var r repository
	if root == "" {
		return r, errors.New("workspace root is required")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return r, err
	}
	r.root, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return r, err
	}
	if err := Check(r.root); err != nil {
		return r, err
	}
	data, err := os.ReadFile(filepath.Join(r.root, configFile))
	if err != nil {
		return r, err
	}
	var cfg config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return r, err
	}
	// Older Genesis workspaces were created with their own empty repository.
	r.auto = cfg.Git == nil || cfg.Git.AutoCommit
	top, err := r.text("rev-parse", "--show-toplevel")
	if err != nil {
		return r, err
	}
	if filepath.Clean(top) != r.root {
		return r, fmt.Errorf("%s must have its own Git repository, run genesis init", r.root)
	}
	return r, nil
}

// All Git writers share one lock. Callers hold it only during publication.
func (r repository) lock() (*os.File, error) {
	dir, err := os.OpenRoot(r.root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	if err := dir.MkdirAll(".genesis", 0700); err != nil {
		return nil, err
	}
	lock, err := dir.OpenFile(".genesis/git.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := acquireLock(lock); err != nil {
		lock.Close()
		return nil, err
	}
	gd, err := r.text("rev-parse", "--absolute-git-dir")
	if err != nil {
		lock.Close()
		return nil, err
	}
	for _, name := range []string{"index.lock", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer"} {
		if _, err := os.Lstat(filepath.Join(gd, name)); !errors.Is(err, fs.ErrNotExist) {
			lock.Close()
			return nil, fmt.Errorf("finish the current Git operation first (%s)", name)
		}
	}
	return lock, nil
}

// Include space for separators and argv pointers. Keep even the read-only
// commands within the platform's argument limit on large knowledge graphs.
func pathChunk(paths []string) int {
	const budget = 24 << 10
	size := 0
	for i, path := range paths {
		size += len(path) + 10
		if i > 0 && size > budget {
			return i
		}
	}
	return len(paths)
}

// Status and diff only need the first batch with changes. An empty path
// list retains Git's usual whole-repository behavior.
func (r repository) firstChanged(paths []string, args ...string) (string, error) {
	for {
		n := pathChunk(paths)
		out, err := r.text(append(args, paths[:n]...)...)
		if err != nil || out != "" || n == len(paths) {
			return out, err
		}
		paths = paths[n:]
	}
}

// Each managed path names one file. Feeding exact names to update-index
// avoids Git matching tens of thousands of pathspecs against every entry.
func (r repository) stagePaths(paths []string) error {
	if pathChunk(paths) == len(paths) {
		_, err := r.git(append([]string{"add", "--"}, paths...)...)
		return err
	}
	for _, path := range paths {
		if path == "" || strings.ContainsRune(path, 0) || strings.HasPrefix(path, ":") {
			return errors.New("invalid Git path")
		}
	}
	input := strings.Join(paths, "\x00") + "\x00"
	// update-index bypasses .gitignore. Like git add, refuse ignored new
	// files. check-ignore accepts plain names only, not pathspec magic.
	ignored, err := r.gitInput(input, "--no-literal-pathspecs", "check-ignore", "-z", "--stdin")
	var exit *exec.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
		return err
	}
	if len(ignored) != 0 {
		return fmt.Errorf("Git ignores %s", bytes.SplitN(ignored, []byte{0}, 2)[0])
	}
	_, err = r.gitInput(input, "update-index", "--add", "--remove", "-z", "--stdin")
	return err
}

// Refresh only the published files. ls-tree's NUL-delimited entries are
// valid --index-info input. Mode zero removes a file absent from the commit.
// One writer keeps the refresh atomic even for very large publications.
func (r repository) refreshPaths(paths []string, hash string) error {
	if pathChunk(paths) == len(paths) {
		_, err := r.git(append([]string{"restore", "--staged", "--source=" + hash, "--"}, paths...)...)
		return err
	}
	tree, err := r.git("ls-tree", "-rz", "--full-tree", hash)
	if err != nil {
		return err
	}
	missing := make(map[string]bool, len(paths))
	for _, path := range paths {
		missing[path] = true
	}
	var updates bytes.Buffer
	for entry := range bytes.SplitSeq(tree, []byte{0}) {
		_, path, ok := bytes.Cut(entry, []byte{'\t'})
		if ok && missing[string(path)] {
			updates.Write(entry)
			updates.WriteByte(0)
			delete(missing, string(path))
		}
	}
	remove := "0 " + strings.Repeat("0", len(hash)) + "\t"
	for _, path := range paths {
		if missing[path] {
			updates.WriteString(remove)
			updates.WriteString(path)
			updates.WriteByte(0)
		}
	}
	_, err = r.gitInput(updates.String(), "update-index", "-z", "--index-info")
	return err
}

func (r repository) clean(paths ...string) error {
	args := []string{"status", "--porcelain=v1", "--untracked-files=all"}
	if len(paths) > 0 {
		args = append(args, "--ignored=matching")
	}
	args = append(args, "--")
	out, err := r.firstChanged(paths, args...)
	if err != nil {
		return err
	}
	if out != "" {
		return fmt.Errorf("uncommitted changes, save these files first:\n%s", out)
	}
	return nil
}

// Provide a local bot identity only when Git has no usable author configuration.
func (r repository) identity() []string {
	opts := []string{}
	for key, value := range map[string]string{"user.name": "Genesis", "user.email": "genesis@localhost"} {
		if v, _ := r.text("config", "--get", key); strings.TrimSpace(v) == "" {
			opts = append(opts, "-c", key+"="+value)
		}
	}
	return opts
}

// checkpoint stages exactly the specified files on top of HEAD in a private
// index. User changes staged elsewhere stay in the real index throughout.
// A nonempty commit ID means HEAD advanced even if index refresh failed.
func (r repository) checkpoint(message string, paths []string) (string, error) {
	if !r.auto || len(paths) == 0 {
		return "", nil
	}
	staged, err := r.firstChanged(paths, "diff", "--cached", "--name-only", "--")
	if err != nil {
		return "", err
	}
	if staged != "" {
		return "", fmt.Errorf("already staged by user: %s", staged)
	}
	head, err := r.head()
	if err != nil {
		return "", err
	}
	staging, err := os.MkdirTemp(filepath.Join(r.root, ".genesis"), "git-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staging)
	temp := r
	temp.index = filepath.Join(staging, "index")
	if head != "" {
		if _, err := temp.git("read-tree", head); err != nil {
			return "", err
		}
	}
	if err := temp.stagePaths(paths); err != nil {
		return "", err
	}
	// A user-defined Git filter or EOL conversion must not silently change
	// source bytes used by SHA-256 or addresses in historical evidence.
	for _, path := range paths {
		if !strings.HasPrefix(path, "sources/") && !(strings.HasPrefix(path, "documents/") && strings.Contains(path, "/media/")) {
			continue
		}
		if _, err := os.Lstat(filepath.Join(r.root, path)); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		want, err := r.text("hash-object", "--no-filters", "--", path)
		if err != nil {
			return "", err
		}
		actual, err := temp.text("rev-parse", "--verify", ":"+path)
		if err != nil {
			return "", err
		}
		if want != actual {
			return "", fmt.Errorf("Git attributes change source bytes for %s", path)
		}
	}
	changed, err := temp.text("diff", "--cached", "--name-only")
	if err != nil || changed == "" {
		return "", err
	}
	if current, err := r.head(); err != nil || current != head {
		return "", errors.New("Git HEAD changed, retry the operation")
	}
	if _, err := temp.git(append(r.identity(), "commit", "--quiet", "-m", message)...); err != nil {
		return "", err
	}
	hash, err := r.head()
	if err != nil {
		return "HEAD", err
	}
	err = r.refreshPaths(paths, hash)
	if err != nil {
		return hash, fmt.Errorf("saved %s, could not refresh Git index: %w", hash, err)
	}
	return hash, nil
}

// A replacement reads from an already prepared file. An empty source deletes
// the previous managed path. Hard links keep backups cheap for large originals.
type replacement struct{ path, source string }

func (r repository) replace(message string, files []replacement) (string, error) {
	if len(files) == 0 {
		return "", nil
	}
	staging, err := os.MkdirTemp(filepath.Join(r.root, ".genesis"), "publish-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staging)
	var paths []string
	var backups []replacement
	for _, file := range files {
		dest := filepath.Join(r.root, file.path)
		if !filepath.IsLocal(file.path) {
			return "", fmt.Errorf("invalid workspace path %s", file.path)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return "", err
		}
		if parent, err := filepath.EvalSymlinks(filepath.Dir(dest)); err != nil || parent != filepath.Dir(dest) {
			return "", fmt.Errorf("unexpected link in %s", file.path)
		}
		info, err := os.Lstat(dest)
		backup := ""
		if err == nil {
			if !info.Mode().IsRegular() {
				return "", fmt.Errorf("expected a regular file at %s", file.path)
			}
			backup = filepath.Join(staging, fmt.Sprint(len(paths)))
			if err := os.Link(dest, backup); err != nil {
				return "", err
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		backups = append(backups, replacement{file.path, backup})
		paths = append(paths, file.path)
	}
	swap := func(f replacement) error {
		dest := filepath.Join(r.root, f.path)
		if f.source == "" {
			return os.Remove(dest)
		}
		tmp := filepath.Join(staging, "incoming")
		if err := os.Link(f.source, tmp); err != nil {
			return err
		}
		defer os.Remove(tmp)
		return os.Rename(tmp, dest)
	}
	var hash string
	n := 0
	for _, file := range files {
		if err = swap(file); err != nil {
			break
		}
		n++
	}
	if err == nil {
		hash, err = r.checkpoint(message, paths)
	}
	if err != nil && hash == "" {
		for i := n - 1; i >= 0; i-- {
			err = errors.Join(err, swap(backups[i]))
		}
	}
	return hash, err
}

// Replaying a cached analysis must not pick up edits to unrelated files.
func (lock *RevisionLock) saveAnalysis(stage, path string, data []byte, view []replacement) error {
	r := lock.repo
	id, revision := lock.id, lock.revision
	dest := filepath.Join(r.root, path)
	message := fmt.Sprintf("%s: analyze %s r%d\n\nGenesis-Document: %s", stage, id, revision, id)
	if old, err := os.ReadFile(dest); err == nil && bytes.Equal(old, data) {
		_, err = r.replace(message, view)
		return err
	}
	if err := r.clean(path); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Join(r.root, ".genesis"), "analysis-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	_, err = r.replace(message, append([]replacement{{path, tmp.Name()}}, view...))
	return err
}

// ProjectionHead is a cheap fast path for a clean, versioned workspace.
// Without a trustworthy head callers must validate the full file snapshot.
func ProjectionHead(root string) string {
	return projectionHead(root, true)
}

// CommittedProjectionHead is a preliminary check only. Call ProjectionHead
// before using any graph results to also exclude unpublished working edits.
func CommittedProjectionHead(root string) string {
	return projectionHead(root, false)
}

func projectionHead(root string, checkWorkingTree bool) string {
	r, err := openRepository(root)
	if err != nil {
		return ""
	}
	// Use only the Git trees that back the graph. Generated delta reports,
	// agent instructions and UI projections change independently of this index.
	paths := projectionInputPaths()
	tree, err := r.git(append([]string{"ls-tree", "-z", "HEAD", "--"}, paths...)...)
	if err != nil || len(tree) == 0 {
		return ""
	}
	if checkWorkingTree {
		dirty, err := r.git(append([]string{"--no-optional-locks", "status", "--porcelain", "--untracked-files=normal", "--"}, paths...)...)
		if err != nil || len(dirty) > 0 {
			return ""
		}
	}
	return fmt.Sprintf("%x", sha256.Sum256(tree))
}

func projectionInputPaths() []string {
	return []string{"sources", "documents", "projection-inputs", "knowledge/artifacts", "knowledge/changes", "knowledge/reviews", "knowledge/accepted", "knowledge/superseded", "knowledge/relations", "knowledge/assertions", "knowledge/mentions", "knowledge/evidence", "knowledge/discoveries", "knowledge/structural-discovery", "knowledge/temporal", "knowledge/temporal-discovery", "knowledge/reconcile", "knowledge/refinements/ledger.gfb", "knowledge/refinements/ledger.json", "schemas/state.gfb", "schemas/state.json"}
}

// InputRevision ignores commits that only publish or edit projections.
// ProjectionHead separately verifies that the input trees are clean.
func InputRevision(root string) (string, error) {
	r, err := openRepository(root)
	if err != nil {
		return "", err
	}
	return r.text(append([]string{"log", "-1", "--format=%H", "--"}, projectionInputPaths()...)...)
}

package workspace

import (
	"bytes"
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
	cmd := exec.Command("git", append([]string{"--literal-pathspecs", "-c", "core.autocrlf=false", "-c", "protocol.ext.allow=never"}, args...)...)
	cmd.Dir = r.root
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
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
	cmd := r.command(args...)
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
	return strings.TrimSuffix(string(out), "\n"), err
}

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
	if top != r.root {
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

func (r repository) clean(paths ...string) error {
	args := []string{"status", "--porcelain=v1", "--untracked-files=all"}
	if len(paths) > 0 {
		args = append(args, "--ignored=matching")
	}
	args = append(args, "--")
	out, err := r.text(append(args, paths...)...)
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
	staged, err := r.text(append([]string{"diff", "--cached", "--name-only", "--"}, paths...)...)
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
	if _, err := temp.git(append([]string{"add", "--"}, paths...)...); err != nil {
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
	_, err = r.git(append([]string{"restore", "--staged", "--source=" + hash, "--"}, paths...)...)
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

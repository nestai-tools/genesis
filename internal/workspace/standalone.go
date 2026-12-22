package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// InitStandalone initializes an empty directory without inheriting a parent
// repository or changing the workspace's Git configuration.
func InitStandalone(root string, noGit bool, files map[string]string) error {
	if root == "" {
		return errors.New("standalone directory required")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return errors.New("standalone directory must be empty")
	}
	if !noGit {
		if _, err := (repository{root: root}).git("init", "-b", "main"); err != nil {
			return err
		}
	}
	d, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer d.Close()
	for name, body := range files {
		if err := d.MkdirAll(filepath.Dir(name), 0700); err != nil {
			return err
		}
		f, err := d.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = f.WriteString(body)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	return nil
}

// ProjectionWorkspace recognizes only a direct child of a workspace's
// projections/ directory. An independent Git checkout stays standalone.
func ProjectionWorkspace(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(abs)
	if filepath.Base(parent) != "projections" {
		return "", nil
	}
	root := filepath.Dir(parent)
	if _, err := os.Lstat(filepath.Join(root, configFile)); errors.Is(err, os.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	if err := readConfig(filepath.Join(root, configFile)); err != nil {
		return "", err
	}
	for _, name := range []string{parent, abs} {
		st, err := os.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !st.IsDir() {
			return "", errors.New("expected a real projection directory")
		}
	}
	if _, err := os.Lstat(filepath.Join(abs, ".git")); err == nil {
		return "", nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return root, nil
}

// ProjectRevision skips release-only commits, so committing a generation
// cannot itself cause a new generation on the next build.
func ProjectRevision(root string) (string, error) {
	if _, err := os.Lstat(filepath.Join(root, ".git")); errors.Is(err, os.ErrNotExist) {
		owner, err := ProjectionWorkspace(root)
		if err != nil || owner == "" {
			return "", err
		}
		if _, err := openRepository(owner); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	repo := repository{root: root}
	const except = ":(exclude)projections/runtime"
	dirty, err := repo.gitCommand("status", "--porcelain", "--untracked-files=all", "--", ".", except).Output()
	if err != nil {
		return "", err
	}
	if len(dirty) > 0 {
		return "", errors.New("commit the projection sources before publishing")
	}
	head, err := repo.gitCommand("log", "-1", "--format=%H", "--", ".", except).Output()
	if err != nil || len(head) == 0 {
		return "", errors.New("projection requires a source commit")
	}
	return strings.TrimSpace(string(head)), nil
}

// ProtectInstances also covers older workspaces and custom root ignore files.
// Never add a private tree to an existing index or change tracked user files.
func ProtectInstances(root, id string) error {
	r := repository{root: root}
	name := "instances/" + id
	tracked, err := r.git("ls-files", "--", name)
	if err != nil {
		return err
	}
	if len(tracked) > 0 {
		return errors.New("instance path already tracked by workspace Git")
	}
	if err = r.gitCommand("check-ignore", "-q", "--", name+"/").Run(); err == nil {
		return nil
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := Publish(dir, "instances/.gitignore", []byte("*\n"), true); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err = r.gitCommand("check-ignore", "-q", "--", name+"/").Run(); err != nil {
		return errors.New("exclude /instances/ from workspace Git before saving private data")
	}
	return nil
}

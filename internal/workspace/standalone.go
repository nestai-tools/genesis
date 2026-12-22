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

// ProjectRevision skips release-only commits, so committing a generation
// cannot itself cause a new generation on the next build.
func ProjectRevision(root string) (string, error) {
	if _, err := os.Lstat(filepath.Join(root, ".git")); errors.Is(err, os.ErrNotExist) {
		return "", nil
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

package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/nestai-tools/genesis/internal/system"
)

const (
	workspaceIgnore = "/.genesis/\n/instances/\n"
	configFile      = "genesis.init.json"
	schemaVersion   = 1
)

type config struct {
	Version   int `json:"version"`
	Workspace struct {
		ID   string `json:"id,omitempty"`
		Name string `json:"name"`
	} `json:"workspace"`
	AI  AISettings   `json:"ai"`
	Git *gitSettings `json:"git,omitempty"`
}

type AISettings struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Effort   string `json:"effort"`
	Language string `json:"language"`
}

func DefaultAISettings() AISettings {
	return AISettings{Provider: "codex", Model: "default", Effort: "high", Language: "pl"}
}

// Init prepares a local workspace and returns its absolute root directory.
func Init(directory string) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", errors.New("Git is required to initialize a workspace. Install Git, reopen the terminal and run genesis doctor")
	}
	root, err := prepareWorkspace(directory)
	if err != nil {
		return root, err
	}
	if err := initRepository(root); err != nil {
		return root, err
	}
	r, err := openRepository(root)
	if err != nil {
		return root, err
	}
	lock, err := r.lock()
	if err != nil {
		return root, err
	}
	defer lock.Close()
	head, err := r.head()
	if err != nil {
		return root, err
	}
	if _, err := r.ensureProjectID(); err != nil {
		return "", err
	}
	var paths []string
	if err := installSkills(root, &paths, head == ""); err != nil {
		return root, err
	}
	if head == "" {
		paths = append(paths, configFile)
		if ignore, err := os.ReadFile(filepath.Join(root, ".gitignore")); err == nil && string(ignore) == workspaceIgnore {
			paths = append(paths, ".gitignore")
		}
	}
	message := "workspace: refresh Genesis skills"
	if head == "" {
		message = "workspace: initialize " + filepath.Base(root)
	}
	if _, err := r.checkpoint(message, paths); err != nil {
		return root, err
	}
	return root, r.migrateSources()
}

func prepareWorkspace(directory string) (string, error) {
	if directory == "" {
		return "", errors.New("workspace directory is empty")
	}
	root, err := filepath.Abs(directory)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, configFile)
	configErr := readConfig(path)
	if configErr != nil && !errors.Is(configErr, fs.ErrNotExist) {
		return root, configErr
	}

	for _, name := range []string{"sources", "documents", "knowledge", "projections", "instances", ".genesis"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			return "", err
		}
	}
	if configErr == nil {
		return root, nil
	}
	if err := createFile(filepath.Join(root, ".gitignore"), []byte(workspaceIgnore)); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	exists, err := repositoryReady(filepath.Join(root, ".git"))
	if err != nil {
		return "", err
	}
	metadata := config{Version: schemaVersion, AI: DefaultAISettings(), Git: &gitSettings{AutoCommit: !exists}}
	defaults, err := system.Load()
	if err != nil {
		return root, err
	}
	metadata.AI.Provider, metadata.AI.Language = defaults.Provider, defaults.Language
	metadata.Workspace.ID = uuid.NewString()
	metadata.Workspace.Name = filepath.Base(root)
	data, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		return "", err
	}
	if err := createFile(path, append(data, '\n')); errors.Is(err, fs.ErrExist) {
		// Another initializer may have completed while we were preparing directories.
		return root, readConfig(path)
	} else if err != nil {
		return "", err
	}
	return root, nil
}

func Check(root string) error {
	if root == "" {
		return errors.New("workspace root is required")
	}
	return readConfig(filepath.Join(root, configFile))
}

// ProjectID reads the persistent workspace identity without registering a copy.
func ProjectID(root string) (string, error) {
	if root == "" {
		return "", errors.New("workspace root is required")
	}
	return projectID(filepath.Join(root, configFile))
}

func readConfig(path string) error {
	_, err := projectID(path)
	return err
}

func projectID(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var metadata config
	if err := json.Unmarshal(data, &metadata); err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	if metadata.Version != schemaVersion {
		return "", fmt.Errorf("%s: unsupported workspace schema version %d (expected %d)", path, metadata.Version, schemaVersion)
	}
	if metadata.Workspace.Name == "" {
		return "", fmt.Errorf("%s: workspace.name is required", path)
	}
	id := metadata.Workspace.ID
	if id != "" && !validUUID(id) {
		return "", fmt.Errorf("%s: invalid workspace.id UUID", path)
	}
	return id, nil
}

func initRepository(root string) error {
	gitPath := filepath.Join(root, ".git")
	if ready, err := repositoryReady(gitPath); ready || err != nil {
		return err
	}
	// Stage the repository so simultaneous initializers never copy Git templates
	// into the same directory and an interrupted Git invocation can be retried.
	staging, err := os.MkdirTemp(root, ".genesis-init-git-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	stagedGit := filepath.Join(staging, ".git")
	command := exec.Command("git", "-c", "core.longpaths=true", "--git-dir", stagedGit, "--work-tree", staging, "init", "--quiet", "--initial-branch=main")
	command.Dir = staging
	if output, err := command.CombinedOutput(); err != nil {
		if message := strings.TrimSpace(string(output)); message != "" {
			return fmt.Errorf("initialize Git repository: %w (%s)", err, message)
		}
		return fmt.Errorf("initialize Git repository: %w", err)
	}
	if err := os.Rename(stagedGit, gitPath); err != nil {
		if ready, _ := repositoryReady(gitPath); ready {
			return nil
		}
		return err
	}
	return nil
}

func repositoryReady(path string) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		// Linked worktrees point to their Git directory from a .git file.
		if output, err := exec.Command("git", "-c", "core.longpaths=true", "rev-parse", "--resolve-git-dir", path).CombinedOutput(); err != nil {
			return false, fmt.Errorf("resolve %s: %w (%s)", path, err, strings.TrimSpace(string(output)))
		}
		return true, nil
	}
	_, err = os.Stat(filepath.Join(path, "HEAD"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// createFile publishes complete contents without replacing an existing entry.
func createFile(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".genesis-init-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Link(file.Name(), path)
}

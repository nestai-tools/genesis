// Package genesis provides the same local operations used by the Genesis CLI.
// GUI callers pass an explicit workspace path and need not change process cwd.
package genesis

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/internal/system"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection/indexes"
)

type GCReport = workspace.GCReport

func GC(ctx context.Context, apply bool) (GCReport, error) {
	r, err := indexes.Open(ctx, "both")
	if err != nil {
		return GCReport{}, err
	}
	defer r.Close()
	return workspace.Collect(ctx, r, apply)
}

type Registration = workspace.Registration
type RegisterOptions = workspace.RegisterOptions
type RegisteredWorkspace = workspace.RegisteredWorkspace
type WorkspaceLink = workspace.Link

// WorkspaceLinks manages local, direct read grants (link, unlink, links).
func WorkspaceLinks(root, action, name string) ([]WorkspaceLink, error) {
	return workspace.EditLinks(root, action, name)
}

type AddResult = workspace.AddResult
type MediaResult = workspace.MediaResult
type DocumentSummary = workspace.DocumentSummary
type HistoryEntry = workspace.HistoryEntry
type Difference = workspace.Difference

func History(root, id string) ([]HistoryEntry, error) { return workspace.History(root, id) }
func Show(root, id string, revision int, sha, part string) ([]byte, error) {
	return workspace.Show(root, id, revision, sha, part)
}
func Diff(root, id string, from, to int) (Difference, error) {
	return workspace.Diff(root, id, from, to)
}

func Init(directory, name string) (Registration, error) {
	_, statErr := os.Stat(filepath.Join(directory, "genesis.init.json"))
	root, err := workspace.Init(directory)
	if err != nil {
		return Registration{}, err
	}
	entry, err := Register(root, name)
	if err != nil {
		return entry, fmt.Errorf("could not register initialized workspace at %s: %w", root, err)
	}
	if os.IsNotExist(statErr) {
		cfg, err := system.Load()
		if err != nil {
			return entry, err
		}
		if cfg.Mode == "full" {
			return entry, analysis.QueueIndexes(root, "both")
		}
	}
	return entry, nil
}
func Resolve(name string) (string, error) { return workspace.Resolve(name) }
func Register(directory, name string) (Registration, error) {
	return workspace.Register(directory, name)
}
func RegisterWithOptions(directory, name string, opt RegisterOptions) (Registration, error) {
	return workspace.RegisterWithOptions(directory, name, opt)
}
func Unregister(name string) error                           { return workspace.Unregister(name) }
func ListRegistered(all bool) ([]RegisteredWorkspace, error) { return workspace.ListRegistered(all) }
func Add(root, path, id string, tags []string) (AddResult, error) {
	return AddWithTeX(root, path, id, tags, "")
}

// AddWithTeX binds a companion TeX source to a PDF within one revision.
func AddWithTeX(root, path, id string, tags []string, tex string) (AddResult, error) {
	if err := workspace.Check(root); err != nil {
		return AddResult{}, err
	}
	result, err := workspace.Import(root, path, id, tags, tex, analysis.ArchiveViews)
	if err == nil {
		_ = ensureServices(context.Background(), "add", Input{Root: root})
		if refreshErr := analysis.RefreshIndexes(context.Background(), root); refreshErr != nil {
			result.IndexWarning = refreshErr.Error()
		} else if _, pending, _ := analysis.IndexTarget(root); pending {
			result.IndexWarning = "Indexes deferred. Run genesis services start after preparing the source structure."
		}
	}
	return result, err
}
func List(root string, tags []string) ([]DocumentSummary, error) {
	if err := workspace.Check(root); err != nil {
		return nil, err
	}
	return workspace.List(root, tags)
}

func ProjectMedia(root, id string) (MediaResult, error) {
	return workspace.ProjectMedia(root, id)
}

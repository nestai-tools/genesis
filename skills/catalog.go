// Package skills exposes the built-in agent instructions and UI action catalog.
package skills

import (
	"embed"
	"fmt"
	"slices"
)

//go:embed genesis-*/SKILL.md
var files embed.FS

type Action struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Skill    string   `json:"skill"`
	Method   string   `json:"method"`
	Required []string `json:"required"`
	Optional []string `json:"optional"`
}

func Actions() []Action {
	return []Action{
		{"init", "Initialize workspace", "genesis-init", "genesis.Init", []string{"directory"}, []string{"name"}},
		{"add", "Add document", "genesis-add", "genesis.Add", []string{"root", "path", "id"}, []string{"tags"}},
		{"list.documents", "List documents", "genesis-list", "genesis.List", []string{"root"}, []string{"tags"}},
		{"list.workspaces", "List workspaces", "genesis-list", "genesis.ListRegistered", []string{}, []string{"all"}},
		{"workspace.register", "Register workspace", "genesis-workspace", "genesis.Register", []string{"directory"}, []string{"name"}},
		{"workspace.unregister", "Unregister workspace", "genesis-workspace", "genesis.Unregister", []string{"name"}, []string{}},
		{"ai.status", "Check AI login", "genesis-ai", "ai.Status", []string{"provider"}, []string{}},
		{"ai.test", "Test AI provider", "genesis-ai", "ai.Test", []string{"provider"}, []string{"model", "effort"}},
		{"analyze.structure", "Analyze document structure", "genesis-structure", "analysis.Analyze", []string{"root", "id"}, []string{"provider", "model", "effort", "language", "ticket", "answer", "parallel", "validate_only"}},
		{"analyze.knowledge", "Propose knowledge", "genesis-knowledge", "analysis.Analyze", []string{"root", "id"}, []string{"provider", "model", "effort", "language", "ticket", "answer", "parallel", "validate_only"}},
		{"knowledge.review", "Review knowledge identities", "genesis-review", "analysis.ReviewKnowledge", []string{"root", "change"}, []string{"auto", "provider", "model", "effort", "language", "ticket", "answer", "override", "reason"}},
		{"knowledge.revise", "Revise proposed knowledge", "genesis-crosscheck", "analysis.ReviseChange", []string{"root", "change", "patch"}, []string{}},
		{"knowledge.accept", "Accept reviewed knowledge", "genesis-knowledge", "analysis.ReviewChange", []string{"root", "change"}, []string{"decisions"}},
		{"knowledge.crosscheck", "Cross-check all artifacts and documents", "genesis-crosscheck", "analysis.Crosscheck", []string{"root"}, []string{"group_size", "workers", "ticket", "answer"}},
		{"project.markdown", "Rebuild Markdown", "genesis-project", "analysis.Project", []string{"root", "id"}, []string{}},
		{"project.media", "Extract embedded images", "genesis-project", "genesis.ProjectMedia", []string{"root", "id"}, []string{}},
		{"analyze.media", "Match images to source text", "genesis-media", "analysis.Analyze", []string{"root", "id"}, []string{"provider", "model", "effort", "language", "ticket", "answer"}},
		{"project.knowledge", "Build knowledge projections", "genesis-project", "analysis.ProjectKnowledge", []string{"root"}, []string{"plan", "rebuild"}},
		{"search", "Find artifacts and topics", "genesis-navigate", "analysis.Navigate", []string{"root", "query"}, []string{"type", "limit", "offset"}},
		{"artifact", "Read an artifact and its assertions", "genesis-navigate", "analysis.Navigate", []string{"root", "id"}, []string{"limit", "offset"}},
		{"relations", "Explore linked artifacts", "genesis-navigate", "analysis.Navigate", []string{"root", "id"}, []string{"depth", "limit", "offset"}},
		{"timeline", "Read occurrences in source order", "genesis-navigate", "analysis.Navigate", []string{"root", "id"}, []string{"limit", "offset"}},
		{"context", "Collect evidence within a token budget", "genesis-navigate", "analysis.Navigate", []string{"root", "query"}, []string{"type", "budget"}},
		{"ask", "Answer a question with source citations", "genesis-ask", "analysis.Ask", []string{"root", "query"}, []string{"budget", "provider", "model", "effort", "language", "ticket", "answer", "queries"}},
		{"history", "View document history", "genesis-history", "genesis.History", []string{"root", "id"}, []string{}},
		{"show", "Show document revision", "genesis-history", "genesis.Show", []string{"root", "id", "revision"}, []string{"sha256", "part"}},
		{"diff", "Compare revisions", "genesis-history", "genesis.Diff", []string{"root", "id", "from", "to"}, []string{}},
	}
}

// Names includes agent instructions that require no Genesis action.
func Names() []string {
	dirs, _ := files.ReadDir(".")
	names := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		names = append(names, dir.Name())
	}
	return names
}

func Instructions(name string) (string, error) {
	if !slices.Contains(Names(), name) {
		return "", fmt.Errorf("unknown skill %q", name)
	}
	data, err := files.ReadFile(name + "/SKILL.md")
	return string(data), err
}

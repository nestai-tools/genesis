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
		{"refine.list", "List discoveries and review history", "genesis-refine", "analysis.Refine", []string{"root"}, []string{"id"}},
		{"refine.registry", "Inspect the trusted model registry", "genesis-refine", "analysis.Refine", []string{"root"}, []string{}},
		{"refine.propose", "Propose an improvement with literal evidence", "genesis-refine", "analysis.Refine", []string{"root", "proposal"}, []string{}},
		{"refine.discover", "Find missing links in a cited block", "genesis-refine", "analysis.Refine", []string{"root"}, []string{"document", "block", "focus", "instance_id", "path", "budget", "provider", "model", "effort", "language", "ticket", "answer"}},
		{"refine.review", "Independently verify one proposal", "genesis-refine", "analysis.Refine", []string{"root", "id"}, []string{"budget", "provider", "model", "effort", "language", "ticket", "answer"}},
		{"refine.run", "Process a bounded discovery and review queue", "genesis-refine", "analysis.Refine", []string{"root"}, []string{"mode", "limit", "budget", "provider", "model", "effort", "language"}},
		{"refine.accept", "Accept a refinement", "genesis-refine", "analysis.Refine", []string{"root", "id", "reason"}, []string{}},
		{"refine.reject", "Reject a refinement", "genesis-refine", "analysis.Refine", []string{"root", "id", "reason"}, []string{}},
		{"refine.reopen", "Reopen a refinement", "genesis-refine", "analysis.Refine", []string{"root", "id", "reason"}, []string{}},
		{"refine.withdraw", "Withdraw a refinement", "genesis-refine", "analysis.Refine", []string{"root", "id", "reason"}, []string{}},
		{"instance.graph.add-node", "Add a private node", "genesis-instance", "instance.Engine.Run", []string{"root", "id", "revision", "node"}, []string{"actor", "neo4j"}},
		{"instance.graph.add-edge", "Connect instance or projected nodes", "genesis-instance", "instance.Engine.Run", []string{"root", "id", "revision", "edge"}, []string{"actor", "neo4j"}},
		{"instance.graph.annotate", "Attach text without editing a projected node", "genesis-instance", "instance.Engine.Run", []string{"root", "id", "revision", "annotation"}, []string{"actor", "neo4j"}},
		{"instance.graph.remove", "Remove an instance graph element", "genesis-instance", "instance.Engine.Run", []string{"root", "id", "revision", "element_id"}, []string{"actor", "neo4j"}},
		{"instance.graph.read", "Read a base, extension or merged graph", "genesis-instance", "instance.Engine.Run", []string{"root", "id"}, []string{"view", "revision"}},
		{"instance.graph.export", "Export an instance graph as JSON or standalone HTML", "genesis-instance", "instance.Engine.Run", []string{"root", "id"}, []string{"view", "format", "revision"}},
		{"instance.graph.sync", "Synchronize private additions to local Neo4j", "genesis-instance", "instance.Engine.Run", []string{"root", "id"}, []string{"revision"}},
		{"instance.list", "List projection instances", "genesis-instance", "instance.Engine.Run", []string{"root"}, []string{}},
		{"instance.create", "Pin an instance to a published projection", "genesis-instance", "instance.Engine.Run", []string{"root", "id", "name"}, []string{"definition", "actor"}},
		{"instance.read", "Read current answers and derived state", "genesis-instance", "instance.Engine.Run", []string{"root", "id"}, []string{"path"}},
		{"instance.update", "Save answers atomically", "genesis-instance", "instance.Engine.Run", []string{"root", "id", "revision"}, []string{"values", "complete", "actor"}},
		{"instance.history", "Read instance events", "genesis-instance", "instance.Engine.Run", []string{"root", "id"}, []string{"limit", "offset"}},
		{"instance.record", "Record an interaction", "genesis-instance", "instance.Engine.Run", []string{"root", "id", "revision", "event"}, []string{"actor", "note"}},
		{"instance.impact", "Trace affected answers or preview publication impact", "genesis-instance", "instance.Engine.Run", []string{"root"}, []string{"id", "name", "path", "definition", "semantic", "budget", "exclude", "provider", "model", "effort", "language", "ticket", "answer"}},
		{"instance.graph-context", "Collect a bounded graph neighborhood", "genesis-instance", "instance.Engine.Run", []string{"root", "id"}, []string{"view", "targets", "query", "budget", "revision"}},
		{"instance.ask", "Answer with verified graph evidence", "genesis-instance", "instance.Engine.Run", []string{"root", "id", "query"}, []string{"view", "targets", "budget", "revision", "provider", "model", "effort", "language", "ticket", "answer"}},
		{"instance.generate", "Draft, review or apply private additions or an answer", "genesis-instance", "instance.Engine.Run", []string{"root", "id"}, []string{"intent", "targets", "type", "limit", "offset", "path", "budget", "exclude", "revision", "actor", "generation_plan", "apply", "provider", "model", "effort", "language", "ticket", "answer"}},
		{"instance.migrate", "Preview or apply an instance migration", "genesis-instance", "instance.Engine.Run", []string{"root", "id"}, []string{"definition", "revision", "migration", "apply", "actor"}},
		{"instance.context", "Collect context for a field", "genesis-instance", "instance.Engine.Run", []string{"root", "id", "path"}, []string{"mode", "budget", "intent", "exclude", "include_history", "revision", "provider", "model", "effort", "language", "ticket", "answer"}},
		{"instance.extract", "Extract declarations from changed answers", "genesis-instance", "instance.Engine.Run", []string{"root", "id"}, []string{"path", "budget", "limit", "pending_only", "exclude", "actor", "revision", "provider", "model", "effort", "language", "ticket", "answer"}},
		{"instance.validate", "Check instance consistency", "genesis-instance", "instance.Engine.Run", []string{"root", "id"}, []string{"path", "budget", "mode", "intent", "exclude", "include_history", "semantic", "actor", "revision", "provider", "model", "effort", "language", "ticket", "answer"}},
		{"source.page", "Render a verified PDF page locally", "genesis-source-page", "analysis.SourcePage", []string{"root", "id", "page"}, []string{}},
		{"project.list", "List available projection definitions", "genesis-project", "analysis.ListProjections", []string{}, []string{"root"}},
		{"project.registry", "Inspect libraries, pins and AI requirements", "genesis-projection-designer", "analysis.ProjectionRegistry", []string{"root"}, []string{}},
		{"project.use", "Pin a projection and all dependencies", "genesis-projection-designer", "analysis.UseProjection", []string{"root", "name"}, []string{"plan", "migrate", "allow_ai", "disable_ai"}},
		{"project.import", "Install a recipe or a self-contained bundle", "genesis-projection-designer", "analysis.ImportProjection", []string{"root", "bundle"}, []string{"plan", "migrate", "allow_ai", "disable_ai"}},
		{"project.export", "Export a portable definition bundle", "genesis-projection-designer", "analysis.ExportProjection", []string{"root", "name"}, []string{}},
		{"project.design", "Design a projection from an objective", "genesis-projection-designer", "analysis.ProjectionAI", []string{"root", "name", "prompt"}, []string{"version", "base", "profiles", "auto", "apply", "provider", "model", "effort", "language", "ticket", "answer"}},
		{"project.review", "Review a published definition and its rows", "genesis-projection-review", "analysis.ProjectionAI", []string{"root", "name"}, []string{"prompt", "provider", "model", "effort", "language", "workers", "ticket", "answer"}},
		{"project.enhance", "Propose a new version from feedback", "genesis-projection-enhance", "analysis.ProjectionAI", []string{"root", "name", "version"}, []string{"prompt", "provider", "model", "effort", "language", "ticket", "answer"}},
		{"project.build", "Build and publish a projection and its dependencies", "genesis-project", "analysis.BuildNamedProjection", []string{"root", "name"}, []string{"workers", "plan", "rebuild", "backend", "provider", "model", "effort", "language"}},
		{"project.status", "Compare the published projection with workspace HEAD", "genesis-project", "analysis.ProjectionStatus", []string{"root", "name"}, []string{}},
		{"project.read", "Read a file or query the pinned release", "genesis-project", "analysis.ReadProjection", []string{"root", "name"}, []string{"path", "query", "limit"}},
		{"project.validate", "Validate incremental projections against a full rebuild", "genesis-project", "analysis.ValidateProjections", []string{"root"}, []string{"commits", "indexes", "queries", "limit"}},
		{"schema.show", "Show workspace schema", "genesis-schema", "analysis.ShowSchema", []string{"root"}, []string{}},
		{"schema.use", "Use workspace schema", "genesis-schema", "analysis.ConfigureSchema", []string{"root", "profiles"}, []string{}},
		{"schema.import", "Import workspace schema", "genesis-schema", "analysis.ConfigureSchema", []string{"root", "bundle"}, []string{}},
		{"schema.export", "Export workspace schema", "genesis-schema", "analysis.ShowSchema", []string{"root"}, []string{}},
		{"schema.override", "Override workspace schema", "genesis-schema", "analysis.CorrectSchema", []string{"root", "change", "schema_decision", "reason"}, []string{}},
		{"schema.discover", "Discover domain knowledge", "genesis-schema", "analysis.RunSchema", []string{"root"}, []string{"provider", "model", "effort", "language", "workers", "ticket", "answer"}},
		{"schema.review", "Review domain knowledge", "genesis-schema", "analysis.RunSchema", []string{"root"}, []string{"provider", "model", "effort", "language", "workers", "ticket", "answer"}},
		{"schema.enrich", "Enrich domain knowledge", "genesis-schema", "analysis.RunSchema", []string{"root"}, []string{"provider", "model", "effort", "language", "workers", "ticket", "answer"}},
		{"project.indexes", "Publish or check the optional Neo4j graph", "genesis-project", "analysis.ProjectIndexes", []string{"root"}, []string{"backend", "after_analysis", "expected_sources", "rebuild", "index_status", "disable"}},
		{"project.sqlite", "Build or check local Markdown indexes", "genesis-project", "analysis.ProjectSQLite", []string{"root"}, []string{"rebuild", "index_status"}},
		{"rg", "Find literal text in Markdown with ripgrep or SQLite", "genesis-navigate", "analysis.FindMarkdown", []string{"root", "query"}, []string{"backend", "limit"}},
		{"outline", "List Markdown headings, links and backlinks", "genesis-navigate", "analysis.MarkdownOutline", []string{"root", "path"}, nil},
		{"retrieve", "Find evidence in the graph or local Markdown", "genesis-navigate", "analysis.Retrieve", []string{"root", "query"}, []string{"draft", "markdown", "limit"}},
		{"graph", "Trace accepted Neo4j links and their sources", "genesis-navigate", "analysis.ExploreGraph", []string{"root", "query"}, []string{"depth", "branches", "limit", "kind", "relation", "direction", "document", "quotes"}},
		{"status", "Inspect workspace status", "genesis-status", "analysis.Status", []string{"root"}, []string{}},
		{"plan", "Plan pending work", "genesis-status", "analysis.Plan", []string{"root"}, []string{"until", "crosscheck", "group_size", "reconcile"}},
		{"knowledge.temporal", "Extract and review event chronology", "genesis-temporal", "analysis.Temporal", []string{"root"}, []string{"provider", "model", "effort", "language", "workers", "ticket", "answer", "override", "reason"}},
		{"knowledge.structural-discovery", "Recover missing containers and review structural paths", "genesis-structural-discovery", "analysis.StructuralDiscovery", []string{"root"}, []string{"plan", "provider", "model", "effort", "language", "workers", "ticket", "answer", "override", "reason"}},
		{"knowledge.temporal-discovery", "Discover temporal links, conflicts and threads", "genesis-temporal-discovery", "analysis.TemporalDiscovery", []string{"root"}, []string{"plan", "provider", "model", "effort", "language", "workers", "ticket", "answer", "override", "reason"}},
		{"knowledge.reconcile", "Compare claims across current documents", "genesis-reconcile", "analysis.Reconcile", []string{"root"}, []string{"provider", "model", "effort", "language", "workers", "ticket", "answer", "override", "reason"}},
		{"knowledge.discover", "Discover and review hierarchy and cross-document relations", "genesis-discover", "analysis.Discover", []string{"root"}, []string{"plan", "discovery_fallback", "provider", "model", "effort", "language", "workers", "ticket", "answer", "override", "reason"}},
		{"knowledge.delta", "Compare accepted knowledge", "genesis-delta", "analysis.KnowledgeDelta", []string{"root", "id"}, []string{"from", "to", "provider", "model", "effort", "language", "workers", "ticket", "answer"}},
		{"process", "Process pending work", "genesis-process", "analysis.Process", []string{"root"}, []string{"until", "no_graph", "next_only", "expected_step", "review_series", "discovery_fallback", "provider", "model", "effort", "language", "crosscheck", "group_size", "reconcile", "workers", "batch_sections", "batch_bytes", "adaptive_batching", "parallel", "ticket", "answer"}},
		{"init", "Initialize workspace", "genesis-init", "genesis.Init", []string{"directory"}, []string{"name", "profiles"}},
		{"add", "Add document", "genesis-add", "genesis.AddWithTeX", []string{"root", "path", "id"}, []string{"tags", "tex"}},
		{"list.documents", "List documents", "genesis-list", "genesis.List", []string{"root"}, []string{"tags"}},
		{"list.workspaces", "List workspaces", "genesis-list", "genesis.ListRegistered", []string{}, []string{"all"}},
		{"workspace.register", "Register workspace", "genesis-workspace", "genesis.RegisterWithOptions", []string{"directory"}, []string{"name", "move", "copy"}},
		{"gc", "Inspect or clean unused projections", "genesis-workspace", "genesis.GC", []string{}, []string{"apply"}},
		{"workspace.unregister", "Unregister workspace", "genesis-workspace", "genesis.Unregister", []string{"name"}, []string{}},
		{"ai.models", "List stage models", "genesis-process", "ai.LoadModels", []string{}, []string{"root"}},
		{"ai.status", "Check AI login", "genesis-ai", "ai.Status", []string{"provider"}, []string{}},
		{"ai.test", "Test AI provider", "genesis-ai", "ai.Test", []string{"provider"}, []string{"model", "effort"}},
		{"analyze.structure", "Analyze document structure", "genesis-structure", "analysis.Analyze", []string{"root", "id"}, []string{"provider", "model", "effort", "language", "ticket", "answer", "parallel", "validate_only"}},
		{"analyze.knowledge", "Propose knowledge", "genesis-knowledge", "analysis.Analyze", []string{"root", "id"}, []string{"provider", "model", "effort", "language", "ticket", "answer", "parallel", "validate_only"}},
		{"knowledge.review", "Review knowledge identities", "genesis-review", "analysis.ReviewKnowledge", []string{"root", "change"}, []string{"auto", "provider", "model", "effort", "language", "ticket", "answer", "override", "reason"}},
		{"knowledge.revise", "Revise proposed knowledge", "genesis-crosscheck", "analysis.ReviseChange", []string{"root", "change", "patch"}, []string{}},
		{"knowledge.accept", "Accept reviewed knowledge", "genesis-knowledge", "analysis.ReviewChange", []string{"root", "change"}, []string{"decisions"}},
		{"knowledge.crosscheck", "Cross-check all artifacts and documents", "genesis-crosscheck", "analysis.Crosscheck", []string{"root"}, []string{"plan", "auto", "reuse_from", "provider", "model", "effort", "language", "crosscheck", "group_size", "workers", "ticket", "answer"}},
		{"project.markdown", "Rebuild Markdown", "genesis-project", "analysis.Project", []string{"root", "id"}, []string{}},
		{"project.media", "Extract embedded images", "genesis-project", "genesis.ProjectMedia", []string{"root", "id"}, []string{}},
		{"analyze.media", "Match images to source text", "genesis-media", "analysis.Analyze", []string{"root", "id"}, []string{"provider", "model", "effort", "language", "ticket", "answer"}},
		{"project.knowledge", "Build knowledge projections", "genesis-project", "analysis.ProjectKnowledge", []string{"root"}, []string{"plan", "rebuild"}},
		{"search", "Find artifacts and topics", "genesis-navigate", "analysis.Navigate", []string{"root", "query"}, []string{"type", "limit", "offset"}},
		{"artifact", "Read an artifact and its assertions", "genesis-navigate", "analysis.Navigate", []string{"root", "id"}, []string{"limit", "offset"}},
		{"relations", "Explore linked artifacts", "genesis-navigate", "analysis.Navigate", []string{"root", "id"}, []string{"depth", "limit", "offset"}},
		{"timeline", "Read occurrences or reviewed event chronology", "genesis-navigate", "analysis.Navigate", []string{"root"}, []string{"id", "chronological", "from", "to", "limit", "offset"}},
		{"context", "Collect evidence within a token budget", "genesis-navigate", "analysis.Navigate", []string{"root", "query"}, []string{"type", "budget", "markdown"}},
		{"research", "Investigate a question with iterative evidence review", "genesis-research", "analysis.Research", []string{"root", "query"}, []string{"refine", "budget", "rounds", "provider", "model", "effort", "language", "ticket", "answer", "history"}},
		{"ask", "Answer a question with source citations", "genesis-ask", "analysis.Ask", []string{"root", "query"}, []string{"refine", "markdown", "hybrid", "hybrid_plan", "expected_sources", "budget", "provider", "model", "effort", "language", "ticket", "answer", "queries"}},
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

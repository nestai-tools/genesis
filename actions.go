package genesis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/nestai-tools/genesis/ai"
	"github.com/nestai-tools/genesis/analysis"
	"github.com/nestai-tools/genesis/instance"
	"github.com/nestai-tools/genesis/projection"
	"github.com/nestai-tools/genesis/projection/indexes"
)

// Input describes the arguments of a UI action listed in skills.Actions.
// Root is an explicit workspace path chosen by the trusted host.
type Input struct {
	Recovery      *analysis.RecoveryPolicy `json:"-"`
	FallbackModel string                   `json:"fallback_model,omitempty"`
	// Only trusted hosts may select local storage paths.
	InstanceStore instance.Store       `json:"-"`
	ProjectDir    string               `json:"-"`
	InstanceDir   string               `json:"-"`
	NoGit         bool                 `json:"-"`
	Refine        bool                 `json:"refine,omitempty"`
	Page          int                  `json:"page,omitempty"`
	Block         int                  `json:"block,omitempty"`
	Focus         string               `json:"focus,omitempty"`
	InstanceID    string               `json:"instance_id,omitempty"`
	Proposal      *analysis.Refinement `json:"proposal,omitempty"`
	// A read-only host may query available indexes but must not start Docker.
	SkipAutoStart      bool                              `json:"-"`
	Version            string                            `json:"version,omitempty"`
	Base               string                            `json:"base,omitempty"`
	Prompt             string                            `json:"prompt,omitempty"`
	Migrate            bool                              `json:"migrate,omitempty"`
	AllowAI            bool                              `json:"allow_ai,omitempty"`
	DisableAI          bool                              `json:"disable_ai,omitempty"`
	Commits            []string                          `json:"commits,omitempty"`
	Indexes            bool                              `json:"indexes,omitempty"`
	ValidationProgress func(string)                      `json:"-"`
	Until              string                            `json:"until,omitempty"`
	NoGraph            bool                              `json:"no_graph,omitempty"`
	AfterAnalysis      bool                              `json:"after_analysis,omitempty"`
	NextOnly           bool                              `json:"next_only,omitempty"`
	ReviewSeries       bool                              `json:"review_series,omitempty"`
	ExpectedStep       string                            `json:"expected_step,omitempty"`
	RetryRun           string                            `json:"retry_run,omitempty"`
	Profiles           []string                          `json:"profiles,omitempty"`
	Bundle             json.RawMessage                   `json:"bundle,omitempty"`
	SchemaDecision     string                            `json:"schema_decision,omitempty"`
	Move               bool                              `json:"move,omitempty"`
	Copy               bool                              `json:"copy,omitempty"`
	Apply              bool                              `json:"apply,omitempty"`
	Providers          map[string]analysis.StageProvider `json:"-"`
	DiscoveryFallback  bool                              `json:"discovery_fallback,omitempty"`
	Rounds             int                               `json:"rounds,omitempty"`
	History            []analysis.ResearchTurn           `json:"history,omitempty"`
	Reconcile          bool                              `json:"reconcile,omitempty"`
	Backend            string                            `json:"backend,omitempty"`
	IndexStatus        bool                              `json:"index_status,omitempty"`
	Disable            bool                              `json:"disable,omitempty"`
	Draft              bool                              `json:"draft,omitempty"`
	Markdown           bool                              `json:"markdown,omitempty"`
	Hybrid             bool                              `json:"hybrid,omitempty"`
	HybridPlan         *analysis.HybridPlan              `json:"hybrid_plan,omitempty"`
	ExpectedSources    string                            `json:"expected_sources,omitempty"`
	TeX                string                            `json:"tex,omitempty"`
	Patch              analysis.KnowledgePatch           `json:"patch,omitempty"`
	Root               string                            `json:"root,omitempty"`
	Directory          string                            `json:"directory,omitempty"`
	Name               string                            `json:"name,omitempty"`
	Path               string                            `json:"path,omitempty"`
	ID                 string                            `json:"id,omitempty"`
	Tags               []string                          `json:"tags,omitempty"`
	All                bool                              `json:"all,omitempty"`
	Revision           int                               `json:"revision,omitempty"`
	SHA256             string                            `json:"sha256,omitempty"`
	Part               string                            `json:"part,omitempty"`
	From               int                               `json:"from,omitempty"`
	To                 int                               `json:"to,omitempty"`
	analysis.Settings
	instance.Options
	Ticket           string            `json:"ticket,omitempty"`
	Answer           json.RawMessage   `json:"answer,omitempty"`
	Parallel         bool              `json:"parallel,omitempty"`
	ValidateOnly     bool              `json:"validate_only,omitempty"`
	Change           string            `json:"change,omitempty"`
	Decisions        map[string]string `json:"decisions,omitempty"`
	Auto             bool              `json:"auto,omitempty"`
	Override         map[string]string `json:"override,omitempty"`
	Reason           string            `json:"reason,omitempty"`
	Workers          int               `json:"workers,omitempty"`
	Reverify         string            `json:"reverify,omitempty"`
	KeepHardEffort   bool              `json:"-"`
	PreferLow        bool              `json:"prefer_low,omitempty"`
	AdaptiveEffort   bool              `json:"adaptive_effort,omitempty"`
	SkipVerifyLow    bool              `json:"skip_verify_low,omitempty"`
	SkipVerification bool              `json:"skip_verification,omitempty"`
	SmartGrouping    bool              `json:"smart_grouping,omitempty"`
	BatchSections    int               `json:"batch_sections,omitempty"`
	BatchBytes       int               `json:"batch_bytes,omitempty"`
	AdaptiveBatching bool              `json:"adaptive_batching,omitempty"`
	Query            string            `json:"query,omitempty"`
	Queries          []string          `json:"queries,omitempty"`
	Type             string            `json:"type,omitempty"`
	Chronological    bool              `json:"chronological,omitempty"`
	Depth            int               `json:"depth,omitempty"`
	Branches         int               `json:"branches,omitempty"`
	Kind             string            `json:"kind,omitempty"`
	Relation         string            `json:"relation,omitempty"`
	Document         string            `json:"document,omitempty"`
	Direction        string            `json:"direction,omitempty"`
	Quotes           bool              `json:"quotes,omitempty"`
	Limit            int               `json:"limit,omitempty"`
	Offset           int               `json:"offset,omitempty"`
	Budget           int               `json:"budget,omitempty"`
	Plan             bool              `json:"plan,omitempty"`
	Rebuild          bool              `json:"rebuild,omitempty"`
}

func (in Input) GraphOptions() indexes.GraphOptions {
	return indexes.GraphOptions{Query: in.Query, Depth: in.Depth, Limit: in.Limit, Branches: in.Branches,
		Kind: in.Kind, Relation: in.Relation, Document: in.Document, Direction: in.Direction}
}

// Invoke maps a catalog ID to the same functions used by the CLI.
// For analyze.* a nil callback exchanges one task with the calling agent.
// No separate model process is started unless the host supplies ai.Local.
func Invoke(ctx context.Context, action string, in Input, generate analysis.Generate) (any, error) {
	if action != "process" && in.Provider == "api" && ai.IsNanoModel(in.Model) && (in.Effort == "" || in.Effort == "default" || in.AdaptiveEffort) {
		ctx = analysis.WithTaskPlanning(ctx, in.Model)
	}
	if action != "add" && !in.SkipAutoStart {
		if err := ensureServices(ctx, action, in); err != nil {
			return nil, err
		}
	}
	result, err := invoke(ctx, action, in, generate)
	if r, ok := result.(analysis.RefineResult); ok && r.Published > 0 {
		// Earlier batches may have committed even if a later call failed.
		return result, errors.Join(err, analysis.RefreshRecipes(ctx, in.Root))
	}
	if err != nil {
		return result, err
	}
	// Update declared file projections independently of optional search services.
	var refresh bool
	switch r := result.(type) {
	case analysis.Review:
		refresh = r.Status == "accepted" && (action == "knowledge.accept" || in.Auto || len(in.Override) > 0)
	case analysis.DiscoveryResult:
		refresh = r.Status == "complete"
	case analysis.SynthesisResult:
		refresh = r.Status == "complete"
	}
	if refresh {
		err = analysis.RefreshRecipes(ctx, in.Root)
	}
	return result, err
}

func invoke(ctx context.Context, action string, in Input, generate analysis.Generate) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if action == "source.page" {
		return analysis.SourcePage(ctx, in.Root, in.ID, in.Page)
	}
	if sub, ok := strings.CutPrefix(action, "refine."); ok {
		opt := analysis.RefineOptions{Settings: in.Settings, ID: in.ID, Document: in.Document, Block: in.Block, Focus: in.Focus, Reason: in.Reason, Mode: in.Mode, Proposal: in.Proposal, Budget: in.Budget, Limit: in.Limit, Ticket: in.Ticket, Answer: in.Answer, Reviewer: in.Providers["refine.review"]}
		if in.InstanceID != "" || in.Path != "" {
			if sub != "discover" || in.Focus != "" || in.Document != "" || in.Block != 0 {
				return nil, fmt.Errorf("instance discovery requires only instance_id and path")
			}
			var err error
			opt.Focus, opt.ExpectedSnapshot, err = (instance.Engine{Root: in.Root, Store: in.InstanceStore, ProjectDir: in.ProjectDir}).RefinementFocus(ctx, in.InstanceID, in.Path)
			if err != nil {
				return nil, err
			}
		}
		return analysis.Refine(ctx, in.Root, sub, opt, generate)
	}
	if sub, ok := strings.CutPrefix(action, "instance."); ok {
		engine := instance.Engine{Root: in.Root, Store: in.InstanceStore, ProjectDir: in.ProjectDir, Generate: generate}
		if in.InstanceDir != "" {
			engine.Store = instance.Directory{Root: in.InstanceDir, NoGit: in.NoGit}
		} else if in.NoGit && engine.Store == nil {
			engine.Store = instance.Local{Root: in.Root, NoGit: true}
		}
		return engine.Run(ctx, sub, instance.Request{
			Options: in.Options, Query: in.Query, TargetType: in.Type, ID: in.ID, Name: in.Name, Path: in.Path,
			Revision: in.Revision, Budget: in.Budget, Limit: in.Limit, Offset: in.Offset,
			Ticket: in.Ticket, Answer: in.Answer, Apply: in.Apply, Language: in.Language,
		})
	}
	switch action {
	case "project.list":
		return analysis.ListProjections(in.Root)
	case "project.registry":
		return analysis.ProjectionRegistry(in.Root)
	case "project.export":
		return analysis.ExportProjection(in.Root, in.Name)
	case "project.use", "project.import":
		opts := analysis.InstallOptions{Plan: in.Plan, Migrate: in.Migrate, AllowAI: in.AllowAI, DisableAI: in.DisableAI}
		if action == "project.import" {
			return analysis.ImportProjection(in.Root, in.Bundle, opts)
		}
		return analysis.UseProjection(in.Root, in.Name, opts)
	case "project.design", "project.review", "project.enhance":
		return analysis.ProjectionAI(ctx, in.Root, strings.TrimPrefix(action, "project."), analysis.DesignerOptions{WorkflowOptions: analysis.WorkflowOptions{Settings: in.Settings, Workers: in.Workers, Ticket: in.Ticket, Answer: in.Answer}, Name: in.Name, Version: in.Version, Prompt: in.Prompt, Profiles: in.Profiles, Auto: in.Auto, Apply: in.Apply, Base: in.Base}, generate)
	case "project.build":
		return analysis.BuildNamedProjection(ctx, in.Root, projection.Options{Target: in.Name, Workers: in.Workers, Plan: in.Plan, Rebuild: in.Rebuild}, in.Backend, in.Settings, generate)
	case "project.status":
		return analysis.ProjectionStatus(in.Root, in.Name)
	case "project.read":
		return analysis.ReadProjection(ctx, in.Root, in.Name, in.Path, in.Query, in.Limit)
	case "project.validate":
		return analysis.ValidateProjections(ctx, in.Root, analysis.ValidateOptions{Commits: in.Commits, Indexes: in.Indexes, Queries: in.Queries, Limit: in.Limit, Progress: in.ValidationProgress})
	case "project.indexes":
		return analysis.ProjectIndexes(ctx, in.Root, analysis.IndexOptions{Backend: in.Backend, Rebuild: in.Rebuild, Status: in.IndexStatus, Disable: in.Disable, AfterAnalysis: in.AfterAnalysis, ExpectedSources: in.ExpectedSources})
	case "project.sqlite":
		if in.IndexStatus && in.Rebuild {
			return nil, fmt.Errorf("choose either status or rebuild")
		}
		if in.IndexStatus {
			return analysis.SQLiteState(ctx, in.Root)
		}
		return analysis.ProjectSQLite(ctx, in.Root, in.Rebuild)
	case "rg":
		return analysis.FindMarkdown(ctx, in.Root, in.Query, in.Backend, in.Limit)
	case "outline":
		return analysis.MarkdownOutline(ctx, in.Root, in.Path)
	case "retrieve":
		if in.Markdown {
			return analysis.RetrieveMarkdown(ctx, in.Root, in.Query, in.Limit)
		}
		return analysis.Retrieve(ctx, in.Root, in.Query, in.Limit, in.Draft)
	case "graph":
		return analysis.ExploreGraph(ctx, in.Root, in.GraphOptions(), in.Quotes)
	case "status":
		return analysis.Status(ctx, in.Root)
	case "plan":
		return analysis.Plan(ctx, in.Root, analysis.PlanOptions{Until: in.Until, Reconcile: in.Reconcile, VerifyKnowledge: in.Plan && !in.SkipVerification})
	case "process", "knowledge.delta", "knowledge.discover", "knowledge.structural-discovery", "knowledge.temporal", "knowledge.temporal-discovery", "knowledge.reconcile":
		opt := analysis.WorkflowOptions{Settings: in.Settings, Workers: in.Workers, Ticket: in.Ticket, Answer: in.Answer}
		if in.DiscoveryFallback {
			if (action != "process" && action != "knowledge.discover") || generate == nil || len(in.Override) > 0 {
				return nil, fmt.Errorf("discovery fallback requires provider mode")
			}
			primary := in.Settings
			if stage, ok := in.Providers["knowledge.discover"]; ok && action == "process" {
				primary = stage.Settings
			}
			fb, ok := in.Providers["knowledge.discover.fallback"]
			if !ok {
				fb, ok = in.Providers["knowledge.verify"]
			}
			if !ok || fb.Generate == nil || fb.Settings.Model == primary.Model || fb.Settings.Provider != primary.Provider || fb.Settings.Language != primary.Language {
				return nil, fmt.Errorf("discovery fallback requires a distinct knowledge.verify model with the same provider and language")
			}
			opt.DiscoveryFallback = &fb
		}
		if action == "knowledge.structural-discovery" {
			return analysis.StructuralDiscovery(ctx, in.Root, analysis.SynthesisOptions{WorkflowOptions: opt, Override: in.Override, Reason: in.Reason, Plan: in.Plan}, generate)
		}
		if action == "knowledge.temporal-discovery" {
			return analysis.TemporalDiscovery(ctx, in.Root, analysis.SynthesisOptions{WorkflowOptions: opt, Override: in.Override, Reason: in.Reason, Plan: in.Plan, RetryRun: in.RetryRun}, generate)
		}
		if action == "knowledge.temporal" || action == "knowledge.reconcile" {
			options := analysis.SynthesisOptions{WorkflowOptions: opt, Override: in.Override, Reason: in.Reason}
			if action == "knowledge.temporal" {
				return analysis.Temporal(ctx, in.Root, options, generate)
			}
			return analysis.Reconcile(ctx, in.Root, options, generate)
		}
		if action == "knowledge.discover" {
			return analysis.Discover(ctx, in.Root, analysis.DiscoveryOptions{WorkflowOptions: opt, Plan: in.Plan, Override: in.Override, Reason: in.Reason}, generate)
		}
		if action == "knowledge.delta" {
			return analysis.KnowledgeDelta(ctx, in.Root, analysis.DeltaOptions{WorkflowOptions: opt, ID: in.ID, From: in.From, To: in.To}, generate)
		}
		return analysis.Process(ctx, in.Root, analysis.ProcessOptions{Recovery: in.Recovery, Until: in.Until, NextOnly: in.NextOnly, ReviewSeries: in.ReviewSeries, ExpectedStep: in.ExpectedStep, Providers: in.Providers, WorkflowOptions: opt, Reconcile: in.Reconcile, Parallel: in.Parallel,
			NoGraph: in.NoGraph, Reverify: in.Reverify, VerifyKnowledge: generate != nil && !in.SkipVerification && in.Providers["knowledge.verify"].Generate != nil, PreferLow: in.PreferLow, KeepHardEffort: in.KeepHardEffort, SmartGrouping: in.SmartGrouping, AnswerBudget: ai.AnswerTokenBudget, BatchSections: in.BatchSections, BatchBytes: in.BatchBytes, AdaptiveBatching: in.AdaptiveBatching}, generate)
	case "schema.show", "schema.export":
		r, err := analysis.ShowSchema(in.Root)
		if action == "schema.export" && err == nil {
			if r.Version == 0 {
				return nil, fmt.Errorf("enable a profile before export")
			}
			return r.State.Active, nil
		}
		return r, err
	case "schema.use":
		result, err := analysis.ConfigureSchema(ctx, in.Root, in.Profiles, nil)
		if err == nil {
			err = analysis.InstallProfileProjections(in.Root, in.Profiles)
		}
		return result, err
	case "schema.import":
		return analysis.ConfigureSchema(ctx, in.Root, nil, in.Bundle)
	case "schema.override":
		return analysis.CorrectSchema(ctx, in.Root, in.Change, in.SchemaDecision, in.Reason)
	case "schema.discover", "schema.review", "schema.enrich":
		return analysis.RunSchema(ctx, in.Root, action, analysis.WorkflowOptions{Settings: in.Settings, Workers: in.Workers, Ticket: in.Ticket, Answer: in.Answer}, generate)
	case "init":
		if err := analysis.ValidateProfiles(in.Profiles); err != nil {
			return nil, err
		}
		entry, err := Init(in.Directory, in.Name)
		if err == nil && len(in.Profiles) > 0 {
			_, err = analysis.ConfigureSchema(ctx, entry.Path, in.Profiles, nil)
			if err == nil {
				err = analysis.InstallProfileProjections(entry.Path, in.Profiles)
			}
		}
		return entry, err
	case "add":
		return AddWithTeX(in.Root, in.Path, in.ID, in.Tags, in.TeX)
	case "history":
		return History(in.Root, in.ID)
	case "show":
		return Show(in.Root, in.ID, in.Revision, in.SHA256, in.Part)
	case "diff":
		return Diff(in.Root, in.ID, in.From, in.To)
	case "list.documents":
		return List(in.Root, in.Tags)
	case "list.workspaces":
		return ListRegistered(in.All)
	case "workspace.register":
		return RegisterWithOptions(in.Directory, in.Name, RegisterOptions{Move: in.Move, Copy: in.Copy})
	case "gc":
		return GC(ctx, in.Apply)
	case "workspace.unregister":
		if err := Unregister(in.Name); err != nil {
			return nil, err
		}
		return map[string]string{"name": in.Name, "status": "unregistered"}, nil
	case "ai.models":
		var defaults analysis.Settings
		if in.Root != "" {
			var err error
			defaults, err = analysis.Defaults(in.Root)
			if err != nil {
				return nil, err
			}
		}
		return ai.LoadModels(in.Root, defaults)
	case "ai.status":
		return ai.Status(ctx, in.Provider)
	case "ai.test":
		if err := ai.Test(ctx, in.Settings); err != nil {
			return nil, err
		}
		return map[string]string{"provider": in.Provider, "status": "ok"}, nil
	case "analyze.structure", "analyze.knowledge", "analyze.media":
		if in.Root == "" {
			return nil, fmt.Errorf("%s requires root", action)
		}
		if in.Language == "" {
			defaults, err := analysis.Defaults(in.Root)
			if err != nil {
				return nil, err
			}
			in.Language = defaults.Language
		}
		if generate != nil && in.Provider == "" {
			in.Provider = "host"
		}
		options := analysis.Options{
			Settings: in.Settings, ID: in.ID, Stage: strings.TrimPrefix(action, "analyze."),
			Ticket: in.Ticket, Answer: in.Answer, Parallel: in.Parallel, ValidateOnly: in.ValidateOnly,
		}
		return analysis.Analyze(ctx, in.Root, options, generate)
	case "knowledge.revise":
		return analysis.ReviseChange(ctx, in.Root, in.Change, in.Patch)
	case "knowledge.review":
		return analysis.ReviewKnowledge(ctx, in.Root, in.Change, analysis.ReviewOptions{Settings: in.Settings, Auto: in.Auto, Override: in.Override, Reason: in.Reason, Ticket: in.Ticket, Answer: in.Answer}, generate)
	case "knowledge.accept":
		return analysis.ReviewChange(ctx, in.Root, in.Change, true, in.Decisions)
	case "project.markdown":
		return analysis.Project(in.Root, in.ID)
	case "project.media":
		return ProjectMedia(in.Root, in.ID)
	case "project.knowledge":
		return analysis.ProjectKnowledge(ctx, in.Root, in.Plan, in.Rebuild)
	case "research":
		return analysis.Research(ctx, in.Root, analysis.ResearchOptions{Refine: in.Refine, Settings: in.Settings, Query: in.Query, Budget: in.Budget, Rounds: in.Rounds, Ticket: in.Ticket, Answer: in.Answer, History: in.History}, generate)
	case "ask":
		return analysis.Ask(ctx, in.Root, analysis.AskOptions{Hybrid: in.Hybrid, HybridPlan: in.HybridPlan, Markdown: in.Markdown, ExpectedSources: in.ExpectedSources, Refine: in.Refine, Settings: in.Settings, Query: in.Query, Budget: in.Budget, Queries: in.Queries, Ticket: in.Ticket, Answer: in.Answer}, generate)
	case "search", "artifact", "relations", "timeline", "context":
		return analysis.Navigate(ctx, in.Root, action, analysis.NavigationOptions{Markdown: in.Markdown, Chronological: in.Chronological, From: in.From, To: in.To, Query: in.Query, ID: in.ID, Type: in.Type, Depth: in.Depth, Limit: in.Limit, Offset: in.Offset, Budget: in.Budget})
	default:
		return nil, fmt.Errorf("unknown Genesis action %q", action)
	}
}

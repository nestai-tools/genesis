package genesis

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nestai-tools/genesis/ai"
	"github.com/nestai-tools/genesis/analysis"
)

// Input describes the arguments of a UI action listed in skills.Actions.
// Root is an explicit workspace path chosen by the trusted host.
type Input struct {
	Patch     analysis.KnowledgePatch `json:"patch,omitempty"`
	Root      string                  `json:"root,omitempty"`
	Directory string                  `json:"directory,omitempty"`
	Name      string                  `json:"name,omitempty"`
	Path      string                  `json:"path,omitempty"`
	ID        string                  `json:"id,omitempty"`
	Tags      []string                `json:"tags,omitempty"`
	All       bool                    `json:"all,omitempty"`
	Revision  int                     `json:"revision,omitempty"`
	SHA256    string                  `json:"sha256,omitempty"`
	Part      string                  `json:"part,omitempty"`
	From      int                     `json:"from,omitempty"`
	To        int                     `json:"to,omitempty"`
	analysis.Settings
	Ticket       string            `json:"ticket,omitempty"`
	Answer       json.RawMessage   `json:"answer,omitempty"`
	Parallel     bool              `json:"parallel,omitempty"`
	ValidateOnly bool              `json:"validate_only,omitempty"`
	Change       string            `json:"change,omitempty"`
	Decisions    map[string]string `json:"decisions,omitempty"`
	Auto         bool              `json:"auto,omitempty"`
	Override     map[string]string `json:"override,omitempty"`
	Reason       string            `json:"reason,omitempty"`
	GroupSize    int               `json:"group_size,omitempty"`
	Workers      int               `json:"workers,omitempty"`
	Query        string            `json:"query,omitempty"`
	Queries      []string          `json:"queries,omitempty"`
	Type         string            `json:"type,omitempty"`
	Depth        int               `json:"depth,omitempty"`
	Limit        int               `json:"limit,omitempty"`
	Offset       int               `json:"offset,omitempty"`
	Budget       int               `json:"budget,omitempty"`
	Plan         bool              `json:"plan,omitempty"`
	Rebuild      bool              `json:"rebuild,omitempty"`
}

// Invoke maps a catalog ID to the same functions used by the CLI.
// For analyze.* a nil callback exchanges one task with the calling agent.
// No separate model process is started unless the host supplies ai.Local.
func Invoke(ctx context.Context, action string, in Input, generate analysis.Generate) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch action {
	case "init":
		return Init(in.Directory, in.Name)
	case "add":
		return Add(in.Root, in.Path, in.ID, in.Tags)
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
		return Register(in.Directory, in.Name)
	case "workspace.unregister":
		if err := Unregister(in.Name); err != nil {
			return nil, err
		}
		return map[string]string{"name": in.Name, "status": "unregistered"}, nil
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
	case "knowledge.crosscheck":
		return analysis.Crosscheck(ctx, in.Root, analysis.CheckOptions{GroupSize: in.GroupSize, Workers: in.Workers, Ticket: in.Ticket, Answer: in.Answer})
	case "project.markdown":
		return analysis.Project(in.Root, in.ID)
	case "project.media":
		return ProjectMedia(in.Root, in.ID)
	case "project.knowledge":
		return analysis.ProjectKnowledge(ctx, in.Root, in.Plan, in.Rebuild)
	case "ask":
		return analysis.Ask(ctx, in.Root, analysis.AskOptions{Settings: in.Settings, Query: in.Query, Budget: in.Budget, Queries: in.Queries, Ticket: in.Ticket, Answer: in.Answer}, generate)
	case "search", "artifact", "relations", "timeline", "context":
		return analysis.Navigate(ctx, in.Root, action, analysis.NavigationOptions{Query: in.Query, ID: in.ID, Type: in.Type, Depth: in.Depth, Limit: in.Limit, Offset: in.Offset, Budget: in.Budget})
	default:
		return nil, fmt.Errorf("unknown Genesis action %q", action)
	}
}

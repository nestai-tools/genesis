// Package watchui implements the read-only Genesis watch catalog for A2UI 1.0.
// The host owns the data and leaf components. An agent can compose the dashboard.
package watchui

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/analysis"
)

const (
	version   = "1.0"
	surfaceID = "genesis-watch"
	catalogID = "urn:genesis:watch:1"
)

type Binding struct {
	Path string `json:"@path"`
}

type Component struct {
	ID        string   `json:"id"`
	Kind      string   `json:"component"`
	Children  []string `json:"children,omitempty"`
	Highlight *Binding `json:"highlight,omitempty"`
	Density   string   `json:"density,omitempty"`
	Data      *Binding `json:"data,omitempty"`
}

type CreateSurface struct {
	SurfaceID  string      `json:"surfaceId"`
	CatalogID  string      `json:"catalogId"`
	Components []Component `json:"components"`
	DataModel  Data        `json:"dataModel"`
}
type UpdateComponents struct {
	SurfaceID  string      `json:"surfaceId"`
	Components []Component `json:"components"`
}
type UpdateDataModel struct {
	SurfaceID string `json:"surfaceId"`
	Path      string `json:"path"`
	Value     Data   `json:"value"`
}
type DeleteSurface struct {
	SurfaceID string `json:"surfaceId"`
}
type Message struct {
	Version string            `json:"version"`
	Create  *CreateSurface    `json:"createSurface,omitempty"`
	Layout  *UpdateComponents `json:"updateComponents,omitempty"`
	Data    *UpdateDataModel  `json:"updateDataModel,omitempty"`
	Delete  *DeleteSurface    `json:"deleteSurface,omitempty"`
}

type Totals struct {
	Done   int `json:"validated"`
	Total  int `json:"total"`
	Reused int `json:"reused"`
	Drafts int `json:"drafts"`
}
type Event struct {
	Time time.Time `json:"time"`
	Text string    `json:"text"`
}
type Data struct {
	State    analysis.WorkspaceStatus `json:"state"`
	Batches  Totals                   `json:"batches"`
	Timing   Timing                   `json:"timing,omitzero"`
	Metrics  map[string]string        `json:"metrics"`
	Activity []Event                  `json:"activity"`
}

func BatchPlanSummary(p *analysis.Progress) string {
	planned, batches := p.BatchPlanCounts()
	unit := "batches"
	if batches == 1 {
		unit = "batch"
	}
	return fmt.Sprintf("%d/%d documents · %d %s", planned, len(p.Tasks), batches, unit)
}

func totals(p *analysis.Progress) Totals {
	var t Totals
	if p == nil {
		return t
	}
	known := true
	for _, task := range p.Tasks {
		if task.Total <= 0 {
			known = false
		}
		t.Done += task.Done
		t.Total += task.Total
		t.Reused += task.Reused
		if !task.Finished {
			t.Drafts += task.Sections
		}
	}
	if !known || p.MergeReview() != nil {
		t.Total = 0
	}
	return t
}

// A finished run can outlive the work it tracked. Keep the saved progress
// for the batch view, but leave active runs and problems in the foreground.
func workspaceReady(s analysis.WorkspaceStatus) bool {
	if s.Status != "ready" || s.Pending != 0 || s.Next != nil {
		return false
	}
	return s.Progress == nil || s.Progress.Phase == "complete" || s.Progress.Phase == "stopped"
}

func dashboardProgress(s analysis.WorkspaceStatus) *analysis.Progress {
	if workspaceReady(s) {
		return nil
	}
	return s.Progress
}

func newData(s analysis.WorkspaceStatus, prev Data, now time.Time) Data {
	p, old := dashboardProgress(s), dashboardProgress(prev.State)
	t := totals(p)
	remaining := "Batch total pending"
	if workspaceReady(s) {
		remaining = "0 batches left"
	} else if p != nil && p.PlanningBatches {
		planned, _ := p.BatchPlanCounts()
		left := len(p.Tasks) - planned
		remaining = fmt.Sprintf("%d documents to plan", left)
		if left == 1 {
			remaining = "1 document to plan"
		}
	} else if x := p.IndexBuild(); x != nil {
		remaining = IndexPhase(x.Phase)
	} else if task := p.MergeReview(); task != nil {
		remaining = "Merge checks"
		if task.Review.Resolved > 0 {
			remaining = fmt.Sprintf("%d candidates left", task.Review.Candidates-task.Review.Resolved)
		}
	} else if t.Total > 0 {
		remaining = fmt.Sprintf("%d batches left", max(0, t.Total-t.Done))
	}
	metrics := map[string]string{
		"remaining": remaining,
		"drafts":    fmt.Sprintf("%d draft sections", t.Drafts),
		"reused":    fmt.Sprintf("%d reused batches", t.Reused),
		"pending":   fmt.Sprintf("%d pending steps", s.Pending),
		"evidence":  fmt.Sprintf("%d current evidence items", s.ActiveEvidence),
		"findings":  fmt.Sprintf("%d check findings", s.Findings),
	}
	var text string
	switch {
	case p != nil && (old == nil || p.Stage != old.Stage || p.RunID != old.RunID || p.Phase != old.Phase):
		text = p.Stage + " · " + p.Phase
	case p.IndexBuild() != nil && (old.IndexBuild() == nil || old.IndexBuild().Phase != p.IndexBuild().Phase):
		text = progressStage(p)
	case p.MergeReview() != nil && (old.MergeReview() == nil || t.Done > prev.Batches.Done):
		text = fmt.Sprintf("Merge checks · %d rechecked", p.MergeReview().Rechecked())
	case p != nil && t.Done > prev.Batches.Done:
		text = fmt.Sprintf("+%d validated · %d batches", t.Done-prev.Batches.Done, t.Done)
	case p != nil && p.Stage == "analyze.knowledge" && s.Extracted.Artifacts > prev.State.Extracted.Artifacts:
		text = fmt.Sprintf("+%d extracted artifacts", s.Extracted.Artifacts-prev.State.Extracted.Artifacts)
	case prev.Activity == nil || s.Status != prev.State.Status || s.Pending != prev.State.Pending || (workspaceReady(s) && old != nil):
		text = fmt.Sprintf("Workspace %s · %d pending steps", s.Status, s.Pending)
	case p == nil && old != nil:
		text = "No process data"
	}
	history := prev.Activity
	if text != "" {
		history = append([]Event{{now, text}}, history[:min(len(history), 5)]...)
	}
	return Data{State: s, Batches: t, Timing: stageTiming(p, t, prev, now), Metrics: metrics, Activity: history}
}

var panels = []Component{
	{ID: "progress", Kind: "Progress", Data: &Binding{"/batches"}},
	{ID: "documents", Kind: "Documents", Data: &Binding{"/state/documents"}},
	{ID: "knowledge", Kind: "Knowledge", Data: &Binding{"/state"}},
	{ID: "queue", Kind: "Queue", Data: &Binding{"/state"}},
	{ID: "activity", Kind: "Activity", Data: &Binding{"/activity"}},
}

func defaultRoot() Component {
	return Component{ID: "root", Kind: "Dashboard", Density: "normal", Highlight: &Binding{"/metrics/pending"}, Children: []string{"progress", "knowledge", "documents", "queue", "activity"}}
}

// Surface holds a single catalog instance. The same messages drive the TUI
// and the JSON Lines transport, without depending on terminal dimensions.
type Surface struct {
	Root Component
	Data Data
}

func (s Surface) Snapshot(state analysis.WorkspaceStatus, now time.Time) Message {
	data := newData(state, s.Data, now)
	if s.Root.ID == "" {
		return Message{Version: version, Create: &CreateSurface{surfaceID, catalogID, append([]Component{defaultRoot()}, panels...), data}}
	}
	return Message{Version: version, Data: &UpdateDataModel{surfaceID, "/", data}}
}

func Local() Message {
	return Message{Version: version, Layout: &UpdateComponents{surfaceID, []Component{defaultRoot()}}}
}

func Close() Message { return Message{Version: version, Delete: &DeleteSurface{surfaceID}} }

func (s *Surface) Highlight() string {
	return s.Data.Metrics[strings.TrimPrefix(s.Root.Highlight.Path, "/metrics/")]
}

// The host supplies the catalog and data. Agent replies go through Compose
// and are restricted to replacing the dashboard component.
func (s *Surface) Apply(m Message) error {
	bad := fmt.Errorf("invalid watch layout")
	if m.Version != version {
		return bad
	}
	if c := m.Create; c != nil {
		if s.Root.ID != "" || m.Layout != nil || m.Delete != nil || m.Data != nil || c.SurfaceID != surfaceID || c.CatalogID != catalogID || len(c.Components) == 0 || !reflect.DeepEqual(c.Components[1:], panels) {
			return bad
		}
		next := Surface{Data: c.DataModel}
		if err := next.setRoot(c.Components[0]); err != nil {
			return err
		}
		*s = next
		return nil
	}
	if s.Root.ID == "" {
		return bad
	}
	if d := m.Delete; d != nil {
		if m.Layout != nil || m.Data != nil || d.SurfaceID != surfaceID {
			return bad
		}
		*s = Surface{}
		return nil
	}
	if d := m.Data; d != nil {
		if m.Layout != nil || d.SurfaceID != surfaceID || d.Path != "/" {
			return bad
		}
		s.Data = d.Value
		return nil
	}
	if m.Layout == nil || m.Layout.SurfaceID != surfaceID || len(m.Layout.Components) != 1 {
		return bad
	}
	return s.setRoot(m.Layout.Components[0])
}

func (s *Surface) setRoot(root Component) error {
	bad := fmt.Errorf("invalid watch dashboard")
	if root.Kind != "Dashboard" || root.ID != "root" || root.Data != nil || root.Highlight == nil || !strings.HasPrefix(root.Highlight.Path, "/metrics/") || s.Data.Metrics[strings.TrimPrefix(root.Highlight.Path, "/metrics/")] == "" || root.Density != "normal" && root.Density != "compact" {
		return bad
	}
	if len(root.Children) < 2 || len(root.Children) > len(panels) || root.Children[0] != "progress" {
		return bad
	}
	for i, id := range root.Children {
		if slices.Contains(root.Children[:i], id) || !slices.ContainsFunc(panels, func(c Component) bool { return c.ID == id }) {
			return bad
		}
	}
	s.Root = root
	return nil
}

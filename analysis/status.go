package analysis

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
	"time"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
)

type DocumentStatus struct {
	ID                string   `json:"id"`
	Revision          int      `json:"revision"`
	SHA               string   `json:"source_sha256"`
	Tags              []string `json:"tags"`
	Blocks            int      `json:"blocks"`
	Sections          int      `json:"sections"`
	StructureSHA      string   `json:"structure_sha256,omitempty"`
	Markdown          bool     `json:"markdown"`
	Extracted         Counts   `json:"extracted"`
	KnowledgeRevision int      `json:"knowledge_revision"`
	Changes           []string `json:"pending_changes,omitempty"`
	Delta             string   `json:"delta,omitempty"`
	Status            string   `json:"status"`
}
type WorkspaceStatus struct {
	PlanAt                             time.Time        `json:"plan_at,omitzero"`
	Until                              string           `json:"until,omitempty"`
	SchemaGlobalPending                bool             `json:"schema_global_pending,omitempty"`
	SchemaVersion                      int              `json:"schema_version,omitempty"`
	SchemaSHA                          string           `json:"schema_sha256,omitempty"`
	SchemaPending                      int              `json:"schema_pending,omitempty"`
	SchemaTypes                        int              `json:"schema_types,omitempty"`
	SchemaSizeWarning                  *SchemaSizeStats `json:"schema_size_warning,omitempty"`
	Workspace                          string           `json:"workspace"`
	WorkspaceID                        string           `json:"workspace_id,omitempty"`
	InstanceID                         string           `json:"instance_id,omitempty"`
	IndexSpace                         string           `json:"index_space,omitempty"`
	Status                             string           `json:"status"`
	Documents                          []DocumentStatus `json:"documents"`
	Extracted                          Counts           `json:"extracted"`
	Counts                             Counts           `json:"counts"`
	ActiveEvidence                     int              `json:"active_evidence"`
	Skipped                            int              `json:"skipped"`
	Stale                              []string         `json:"stale_changes,omitempty"`
	CrosscheckMode                     string           `json:"crosscheck_mode,omitempty"`
	ReconcileEnabled                   bool             `json:"reconcile_enabled"`
	IndexPhase                         string           `json:"index_phase,omitempty"`
	IndexBackend                       string           `json:"index_backend,omitempty"`
	Crosscheck                         string           `json:"crosscheck,omitempty"`
	Temporal                           string           `json:"temporal,omitempty"`
	StructuralDiscovery                string           `json:"structural_discovery,omitempty"`
	StructuralFindings                 map[string]int   `json:"structural_findings,omitempty"`
	TemporalDiscovery                  string           `json:"temporal_discovery,omitempty"`
	TemporalFindings                   map[string]int   `json:"temporal_findings,omitempty"`
	Events                             int              `json:"events"`
	TimeLinks                          int              `json:"temporal_links"`
	TemporalAmbiguous                  int              `json:"temporal_ambiguous"`
	Reconcile                          string           `json:"reconcile,omitempty"`
	Comparisons                        int              `json:"comparisons"`
	Conflicts                          int              `json:"conflicts"`
	Unresolved                         int              `json:"unresolved"`
	DiscoveryComparisons               int              `json:"discovery_comparisons,omitempty"`
	DiscoveryGroups                    int              `json:"discovery_groups,omitempty"`
	Hierarchy                          *HierarchyAudit  `json:"hierarchy,omitempty"`
	Discovery                          string           `json:"discovery,omitempty"`
	Inferred                           int              `json:"inferred"`
	AmbiguousRelations                 int              `json:"ambiguous_relations"`
	Findings                           int              `json:"findings"`
	Projections                        *projection.Plan `json:"projections,omitempty"`
	Pending                            int              `json:"pending_steps"`
	ReviewCount                        int              `json:"next_review_count,omitempty"`
	Next                               *Step            `json:"next,omitempty"`
	Queue                              []string         `json:"queue,omitempty"`
	Progress                           *Progress        `json:"progress,omitempty"`
	structureBatches, knowledgeBatches int
}
type inventory struct {
	WorkspaceStatus
	scanned         map[string]string // document -> schema fingerprint for complete structure scans
	indexView       *View
	discoveryTokens int
	synthesisSteps  []Step
	graph           delta
	receipts        map[string]DecisionLog
	current         map[string]*DocumentStatus
	editions        map[string]map[int]string // document -> accepted revision -> source SHA
	pending         map[string]delta
	text            map[string]string
}

func inspect(ctx context.Context, root string, fn func(*os.Root, *workspace.RevisionLock, *inventory) error) error {
	return inspectLocked(ctx, root, func(dir *os.Root, lock *workspace.RevisionLock) error {
		inv, err := readInventory(ctx, dir)
		if err != nil {
			return err
		}
		return fn(dir, lock, inv)
	})
}

func inspectLocked(ctx context.Context, root string, fn func(*os.Root, *workspace.RevisionLock) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := workspace.Check(root); err != nil {
		return err
	}
	lock, err := workspace.LockKnowledge(root)
	if err != nil {
		return err
	}
	defer lock.Close()
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	return fn(dir, lock)
}

func readInventory(ctx context.Context, dir *os.Root) (*inventory, error) {
	docs, err := workspace.List(dir.Name(), nil)
	if err != nil {
		return nil, err
	}
	g, err := catalog(dir)
	if err != nil {
		return nil, err
	}
	var config struct{ Workspace struct{ Name string } }
	raw, err := wire.Read(dir, "genesis.init.json")
	if err != nil {
		return nil, err
	}
	if err = wire.Decode(raw, &config); err != nil {
		return nil, err
	}
	inv := &inventory{graph: g, current: map[string]*DocumentStatus{}, editions: map[string]map[int]string{}, pending: map[string]delta{}, text: map[string]string{}}
	inv.receipts = make(map[string]DecisionLog)
	inv.Workspace = config.Workspace.Name
	binding, err := workspace.IndexBinding(dir.Name())
	if err != nil {
		return nil, err
	}
	inv.WorkspaceID, inv.InstanceID, inv.IndexSpace = binding.WorkspaceID, binding.InstanceID, binding.Space
	inv.Counts = g.counts()
	inv.Documents = make([]DocumentStatus, len(docs))
	for i, doc := range docs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s, err := openInput(dir.Name(), doc.ID, true)
		if err != nil {
			return nil, err
		}
		d := &inv.Documents[i]
		*d = DocumentStatus{ID: doc.ID, Revision: s.rev.Number, SHA: s.rev.SHA256, Tags: doc.Tags, Blocks: len(s.blocks)}
		inv.current[d.ID] = d
		var b strings.Builder
		for _, f := range s.fragments {
			b.WriteString(f.Text)
			b.WriteByte('\n')
		}
		inv.text[d.ID] = b.String()
		st, v, err := s.readStructure()
		s.dir.Close()
		if err == nil {
			inv.structureBatches += len(st.Run.Batches)
			inv.knowledgeBatches += s.sequentialBatches(st.Sections)
			covered := 0
			for _, scan := range st.Scans {
				covered += scan.Last - scan.First + 1
			}
			if covered > 0 && covered == len(st.Blocks) {
				if inv.scanned == nil {
					inv.scanned = map[string]string{}
				}
				inv.scanned[d.ID] = st.Run.DomainSHA
			}
			d.StructureSHA = v.StructureSHA
			d.Sections = v.Sections
			d.Markdown, err = checkMarkdown(dir, d)
			if err != nil {
				return nil, err
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s: %w", d.ID, err)
		}
	}
	paths, err := wire.Glob(dir, "knowledge/changes/*.gfb")
	if err != nil {
		return nil, err
	}
	for _, name := range paths {
		id := strings.TrimSuffix(path.Base(name), ".gfb")
		closed, err := closedChange(dir, id, nil)
		if err != nil {
			return nil, err
		}
		if closed == "superseded" {
			continue
		}
		change, err := readChange(dir, id)
		if err != nil {
			return nil, err
		}
		r := change.Run
		d := inv.current[r.DocumentID]
		current := d != nil && d.Revision == r.Revision && d.SHA == r.SourceSHA && d.StructureSHA == change.StructureSHA
		if current {
			totals := change.counts()
			d.Extracted.add(totals)
			inv.Extracted.add(totals)
		}
		if closed == "accepted" {
			log, err := readLog(dir, id)
			if err != nil {
				return nil, err
			}
			inv.receipts[id] = log
			if inv.editions[r.DocumentID] == nil {
				inv.editions[r.DocumentID] = map[int]string{}
			}
			prev := inv.editions[r.DocumentID][r.Revision]
			if prev != "" && prev != r.SourceSHA {
				return nil, fmt.Errorf("conflicting revisions for %s r%d", r.DocumentID, r.Revision)
			}
			inv.editions[r.DocumentID][r.Revision] = r.SourceSHA
			if d != nil && (current || r.Revision < d.Revision) {
				d.KnowledgeRevision = max(d.KnowledgeRevision, r.Revision)
			}
		} else if current {
			s, err := openSource(dir.Name(), d.ID)
			if err != nil {
				return nil, err
			}
			err = s.checkDelta(&change, g.Artifacts)
			s.dir.Close()
			if err != nil {
				return nil, err
			}
			d.Changes = append(d.Changes, id)
			inv.pending[id] = change
		} else {
			inv.Stale = append(inv.Stale, id)
		}
	}
	for _, e := range g.Evidence {
		if inv.active(e) {
			inv.ActiveEvidence++
		}
	}
	return inv, nil
}
func (inv *inventory) active(e evidence) bool {
	d := inv.current[e.DocumentID]
	return d != nil && d.Revision == e.Revision && d.SHA == e.SourceSHA && d.KnowledgeRevision == d.Revision
}
func (inv *inventory) previous(id string, to int) int {
	from := 0
	for n := range inv.editions[id] {
		if n < to {
			from = max(from, n)
		}
	}
	return from
}
func checkMarkdown(dir *os.Root, d *DocumentStatus) (bool, error) {
	base := "documents/" + d.ID + "/"
	data, err := wire.Read(dir, base+"manifest.gfb")
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var m struct {
		Schema       string
		Run          run
		StructureSHA string `json:"structure_sha256"`
		Files        map[string]string
	}
	if err = wire.Decode(data, &m); err != nil || m.Schema != "genesis.edp/v1" || m.Run.DocumentID != d.ID || m.Files["index.md"] == "" {
		return false, fmt.Errorf("invalid %smanifest.gfb", base)
	}
	if m.StructureSHA != d.StructureSHA {
		return false, nil
	}
	for name, hash := range m.Files {
		if !fs.ValidPath(name) {
			return false, fmt.Errorf("invalid manifest path %q", name)
		}
		data, err = wire.Read(dir, base+name)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if digest(data) != hash {
			return false, fmt.Errorf("preserving modified file %s%s", base, name)
		}
	}
	return true, nil
}

func (inv *inventory) projections(ctx context.Context, dir *os.Root, schema SchemaBundle) (bool, error) {
	if _, err := wire.Stat(dir, viewsManifest); os.IsNotExist(err) && len(inv.graph.Artifacts) == 0 {
		return false, nil
	}
	v, err := inv.viewWithSchema(ctx, dir, &schema)
	if err != nil {
		return false, err
	}
	inv.indexView = v
	if v.discovery != nil {
		out := v.discovery.result()
		inv.DiscoveryGroups = v.discovery.Groups
		inv.DiscoveryComparisons = v.discovery.Comparisons
		inv.Discovery, inv.Inferred, inv.AmbiguousRelations = out.Index, out.Inferred, out.Ambiguous
	}
	if v.Temporal != nil {
		out := v.synthesisResult("temporal")
		inv.Temporal, inv.Events, inv.TimeLinks, inv.TemporalAmbiguous = out.Index, len(v.Events), len(v.TimeLinks), out.Counts["ambiguous"]
	}
	if v.Structural != nil {
		out := v.synthesisResult(structuralStage)
		inv.StructuralDiscovery, inv.StructuralFindings = out.Index, out.Counts
	}
	if v.TemporalDiscovery != nil {
		out := v.synthesisResult("temporal-discovery")
		inv.TemporalDiscovery, inv.TemporalFindings = out.Index, out.Counts
	}
	if v.Reconcile != nil {
		out := v.synthesisResult("reconcile")
		inv.Reconcile, inv.Comparisons, inv.Conflicts, inv.Unresolved = out.Index, len(v.Reconcile.Cases), out.Counts["conflict"], out.Counts["ambiguous"]
	}
	ready := len(inv.pending) == 0
	for _, d := range inv.Documents {
		if d.Blocks > 0 && d.KnowledgeRevision != d.Revision {
			ready = false
		}
	}
	if ready {
		audit, err := v.discoveryWork(ctx, dir, inv.crosscheckID(), schema, func(group discoveryGroup) {
			data := group.providerInput()
			inv.DiscoveryGroups++
			inv.DiscoveryComparisons += group.comparisons()
			inv.discoveryTokens += projection.Tokens(string(data))
		})
		if err != nil {
			return false, err
		}
		if audit.Checked > 0 {
			audit.Gaps = nil
			inv.Hierarchy = &audit
		}
		if v.Structural != nil && v.Structural.Global == nil && inv.discoveryTokens == 0 {
			inv.synthesisSteps = append(inv.synthesisSteps, Step{Action: "knowledge.structural-discovery", Tokens: v.globalPlan()["tokens"]})
		}
		if audit.Missing > 0 && v.Structural == nil && inv.discoveryTokens == 0 {
			counts := v.structuralInput(schema).plan()
			inv.Hierarchy.Groups = counts["groups"]
			if counts["groups"] > 0 {
				inv.synthesisSteps = append(inv.synthesisSteps, Step{Action: "knowledge.structural-discovery", Tokens: counts["tokens"]})
			}
		}
		if v.Temporal == nil {
			tokens := 0
			groups := v.temporalGroups()
			for len(groups) > 0 {
				group := groups[0]
				groups = groups[1:]
				if len(groups) > 0 {
					if joined, ok := pairTemporal(group, groups[0]); ok {
						group, groups = joined, groups[1:]
					}
				}
				data, _ := json.Marshal(newLocalRefs().temporalRequest(group))
				tokens += projection.Tokens(string(data))
			}
			if tokens > 0 {
				inv.synthesisSteps = append(inv.synthesisSteps, Step{Action: "knowledge.temporal", Tokens: tokens})
			}
		}
		if inv.ReconcileEnabled && v.Reconcile == nil {
			tokens := 0
			v.eachReconcileGroup(func(g reconcileGroup) {
				data, _ := json.Marshal(g)
				tokens += projection.Tokens(string(data))
			})
			if tokens > 0 {
				inv.synthesisSteps = append(inv.synthesisSteps, Step{Action: "knowledge.reconcile", Tokens: tokens})
			}
		}
	}
	plan, next, prev, err := prepareViews(ctx, dir, v, false)
	if err != nil {
		return false, err
	}
	inv.Projections = &plan
	return len(plan.Changed)+len(plan.Removed) > 0 || !bytes.Equal(next[viewsManifest], prev[viewsManifest]), nil
}

// Status and Plan share validation and never invoke a provider.
func Status(ctx context.Context, root string) (WorkspaceStatus, error) {
	plan, err := Plan(ctx, root, PlanOptions{})
	if err == nil {
		p, _ := plan.LiveProgress(root)
		return plan.WorkspaceStatus.WithProgress(p), nil
	}
	return plan.WorkspaceStatus, err
}

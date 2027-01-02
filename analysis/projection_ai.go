package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
	"github.com/nestai-tools/genesis/projection"
)

type DesignerOptions struct {
	WorkflowOptions
	Name, Version, Base, Prompt string
	Profiles                    []string
	Auto, Apply                 bool
}
type ProjectionAdvice struct {
	Status    string             `json:"status"`
	Path      string             `json:"path,omitempty"`
	Rationale string             `json:"rationale,omitempty"`
	Proposal  *projection.Bundle `json:"proposal,omitempty"`
	Review    *ProjectionAudit   `json:"review,omitempty"`
	Task      *Task              `json:"task,omitempty"`
}
type ProjectionIssue struct {
	Row        int    `json:"row"`
	Severity   string `json:"severity"`
	Issue      string `json:"issue"`
	Suggestion string `json:"suggestion"`
}
type ProjectionPart struct {
	Path     string            `json:"path"`
	Start    int               `json:"start"`
	Count    int               `json:"count"`
	Summary  string            `json:"summary"`
	Findings []ProjectionIssue `json:"findings"`
}
type ProjectionAudit struct {
	Target     string           `json:"target"`
	Generation string           `json:"generation"`
	Commit     string           `json:"commit"`
	SHA        string           `json:"definition_sha256"`
	Model      Settings         `json:"model"`
	Parts      []ProjectionPart `json:"parts"`
	Findings   int              `json:"findings"`
}

func reviewBatches(pub projection.Published, b projection.Bundle, v *View, prompt string, a *ProjectionAudit) ([]workflowBatch, error) {
	type part struct {
		path  string
		start int
		rows  []json.RawMessage
	}
	var parts []part
	// The table is canonical. Markdown mirrors those same rows and is already
	// compared byte-for-byte by the recipe validator.
	for _, name := range slices.Sorted(maps.Keys(pub.Files)) {
		if !strings.HasSuffix(name, ".json") && !strings.HasSuffix(name, wire.Extension) {
			continue
		}
		items, err := wire.Rows([]byte(pub.Files[name]))
		if err != nil {
			return nil, err
		}
		// The provider requires textual rows and a byte budget.
		rows := make([]json.RawMessage, len(items))
		for i, r := range items {
			text, err := r.Text()
			if err != nil {
				return nil, err
			}
			rows[i] = []byte(text)
		}
		for first := 0; first < len(rows) || first == 0; {
			end, size := first, 0
			for end < len(rows) && end-first < 32 {
				if len(rows[end]) > 80000 {
					return nil, fmt.Errorf("%s row %d too large to review, narrow fields", name, end)
				}
				if size+len(rows[end]) > 80000 {
					break
				}
				size += len(rows[end])
				end++
			}
			parts = append(parts, part{name, first, rows[first:end]})
			if end == len(rows) {
				break
			}
			first = end
		}
	}
	counts := map[string]int{}
	for _, e := range v.Entities {
		counts[e.Type]++
	}
	a.Parts = make([]ProjectionPart, len(parts))
	var batches []workflowBatch
	for i, original := range parts {
		// A single output slot retains every child summary in file order.
		checked := map[int]ProjectionPart{}
		var window func(part, string) workflowBatch
		window = func(p part, path string) workflowBatch {
			input := map[string]any{"request": prompt, "definitions": b.Definitions, "path": p.path, "start": p.start, "rows": p.rows, "entity_counts": counts}
			evidence := map[string]any{}
			budget := 30000
			for _, raw := range p.rows {
				var id struct {
					ID string `json:"id"`
				}
				if wire.Decode(raw, &id) != nil || v.ByID[id.ID].ID == "" {
					continue
				}
				data := map[string]any{"entity": v.ByID[id.ID], "facts": v.Rows[id.ID][:min(3, len(v.Rows[id.ID]))]}
				encoded, _ := json.Marshal(data)
				if len(encoded) <= budget {
					evidence[id.ID] = data
					budget -= len(encoded)
				}
			}
			input["evidence_sample"] = evidence
			batch := workflowBatch{input: input, adaptive: true, units: len(p.rows), expected: 600 + len(p.rows)*225, partID: path, apply: func(raw []byte) error {
				var r ProjectionPart
				if err := wire.Decode(raw, &r); err != nil {
					return err
				}
				r.Path, r.Start, r.Count = p.path, p.start, len(p.rows)
				if blank(r.Summary) {
					return errors.New("review needs a summary")
				}
				for _, f := range r.Findings {
					if blank(f.Issue, f.Suggestion) || f.Row != -1 && (f.Row < p.start || f.Row >= p.start+len(p.rows)) {
						return fmt.Errorf("invalid finding for %s row %d", p.path, f.Row)
					}
				}
				checked[p.start] = r
				out := ProjectionPart{Path: original.path, Start: original.start, Count: len(original.rows)}
				var summaries []string
				for _, key := range slices.Sorted(maps.Keys(checked)) {
					x := checked[key]
					summaries = append(summaries, x.Summary)
					out.Findings = append(out.Findings, x.Findings...)
				}
				out.Summary = strings.Join(summaries, "\n")
				a.Parts[i] = out
				return nil
			}}
			if len(p.rows) > 1 {
				batch.split = func() (workflowBatch, workflowBatch) {
					mid := len(p.rows) / 2
					return window(part{p.path, p.start, p.rows[:mid]}, path+"L"), window(part{p.path, p.start + mid, p.rows[mid:]}, path+"R")
				}
			}
			return batch
		}
		batches = append(batches, window(original, ""))
	}
	return batches, nil
}

// ProjectionAI uses the ordinary agent ticket and provider workflows. An
// enhancement is always a proposed child. Only a separate migration can
// change an existing pin.
func ProjectionAI(ctx context.Context, root, stage string, opt DesignerOptions, generate Generate) (ProjectionAdvice, error) {
	var out ProjectionAdvice
	if !projection.ValidName(opt.Name) {
		return out, errors.New("invalid projection name")
	}
	if err := opt.defaults(root, generate); err != nil {
		return out, err
	}
	if stage != "design" && stage != "review" && stage != "enhance" {
		return out, errors.New("invalid projection stage")
	}
	if stage == "design" && blank(opt.Prompt) {
		return out, errors.New("design requires --prompt")
	}
	if stage == "design" && opt.Version == "" {
		opt.Version = "1.0.0"
	}
	if stage != "review" && !projection.ValidVersion(opt.Version) {
		return out, errors.New("supply --version x.y.z")
	}
	if stage != "design" && (opt.Apply || opt.Base != "" || len(opt.Profiles) > 0 || opt.Auto) {
		return out, errors.New("only design can set profile, base, auto or apply")
	}
	if err := ValidateProfiles(opt.Profiles); err != nil {
		return out, err
	}
	l, err := loadLibrary(root, stage != "design")
	if err != nil {
		return out, err
	}
	var v *View
	var head string
	var profiles []string
	err = inspect(ctx, root, func(dir *os.Root, lock *workspace.RevisionLock, inv *inventory) error {
		var err error
		head, err = lock.Head()
		if err != nil {
			return err
		}
		schema, err := readSchema(dir)
		if err != nil {
			return err
		}
		profiles = slices.Sorted(maps.Keys(schema.Active.Profiles))
		v, err = inv.view(ctx, dir)
		return err
	})
	if err != nil {
		return out, err
	}
	var base projection.Bundle
	var pub projection.Published
	if stage != "design" {
		base, err = l.resolve(opt.Name)
		if err != nil {
			return out, err
		}
		pub, err = projection.OpenRelease(root, opt.Name)
		if err != nil {
			return out, err
		}
		defs, _ := base.Compile("")
		if pub.Commit != head || pub.Snapshot != v.Snapshot || pub.Steps[opt.Name].Definition.Config != defs[len(defs)-1].Config {
			return out, errors.New("stale projection, build the selected version first")
		}
	} else if opt.Base != "" {
		base, err = l.resolve(opt.Base)
		if err != nil {
			return out, err
		}
		opt.Base = base.Target
	}
	var batches []workflowBatch
	var audit ProjectionAudit
	if stage == "review" {
		audit = ProjectionAudit{Target: base.Target, Generation: pub.Generation, Commit: pub.Commit, SHA: base.SHA, Model: opt.Settings}
		batches, err = reviewBatches(pub, base, v, opt.Prompt, &audit)
		if err != nil {
			return out, err
		}
	} else {
		types := map[string]int{}
		examples := map[string]string{}
		for _, e := range v.Entities {
			types[e.Type]++
			if _, ok := examples[e.Type]; !ok {
				label := []rune(e.Label)
				examples[e.Type] = string(label[:min(120, len(label))])
			}
		}
		input := map[string]any{"request": opt.Prompt, "id": opt.Name, "version": opt.Version, "profiles": profiles, "entity_counts": types, "sample_labels": examples, "available": l.entries, "base": base.Definitions}
		if stage == "enhance" {
			if projection.CompareVersions(opt.Version, base.Root().Version) <= 0 {
				return out, errors.New("enhancement requires a newer version")
			}
			opt.Base = base.Target
			opt.Profiles = base.Root().Profiles
			opt.Auto = base.Root().Auto
			dir, err := os.OpenRoot(root)
			if err != nil {
				return out, err
			}
			raw, err := wire.Read(dir, "projections/runtime/"+opt.Name+"/feedback/review-"+pub.Generation+".gfb")
			dir.Close()
			if err == nil {
				var prior ProjectionAudit
				if wire.Decode(raw, &prior) != nil || prior.Generation != pub.Generation || prior.SHA != base.SHA {
					return out, errors.New("invalid or stale projection review")
				}
				input["review"] = prior
			} else if !os.IsNotExist(err) || blank(opt.Prompt) {
				return out, errors.New("run project review for this generation or supply --prompt")
			}
		}
		input["auto"] = opt.Auto
		input["target_profiles"] = opt.Profiles
		batches = []workflowBatch{{input: input, apply: func(raw []byte) error {
			var reply struct {
				Description string                    `json:"description"`
				Rationale   string                    `json:"rationale"`
				Depends     []string                  `json:"depends_on"`
				Graph       *projection.GraphScope    `json:"graph"`
				Outputs     []projection.RecipeOutput `json:"outputs"`
			}
			if err := wire.Decode(raw, &reply); err != nil {
				return err
			}
			if blank(reply.Rationale) || len(reply.Outputs) == 0 {
				return errors.New("missing proposed outputs or rationale")
			}
			recipe := projection.Recipe{Schema: projection.RecipeSchema, ID: opt.Name, Version: opt.Version, Description: reply.Description, Profiles: opt.Profiles, Auto: opt.Auto, Extends: opt.Base, Depends: reply.Depends, Outputs: reply.Outputs, Graph: reply.Graph}
			proposal, err := l.pack(recipe)
			if err != nil {
				return err
			}
			if _, err := proposal.Compile(""); err != nil {
				return err
			}
			out.Rationale = reply.Rationale
			out.Proposal = &proposal
			return nil
		}}}
	}
	scope := digest([]byte(head + "/" + v.Snapshot + "/" + opt.Name + "/" + pub.Generation))
	task, err := exchanges(ctx, root, "projection-"+stage, scope, opt.WorkflowOptions, generate, batches)
	if err != nil {
		return out, err
	}
	if task != nil {
		out.Status = "task"
		out.Task = task
		return out, nil
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	lock, err := workspace.LockKnowledge(root)
	if err != nil {
		return out, err
	}
	current, err := lock.Head()
	lock.Close()
	if err != nil || current != head {
		return out, errors.New("workspace changed during projection analysis, retry")
	}
	if stage != "design" {
		cur, err := projection.OpenRelease(root, opt.Name)
		if err != nil || cur.Generation != pub.Generation {
			return out, errors.New("projection release changed, retry")
		}
	}
	var value any
	var filename string
	if stage == "review" {
		for _, p := range audit.Parts {
			audit.Findings += len(p.Findings)
		}
		out.Status = "reviewed"
		out.Review = &audit
		value = audit
		filename = "review-" + pub.Generation
	} else {
		out.Status = "proposed"
		value = out.Proposal
		filename = "proposal-" + out.Proposal.SHA
	}
	raw, err := wire.Marshal(value)
	if err != nil {
		return out, err
	}
	out.Path, err = projection.SaveFeedback(root, opt.Name, filename, raw)
	if err != nil {
		return out, err
	}
	if opt.Apply {
		result, err := installProjection(root, *out.Proposal, InstallOptions{})
		if err != nil {
			return out, err
		}
		out.Status = result.Status
	}
	return out, nil
}

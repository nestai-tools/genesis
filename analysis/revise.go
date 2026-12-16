package analysis

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/workspace"
)

type KnowledgePatch struct {
	Report      string            `json:"report"`
	Corrections map[string]string `json:"corrections,omitempty"`
	Include     []int             `json:"include,omitempty"`
}
type amendment struct {
	Verification *checkAudit    `json:"verification,omitempty"`
	Previous     string         `json:"previous"`
	Next         string         `json:"next"`
	Patch        KnowledgePatch `json:"patch"`
}

// An amendment adds verified facts, leaving the checked artifact set intact.
func revisedBy(dir *os.Root, id string, changes []string, report string) bool {
	for _, prev := range changes {
		if !changeID.MatchString(prev) {
			continue
		}
		raw, err := dir.ReadFile("knowledge/superseded/" + prev + ".json")
		if err != nil {
			continue
		}
		var a amendment
		if json.Unmarshal(raw, &a) == nil && a.Next == id && a.Previous == prev && a.Patch.Report == report {
			return true
		}
	}
	return false
}

func closedChange(dir *os.Root, id string, pending map[string][]byte) (string, error) {
	for _, status := range []string{"accepted", "superseded"} {
		path := "knowledge/" + status + "/" + id + ".json"
		if _, ok := pending[path]; ok {
			return status, nil
		}
		data, err := dir.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		var entry struct{ Change, Previous, Next string }
		if err := json.Unmarshal(data, &entry); err != nil {
			return "", err
		}
		if status == "accepted" && entry.Change == id || status == "superseded" && entry.Previous == id && changeID.MatchString(entry.Next) {
			return status, nil
		}
		return "", fmt.Errorf("invalid receipt %s", path)
	}
	return "", nil
}

// ReviseChange creates a new proposal, never an approval. Corrections can
// change wording only. Additional facts require a verified source quotation.
func ReviseChange(ctx context.Context, root, id string, patch KnowledgePatch) (Result, error) {
	return reviseChange(ctx, root, id, patch, nil)
}
func reviseChange(ctx context.Context, root, id string, patch KnowledgePatch, verification *checkAudit) (Result, error) {
	if !changeID.MatchString(patch.Report) || len(patch.Corrections)+len(patch.Include) == 0 {
		return Result{}, fmt.Errorf("expected a report SHA-256 and at least one edit")
	}
	lock, err := workspace.LockKnowledge(root)
	if err != nil {
		return Result{}, err
	}
	defer lock.Close()
	dir, err := os.OpenRoot(root)
	if err != nil {
		return Result{}, err
	}
	defer dir.Close()
	d, err := readChange(dir, id)
	if err != nil {
		return Result{}, err
	}
	if state, err := closedChange(dir, id, nil); err != nil {
		return Result{}, err
	} else if state != "" {
		return Result{}, fmt.Errorf("cannot edit %s proposal", state)
	}
	s, err := openSource(root, d.Run.DocumentID)
	if err != nil {
		return Result{}, err
	}
	defer s.dir.Close()
	known, err := loadArtifacts(dir)
	if err != nil {
		return Result{}, err
	}
	if err = s.checkDelta(&d, known); err != nil {
		return Result{}, err
	}
	raw, err := dir.ReadFile("knowledge/crosschecks/" + patch.Report + "/report.json")
	if err != nil {
		return Result{}, err
	}
	var report struct {
		Schema  string        `json:"schema"`
		Plan    CheckPlan     `json:"plan"`
		Answers []CheckAnswer `json:"answers"`
	}
	if digest(raw) != patch.Report || json.Unmarshal(raw, &report) != nil || report.Schema != "genesis.crosscheck/v1" || !slices.Contains(report.Plan.Changes, id) {
		return Result{}, fmt.Errorf("report does not verify this proposal")
	}
	edits := map[string]*string{}
	for i, a := range d.Artifacts {
		edits[a.ID] = &d.Artifacts[i].Description
	}
	for i, a := range d.Assertions {
		edits[a.ID] = &d.Assertions[i].Value
	}
	for i, r := range d.Relations {
		edits[r.ID] = &d.Relations[i].Predicate
	}
	for key, text := range patch.Corrections {
		field := edits[key]
		if field == nil || blank(text) || *field == text {
			return Result{}, fmt.Errorf("invalid or unchanged correction %q", key)
		}
		*field = text
	}
	data, _ := json.Marshal(patch)
	key := digest(append([]byte(id), data...))
	names := map[string]string{}
	for _, a := range append(known, d.Artifacts...) {
		names[a.ID] = a.ID
	}
	type entry struct {
		document string
		finding  Finding
	}
	var all []entry
	for _, answer := range report.Answers {
		for _, f := range answer.Findings {
			all = append(all, entry{answer.Document, f})
		}
	}
	prior := d.counts()
	seen := map[int]bool{}
	for _, n := range patch.Include {
		if n < 1 || n > len(all) || seen[n] || all[n-1].document != s.id {
			return Result{}, fmt.Errorf("invalid, duplicate or foreign finding %d", n)
		}
		seen[n] = true
		f := all[n-1].finding
		if f.Block < 1 || f.Block > len(s.blocks) {
			return Result{}, fmt.Errorf("invalid block for finding %d", n)
		}
		record := map[string]any{"block": f.Block, "quote": f.Quote}
		switch f.Kind {
		case "mention":
			record["artifact"] = f.Artifact
			record["name"] = f.Name
		case "assertion":
			record["subject"] = f.Artifact
			record["predicate"] = f.Predicate
			record["value"] = f.Value
		case "relation":
			record["subject"] = f.Artifact
			record["predicate"] = f.Predicate
			record["target"] = f.Target
		default:
			return Result{}, fmt.Errorf("finding %d requires a decision and cannot be imported as fact", n)
		}
		reply, _ := json.Marshal(map[string]any{f.Kind + "s": []any{record}})
		if err := d.extend(s, s.blocks[f.Block-1:f.Block], nil, fmt.Sprintf("%s/%d", key, n), reply, names); err != nil {
			return Result{}, fmt.Errorf("finding %d: %w", n, err)
		}
	}
	d.compact()
	if d.counts() == prior && len(patch.Corrections) == 0 {
		return Result{}, fmt.Errorf("selected findings are already recorded")
	}
	d.Run.Batches = append(d.Run.Batches, key)
	if err = ctx.Err(); err != nil {
		return Result{}, err
	}
	return s.propose(lock, &d, Result{ID: s.id, Revision: s.rev.Number, Stage: "knowledge", Batches: len(d.Run.Batches)}, false, &amendment{Previous: id, Patch: patch, Verification: verification})
}

func DecodeKnowledgePatch(data []byte) (KnowledgePatch, error) {
	var patch KnowledgePatch
	if !json.Valid(data) {
		return patch, fmt.Errorf("expected a JSON patch")
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	err := dec.Decode(&patch)
	return patch, err
}

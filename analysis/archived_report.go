package analysis

import (
	"errors"
	"os"

	"github.com/nestai-tools/genesis/internal/wire"
)

// Read only reports explicitly referenced by an existing discovery or patch.
// Planning and new model requests never scan these archives.
type archivedReport struct {
	Schema string
	Plan   struct {
		Changes []string `json:"pending_changes"`
	}
	Answers []struct {
		Document string `json:"document_id"`
		Findings []archivedFinding
	}
}

type archivedFinding struct {
	Artifact, Kind, Quote, Name, Predicate, Value, Target string
	Block                                                 int
}

func readArchivedReport(dir *os.Root, id string) (archivedReport, error) {
	var report archivedReport
	if !changeID.MatchString(id) {
		return report, errors.New("invalid archived report reference")
	}
	raw, err := wire.Read(dir, "knowledge/crosschecks/"+id+"/report.gfb")
	if err != nil {
		return report, err
	}
	if digest(raw) != id || wire.Decode(raw, &report) != nil || report.Schema != "genesis.crosscheck/v1" {
		return report, errors.New("invalid archived report")
	}
	return report, nil
}

// An explicit relation from an old report cannot be published as an inference.
// Its incoming IDs predate the workspace's identity decisions.
func (v *View) archivedRelations(dir *os.Root, id string) (map[relationKey]bool, error) {
	if id == "" {
		return nil, nil
	}
	report, err := readArchivedReport(dir, id)
	if err != nil {
		return nil, err
	}
	ids := map[string]string{}
	for _, n := range v.Entities {
		for _, note := range n.Reviews {
			ids[note.Incoming] = note.Target
		}
	}
	resolve := func(id string) string {
		if target := ids[id]; target != "" {
			return target
		}
		return id
	}
	direct := map[relationKey]bool{}
	for _, a := range report.Answers {
		for _, f := range a.Findings {
			if f.Kind == "relation" {
				direct[relationKey{resolve(f.Artifact), normalizeQuery(f.Predicate), resolve(f.Target)}] = true
			}
		}
	}
	return direct, nil
}

package analysis

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/internal/workspace"
)

// Reconstruct both projections from immutable deltas. A split needs the
// original references and any records that compact() removed during a merge.
func overrideReview(ctx context.Context, dir *os.Root, lock *workspace.RevisionLock, out Review, d delta, opt ReviewOptions) (Review, error) {
	paths, err := wire.Glob(dir, "knowledge/accepted/*.gfb")
	if err != nil {
		return Review{}, err
	}
	logs := make([]DecisionLog, 0, len(paths))
	for _, path := range paths {
		id := strings.TrimSuffix(filepath.Base(path), ".gfb")
		if !changeID.MatchString(id) {
			return Review{}, fmt.Errorf("unexpected receipt %s", path)
		}
		log, err := readLog(dir, id)
		if err != nil {
			return Review{}, err
		}
		logs = append(logs, log)
	}
	slices.SortStableFunc(logs, func(a, b DecisionLog) int { return cmp.Compare(a.Sequence, b.Sequence) })
	all := delta{}
	choices := map[string]string{}
	for _, log := range logs {
		if err := ctx.Err(); err != nil {
			return Review{}, err
		}
		part, err := readChange(dir, log.Change)
		if err != nil {
			return Review{}, err
		}
		for from, to := range log.Decisions {
			if !slices.ContainsFunc(part.Artifacts, func(a artifact) bool { return a.ID == from }) {
				return Review{}, fmt.Errorf("foreign identity in receipt %s", log.Change)
			}
			choices[from] = to
		}
		all.Artifacts = append(all.Artifacts, part.Artifacts...)
		all.Mentions = append(all.Mentions, part.Mentions...)
		all.Assertions = append(all.Assertions, part.Assertions...)
		all.Relations = append(all.Relations, part.Relations...)
		all.Evidence = append(all.Evidence, part.Evidence...)
	}
	var before, after delta
	if err := before.merge(all, choices); err != nil {
		return Review{}, err
	}
	previous, err := canonicalFiles(before)
	if err != nil {
		return Review{}, err
	}
	live, err := catalog(dir)
	if err != nil {
		return Review{}, err
	}
	current, err := canonicalFiles(live)
	if err != nil {
		return Review{}, err
	}
	if !maps.EqualFunc(current, previous, bytes.Equal) {
		return Review{}, fmt.Errorf("accepted records differ from the original proposals and decisions, cannot safely rebuild")
	}
	// A new source revision can turn section links into archived citations.
	// Use the original managed cards as the baseline, not a render against
	// today's documents. PublishKnowledge checks Git for local edits.
	for _, a := range before.Artifacts {
		path := "knowledge/artifacts/" + a.ID + ".md"
		card, err := wire.Read(dir, path)
		if err != nil {
			return Review{}, err
		}
		header := cardHeader(a, "Baza wiedzy")
		if !bytes.HasPrefix(card, []byte(header)) {
			return Review{}, fmt.Errorf("unrecognized artifact card %s", path)
		}
		previous[path] = card
	}
	receipt := "knowledge/accepted/" + out.Change + ".gfb"
	original, err := wire.Read(dir, receipt)
	if err != nil {
		return Review{}, err
	}
	previous[wire.PriorName(receipt, original)] = original
	if out.Audit != "" {
		audit := out.markdown(d)
		if !wire.IsFrame(original) {
			audit = bytes.Replace(audit, []byte("[Zapis FlatBuffers]("+out.Change+".gfb)"), []byte("[Zapis JSON]("+out.Change+".json)"), 1)
		}
		previous[out.Audit] = audit
	} else {
		// Old receipts stored just the map. Only expose previously adjudicated IDs.
		local := map[string]bool{}
		for _, a := range d.Artifacts {
			local[a.ID] = true
		}
		known := slices.DeleteFunc(slices.Clone(live.Artifacts), func(a artifact) bool { return local[a.ID] })
		for _, m := range newReview(out.Change, &d, known).Matches {
			if out.Decisions[m.Incoming] != "" {
				out.Matches = append(out.Matches, m)
			}
		}
		out.capture(live, d)
		out.manual()
		out.History[0].At = "legacy"
	}
	edits := []Decision{}
	for from, to := range opt.Override {
		if to == "separate" {
			to = from
		}
		prior := out.Decisions[from]
		if prior == "" || !out.allowed(from, to) {
			return Review{}, fmt.Errorf("override must refer to a reviewed identity and one of its candidates or itself")
		}
		if prior == to {
			continue
		}
		edits = append(edits, Decision{Incoming: from, Target: to, Reason: strings.TrimSpace(opt.Reason)})
		choices[from] = to
		out.Decisions[from] = to
	}
	if len(edits) == 0 {
		out.Counts = live.counts()
		return out, nil
	}
	slices.SortFunc(edits, func(a, b Decision) int { return strings.Compare(a.Incoming, b.Incoming) })
	out.record("manual", edits, nil, "")
	if err := after.merge(all, choices); err != nil {
		return Review{}, err
	}
	return publishReview(ctx, dir, lock, out, d, after, previous)
}

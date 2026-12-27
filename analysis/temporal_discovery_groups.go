package analysis

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/nestai-tools/genesis/internal/wire"
)

// Send each citation with its reviewed event. Local group membership is a
// retrieval hint only. The original source address is resolved by event ID.
type timeCandidate struct {
	ID          string `json:"id"`
	Artifact    string `json:"artifact"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Label       string `json:"label"`
	Axis        string `json:"axis"`
	Start       string `json:"start"`
	End         string `json:"end"`
	Approximate bool   `json:"approximate"`
	Document    string `json:"document"`
	Block       int    `json:"block"`
	Quote       string `json:"quote"`
}
type timeDependency struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Kind  string `json:"kind"`
	Quote string `json:"quote"`
}
type timeGroup struct {
	Stage    string            `json:"stage"`
	Profiles []string          `json:"profiles"`
	Events   []timeCandidate   `json:"events"`
	Links    []timeDependency  `json:"links"`
	Findings []TemporalFinding `json:"findings,omitempty"`
}

func (v *View) timeDiscoveryKey() string {
	ids := []string{v.base}
	for _, e := range v.Events {
		ids = append(ids, e.ID)
	}
	for _, l := range v.TimeLinks {
		ids = append(ids, l.ID)
	}
	slices.Sort(ids[1:])
	key, _ := v.snapshotDigest([]any{"temporal-discovery/v1", ids, v.timeProfiles})
	return key
}

const timeWindow = 18

func (v *View) timeGroups() []timeGroup {
	// Work in source order so flashbacks and undated passages can participate.
	ordered := slices.Clone(v.Events)
	slices.SortFunc(ordered, func(a, b Event) int {
		return cmp.Or(strings.Compare(a.Source.DocumentID, b.Source.DocumentID), cmp.Compare(a.Source.Block, b.Source.Block), cmp.Compare(a.Source.Start, b.Source.Start), strings.Compare(a.ID, b.ID))
	})
	var groups []timeGroup
	outgoing := map[string][]TemporalLink{}
	for _, l := range v.TimeLinks {
		outgoing[l.From] = append(outgoing[l.From], l)
	}
	seen := map[string]bool{}
	add := func(ids []int) {
		if len(ids) < 2 {
			return
		}
		key, _ := wire.Marshal(slices.Sorted(slices.Values(ids)))
		if seen[string(key)] {
			return
		}
		seen[string(key)] = true
		g := timeGroup{Stage: "temporal-discovery", Profiles: v.timeProfiles, Links: []timeDependency{}}
		present := map[string]bool{}
		for _, i := range ids {
			e := ordered[i]
			a, c := v.ByID[e.Artifact], e.Source
			present[e.ID] = true
			g.Events = append(g.Events, timeCandidate{e.ID, e.Artifact, a.Label, a.Type, e.Label, e.Axis, e.Start, e.End, e.Approximate, c.DocumentID, c.Block, c.Quote})
		}
		for _, e := range g.Events {
			for _, l := range outgoing[e.ID] {
				if present[l.To] {
					g.Links = append(g.Links, timeDependency{l.From, l.To, l.Kind, l.Source.Quote})
				}
			}
		}
		groups = append(groups, g)
	}
	if len(ordered) <= timeWindow {
		ids := make([]int, len(ordered))
		for i := range ids {
			ids[i] = i
		}
		add(ids)
		return groups
	}
	windows := func(ids []int) {
		for len(ids) > timeWindow {
			add(ids[:timeWindow])
			ids = ids[timeWindow-2:]
		}
		add(ids)
	}
	byDoc, byArtifact, byWord := map[string][]int{}, map[string][]int{}, map[string][]int{}
	for i, e := range ordered {
		byDoc[e.Source.DocumentID] = append(byDoc[e.Source.DocumentID], i)
		byArtifact[e.Artifact] = append(byArtifact[e.Artifact], i)
		// Rare terms help bridge distinct artifacts such as a deadline and a form.
		for _, w := range strings.FieldsFunc(strings.ToLower(e.Label+" "+v.ByID[e.Artifact].Label), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			if len(w) < 4 {
				continue
			}
			p := byWord[w]
			if len(p) <= timeWindow && (len(p) == 0 || p[len(p)-1] != i) {
				byWord[w] = append(p, i)
			}
		}
	}
	// Interleave sources for a shared identity. Pack small groups together.
	var pack []int
	for _, a := range slices.Sorted(maps.Keys(byArtifact)) {
		ids := byArtifact[a]
		if len(ids) < 2 {
			continue
		}
		docs := map[string][]int{}
		for _, i := range ids {
			d := ordered[i].Source.DocumentID
			docs[d] = append(docs[d], i)
		}
		if len(docs) == 1 && ids[len(ids)-1]-ids[0] < timeWindow-2 {
			continue
		}
		var mixed []int
		names := slices.Sorted(maps.Keys(docs))
		for len(mixed) < len(ids) {
			for _, name := range names {
				if p := docs[name]; len(p) > 0 {
					mixed = append(mixed, p[0])
					docs[name] = p[1:]
				}
			}
		}
		if len(pack)+len(mixed) > timeWindow {
			add(pack)
			pack = nil
		}
		if len(mixed) > timeWindow {
			windows(mixed)
		} else {
			pack = append(pack, mixed...)
		}
	}
	add(pack)
	// Each event enters at most one lexical group. Prefer the rarest matches.
	words := slices.Sorted(maps.Keys(byWord))
	slices.SortStableFunc(words, func(a, b string) int { return cmp.Compare(len(byWord[a]), len(byWord[b])) })
	used := map[int]bool{}
	pack = nil
	for _, w := range words {
		candidates := byWord[w]
		if len(candidates) < 2 || len(candidates) > timeWindow {
			continue
		}
		var ids []int
		for _, i := range candidates {
			if !used[i] {
				ids = append(ids, i)
			}
		}
		if len(ids) < 2 {
			continue
		}
		first := ordered[ids[0]]
		if !slices.ContainsFunc(ids, func(i int) bool {
			return ordered[i].Source.DocumentID != first.Source.DocumentID && ordered[i].Artifact != first.Artifact
		}) {
			continue
		}
		if len(pack)+len(ids) > timeWindow {
			add(pack)
			pack = nil
		}
		for _, i := range ids {
			used[i] = true
		}
		pack = append(pack, ids...)
	}
	add(pack)

	for _, doc := range slices.Sorted(maps.Keys(byDoc)) {
		windows(byDoc[doc])
	}
	return groups
}

func (in timeDiscoveryInput) plan() map[string]int {
	counts := map[string]int{"groups": len(in.groups), "events": len(in.events)}
	covered := map[string]bool{}
	for _, g := range in.groups {
		mixed := false
		for _, e := range g.Events {
			covered[e.ID] = true
			mixed = mixed || e.Document != g.Events[0].Document
		}
		if mixed {
			counts["cross_document_groups"]++
		}
	}
	counts["covered"] = len(covered)
	return counts
}

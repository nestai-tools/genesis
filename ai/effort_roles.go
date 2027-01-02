package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
)

// EffortRoles contains the exact tokens to pass to this model's adapter.
// A role is a routing decision, never the name of a different model.
type EffortRoles struct {
	Helper string `json:"helper"`
	Easy   string `json:"easy"`
	Normal string `json:"normal"`
	Hard   string `json:"hard"`
	Rescue string `json:"rescue"`
}

type effortProfile struct {
	Levels []string    `json:"levels"`
	Roles  EffortRoles `json:"roles"`
}

var effortToken = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,47}$`)

func parseEffortProfile(provider string, raw json.RawMessage) (effortProfile, error) {
	var p effortProfile
	if json.Unmarshal(raw, &p.Levels) != nil {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&p); err != nil {
			return p, err
		}
	}
	if p.Levels == nil {
		return p, fmt.Errorf("expected a levels array")
	}
	known := orderedEfforts(provider, p.Levels)
	if len(known) == len(p.Levels) {
		p.Levels = known
		return p, nil
	}
	// Opaque API vocabulary has no universal ordering. Require explicit roles
	// and an ascending scale, rather than inferring cost from the server order.
	if provider != "api" || p.Roles == (EffortRoles{}) {
		return p, fmt.Errorf("invalid or duplicate effort levels")
	}
	last := -1
	for i, v := range p.Levels {
		if !effortToken.MatchString(v) || v == "default" || slices.Contains(p.Levels[:i], v) {
			return p, fmt.Errorf("invalid or duplicate effort %q", v)
		}
		if rank := EffortRank(v); rank >= 0 {
			if rank < last {
				return p, fmt.Errorf("levels must be in ascending order")
			}
			last = rank
		}
	}
	return p, nil
}

func (set *EffortSet) resolveRoles(overrides EffortRoles) error {
	levels := set.Levels
	manual := overrides != (EffortRoles{})
	if len(levels) == 0 {
		if manual {
			return fmt.Errorf("no supported levels for the configured roles")
		}
		return nil
	}
	roles := overrides
	if !slices.ContainsFunc(levels, func(v string) bool { return EffortRank(v) < 0 }) {
		// Never pick disabled reasoning instead of low or minimal automatically.
		first := levels[0]
		if first == "none" && len(levels) > 1 {
			first = levels[1]
		}
		if first == "none" && !manual {
			return nil
		}
		if roles.Easy == "" {
			roles.Easy = first
			if slices.Contains(levels, "low") {
				roles.Easy = "low"
			}
		}
		atLeast := func(target string) string {
			for _, v := range levels {
				if EffortRank(v) >= EffortRank(target) {
					return v
				}
			}
			return levels[len(levels)-1]
		}
		if roles.Hard == "" {
			roles.Hard = atLeast("high")
		}
		if roles.Normal == "" {
			roles.Normal = atLeast("medium")
		}
		if roles.Rescue == "" {
			roles.Rescue = levels[len(levels)-1]
		}
	}
	if roles.Helper == "" {
		roles.Helper = roles.Easy
	}
	prev := -1
	for _, v := range []string{roles.Helper, roles.Easy, roles.Normal, roles.Hard, roles.Rescue} {
		idx := slices.Index(levels, v)
		if idx < 0 {
			return fmt.Errorf("role uses unavailable effort %q (available %v)", v, levels)
		}
		if idx < prev {
			return fmt.Errorf("expected helper <= easy <= normal <= hard <= rescue")
		}
		prev = idx
	}
	set.Roles = &roles
	set.RolesSource = "automatic"
	if manual {
		set.RolesSource = "genesis.efforts.json"
	}
	return nil
}

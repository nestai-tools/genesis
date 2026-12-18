// Package evolution implements the decision contract and the deterministic
// publication policy. A model can supply a verdict, never its permissions.
package evolution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

const Policy = "genesis.evolution/v1"

type Request struct {
	ID       string          `json:"request_id"`
	Snapshot string          `json:"snapshot"`
	Profile  string          `json:"profile"`
	Payload  json.RawMessage `json:"payload"`
}

type Decision struct {
	ID       string   `json:"request_id"`
	Verdict  string   `json:"verdict"`
	Reason   string   `json:"reason"`
	Evidence []string `json:"evidence"`
}

type DecisionModel interface {
	Decide(context.Context, Request) (Decision, error)
}

type Adapter func(context.Context, Request) (Decision, error)

func (f Adapter) Decide(ctx context.Context, r Request) (Decision, error) { return f(ctx, r) }

// Verify fails closed. Each evidence reference must be checked independently.
func Verify(ctx context.Context, m DecisionModel, r Request, expected []string) (Decision, error) {
	if m == nil || r.ID == "" || r.Snapshot == "" || r.Profile == "" || len(expected) == 0 || !json.Valid(r.Payload) {
		return Decision{}, errors.New("invalid decision request")
	}
	if err := ctx.Err(); err != nil {
		return Decision{}, err
	}
	d, err := m.Decide(ctx, r)
	if err != nil {
		return Decision{}, err
	}
	if err = ctx.Err(); err != nil {
		return Decision{}, err
	}
	if d.ID != r.ID || strings.TrimSpace(d.Reason) == "" || len(d.Reason) > 2048 {
		return Decision{}, errors.New("missing or unrelated decision")
	}
	switch d.Verdict {
	case "accept", "reject", "ambiguous", "defer":
	default:
		return Decision{}, errors.New("invalid decision verdict")
	}
	refs := map[string]bool{}
	for _, id := range expected {
		refs[id] = true
	}
	for _, id := range d.Evidence {
		if !refs[id] {
			return Decision{}, errors.New("unexpected or repeated decision evidence")
		}
		delete(refs, id)
	}
	if d.Verdict == "accept" && len(refs) != 0 {
		return Decision{}, errors.New("missing decision evidence")
	}
	return d, nil
}

// Rating is an administrator-approved benchmark snapshot. Scores and
// uncertainty use the same normalized, higher-is-better scale from 0 to 100.
type Rating struct {
	Provider    string    `json:"provider"`
	Model       string    `json:"model"`
	Revision    string    `json:"revision"`
	Profile     string    `json:"profile"`
	Benchmark   string    `json:"benchmark"`
	Version     string    `json:"version"`
	Source      string    `json:"source"`
	Retrieved   time.Time `json:"retrieved_at"`
	SHA         string    `json:"snapshot_sha256"`
	Score       float64   `json:"score"`
	Uncertainty float64   `json:"uncertainty"`
	ApprovedBy  string    `json:"approved_by"`
}

type Registry struct {
	Schema   string   `json:"schema"`
	Revision string   `json:"revision"`
	Minimum  float64  `json:"minimum"`
	Margin   float64  `json:"margin"`
	Models   []Rating `json:"models"`
}

var sha = regexp.MustCompile("^[0-9a-f]{64}$")

func validScore(n float64) bool { return n >= 0 && n <= 100 && !math.IsNaN(n) }
func (r Registry) Validate() error {
	if r.Schema != Policy || strings.TrimSpace(r.Revision) == "" || !validScore(r.Minimum) || r.Minimum == 0 || !validScore(r.Margin) {
		return errors.New("invalid evolution registry header or thresholds")
	}
	seen := map[[3]string]bool{}
	for _, m := range r.Models {
		k := [3]string{m.Provider, m.Model, m.Profile}
		for _, s := range []string{m.Provider, m.Model, m.Revision, m.Profile, m.Benchmark, m.Version, m.Source, m.ApprovedBy} {
			if strings.TrimSpace(s) == "" || s == "default" {
				return errors.New("incomplete model provenance")
			}
		}
		if seen[k] || !sha.MatchString(m.SHA) || m.Retrieved.IsZero() || !validScore(m.Score) || !validScore(m.Uncertainty) {
			return fmt.Errorf("invalid or duplicate rating for %s", m.Model)
		}
		seen[k] = true
	}
	return nil
}

type Guard struct {
	// These values come from the trusted runner, not from the decision.
	Provider, Model, Profile       string
	Expected, Current              string
	Candidate                      string
	History                        []string
	Rejected, LowRisk, Independent bool
	Watermark                      *Rating
}

type Gate struct {
	Allowed bool    `json:"allowed"`
	Reason  string  `json:"reason"`
	Rating  *Rating `json:"rating,omitempty"`
}

// Check is also used before requesting a review. A human may explicitly
// bypass the model quality gate, never freshness or history checks.
func (g Guard) Check(r Registry, human bool) Gate {
	deny := func(why string) Gate { return Gate{Reason: why} }
	if g.Expected == "" || g.Expected != g.Current {
		return deny("stale")
	}
	if g.Rejected {
		return deny("previously_rejected")
	}
	if g.Candidate == "" {
		return deny("empty_change")
	}
	for _, h := range g.History {
		if h == g.Candidate {
			return deny("cycle_or_duplicate")
		}
	}
	if human {
		return Gate{Allowed: true, Reason: "manual"}
	}
	if !g.LowRisk {
		return deny("manual_only")
	}
	if !g.Independent {
		return deny("independent_review_required")
	}
	if r.Validate() != nil {
		return deny("unverified_registry")
	}
	for _, m := range r.Models {
		if m.Provider != g.Provider || m.Model != g.Model || m.Profile != g.Profile {
			continue
		}
		if m.Score-m.Uncertainty < r.Minimum {
			return deny("below_minimum")
		}
		if w := g.Watermark; w != nil {
			if w.Profile != m.Profile || w.Benchmark != m.Benchmark || w.Version != m.Version {
				return deny("incomparable")
			}
			if m.Model == w.Model && m.Provider == w.Provider && m.Revision == w.Revision || m.Score-m.Uncertainty <= w.Score+w.Uncertainty+r.Margin {
				return deny("quality_watermark")
			}
		}
		return Gate{Allowed: true, Reason: "qualified", Rating: &m}
	}
	return deny("unknown_model")
}

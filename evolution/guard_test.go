package evolution

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestStrictQualityAndCycles(t *testing.T) {
	m := Rating{Provider: "local", Model: "review", Revision: "v2", Profile: "navigation", Benchmark: "test", Version: "v1", Source: "fixture", Retrieved: time.Now(), SHA: strings.Repeat("a", 64), Score: 90, Uncertainty: 1, ApprovedBy: "tester"}
	r := Registry{Schema: Policy, Revision: "test", Minimum: 80, Margin: 2, Models: []Rating{m}}
	g := Guard{Provider: m.Provider, Model: m.Model, Profile: m.Profile, Expected: "base", Current: "base", Candidate: "new", LowRisk: true, Independent: true}
	if !g.Check(r, false).Allowed {
		t.Fatal("rejected first verified annotation")
	}
	w := m
	w.Revision = "v1"
	g.Watermark = &w
	for _, score := range []float64{91, 90, 89, 86} {
		w.Score = score
		if got := g.Check(r, false); got.Allowed || got.Reason != "quality_watermark" {
			t.Fatal(score, got)
		}
	}
	w.Score = 85
	if !g.Check(r, false).Allowed {
		t.Fatal("significant improvement rejected")
	}
	w.Version = "different"
	if g.Check(r, false).Reason != "incomparable" {
		t.Fatal("compared different benchmarks")
	}
	g.Watermark = nil
	if g.Check(Registry{}, false).Allowed {
		t.Fatal("missing registry")
	}
	g.Model = "unknown"
	if g.Check(r, false).Allowed {
		t.Fatal("unknown model")
	}
	g.Model = m.Model
	for _, past := range [][]string{{"new", "B"}, {"new", "B", "C"}} {
		g.History = past
		if g.Check(r, false).Allowed || g.Check(r, true).Allowed {
			t.Fatal("cycle")
		}
	}
	g.History = nil
	g.Current = "other"
	if g.Check(r, true).Allowed {
		t.Fatal("CAS bypassed")
	}
}

func TestDecisionSDK(t *testing.T) {
	req := Request{ID: "1", Snapshot: "current", Profile: "navigation", Payload: []byte("{}")}
	d := Decision{ID: "1", Verdict: "accept", Reason: "literal", Evidence: []string{"x"}}
	var failure error
	model := Adapter(func(context.Context, Request) (Decision, error) { return d, failure })
	verify := func() (Decision, error) { return Verify(t.Context(), model, req, []string{"x"}) }
	if _, err := verify(); err != nil {
		t.Fatal(err)
	}
	failure = errors.New("offline")
	if got, err := verify(); err == nil || got.Verdict == "accept" {
		t.Fatal("accepted after failure")
	}
	failure = nil
	d.Evidence = nil
	if _, err := verify(); err == nil {
		t.Fatal("accepted without evidence")
	}
	d.Verdict = "defer"
	if got, err := verify(); err != nil || got.Verdict != "defer" {
		t.Fatal(got, err)
	}
	d.ID = "wrong"
	if _, err := verify(); err == nil {
		t.Fatal("accepted unrelated decision")
	}
}

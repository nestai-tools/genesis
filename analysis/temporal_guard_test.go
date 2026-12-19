package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	schemas "github.com/nestai-tools/genesis/docs/GenesisSchemas"
)

func TestTemporalReviewGuidance(t *testing.T) {
	schema, err := schemas.Response("temporal-review")
	if err != nil {
		t.Fatal(err)
	}
	g := temporalFixture(4)
	if err := g.extract(temporalAnswer(3, 4)); err != nil {
		t.Fatal(err)
	}
	base := Task{Ticket: "same-ticket", Schema: schema, Prompt: "original"}
	g.Events[0].Confidence = "medium"
	for _, all := range []bool{false, true} {
		if all {
			g.Events[1].Confidence = "low"
		}
		task := guideTemporalReview(base, g)
		if task.Ticket != base.Ticket || !strings.HasSuffix(task.Prompt, base.Prompt) ||
			!strings.Contains(task.Prompt, g.Links[0].ID) || !strings.Contains(task.Prompt, g.Events[0].ID) ||
			strings.Contains(task.Prompt, g.Events[1].ID) != all ||
			strings.Contains(string(task.Schema), `"accept"`) == all ||
			!strings.Contains(string(base.Schema), `"accept"`) {
			t.Fatal(task.Prompt, string(task.Schema))
		}
	}
}

// A link can have convincing evidence even if one of its endpoints is
// uncertain. The original reviewer decision remains visible for audit.
func TestTemporalReviewWithholdsUnsupportedLink(t *testing.T) {
	root := t.TempDir()
	calls := 0
	gen := func(_ context.Context, task Task) (json.RawMessage, error) {
		calls++
		if calls == 1 {
			return temporalAnswer(3, 4), nil
		}
		_, data, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var g temporalGroup
		if err := json.Unmarshal([]byte(data), &g); err != nil {
			return nil, err
		}
		return []byte(strings.Replace(string(temporalDecisions(g)), `"accept"`, `"reject"`, 1)), nil
	}
	for i := range 2 {
		r, p, err := runTemporalFixture(t, root, 4, gen)
		if err != nil || calls != 2 || p.Reused != 2*i || p.Synthesis.Ambiguous != 1 || p.Synthesis.Reviewed != 3 || len(p.Blocked) > 0 {
			t.Fatal(err, p, calls)
		}
		h := r.Links[0].History
		if len(h) != 2 || h[0].Decision != "accept" || h[1].Actor != "validator" || h[1].Decision != "ambiguous" || !validTemporalHistory(h, false) {
			t.Fatal(h)
		}
		events, links, err := chronology(r.Events, r.Links, true)
		if err != nil || len(events) != 1 || len(links) != 0 {
			t.Fatal(events, links, err)
		}
	}
}

func TestTemporalReviewExhaustedGuard(t *testing.T) {
	for _, test := range []struct {
		name, confidence, verdict string
		wantBlocked               bool
	}{
		{"missing restricted decisions", "medium", `{"verdicts":[]}`, false},
		{"accepted medium events", "medium", "accept", false},
		{"missing eligible decisions", "high", `{"verdicts":[]}`, true},
		{"missing eligible link", "high", "omit-link", true},
		{"missing restricted link", "high", "reject-first-omit-link", false},
		{"unknown id", "medium", `{"verdicts":[{"id":"unknown","decision":"reject","reason":"x"}]}`, true},
		{"invalid schema", "low", `{"verdicts":[{}]}`, true},
		{"invalid JSON", "medium", `{`, true},
		{"timeout", "medium", "timeout", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			calls := 0
			var ticket string
			gen := func(_ context.Context, task Task) (json.RawMessage, error) {
				calls++
				if calls == 1 {
					return []byte(strings.ReplaceAll(string(temporalAnswer(3, 4)), "high", test.confidence)), nil
				}
				ticket = task.Ticket
				_, data, _ := strings.Cut(task.Prompt, "Input JSON\n")
				var g temporalGroup
				if err := json.Unmarshal([]byte(data), &g); err != nil {
					return nil, err
				}
				switch test.verdict {
				case "timeout":
					return nil, context.DeadlineExceeded
				case "accept":
					return temporalDecisions(g), nil
				case "omit-link", "reject-first-omit-link":
					g.Links = nil
					raw := temporalDecisions(g)
					if test.verdict == "reject-first-omit-link" {
						raw = []byte(strings.Replace(string(raw), "accept", "reject", 1))
					}
					return raw, nil
				}
				return []byte(test.verdict), nil
			}
			r, p, err := runTemporalFixture(t, root, 4, gen)
			if calls != 3 || p.Retries != 1 || errors.Is(err, ErrBlocked) != test.wantBlocked {
				t.Fatal(err, p, calls)
			}
			path := filepath.Join(root, ".genesis", "analysis", ticket+".partial")
			if test.wantBlocked {
				if _, e := os.Stat(path); !os.IsNotExist(e) || r != nil || len(p.Blocked) != 1 {
					t.Fatal(e, r, p)
				}
				return
			}
			if err != nil || p.Done != 2 || p.Synthesis.Reviewed != 3 || len(p.Blocked) != 0 {
				t.Fatal(err, p)
			}
			if h := r.Links[0].History; current(h).Actor != "validator" || current(h).Decision != "ambiguous" ||
				!validTemporalHistory(h, false) || validTemporalHistory(h, true) {
				t.Fatal(h)
			}
			for _, e := range r.Events {
				if !validTemporalHistory(e.History, e.Confidence == "high") || e.Confidence != "high" && accepted(e.History) {
					t.Fatal(e)
				}
			}
			again, next, err := runTemporalFixture(t, root, 4, gen)
			if err != nil || next.Reused != 2 || calls != 3 || next.Synthesis != p.Synthesis || accepted(again.Links[0].History) {
				t.Fatal(err, next, calls)
			}
			if err := os.WriteFile(path, []byte(`{"verdicts":[{}]}`), 0600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := runTemporalFixture(t, root, 4, gen); err == nil || !strings.Contains(err.Error(), "invalid cached partial") || calls != 3 {
				t.Fatal("invalid checkpoint reused", err, calls)
			}
		})
	}
}

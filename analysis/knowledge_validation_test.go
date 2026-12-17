package analysis

import (
	"strings"
	"testing"
)

func TestKnowledgeSafeValidationDetails(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`{"private":`, "invalid JSON"},
		{`{"artifacts":[],"evidence":[{"block":1}],"mentions":[],"assertions":[],"relations":[]}`, "required at evidence.0.quote"},
		{`{"artifacts":[],"evidence":[],"mentions":[],"assertions":[],"relations":[],"private":"secret"}`, "schema additional_property_not_allowed"},
		{`{"artifacts":[],"evidence":[],"mentions":[{"artifact":"private","name":"secret","evidence":9}],"assertions":[],"relations":[]}`, "mentions[0] invalid zero-based evidence index"},
	} {
		_, err := expandEvidence([]byte(tc.raw))
		got := safeIssue(err).Error()
		if err == nil || !strings.Contains(got, tc.want) || strings.Contains(got, "private") || strings.Contains(got, "secret") {
			t.Errorf("expected diagnostic containing %q, got %q", tc.want, got)
		}
	}
	b := SchemaBundle{Schema: profileVersion, Types: map[string]SchemaType{
		"Requirement": {Fields: []SchemaField{{Name: "private", Kind: "date"}}},
	}}
	d := delta{Artifacts: []artifact{{ID: "r", Type: "Requirement"}}, Assertions: []assertion{{Subject: "r", Predicate: "private", Value: "secret"}}}
	if got := safeIssue(b.validateFacts(&d, nil)); got != "assertions[0] profile requires a valid YYYY-MM-DD date" {
		t.Error(got)
	}
}

package analysis_test

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis/analysis"
)

func TestIdentityFieldContextAndAudit(t *testing.T) {
	for _, mixed := range []bool{false, true} {
		t.Run(fmt.Sprint("mixed=", mixed), func(t *testing.T) {
			root := sample(t, "Siedziba\nTelefon\n\nZespół\nTelefon\n\nTelefon")
			modelRun(t, root, "book", "structure", `{"document_type":"formularz","sections":[{
				"first":1,"last":3,"title":"Kontakt","kind":"formularz","summary":"Telefony","topics":[],"continues":false,
				"layout":[{"block":1,"kind":"group","label":"Siedziba","depth":0},{"block":1,"kind":"field","label":"Telefon","depth":1},
				{"block":2,"kind":"group","label":"Zespół","depth":0},{"block":2,"kind":"field","label":"Telefon","depth":1},
				{"block":3,"kind":"field","label":"Telefon","depth":0}]}]}`)
			reply := `{"artifacts":[
				{"key":"a","label":"Telefon","type":"Field","aliases":[],"description":"Kontakt pierwszy"},
				{"key":"b","label":"Telefon","type":"field","aliases":[],"description":"Kontakt drugi"},
				{"key":"c","label":"Telefon","type":"Device","aliases":[],"description":"Urządzenie"}],
				"mentions":[{"artifact":"a","block":1,"quote":"Telefon","name":"Telefon"},
				{"artifact":"b","block":2,"quote":"Telefon","name":"Telefon"},
				{"artifact":"c","block":3,"quote":"Telefon","name":"Telefon"}],"assertions":[],"relations":[]}`
			actor, automatic, calls := "ai", 1, 1
			if !mixed {
				reply = strings.Replace(reply, `"field"`, `"Number"`, 1)
				actor, automatic, calls = "automatic", 2, 0
			}
			res := modelRun(t, root, "book", "knowledge", reply)
			id := proposalID(res)
			seen := 0
			review, err := analysis.ReviewKnowledge(t.Context(), root, id, analysis.ReviewOptions{Auto: true}, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
				seen++
				_, body, _ := strings.Cut(task.Prompt, "Input JSON\n")
				var input struct{ Matches []analysis.Match }
				if json.Unmarshal([]byte(body), &input) != nil || len(input.Matches) != 1 || strings.Contains(body, "Device") ||
					!strings.Contains(body, `"group":"Siedziba"`) || !strings.Contains(body, `"group":"Zespół"`) || !strings.Contains(body, `"section":"Kontakt"`) {
					return nil, fmt.Errorf("wrong field context %s", body)
				}
				from := input.Matches[0].Incoming
				return reviewReply(t, analysis.Decision{Incoming: from, Target: from, Confidence: "high", Reason: "Różne grupy."}), nil
			})
			if err != nil || review.Status != "accepted" || seen != calls {
				t.Fatal(err, review.Status, seen)
			}
			saved, err := analysis.ReviewChange(t.Context(), root, id, false, nil)
			if err != nil || len(saved.History) != 1 || len(saved.Matches) != 3 || len(saved.Decisions) != 2 {
				t.Fatal(err, saved)
			}
			b := saved.History[0]
			if b.Actor != actor || len(b.Automatic) != automatic || (b.Model != nil) != mixed {
				t.Fatal(b)
			}
			for from, to := range saved.Decisions {
				if from != to {
					t.Fatal("merged two different fields")
				}
			}
			audit := string(read(t, filepath.Join(root, saved.Audit)))
			if strings.Count(audit, "Automatycznie według reguł") != automatic || !strings.Contains(audit, "Kontakt › Siedziba") || !strings.Contains(audit, "Kontakt › Zespół") {
				t.Fatal(audit)
			}
		})
	}
}

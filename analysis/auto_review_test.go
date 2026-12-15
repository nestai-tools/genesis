package analysis_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nestai-tools/genesis"
	"github.com/nestai-tools/genesis/analysis"
)

func identityPair(t *testing.T) (string, string) {
	t.Helper()
	root := sample(t, example)
	modelRun(t, root, "book", "structure", sections)
	first := modelRun(t, root, "book", "knowledge", knowledge)
	if _, err := analysis.ReviewChange(t.Context(), root, proposalID(first), true, nil); err != nil {
		t.Fatal(err)
	}
	addText(t, root, "second", example)
	modelRun(t, root, "second", "structure", sections)
	second := modelRun(t, root, "second", "knowledge", strings.Replace(knowledge, `"aliases":[]`, `"aliases":["Ala"]`, 1))
	return root, proposalID(second)
}

func reviewReply(t *testing.T, choices ...analysis.Decision) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(map[string]any{"decisions": choices})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAutomatedReviewAndReversibleIdentity(t *testing.T) {
	root, id := identityPair(t)
	ctx := t.Context()
	in := genesis.Input{Root: root, Change: id, Auto: true}
	call := func(in genesis.Input, generate analysis.Generate) analysis.Review {
		t.Helper()
		v, err := genesis.Invoke(ctx, "knowledge.review", in, generate)
		if err != nil {
			t.Fatal(err)
		}
		return v.(analysis.Review)
	}
	pending := call(in, nil)
	if pending.Status != "pending" || len(pending.Matches) != 2 || len(pending.Profiles) != 4 || !strings.Contains(pending.Task.Prompt, "Alicja spotkała Kota.") {
		t.Fatalf("incomplete review context: %+v", pending)
	}
	a, b := pending.Matches[0], pending.Matches[1]
	merge := analysis.Decision{Incoming: a.Incoming, Target: a.Candidate, Confidence: "high", Reason: "Oba źródła opisują spotkanie Alicji z Kotem."}
	keep := analysis.Decision{Incoming: b.Incoming, Target: b.Incoming, Confidence: "low", Reason: "Nie wiadomo, czy to ten sam Kot."}
	reply := reviewReply(t, merge, keep)
	in.Ticket = pending.Task.Ticket
	for _, bad := range []json.RawMessage{
		[]byte(`{"decisions":[]}`), reviewReply(t, merge), reviewReply(t, merge, keep, keep),
		[]byte(strings.Replace(string(reply), merge.Reason, "  ", 1)),
		[]byte(strings.Replace(string(reply), a.Candidate, b.Candidate, 1)),
		[]byte(strings.Replace(string(reply), "high", "medium", 1)),
		[]byte(strings.Replace(string(reply), "low", "maybe", 1)),
	} {
		in.Answer = bad
		if _, err := genesis.Invoke(ctx, "knowledge.review", in, nil); err == nil {
			t.Fatalf("invalid review accepted: %s", bad)
		}
	}
	in.Answer = reply
	in.Ticket = "stale"
	if _, err := genesis.Invoke(ctx, "knowledge.review", in, nil); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatal(err)
	}
	in.Ticket = pending.Task.Ticket
	accepted := call(in, nil)
	if accepted.Status != "accepted" || accepted.Counts.Artifacts != 3 || accepted.Decisions[a.Incoming] != a.Candidate ||
		len(accepted.History) != 1 || accepted.History[0].Actor != "ai" || accepted.History[0].Model.Provider != "agent" {
		t.Fatalf("bad acceptance: %+v", accepted)
	}
	audit := filepath.Join(root, accepted.Audit)
	if body := string(read(t, audit)); !strings.Contains(body, keep.Reason) || !strings.Contains(body, merge.Reason) || !strings.Contains(body, "Kota") {
		t.Fatal(body)
	}
	if !strings.Contains(string(read(t, filepath.Join(root, "knowledge/index.md"))), "accepted/"+id+".md") {
		t.Fatal("missing audit link")
	}
	if len(call(in, nil).History) != 1 {
		t.Fatal("retry changed history")
	}
	card := func(id string) string { return filepath.Join(root, "knowledge/artifacts", id+".md") }
	original := read(t, card(a.Candidate))
	if !bytes.Contains(original, []byte("Ala")) {
		t.Fatal("missing merged alias")
	}
	if _, err := os.Stat(card(a.Incoming)); !os.IsNotExist(err) {
		t.Fatal("merged identity still has a card")
	}

	// Later accepted evidence must survive corrections to the earlier merge.
	addText(t, root, "third", "Kot wraca.")
	modelRun(t, root, "third", "structure", sections)
	more := modelRun(t, root, "third", "knowledge", fmt.Sprintf(`{"artifacts":[],"mentions":[{"artifact":"%s","block":1,"quote":"Kot wraca.","name":"Kot"}],"assertions":[],"relations":[]}`, b.Incoming))
	if _, err := analysis.ReviewChange(ctx, root, proposalID(more), true, nil); err != nil {
		t.Fatal(err)
	}
	edit := genesis.Input{Root: root, Change: id, Override: map[string]string{a.Incoming: "separate"}, Reason: "Dwie różne Alicje."}
	split := call(edit, nil)
	if split.Counts.Artifacts != 4 || len(split.History) != 2 || split.History[1].Actor != "manual" ||
		split.Decisions[b.Incoming] != b.Incoming || split.Decisions[a.Incoming] != a.Incoming {
		t.Fatalf("unexpected split: %+v", split)
	}
	if bytes.Contains(read(t, card(a.Candidate)), []byte("Ala")) || !bytes.Contains(read(t, card(a.Incoming)), []byte("documents/second/")) ||
		!bytes.Contains(read(t, card(b.Incoming)), []byte(a.Incoming+".md")) {
		t.Fatal("split failed to restore aliases, evidence or relation")
	}
	if len(call(edit, nil).History) != 2 {
		t.Fatal("identical override changed history")
	}
	edit.Override = map[string]string{a.Incoming: a.Candidate, b.Incoming: b.Candidate}
	edit.Reason = "Potwierdzenie tożsamości w źródłach."
	addText(t, root, "book", "Kolejne wydanie.")
	back := call(edit, nil)
	if back.Counts.Artifacts != 2 || !bytes.Contains(read(t, card(b.Candidate)), []byte("documents/third/")) {
		t.Fatal("lost subsequent references")
	}
	if !bytes.Contains(read(t, card(a.Candidate)), []byte("wydanie archiwalne")) {
		t.Fatal("old citations now point at a new edition")
	}
	for _, id := range []string{a.Incoming, b.Incoming} {
		if _, err := os.Stat(card(id)); !os.IsNotExist(err) {
			t.Fatal("orphaned card", id)
		}
	}
	view := call(genesis.Input{Root: root, Change: id}, nil)
	if len(view.Matches) != 2 || len(view.History) != 3 || view.History[0].Choices[0] != merge || view.Decisions[b.Incoming] != b.Candidate {
		t.Fatal("review lost original choices")
	}
	if body := string(read(t, audit)); !strings.Contains(body, keep.Reason) || !strings.Contains(body, edit.Reason) {
		t.Fatal(body)
	}
	in.Ticket, in.Answer = "", nil
	if len(call(in, func(context.Context, analysis.Task) (json.RawMessage, error) {
		t.Fatal("recalled model")
		return nil, nil
	}).History) != 3 {
		t.Fatal("auto replaced a manual edit")
	}
}

func TestReviewCallbackAndChangeProtection(t *testing.T) {
	root, id := identityPair(t)
	ctx := t.Context()
	accepted, err := analysis.ReviewKnowledge(ctx, root, id, analysis.ReviewOptions{Auto: true}, func(_ context.Context, task analysis.Task) (json.RawMessage, error) {
		// This would fail if the model ran with a workspace lock.
		r, err := analysis.ReviewChange(ctx, root, id, false, nil)
		if err != nil {
			return nil, err
		}
		var choices []analysis.Decision
		for _, m := range r.Matches {
			choices = append(choices, analysis.Decision{Incoming: m.Incoming, Target: m.Incoming, Confidence: "medium", Reason: "Wspólne imię."})
		}
		return reviewReply(t, choices...), nil
	})
	if err != nil || accepted.Status != "accepted" || accepted.History[0].Model.Provider != "host" {
		t.Fatal(accepted, err)
	}
	m := accepted.Matches[0]
	bad := analysis.ReviewOptions{Override: map[string]string{m.Incoming: accepted.Matches[1].Candidate}, Reason: "Niezgodny cel"}
	if _, err := analysis.ReviewKnowledge(ctx, root, id, bad, nil); err == nil {
		t.Fatal("accepted foreign target")
	}
	path := filepath.Join(root, "knowledge/artifacts", m.Incoming+".md")
	edit := append(read(t, path), []byte("Local note")...)
	if err := os.WriteFile(path, edit, 0600); err != nil {
		t.Fatal(err)
	}
	before := read(t, filepath.Join(root, accepted.Audit))
	bad.Override[m.Incoming] = m.Candidate
	if _, err := analysis.ReviewKnowledge(ctx, root, id, bad, nil); err == nil {
		t.Fatal("overwrote a local edit")
	}
	if !bytes.Equal(edit, read(t, path)) || !bytes.Equal(before, read(t, filepath.Join(root, accepted.Audit))) {
		t.Fatal("partial publication")
	}
}

func TestReviewInBatches(t *testing.T) {
	ctx := t.Context()
	root := sample(t, example)
	modelRun(t, root, "book", "structure", sections)
	first := modelRun(t, root, "book", "knowledge", knowledge)
	noCalls := func(context.Context, analysis.Task) (json.RawMessage, error) {
		t.Fatal("provider called without matches")
		return nil, nil
	}
	r, err := analysis.ReviewKnowledge(ctx, root, proposalID(first), analysis.ReviewOptions{Auto: true}, noCalls)
	if err != nil || r.History[0].Actor != "automatic" {
		t.Fatal(r, err)
	}
	addText(t, root, "second", example)
	modelRun(t, root, "second", "structure", sections)
	var objects, mentions []string
	for i := 0; i < 13; i++ {
		objects = append(objects, fmt.Sprintf(`{"key":"a%d","type":"Person","label":"Alicja","aliases":[],"description":"Osoba %d"}`, i, i))
		mentions = append(mentions, fmt.Sprintf(`{"artifact":"a%d","block":1,"name":"Alicja","quote":"Alicja"}`, i))
	}
	many := fmt.Sprintf(`{"artifacts":[%s],"mentions":[%s],"assertions":[],"relations":[]}`, strings.Join(objects, ","), strings.Join(mentions, ","))
	id := proposalID(modelRun(t, root, "second", "knowledge", many))
	calls := 0
	seen := map[string]bool{}
	provider := func(ctx context.Context, task analysis.Task) (json.RawMessage, error) {
		calls++
		_, data, _ := strings.Cut(task.Prompt, "Input JSON\n")
		var plan analysis.DecisionLog
		if err := json.Unmarshal([]byte(data), &plan); err != nil {
			t.Fatal(err)
		}
		var choices []analysis.Decision
		for _, m := range plan.Matches {
			if seen[m.Incoming] {
				continue
			}
			seen[m.Incoming] = true
			choices = append(choices, analysis.Decision{Incoming: m.Incoming, Target: m.Incoming, Confidence: "low", Reason: "Niepewne."})
		}
		if len(choices) > 12 || len(choices) == 0 || calls == 2 && (len(plan.Matches) != 13 || len(plan.Profiles) != 14) {
			t.Fatalf("split candidate set: %d %d", len(choices), len(plan.Matches))
		}
		return reviewReply(t, choices...), nil
	}
	r, err = analysis.ReviewKnowledge(ctx, root, id, analysis.ReviewOptions{Auto: true}, provider)
	if err != nil || calls != 2 || len(r.Decisions) != 13 || r.Counts.Artifacts != 15 || len(r.History) != 1 {
		t.Fatal(err, calls, len(r.Decisions))
	}
}

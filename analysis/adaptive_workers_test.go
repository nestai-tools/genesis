package analysis

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestAdaptiveWorkerStart(t *testing.T) {
	ctx, _, tracker := liveFixture(t, 8)
	defer tracker.close("complete")
	tracker.stopWorkerControl()
	tracker.live = nil
	tracker.recovery = DefaultRecovery()
	tracker.recovery.WorkerStart = 2
	tracker.startWorkerControl()
	n, generation := workerCapacity(ctx, 0)
	if n != 2 || tracker.snapshot.WorkerCeiling != 8 {
		t.Fatal(n, tracker.snapshot.WorkerCeiling)
	}
	for range 10 {
		tracker.providerResult(generation, nil, time.Now())
	}
	waitCapacity(t, ctx, 2)
	tracker.providerResult(generation, nil, time.Now().Add(6*time.Minute))
	waitCapacity(t, ctx, 4)
}

func TestAdaptiveWorkerWaves(t *testing.T) {
	ctx, _, tracker := liveFixture(t, 12)
	defer tracker.close("complete")
	enableAdaptiveFixture(tracker, DefaultRecovery())
	now := time.Now()
	for _, want := range []int{10, 8, 6, 4, 2, 1, 1} {
		_, wave := workerCapacity(ctx, 0)
		tracker.providerTimeout(wave, now)
		tracker.providerTimeout(wave, now)
		tracker.providerTimeout(wave, now)
		if n, _ := workerCapacity(ctx, 0); n != want {
			t.Fatal(n, want)
		}
	}
	if tracker.snapshot.WorkerReductions != 6 {
		t.Fatal(tracker.snapshot)
	}
}

func TestAdaptiveWorkerManualControl(t *testing.T) {
	ctx, root, tracker := liveFixture(t, 4)
	defer tracker.close("complete")
	enableAdaptiveFixture(tracker, DefaultRecovery())
	if err := SetWorkers(root, tracker.snapshot.RunID, 12); err != nil {
		t.Fatal(err)
	}
	waitCapacity(t, ctx, 12)
	gen := limitCalls(func(context.Context, Task) (json.RawMessage, error) { return nil, context.DeadlineExceeded }, 4)
	for range 2 {
		_, _ = gen(ctx, Task{})
	}
	time.Sleep(350 * time.Millisecond)
	if n, _ := workerCapacity(ctx, 0); n != 10 {
		t.Fatal(n)
	}
	if err := SetWorkers(root, tracker.snapshot.RunID, 12); err != nil {
		t.Fatal(err)
	}
	waitCapacity(t, ctx, 12)
}

func TestExactSchemaSpacing(t *testing.T) {
	for _, item := range [][3]string{
		{"żółć\u00a05\n lat.", "żółć 5 lat", "żółć\u00a05\n lat"},
		{"5  lat i 5\nlat", "5 lat", ""},
		{"5 lat", "6 lat", ""},
		{"5 lat", "5 lat", ""},
		{"Jan Kowalski", "Jan  Nowak", ""},
	} {
		if got := exactSpacing(item[0], item[1]); got != item[2] {
			t.Fatal(item, got)
		}
	}
}

func enableAdaptiveFixture(t *progressTracker, policy RecoveryPolicy) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.recovery = policy
	t.snapshot.WorkerCeiling = t.snapshot.Workers
}

func TestAdaptiveWorkerRecovery(t *testing.T) {
	ctx, _, tracker := liveFixture(t, 12)
	defer tracker.close("complete")
	enableAdaptiveFixture(tracker, DefaultRecovery())
	now := time.Now()
	wave := func() <-chan struct{} { _, gen := workerCapacity(ctx, 0); return gen }
	check := func(want int) {
		t.Helper()
		if n, _ := workerCapacity(ctx, 0); n != want {
			t.Fatalf("got %d, want %d", n, want)
		}
	}
	old := wave()
	for range 2 {
		current := wave()
		tracker.providerTimeout(current, now)
		tracker.providerTimeout(current, now)
	}
	check(8)
	current := wave()
	for range 10 {
		tracker.providerResult(current, nil, now.Add(time.Minute))
	}
	check(8)
	now = now.Add(6 * time.Minute)
	tracker.providerTimeout(current, now)
	for range 10 {
		tracker.providerResult(current, nil, now)
	}
	check(8)
	now = now.Add(5 * time.Minute)
	tracker.providerResult(current, validationIssue("bad quote"), now)
	for range 9 {
		tracker.providerResult(current, nil, now)
	}
	for range 12 {
		tracker.providerResult(old, nil, now)
	}
	check(8)
	tracker.providerResult(current, nil, now)
	check(10)
	for range 20 {
		tracker.providerResult(current, nil, now.Add(10*time.Minute))
	}
	check(10)
	for range 10 {
		tracker.providerResult(wave(), nil, now.Add(5*time.Minute))
	}
	check(12)
	for range 20 {
		tracker.providerResult(wave(), nil, now.Add(10*time.Minute))
	}
	check(12)
	if tracker.snapshot.WorkerIncreases != 2 {
		t.Fatal(tracker.snapshot)
	}
}

func TestAdaptiveWorkerValidatedBatches(t *testing.T) {
	ctx, _, tracker := liveFixture(t, 4)
	defer tracker.close("complete")
	policy := DefaultRecovery()
	policy.WorkerSuccesses = 2
	policy.WorkerCooldown = 0
	enableAdaptiveFixture(tracker, policy)
	_, wave := workerCapacity(ctx, 0)
	tracker.providerTimeout(wave, time.Now())
	tracker.providerTimeout(wave, time.Now())
	tracker.stage([]Step{{Action: "schema.discover"}})
	count := 0
	runner := batchRunner{dir: tracker.dir, generate: limitCalls(func(context.Context, Task) (json.RawMessage, error) {
		count++
		return []byte("{}"), nil
	}, 4)}
	for i, id := range []string{"a", "a", "a", "b"} {
		cached, err := runner.run(ctx, Task{Ticket: digest([]byte(id))}, false, func([]byte) error { return nil })
		if err != nil || cached != (i == 1 || i == 2) {
			t.Fatal(cached, err)
		}
		n, _ := workerCapacity(ctx, 0)
		if i < 3 && n != 2 || i == 3 && n != 4 {
			t.Fatal(i, n)
		}
	}
	if count != 2 {
		t.Fatal(count)
	}
}

func TestAdaptiveWorkerCeilingAndFloor(t *testing.T) {
	ctx, root, tracker := liveFixture(t, 12)
	defer tracker.close("complete")
	policy := DefaultRecovery()
	policy.WorkerSuccesses = 1
	policy.WorkerCooldown = 0
	enableAdaptiveFixture(tracker, policy)
	if err := SetWorkers(root, tracker.snapshot.RunID, 4); err != nil {
		t.Fatal(err)
	}
	waitCapacity(t, ctx, 4)
	now := time.Now()
	for range 2 {
		_, wave := workerCapacity(ctx, 0)
		tracker.providerTimeout(wave, now)
		tracker.providerTimeout(wave, now)
	}
	for _, want := range []int{1, 2, 4, 4} {
		n, gen := workerCapacity(ctx, 0)
		if n != want {
			t.Fatal(n, want)
		}
		tracker.providerResult(gen, nil, now)
	}
	policy.WorkerSuccesses = 0
	enableAdaptiveFixture(tracker, policy)
	_, gen := workerCapacity(ctx, 0)
	tracker.providerTimeout(gen, now)
	tracker.providerTimeout(gen, now)
	_, gen = workerCapacity(ctx, 0)
	for range 20 {
		tracker.providerResult(gen, nil, now)
	}
	if n, _ := workerCapacity(ctx, 0); n != 2 {
		t.Fatal(n)
	}
}

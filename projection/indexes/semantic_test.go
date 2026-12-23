package indexes

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
)

func TestQwenEmbeddingChecks(t *testing.T) {
	v := make([]float32, Dimensions)
	if Dimensions != 1024 || !strings.HasPrefix(Model, "qwen3-embedding-0.6b-") {
		t.Fatal(Model, Dimensions)
	}
	if validateVector(v) == nil {
		t.Fatal("zero vector accepted")
	}
	v[0] = 1
	if err := validateVector(v); err != nil {
		t.Fatal(err)
	}
	if validateVector(v[:384]) == nil {
		t.Fatal("E5 dimensions accepted")
	}
	v[0] = float32(math.NaN())
	if validateVector(v) == nil {
		t.Fatal("invalid number accepted")
	}
	db := &Semantic{}
	if err := db.Validate(t.Context(), State{Model: "e5"}); err == nil {
		t.Fatal("stale model accepted")
	}
	if _, err := db.Candidates(t.Context(), State{Model: "e5"}, "query", 2, false); err == nil {
		t.Fatal("cross-model search")
	}
}

// Compare the actual service output, before any database cache can mask a
// dependency on the other texts in the request.
func TestQwenBatchIndependence(t *testing.T) {
	if os.Getenv("GENESIS_TEST_INDEXES") != "1" {
		t.Skip("requires deploy/start.sh")
	}
	r, err := Open(t.Context(), "pgvector")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	const a = "Alicja i zegarek"
	const b = "Książka o barwach i liczbach. Kolorowe obrazy z pracowni."
	for _, query := range []bool{false, true} {
		embed := func(texts ...string) []string {
			t.Helper()
			v, err := r.vectors.embed(t.Context(), texts, query)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		left, right := embed(a)[0], embed(b)[0]
		pair := embed(a, b)
		reversed := embed(b, a, a)
		if left == right || pair[0] != left || pair[1] != right || reversed[0] != right || reversed[1] != left || reversed[2] != left {
			t.Fatalf("embedding changed with request composition, query=%t", query)
		}
	}
	long := strings.Repeat(" Alice", 600)
	single, err := r.vectors.embed(t.Context(), []string{long}, false)
	if err != nil {
		t.Fatal(err)
	}
	mixed, err := r.vectors.embed(t.Context(), []string{a, long}, false)
	if err != nil || mixed[1] != single[0] {
		t.Fatal("multi-chunk embedding changed with request composition", err)
	}
}

func TestEmbeddingBatchesBoundAndPreserveInputs(t *testing.T) {
	inputs := map[string]string{}
	var keys []string
	for i := range 145 {
		key := fmt.Sprint(i)
		keys = append(keys, key)
		inputs[key] = strings.Repeat("ą", i+1)
	}
	inputs["12"] = strings.Repeat("x", 9200)
	seen := map[string]bool{}
	last := 0
	for _, batch := range embeddingBatches(keys, inputs) {
		size := 0
		for _, k := range batch {
			length := len(inputs[k])
			if seen[k] || length < last {
				t.Fatal(k, length, last)
			}
			seen[k] = true
			last = length
			size += length
		}
		if len(batch) > 64 || (size > 8192 && len(batch) != 1) {
			t.Fatal(len(batch), size)
		}
	}
	if len(seen) != len(inputs) {
		t.Fatal(len(seen))
	}
}

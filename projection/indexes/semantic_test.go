package indexes

import (
	"fmt"
	"math"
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
	if _, err := db.search(t.Context(), State{Model: "e5"}, "query", 2, false); err == nil {
		t.Fatal("cross-model search")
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

package schemas_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	schemas "github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/projection"
)

func TestPortableProjectionExample(t *testing.T) {
	data, err := os.ReadFile("projection-definition/projection.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = schemas.Validate("projection-definition", data); err != nil {
		t.Fatal(err)
	}
	r, err := projection.ParseRecipe(data)
	if err != nil {
		t.Fatal(err)
	}
	b, err := projection.Pack(r, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(b)
	if err = schemas.Validate("projection-bundle", raw); err != nil {
		t.Fatal(err)
	}
	if _, err = b.Compile(""); err != nil {
		t.Fatal(err)
	}
}

func TestDocumentedExample(t *testing.T) {
	read := func(filename string) []byte {
		t.Helper()
		data, err := os.ReadFile("example/" + filename)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	source := read("report.txt")
	structure := read("structure.json")
	delta := read("delta.json")
	for name, data := range map[string][]byte{"structure": structure, "delta": delta} {
		if err := schemas.Validate(name, data); err != nil {
			t.Fatal(err)
		}
		var record struct {
			Run struct {
				Source   string `json:"source_sha256"`
				Response string `json:"response_schema_sha256"`
				Stage    string `json:"stage"`
			}
		}
		if err := json.Unmarshal(data, &record); err != nil {
			t.Fatal(err)
		}
		frame, err := wire.FromJSON(data)
		if err != nil {
			t.Fatal(err)
		}
		fromFrame := record
		fromFrame.Run.Stage = ""
		if err := schemas.Decode(name, frame, &fromFrame); err != nil || fromFrame != record {
			t.Fatalf("wrong native record %s: %v", name, err)
		}
		bad, err := wire.Marshal(map[string]string{"schema": "invalid"})
		if err != nil {
			t.Fatal(err)
		}
		if err := schemas.Decode(name, bad, &fromFrame); err == nil || fromFrame != record {
			t.Fatalf("invalid record modified destination for %s", name)
		}
		schema, err := schemas.Response(record.Run.Stage)
		if err != nil {
			t.Fatal(err)
		}
		if record.Run.Source != fmt.Sprintf("%x", sha256.Sum256(source)) || record.Run.Response != fmt.Sprintf("%x", sha256.Sum256(schema)) {
			t.Fatalf("stale source or response schema in example %s", name)
		}
	}
	var d struct {
		Structure string `json:"structure_sha256"`
		Evidence  []struct {
			Start int    `json:"start_byte"`
			End   int    `json:"end_byte"`
			Quote string `json:"quote"`
		}
	}
	if err := json.Unmarshal(delta, &d); err != nil {
		t.Fatal(err)
	}
	if d.Structure != fmt.Sprintf("%x", sha256.Sum256(structure)) || len(d.Evidence) == 0 {
		t.Fatal("example delta does not reference the example structure and evidence")
	}
	for _, e := range d.Evidence {
		if e.Start < 0 || e.Start >= e.End || e.End > len(source) || string(source[e.Start:e.End]) != e.Quote {
			t.Errorf("example quotation does not match byte range %+v", e)
		}
	}
}

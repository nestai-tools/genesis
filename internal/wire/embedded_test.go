package wire

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestSharedVTablePadding(t *testing.T) {
	// "b" follows a shared vtable with a 22-byte width. Its string
	// starts directly after 20 occupied bytes, before the borrowed padding.
	in := []map[string]any{{"aaaa": int64(1), "z": "xxxx"}, {"aaaa": int64(2), "b": int64(3)}}
	f, err := Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	if err = Unmarshal(f, &out); err != nil || !reflect.DeepEqual(in, out) {
		t.Fatalf("shared vtable: %v %v", err, out)
	}
	rows, err := Rows(f)
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	var x struct {
		B int `json:"b"`
	}
	if err = rows[1].Decode(&x); err != nil || x.B != 3 {
		t.Fatal(x, err)
	}
	text, err := rows[1].Text()
	if err != nil || text != `{"aaaa":2,"b":3}` {
		t.Fatal(text, err)
	}
}

func TestEmbeddedFileAndReceipt(t *testing.T) {
	frame, err := Marshal([]map[string]int{{"a": 1}})
	if err != nil {
		t.Fatal(err)
	}
	input := map[string]string{"x.md": "# Grudzień", "x.gfb": string(frame)}
	blobs := FileBytes(input)
	if !reflect.DeepEqual(blobs.Strings(), input) {
		t.Fatal("binary contents changed")
	}
	type sample struct {
		Files   Blobs
		Receipt Payload
	}
	data, err := Marshal(sample{blobs, frame})
	if err != nil {
		t.Fatal(err)
	}
	var out sample
	if err = Unmarshal(data, &out); err != nil || !bytes.Equal(out.Receipt, frame) || !reflect.DeepEqual(out.Files, blobs) {
		t.Fatal(err)
	}
	text, err := json.Marshal(out.Receipt)
	if err != nil || string(text) != `[{"a":1}]` {
		t.Fatalf("%s %v", text, err)
	}
	var legacy Payload
	if err = json.Unmarshal(text, &legacy); err != nil || !Valid(legacy) || !Valid(frame) || Valid(frame[:len(frame)-1]) {
		t.Fatal("legacy receipt", err)
	}
}

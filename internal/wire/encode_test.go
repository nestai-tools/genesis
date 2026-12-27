package wire

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"
)

func TestFrame(t *testing.T) {
	type Header struct {
		Status string `json:"status"`
		Ignore string `json:"-"`
	}
	type msg struct {
		Header
		At       time.Time       `json:"when"`
		Items    []string        `json:"items"`
		Contents map[int]uint64  `json:"contents"`
		Nested   *Header         `json:"nested"`
		Empty    []int           `json:"empty"`
		Null     []int           `json:"null"`
		Data     []byte          `json:"data"`
		Config   json.RawMessage `json:"config"`
		Amount   int             `json:"amount,omitempty"`
		Price    float64
		Visible  bool
	}
	x := msg{Header{"ok", ""}, time.Now().UTC(), []string{"Łąka", "", "t\n"}, map[int]uint64{-3: math.MaxUint64, 8: 2}, &Header{"nested", ""}, []int{}, nil, []byte{0, 255}, json.RawMessage(`{"zero":false}`), 0, 1.3, true}
	data, err := Marshal(x)
	if err != nil {
		t.Fatal(err)
	}
	if !IsFrame(data) || bytes.Contains(data, []byte(`{"zero":false}`)) {
		t.Fatal("not a native frame")
	}
	next, err := Marshal(x)
	if err != nil || !bytes.Equal(data, next) {
		t.Fatal("nondeterministic")
	}
	var got msg
	if err := UnmarshalStrict(data, &got); err != nil || !reflect.DeepEqual(got, x) {
		t.Fatal(got, err)
	}
	var raw Element
	if err := Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	fields, err := raw.Object()
	if err != nil || len(fields) != 11 || fields["amount"].Valid() || fields["Ignore"].Valid() {
		t.Fatal(len(fields), err)
	}
	var status string
	if err := fields["status"].Decode(&status, true); err != nil || status != "ok" {
		t.Fatal(status, err)
	}
	if UnmarshalStrict(data, &Header{}) == nil {
		t.Fatal("ignored unknown field")
	}
	if Unmarshal(data, &Header{}) != nil {
		t.Fatal("partial decode")
	}
	for i := range data {
		if Unmarshal(data[:i], &got) == nil {
			t.Fatalf("truncated at %d", i)
		}
	}
	if Unmarshal(append(data, 0), &got) == nil {
		t.Fatal("trailing bytes")
	}
	bad := bytes.Clone(data)
	for i := 4; i < 8; i++ {
		bad[i] = 255
	}
	if Unmarshal(bad, &got) == nil {
		t.Fatal("bad offset")
	}
	if _, err := Marshal(math.NaN()); err == nil {
		t.Fatal("NaN")
	}
	cycle := map[string]any{}
	cycle["bad"] = cycle
	if _, err := Marshal(cycle); err == nil {
		t.Fatal("cycle")
	}
}
func FuzzDecode(f *testing.F) {
	b, _ := Marshal(map[string]any{"items": []any{nil, 5, 3.55, "Łąka", true}})
	f.Add(b)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 65536 {
			return
		}
		var value any
		if err := Unmarshal(data, &value); err == nil {
			if _, err = Marshal(value); err != nil {
				t.Fatal(err)
			}
		}
	})
}

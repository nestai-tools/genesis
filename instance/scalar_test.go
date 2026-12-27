package instance

import (
	"encoding/json"
	"testing"

	"github.com/nestai-tools/genesis/internal/wire"
)

func TestNativeInstanceValues(t *testing.T) {
	e := setup(t)
	d := basic()
	d.Fields["amount"] = Field{Type: "number", Label: "Kwota"}
	d.Fields["flag"] = Field{Type: "boolean", Label: "Uruchom"}
	d.Fields["count"] = Field{Type: "integer", Label: "Liczba"}
	create(t, e, d)
	const amount = "9007199254740993.000012300"
	frame, err := wire.Marshal(map[string]any{"amount": json.Number(amount), "count": 0, "flag": false, "x": "null"})
	if err != nil {
		t.Fatal(err)
	}
	req := Request{ID: "one", Revision: 1}
	if err := wire.Unmarshal(frame, &req.Values); err != nil {
		t.Fatal(err)
	}
	run(t, e, "update", req)
	got := run(t, e, "read", Request{})
	if len(got.Values) != 4 || got.Values["amount"].Data.Value() != json.Number(amount) ||
		got.Values["flag"].Data.Value() != false || got.Values["count"].Data.Value() != json.Number("0") ||
		got.Values["x"].Data.Value() != "null" {
		t.Fatal(got.Values)
	}
	for _, v := range got.Values {
		key, err := wire.Digest(v.Data)
		if err != nil || v.SHA != key {
			t.Fatal(v, err)
		}
	}
	same := run(t, e, "update", patch(t, 2, `{"amount":9007199254740993.0000123}`))
	if same.Status != "unchanged" {
		t.Fatal(same)
	}
	run(t, e, "update", Request{ID: "one", Revision: 2, Options: Options{Values: map[string]Scalar{"flag": {}}}})
	got = run(t, e, "read", Request{})
	if _, ok := got.Values["flag"]; ok || len(got.Values) != 3 {
		t.Fatal(got.Values)
	}
}

func TestScalarInputTypes(t *testing.T) {
	for _, x := range []any{"", nil, "10", true, false, json.Number("0"), json.Number("-0.0000"), json.Number("18446744073709551616")} {
		v, err := NewScalar(x)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := wire.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var decoded Scalar
		if err = wire.Unmarshal(encoded, &decoded); err != nil || v != decoded {
			t.Fatal(x, err, decoded)
		}
		export, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var copy Scalar
		if err = json.Unmarshal(export, &copy); err != nil || copy != v {
			t.Fatal(x, err, copy)
		}
	}
	for _, bad := range []any{[]int{1}, map[string]bool{"a": false}, []byte("ab")} {
		b, err := wire.Marshal(bad)
		if err != nil {
			t.Fatal(err)
		}
		if err = wire.Unmarshal(b, new(Scalar)); err == nil {
			t.Fatalf("accepted %T", bad)
		}
	}
	x, _ := NewScalar("10")
	n, _ := NewScalar(json.Number("10"))
	if equal(x, n) || equal(n, x) {
		t.Fatal("confused a quoted amount with a number")
	}
	if _, err := (Field{Type: "number"}).checkValue(x); err == nil {
		t.Fatal("accepted a string as a number")
	}
}

func TestLegacyDefinitionPin(t *testing.T) {
	value, _ := NewScalar(false)
	d := basic()
	d.Rules = []Rule{{Kind: "required_if", Target: "y", Inputs: []string{"x"}, Equals: value}}
	s := State{Definition: d}
	s.DefinitionSHA = legacyHash(d)
	if !s.validDefinition() {
		t.Fatal("lost previous pin")
	}
	s.DefinitionSHA = hash(d)
	if !s.validDefinition() {
		t.Fatal("lost native pin")
	}
	s.Definition.Rules[0].Equals = Scalar{}
	if s.validDefinition() {
		t.Fatal("ignored changed definition")
	}
}

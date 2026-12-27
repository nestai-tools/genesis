package wire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"unicode/utf8"
)

// Scalar is a nullable form value. Keep decimals exact and strings unquoted
// throughout a native read-modify-write cycle. Null means "remove the value".
type Scalar struct{ value any }

var scalarType = reflect.TypeFor[Scalar]()

func NewScalar(value any) (Scalar, error) {
	switch x := value.(type) {
	case nil, bool:
	case string:
		if !utf8.ValidString(x) {
			return Scalar{}, errInvalid
		}
	case json.Number:
		if !validDecimal.MatchString(string(x)) {
			return Scalar{}, errInvalid
		}
	default:
		return Scalar{}, errors.New("expected text, boolean, decimal or null")
	}
	return Scalar{value}, nil
}

func (s Scalar) Value() any   { return s.value }
func (s Scalar) IsZero() bool { return s.value == nil }
func (s Scalar) String() string {
	if s.value == nil {
		return ""
	}
	return fmt.Sprint(s.value)
}

func (s Scalar) MarshalJSON() ([]byte, error) { return json.Marshal(s.value) }
func (s *Scalar) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var x any
	if err := dec.Decode(&x); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return errInvalid
	}
	value, err := NewScalar(x)
	if err == nil {
		*s = value
	}
	return err
}

// Record holds a subtable that must be validated and consumed in a later
// step. Its native representation is the subtree itself, not a byte vector.
type Record []byte

var recordType = reflect.TypeFor[Record]()

func (r Record) MarshalJSON() ([]byte, error) { return Payload(r).MarshalJSON() }
func (r *Record) UnmarshalJSON(data []byte) error {
	v, err := FromJSON(data)
	if err == nil {
		*r = v
	}
	return err
}

// Package wire encodes Genesis records directly into typed FlatBuffers.
// A single length-prefixed frame also serves as a record in progress streams.
// Regenerate accessors from the two schemas with the Go backend of flatc.
//
//go:generate flatc --go message.fbs block.fbs
package wire

import (
	"bytes"
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	flatbuffers "github.com/google/flatbuffers/go"
	"github.com/nestai-tools/genesis/internal/wire/fb"
)

const MediaType = "application/vnd.genesis.flatbuffers"
const Identifier = "GNS1"
const maxDepth = 96

type field struct {
	name        string
	index       []int
	empty, zero bool
}
type record struct {
	fields []field
	byName map[string]field
}

var textMarshalerType = reflect.TypeFor[encoding.TextMarshaler]()
var types sync.Map
var rawType = reflect.TypeFor[json.RawMessage]()
var numberType = reflect.TypeFor[json.Number]()

// Reuse existing public field names. In particular do not expose internal
// fields containing the path of a workspace or the generator configuration.
func describe(t reflect.Type) *record {
	if v, ok := types.Load(t); ok {
		return v.(*record)
	}
	r := &record{byName: map[string]field{}}
	for _, f := range reflect.VisibleFields(t) {
		if len(f.Index) > 1 {
			parent := t
			skip := false
			for _, i := range f.Index[:len(f.Index)-1] {
				p := parent.Field(i)
				if n, _, _ := strings.Cut(p.Tag.Get("json"), ","); n != "" {
					skip = true
					break
				}
				parent = p.Type
				if parent.Kind() == reflect.Pointer {
					parent = parent.Elem()
				}
			}
			if skip {
				continue
			}
		}
		name, options, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" || !f.IsExported() {
			continue
		}
		if name == "" {
			if f.Anonymous && (f.Type.Kind() == reflect.Struct || f.Type.Kind() == reflect.Pointer && f.Type.Elem().Kind() == reflect.Struct) {
				continue
			}
			name = f.Name
		}
		opts := strings.Split(options, ",")
		item := field{name, f.Index, slices.Contains(opts, "omitempty"), slices.Contains(opts, "omitzero")}
		r.fields = append(r.fields, item)
		r.byName[name] = item
	}
	v, _ := types.LoadOrStore(t, r)
	return v.(*record)
}
func empty(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Map, reflect.Slice, reflect.Array, reflect.String:
		return v.Len() == 0
	case reflect.Struct:
		return false
	default:
		return v.IsZero()
	}
}

// A builder belongs to one encoder at a time. Never let a returned
// slice alias a recycled backing array or retain unbounded document data.
const maxPooledBytes = 1 << 20

var builders = sync.Pool{New: func() any { return flatbuffers.NewBuilder(1024) }}

func recycle(b *flatbuffers.Builder) {
	if cap(b.Bytes) > maxPooledBytes {
		return
	}
	b.Reset()
	builders.Put(b)
}

func build(b *flatbuffers.Builder, value any) ([]byte, error) {
	root, err := pack(b, reflect.ValueOf(value), "", 0)
	if err != nil {
		return nil, err
	}
	b.FinishSizePrefixedWithFileIdentifier(root, []byte(Identifier))
	return b.FinishedBytes(), nil
}

// Marshal is deterministic, including map key ordering. Text and byte
// vectors have distinct wire types. Nil and empty lists remain distinct.
func Marshal(value any) ([]byte, error) {
	b := builders.Get().(*flatbuffers.Builder)
	raw, err := build(b, value)
	if cap(b.Bytes) <= maxPooledBytes {
		raw = bytes.Clone(raw)
		recycle(b)
	}
	return raw, err
}

func Write(w io.Writer, value any) error {
	b := builders.Get().(*flatbuffers.Builder)
	defer recycle(b)
	data, err := build(b, value)
	if err != nil {
		return err
	}
	n, err := w.Write(data)
	if err == nil && n != len(data) {
		return io.ErrShortWrite
	}
	return err
}

func keyString(k reflect.Value) (string, error) {
	switch k.Kind() {
	case reflect.String:
		return k.String(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(k.Int(), 10), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(k.Uint(), 10), nil
	}
	return "", fmt.Errorf("unsupported map key %s", k.Type())
}

func pack(b *flatbuffers.Builder, v reflect.Value, name string, depth int) (flatbuffers.UOffsetT, error) {
	if depth > maxDepth {
		return 0, errors.New("FlatBuffer nesting limit")
	}
	for v.IsValid() && (v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer) {
		if v.IsNil() {
			v = reflect.Value{}
			break
		}
		v = v.Elem()
	}
	if v.IsValid() {
		switch {
		case (v.Kind() == reflect.Map || v.Kind() == reflect.Slice) && v.IsNil():
			v = reflect.Value{}
		case v.Type() == scalarType:
			return pack(b, reflect.ValueOf(v.Interface().(Scalar).value), name, depth)
		case v.Type() == recordType:
			var x any
			if err := Unmarshal(v.Bytes(), &x); err != nil {
				return 0, err
			}
			return pack(b, reflect.ValueOf(x), name, depth+1)
		case v.Type() == rawType:
			// RawMessage occurs at the external model/schema boundary. Materialize
			// the actual typed children rather than wrapping JSON in a binary blob.
			var value any
			if IsFrame(v.Bytes()) {
				if err := Unmarshal(v.Bytes(), &value); err != nil {
					return 0, err
				}
				return pack(b, reflect.ValueOf(value), name, depth+1)
			}
			dec := json.NewDecoder(bytes.NewReader(v.Bytes()))
			dec.UseNumber()
			if err := dec.Decode(&value); err != nil {
				return 0, err
			}
			if dec.Decode(new(any)) != io.EOF {
				return 0, errors.New("extra input after raw value")
			}
			return pack(b, reflect.ValueOf(value), name, depth+1)
		case v.Type() == numberType:
			n := v.Interface().(json.Number)
			if i, err := n.Int64(); err == nil && strconv.FormatInt(i, 10) == n.String() {
				v = reflect.ValueOf(i)
			} else if u, err := strconv.ParseUint(n.String(), 10, 64); err == nil && strconv.FormatUint(u, 10) == n.String() {
				v = reflect.ValueOf(u)
			} else {
				// Non-integer model values and high-precision instance amounts
				// retain their scale instead of being rounded through float64.
				if !validDecimal.MatchString(n.String()) {
					return 0, errors.New("invalid decimal")
				}
			}
		case v.Kind() == reflect.Struct && v.CanInterface() && v.Type().Implements(textMarshalerType):
			val, err := v.Interface().(encoding.TextMarshaler).MarshalText()
			if err != nil {
				return 0, err
			}
			v = reflect.ValueOf(string(val))
		}
	}
	var kind fb.Kind
	// Keep offsets for typical records on the stack. Bigger arrays use a
	// bounded allocation of their own, independent of the builder pool.
	var local [16]flatbuffers.UOffsetT
	children := local[:0]
	reserve := func(n int) {
		if n > len(local) {
			children = make([]flatbuffers.UOffsetT, 0, n)
		}
	}
	var payload, key flatbuffers.UOffsetT
	if depth > 0 && name != "" {
		if !utf8.ValidString(name) {
			return 0, errors.New("invalid UTF-8 field")
		}
		key = b.CreateSharedString(name)
	}
	push := func(k string, child reflect.Value) error {
		pos, err := pack(b, child, k, depth+1)
		if err != nil {
			return err
		}
		children = append(children, pos)
		return nil
	}
	switch v.Kind() {
	case reflect.Invalid:
		kind = fb.KindNull
	case reflect.Bool:
		kind = fb.KindBool
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		kind = fb.KindInteger
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		kind = fb.KindUnsigned
	case reflect.Float32, reflect.Float64:
		if math.IsInf(v.Float(), 0) || math.IsNaN(v.Float()) {
			return 0, errors.New("nonfinite float")
		}
		kind = fb.KindReal
	case reflect.String:
		if !utf8.ValidString(v.String()) {
			return 0, errors.New("invalid UTF-8 text")
		}
		kind = fb.KindText
		if v.Type() == numberType {
			kind = fb.KindDecimal
		}
		payload = b.CreateString(v.String())
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.Type().Elem().Kind() == reflect.Uint8 {
			kind = fb.KindBinary
			payload = b.CreateByteVector(v.Bytes())
			break
		}
		kind = fb.KindArray
		reserve(v.Len())
		for i := range v.Len() {
			if err := push("", v.Index(i)); err != nil {
				return 0, err
			}
		}
	case reflect.Map:
		kind = fb.KindObject
		keys := make([]string, 0, v.Len())
		byName := make(map[string]reflect.Value, v.Len())
		for it := v.MapRange(); it.Next(); {
			k, err := keyString(it.Key())
			if err != nil {
				return 0, err
			}
			keys = append(keys, k)
			byName[k] = it.Value()
		}
		slices.Sort(keys)
		reserve(len(keys))
		for _, k := range keys {
			if err := push(k, byName[k]); err != nil {
				return 0, err
			}
		}
	case reflect.Struct:
		kind = fb.KindObject
		spec := describe(v.Type())
		reserve(len(spec.fields))
		for _, f := range spec.fields {
			val, err := v.FieldByIndexErr(f.index)
			if err != nil || f.empty && empty(val) || f.zero && val.IsZero() {
				continue
			}
			if err := push(f.name, val); err != nil {
				return 0, fmt.Errorf("%s: %w", f.name, err)
			}
		}
	default:
		return 0, fmt.Errorf("unsupported FlatBuffer value %s", v.Type())
	}
	if kind == fb.KindObject || kind == fb.KindArray {
		fb.ValueStartChildrenVector(b, len(children))
		for i := len(children) - 1; i >= 0; i-- {
			b.PrependUOffsetT(children[i])
		}
		payload = b.EndVector(len(children))
	}
	fb.ValueStart(b)
	if key != 0 {
		fb.ValueAddName(b, key)
	}
	fb.ValueAddKind(b, kind)
	switch kind {
	case fb.KindBool:
		fb.ValueAddFlag(b, v.Bool())
	case fb.KindInteger:
		fb.ValueAddInteger(b, v.Int())
	case fb.KindUnsigned:
		fb.ValueAddNatural(b, v.Uint())
	case fb.KindReal:
		fb.ValueAddReal(b, v.Float())
	case fb.KindText, fb.KindDecimal:
		fb.ValueAddText(b, payload)
	case fb.KindBinary:
		fb.ValueAddData(b, payload)
	case fb.KindObject, fb.KindArray:
		fb.ValueAddChildren(b, payload)
	}
	return fb.ValueEnd(b), nil
}

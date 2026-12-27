package wire

import (
	"bytes"
	"encoding"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nestai-tools/genesis/internal/wire/fb"
)

var validDecimal = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)
var errInvalid = errors.New("invalid Genesis FlatBuffer")

// Element borrows the underlying frame. It is useful for protocol envelopes
// whose payload type is determined by another field, such as an action ID.
type Element struct{ value fb.Value }

func (e Element) Valid() bool { return e.value.Table().Bytes != nil }
func (e Element) Missing() bool {
	return !e.Valid() || e.value.Kind() == fb.KindNull || e.value.Kind() == fb.KindText && len(e.value.Text()) == 0
}
func (e Element) Object() (map[string]Element, error) {
	if !e.Valid() || e.value.Kind() != fb.KindObject {
		return nil, errInvalid
	}
	fields := map[string]Element{}
	for n := range e.value.ChildrenLength() {
		var child fb.Value
		e.value.Children(&child, n)
		fields[string(child.Name())] = Element{child}
	}
	return fields, nil
}

func IsFrame(data []byte) bool {
	return len(data) >= 16 && string(data[8:12]) == Identifier && uint64(binary.LittleEndian.Uint32(data)) == uint64(len(data)-4)
}

// Unmarshal accepts exactly one complete frame. Bound all walks and allocations
// before exposing a view, including when a later consumer skips a field.
func Unmarshal(data []byte, dst any) error       { return read(data, dst, false) }
func UnmarshalStrict(data []byte, dst any) error { return read(data, dst, true) }

func read(data []byte, dst any, strict bool) (err error) {
	if !IsFrame(data) {
		return errInvalid
	}
	defer func() {
		if recover() != nil {
			err = errInvalid
		}
	}()
	if uint64(binary.LittleEndian.Uint32(data[4:]))+8 > uint64(len(data)) {
		return errInvalid
	}
	root := fb.GetRootAsValue(data, 4)

	budget := int64(len(data)) * 8
	if err = check(*root, 0, &budget); err != nil {
		return err
	}
	if len(root.Name()) != 0 {
		return errInvalid
	}
	return (Element{*root}).Decode(dst, strict)
}

// Pass the small table handle by value in recursive walks. Passing a
// pointer to a loop-local child makes it escape for every visited field.
func check(v fb.Value, depth int, budget *int64) error {
	if depth > maxDepth || !validTable(&v) {
		return errInvalid
	}
	field := v.Name()
	*budget -= 16 + int64(len(field))
	if *budget < 0 || !utf8.Valid(field) {
		return errInvalid
	}
	switch v.Kind() {
	case fb.KindArray, fb.KindObject:
		count := v.ChildrenLength()
		if int64(count) > *budget/16 || count < 0 {
			return errInvalid
		}
		object := v.Kind() == fb.KindObject
		var short [8][]byte
		var seen map[string]struct{}
		if object && count > len(short) {
			seen = make(map[string]struct{}, min(count, 128))
		}
		for i := range count {
			var child fb.Value
			if !v.Children(&child, i) || child.Table().Pos <= v.Table().Pos {
				return errInvalid
			}
			if err := check(child, depth+1, budget); err != nil {
				return err
			}
			if seen != nil {
				name := string(child.Name())
				if _, ok := seen[name]; ok {
					return fmt.Errorf("%w: repeated field", errInvalid)
				}
				seen[name] = struct{}{}
			} else if object {
				key := child.Name()
				for _, prev := range short[:i] {
					if bytes.Equal(prev, key) {
						return fmt.Errorf("%w: repeated field", errInvalid)
					}
				}
				short[i] = key
			} else if len(child.Name()) != 0 {
				return errInvalid
			}
		}
	case fb.KindText, fb.KindDecimal:
		s := v.Text()
		*budget -= int64(len(s))
		if s == nil || *budget < 0 || !utf8.Valid(s) || v.Kind() == fb.KindDecimal && !validDecimal.Match(s) {
			return errInvalid
		}
	case fb.KindBinary:
		b := v.DataBytes()
		*budget -= int64(len(b))
		if b == nil || *budget < 0 {
			return errInvalid
		}
	case fb.KindReal:
		if math.IsInf(v.Real(), 0) || math.IsNaN(v.Real()) {
			return errInvalid
		}
	case fb.KindInteger:
		_ = v.Integer()
	case fb.KindUnsigned:
		_ = v.Natural()
	case fb.KindBool:
		_ = v.Flag()
	}
	return nil
}

func (e Element) Decode(dst any, strict bool) (err error) {
	v := reflect.ValueOf(dst)
	if !e.Valid() || v.Kind() != reflect.Pointer || v.IsNil() {
		return errInvalid
	}
	defer func() {
		if recover() != nil {
			err = errInvalid
		}
	}()
	tmp := reflect.New(v.Elem().Type()).Elem()
	if err = assign(tmp, e.value, strict); err == nil {
		v.Elem().Set(tmp)
	}
	return err
}

// SchemaValue makes the object graph expected by gojsonschema's RawLoader.
// The caller can still decode e into a typed record without verifying the
// input again. Keep the underlying frame immutable for the life of e.
func (e Element) SchemaValue() (any, error) {
	if !e.Valid() {
		return nil, errInvalid
	}
	return materialize(e.value, true)
}

func materialize(n fb.Value, schema bool) (any, error) {
	switch n.Kind() {
	case fb.KindObject:
		m := make(map[string]any, n.ChildrenLength())
		for i := range n.ChildrenLength() {
			var child fb.Value
			n.Children(&child, i)
			item, err := materialize(child, schema)
			if err != nil {
				return nil, err
			}
			m[string(child.Name())] = item
		}
		return m, nil
	case fb.KindArray:
		a := make([]any, n.ChildrenLength())
		for i := range a {
			var child fb.Value
			n.Children(&child, i)
			item, err := materialize(child, schema)
			if err != nil {
				return nil, err
			}
			a[i] = item
		}
		return a, nil
	case fb.KindNull:
		return nil, nil
	case fb.KindDecimal:
		return json.Number(n.Text()), nil
	case fb.KindText:
		return string(n.Text()), nil
	case fb.KindBinary:
		if schema {
			return nil, errors.New("byte vector in schema record")
		}
		return bytes.Clone(n.DataBytes()), nil
	case fb.KindBool:
		return n.Flag(), nil
	case fb.KindReal:
		if schema {
			return json.Number(strconv.FormatFloat(n.Real(), 'g', -1, 64)), nil
		}
		return n.Real(), nil
	case fb.KindInteger:
		if schema {
			return json.Number(strconv.FormatInt(n.Integer(), 10)), nil
		}
		return n.Integer(), nil
	case fb.KindUnsigned:
		if schema {
			return json.Number(strconv.FormatUint(n.Natural(), 10)), nil
		}
		return n.Natural(), nil
	default:
		return nil, errInvalid
	}
}

var elementType = reflect.TypeFor[Element]()

func assign(v reflect.Value, n fb.Value, strict bool) error {
	if v.Type() == elementType {
		v.Set(reflect.ValueOf(Element{n}))
		return nil
	}
	if v.Type() == scalarType {
		if n.Kind() == fb.KindObject || n.Kind() == fb.KindArray {
			return errInvalid
		}
		x, err := materialize(n, true)
		if err != nil {
			return err
		}
		s, err := NewScalar(x)
		if err == nil {
			v.Set(reflect.ValueOf(s))
		}
		return err
	}
	if v.Type() == recordType {
		if n.Kind() == fb.KindNull {
			return nil
		}
		data, err := (Element{n}).Frame()
		if err == nil {
			v.SetBytes(data)
		}
		return err
	}
	if v.Type() == rawType {
		// Only for payloads handed to a provider or the JSON Schema validator.
		var decoded any
		if err := assign(reflect.ValueOf(&decoded).Elem(), n, false); err != nil {
			return err
		}
		data, err := json.Marshal(decoded)
		if err == nil {
			v.SetBytes(data)
		}
		return err
	}
	if n.Kind() == fb.KindNull {
		return nil
	}
	if v.Kind() == reflect.Pointer {
		v.Set(reflect.New(v.Type().Elem()))
		return assign(v.Elem(), n, strict)
	}
	if v.Type() == numberType {
		switch n.Kind() {
		case fb.KindInteger:
			v.SetString(strconv.FormatInt(n.Integer(), 10))
		case fb.KindUnsigned:
			v.SetString(strconv.FormatUint(n.Natural(), 10))
		case fb.KindDecimal:
			v.SetString(string(n.Text()))
		case fb.KindReal:
			v.SetString(strconv.FormatFloat(n.Real(), 'g', -1, 64))
		default:
			return errInvalid
		}
		return nil
	}
	if v.Kind() == reflect.Interface && v.NumMethod() == 0 {
		x, err := materialize(n, false)
		if err == nil {
			v.Set(reflect.ValueOf(x))
		}
		return err
	}
	if n.Kind() == fb.KindText && v.CanAddr() && v.Addr().CanInterface() {
		if t, ok := v.Addr().Interface().(encoding.TextUnmarshaler); ok {
			return t.UnmarshalText(n.Text())
		}
	}
	switch v.Kind() {
	case reflect.Bool:
		if n.Kind() != fb.KindBool {
			return errInvalid
		}
		v.SetBool(n.Flag())
	case reflect.String:
		if n.Kind() != fb.KindText {
			return errInvalid
		}
		v.SetString(string(n.Text()))
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		var val int64
		switch n.Kind() {
		case fb.KindInteger:
			val = n.Integer()
		case fb.KindUnsigned:
			if n.Natural() > math.MaxInt64 {
				return errInvalid
			}
			val = int64(n.Natural())
		default:
			return errInvalid
		}
		if v.OverflowInt(val) {
			return errInvalid
		}
		v.SetInt(val)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		var val uint64
		switch n.Kind() {
		case fb.KindUnsigned:
			val = n.Natural()
		case fb.KindInteger:
			if n.Integer() < 0 {
				return errInvalid
			}
			val = uint64(n.Integer())
		default:
			return errInvalid
		}
		if v.OverflowUint(val) {
			return errInvalid
		}
		v.SetUint(val)
	case reflect.Float32, reflect.Float64:
		var f float64
		switch n.Kind() {
		case fb.KindReal:
			f = n.Real()
		case fb.KindDecimal:
			value, err := strconv.ParseFloat(string(n.Text()), v.Type().Bits())
			if err != nil {
				return err
			}
			f = value
		case fb.KindInteger:
			f = float64(n.Integer())
		case fb.KindUnsigned:
			f = float64(n.Natural())
		default:
			return errInvalid
		}
		if v.OverflowFloat(f) {
			return errInvalid
		}
		v.SetFloat(f)
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.Type().Elem().Kind() == reflect.Uint8 && n.Kind() == fb.KindBinary {
			v.SetBytes(bytes.Clone(n.DataBytes()))
			return nil
		}
		if n.Kind() != fb.KindArray {
			return errInvalid
		}
		count := n.ChildrenLength()
		if v.Kind() == reflect.Slice {
			// Avoid allocating a large slice of structs for a malformed vector of scalars.
			if count > 0 && v.Type().Elem().Size() > uintptr(512<<20)/uintptr(count) {
				return errInvalid
			}
			v.Set(reflect.MakeSlice(v.Type(), count, count))
		} else if v.Len() != count {
			return errInvalid
		}
		for i := range count {
			var child fb.Value
			n.Children(&child, i)
			if err := assign(v.Index(i), child, strict); err != nil {
				return err
			}
		}
	case reflect.Map:
		if n.Kind() != fb.KindObject {
			return errInvalid
		}
		v.Set(reflect.MakeMap(v.Type()))
		for i := range n.ChildrenLength() {
			var child fb.Value
			n.Children(&child, i)
			k := reflect.New(v.Type().Key()).Elem()
			key := string(child.Name())
			switch k.Kind() {
			case reflect.String:
				k.SetString(key)
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				num, err := strconv.ParseInt(key, 10, k.Type().Bits())
				if err != nil {
					return errInvalid
				}
				k.SetInt(num)
			case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
				num, err := strconv.ParseUint(key, 10, k.Type().Bits())
				if err != nil {
					return errInvalid
				}
				k.SetUint(num)
			default:
				return errInvalid
			}
			if v.MapIndex(k).IsValid() {
				return errInvalid
			}
			value := reflect.New(v.Type().Elem()).Elem()
			if err := assign(value, child, strict); err != nil {
				return err
			}
			v.SetMapIndex(k, value)
		}
	case reflect.Struct:
		if n.Kind() != fb.KindObject {
			return errInvalid
		}
		spec := describe(v.Type())
		for i := range n.ChildrenLength() {
			var child fb.Value
			n.Children(&child, i)
			f, ok := spec.byName[string(child.Name())]
			if !ok && !strict {
				for _, other := range spec.fields {
					if strings.EqualFold(string(child.Name()), other.name) {
						f, ok = other, true
						break
					}
				}
			}
			if !ok {
				if strict {
					return fmt.Errorf("unknown field %q", child.Name())
				}
				continue
			}
			dst := v
			for _, index := range f.index {
				if dst.Kind() == reflect.Pointer {
					if dst.IsNil() {
						dst.Set(reflect.New(dst.Type().Elem()))
					}
					dst = dst.Elem()
				}
				dst = dst.Field(index)
			}
			if err := assign(dst, child, strict); err != nil {
				return fmt.Errorf("%s: %w", child.Name(), err)
			}
		}
	default:
		return fmt.Errorf("unsupported FlatBuffer target %s", v.Type())
	}
	return nil
}

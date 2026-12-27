package instance

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nestai-tools/genesis/docs/GenesisSchemas"
	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/nestai-tools/genesis/projection"
)

const Schema = "genesis.instance/v1"

var identifier = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$")

func decode(raw []byte, v any) error {
	if wire.IsFrame(raw) {
		return wire.UnmarshalStrict(raw, v)
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("expected one JSON value")
	}
	return nil
}

func ParseDefinition(raw []byte) (Definition, error) {
	var d Definition
	if err := decode(raw, &d); err != nil {
		return d, err
	}
	if err := schemas.Validate("instance", raw); err != nil {
		return d, err
	}
	return d, d.Check()
}

func publishedTable(p projection.Published, name string) string {
	for _, ext := range []string{wire.Extension, ".json"} {
		if p.Files[name+ext] != "" {
			return name + ext
		}
	}
	return ""
}
func hasDefinition(p projection.Published) bool {
	return publishedTable(p, "instance") != "" || publishedTable(p, "fields") != ""
}
func definition(p projection.Published, supplied *Definition) (Definition, error) {
	var d Definition
	instanceFile, fieldsFile := publishedTable(p, "instance"), publishedTable(p, "fields")
	switch {
	case instanceFile != "":
		if supplied != nil {
			return d, fmt.Errorf("the published %s owns the schema", instanceFile)
		}
		var err error
		d, err = ParseDefinition([]byte(p.Files[instanceFile]))
		if err != nil {
			return d, err
		}
	case supplied != nil:
		d = *supplied
	case fieldsFile != "":
		// Portable table output of grants.fields and similar recipes.
		var rows []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		}
		if err := wire.Decode([]byte(p.Files[fieldsFile]), &rows); err != nil {
			return d, err
		}
		d = Definition{Schema: Schema, Fields: map[string]Field{}}
		for _, row := range rows {
			if _, exists := d.Fields[row.ID]; exists {
				return d, errors.New("duplicate field id")
			}
			d.Fields[row.ID] = Field{Label: row.Label, Type: "string", Sources: []string{fieldsFile + "#" + row.ID}}
		}
	default:
		base, err := PublishedGraph(p)
		if err != nil {
			return d, err
		}
		if len(base.Nodes) == 0 {
			return d, errors.New("provide a definition or publish instance.gfb, fields.gfb or a graph")
		}
		d = Definition{Schema: Schema, GraphOnly: true, Extraction: "off", Fields: map[string]Field{}}
	}
	if err := d.Check(); err != nil {
		return d, err
	}
	src := sources(p)
	for _, f := range d.Fields {
		for _, ref := range f.Sources {
			if _, err := src.read(ref); err != nil {
				return d, err
			}
		}
	}
	return d, nil
}

func (d Definition) Check() error {
	if d.GraphOnly && (len(d.Fields) != 0 || len(d.Rules) > 0 || d.Extraction != "" && d.Extraction != "off") {
		return errors.New("graph-only instances have no form fields, rules or extraction")
	}
	if d.Schema != Schema || len(d.Fields) == 0 && !d.GraphOnly || len(d.Fields) > 4096 || len(d.Rules) > 4096 {
		return errors.New("invalid or empty genesis.instance/v1 definition")
	}
	switch d.Extraction {
	case "", "off", "on-demand", "on-complete", "background":
	default:
		return errors.New("invalid extraction policy")
	}
	for id, f := range d.Fields {
		if !identifier.MatchString(id) || strings.TrimSpace(f.Label) == "" || f.Group != "" && !identifier.MatchString(f.Group) {
			return fmt.Errorf("invalid field %q", id)
		}
		switch f.Type {
		case "number", "integer", "string", "boolean", "date":
		default:
			return fmt.Errorf("%s: invalid field type", id)
		}
		if f.MinLength < 0 || f.MaxLength < 0 || f.MaxLength > 0 && f.MaxLength < f.MinLength || (len(f.Enum) > 0 || f.MinLength+f.MaxLength != 0) && f.Type != "string" {
			return fmt.Errorf("%s: invalid text constraints", id)
		}
		if f.Min != nil || f.Max != nil {
			if !numeric(f.Type) || f.Min != nil && decimal(f.Min.String()) == nil || f.Max != nil && decimal(f.Max.String()) == nil || f.Min != nil && f.Max != nil && decimal(f.Min.String()).Cmp(decimal(f.Max.String())) > 0 {
				return fmt.Errorf("%s: invalid numeric constraints", id)
			}
		}
		seen := map[string]bool{}
		for _, dep := range f.DependsOn {
			if _, ok := d.Fields[dep]; !ok || dep == id || seen[dep] {
				return fmt.Errorf("%s: invalid dependency %q", id, dep)
			}
			seen[dep] = true
		}
	}
	for _, r := range d.Rules {
		dst, ok := d.Fields[r.Target]
		if !ok || len(r.Inputs) == 0 || r.Kind != "sum" && len(r.Inputs) != 1 || r.Kind != "required_if" && !r.Equals.IsZero() {
			return errors.New("invalid rule target or arity")
		}
		for i, key := range r.Inputs {
			f, ok := d.Fields[key]
			if !ok || key == r.Target || slices.Contains(r.Inputs[:i], key) {
				return fmt.Errorf("invalid input %q", key)
			}
			if f.Group != "" && f.Group != dst.Group && !(r.Kind == "sum" && dst.Group == "") {
				return errors.New("ambiguous rule across repeat groups")
			}
			switch r.Kind {
			case "sum":
				if !numeric(dst.Type) || !numeric(f.Type) {
					return errors.New("sum requires numeric fields")
				}
			case "before", "after":
				if dst.Type != "date" || f.Type != "date" {
					return errors.New("date rule requires dates")
				}
			case "equal":
				if f.Type != dst.Type {
					return errors.New("different types in equality rule")
				}
			case "required_if":
				if _, err := f.checkValue(r.Equals); err != nil {
					return errors.New("invalid required_if condition")
				}
			default:
				return fmt.Errorf("unknown rule %q", r.Kind)
			}
		}
	}
	return (&State{Definition: d}).checkGraphSize()
}

func numeric(t string) bool { return t == "number" || t == "integer" }

var decimalLiteral = regexp.MustCompile("^-?(0|[1-9][0-9]*)([.][0-9]+)?$")

func decimal(v string) *big.Rat {
	// Bound the exponent as well as input length before parsing untrusted JSON.
	if len(v) > 96 || !decimalLiteral.MatchString(v) {
		return nil
	}
	n, ok := new(big.Rat).SetString(v)
	if !ok {
		return nil
	}
	return n
}

func (d Definition) field(path string) (Field, error) {
	key, row, repeated := strings.Cut(path, "/")
	f, ok := d.Fields[key]
	if !ok || repeated != (f.Group != "") || repeated && !identifier.MatchString(row) {
		return f, fmt.Errorf("unknown field or invalid repeat key %q", path)
	}
	return f, nil
}

func (f Field) checkValue(val Scalar) (Scalar, error) {
	switch f.Type {
	case "number", "integer":
		amount, _ := val.Value().(json.Number)
		n := decimal(string(amount))
		if n == nil || f.Type == "integer" && !n.IsInt() {
			return Scalar{}, errors.New("expected a decimal number of the declared type")
		}
		if f.Min != nil && n.Cmp(decimal(f.Min.String())) < 0 || f.Max != nil && n.Cmp(decimal(f.Max.String())) > 0 {
			return Scalar{}, errors.New("number outside limits")
		}
	case "boolean":
		if _, ok := val.Value().(bool); !ok {
			return Scalar{}, errors.New("expected boolean")
		}
	case "string", "date":
		s, ok := val.Value().(string)
		if !ok {
			return Scalar{}, errors.New("expected text")
		}
		if f.Type == "date" {
			if _, err := time.Parse("2006-01-02", s); err != nil {
				return Scalar{}, errors.New("expected YYYY-MM-DD")
			}
		}
		n := utf8.RuneCountInString(s)
		if f.MaxLength > 0 && n > f.MaxLength || n < f.MinLength || len(f.Enum) > 0 && !slices.Contains(f.Enum, s) {
			return Scalar{}, errors.New("text outside limits or choices")
		}
	default:
		return Scalar{}, errors.New("invalid field type")
	}
	return val, nil
}

func equal(a, b Scalar) bool {
	if x, ok := a.Value().(json.Number); ok {
		y, ok := b.Value().(json.Number)
		n, m := decimal(string(x)), decimal(string(y))
		return ok && n != nil && m != nil && n.Cmp(m) == 0
	}
	return a == b
}
func textOf(v Value) string { return v.Data.String() }

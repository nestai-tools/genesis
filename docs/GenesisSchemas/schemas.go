// Package schemas embeds and validates Genesis Knowledge Schema v1 offline.
package schemas

import (
	"embed"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/nestai-tools/genesis/internal/wire"
	"github.com/xeipuuv/gojsonschema"
)

//go:embed */schema.json */response.schema.json
var files embed.FS

func Response(stage string) (json.RawMessage, error) {
	switch stage {
	case "schema-combined-review":
		local, err := Response("schema-review")
		if err != nil {
			return nil, err
		}
		global, err := Response("schema-global-review")
		if err != nil {
			return nil, err
		}
		return extendResponse(local, "global", global, true)
	case "structure-scan":
		layout, err := Response("structure")
		if err != nil {
			return nil, err
		}
		scan, err := Response("schema-discovery")
		if err != nil {
			return nil, err
		}
		var def struct {
			Properties struct{ Proposals, Occurrences json.RawMessage }
		}
		if err := json.Unmarshal(scan, &def); err != nil {
			return nil, err
		}
		nested := json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{"complete":{"type":"boolean"},"candidates":%s,"occurrences":%s},"required":["complete","candidates"],"additionalProperties":false}`, def.Properties.Proposals, def.Properties.Occurrences))
		return extendResponse(layout, "schema_scan", nested, false)
	case "discovery-pack":
		one, err := Response("discovery")
		if err != nil {
			return nil, err
		}
		return json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{"comparisons":{"type":"array","minItems":2,"maxItems":4,"items":{"type":"object","properties":{"id":{"type":"integer"},"answer":%s},"required":["id","answer"],"additionalProperties":false}}},"required":["comparisons"],"additionalProperties":false}`, one)), nil
	case "projection-enhance":
		return files.ReadFile("projection-design/response.schema.json")
	case "structural-global-review", "structural-discovery", "refine-discover", "refine-review", "instance-context", "instance-extract", "instance-validate", "instance-ask", "instance-generate", "instance-suggest", "projection-design", "projection-review":
		return files.ReadFile(stage + "/response.schema.json")
	case "structural-global-verify", "structural-discovery-review", "temporal-discovery-review":
		return files.ReadFile("temporal-review/response.schema.json")
	case "schema-global-review", "schema-discovery", "schema-review", "research-plan", "research-verify", "ask-plan", "ask-hybrid-plan", "ask", "crosscheck", "crosscheck-review", "knowledge-batch", "knowledge-delta", "discovery", "discovery-review", "ask-inferred", "ask-reviewed", "temporal", "temporal-review", "temporal-discovery", "reconcile":
		return files.ReadFile(stage + "/response.schema.json")
	case "structure":
		return files.ReadFile("structure/response.schema.json")
	case "knowledge", "schema-enrich":
		return files.ReadFile("delta/response.schema.json")
	case "review":
		return files.ReadFile("review/response.schema.json")
	case "media":
		return files.ReadFile("media/response.schema.json")
	default:
		return nil, fmt.Errorf("unknown stage %q", stage)
	}
}

// Compose optional extensions from the same contracts used by standalone tasks.
func extendResponse(base json.RawMessage, key string, nested json.RawMessage, required bool) (json.RawMessage, error) {
	var v map[string]any
	if err := json.Unmarshal(base, &v); err != nil {
		return nil, err
	}
	v["properties"].(map[string]any)[key] = nested
	if required {
		v["required"] = append(v["required"].([]any), key)
	}
	return json.Marshal(v)
}

var compiled = sync.OnceValues(func() (map[string]*gojsonschema.Schema, error) {
	loader := gojsonschema.NewSchemaLoader()
	names := []string{"instance", "projection-definition", "projection-bundle", "profile", "artifact", "mention", "assertion", "relation", "evidence", "run", "structure", "delta", "review", "media", "media-context", "knowledge-delta", "discovery", "event", "structural-discovery", "temporal", "temporal-discovery", "reconcile"}
	for _, name := range names {
		data, err := files.ReadFile(name + "/schema.json")
		if err != nil {
			return nil, err
		}
		if err := loader.AddSchemas(gojsonschema.NewBytesLoader(data)); err != nil {
			return nil, err
		}
	}
	out := map[string]*gojsonschema.Schema{}
	for _, name := range names {
		schema, err := loader.Compile(gojsonschema.NewReferenceLoader("urn:genesis:v1:" + name))
		if err != nil {
			return nil, err
		}
		out[name] = schema
	}
	for _, stage := range []string{"schema-combined-review", "structure-scan", "discovery-pack", "structural-global-review", "structural-global-verify", "structural-discovery", "structural-discovery-review", "refine-discover", "refine-review", "instance-context", "instance-extract", "instance-validate", "instance-ask", "instance-generate", "instance-suggest", "projection-design", "projection-enhance", "projection-review", "schema-global-review", "schema-discovery", "schema-review", "schema-enrich", "structure", "knowledge", "review", "media", "research-plan", "research-verify", "ask-plan", "ask-hybrid-plan", "ask", "crosscheck", "crosscheck-review", "knowledge-batch", "knowledge-delta", "discovery", "discovery-review", "ask-inferred", "ask-reviewed", "temporal", "temporal-review", "temporal-discovery", "temporal-discovery-review", "reconcile"} {
		data, err := Response(stage)
		if err != nil {
			return nil, err
		}
		schema, err := gojsonschema.NewSchema(gojsonschema.NewBytesLoader(data))
		if err != nil {
			return nil, err
		}
		out[stage+".response"] = schema
	}
	return out, nil
})

// Violation exposes the failed schema rule separately from a message which
// may contain submitted values. Callers must still check field names.
type Violation struct {
	Field, Rule string
	message     string
}

func (v *Violation) Error() string { return v.message }

func Validate(name string, data []byte) error {
	return Decode(name, data, nil)
}

// Decode validates a complete record before filling dst. A FlatBuffer is
// verified once even when both schema validation and a typed view are needed.
func Decode(name string, data []byte, dst any) error {
	all, err := compiled()
	if err != nil {
		return err
	}
	schema := all[name]
	if schema == nil {
		return fmt.Errorf("unknown schema %q", name)
	}
	var loader gojsonschema.JSONLoader
	var record wire.Element
	if wire.IsFrame(data) {
		if err := wire.Unmarshal(data, &record); err != nil {
			return err
		}
		value, err := record.SchemaValue()
		if err != nil {
			return err
		}
		loader = gojsonschema.NewRawLoader(value)
	} else {
		if !json.Valid(data) {
			return fmt.Errorf("invalid %s JSON", name)
		}
		loader = gojsonschema.NewBytesLoader(data)
	}
	result, err := schema.Validate(loader)
	if err != nil {
		return err
	}
	if !result.Valid() {
		first := result.Errors()[0]
		field := first.Field()
		if first.Type() == "required" {
			if key, ok := first.Details()["property"].(string); ok {
				if field == "(root)" {
					field = key
				} else {
					field += "." + key
				}
			}
		}
		return &Violation{Field: field, Rule: first.Type(), message: fmt.Sprintf("%s: %s", name, first)}
	}
	if dst == nil {
		return nil
	}
	if record.Valid() {
		return record.Decode(dst, false)
	}
	return json.Unmarshal(data, dst)
}

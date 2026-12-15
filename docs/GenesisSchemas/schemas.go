// Package schemas embeds and validates Genesis Knowledge Schema v1 offline.
package schemas

import (
	"embed"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/xeipuuv/gojsonschema"
)

//go:embed */schema.json */response.schema.json
var files embed.FS

func Response(stage string) (json.RawMessage, error) {
	switch stage {
	case "ask-plan", "ask":
		return files.ReadFile(stage + "/response.schema.json")
	case "structure":
		return files.ReadFile("structure/response.schema.json")
	case "knowledge":
		return files.ReadFile("delta/response.schema.json")
	case "review":
		return files.ReadFile("review/response.schema.json")
	case "media":
		return files.ReadFile("media/response.schema.json")
	default:
		return nil, fmt.Errorf("unknown stage %q", stage)
	}
}

var compiled = sync.OnceValues(func() (map[string]*gojsonschema.Schema, error) {
	loader := gojsonschema.NewSchemaLoader()
	names := []string{"artifact", "mention", "assertion", "relation", "evidence", "run", "structure", "delta", "review", "media", "media-context"}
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
	for _, stage := range []string{"structure", "knowledge", "review", "media", "ask-plan", "ask"} {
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

func Validate(name string, data []byte) error {
	all, err := compiled()
	if err != nil {
		return err
	}
	schema := all[name]
	if schema == nil {
		return fmt.Errorf("unknown schema %q", name)
	}
	if !json.Valid(data) {
		return fmt.Errorf("invalid %s JSON", name)
	}
	result, err := schema.Validate(gojsonschema.NewBytesLoader(data))
	if err != nil {
		return err
	}
	if !result.Valid() {
		return fmt.Errorf("%s: %s", name, result.Errors()[0])
	}
	return nil
}

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	"gopkg.in/yaml.v3"
)

// Request schemas checked on JSON bodies. HTTP validation uses the same compiled schemas.
const (
	SchemaTripPatch               = "TripPatch"
	SchemaReplaceDayRoutesRequest = "ReplaceDayRoutesRequest"
	SchemaTripSettingsUpdate      = "TripSettingsUpdate"
	SchemaCreateTripRequest       = "CreateTripRequest"
	SchemaRestoreRequest          = "RestoreRequest"
)

var (
	requestSchemasOnce sync.Once
	requestSchemas     map[string]*jsonschema.Resolved
	requestOps         []requestOperation
	requestSchemasErr  error
)

// ValidateRequest rejects a JSON body that does not match the named OpenAPI schema.
// The error names the schema so the caller can look it up with getSchema.
func ValidateRequest(schemaName string, body []byte) error {
	resolved, err := requestSchema(schemaName)
	if err != nil {
		return err
	}
	var instance any
	if err := json.Unmarshal(body, &instance); err != nil {
		return fmt.Errorf("%s: invalid json: %w", schemaName, err)
	}
	if err := resolved.Validate(instance); err != nil {
		return schemaFailure(schemaName, err)
	}
	return nil
}

func schemaFailure(schemaName string, err error) error {
	full := err.Error()
	leaf := err
	for {
		next := errors.Unwrap(leaf)
		if next == nil {
			break
		}
		leaf = next
	}
	ref := schemaName
	if i := strings.LastIndex(full, "/$defs/"); i >= 0 {
		name := full[i+len("/$defs/"):]
		if j := strings.IndexAny(name, "/:"); j >= 0 {
			name = name[:j]
		}
		if name != "" {
			ref = name
		}
	}
	return fmt.Errorf("%s: %s (see getSchema schemas.%s)", schemaName, leaf.Error(), ref)
}

func requestSchema(schemaName string) (*jsonschema.Resolved, error) {
	if err := loadRequestSchemas(); err != nil {
		return nil, err
	}
	resolved, ok := requestSchemas[schemaName]
	if !ok {
		return nil, fmt.Errorf("unknown request schema %q", schemaName)
	}
	return resolved, nil
}

func loadRequestSchemas() error {
	requestSchemasOnce.Do(compileRequestSchemas)
	return requestSchemasErr
}

func compileRequestSchemas() {
	var doc openAPIDoc
	if err := yaml.Unmarshal([]byte(OpenAPIYAML), &doc); err != nil {
		requestSchemasErr = fmt.Errorf("parse openapi: %w", err)
		return
	}
	if doc.Components.Schemas == nil {
		requestSchemasErr = fmt.Errorf("openapi missing components.schemas")
		return
	}
	compiled := make(map[string]*jsonschema.Resolved, len(doc.Components.Schemas))
	for name := range doc.Components.Schemas {
		resolved, err := compileSchema(doc.Components.Schemas, name)
		if err != nil {
			requestSchemasErr = err
			return
		}
		compiled[name] = resolved
	}
	requestSchemas = compiled
	ops, err := compileOperations(doc)
	if err != nil {
		requestSchemasErr = err
		requestSchemas = nil
		return
	}
	requestOps = ops
}

type openAPIDoc struct {
	Paths      map[string]map[string]any `yaml:"paths"`
	Components struct {
		Schemas map[string]any `yaml:"schemas"`
	} `yaml:"components"`
}

func compileSchema(schemas map[string]any, name string) (*jsonschema.Resolved, error) {
	if _, ok := schemas[name]; !ok {
		return nil, fmt.Errorf("openapi missing components.schemas.%s", name)
	}
	return compileSchemaDoc(schemas, "#/$defs/"+name, name)
}

func compileInlineSchema(schemas map[string]any, schema any, id string) (*jsonschema.Resolved, error) {
	defs := rewrittenDefs(schemas)
	root := map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$id":     "https://tripmap.local/agent-schemas/" + id,
		"$defs":   defs,
	}
	inline, _ := rewriteSchemaRefs(schema).(map[string]any)
	for key, value := range inline {
		root[key] = value
	}
	return resolveSchemaJSON(root, id)
}

func compileSchemaDoc(schemas map[string]any, ref, id string) (*jsonschema.Resolved, error) {
	root := map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$id":     "https://tripmap.local/agent-schemas/" + id,
		"$defs":   rewrittenDefs(schemas),
		"$ref":    ref,
	}
	return resolveSchemaJSON(root, id)
}

func rewrittenDefs(schemas map[string]any) map[string]any {
	defs := make(map[string]any, len(schemas))
	for schemaName, schema := range schemas {
		defs[schemaName] = rewriteSchemaRefs(schema)
	}
	return defs
}

func resolveSchemaJSON(root map[string]any, name string) (*jsonschema.Resolved, error) {
	raw, err := json.Marshal(root)
	if err != nil {
		return nil, fmt.Errorf("encode schema %s: %w", name, err)
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(raw, &schema); err != nil {
		return nil, fmt.Errorf("decode schema %s: %w", name, err)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return nil, fmt.Errorf("resolve schema %s: %w", name, err)
	}
	return resolved, nil
}

// rewriteSchemaRefs points OpenAPI component refs at JSON Schema $defs.
func rewriteSchemaRefs(v any) any {
	switch node := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(node))
		for key, child := range node {
			if key == "$ref" {
				if ref, ok := child.(string); ok {
					out[key] = strings.Replace(ref, "#/components/schemas/", "#/$defs/", 1)
					continue
				}
			}
			out[key] = rewriteSchemaRefs(child)
		}
		return out
	case []any:
		out := make([]any, len(node))
		for i, child := range node {
			out[i] = rewriteSchemaRefs(child)
		}
		return out
	default:
		return v
	}
}

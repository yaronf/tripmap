package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

type requestOperation struct {
	method   string
	path     string
	segments []string
	params   []requestParam
	body     *requestBody
	opID     string
}

type requestParam struct {
	name     string
	in       string
	required bool
	schema   *jsonschema.Resolved
	typ      string
}

type requestBody struct {
	required bool
	types    map[string]requestBodyType
}

type requestBodyType struct {
	schemaName string
	schema     *jsonschema.Resolved
	jsonBody   bool
}

// ValidateHTTPRequest rejects an agent API request that does not match its OpenAPI operation.
// A path with no matching operation is left for the router to reject.
func ValidateHTTPRequest(r *http.Request, body []byte) error {
	if err := loadRequestSchemas(); err != nil {
		return err
	}
	op, params, ok := matchOperation(r.Method, r.URL.Path)
	if !ok {
		return nil
	}
	for _, param := range op.params {
		raw, present := paramValue(r, params, param)
		if !present {
			if param.required {
				return fmt.Errorf("%s: missing %s parameter %s", op.opID, param.in, param.name)
			}
			continue
		}
		value, err := coerceParam(param.typ, raw)
		if err != nil {
			return fmt.Errorf("%s: %s parameter %s: %w", op.opID, param.in, param.name, err)
		}
		if err := param.schema.Validate(value); err != nil {
			return fmt.Errorf("%s: %s parameter %s: %s", op.opID, param.in, param.name, leafError(err))
		}
	}
	if op.body == nil {
		return nil
	}
	media := mediaType(r.Header.Get("Content-Type"))
	bodyType, ok := op.body.types[media]
	if media == "" {
		bodyType, ok = defaultBodyType(op.body)
	}
	if !ok {
		return fmt.Errorf("%s: content type %q is not declared", op.opID, media)
	}
	if len(body) == 0 {
		if op.body.required {
			return fmt.Errorf("%s: request body is required", op.opID)
		}
		return nil
	}
	if bodyType.jsonBody {
		if bodyType.schemaName != "" {
			return ValidateRequest(bodyType.schemaName, body)
		}
		var instance any
		if err := json.Unmarshal(body, &instance); err != nil {
			return fmt.Errorf("%s: invalid json: %w", op.opID, err)
		}
		if err := bodyType.schema.Validate(instance); err != nil {
			return fmt.Errorf("%s: %s", op.opID, leafError(err))
		}
		return nil
	}
	if err := bodyType.schema.Validate(string(body)); err != nil {
		return fmt.Errorf("%s: request body: %s", op.opID, leafError(err))
	}
	return nil
}

func compileOperations(doc openAPIDoc) ([]requestOperation, error) {
	var ops []requestOperation
	for path, item := range doc.Paths {
		for _, method := range []string{"get", "put", "post", "patch", "delete"} {
			raw, ok := item[method]
			if !ok {
				continue
			}
			opNode, ok := raw.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("openapi %s %s is not an operation", method, path)
			}
			op, err := compileOperation(doc.Components.Schemas, strings.ToUpper(method), path, opNode)
			if err != nil {
				return nil, err
			}
			ops = append(ops, op)
		}
	}
	return ops, nil
}

func compileOperation(schemas map[string]any, method, path string, opNode map[string]any) (requestOperation, error) {
	opID, _ := opNode["operationId"].(string)
	if opID == "" {
		opID = method + " " + path
	}
	op := requestOperation{
		method:   method,
		path:     path,
		segments: splitPath(path),
		opID:     opID,
	}
	for _, raw := range asSlice(opNode["parameters"]) {
		pm, ok := raw.(map[string]any)
		if !ok {
			return requestOperation{}, fmt.Errorf("%s: parameter is not an object", opID)
		}
		name, _ := pm["name"].(string)
		in, _ := pm["in"].(string)
		required, _ := pm["required"].(bool)
		resolved, typ, err := compileParamSchema(schemas, opID+"."+name, pm["schema"])
		if err != nil {
			return requestOperation{}, err
		}
		op.params = append(op.params, requestParam{
			name: name, in: in, required: required, schema: resolved, typ: typ,
		})
	}
	if raw, ok := opNode["requestBody"].(map[string]any); ok {
		body, err := compileBody(schemas, opID, raw)
		if err != nil {
			return requestOperation{}, err
		}
		op.body = body
	}
	return op, nil
}

func compileParamSchema(schemas map[string]any, id string, schemaNode any) (*jsonschema.Resolved, string, error) {
	node, _ := schemaNode.(map[string]any)
	typ, _ := node["type"].(string)
	if ref, _ := node["$ref"].(string); ref != "" {
		name := strings.TrimPrefix(ref, "#/components/schemas/")
		resolved, ok := requestSchemas[name]
		if !ok {
			return nil, typ, fmt.Errorf("unknown request schema %q", name)
		}
		return resolved, typ, nil
	}
	resolved, err := compileInlineSchema(schemas, schemaNode, id)
	return resolved, typ, err
}

func compileBody(schemas map[string]any, opID string, raw map[string]any) (*requestBody, error) {
	required, _ := raw["required"].(bool)
	content, _ := raw["content"].(map[string]any)
	if len(content) == 0 {
		return nil, fmt.Errorf("%s: requestBody missing content", opID)
	}
	body := &requestBody{required: required, types: map[string]requestBodyType{}}
	for media, specRaw := range content {
		spec, _ := specRaw.(map[string]any)
		schemaNode := spec["schema"]
		entry := requestBodyType{jsonBody: media == "application/json"}
		if node, ok := schemaNode.(map[string]any); ok {
			if ref, _ := node["$ref"].(string); strings.HasPrefix(ref, "#/components/schemas/") {
				entry.schemaName = strings.TrimPrefix(ref, "#/components/schemas/")
			}
		}
		if entry.schemaName != "" {
			resolved, ok := requestSchemas[entry.schemaName]
			if !ok {
				return nil, fmt.Errorf("unknown request schema %q", entry.schemaName)
			}
			entry.schema = resolved
		} else {
			resolved, err := compileInlineSchema(schemas, schemaNode, opID+"."+media)
			if err != nil {
				return nil, err
			}
			entry.schema = resolved
		}
		body.types[media] = entry
	}
	return body, nil
}

func matchOperation(method, path string) (requestOperation, map[string]string, bool) {
	got := splitPath(path)
	for _, op := range requestOps {
		if op.method != method || len(op.segments) != len(got) {
			continue
		}
		params := map[string]string{}
		match := true
		for i, seg := range op.segments {
			if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
				params[seg[1:len(seg)-1]] = got[i]
				continue
			}
			if seg != got[i] {
				match = false
				break
			}
		}
		if match {
			return op, params, true
		}
	}
	return requestOperation{}, nil, false
}

func paramValue(r *http.Request, pathParams map[string]string, param requestParam) (string, bool) {
	switch param.in {
	case "path":
		value, ok := pathParams[param.name]
		return value, ok && value != ""
	case "query":
		values, ok := r.URL.Query()[param.name]
		if !ok || len(values) == 0 {
			return "", false
		}
		return values[0], true
	case "header":
		value := r.Header.Get(param.name)
		return value, value != ""
	default:
		return "", false
	}
}

func coerceParam(typ, raw string) (any, error) {
	switch typ {
	case "integer":
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not an integer", raw)
		}
		return float64(n), nil
	case "number":
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not a number", raw)
		}
		return n, nil
	case "boolean":
		switch raw {
		case "true":
			return true, nil
		case "false":
			return false, nil
		default:
			return nil, fmt.Errorf("%q is not a boolean", raw)
		}
	default:
		return raw, nil
	}
}

func defaultBodyType(body *requestBody) (requestBodyType, bool) {
	if len(body.types) == 1 {
		for _, entry := range body.types {
			return entry, true
		}
	}
	if entry, ok := body.types["application/json"]; ok {
		return entry, true
	}
	if entry, ok := body.types["text/plain"]; ok {
		return entry, true
	}
	return requestBodyType{}, false
}

func mediaType(header string) string {
	header = strings.TrimSpace(header)
	if header == "" {
		return ""
	}
	media, _, _ := strings.Cut(header, ";")
	return strings.ToLower(strings.TrimSpace(media))
}

func leafError(err error) string {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return err.Error()
		}
		err = next
	}
}

func splitPath(path string) []string {
	path = strings.Trim(path, "/")
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

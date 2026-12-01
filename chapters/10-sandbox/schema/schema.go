// Package schema checks JSON values against the small subset of JSON Schema
// that tool declarations use.
package schema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strconv"
)

// Error is the first violation found.
type Error struct {
	Path    string // JSONPath-like: "$", "$.path", "$.tags[1]"
	Message string
}

func (e *Error) Error() string { return e.Path + ": " + e.Message }

// node holds the supported keywords. Unknown keywords are dropped by the decoder.
type node struct {
	Type       string                     `json:"type"`
	Properties map[string]json.RawMessage `json:"properties"`
	Required   []string                   `json:"required"`
	Enum       []any                      `json:"enum"`
	Items      json.RawMessage            `json:"items"`
}

// Validate checks value against a JSON Schema subset: type, properties, required, enum, items.
// Other keywords are ignored. It returns *Error for a violation.
func Validate(schema, value json.RawMessage) error {
	if !json.Valid(value) {
		return &Error{Path: "$", Message: "arguments are not valid JSON"}
	}
	decoded, err := decodeNumbers(value)
	if err != nil {
		return err
	}
	return validate(schema, decoded, "$")
}

// decodeNumbers keeps numbers as json.Number so that "integer" is decided by the
// text of the number, not by what a float64 can hold.
func decodeNumbers(raw json.RawMessage) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var v any
	if err := decoder.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

func validate(schemaRaw json.RawMessage, value any, path string) error {
	var s node
	if err := json.Unmarshal(schemaRaw, &s); err != nil {
		return fmt.Errorf("schema at %s is not a valid schema object: %w", path, err)
	}

	if s.Type != "" && !matchesType(s.Type, value) {
		return &Error{Path: path, Message: fmt.Sprintf("expected %s, got %s", s.Type, typeName(value))}
	}
	if s.Enum != nil && !inEnum(s.Enum, value) {
		return &Error{Path: path, Message: "value is not one of the allowed values"}
	}

	switch v := value.(type) {
	case map[string]any:
		for _, name := range s.Required {
			if _, ok := v[name]; !ok {
				return &Error{Path: path, Message: fmt.Sprintf("missing required property %q", name)}
			}
		}
		// Sorted so that the reported violation does not depend on map order.
		names := make([]string, 0, len(s.Properties))
		for name := range s.Properties {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if child, ok := v[name]; ok {
				if err := validate(s.Properties[name], child, path+"."+name); err != nil {
					return err
				}
			}
		}
	case []any:
		if len(s.Items) > 0 {
			for i, item := range v {
				if err := validate(s.Items, item, path+"["+strconv.Itoa(i)+"]"); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func typeName(value any) string {
	switch value.(type) {
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case json.Number:
		return "number"
	case bool:
		return "boolean"
	default:
		return "null"
	}
}

func matchesType(want string, value any) bool {
	if want == "integer" {
		n, ok := value.(json.Number)
		if !ok {
			return false
		}
		r, ok := new(big.Rat).SetString(n.String())
		return ok && r.IsInt()
	}
	return typeName(value) == want
}

func inEnum(allowed []any, value any) bool {
	for _, a := range allowed {
		if equal(a, value) {
			return true
		}
	}
	return false
}

// equal compares decoded JSON values. Schema enums decode with float64 numbers
// while values decode with json.Number, so numbers are compared by value.
func equal(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, xv := range x {
			yv, ok := y[k]
			if !ok || !equal(xv, yv) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !equal(x[i], y[i]) {
				return false
			}
		}
		return true
	case float64:
		n, ok := b.(json.Number)
		if !ok {
			return false
		}
		r, ok := new(big.Rat).SetString(n.String())
		if !ok {
			return false
		}
		f, _ := r.Float64()
		return f == x
	default:
		return a == b
	}
}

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
	"strings"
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
	Enum       enumValues                 `json:"enum"`
	Items      json.RawMessage            `json:"items"`
}

// Validate checks value against a JSON Schema subset: type, properties, required, enum, items.
// Other keywords are ignored. It returns *Error for a violation.
func Validate(schema, value json.RawMessage) error {
	if !json.Valid(value) {
		return &Error{Path: "$", Message: "arguments are not valid JSON"}
	}
	var decoded any
	if err := decodeNumbers(value, &decoded); err != nil {
		return err
	}
	return validate(schema, decoded, "$")
}

type enumValues []any

func (values *enumValues) UnmarshalJSON(raw []byte) error {
	return decodeNumbers(raw, (*[]any)(values))
}

func decodeNumbers(raw []byte, dst any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return decoder.Decode(dst)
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
		_, exponent := decimalParts(n)
		return exponent.Sign() >= 0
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
	case json.Number:
		y, ok := b.(json.Number)
		if !ok {
			return false
		}
		leftDigits, leftExponent := decimalParts(x)
		rightDigits, rightExponent := decimalParts(y)
		return leftDigits == rightDigits && leftExponent.Cmp(rightExponent) == 0
	default:
		return a == b
	}
}

// decimalParts expresses a JSON number as signed digits times ten to an exponent.
// Dropping trailing zeros makes 12.30 and 123e-1 equal without expanding large powers of ten.
func decimalParts(n json.Number) (string, *big.Int) {
	mantissa, negative := strings.CutPrefix(n.String(), "-")
	exponent := new(big.Int)
	if i := strings.IndexAny(mantissa, "eE"); i >= 0 {
		exponent.SetString(mantissa[i+1:], 10)
		mantissa = mantissa[:i]
	}
	whole, fraction, _ := strings.Cut(mantissa, ".")
	digits := strings.TrimLeft(whole+fraction, "0")
	if digits == "" {
		return "0", exponent.SetInt64(0)
	}
	significant := strings.TrimRight(digits, "0")
	shift := len(digits) - len(significant) - len(fraction)
	exponent.Add(exponent, big.NewInt(int64(shift)))
	if negative {
		significant = "-" + significant
	}
	return significant, exponent
}

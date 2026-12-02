package schema

import (
	"encoding/json"
	"errors"
	"testing"
)

const testSchema = `{"type":"object","description":"ignored keyword","properties":{"path":{"type":"string"},"limit":{"type":"integer"},
"mode":{"enum":["r","w"]},"tags":{"type":"array","items":{"type":"string"}},
"opts":{"type":"object","properties":{"deep":{"type":"boolean"}},"required":["deep"]}},"required":["path"]}`

func TestValidate(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string // empty means valid
	}{
		{"valid", `{"path":"a"}`, ""},
		{"missing required", `{}`, `$: missing required property "path"`},
		{"wrong type", `{"path":1}`, `$.path: expected string, got number`},
		{"fractional integer", `{"path":"a","limit":1.5}`, `$.limit: expected integer, got number`},
		{"whole integer", `{"path":"a","limit":2}`, ""},
		{"whole integer with fraction syntax", `{"path":"a","limit":2.0}`, ""},
		{"enum violation", `{"path":"a","mode":"x"}`, `$.mode: value is not one of the allowed values`},
		{"enum member", `{"path":"a","mode":"w"}`, ""},
		{"array item", `{"path":"a","tags":["x",1]}`, `$.tags[1]: expected string, got number`},
		{"nested required", `{"path":"a","opts":{}}`, `$.opts: missing required property "deep"`},
		{"extra property", `{"path":"a","extra":true}`, ""},
		{"not an object", `"a string"`, `$: expected object, got string`},
		{"null is not an object", `null`, `$: expected object, got null`},
		{"invalid JSON", `{"path":`, `$: arguments are not valid JSON`},
		{"empty input", ``, `$: arguments are not valid JSON`},
		{"trailing data", `{"path":"a"} {}`, `$: arguments are not valid JSON`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Validate(json.RawMessage(testSchema), json.RawMessage(tt.value))
			if tt.want == "" {
				if err != nil {
					t.Fatalf("got %v, want nil", err)
				}
				return
			}
			var schemaErr *Error
			if !errors.As(err, &schemaErr) {
				t.Fatalf("got %v (%T), want *Error", err, err)
			}
			if err.Error() != tt.want {
				t.Fatalf("got %q, want %q", err.Error(), tt.want)
			}
		})
	}
}

func TestValidateReportsRequiredBeforeProperties(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","properties":{"a":{"type":"string"}},"required":["b"]}`)
	err := Validate(schema, json.RawMessage(`{"a":1}`))
	if err == nil || err.Error() != `$: missing required property "b"` {
		t.Fatalf("got %v", err)
	}
}

func TestValidateEnumOfNumbers(t *testing.T) {
	schema := json.RawMessage(`{"enum":[1,"a",null]}`)
	if err := Validate(schema, json.RawMessage(`1.0`)); err != nil {
		t.Fatalf("1.0 should equal 1: %v", err)
	}
	if err := Validate(schema, json.RawMessage(`2`)); err == nil {
		t.Fatal("2 is not allowed")
	}
}

func TestValidateRejectsBrokenSchema(t *testing.T) {
	err := Validate(json.RawMessage(`{"type":`), json.RawMessage(`1`))
	if err == nil {
		t.Fatal("want an error")
	}
	var schemaErr *Error
	if errors.As(err, &schemaErr) {
		t.Fatalf("a broken schema is the tool author's bug, not a violation: %v", err)
	}
}

func TestValidateNumericEnumKeepsPrecision(t *testing.T) {
	for _, tc := range []struct {
		member, input string
		allowed       bool
	}{
		{"1", "1.0000000000000001", false},
		{"9007199254740992", "9007199254740993", false},
		{"-0", "0e-6", true},
		{"-12.30", "-123e-1", true},
		{"1e9223372036854775809", "10E9223372036854775808", true},
		{`{"items":[9007199254740993]}`, `{"items":[9007199254740992]}`, false},
	} {
		err := Validate(json.RawMessage(`{"enum":[`+tc.member+`]}`), json.RawMessage(tc.input))
		if (err == nil) != tc.allowed {
			t.Errorf("enum [%s], input %s: got %v, want allowed=%v", tc.member, tc.input, err, tc.allowed)
		}
	}
}

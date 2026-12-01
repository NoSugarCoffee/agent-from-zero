package agent

import (
	"context"
	"errors"
	"testing"

	"afz/ai"
)

const echoParams = `{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`

type echoArgs struct {
	Text string `json:"text"`
}

func echoTool() Tool {
	return NewTool("echo", "Echo the text.", []byte(echoParams),
		func(ctx context.Context, args echoArgs) (string, error) { return args.Text, nil })
}

func failingTool(name string, execute func() (string, error)) Tool {
	return NewTool(name, "test tool", []byte(`{"type":"object"}`),
		func(ctx context.Context, args struct{}) (string, error) { return execute() })
}

func TestRunToolCall(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	executed := false
	spy := failingTool("spy", func() (string, error) { executed = true; return "", nil })

	tests := []struct {
		name    string
		ctx     context.Context
		tool    Tool
		call    string
		args    string
		text    string
		isError bool
	}{
		{"success", context.Background(), echoTool(), "echo", `{"text":"hi"}`, "hi", false},
		{"unknown tool", context.Background(), echoTool(), "nope", `{}`, "Tool nope not found", true},
		{"missing property", context.Background(), echoTool(), "echo", `{}`,
			`Invalid arguments for tool echo: $: missing required property "text"`, true},
		{"invalid JSON", context.Background(), echoTool(), "echo", `{"text":`,
			"Invalid arguments for tool echo: $: arguments are not valid JSON", true}, // Review Focus 3
		{"empty arguments", context.Background(), echoTool(), "echo", ``,
			"Invalid arguments for tool echo: $: arguments are not valid JSON", true},
		{"arguments not an object", context.Background(), echoTool(), "echo", `"x"`,
			"Invalid arguments for tool echo: $: expected object, got string", true},
		{"broken tool schema", context.Background(),
			NewTool("bad", "test tool", []byte(`{"type":`), func(ctx context.Context, args struct{}) (string, error) { return "", nil }),
			"bad", `{}`, "Tool bad has an invalid parameter schema: schema at $ is not a valid schema object: unexpected end of JSON input", true},
		{"execute error", context.Background(),
			failingTool("disk", func() (string, error) { return "", errors.New("disk full") }),
			"disk", `{}`, "disk full", true},
		{"canceled", canceled, spy, "spy", `{}`, "Operation aborted", true},
		{"panic", context.Background(),
			failingTool("boom", func() (string, error) { panic("kaboom") }),
			"boom", `{}`, "Tool boom panicked: kaboom", true}, // Review Focus 4
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			call := ai.ToolCall{ID: "call_1", Name: tt.call, Arguments: []byte(tt.args)}
			got := RunToolCall(tt.ctx, []Tool{tt.tool}, call)
			want := ai.ToolResultMessage{ToolCallID: "call_1", ToolName: tt.call, Text: tt.text, IsError: tt.isError}
			if got != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
	if executed {
		t.Fatal("Execute ran although the context was canceled")
	}
}

func TestRunToolCallPicksTheNamedTool(t *testing.T) {
	other := failingTool("other", func() (string, error) { return "other", nil })
	got := RunToolCall(context.Background(), []Tool{other, echoTool()},
		ai.ToolCall{ID: "c", Name: "echo", Arguments: []byte(`{"text":"x"}`)})
	if got.Text != "x" {
		t.Fatalf("got %+v", got)
	}
}

func TestDeclarations(t *testing.T) {
	a := echoTool()
	b := failingTool("b", func() (string, error) { return "", nil })
	got := Declarations([]Tool{a, b})
	want := []ai.ToolDeclaration{
		{Name: a.Name, Description: a.Description, Parameters: a.Parameters},
		{Name: b.Name, Description: b.Description, Parameters: b.Parameters},
	}
	if len(got) != 2 {
		t.Fatalf("got %d declarations", len(got))
	}
	for i := range want {
		if got[i].Name != want[i].Name || got[i].Description != want[i].Description ||
			string(got[i].Parameters) != string(want[i].Parameters) {
			t.Fatalf("declaration %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

// Package agent runs tools for a model: tool definitions and the execution of one call.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"afz/ai"
	"afz/schema"
)

// Tool is something the model can call.
type Tool struct {
	Name        string
	Description string
	Parameters  json.RawMessage // JSON Schema for the arguments object
	// Execute must honour ctx: the agent loop waits for every tool call to
	// return, so a tool that ignores cancellation keeps the loop from returning.
	Execute func(ctx context.Context, args json.RawMessage) (string, error)
}

// NewTool builds a Tool whose arguments are decoded into A before run is called.
// run must honour ctx, because the agent loop waits for it to return.
func NewTool[A any](name, description string, parameters json.RawMessage,
	run func(ctx context.Context, args A) (string, error)) Tool {
	return Tool{
		Name:        name,
		Description: description,
		Parameters:  parameters,
		Execute: func(ctx context.Context, raw json.RawMessage) (string, error) {
			var args A
			if err := json.Unmarshal(raw, &args); err != nil {
				return "", fmt.Errorf("decode arguments of tool %s: %w", name, err)
			}
			return run(ctx, args)
		},
	}
}

// Declarations returns what the model is told about the tools.
func Declarations(tools []Tool) []ai.ToolDeclaration {
	declarations := make([]ai.ToolDeclaration, len(tools))
	for i, t := range tools {
		declarations[i] = ai.ToolDeclaration{Name: t.Name, Description: t.Description, Parameters: t.Parameters}
	}
	return declarations
}

// RunToolCall validates and executes one call. Every failure comes back as an error result.
func RunToolCall(ctx context.Context, tools []Tool, call ai.ToolCall) (result ai.ToolResultMessage) {
	result = ai.ToolResultMessage{ToolCallID: call.ID, ToolName: call.Name, IsError: true}

	if ctx.Err() != nil {
		result.Text = "Operation aborted"
		return result
	}
	tool, ok := findTool(tools, call.Name)
	if !ok {
		result.Text = fmt.Sprintf("Tool %s not found", call.Name)
		return result
	}
	if err := schema.Validate(tool.Parameters, call.Arguments); err != nil {
		var violation *schema.Error
		if errors.As(err, &violation) {
			result.Text = fmt.Sprintf("Invalid arguments for tool %s: %s", call.Name, err)
		} else {
			// The tool author's schema is broken; do not blame the model's arguments.
			result.Text = fmt.Sprintf("Tool %s has an invalid parameter schema: %s", call.Name, err)
		}
		return result
	}

	// A panicking tool must not take the whole agent down; the model gets to see the failure instead.
	defer func() {
		if r := recover(); r != nil {
			result = ai.ToolResultMessage{
				ToolCallID: call.ID, ToolName: call.Name, IsError: true,
				Text: fmt.Sprintf("Tool %s panicked: %v", call.Name, r),
			}
		}
	}()

	text, err := tool.Execute(ctx, call.Arguments)
	if err != nil {
		result.Text = err.Error()
		return result
	}
	result.Text = text
	result.IsError = false
	return result
}

func findTool(tools []Tool, name string) (Tool, bool) {
	for _, t := range tools {
		if t.Name == name {
			return t, true
		}
	}
	return Tool{}, false
}

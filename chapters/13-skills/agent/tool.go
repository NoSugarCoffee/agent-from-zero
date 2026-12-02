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
func RunToolCall(ctx context.Context, tools []Tool, call ai.ToolCall) ai.ToolResultMessage {
	tool, failure, ok := prepareToolCall(ctx, tools, call)
	if !ok {
		return failure
	}
	return executeToolCall(ctx, tool, call)
}

// prepareToolCall finds the tool for call and validates its arguments. When the call
// cannot run, ok is false and failure is the error result to report instead.
func prepareToolCall(ctx context.Context, tools []Tool, call ai.ToolCall) (tool Tool, failure ai.ToolResultMessage, ok bool) {
	if ctx.Err() != nil {
		return Tool{}, abortedResult(call), false
	}
	tool, ok = findTool(tools, call.Name)
	if !ok {
		return Tool{}, errorResult(call, fmt.Sprintf("Tool %s not found", call.Name)), false
	}
	if err := schema.Validate(tool.Parameters, call.Arguments); err != nil {
		var violation *schema.Error
		if errors.As(err, &violation) {
			return Tool{}, errorResult(call, fmt.Sprintf("Invalid arguments for tool %s: %s", call.Name, err)), false
		}
		// The tool author's schema is broken; do not blame the model's arguments.
		return Tool{}, errorResult(call, fmt.Sprintf("Tool %s has an invalid parameter schema: %s", call.Name, err)), false
	}
	return tool, ai.ToolResultMessage{}, true
}

// executeToolCall runs a prepared call. A returned error and a panic both become error results.
func executeToolCall(ctx context.Context, tool Tool, call ai.ToolCall) (result ai.ToolResultMessage) {
	// A panicking tool must not take the whole agent down; the model gets to see the failure instead.
	defer func() {
		if r := recover(); r != nil {
			result = errorResult(call, fmt.Sprintf("Tool %s panicked: %v", call.Name, r))
		}
	}()

	text, err := tool.Execute(ctx, call.Arguments)
	if err != nil {
		return errorResult(call, err.Error())
	}
	return ai.ToolResultMessage{ToolCallID: call.ID, ToolName: call.Name, Text: text}
}

// abortedResult is the result of a call that did not run because ctx was cancelled.
func abortedResult(call ai.ToolCall) ai.ToolResultMessage {
	return errorResult(call, "Operation aborted")
}

// errorResult is the result of a call that failed with text.
func errorResult(call ai.ToolCall, text string) ai.ToolResultMessage {
	return ai.ToolResultMessage{ToolCallID: call.ID, ToolName: call.Name, Text: text, IsError: true}
}

func findTool(tools []Tool, name string) (Tool, bool) {
	for _, t := range tools {
		if t.Name == name {
			return t, true
		}
	}
	return Tool{}, false
}

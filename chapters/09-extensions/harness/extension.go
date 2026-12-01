package harness

import (
	"context"
	"encoding/json"
	"fmt"

	"afz/agent"
	"afz/ai"
)

// Extension is a factory. It is called once while the session is created and registers what it adds.
type Extension func(api *ExtensionAPI)

// ExtensionAPI is the registration surface an Extension receives. Registering after
// the factory has returned has no effect: the session has already read what it holds.
type ExtensionAPI struct {
	tools        []agent.Tool
	commands     []Command
	onToolCall   []func(ctx context.Context, e ToolCallEvent, ec ExtensionContext) ToolCallResult
	onToolResult []func(ctx context.Context, e ToolResultEvent, ec ExtensionContext) ai.ToolResultMessage
	onContext    []func(ctx context.Context, messages []agent.AgentMessage) []agent.AgentMessage
	onEvent      []func(e agent.AgentEvent)
}

// ExtensionContext is what a handler is told about its surroundings.
type ExtensionContext struct {
	UI    UI   // never nil; does nothing when HasUI is false
	HasUI bool // false in print and JSON mode
	Cwd   string
}

// ToolCallEvent is a tool call about to run.
type ToolCallEvent struct {
	ToolCallID string
	ToolName   string
	Args       json.RawMessage // already validated against the tool's schema
}

// ToolCallResult is the verdict of an OnToolCall handler.
type ToolCallResult struct {
	Block  bool
	Reason string // what the model is told
}

// ToolResultEvent is the result of a tool call that ran.
type ToolResultEvent struct {
	ToolCallID string
	ToolName   string
	Args       json.RawMessage
	Result     ai.ToolResultMessage
}

// Command is a slash command: typing "/name rest of the line" runs it instead of asking the model.
type Command struct {
	Name        string
	Description string
	Run         func(ctx context.Context, args string, ec ExtensionContext) error
}

// RegisterTool offers tool to the model next to the session's own tools.
func (api *ExtensionAPI) RegisterTool(tool agent.Tool) { api.tools = append(api.tools, tool) }

// RegisterCommand adds a slash command.
func (api *ExtensionAPI) RegisterCommand(command Command) {
	api.commands = append(api.commands, command)
}

// OnToolCall asks handler about every tool call before it runs; the first handler that blocks decides.
// Handlers run one call at a time, in call order, on the run's goroutine.
func (api *ExtensionAPI) OnToolCall(handler func(ctx context.Context, e ToolCallEvent, ec ExtensionContext) ToolCallResult) {
	api.onToolCall = append(api.onToolCall, handler)
}

// OnToolResult lets handler replace the result of every tool call that ran. The calls of one
// assistant message run concurrently, so handler may be called from several goroutines at once.
func (api *ExtensionAPI) OnToolResult(handler func(ctx context.Context, e ToolResultEvent, ec ExtensionContext) ai.ToolResultMessage) {
	api.onToolResult = append(api.onToolResult, handler)
}

// OnContext lets handler rewrite the messages of every model request; the transcript is not changed.
func (api *ExtensionAPI) OnContext(handler func(ctx context.Context, messages []agent.AgentMessage) []agent.AgentMessage) {
	api.onContext = append(api.onContext, handler)
}

// OnEvent calls handler with every event of the Agent, after the event is saved.
func (api *ExtensionAPI) OnEvent(handler func(e agent.AgentEvent)) {
	api.onEvent = append(api.onEvent, handler)
}

// loadExtensions calls every factory in order and returns what they registered, with
// tools appended to the session's own. Two tools or two commands with one name are an error.
func loadExtensions(tools []agent.Tool, extensions []Extension) (*ExtensionAPI, error) {
	api := &ExtensionAPI{tools: append([]agent.Tool(nil), tools...)}
	for _, extension := range extensions {
		extension(api)
	}
	// The model picks a tool by name; with two of one name it could reach only one of them.
	seen := map[string]bool{}
	for _, tool := range api.tools {
		if seen[tool.Name] {
			return nil, fmt.Errorf("harness: two tools are named %q; give the extension's tool another name", tool.Name)
		}
		seen[tool.Name] = true
	}
	seen = map[string]bool{}
	for _, command := range api.commands {
		if seen[command.Name] {
			return nil, fmt.Errorf("harness: two commands are named %q; give one of them another name", "/"+command.Name)
		}
		seen[command.Name] = true
	}
	return api, nil
}

// The hooks below are what the session gives the Agent. Each runs every handler
// of one kind in registration order. The loop recovers a panic in a tool hook
// and turns it into an error result for the call.

func (s *AgentSession) transformContext(ctx context.Context, messages []agent.AgentMessage) []agent.AgentMessage {
	for _, handler := range s.extensions.onContext {
		messages = handler(ctx, messages)
	}
	return messages
}

func (s *AgentSession) beforeToolCall(ctx context.Context, call ai.ToolCall) agent.BeforeToolCallResult {
	e := ToolCallEvent{ToolCallID: call.ID, ToolName: call.Name, Args: call.Arguments}
	for _, handler := range s.extensions.onToolCall {
		if verdict := handler(ctx, e, s.extensionContext()); verdict.Block {
			return agent.BeforeToolCallResult{Block: true, Reason: verdict.Reason}
		}
	}
	return agent.BeforeToolCallResult{}
}

func (s *AgentSession) afterToolCall(ctx context.Context, call ai.ToolCall, result ai.ToolResultMessage) ai.ToolResultMessage {
	for _, handler := range s.extensions.onToolResult {
		result = handler(ctx, ToolResultEvent{ToolCallID: call.ID, ToolName: call.Name, Args: call.Arguments, Result: result}, s.extensionContext())
	}
	return result
}

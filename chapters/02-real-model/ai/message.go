// Package ai is the model layer: message types, the events a model call
// streams, and a scripted fake model.
package ai

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

type Role string

const (
	RoleUser       Role = "user"
	RoleAssistant  Role = "assistant"
	RoleToolResult Role = "toolResult"
)

// Message is one entry of a conversation. Packages above this one add their own roles.
type Message interface{ Role() Role }

type UserMessage struct{ Text string }

type AssistantMessage struct {
	Content      []AssistantContent
	StopReason   StopReason
	ErrorMessage string // set when StopReason is error or aborted
	Usage        Usage
}

type ToolResultMessage struct {
	ToolCallID string
	ToolName   string
	Text       string
	IsError    bool
}

func (UserMessage) Role() Role       { return RoleUser }
func (AssistantMessage) Role() Role  { return RoleAssistant }
func (ToolResultMessage) Role() Role { return RoleToolResult }

// AssistantContent is TextContent or ToolCall.
type AssistantContent interface{ isAssistantContent() }

type TextContent struct{ Text string }

type ToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage // as the model sent it; not yet validated
}

func (TextContent) isAssistantContent() {}
func (ToolCall) isAssistantContent()    {}

type StopReason string

const (
	StopReasonStop    StopReason = "stop"
	StopReasonToolUse StopReason = "toolUse"
	StopReasonLength  StopReason = "length"
	StopReasonError   StopReason = "error"
	StopReasonAborted StopReason = "aborted"
)

type Usage struct{ Input, Output int } // tokens

// EstimateTokens is the rune count divided by four, rounded up.
func EstimateTokens(text string) int {
	return (utf8.RuneCountInString(text) + 3) / 4
}

type ToolDeclaration struct {
	Name        string
	Description string
	Parameters  json.RawMessage // JSON Schema
}

// Context is everything one model request carries.
type Context struct {
	SystemPrompt string
	Messages     []Message
	Tools        []ToolDeclaration
}

// Text returns the concatenated TextContent of the message.
func (m AssistantMessage) Text() string {
	var b strings.Builder
	for _, c := range m.Content {
		if t, ok := c.(TextContent); ok {
			b.WriteString(t.Text)
		}
	}
	return b.String()
}

// ToolCalls returns the ToolCall blocks of the message, in order.
func (m AssistantMessage) ToolCalls() []ToolCall {
	var calls []ToolCall
	for _, c := range m.Content {
		if call, ok := c.(ToolCall); ok {
			calls = append(calls, call)
		}
	}
	return calls
}

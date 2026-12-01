package ai

import (
	"bytes"
	"encoding/json"
)

// The wire structs below exist because a MarshalJSON method that marshals its
// own type would call itself forever. Field order is the order on the wire.

type userWire struct {
	Role Role   `json:"role"`
	Text string `json:"text"`
}

type assistantWire struct {
	Role         Role               `json:"role"`
	Content      []AssistantContent `json:"content"`
	StopReason   StopReason         `json:"stopReason"`
	ErrorMessage string             `json:"errorMessage,omitempty"`
	Usage        usageWire          `json:"usage"`
}

type usageWire struct {
	Input  int `json:"input"`
	Output int `json:"output"`
}

type toolResultWire struct {
	Role       Role   `json:"role"`
	ToolCallID string `json:"toolCallId"`
	ToolName   string `json:"toolName"`
	Text       string `json:"text"`
	IsError    bool   `json:"isError"`
}

type textWire struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolCallWire struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Name string `json:"name"`
	// A string, not raw JSON: the model may have sent arguments that do not parse,
	// and they must be stored and read back exactly as sent.
	Arguments string `json:"arguments"`
}

// MarshalJSON writes {"role":"user","text":…}.
func (m UserMessage) MarshalJSON() ([]byte, error) {
	return marshalUnescaped(userWire{Role: RoleUser, Text: m.Text})
}

// MarshalJSON writes {"role":"assistant","content":[…],"stopReason":…,"usage":…}, with
// "errorMessage" only when it is set.
func (m AssistantMessage) MarshalJSON() ([]byte, error) {
	content := m.Content
	// A reader expects a list; null would make every consumer check for it.
	if content == nil {
		content = []AssistantContent{}
	}
	return marshalUnescaped(assistantWire{
		Role:         RoleAssistant,
		Content:      content,
		StopReason:   m.StopReason,
		ErrorMessage: m.ErrorMessage,
		Usage:        usageWire{Input: m.Usage.Input, Output: m.Usage.Output},
	})
}

// MarshalJSON writes {"role":"toolResult","toolCallId":…,"toolName":…,"text":…,"isError":…}.
func (m ToolResultMessage) MarshalJSON() ([]byte, error) {
	return marshalUnescaped(toolResultWire{
		Role:       RoleToolResult,
		ToolCallID: m.ToolCallID,
		ToolName:   m.ToolName,
		Text:       m.Text,
		IsError:    m.IsError,
	})
}

// MarshalJSON writes {"type":"text","text":…}.
func (c TextContent) MarshalJSON() ([]byte, error) {
	return marshalUnescaped(textWire{Type: "text", Text: c.Text})
}

// MarshalJSON writes {"type":"toolCall","id":…,"name":…,"arguments":"…"}.
func (c ToolCall) MarshalJSON() ([]byte, error) {
	return marshalUnescaped(toolCallWire{Type: "toolCall", ID: c.ID, Name: c.Name, Arguments: string(c.Arguments)})
}

// marshalUnescaped is json.Marshal without HTML escaping. The encoder of the
// outer value only compacts what a MarshalJSON method returns, so a "<" escaped
// here as \u003c would stay escaped even when the caller asked for no escaping.
func marshalUnescaped(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	// Encode ends every value with a newline; a MarshalJSON result must not have one.
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

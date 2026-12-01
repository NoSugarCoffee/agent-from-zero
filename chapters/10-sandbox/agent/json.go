package agent

import (
	"bytes"
	"encoding/json"
	"fmt"

	"afz/ai"
)

// MarshalEvent encodes an event as one JSON object whose first field is "type". The output has no newline
// and does not escape <, > or &.
func MarshalEvent(e AgentEvent) ([]byte, error) {
	wire, err := eventWire(e)
	if err != nil {
		return nil, err
	}
	data, err := encodeUnescaped(wire)
	if err != nil {
		return nil, fmt.Errorf("agent: encode %s event: %w", e.Type(), err)
	}
	return data, nil
}

// encodeUnescaped is json.Marshal without HTML escaping and without the
// encoder's trailing newline. Events carry code and shell output, where a "<"
// escaped as \u003c would only get in a reader's way.
func encodeUnescaped(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// The wire structs put "type" first; the message types inside them encode
// themselves through their MarshalJSON methods.

type typeOnlyWire struct {
	Type string `json:"type"`
}

type messageWire struct {
	Type    string     `json:"type"`
	Message ai.Message `json:"message"`
}

type messageUpdateWire struct {
	Type string `json:"type"`
	// Encoded from one of the four assistant event wires below: their shapes
	// differ, so only their encoding has a single type.
	AssistantEvent json.RawMessage `json:"assistantEvent"`
}

type turnEndWire struct {
	Type        string                 `json:"type"`
	Message     ai.AssistantMessage    `json:"message"`
	ToolResults []ai.ToolResultMessage `json:"toolResults"`
}

type agentEndWire struct {
	Type     string         `json:"type"`
	Messages []AgentMessage `json:"messages"`
}

type toolExecutionStartWire struct {
	Type       string `json:"type"`
	ToolCallID string `json:"toolCallId"`
	ToolName   string `json:"toolName"`
	Args       string `json:"args"` // a string for the same reason as ToolCall's arguments
}

type toolExecutionEndWire struct {
	Type       string               `json:"type"`
	ToolCallID string               `json:"toolCallId"`
	ToolName   string               `json:"toolName"`
	Result     ai.ToolResultMessage `json:"result"`
}

type deltaWire struct {
	Type         string `json:"type"`
	ContentIndex int    `json:"contentIndex"`
	Delta        string `json:"delta"`
}

type toolCallStartWire struct {
	Type         string `json:"type"`
	ContentIndex int    `json:"contentIndex"`
	ID           string `json:"id"`
	ToolName     string `json:"toolName"`
}

type toolCallEndWire struct {
	Type         string      `json:"type"`
	ContentIndex int         `json:"contentIndex"`
	ToolCall     ai.ToolCall `json:"toolCall"`
}

// eventWire maps an event to the struct that encodes it.
func eventWire(e AgentEvent) (any, error) {
	switch e := e.(type) {
	case AgentStart, TurnStart:
		return typeOnlyWire{Type: e.Type()}, nil
	case MessageStart:
		return messageWire{Type: e.Type(), Message: e.Message}, nil
	case MessageEnd:
		return messageWire{Type: e.Type(), Message: e.Message}, nil
	case MessageUpdate:
		update, err := encodeAssistantEvent(e.AssistantEvent)
		if err != nil {
			return nil, err
		}
		return messageUpdateWire{Type: e.Type(), AssistantEvent: update}, nil
	case TurnEnd:
		// A reader expects a list; null would make every consumer check for it.
		results := e.ToolResults
		if results == nil {
			results = []ai.ToolResultMessage{}
		}
		return turnEndWire{Type: e.Type(), Message: e.Message, ToolResults: results}, nil
	case AgentEnd:
		messages := e.Messages
		if messages == nil {
			messages = []AgentMessage{}
		}
		return agentEndWire{Type: e.Type(), Messages: messages}, nil
	case ToolExecutionStart:
		return toolExecutionStartWire{Type: e.Type(), ToolCallID: e.ToolCallID, ToolName: e.ToolName, Args: string(e.Args)}, nil
	case ToolExecutionEnd:
		return toolExecutionEndWire{Type: e.Type(), ToolCallID: e.ToolCallID, ToolName: e.ToolName, Result: e.Result}, nil
	}
	return nil, fmt.Errorf("agent: MarshalEvent has no encoding for %T", e)
}

// encodeAssistantEvent keeps only the delta: the message so far is in Partial,
// and repeating it in every update would make the stream quadratic in size.
func encodeAssistantEvent(e ai.AssistantEvent) (json.RawMessage, error) {
	switch e := e.(type) {
	case ai.EventTextDelta:
		return encodeUnescaped(deltaWire{Type: "text_delta", ContentIndex: e.ContentIndex, Delta: e.Delta})
	case ai.EventToolCallStart:
		// The start event carries no call of its own; the partial holds its id and name.
		if e.ContentIndex < 0 || e.ContentIndex >= len(e.Partial.Content) {
			return nil, fmt.Errorf("agent: toolcall_start content index %d is outside the partial message (%d blocks)",
				e.ContentIndex, len(e.Partial.Content))
		}
		call, ok := e.Partial.Content[e.ContentIndex].(ai.ToolCall)
		if !ok {
			return nil, fmt.Errorf("agent: toolcall_start content index %d holds %T, not a tool call",
				e.ContentIndex, e.Partial.Content[e.ContentIndex])
		}
		return encodeUnescaped(toolCallStartWire{Type: "toolcall_start", ContentIndex: e.ContentIndex, ID: call.ID, ToolName: call.Name})
	case ai.EventToolCallDelta:
		return encodeUnescaped(deltaWire{Type: "toolcall_delta", ContentIndex: e.ContentIndex, Delta: e.Delta})
	case ai.EventToolCallEnd:
		return encodeUnescaped(toolCallEndWire{Type: "toolcall_end", ContentIndex: e.ContentIndex, ToolCall: e.ToolCall})
	}
	// The loop wraps only the four events above in message_update; start, done
	// and error become message_start and message_end.
	return nil, fmt.Errorf("agent: message_update cannot carry %T", e)
}

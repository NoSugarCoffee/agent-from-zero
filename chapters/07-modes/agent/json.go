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
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	// Events carry code and shell output, where < for < would only get in a reader's way.
	enc.SetEscapeHTML(false)
	if err := enc.Encode(wire); err != nil {
		return nil, fmt.Errorf("agent: encode %s event: %w", e.Type(), err)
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
	Type           string `json:"type"`
	AssistantEvent any    `json:"assistantEvent"` // one of the four assistant event wires below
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
		update, err := assistantEventWire(e.AssistantEvent)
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

// assistantEventWire keeps only the delta: the message so far is in Partial,
// and repeating it in every update would make the stream quadratic in size.
func assistantEventWire(e ai.AssistantEvent) (any, error) {
	switch e := e.(type) {
	case ai.EventTextDelta:
		return deltaWire{Type: "text_delta", ContentIndex: e.ContentIndex, Delta: e.Delta}, nil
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
		return toolCallStartWire{Type: "toolcall_start", ContentIndex: e.ContentIndex, ID: call.ID, ToolName: call.Name}, nil
	case ai.EventToolCallDelta:
		return deltaWire{Type: "toolcall_delta", ContentIndex: e.ContentIndex, Delta: e.Delta}, nil
	case ai.EventToolCallEnd:
		return toolCallEndWire{Type: "toolcall_end", ContentIndex: e.ContentIndex, ToolCall: e.ToolCall}, nil
	}
	// The loop wraps only the four events above in message_update; start, done
	// and error become message_start and message_end.
	return nil, fmt.Errorf("agent: message_update cannot carry %T", e)
}

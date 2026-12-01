package agent_test

import (
	"strings"
	"testing"

	"afz/agent"
	"afz/ai"
)

func TestMarshalEventExactLines(t *testing.T) {
	readCall := ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"a.txt"}`)}
	startedCall := ai.AssistantMessage{Content: []ai.AssistantContent{ai.ToolCall{ID: "call_1", Name: "read"}}}
	finishedCall := ai.AssistantMessage{Content: []ai.AssistantContent{readCall}}

	cases := []struct {
		name  string
		event agent.AgentEvent
		want  string
	}{
		{"agent_start", agent.AgentStart{}, `{"type":"agent_start"}`},
		{"turn_start", agent.TurnStart{}, `{"type":"turn_start"}`},
		{
			"message_end",
			agent.MessageEnd{Message: ai.UserMessage{Text: "你好"}},
			`{"type":"message_end","message":{"role":"user","text":"你好"}}`,
		},
		{
			"text_delta",
			agent.MessageUpdate{
				Message:        ai.AssistantMessage{Content: []ai.AssistantContent{ai.TextContent{Text: "你好"}}},
				AssistantEvent: ai.EventTextDelta{ContentIndex: 0, Delta: "你好"},
			},
			`{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":"你好"}}`,
		},
		{
			"toolcall_start",
			agent.MessageUpdate{
				Message:        startedCall,
				AssistantEvent: ai.EventToolCallStart{ContentIndex: 0, Partial: startedCall},
			},
			`{"type":"message_update","assistantEvent":{"type":"toolcall_start","contentIndex":0,"id":"call_1","toolName":"read"}}`,
		},
		{
			"toolcall_delta",
			agent.MessageUpdate{
				Message:        startedCall,
				AssistantEvent: ai.EventToolCallDelta{ContentIndex: 0, Delta: `{"pa`},
			},
			`{"type":"message_update","assistantEvent":{"type":"toolcall_delta","contentIndex":0,"delta":"{\"pa"}}`,
		},
		{
			"toolcall_end",
			agent.MessageUpdate{
				Message:        finishedCall,
				AssistantEvent: ai.EventToolCallEnd{ContentIndex: 0, ToolCall: readCall, Partial: finishedCall},
			},
			`{"type":"message_update","assistantEvent":{"type":"toolcall_end","contentIndex":0,"toolCall":{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"a.txt\"}"}}}`,
		},
		{
			"tool_execution_start",
			agent.ToolExecutionStart{ToolCallID: "call_1", ToolName: "read", Args: []byte(`{"path":"a.txt"}`)},
			`{"type":"tool_execution_start","toolCallId":"call_1","toolName":"read","args":"{\"path\":\"a.txt\"}"}`,
		},
		{
			"tool_execution_end",
			agent.ToolExecutionEnd{ToolCallID: "call_1", ToolName: "read",
				Result: ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "read", Text: "x", IsError: false}},
			`{"type":"tool_execution_end","toolCallId":"call_1","toolName":"read","result":{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"x","isError":false}}`,
		},
		{
			"turn_end without tool results",
			agent.TurnEnd{Message: ai.AssistantMessage{StopReason: ai.StopReasonStop}, ToolResults: nil},
			`{"type":"turn_end","message":{"role":"assistant","content":[],"stopReason":"stop","usage":{"input":0,"output":0}},"toolResults":[]}`,
		},
		{
			"agent_end",
			agent.AgentEnd{Messages: []agent.AgentMessage{ai.UserMessage{Text: "你好"}}},
			`{"type":"agent_end","messages":[{"role":"user","text":"你好"}]}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data, err := agent.MarshalEvent(c.event)
			if err != nil {
				t.Fatalf("MarshalEvent returned %v", err)
			}
			if string(data) != c.want {
				t.Errorf("got  %s\nwant %s", data, c.want)
			}
		})
	}
}

func TestMarshalEventDoesNotEscapeHTML(t *testing.T) {
	cases := []struct {
		name  string
		event agent.AgentEvent
		want  string
	}{
		{
			"message_end",
			agent.MessageEnd{Message: ai.AssistantMessage{
				Content:    []ai.AssistantContent{ai.TextContent{Text: "a < b && c"}},
				StopReason: ai.StopReasonStop,
			}},
			`"text":"a < b && c"`,
		},
		{
			"message_update",
			agent.MessageUpdate{AssistantEvent: ai.EventTextDelta{ContentIndex: 0, Delta: "a < b && c"}},
			`"delta":"a < b && c"`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data, err := agent.MarshalEvent(c.event)
			if err != nil {
				t.Fatalf("MarshalEvent returned %v", err)
			}
			if !strings.Contains(string(data), c.want) {
				t.Errorf("got %s, want the raw < and &", data)
			}
		})
	}
}

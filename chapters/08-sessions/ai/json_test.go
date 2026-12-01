package ai_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"afz/ai"
)

func marshal(t *testing.T, m ai.Message) string {
	t.Helper()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("json.Marshal returned %v", err)
	}
	return string(data)
}

func TestMarshalMessagesExactBytes(t *testing.T) {
	cases := []struct {
		name    string
		message ai.Message
		want    string
	}{
		{"user", ai.UserMessage{Text: "你好"}, `{"role":"user","text":"你好"}`},
		{"user sample", ai.UserMessage{Text: "…"}, `{"role":"user","text":"…"}`},
		{
			"assistant",
			ai.AssistantMessage{
				Content: []ai.AssistantContent{
					ai.TextContent{Text: "…"},
					ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"a.txt"}`)},
				},
				StopReason: ai.StopReasonToolUse,
				Usage:      ai.Usage{Input: 7, Output: 8},
			},
			`{"role":"assistant","content":[{"type":"text","text":"…"},{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"a.txt\"}"}],"stopReason":"toolUse","usage":{"input":7,"output":8}}`,
		},
		{
			"tool result",
			ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "read", Text: "…", IsError: false},
			`{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"…","isError":false}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := marshal(t, c.message); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

func TestMarshalKeepsInvalidArguments(t *testing.T) {
	cases := []struct {
		name      string
		arguments json.RawMessage
		want      string
	}{
		{"cut off", json.RawMessage(`{"pa`), `"arguments":"{\"pa"`},
		{"empty", json.RawMessage{}, `"arguments":""`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data, err := json.Marshal(ai.ToolCall{ID: "call_1", Name: "read", Arguments: c.arguments})
			if err != nil {
				t.Fatalf("json.Marshal returned %v", err)
			}
			if !strings.Contains(string(data), c.want) {
				t.Errorf("got %s, want it to contain %s", data, c.want)
			}
		})
	}
}

func TestMarshalErrorMessageOnlyWhenSet(t *testing.T) {
	failed := marshal(t, ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "boom"})
	if !strings.Contains(failed, `"errorMessage":"boom"`) {
		t.Errorf("got %s, want it to contain \"errorMessage\":\"boom\"", failed)
	}
	normal := marshal(t, ai.FauxMessage(ai.TextContent{Text: "好"}))
	if strings.Contains(normal, "errorMessage") {
		t.Errorf("got %s, want no errorMessage", normal)
	}
}

func TestMarshalEmptyAssistantContent(t *testing.T) {
	got := marshal(t, ai.AssistantMessage{Content: nil, StopReason: ai.StopReasonStop})
	if !strings.Contains(got, `"content":[]`) {
		t.Errorf("got %s, want \"content\":[]", got)
	}
}

func TestUnmarshalMessageRoundTrips(t *testing.T) {
	messages := []ai.Message{
		ai.UserMessage{Text: "package.json 里有什么？<b>"},
		ai.AssistantMessage{
			Content: []ai.AssistantContent{
				ai.TextContent{Text: "我先看看。"},
				ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"package.json"}`)},
				ai.ToolCall{ID: "call_2", Name: "read", Arguments: []byte(`{"pa`)},
			},
			StopReason:   ai.StopReasonError,
			ErrorMessage: "connection reset",
			Usage:        ai.Usage{Input: 7, Output: 8},
		},
		ai.AssistantMessage{StopReason: ai.StopReasonStop},
		ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "read", Text: "{}", IsError: true},
	}
	for _, m := range messages {
		data := marshal(t, m)
		got, err := ai.UnmarshalMessage([]byte(data))
		if err != nil {
			t.Fatalf("UnmarshalMessage(%s) returned %v", data, err)
		}
		if !reflect.DeepEqual(got, m) {
			t.Errorf("round trip of %s:\ngot  %#v\nwant %#v", data, got, m)
		}
	}
}

func TestUnmarshalMessageRejectsUnknownRoleAndContent(t *testing.T) {
	cases := []struct {
		name string
		data string
		want string
	}{
		{"role", `{"role":"system","text":"x"}`, "system"},
		{"content", `{"role":"assistant","content":[{"type":"image","data":"…"}],"stopReason":"stop","usage":{"input":0,"output":0}}`, "image"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ai.UnmarshalMessage([]byte(c.data))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("UnmarshalMessage returned %v, want an error naming %q", err, c.want)
			}
		})
	}
}

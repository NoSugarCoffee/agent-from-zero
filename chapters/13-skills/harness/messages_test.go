package harness_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"afz/agent"
	"afz/ai"
	"afz/harness"
)

func TestConvertToLLMExactText(t *testing.T) {
	cases := []struct {
		name    string
		message harness.BashExecutionMessage
		want    string
	}{
		{"success", harness.BashExecutionMessage{Command: "ls", Output: "a.txt\n", ExitCode: 0},
			"Ran `ls`\n```\na.txt\n```"},
		{"non-zero exit", harness.BashExecutionMessage{Command: "ls", Output: "a.txt\n", ExitCode: 2},
			"Ran `ls`\n```\na.txt\n```\n\nCommand exited with code 2"},
		{"no output", harness.BashExecutionMessage{Command: "true", Output: "", ExitCode: 0},
			"Ran `true`\n```\n(no output)\n```"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := harness.ConvertToLLM([]agent.AgentMessage{c.message})
			want := []ai.Message{ai.UserMessage{Text: c.want}}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("ConvertToLLM = %#v, want %#v", got, want)
			}
		})
	}
}

// otherMessage is a role no layer knows.
type otherMessage struct{}

func (otherMessage) Role() ai.Role { return "other" }

func TestConvertToLLMPassesModelMessagesAndDropsUnknown(t *testing.T) {
	user := ai.UserMessage{Text: "你好"}
	reply := ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"a.txt"}`)})
	result := ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "read", Text: "第一行\n", IsError: false}
	got := harness.ConvertToLLM([]agent.AgentMessage{user, otherMessage{}, reply, result})
	if want := []ai.Message{user, reply, result}; !reflect.DeepEqual(got, want) {
		t.Errorf("ConvertToLLM = %#v, want %#v", got, want)
	}
}

func TestBashExecutionMessageJSONRoundTrip(t *testing.T) {
	m := harness.BashExecutionMessage{Command: "ls", Output: "a.txt\n", ExitCode: 0}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("Marshal returned %v", err)
	}
	if want := `{"role":"bashExecution","command":"ls","output":"a.txt\n","exitCode":0}`; string(data) != want {
		t.Errorf("Marshal = %s, want %s", data, want)
	}

	messages := []agent.AgentMessage{
		m,
		// Shell commands are full of characters that HTML escaping would turn into >.
		harness.BashExecutionMessage{Command: "ls > out && cat <out", Output: "", ExitCode: 1},
		ai.UserMessage{Text: "你好"},
		ai.FauxMessage(ai.TextContent{Text: "好"}, ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"a.txt"}`)}),
		ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "read", Text: "第一行\n", IsError: true},
	}
	for _, want := range messages {
		data, err := json.Marshal(want)
		if err != nil {
			t.Fatalf("Marshal(%#v) returned %v", want, err)
		}
		got, err := harness.UnmarshalMessage(data)
		if err != nil {
			t.Fatalf("UnmarshalMessage(%s) returned %v", data, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("UnmarshalMessage(%s) = %#v, want %#v", data, got, want)
		}
	}
	// json.Marshal escapes HTML in any case; the session file uses an encoder that does not.
	var buf strings.Builder
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(messages[1]); err != nil {
		t.Fatal(err)
	}
	if want := `{"role":"bashExecution","command":"ls > out && cat <out","output":"","exitCode":1}` + "\n"; buf.String() != want {
		t.Errorf("an encoder without HTML escaping wrote %s, want %s", buf.String(), want)
	}
}

func TestConvertCompactionSummaryExactText(t *testing.T) {
	got := harness.ConvertToLLM([]agent.AgentMessage{harness.CompactionSummaryMessage{Summary: "## Goal\n读懂 a.txt", TokensBefore: 1234}})
	want := []ai.Message{ai.UserMessage{Text: "The conversation history before this point was compacted into the following summary:\n\n<summary>\n## Goal\n读懂 a.txt\n</summary>"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ConvertToLLM = %#v, want %#v", got, want)
	}
}

func TestCompactionSummaryJSON(t *testing.T) {
	m := harness.CompactionSummaryMessage{Summary: "## Goal\n读懂 a.txt", TokensBefore: 1234}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("Marshal returned %v", err)
	}
	if want := `{"role":"compactionSummary","summary":"## Goal\n读懂 a.txt","tokensBefore":1234}`; string(data) != want {
		t.Errorf("Marshal = %s, want %s", data, want)
	}
	if m.Role() != harness.RoleCompactionSummary || harness.RoleCompactionSummary != "compactionSummary" {
		t.Errorf("Role() = %q, want compactionSummary", m.Role())
	}
}

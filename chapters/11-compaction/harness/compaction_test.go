package harness_test

import (
	"context"
	"strings"
	"testing"

	"afz/agent"
	"afz/ai"
	"afz/harness"
)

func TestEstimateContextTokens(t *testing.T) {
	question := ai.UserMessage{Text: "12345678"} // 2 tokens
	withUsage := answer("1234")                  // 1 token by its text
	withUsage.Usage = ai.Usage{Input: 100, Output: 20}
	failed := ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "boom", Usage: ai.Usage{Input: 500, Output: 0}}
	result := ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "read", Text: "1234"} // 1 token

	cases := []struct {
		name     string
		messages []agent.AgentMessage
		want     int
	}{
		{"empty", nil, 0},
		{"no usage: every message by its text", []agent.AgentMessage{question, answer("1234"), result}, 2 + 1 + 1},
		{"the last usage plus the text after it", []agent.AgentMessage{question, withUsage, question}, 120 + 2},
		{"a failed answer is no usage source", []agent.AgentMessage{question, withUsage, result, failed, question}, 120 + 1 + 0 + 2},
		{"tool calls count by name and arguments", []agent.AgentMessage{
			ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"a.txt"}`)}),
		}, 1 + 4},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := harness.EstimateContextTokens(c.messages); got != c.want {
				t.Errorf("EstimateContextTokens = %d, want %d", got, c.want)
			}
		})
	}
}

// readTwiceEntries is two turns that each read a file and answer; the tool results are long,
// so a cut by size alone would often land on one of them.
func readTwiceEntries(t *testing.T) []harness.SessionEntry {
	t.Helper()
	m := harness.InMemorySession()
	long := strings.Repeat("内容", 200)
	appendAll(t, m,
		ai.UserMessage{Text: "读 a.txt"},
		ai.FauxMessage(call("call_1", "read", `{"path":"a.txt"}`)),
		ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "read", Text: long},
		answer("a.txt 读完了"),
		ai.UserMessage{Text: "读 b.txt"},
		ai.FauxMessage(call("call_2", "read", `{"path":"b.txt"}`)),
		ai.ToolResultMessage{ToolCallID: "call_2", ToolName: "read", Text: long},
		answer("b.txt 读完了"),
	)
	return m.Entries()
}

func TestFindCutPointNeverSplitsAToolCall(t *testing.T) {
	entries := readTwiceEntries(t)
	found := false
	for keep := 0; keep <= 400; keep += 5 {
		index, ok := harness.FindCutPoint(entries, keep)
		if !ok {
			continue
		}
		found = true
		if _, isUser := entries[index].Message.(ai.UserMessage); !isUser {
			t.Errorf("keep %d: cut at entry %s, a %s message, want a user message", keep, entries[index].ID, entries[index].Message.Role())
			continue
		}
		calls := map[string]bool{}
		for _, entry := range entries[index:] {
			switch m := entry.Message.(type) {
			case ai.AssistantMessage:
				for _, c := range m.ToolCalls() {
					calls[c.ID] = true
				}
			case ai.ToolResultMessage:
				if !calls[m.ToolCallID] {
					t.Errorf("keep %d: kept result %s has no call in the kept part", keep, m.ToolCallID)
				}
			}
		}
	}
	if !found {
		t.Fatal("no keep value found a cut point")
	}
	if index, ok := harness.FindCutPoint(entries, 0); !ok || index != 4 {
		t.Errorf("FindCutPoint(keep 0) = %d, %v; want 4 (the newest user message), true", index, ok)
	}
	if _, ok := harness.FindCutPoint(entries, 100000); ok {
		t.Error("FindCutPoint(keep 100000) found a cut point in a conversation shorter than that")
	}
}

func TestFindCutPointNothingToSummarize(t *testing.T) {
	m := harness.InMemorySession()
	appendAll(t, m, ai.UserMessage{Text: "你好"}, answer("你好！"))
	if index, ok := harness.FindCutPoint(m.Entries(), 0); ok {
		t.Errorf("FindCutPoint on one turn = %d, true; want ok false", index)
	}
	if _, ok := harness.FindCutPoint(nil, 0); ok {
		t.Error("FindCutPoint on no entries returned ok true")
	}
}

// summarizeInput is one of each kind of message the summary request writes out.
func summarizeInput() []agent.AgentMessage {
	return []agent.AgentMessage{
		ai.UserMessage{Text: "a.txt 里有什么？"},
		ai.FauxMessage(ai.TextContent{Text: "我读一下。"}, call("call_1", "read", `{"path":"a.txt"}`)),
		ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "read", Text: "第一行\n"},
		harness.BashExecutionMessage{Command: "ls", Output: "a.txt\n"},
		answer("只有一行。"),
	}
}

func TestSummarizeRequest(t *testing.T) {
	faux := ai.NewFaux(answer("## Goal\n新摘要"), answer("## Goal\n第一份"))
	summary, err := harness.Summarize(context.Background(), faux.Stream, summarizeInput(), "## Goal\n旧摘要", "重点记下文件名")
	if err != nil {
		t.Fatalf("Summarize returned %v", err)
	}
	if summary != "## Goal\n新摘要" {
		t.Errorf("Summarize = %q, want the model's text", summary)
	}
	req := faux.Calls()[0]
	if want := "You are a context summarization assistant. Read the conversation and write a structured summary that another assistant can continue from. Do not continue the conversation."; req.SystemPrompt != want {
		t.Errorf("system prompt is %q, want %q", req.SystemPrompt, want)
	}
	if len(req.Tools) != 0 {
		t.Errorf("request offers %d tools, want none", len(req.Tools))
	}
	if len(req.Messages) != 1 {
		t.Fatalf("request has %d messages, want 1", len(req.Messages))
	}
	user, ok := req.Messages[0].(ai.UserMessage)
	if !ok {
		t.Fatalf("request message is %T, want a user message", req.Messages[0])
	}
	for _, want := range []string{
		"<previous-summary>\n## Goal\n旧摘要\n</previous-summary>",
		"<conversation>\n[User] a.txt 里有什么？\n[Assistant] 我读一下。\n[Tool call read] {\"path\":\"a.txt\"}\n[Tool result read] 第一行\n[Bash] ",
		"[Assistant] 只有一行。\n</conversation>",
		"## Goal", "## Progress", "## Key Decisions", "## Next Steps",
		"\nAdditional focus: 重点记下文件名",
	} {
		if !strings.Contains(user.Text, want) {
			t.Errorf("request text lacks %q:\n%s", want, user.Text)
		}
	}

	if _, err := harness.Summarize(context.Background(), faux.Stream, summarizeInput(), "", ""); err != nil {
		t.Fatalf("Summarize returned %v", err)
	}
	text := faux.Calls()[1].Messages[0].(ai.UserMessage).Text
	for _, unwanted := range []string{"<previous-summary>", "Additional focus:"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("request without a previous summary or instructions contains %q:\n%s", unwanted, text)
		}
	}
}

func TestSummarizeFailures(t *testing.T) {
	failed := ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "openai: HTTP 500"}
	truncated := answer("## Goal\n写到一半")
	truncated.StopReason = ai.StopReasonLength
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	cases := []struct {
		name  string
		ctx   context.Context
		reply ai.AssistantMessage
		want  string
	}{
		{"model error", context.Background(), failed, "openai: HTTP 500"},
		{"cut off at the output limit", context.Background(), truncated, "cut off"},
		{"aborted", cancelled, answer("不会用到"), "aborted"},
		{"empty answer", context.Background(), answer(""), "empty"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			faux := ai.NewFaux(c.reply)
			summary, err := harness.Summarize(c.ctx, faux.Stream, summarizeInput(), "", "")
			if err == nil {
				t.Fatalf("Summarize returned %q and no error", summary)
			}
			if !strings.HasPrefix(err.Error(), "summarize: ") || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Summarize error is %q, want it to start with \"summarize: \" and name %q", err, c.want)
			}
		})
	}
}

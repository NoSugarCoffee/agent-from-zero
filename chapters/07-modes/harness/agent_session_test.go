package harness_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"afz/agent"
	"afz/ai"
	"afz/harness"
	"afz/tools"
)

func newSession(t *testing.T, dir string, faux *ai.Faux) *harness.AgentSession {
	t.Helper()
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         faux.Stream,
		Tools:          tools.Coding(dir),
		ContextCeiling: dir,
	})
	if err != nil {
		t.Fatalf("CreateAgentSession returned %v", err)
	}
	return s
}

func call(id, name, args string) ai.ToolCall {
	return ai.ToolCall{ID: id, Name: name, Arguments: []byte(args)}
}

func TestCreateAgentSessionSendsSystemPromptAndTools(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "AGENTS.md"), "用中文回答。")
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "好的"}))
	s := newSession(t, dir, faux)

	if err := s.Prompt(context.Background(), "你好"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	calls := faux.Calls()
	if len(calls) != 1 {
		t.Fatalf("model was called %d times, want 1", len(calls))
	}
	if calls[0].SystemPrompt != s.SystemPrompt() {
		t.Errorf("request system prompt differs from SystemPrompt():\n%s\n\nvs\n%s", calls[0].SystemPrompt, s.SystemPrompt())
	}
	if !strings.Contains(s.SystemPrompt(), "用中文回答。") {
		t.Errorf("system prompt lacks the AGENTS.md content:\n%s", s.SystemPrompt())
	}
	var names []string
	for _, d := range calls[0].Tools {
		names = append(names, d.Name)
	}
	if want := []string{"read", "bash", "edit", "write"}; !slices.Equal(names, want) {
		t.Errorf("request tools are %v, want %v", names, want)
	}
}

func TestCreateAgentSessionRejectsMissingOptions(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	writeFile(t, file, "x")
	stream := ai.NewFaux().Stream

	cases := []struct {
		name string
		opts harness.SessionOptions
		want string
	}{
		{"empty cwd", harness.SessionOptions{Cwd: "", Stream: stream}, "Cwd"},
		{"missing cwd", harness.SessionOptions{Cwd: filepath.Join(dir, "missing"), Stream: stream}, "Cwd"},
		{"cwd is a file", harness.SessionOptions{Cwd: file, Stream: stream}, "Cwd"},
		{"nil stream", harness.SessionOptions{Cwd: dir, Stream: nil}, "Stream"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := harness.CreateAgentSession(c.opts)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("CreateAgentSession returned %v, want an error naming %s", err, c.want)
			}
		})
	}
}

func TestAgentSessionEditsAndRunsAFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "hello.sh"), "echo hello\n")
	faux := ai.NewFaux(
		ai.FauxMessage(call("call_1", "read", `{"path":"hello.sh"}`)),
		ai.FauxMessage(call("call_2", "edit", `{"path":"hello.sh","oldText":"hello","newText":"你好"}`)),
		ai.FauxMessage(call("call_3", "bash", `{"command":"sh hello.sh"}`)),
		ai.FauxMessage(ai.TextContent{Text: "改好了，运行输出是：你好"}),
	)
	s := newSession(t, dir, faux)

	if err := s.Prompt(context.Background(), "把 hello.sh 里的 hello 改成你好，再运行它"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if n := len(faux.Calls()); n != 4 {
		t.Fatalf("model was called %d times, want 4", n)
	}
	data, err := os.ReadFile(filepath.Join(dir, "hello.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "echo 你好\n" {
		t.Errorf("hello.sh is %q, want %q", data, "echo 你好\n")
	}
	var results []ai.ToolResultMessage
	for _, m := range s.Messages() {
		if r, ok := m.(ai.ToolResultMessage); ok {
			results = append(results, r)
		}
	}
	if len(results) != 3 {
		t.Fatalf("got %d tool results, want 3", len(results))
	}
	if results[2].Text != "你好\n" || results[2].IsError {
		t.Errorf("third tool result is %#v, want text %q", results[2], "你好\n")
	}
}

func TestAgentSessionSteerAndAbortReachTheAgent(t *testing.T) {
	t.Run("steer and follow-up", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "hello.sh"), "echo hello\n")
		faux := ai.NewFaux(
			ai.FauxMessage(call("call_1", "read", `{"path":"hello.sh"}`)),
			ai.FauxMessage(ai.TextContent{Text: "它打印 hello"}),
			ai.FauxMessage(ai.TextContent{Text: "打印"}),
		)
		s := newSession(t, dir, faux)
		s.Subscribe(func(e agent.AgentEvent) {
			if e.Type() == "tool_execution_start" {
				s.Steer("顺便说说它打印什么")
			}
		})
		s.FollowUp("用两个字总结")

		if err := s.Prompt(context.Background(), "hello.sh 是做什么的？"); err != nil {
			t.Fatalf("Prompt returned %v", err)
		}
		calls := faux.Calls()
		if len(calls) != 3 {
			t.Fatalf("model was called %d times, want 3", len(calls))
		}
		// Steering arrives right after the tool turn; the follow-up only once the agent would stop.
		if got := lastMessage(calls[1]); got != (ai.UserMessage{Text: "顺便说说它打印什么"}) {
			t.Errorf("second request ends with %#v, want the steering message", got)
		}
		if got := lastMessage(calls[2]); got != (ai.UserMessage{Text: "用两个字总结"}) {
			t.Errorf("third request ends with %#v, want the follow-up message", got)
		}
	})

	t.Run("abort", func(t *testing.T) {
		dir := t.TempDir()
		faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "从前有座山，山里有座庙，庙里有个老和尚。"}))
		faux.ChunkRunes = 2
		s := newSession(t, dir, faux)
		updates := 0
		s.Subscribe(func(e agent.AgentEvent) {
			if e.Type() != "message_update" {
				return
			}
			if !s.IsStreaming() {
				t.Error("IsStreaming() is false during a run")
			}
			updates++
			if updates == 2 {
				s.Abort()
			}
		})

		if err := s.Prompt(context.Background(), "讲个故事"); err != nil {
			t.Fatalf("Prompt returned %v", err)
		}
		messages := s.Messages()
		last, ok := messages[len(messages)-1].(ai.AssistantMessage)
		if !ok || last.StopReason != ai.StopReasonAborted {
			t.Fatalf("last message is %#v, want an aborted assistant message", messages[len(messages)-1])
		}
		if s.IsStreaming() {
			t.Error("IsStreaming() is true after Prompt returned")
		}
	})
}

func lastMessage(req ai.Context) ai.Message {
	return req.Messages[len(req.Messages)-1]
}

func TestAgentSessionContinueRunsTheQueue(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "收到"}))
	s := newSession(t, t.TempDir(), faux)
	if s.HasQueuedMessages() {
		t.Fatal("HasQueuedMessages() is true on a new session")
	}
	if err := s.Continue(context.Background()); !errors.Is(err, agent.ErrNothingQueued) {
		t.Fatalf("Continue on empty queues returned %v, want ErrNothingQueued", err)
	}
	s.FollowUp("接着说")
	if !s.HasQueuedMessages() {
		t.Fatal("HasQueuedMessages() is false after FollowUp")
	}
	if err := s.Continue(context.Background()); err != nil {
		t.Fatalf("Continue returned %v", err)
	}
	if got := lastMessage(faux.Calls()[0]); got != (ai.UserMessage{Text: "接着说"}) {
		t.Errorf("request ends with %#v, want the follow-up message", got)
	}
}

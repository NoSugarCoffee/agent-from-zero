package harness_test

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"afz/agent"
	"afz/ai"
	"afz/env"
	"afz/harness"
	"afz/tools"
)

func newSession(t *testing.T, dir string, faux *ai.Faux) *harness.AgentSession {
	t.Helper()
	return newSavedSession(t, dir, faux, harness.InMemorySession())
}

func newSavedSession(t *testing.T, dir string, faux *ai.Faux, m *harness.SessionManager) *harness.AgentSession {
	t.Helper()
	local := localEnv(t, dir)
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         faux.Stream,
		Tools:          tools.Coding(local),
		ContextCeiling: dir,
		Session:        m,
		Env:            local,
	})
	if err != nil {
		t.Fatalf("CreateAgentSession returned %v", err)
	}
	return s
}

// localEnv is an env.Local rooted at dir.
func localEnv(t *testing.T, dir string) *env.Local {
	t.Helper()
	local, err := env.NewLocal(dir)
	if err != nil {
		t.Fatalf("NewLocal returned %v", err)
	}
	return local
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
	session := harness.InMemorySession()
	local := localEnv(t, dir)

	cases := []struct {
		name string
		opts harness.SessionOptions
		want string
	}{
		{"empty cwd", harness.SessionOptions{Cwd: "", Stream: stream, Session: session, Env: local}, "Cwd"},
		{"missing cwd", harness.SessionOptions{Cwd: filepath.Join(dir, "missing"), Stream: stream, Session: session, Env: local}, "Cwd"},
		{"cwd is a file", harness.SessionOptions{Cwd: file, Stream: stream, Session: session, Env: local}, "Cwd"},
		{"nil stream", harness.SessionOptions{Cwd: dir, Stream: nil, Session: session, Env: local}, "Stream"},
		{"nil session", harness.SessionOptions{Cwd: dir, Stream: stream, Session: nil, Env: local}, "Session"},
		{"nil env", harness.SessionOptions{Cwd: dir, Stream: stream, Session: session, Env: nil}, "Env"},
		{"window within reserve plus kept", harness.SessionOptions{Cwd: dir, Stream: stream, Session: session, Env: local,
			Compaction: harness.CompactionSettings{ContextWindow: 100, ReserveTokens: 60, KeepRecentTokens: 40}}, "ContextWindow 100 must be larger than ReserveTokens 60 plus KeepRecentTokens 40"},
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

// readScript asks the model to read hello.sh and then answer.
func readScript() *ai.Faux {
	return ai.NewFaux(
		ai.FauxMessage(call("call_1", "read", `{"path":"hello.sh"}`)),
		ai.FauxMessage(ai.TextContent{Text: "它打印 hello"}),
	)
}

func helloDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "hello.sh"), "echo hello\n")
	return dir
}

// fileRoles returns the role of every entry in the session file, in file order.
func fileRoles(t *testing.T, path string) []ai.Role {
	t.Helper()
	var roles []ai.Role
	for _, e := range openSession(t, path).Entries() {
		roles = append(roles, e.Message.Role())
	}
	return roles
}

func TestAgentSessionSavesEveryMessage(t *testing.T) {
	dir := helloDir(t)
	path := filepath.Join(t.TempDir(), "s.jsonl")
	s := newSavedSession(t, dir, readScript(), openSession(t, path))
	if err := s.Prompt(context.Background(), "hello.sh 是做什么的？"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	want := []ai.Role{ai.RoleUser, ai.RoleAssistant, ai.RoleToolResult, ai.RoleAssistant}
	if got := fileRoles(t, path); !slices.Equal(got, want) {
		t.Errorf("file holds roles %v, want %v", got, want)
	}
}

func TestAgentSessionSavesBeforeOtherListenersRun(t *testing.T) {
	dir := helloDir(t)
	path := filepath.Join(t.TempDir(), "s.jsonl")
	s := newSavedSession(t, dir, readScript(), openSession(t, path))
	ends := 0
	s.Subscribe(func(e agent.AgentEvent) {
		end, ok := e.(agent.MessageEnd)
		if !ok {
			return
		}
		ends++
		entries := openSession(t, path).Entries()
		if len(entries) != ends || !reflect.DeepEqual(entries[ends-1].Message, end.Message) {
			t.Errorf("at message_end %d the file holds %d entries, want this message as the last of %d", ends, len(entries), ends)
		}
	})
	if err := s.Prompt(context.Background(), "hello.sh 是做什么的？"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if ends != 4 {
		t.Errorf("saw %d message_end events, want 4", ends)
	}
}

func TestAgentSessionContinuesFromAFile(t *testing.T) {
	dir := helloDir(t)
	path := filepath.Join(t.TempDir(), "s.jsonl")
	first := newSavedSession(t, dir, readScript(), openSession(t, path))
	if err := first.Prompt(context.Background(), "hello.sh 是做什么的？"); err != nil {
		t.Fatalf("first Prompt returned %v", err)
	}

	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "不客气"}))
	second := newSavedSession(t, dir, faux, openSession(t, path))
	if err := second.Prompt(context.Background(), "谢谢"); err != nil {
		t.Fatalf("second Prompt returned %v", err)
	}
	want := append(first.Messages(), ai.UserMessage{Text: "谢谢"})
	if got := faux.Calls()[0].Messages; !reflect.DeepEqual(got, want) {
		t.Errorf("second session's first request carried\n%#v\nwant\n%#v", got, want)
	}
}

func TestAgentSessionBranch(t *testing.T) {
	faux := ai.NewFaux(
		ai.FauxMessage(ai.TextContent{Text: "第一答"}),
		ai.FauxMessage(ai.TextContent{Text: "第二答"}),
		ai.FauxMessage(ai.TextContent{Text: "新的答"}),
	)
	s := newSession(t, t.TempDir(), faux)
	for _, text := range []string{"第一问", "第二问"} {
		if err := s.Prompt(context.Background(), text); err != nil {
			t.Fatalf("Prompt(%s) returned %v", text, err)
		}
	}
	if err := s.Branch("2"); err != nil {
		t.Fatalf("Branch(2) returned %v", err)
	}
	var busyErr error
	unsubscribe := s.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "agent_start" {
			busyErr = s.Branch("1")
		}
	})
	if err := s.Prompt(context.Background(), "新的问题"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	unsubscribe()
	if !errors.Is(busyErr, agent.ErrBusy) {
		t.Errorf("Branch during a run returned %v, want ErrBusy", busyErr)
	}
	got := faux.Calls()[2].Messages
	want := []agent.AgentMessage{
		ai.UserMessage{Text: "第一问"},
		faux.Calls()[1].Messages[1],
		ai.UserMessage{Text: "新的问题"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("request after the branch carried\n%#v\nwant\n%#v", got, want)
	}
	if s.SessionManager().LeafID() != "6" {
		t.Errorf("LeafID() = %q, want 6", s.SessionManager().LeafID())
	}
}

func TestAgentSessionReportsSaveFailure(t *testing.T) {
	skipIfRoot(t)
	sessions := t.TempDir()
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "你好"}))
	s := newSavedSession(t, t.TempDir(), faux, openSession(t, filepath.Join(sessions, "s.jsonl")))
	makeReadOnly(t, sessions, 0o555, 0o755)

	err := s.Prompt(context.Background(), "你好")
	if err == nil || !strings.HasPrefix(err.Error(), "save session: ") {
		t.Fatalf("Prompt returned %v, want an error starting with \"save session: \"", err)
	}
	if n := len(faux.Calls()); n > 1 {
		t.Errorf("model was called %d times, want at most 1", n)
	}
}

func TestAgentSessionResetsTheTranscriptAfterASaveFailure(t *testing.T) {
	skipIfRoot(t)
	path := filepath.Join(t.TempDir(), "s.jsonl")
	faux := ai.NewFaux(
		ai.FauxMessage(ai.TextContent{Text: "第一答"}),
		ai.FauxMessage(ai.TextContent{Text: "第二答，存不下"}),
		ai.FauxMessage(ai.TextContent{Text: "第三答"}),
	)
	s := newSavedSession(t, t.TempDir(), faux, openSession(t, path))
	if err := s.Prompt(context.Background(), "第一问"); err != nil {
		t.Fatalf("first Prompt returned %v", err)
	}
	// After the second question is saved, the file turns read-only, so its answer cannot be.
	unsubscribe := s.Subscribe(func(e agent.AgentEvent) {
		if end, ok := e.(agent.MessageEnd); ok && end.Message == (ai.UserMessage{Text: "第二问"}) {
			makeReadOnly(t, path, 0o444, 0o644)
		}
	})
	err := s.Prompt(context.Background(), "第二问")
	unsubscribe()
	if err == nil || !strings.HasPrefix(err.Error(), "save session: ") {
		t.Fatalf("second Prompt returned %v, want a save error", err)
	}
	saved := openSession(t, path).BuildContext()
	if got := s.Messages(); !reflect.DeepEqual(got, saved) {
		t.Errorf("after the failure Messages() =\n%#v\nwant what the file holds\n%#v", got, saved)
	}

	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Prompt(context.Background(), "第三问"); err != nil {
		t.Fatalf("third Prompt returned %v", err)
	}
	request := faux.Calls()[2].Messages
	if want := append(saved, ai.UserMessage{Text: "第三问"}); !reflect.DeepEqual(request, want) {
		t.Errorf("third request carried\n%#v\nwant the saved path and the new question\n%#v", request, want)
	}
	if got, want := openSession(t, path).BuildContext(), s.Messages(); !reflect.DeepEqual(got, want) {
		t.Errorf("reopened file holds\n%#v\nwant the transcript\n%#v", got, want)
	}
}

func TestCreateAgentSessionAnswersUnfinishedToolCalls(t *testing.T) {
	dir := helloDir(t)
	path := filepath.Join(t.TempDir(), "s.jsonl")
	// The process died while the second of two calls ran: one result is saved, the other is not.
	appendAll(t, openSession(t, path),
		ai.UserMessage{Text: "看看 hello.sh 和 a.txt"},
		ai.FauxMessage(call("call_1", "read", `{"path":"hello.sh"}`), call("call_2", "bash", `{"command":"cat a.txt"}`)),
		ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "read", Text: "echo hello\n", IsError: false},
	)

	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "好的"}))
	s := newSavedSession(t, dir, faux, openSession(t, path))
	entries := openSession(t, path).Entries()
	if len(entries) != 4 {
		t.Fatalf("file has %d entries after CreateAgentSession, want 4", len(entries))
	}
	want := ai.ToolResultMessage{ToolCallID: "call_2", ToolName: "bash", Text: "No result: the session ended before this tool finished.", IsError: true}
	if last := entries[3]; last.ParentID != "3" || last.Message != want {
		t.Errorf("last entry is %#v under %q, want %#v under 3", last.Message, last.ParentID, want)
	}

	if err := s.Prompt(context.Background(), "继续"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	answered := map[string]bool{}
	var calls []string
	for _, m := range faux.Calls()[0].Messages {
		switch m := m.(type) {
		case ai.AssistantMessage:
			for _, c := range m.ToolCalls() {
				calls = append(calls, c.ID)
			}
		case ai.ToolResultMessage:
			answered[m.ToolCallID] = true
		}
	}
	for _, id := range calls {
		if !answered[id] {
			t.Errorf("request has tool call %s without a result", id)
		}
	}
}

func TestCreateAgentSessionReportsAFailedRepair(t *testing.T) {
	skipIfRoot(t)
	path := filepath.Join(t.TempDir(), "s.jsonl")
	appendAll(t, openSession(t, path), ai.UserMessage{Text: "跑一下"}, ai.FauxMessage(call("call_1", "bash", `{"command":"sleep 100"}`)))
	makeReadOnly(t, path, 0o444, 0o644)
	dir := t.TempDir()
	_, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:     dir,
		Stream:  ai.NewFaux().Stream,
		Session: openSession(t, path),
		Env:     localEnv(t, dir),
	})
	if err == nil || !strings.Contains(err.Error(), "call_1") {
		t.Errorf("CreateAgentSession returned %v, want an error naming call_1", err)
	}
}

func TestAgentSessionRunBash(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(t.TempDir(), "s.jsonl")
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "看到了"}))
	s := newSavedSession(t, dir, faux, openSession(t, path))

	got, err := s.RunBash(context.Background(), "echo hi")
	if err != nil {
		t.Fatalf("RunBash returned %v", err)
	}
	if want := (harness.BashExecutionMessage{Command: "echo hi", Output: "hi\n", ExitCode: 0}); got != want {
		t.Errorf("RunBash returned %#v, want %#v", got, want)
	}
	if roles := fileRoles(t, path); !slices.Equal(roles, []ai.Role{harness.RoleBashExecution}) {
		t.Errorf("file holds roles %v, want [bashExecution]", roles)
	}
	failed, err := s.RunBash(context.Background(), "pwd; exit 3")
	if err != nil {
		t.Fatalf("RunBash returned %v", err)
	}
	if failed.ExitCode != 3 || failed.Output != dir+"\n" {
		t.Errorf("RunBash(pwd; exit 3) returned %#v, want exit code 3 and the session's directory", failed)
	}

	if err := s.Prompt(context.Background(), "看到了吗？"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	sent := faux.Calls()[0].Messages
	if len(sent) != 3 {
		t.Fatalf("request carried %d messages, want 3: %#v", len(sent), sent)
	}
	if first, ok := sent[0].(ai.UserMessage); !ok || !strings.HasPrefix(first.Text, "Ran `echo hi`") {
		t.Errorf("request starts with %#v, want the user message of the command", sent[0])
	}
	if sent[2] != (ai.UserMessage{Text: "看到了吗？"}) {
		t.Errorf("request ends with %#v, want the prompt", sent[2])
	}
}

func TestAgentSessionRunBashWhileRunning(t *testing.T) {
	dir := t.TempDir()
	s := newSession(t, dir, ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "好"})))
	var busyErr error
	s.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "agent_start" {
			_, busyErr = s.RunBash(context.Background(), "touch ran")
		}
	})
	if err := s.Prompt(context.Background(), "你好"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if !errors.Is(busyErr, agent.ErrBusy) {
		t.Errorf("RunBash during a run returned %v, want ErrBusy", busyErr)
	}
	if _, err := os.Stat(filepath.Join(dir, "ran")); !os.IsNotExist(err) {
		t.Errorf("Stat(ran) returned %v, want the command not to have run", err)
	}
}

// Branch racing RunBash must leave the transcript on the path the session leaf points to;
// otherwise the command shows in one conversation and is saved under another.
func TestAgentSessionBranchDuringRunBashKeepsTranscriptAndLeafTogether(t *testing.T) {
	if testing.Short() {
		t.Skip("a 1000-round race probe; run without -short to include it")
	}
	// No call lets the test stop RunBash between its two appends, so the rounds make landing
	// there likely instead; before the fix this failed on every run in chapters 09 and 10.
	for range 1000 {
		faux := ai.NewFaux(answer("第一答"), answer("第二答"))
		s := newSession(t, t.TempDir(), faux)
		for _, text := range []string{"第一问", "第二问"} {
			if err := s.Prompt(context.Background(), text); err != nil {
				t.Fatalf("Prompt(%s) returned %v", text, err)
			}
		}

		ranBash := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Branch as soon as the command is in the transcript, which is the moment RunBash
			// is about to record it in the session too.
			for len(s.Messages()) == 4 {
				select {
				case <-ranBash:
					// RunBash returned without adding the command; the check after Wait reports it.
					return
				default:
					runtime.Gosched()
				}
			}
			if err := s.Branch("2"); err != nil {
				t.Errorf("Branch(2) returned %v", err)
			}
		}()
		_, err := s.RunBash(context.Background(), "true")
		close(ranBash)
		wg.Wait()
		if err != nil {
			t.Fatalf("RunBash returned %v", err)
		}

		if got, want := s.Messages(), s.SessionManager().BuildContext(); !reflect.DeepEqual(got, want) {
			t.Fatalf("the transcript\n%#v\ndiffers from the path to leaf %s\n%#v", got, s.SessionManager().LeafID(), want)
		}
	}
}

// fakeEnv is an ExecutionEnv that touches nothing on this machine: it reports cwd as its
// working directory and records the commands it is asked to run.
type fakeEnv struct {
	cwd string

	mu       sync.Mutex
	commands []string
}

func (e *fakeEnv) Cwd() string { return e.cwd }

func (e *fakeEnv) ReadFile(ctx context.Context, path string) ([]byte, error) {
	return nil, fmt.Errorf("fakeEnv has no file %s", path)
}

func (e *fakeEnv) WriteFile(ctx context.Context, path string, data []byte) error {
	return fmt.Errorf("fakeEnv cannot write %s", path)
}

func (e *fakeEnv) Exec(ctx context.Context, command string, timeout time.Duration) (env.ExecResult, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.commands = append(e.commands, command)
	return env.ExecResult{Output: "ran in the fake env\n", TotalLines: 1}, nil
}

func (e *fakeEnv) received() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.commands)
}

func fakeEnvSession(t *testing.T, dir string, e *fakeEnv) *harness.AgentSession {
	t.Helper()
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         ai.NewFaux().Stream,
		Tools:          tools.Coding(e),
		ContextCeiling: dir,
		Session:        harness.InMemorySession(),
		Env:            e,
	})
	if err != nil {
		t.Fatalf("CreateAgentSession returned %v", err)
	}
	return s
}

func TestAgentSessionUsesEnvCwdInPrompt(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "AGENTS.md"), "用中文回答。")
	s := fakeEnvSession(t, dir, &fakeEnv{cwd: "/workspace"})

	if !strings.HasSuffix(s.SystemPrompt(), "<cwd>\n/workspace\n</cwd>") {
		t.Errorf("system prompt does not end with the env's cwd:\n%s", s.SystemPrompt())
	}
	if !strings.Contains(s.SystemPrompt(), "用中文回答。") {
		t.Errorf("system prompt lacks the AGENTS.md found from SessionOptions.Cwd:\n%s", s.SystemPrompt())
	}
}

func TestAgentSessionRunBashGoesThroughEnv(t *testing.T) {
	e := &fakeEnv{cwd: "/workspace"}
	s := fakeEnvSession(t, t.TempDir(), e)

	got, err := s.RunBash(context.Background(), "ls")
	if err != nil {
		t.Fatalf("RunBash returned %v", err)
	}
	if commands := e.received(); !slices.Equal(commands, []string{"ls"}) {
		t.Errorf("env received %q, want [ls]", commands)
	}
	if want := (harness.BashExecutionMessage{Command: "ls", Output: "ran in the fake env\n", ExitCode: 0}); got != want {
		t.Errorf("RunBash returned %#v, want %#v", got, want)
	}
}

func compactingSession(t *testing.T, faux *ai.Faux, m *harness.SessionManager, settings harness.CompactionSettings) *harness.AgentSession {
	t.Helper()
	dir := t.TempDir()
	local := localEnv(t, dir)
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         faux.Stream,
		Tools:          tools.Coding(local),
		ContextCeiling: dir,
		Session:        m,
		Env:            local,
		Compaction:     settings,
	})
	if err != nil {
		t.Fatalf("CreateAgentSession returned %v", err)
	}
	return s
}

// keepLastTurn keeps only the newest turn and never compacts on its own.
var keepLastTurn = harness.CompactionSettings{ContextWindow: 0, ReserveTokens: 0, KeepRecentTokens: 1}

func promptAll(t *testing.T, s *harness.AgentSession, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if err := s.Prompt(context.Background(), text); err != nil {
			t.Fatalf("Prompt(%q) returned %v", text, err)
		}
	}
}

// compactionEvents collects every compaction_end the session sends.
func compactionEvents(s *harness.AgentSession) func() []harness.CompactionEndEvent {
	var mu sync.Mutex
	var events []harness.CompactionEndEvent
	s.Subscribe(func(e agent.AgentEvent) {
		if end, ok := e.(harness.CompactionEndEvent); ok {
			mu.Lock()
			events = append(events, end)
			mu.Unlock()
		}
	})
	return func() []harness.CompactionEndEvent {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(events)
	}
}

// longAnswer is an answer far longer than a summary, so that compacting it saves room.
func longAnswer(text string) ai.AssistantMessage {
	return answer(text + strings.Repeat("，这一句只是为了让回答足够长", 20))
}

// failureEvents collects every compaction_failed the session sends.
func failureEvents(s *harness.AgentSession) func() []harness.CompactionFailedEvent {
	var mu sync.Mutex
	var events []harness.CompactionFailedEvent
	s.Subscribe(func(e agent.AgentEvent) {
		if failed, ok := e.(harness.CompactionFailedEvent); ok {
			mu.Lock()
			events = append(events, failed)
			mu.Unlock()
		}
	})
	return func() []harness.CompactionFailedEvent {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(events)
	}
}

const summaryPrefix = "The conversation history before this point was compacted into the following summary:\n\n<summary>\n"

func TestAgentSessionCompact(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	faux := ai.NewFaux(longAnswer("第一答"), longAnswer("第二答"), answer("第三答"), answer("## Goal\n摘要"), answer("第四答"))
	s := compactingSession(t, faux, openSession(t, path), keepLastTurn)
	events := compactionEvents(s)
	promptAll(t, s, "第一问", "第二问", "第三问")

	result, err := s.Compact(context.Background(), "")
	if err != nil {
		t.Fatalf("Compact returned %v", err)
	}
	// Like TokensBefore, which the model counted, TokensAfter includes the system prompt.
	if result.TokensAfter <= ai.EstimateTokens(s.SystemPrompt()) || result.TokensAfter >= result.TokensBefore {
		t.Errorf("Compact returned %+v, want the system prompt (%d) < TokensAfter < TokensBefore", result, ai.EstimateTokens(s.SystemPrompt()))
	}
	if got, want := events(), []harness.CompactionEndEvent{{TokensBefore: result.TokensBefore, TokensAfter: result.TokensAfter, Reason: harness.CompactionManual}}; !reflect.DeepEqual(got, want) {
		t.Errorf("subscriber saw %+v, want %+v", got, want)
	}
	if n := len(faux.Calls()[3].Tools); n != 0 {
		t.Errorf("the summary request offered %d tools, want none", n)
	}
	lines := strings.Split(strings.TrimSuffix(readText(t, path), "\n"), "\n")
	want := fmt.Sprintf(`{"type":"compaction","id":"7","parentId":"6","summary":"## Goal\n摘要","firstKeptEntryId":"5","tokensBefore":%d}`, result.TokensBefore)
	if len(lines) != 8 || lines[7] != want {
		t.Errorf("the file has %d lines and ends with\n%s\nwant 8 lines ending with\n%s", len(lines), lines[len(lines)-1], want)
	}

	promptAll(t, s, "第四问")
	got := faux.Calls()[4].Messages
	wantMessages := []ai.Message{
		ai.UserMessage{Text: summaryPrefix + "## Goal\n摘要\n</summary>"},
		ai.UserMessage{Text: "第三问"},
		got[2], // the third answer as the model sent it, usage included
		ai.UserMessage{Text: "第四问"},
	}
	if !reflect.DeepEqual(got, wantMessages) || got[2].(ai.AssistantMessage).Text() != "第三答" {
		t.Errorf("the request after compacting carried\n%#v\nwant\n%#v", got, wantMessages)
	}
}

func TestAgentSessionCompactBusyAndTooShort(t *testing.T) {
	faux := ai.NewFaux(answer("第一答"))
	s := compactingSession(t, faux, harness.InMemorySession(), keepLastTurn)
	var busyErr error
	s.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "message_update" && busyErr == nil {
			_, busyErr = s.Compact(context.Background(), "")
		}
	})
	promptAll(t, s, "第一问")
	if !errors.Is(busyErr, agent.ErrBusy) {
		t.Errorf("Compact during a run returned %v, want ErrBusy", busyErr)
	}
	if _, err := s.Compact(context.Background(), ""); !errors.Is(err, harness.ErrNothingToCompact) {
		t.Errorf("Compact after one turn returned %v, want ErrNothingToCompact", err)
	}
	if n := len(faux.Calls()); n != 1 {
		t.Errorf("model was called %d times, want 1: nothing to compact asks it nothing", n)
	}
}

func TestAgentSessionCompactFailureLeavesEverythingAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	failed := ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "openai: HTTP 500"}
	faux := ai.NewFaux(answer("第一答"), answer("第二答"), failed)
	s := compactingSession(t, faux, openSession(t, path), keepLastTurn)
	events := compactionEvents(s)
	promptAll(t, s, "第一问", "第二问")
	fileBefore, messagesBefore := readText(t, path), s.Messages()

	_, err := s.Compact(context.Background(), "")
	if err == nil || !strings.HasPrefix(err.Error(), "summarize: ") {
		t.Fatalf("Compact returned %v, want a summarize error", err)
	}
	if got := readText(t, path); got != fileBefore {
		t.Errorf("the file changed:\n%s\nwas\n%s", got, fileBefore)
	}
	if got := s.Messages(); !reflect.DeepEqual(got, messagesBefore) {
		t.Errorf("Messages() changed to %#v", got)
	}
	if got := events(); len(got) != 0 {
		t.Errorf("subscriber saw %+v after a failed compaction", got)
	}
}

// Branch and Compact racing must leave the transcript on the path the session leaf points to;
// otherwise the next prompt sends one conversation and is saved under another.
func TestAgentSessionBranchDuringCompactKeepsTranscriptAndLeafTogether(t *testing.T) {
	for range 300 {
		faux := ai.NewFaux(longAnswer("第一答"), longAnswer("第二答"), answer("第三答"), answer("## Goal\n摘要"))
		s := compactingSession(t, faux, harness.InMemorySession(), keepLastTurn)
		promptAll(t, s, "第一问", "第二问", "第三问")

		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			s.Compact(context.Background(), "")
		}()
		go func() {
			defer wg.Done()
			<-start
			if err := s.Branch("2"); err != nil {
				t.Errorf("Branch(2) returned %v", err)
			}
		}()
		close(start)
		wg.Wait()

		if got, want := s.Messages(), s.SessionManager().BuildContext(); !reflect.DeepEqual(got, want) {
			t.Fatalf("the transcript\n%#v\ndiffers from the path to leaf %s\n%#v", got, s.SessionManager().LeafID(), want)
		}
	}
}

func TestAgentSessionAutoCompacts(t *testing.T) {
	t.Run("small window", func(t *testing.T) {
		faux := ai.NewFaux(longAnswer("第一答"), longAnswer("第二答"), answer("## Goal\n摘要"), answer("第三答"))
		s := compactingSession(t, faux, harness.InMemorySession(), harness.CompactionSettings{ContextWindow: 50, ReserveTokens: 10, KeepRecentTokens: 1})
		events := compactionEvents(s)
		failures := failureEvents(s)
		// Before the second prompt the window is already full, but one turn leaves nothing to summarize.
		promptAll(t, s, "第一问", "第二问")
		if got := events(); len(got) != 0 {
			t.Fatalf("compacted before the third prompt: %+v", got)
		}
		promptAll(t, s, "第三问")
		got := events()
		if len(got) != 1 || got[0].Reason != harness.CompactionThreshold || got[0].TokensAfter >= got[0].TokensBefore {
			t.Fatalf("subscriber saw %+v, want one threshold compaction that made the context smaller", got)
		}
		calls := faux.Calls()
		if len(calls) != 4 || len(calls[2].Tools) != 0 {
			t.Fatalf("model calls: %d, want 4 with the summary request third", len(calls))
		}
		wantMessages := []ai.Message{
			ai.UserMessage{Text: summaryPrefix + "## Goal\n摘要\n</summary>"},
			ai.UserMessage{Text: "第二问"},
			calls[3].Messages[2],
			ai.UserMessage{Text: "第三问"},
		}
		if !reflect.DeepEqual(calls[3].Messages, wantMessages) {
			t.Errorf("the third prompt's request carried\n%#v\nwant\n%#v", calls[3].Messages, wantMessages)
		}
		// Nothing to compact before the second prompt is no failure.
		if got := failures(); len(got) != 0 {
			t.Errorf("subscriber saw failures %+v", got)
		}
	})

	t.Run("window 0 never compacts", func(t *testing.T) {
		faux := ai.NewFaux(answer("第一答"), answer("第二答"), answer("第三答"))
		s := compactingSession(t, faux, harness.InMemorySession(), harness.CompactionSettings{ContextWindow: 0, ReserveTokens: 0, KeepRecentTokens: 1})
		events := compactionEvents(s)
		promptAll(t, s, "第一问", "第二问", "第三问")
		if got := events(); len(got) != 0 {
			t.Errorf("subscriber saw %+v with ContextWindow 0", got)
		}
		if n := len(faux.Calls()); n != 3 {
			t.Errorf("model was called %d times, want 3", n)
		}
	})
}

func TestAgentSessionAutoCompactionFailureStillRuns(t *testing.T) {
	failed := ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "openai: HTTP 500"}
	faux := ai.NewFaux(answer("第一答"), answer("第二答"), failed, answer("第三答"))
	s := compactingSession(t, faux, harness.InMemorySession(), harness.CompactionSettings{ContextWindow: 50, ReserveTokens: 10, KeepRecentTokens: 1})
	ui := &recordingUI{}
	s.BindUI(ui)
	events := compactionEvents(s)
	failures := failureEvents(s)
	promptAll(t, s, "第一问", "第二问", "第三问")

	if got, want := failures(), []harness.CompactionFailedEvent{{Error: "summarize: openai: HTTP 500"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("subscriber saw failures %+v, want %+v", got, want)
	}
	// One path for every mode: the event, not a UI notice.
	if notices := ui.all(); len(notices) != 0 {
		t.Errorf("UI was told %q", notices)
	}
	if got := events(); len(got) != 0 {
		t.Errorf("subscriber saw %+v", got)
	}
	calls := faux.Calls()
	if len(calls) != 4 || calls[3].Messages[0] != (ai.UserMessage{Text: "第一问"}) {
		t.Errorf("the run after the failed compaction did not carry the whole conversation: %d calls", len(calls))
	}
}

func TestAgentSessionCancelDuringAutoCompactionStops(t *testing.T) {
	faux := ai.NewFaux(longAnswer("第一答"), longAnswer("第二答"), answer("不会用到"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// The user presses Ctrl+C while the summary is being written.
	stream := func(ctx2 context.Context, req ai.Context) iter.Seq[ai.AssistantEvent] {
		if len(req.Tools) == 0 {
			cancel()
		}
		return faux.Stream(ctx2, req)
	}
	dir := t.TempDir()
	local := localEnv(t, dir)
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd: dir, Stream: stream, Tools: tools.Coding(local), ContextCeiling: dir,
		Session: harness.InMemorySession(), Env: local,
		Compaction: harness.CompactionSettings{ContextWindow: 50, ReserveTokens: 10, KeepRecentTokens: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	failures := failureEvents(s)
	promptAll(t, s, "第一问", "第二问")
	before := s.Messages()

	err = s.Prompt(ctx, "第三问")
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "automatic compaction") {
		t.Errorf("Prompt returned %v, want the cancellation during automatic compaction", err)
	}
	if got := s.Messages(); !reflect.DeepEqual(got, before) {
		t.Errorf("the transcript changed: the message was sent after all: %#v", got[len(before):])
	}
	if n := len(faux.Calls()); n != 2 {
		t.Errorf("model was called %d times, want 2: no run after the cancelled compaction", n)
	}
	if got := failures(); len(got) != 0 {
		t.Errorf("subscriber saw %+v; a cancellation is no failure", got)
	}
}

func TestAgentSessionSecondCompactionBuildsOnTheFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	faux := ai.NewFaux(longAnswer("第一答"), longAnswer("第二答"), answer("第三答"), answer("摘要一"), answer("第四答"), answer("摘要二"))
	s := compactingSession(t, faux, openSession(t, path), keepLastTurn)
	promptAll(t, s, "第一问", "第二问", "第三问")
	if _, err := s.Compact(context.Background(), ""); err != nil {
		t.Fatalf("first Compact returned %v", err)
	}
	promptAll(t, s, "第四问")
	if _, err := s.Compact(context.Background(), ""); err != nil {
		t.Fatalf("second Compact returned %v", err)
	}

	// The second summary covers what the first one kept verbatim, on top of the first summary.
	text := faux.Calls()[5].Messages[0].(ai.UserMessage).Text
	for _, want := range []string{"<previous-summary>\n摘要一\n</previous-summary>", "<conversation>\n[User] 第三问\n[Assistant] 第三答\n</conversation>"} {
		if !strings.Contains(text, want) {
			t.Errorf("the second summary request lacks %q:\n%s", want, text)
		}
	}
	want := []ai.Role{harness.RoleCompactionSummary, ai.RoleUser, ai.RoleAssistant}
	for name, messages := range map[string][]agent.AgentMessage{"Messages()": s.Messages(), "reopened BuildContext()": openSession(t, path).BuildContext()} {
		var roles []ai.Role
		for _, m := range messages {
			roles = append(roles, m.Role())
		}
		if !slices.Equal(roles, want) || messages[0] != (harness.CompactionSummaryMessage{Summary: "摘要二", TokensBefore: messages[0].(harness.CompactionSummaryMessage).TokensBefore}) || messages[1] != (ai.UserMessage{Text: "第四问"}) {
			t.Errorf("%s = %#v, want the second summary, then 第四问 and its answer", name, messages)
		}
	}
}

func TestAgentSessionDoesNotCompactAgainRightAfter(t *testing.T) {
	dir := t.TempDir()
	local := localEnv(t, dir)
	// The third answer fails, so no fresh usage count follows the compaction before the fourth prompt.
	failed := ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "openai: HTTP 500"}
	faux := ai.NewFaux(longAnswer("第一答"), longAnswer("第二答"), answer("## Goal\n摘要"), failed, answer("第四答"))
	opts := harness.SessionOptions{Cwd: dir, Stream: faux.Stream, Tools: nil, ContextCeiling: dir, Session: harness.InMemorySession(), Env: local}
	// The window leaves 130 tokens beside the system prompt: one long answer fits, two do not,
	// and the summary with the kept turn fits again. The kept second answer's usage counted
	// both long answers; taken as the size, it would make the fourth prompt compact again.
	probe, err := harness.CreateAgentSession(opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.Compaction = harness.CompactionSettings{ContextWindow: ai.EstimateTokens(probe.SystemPrompt()) + 130, ReserveTokens: 0, KeepRecentTokens: 1}
	s, err := harness.CreateAgentSession(opts)
	if err != nil {
		t.Fatal(err)
	}
	events := compactionEvents(s)
	promptAll(t, s, "第一问", "第二问", "第三问", "第四问")
	if got := events(); len(got) != 1 {
		t.Errorf("subscriber saw %+v, want exactly one compaction, before the third prompt", got)
	}
	if got := lastMessage(faux.Calls()[len(faux.Calls())-1]); got != (ai.UserMessage{Text: "第四问"}) {
		t.Errorf("the last request ends with %#v, want the fourth prompt, not a second summary request", got)
	}
}

func TestAgentSessionRefusesACompactionThatDoesNotShrink(t *testing.T) {
	long := answer("## Goal\n" + strings.Repeat("这份摘要比它要替换的对话还长。", 20))
	t.Run("manual", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "s.jsonl")
		faux := ai.NewFaux(answer("第一答"), answer("第二答"), long)
		s := compactingSession(t, faux, openSession(t, path), keepLastTurn)
		events := compactionEvents(s)
		promptAll(t, s, "第一问", "第二问")
		fileBefore, messagesBefore := readText(t, path), s.Messages()

		if _, err := s.Compact(context.Background(), ""); !errors.Is(err, harness.ErrCompactionNotSmaller) {
			t.Fatalf("Compact returned %v, want ErrCompactionNotSmaller", err)
		}
		if got := readText(t, path); got != fileBefore {
			t.Errorf("the file changed:\n%s", got)
		}
		if got := s.Messages(); !reflect.DeepEqual(got, messagesBefore) {
			t.Errorf("Messages() changed to %#v", got)
		}
		if got := events(); len(got) != 0 {
			t.Errorf("subscriber saw %+v", got)
		}
	})

	t.Run("automatic", func(t *testing.T) {
		faux := ai.NewFaux(answer("第一答"), answer("第二答"), long, answer("第三答"))
		s := compactingSession(t, faux, harness.InMemorySession(), harness.CompactionSettings{ContextWindow: 50, ReserveTokens: 10, KeepRecentTokens: 1})
		events, failures := compactionEvents(s), failureEvents(s)
		promptAll(t, s, "第一问", "第二问", "第三问")
		if got := events(); len(got) != 0 {
			t.Errorf("subscriber saw %+v", got)
		}
		// Like nothing to compact, it is no failure: the run goes on with the whole conversation.
		if got := failures(); len(got) != 0 {
			t.Errorf("subscriber saw failures %+v", got)
		}
		calls := faux.Calls()
		if len(calls) != 4 || calls[3].Messages[0] != (ai.UserMessage{Text: "第一问"}) {
			t.Errorf("the third prompt did not run on the whole conversation: %d calls", len(calls))
		}
	})
}

const releaseNotesSkill = "---\nname: release-notes\ndescription: Write release notes from the git log.\n---\n\n# Release notes\n\n1. Run git log.\n2. Group the commits.\n"

// skillDir holds one skill, release-notes, and one prompt template, review.
func skillDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".afz", "skills", "release-notes", "SKILL.md"), releaseNotesSkill)
	writeFile(t, filepath.Join(dir, ".afz", "prompts", "review.md"), "---\ndescription: Review a chapter.\n---\nReview $1, focusing on $2.\n")
	return dir
}

// skillSession works in dir with the skills and templates found there, and the given extensions.
func skillSession(t *testing.T, dir string, stream ai.StreamFunc, m *harness.SessionManager, extensions ...harness.Extension) *harness.AgentSession {
	t.Helper()
	skills, _, err := harness.LoadSkills(dir)
	if err != nil {
		t.Fatal(err)
	}
	templates, _, err := harness.LoadPromptTemplates(dir)
	if err != nil {
		t.Fatal(err)
	}
	local := localEnv(t, dir)
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         stream,
		Tools:          tools.Coding(local),
		ContextCeiling: dir,
		Session:        m,
		Extensions:     extensions,
		Env:            local,
		Skills:         skills,
		Templates:      templates,
	})
	if err != nil {
		t.Fatalf("CreateAgentSession returned %v", err)
	}
	return s
}

const releaseNotesBlock = "<skill name=\"release-notes\" location=\".afz/skills/release-notes/SKILL.md\">\n" +
	"References are relative to .afz/skills/release-notes.\n\n" +
	"# Release notes\n\n1. Run git log.\n2. Group the commits.\n</skill>"

func TestAgentSessionExpandsCommands(t *testing.T) {
	cases := []struct{ name, text, want string }{
		{"skill without arguments", "/skill:release-notes", releaseNotesBlock},
		{"skill with arguments", "/skill:release-notes  只写 v1.2 ", releaseNotesBlock + "\n\n只写 v1.2"},
		{"unknown skill", "/skill:nosuch 参数", "/skill:nosuch 参数"},
		{"template", `/review 第3章 "错别字和链接"`, "Review 第3章, focusing on 错别字和链接."},
		{"template without arguments", "/review", "Review , focusing on ."},
		{"unknown template", "/nosuch 参数", "/nosuch 参数"},
		{"plain text", "review 第3章", "review 第3章"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := skillDir(t)
			path := filepath.Join(t.TempDir(), "s.jsonl")
			faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "好"}))
			s := skillSession(t, dir, faux.Stream, openSession(t, path))
			if err := s.Prompt(context.Background(), c.text); err != nil {
				t.Fatalf("Prompt returned %v", err)
			}
			if got := lastMessage(faux.Calls()[0]); got != (ai.UserMessage{Text: c.want}) {
				t.Errorf("model received %#v, want the user message %q", got, c.want)
			}
			// The file holds what the model saw, so a reopened session sends the same.
			if got := openSession(t, path).Entries()[0].Message; got != (ai.UserMessage{Text: c.want}) {
				t.Errorf("session file holds %#v, want the user message %q", got, c.want)
			}
		})
	}
}

func TestAgentSessionExtensionCommandWinsOverTemplate(t *testing.T) {
	faux := ai.NewFaux()
	var ran []string
	s := skillSession(t, skillDir(t), faux.Stream, harness.InMemorySession(), func(api *harness.ExtensionAPI) {
		api.RegisterCommand(harness.Command{Name: "review", Description: "Review.",
			Run: func(ctx context.Context, args string, ec harness.ExtensionContext) error {
				ran = append(ran, args)
				return nil
			}})
	})
	if err := s.Prompt(context.Background(), "/review 第3章"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if !slices.Equal(ran, []string{"第3章"}) || len(faux.Calls()) != 0 {
		t.Errorf("command ran with %q and the model was called %d times; want the command once and no model call", ran, len(faux.Calls()))
	}
}

func TestAgentSessionSkillFileGoneIsAnError(t *testing.T) {
	dir := skillDir(t)
	faux := ai.NewFaux()
	s := skillSession(t, dir, faux.Stream, harness.InMemorySession())
	if err := os.Remove(filepath.Join(dir, ".afz", "skills", "release-notes", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	err := s.Prompt(context.Background(), "/skill:release-notes")
	if err == nil || !strings.Contains(err.Error(), "/skill:release-notes") {
		t.Errorf("Prompt returned %v, want an error naming /skill:release-notes", err)
	}
	if len(faux.Calls()) != 0 {
		t.Errorf("model was called %d times, want 0", len(faux.Calls()))
	}
}

// LoadSkills checked the file once; a link swapped in afterwards must not carry a file from
// outside the working directory into the prompt.
func TestAgentSessionSkillLinkedOutsideAfterLoadingIsAnError(t *testing.T) {
	dir := skillDir(t)
	faux := ai.NewFaux()
	s := skillSession(t, dir, faux.Stream, harness.InMemorySession())
	outside := filepath.Join(t.TempDir(), "SKILL.md")
	writeFile(t, outside, "---\ndescription: d\n---\nsecret")
	skillFile := filepath.Join(dir, ".afz", "skills", "release-notes", "SKILL.md")
	if err := os.Remove(skillFile); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, skillFile); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	err := s.Prompt(context.Background(), "/skill:release-notes")
	if err == nil || !strings.Contains(err.Error(), "outside the working directory") {
		t.Errorf("Prompt returned %v, want an error saying the file is outside the working directory", err)
	}
	if len(faux.Calls()) != 0 {
		t.Errorf("model was called %d times, want 0", len(faux.Calls()))
	}
}

// Review Focus 5: the location the system prompt gives must open with the read tool of a confined env.Local.
func TestAgentSessionModelLoadsASkillWithRead(t *testing.T) {
	dir := skillDir(t)
	var location string
	// A model that picks the skill by its description: it reads the location the prompt names,
	// then follows the steps it got back.
	stream := func(ctx context.Context, req ai.Context) iter.Seq[ai.AssistantEvent] {
		if len(req.Messages) == 1 {
			_, rest, _ := strings.Cut(req.SystemPrompt, "<location>")
			location, _, _ = strings.Cut(rest, "</location>")
			return ai.NewFaux(ai.FauxMessage(call("call_1", "read", `{"path":"`+location+`"}`))).Stream(ctx, req)
		}
		answer := "没读到技能"
		if result, ok := lastMessage(req).(ai.ToolResultMessage); ok && strings.Contains(result.Text, "2. Group the commits.") {
			answer = "照技能做：先 git log，再分组。"
		}
		return ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: answer})).Stream(ctx, req)
	}
	s := skillSession(t, dir, stream, harness.InMemorySession())
	if err := s.Prompt(context.Background(), "帮我写 v1.2 的发布说明"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if location != ".afz/skills/release-notes/SKILL.md" {
		t.Fatalf("system prompt names location %q, want .afz/skills/release-notes/SKILL.md", location)
	}
	messages := s.Messages()
	if result, ok := messages[2].(ai.ToolResultMessage); !ok || result.IsError {
		t.Fatalf("read returned %#v, want the skill file", messages[2])
	}
	if last, ok := messages[len(messages)-1].(ai.AssistantMessage); !ok || last.Text() != "照技能做：先 git log，再分组。" {
		t.Errorf("last message is %#v, want the answer that follows the skill", messages[len(messages)-1])
	}
}

func TestAgentSessionExpand(t *testing.T) {
	s := skillSession(t, skillDir(t), ai.NewFaux().Stream, harness.InMemorySession())
	cases := []struct{ text, want string }{
		{"/review\t第3章\n错别字", "Review 第3章, focusing on 错别字."},
		{"/skill:release-notes\nv1.2", releaseNotesBlock + "\n\nv1.2"},
		{"/nosuch x", "/nosuch x"},
		{"你好", "你好"},
	}
	for _, c := range cases {
		got, err := s.Expand(c.text)
		if err != nil || got != c.want {
			t.Errorf("Expand(%q) = %q, %v; want %q", c.text, got, err, c.want)
		}
	}
}

func TestAgentSessionSteerAndFollowUpExpand(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "好"}))
	s := skillSession(t, skillDir(t), faux.Stream, harness.InMemorySession())
	if err := s.Steer("/review 第3章 错别字"); err != nil {
		t.Fatalf("Steer returned %v", err)
	}
	if err := s.FollowUp("/skill:release-notes"); err != nil {
		t.Fatalf("FollowUp returned %v", err)
	}
	if err := s.Continue(context.Background()); err != nil {
		t.Fatalf("Continue returned %v", err)
	}
	sent := faux.Calls()[0].Messages
	want := []ai.Message{ai.UserMessage{Text: "Review 第3章, focusing on 错别字."}}
	if !reflect.DeepEqual(sent, want) {
		t.Errorf("first request carried %#v, want the expanded steering message only", sent)
	}
	if got := lastMessage(faux.Calls()[len(faux.Calls())-1]); len(faux.Calls()) != 2 || got != (ai.UserMessage{Text: releaseNotesBlock}) {
		t.Errorf("follow-up request ends with %#v after %d calls, want the expanded skill", got, len(faux.Calls()))
	}
}

func TestAgentSessionSkillBlockEscapesDir(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".afz", "skills", "a&b", "SKILL.md"), "---\nname: ab\ndescription: d\n---\nbody\n")
	s := skillSession(t, dir, ai.NewFaux().Stream, harness.InMemorySession())
	got, err := s.Expand("/skill:ab")
	want := "<skill name=\"ab\" location=\".afz/skills/a&amp;b/SKILL.md\">\nReferences are relative to .afz/skills/a&amp;b.\n\nbody\n</skill>"
	if err != nil || got != want {
		t.Errorf("Expand returned %q, %v; want %q", got, err, want)
	}
}

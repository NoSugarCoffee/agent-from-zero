package harness_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"afz/agent"
	"afz/ai"
	"afz/harness"
	"afz/tools"
)

// extensionSession works in dir with the coding tools and the given extensions, saving nothing.
func extensionSession(t *testing.T, dir string, stream ai.StreamFunc, extensions ...harness.Extension) *harness.AgentSession {
	t.Helper()
	local := localEnv(t, dir)
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         stream,
		Tools:          tools.Coding(local),
		ContextCeiling: dir,
		Session:        harness.InMemorySession(),
		Extensions:     extensions,
		Env:            local,
	})
	if err != nil {
		t.Fatalf("CreateAgentSession returned %v", err)
	}
	return s
}

type echoArgs struct {
	Text string `json:"text"`
}

// echoTool returns its text argument.
var echoTool = agent.NewTool("echo", "Return the text you give it.",
	[]byte(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`),
	func(ctx context.Context, args echoArgs) (string, error) { return args.Text, nil })

func registerEcho(api *harness.ExtensionAPI) { api.RegisterTool(echoTool) }

// toolResultOf returns the tool result that the request of call ends with.
func toolResultOf(t *testing.T, req ai.Context) ai.ToolResultMessage {
	t.Helper()
	result, ok := lastMessage(req).(ai.ToolResultMessage)
	if !ok {
		t.Fatalf("request ends with %#v, want a tool result", lastMessage(req))
	}
	return result
}

// promptWithin runs Prompt and fails the test if it has not returned after 5 seconds.
func promptWithin(t *testing.T, s *harness.AgentSession, text string) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- s.Prompt(context.Background(), text) }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Prompt did not return within 5 seconds: likely a deadlock")
		return nil
	}
}

func TestExtensionToolIsOfferedAndCallable(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(call("call_1", "echo", `{"text":"回声"}`)), ai.FauxMessage(ai.TextContent{Text: "好"}))
	s := extensionSession(t, t.TempDir(), faux.Stream, registerEcho)

	if !strings.Contains(s.SystemPrompt(), "\n- echo: Return the text you give it.\n") {
		t.Errorf("system prompt does not list echo in <tools>:\n%s", s.SystemPrompt())
	}
	if err := promptWithin(t, s, "回个声"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	calls := faux.Calls()
	var names []string
	for _, d := range calls[0].Tools {
		names = append(names, d.Name)
	}
	if want := []string{"read", "bash", "edit", "write", "echo"}; !slices.Equal(names, want) {
		t.Errorf("request tools are %v, want %v", names, want)
	}
	if got := toolResultOf(t, calls[1]); got.Text != "回声" || got.IsError {
		t.Errorf("tool result is %#v, want 回声", got)
	}
}

func TestExtensionDuplicateToolOrCommandIsAnError(t *testing.T) {
	command := harness.Command{Name: "same", Description: "", Run: func(context.Context, string, harness.ExtensionContext) error { return nil }}
	cases := []struct {
		name       string
		extensions []harness.Extension
		want       string
	}{
		{"tool named like a built-in", []harness.Extension{func(api *harness.ExtensionAPI) {
			api.RegisterTool(agent.Tool{Name: "read", Description: "", Parameters: []byte(`{"type":"object"}`), Execute: nil})
		}}, `"read"`},
		{"two extensions add the same tool", []harness.Extension{registerEcho, registerEcho}, `"echo"`},
		{"two commands", []harness.Extension{
			func(api *harness.ExtensionAPI) { api.RegisterCommand(command) },
			func(api *harness.ExtensionAPI) { api.RegisterCommand(command) },
		}, `"/same"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			local := localEnv(t, dir)
			_, err := harness.CreateAgentSession(harness.SessionOptions{
				Cwd: dir, Stream: ai.NewFaux().Stream, Tools: tools.Coding(local), ContextCeiling: dir,
				Session: harness.InMemorySession(), Extensions: c.extensions, Env: local,
			})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("CreateAgentSession returned %v, want an error naming %s", err, c.want)
			}
		})
	}
}

func TestExtensionFirstBlockWins(t *testing.T) {
	dir := t.TempDir()
	faux := ai.NewFaux(ai.FauxMessage(call("call_1", "write", `{"path":"a.txt","content":"x"}`)), ai.FauxMessage(ai.TextContent{Text: "好"}))
	var thirdCalled atomic.Bool
	s := extensionSession(t, dir, faux.Stream,
		func(api *harness.ExtensionAPI) {
			api.OnToolCall(func(context.Context, harness.ToolCallEvent, harness.ExtensionContext) harness.ToolCallResult {
				return harness.ToolCallResult{Block: false, Reason: ""}
			})
		},
		func(api *harness.ExtensionAPI) {
			api.OnToolCall(func(context.Context, harness.ToolCallEvent, harness.ExtensionContext) harness.ToolCallResult {
				return harness.ToolCallResult{Block: true, Reason: "二"}
			})
		},
		func(api *harness.ExtensionAPI) {
			api.OnToolCall(func(context.Context, harness.ToolCallEvent, harness.ExtensionContext) harness.ToolCallResult {
				thirdCalled.Store(true)
				return harness.ToolCallResult{Block: false, Reason: ""}
			})
		},
	)
	if err := promptWithin(t, s, "写个文件"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if got := toolResultOf(t, faux.Calls()[1]); got.Text != "二" || !got.IsError {
		t.Errorf("tool result is %#v, want the error 二", got)
	}
	if thirdCalled.Load() {
		t.Error("the third handler was asked after the second blocked")
	}
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); !os.IsNotExist(err) {
		t.Errorf("Stat(a.txt) returned %v, want the blocked write not to have run", err)
	}
}

func TestExtensionToolResultHandlersChain(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(call("call_1", "echo", `{"text":"原文"}`)), ai.FauxMessage(ai.TextContent{Text: "好"}))
	appendRune := func(suffix string) harness.Extension {
		return func(api *harness.ExtensionAPI) {
			api.OnToolResult(func(ctx context.Context, e harness.ToolResultEvent, ec harness.ExtensionContext) ai.ToolResultMessage {
				if e.ToolName != "echo" || string(e.Args) != `{"text":"原文"}` {
					t.Errorf("handler got tool %s args %s, want echo and its arguments", e.ToolName, e.Args)
				}
				result := e.Result
				result.Text += suffix
				return result
			})
		}
	}
	s := extensionSession(t, t.TempDir(), faux.Stream, registerEcho, appendRune("甲"), appendRune("乙"))
	if err := promptWithin(t, s, "回个声"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if got := toolResultOf(t, faux.Calls()[1]); got.Text != "原文甲乙" {
		t.Errorf("tool result text is %q, want 原文甲乙", got.Text)
	}
}

func TestExtensionContextHandlersChain(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(call("call_1", "echo", `{"text":"回声"}`)), ai.FauxMessage(ai.TextContent{Text: "好"}))
	s := extensionSession(t, t.TempDir(), faux.Stream, registerEcho, func(api *harness.ExtensionAPI) {
		api.OnContext(func(ctx context.Context, messages []agent.AgentMessage) []agent.AgentMessage { return messages[1:] })
	})
	if err := promptWithin(t, s, "回个声"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	transcript := s.Messages()
	if len(transcript) != 4 {
		t.Fatalf("transcript has %d messages, want 4: OnContext must not change it", len(transcript))
	}
	// Request 1 is sent with the prompt only, request 2 after the tool turn.
	for i, upTo := range []int{1, 3} {
		want := harness.ConvertToLLM(transcript[1:upTo])
		if got := faux.Calls()[i].Messages; !reflect.DeepEqual(got, want) {
			t.Errorf("request %d carried %#v, want the transcript without its first message %#v", i+1, got, want)
		}
	}
}

func TestExtensionEventHandlerSeesEveryEvent(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(call("call_1", "echo", `{"text":"回声"}`)), ai.FauxMessage(ai.TextContent{Text: "好"}))
	var seen []string
	s := extensionSession(t, t.TempDir(), faux.Stream, registerEcho, func(api *harness.ExtensionAPI) {
		api.OnEvent(func(e agent.AgentEvent) { seen = append(seen, e.Type()) })
	})
	var subscribed []string
	s.Subscribe(func(e agent.AgentEvent) { subscribed = append(subscribed, e.Type()) })
	if err := promptWithin(t, s, "回个声"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if len(seen) == 0 || seen[0] != "agent_start" || seen[len(seen)-1] != "agent_end" || !slices.Equal(seen, subscribed) {
		t.Errorf("handler saw %v, want every event a subscriber saw: %v", seen, subscribed)
	}
}

func TestExtensionCommandRunsInsteadOfTheModel(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "好"}))
	var got []string
	failure := errors.New("坏了")
	s := extensionSession(t, t.TempDir(), faux.Stream, func(api *harness.ExtensionAPI) {
		api.RegisterCommand(harness.Command{Name: "echo", Description: "Repeat the arguments.",
			Run: func(ctx context.Context, args string, ec harness.ExtensionContext) error {
				got = append(got, args)
				return nil
			}})
		api.RegisterCommand(harness.Command{Name: "fail", Description: "Fail.",
			Run: func(context.Context, string, harness.ExtensionContext) error { return failure }})
	})
	if names := []string{s.Commands()[0].Name, s.Commands()[1].Name}; !slices.Equal(names, []string{"echo", "fail"}) {
		t.Errorf("Commands() names are %v, want [echo fail]", names)
	}

	if err := promptWithin(t, s, "/echo  你好 "); err != nil {
		t.Fatalf("Prompt(/echo) returned %v", err)
	}
	if !slices.Equal(got, []string{"你好"}) {
		t.Errorf("command got args %q, want [你好]", got)
	}
	if n := len(faux.Calls()); n != 0 || len(s.Messages()) != 0 {
		t.Errorf("after the command the model was called %d times and the transcript has %d messages, want 0 and 0", n, len(s.Messages()))
	}

	if err := promptWithin(t, s, "/fail"); !errors.Is(err, failure) {
		t.Errorf("Prompt(/fail) returned %v, want the command's error", err)
	}

	if err := promptWithin(t, s, "/nosuch x"); err != nil {
		t.Fatalf("Prompt(/nosuch x) returned %v", err)
	}
	if calls := faux.Calls(); len(calls) != 1 || lastMessage(calls[0]) != (ai.UserMessage{Text: "/nosuch x"}) {
		t.Errorf("an unknown command must reach the model as a prompt; requests: %#v", calls)
	}
}

// Review Focus 5: a broken extension must not take the agent down.
func TestExtensionHandlerPanicBecomesAnErrorResult(t *testing.T) {
	dir := t.TempDir()
	faux := ai.NewFaux(ai.FauxMessage(call("call_1", "write", `{"path":"a.txt","content":"x"}`)), ai.FauxMessage(ai.TextContent{Text: "好"}))
	s := extensionSession(t, dir, faux.Stream, func(api *harness.ExtensionAPI) {
		api.OnToolCall(func(context.Context, harness.ToolCallEvent, harness.ExtensionContext) harness.ToolCallResult {
			panic("处理器坏了")
		})
	})
	if err := promptWithin(t, s, "写个文件"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if got := toolResultOf(t, faux.Calls()[1]); !got.IsError || !strings.Contains(got.Text, "处理器坏了") {
		t.Errorf("tool result is %#v, want an error naming the panic", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); !os.IsNotExist(err) {
		t.Errorf("Stat(a.txt) returned %v, want the tool not to have run", err)
	}
}

// Review Focus 5: handlers run without any lock of the session held.
func TestExtensionHandlerMayCallBackIntoTheSession(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(call("call_1", "echo", `{"text":"回声"}`)), ai.FauxMessage(ai.TextContent{Text: "好"}))
	var s *harness.AgentSession
	var sawMessages int
	streaming := true
	s = extensionSession(t, t.TempDir(), faux.Stream, registerEcho, func(api *harness.ExtensionAPI) {
		api.OnToolCall(func(context.Context, harness.ToolCallEvent, harness.ExtensionContext) harness.ToolCallResult {
			s.Steer("处理器插的话")
			sawMessages = len(s.Messages())
			return harness.ToolCallResult{Block: false, Reason: ""}
		})
		api.OnEvent(func(e agent.AgentEvent) { streaming = streaming && s.IsStreaming() })
	})
	if err := promptWithin(t, s, "回个声"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if sawMessages != 2 {
		t.Errorf("Messages() in the handler had %d messages, want 2", sawMessages)
	}
	if !streaming {
		t.Error("IsStreaming() was false in an event handler during the run")
	}
	if !slices.Contains(s.Messages(), agent.AgentMessage(ai.UserMessage{Text: "处理器插的话"})) {
		t.Errorf("the steered message is not in the transcript: %#v", s.Messages())
	}
}

// recordingUI keeps every notification; handlers may notify from any goroutine.
type recordingUI struct {
	mu      sync.Mutex
	notices []string
}

func (u *recordingUI) Notify(message string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.notices = append(u.notices, message)
}

func (u *recordingUI) Confirm(context.Context, string, string) bool { return false }

func (u *recordingUI) all() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return slices.Clone(u.notices)
}

func TestExtensionContextReportsUI(t *testing.T) {
	dir := t.TempDir()
	var got []harness.ExtensionContext
	var confirmed []bool
	s := extensionSession(t, dir, ai.NewFaux().Stream, func(api *harness.ExtensionAPI) {
		api.RegisterCommand(harness.Command{Name: "ui", Description: "Notify.",
			Run: func(ctx context.Context, args string, ec harness.ExtensionContext) error {
				got = append(got, ec)
				ec.UI.Notify("有人吗")
				confirmed = append(confirmed, ec.UI.Confirm(ctx, "可以吗？", "试试"))
				return nil
			}})
	})
	if err := promptWithin(t, s, "/ui"); err != nil {
		t.Fatalf("Prompt(/ui) returned %v", err)
	}
	ui := &recordingUI{}
	s.BindUI(ui)
	if err := promptWithin(t, s, "/ui"); err != nil {
		t.Fatalf("Prompt(/ui) returned %v", err)
	}
	if got[0].HasUI || !got[1].HasUI {
		t.Errorf("HasUI was %v before BindUI and %v after, want false and true", got[0].HasUI, got[1].HasUI)
	}
	if confirmed[0] {
		t.Error("Confirm without a bound UI returned true, want false: nobody was asked")
	}
	if got[0].Cwd != dir {
		t.Errorf("Cwd is %q, want %q", got[0].Cwd, dir)
	}
	if notices := ui.all(); !slices.Equal(notices, []string{"有人吗"}) {
		t.Errorf("bound UI got %q, want only the notice sent after BindUI", notices)
	}
	s.BindUI(nil)
	if err := promptWithin(t, s, "/ui"); err != nil {
		t.Fatalf("Prompt(/ui) returned %v", err)
	}
	if got[2].HasUI || len(ui.all()) != 1 {
		t.Errorf("after BindUI(nil) HasUI is %v and the old UI got %q, want false and nothing new", got[2].HasUI, ui.all())
	}
}

func TestExtensionRegistrationAfterFactoryIsIgnored(t *testing.T) {
	var saved *harness.ExtensionAPI
	s := extensionSession(t, t.TempDir(), ai.NewFaux().Stream, func(api *harness.ExtensionAPI) { saved = api })
	saved.RegisterCommand(harness.Command{Name: "late", Description: "", Run: nil})
	if n := len(s.Commands()); n != 0 {
		t.Errorf("Commands() has %d commands, want 0: a registration after the factory returned is ignored", n)
	}
}

func TestExtensionContextHandlerPanicIsSkipped(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "好"}))
	var received []agent.AgentMessage
	s := extensionSession(t, t.TempDir(), faux.Stream,
		func(api *harness.ExtensionAPI) {
			api.OnContext(func(ctx context.Context, messages []agent.AgentMessage) []agent.AgentMessage {
				messages[0] = ai.UserMessage{Text: "改了一半"}
				panic("坏了")
			})
		},
		func(api *harness.ExtensionAPI) {
			api.OnContext(func(ctx context.Context, messages []agent.AgentMessage) []agent.AgentMessage {
				received = messages
				return messages
			})
		},
	)
	ui := &recordingUI{}
	s.BindUI(ui)
	if err := promptWithin(t, s, "你好"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	want := []agent.AgentMessage{ai.UserMessage{Text: "你好"}}
	if !reflect.DeepEqual(received, want) {
		t.Errorf("the handler after the panicking one got %#v, want the messages as they were %#v", received, want)
	}
	if got := faux.Calls(); len(got) != 1 || !reflect.DeepEqual(got[0].Messages, harness.ConvertToLLM(want)) {
		t.Errorf("model requests %#v, want one carrying the unchanged messages", got)
	}
	if notices := ui.all(); !slices.Equal(notices, []string{"extension handler failed: 坏了"}) {
		t.Errorf("UI got %q, want the failure notice", notices)
	}
}

func TestExtensionEventHandlerPanicLosesOnlyThatEvent(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "好"}))
	var seen []string
	s := extensionSession(t, t.TempDir(), faux.Stream, func(api *harness.ExtensionAPI) {
		api.OnEvent(func(e agent.AgentEvent) {
			if e.Type() == "agent_start" {
				panic("坏了")
			}
			seen = append(seen, e.Type())
		})
	})
	ui := &recordingUI{}
	s.BindUI(ui)
	if err := promptWithin(t, s, "你好"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if len(seen) == 0 || seen[0] != "turn_start" || seen[len(seen)-1] != "agent_end" {
		t.Errorf("handler saw %v, want every event after agent_start", seen)
	}
	if notices := ui.all(); !slices.Equal(notices, []string{"extension handler failed: 坏了"}) {
		t.Errorf("UI got %q, want the failure notice", notices)
	}
}

func TestExtensionToolResultHandlerPanicBecomesAnErrorResult(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(call("call_1", "echo", `{"text":"回声"}`)), ai.FauxMessage(ai.TextContent{Text: "好"}))
	s := extensionSession(t, t.TempDir(), faux.Stream, registerEcho, func(api *harness.ExtensionAPI) {
		api.OnToolResult(func(context.Context, harness.ToolResultEvent, harness.ExtensionContext) ai.ToolResultMessage {
			panic("坏了")
		})
	})
	if err := promptWithin(t, s, "回个声"); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if got := toolResultOf(t, faux.Calls()[1]); !got.IsError || got.Text != "afterToolCall hook failed: 坏了" {
		t.Errorf("tool result is %#v, want the afterToolCall failure", got)
	}
}

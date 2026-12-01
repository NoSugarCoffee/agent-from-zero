package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"afz/agent"
	"afz/ai"
	"afz/replay"
)

// promptWithin runs Prompt on another goroutine and fails the test if it has
// not returned after 5 seconds, so a deadlock fails instead of hanging.
func promptWithin(t *testing.T, a *agent.Agent, ctx context.Context, messages ...agent.AgentMessage) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- a.Prompt(ctx, messages...) }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Prompt did not return within 5 seconds: likely a deadlock")
		return nil
	}
}

func newReadAgent(t *testing.T, extra ...ai.AssistantMessage) (*agent.Agent, *ai.Faux) {
	t.Helper()
	_, agentCtx := readSetup(t)
	faux := ai.NewFaux(append(readScript(), extra...)...)
	return agent.NewAgent(agent.AgentOptions{
		SystemPrompt: agentCtx.SystemPrompt,
		Tools:        agentCtx.Tools,
		Messages:     nil,
		Stream:       faux.Stream,
	}), faux
}

func user(text string) ai.UserMessage { return ai.UserMessage{Text: text} }

func TestAgentPromptAppendsToTranscript(t *testing.T) {
	a, _ := newReadAgent(t)
	if err := promptWithin(t, a, context.Background(), user("package.json 里有什么？")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	messages := a.Messages()
	if len(messages) != 4 {
		t.Fatalf("Messages() has %d messages, want 4", len(messages))
	}
	messages[0] = user("changed")
	if got := a.Messages()[0]; got != user("package.json 里有什么？") {
		t.Errorf("changing the returned slice changed the transcript: first message is %#v", got)
	}
	if a.IsStreaming() {
		t.Error("IsStreaming() is true after Prompt returned")
	}
}

func TestAgentSecondPromptSeesHistory(t *testing.T) {
	a, faux := newReadAgent(t, ai.FauxMessage(ai.TextContent{Text: "第二次回答"}))
	if err := promptWithin(t, a, context.Background(), user("package.json 里有什么？")); err != nil {
		t.Fatalf("first Prompt returned %v", err)
	}
	first := a.Messages()
	if err := promptWithin(t, a, context.Background(), user("再说一遍")); err != nil {
		t.Fatalf("second Prompt returned %v", err)
	}

	calls := faux.Calls()
	if len(calls) != 3 {
		t.Fatalf("model called %d times, want 3", len(calls))
	}
	sent := calls[2].Messages
	if len(sent) != len(first)+1 {
		t.Fatalf("third request has %d messages, want %d", len(sent), len(first)+1)
	}
	if got, want := roles(sent[:len(first)]), roles(first); !slices.Equal(got, want) {
		t.Errorf("history roles = %v, want %v", got, want)
	}
	if sent[len(sent)-1] != user("再说一遍") {
		t.Errorf("last message of third request = %#v", sent[len(sent)-1])
	}
}

func TestAgentStartsFromGivenMessages(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "接着聊"}))
	a := agent.NewAgent(agent.AgentOptions{
		SystemPrompt: "",
		Tools:        nil,
		Messages:     []agent.AgentMessage{user("你好"), ai.FauxMessage(ai.TextContent{Text: "你好！"})},
		Stream:       faux.Stream,
	})
	if err := promptWithin(t, a, context.Background(), user("继续")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if n := len(faux.Calls()[0].Messages); n != 3 {
		t.Errorf("first request has %d messages, want 3", n)
	}
}

func TestAgentPromptWhileRunningReturnsErrBusy(t *testing.T) {
	a, _ := newReadAgent(t)
	var busyErr error
	a.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "agent_start" {
			busyErr = a.Prompt(context.Background(), user("插队"))
		}
	})
	if err := promptWithin(t, a, context.Background(), user("package.json 里有什么？")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if !errors.Is(busyErr, agent.ErrBusy) {
		t.Errorf("nested Prompt returned %v, want ErrBusy", busyErr)
	}
	if n := len(a.Messages()); n != 4 {
		t.Errorf("transcript has %d messages, want 4", n)
	}
}

func TestAgentSteerFromListener(t *testing.T) {
	a, faux := newReadAgent(t)
	steer := user("顺便看看 b.txt")
	a.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "tool_execution_start" {
			a.Steer(steer)
		}
	})
	if err := promptWithin(t, a, context.Background(), user("package.json 里有什么？")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}

	calls := faux.Calls()
	if len(calls) != 2 {
		t.Fatalf("model called %d times, want 2", len(calls))
	}
	sent := calls[1].Messages
	if sent[len(sent)-1] != steer {
		t.Errorf("last message of second request = %#v, want %#v", sent[len(sent)-1], steer)
	}
	if _, ok := sent[len(sent)-2].(ai.ToolResultMessage); !ok {
		t.Errorf("message before the steering message = %#v, want the tool result", sent[len(sent)-2])
	}
}

func TestAgentFollowUp(t *testing.T) {
	a, faux := newReadAgent(t, ai.FauxMessage(ai.TextContent{Text: "总结完毕"}))
	followUp := user("然后总结")
	a.FollowUp(followUp)
	if err := promptWithin(t, a, context.Background(), user("package.json 里有什么？")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}

	if n := len(faux.Calls()); n != len(readScript())+1 {
		t.Errorf("model called %d times, want %d", n, len(readScript())+1)
	}
	messages := a.Messages()
	for i, m := range messages {
		if am, ok := m.(ai.AssistantMessage); ok && len(am.ToolCalls()) == 0 {
			if i+1 >= len(messages) || messages[i+1] != followUp {
				t.Errorf("message after the first assistant message without tool calls is not the follow-up: %v", roles(messages))
			}
			return
		}
	}
	t.Errorf("no assistant message without tool calls: %v", roles(messages))
}

const longText = "这是一段很长的回答，会被拆成很多个小块，一块一块地流出来，中途被打断。"

func longFaux() *ai.Faux {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: longText}))
	faux.ChunkRunes = 2
	return faux
}

// checkAborted asserts that the run ended with an aborted, partially streamed assistant message.
func checkAborted(t *testing.T, messages []agent.AgentMessage) {
	t.Helper()
	last, ok := messages[len(messages)-1].(ai.AssistantMessage)
	if !ok {
		t.Fatalf("last message = %#v, want an assistant message", messages[len(messages)-1])
	}
	if last.StopReason != ai.StopReasonAborted {
		t.Errorf("StopReason = %q, want aborted", last.StopReason)
	}
	if text := last.Text(); text == "" || len(text) >= len(longText) {
		t.Errorf("Text() = %q, want a non-empty prefix shorter than the script", text)
	}
}

func TestAgentAbortMidStream(t *testing.T) {
	faux := longFaux()
	a := agent.NewAgent(agent.AgentOptions{SystemPrompt: "", Tools: nil, Messages: nil, Stream: faux.Stream})
	aborted := false
	a.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "message_update" && !aborted {
			aborted = true
			a.Abort()
		}
	})
	if err := promptWithin(t, a, context.Background(), user("讲个长故事")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	checkAborted(t, a.Messages())
}

func TestAgentAbortWhenIdleIsNoOp(t *testing.T) {
	a, _ := newReadAgent(t)
	a.Abort()
	if err := promptWithin(t, a, context.Background(), user("package.json 里有什么？")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	messages := a.Messages()
	last := messages[len(messages)-1].(ai.AssistantMessage)
	if last.StopReason != ai.StopReasonStop || len(messages) != 4 {
		t.Errorf("run ended with StopReason %q and %d messages, want stop and 4", last.StopReason, len(messages))
	}
}

func TestAgentCallerContextCancels(t *testing.T) {
	faux := longFaux()
	a := agent.NewAgent(agent.AgentOptions{SystemPrompt: "", Tools: nil, Messages: nil, Stream: faux.Stream})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "message_update" {
			cancel()
		}
	})
	if err := promptWithin(t, a, ctx, user("讲个长故事")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	checkAborted(t, a.Messages())
}

func TestAgentListenerReentrancy(t *testing.T) {
	a, _ := newReadAgent(t)
	var selfEvents, otherEvents []string
	var unsubscribe func()
	unsubscribe = a.Subscribe(func(e agent.AgentEvent) {
		selfEvents = append(selfEvents, e.Type())
		a.Messages()
		if !a.IsStreaming() {
			t.Errorf("IsStreaming() is false during %s", e.Type())
		}
		if e.Type() == "agent_start" {
			unsubscribe()
		}
	})
	a.Subscribe(func(e agent.AgentEvent) {
		otherEvents = append(otherEvents, e.Type())
		a.Messages()
		a.IsStreaming()
	})
	if err := promptWithin(t, a, context.Background(), user("package.json 里有什么？")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}

	if !slices.Equal(selfEvents, []string{"agent_start"}) {
		t.Errorf("unsubscribed listener saw %v, want only agent_start", selfEvents)
	}
	// Runs of message_update are folded into one entry: their length depends on chunking, their place does not.
	folded := slices.Compact(otherEvents)
	want := []string{
		"agent_start", "turn_start", "message_start", "message_end",
		"message_start", "message_update", "message_end",
		"tool_execution_start", "tool_execution_end",
		"message_start", "message_end",
		"turn_end", "turn_start",
		"message_start", "message_update", "message_end",
		"turn_end", "agent_end",
	}
	if !slices.Equal(folded, want) {
		t.Errorf("other listener saw:\n got %v\nwant %v", folded, want)
	}
}

func TestAgentKeepsLateSteeringForTheNextRun(t *testing.T) {
	a, faux := newReadAgent(t, ai.FauxMessage(ai.TextContent{Text: "第二次回答"}))
	late := user("来晚了的插话")
	a.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "agent_end" {
			a.Steer(late)
		}
	})
	if err := promptWithin(t, a, context.Background(), user("package.json 里有什么？")); err != nil {
		t.Fatalf("first Prompt returned %v", err)
	}
	if n := len(a.Messages()); n != 4 {
		t.Fatalf("transcript has %d messages after the first run, want 4", n)
	}
	if err := promptWithin(t, a, context.Background(), user("继续")); err != nil {
		t.Fatalf("second Prompt returned %v", err)
	}

	calls := faux.Calls()
	if len(calls) != 3 {
		t.Fatalf("model called %d times, want 3", len(calls))
	}
	sent := calls[2].Messages
	if sent[len(sent)-2] != user("继续") || sent[len(sent)-1] != late {
		t.Errorf("last two messages of the third request = %#v, %#v; want the prompt, then the late steering message",
			sent[len(sent)-2], sent[len(sent)-1])
	}
}

func TestAgentListenerPanicReachesPromptCaller(t *testing.T) {
	a, _ := newReadAgent(t)
	a.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "tool_execution_end" {
			panic("listener failed")
		}
	})
	// Prompt runs on its own goroutine for the 5-second guard, so the recover
	// has to sit on that goroutine, which is the caller's.
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		a.Prompt(context.Background(), user("package.json 里有什么？"))
	}()
	select {
	case recovered := <-done:
		if recovered != "listener failed" {
			t.Errorf("recovered %v, want the listener's panic on the goroutine that called Prompt", recovered)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Prompt did not return within 5 seconds: likely a deadlock")
	}
	if a.IsStreaming() {
		t.Error("IsStreaming() is true after Prompt panicked")
	}
}

func TestAgentConcurrentSteer(t *testing.T) {
	script := make([]ai.AssistantMessage, 300)
	for i := range script {
		script[i] = ai.FauxMessage(ai.TextContent{Text: fmt.Sprintf("回答 %d", i)})
	}
	faux := ai.NewFaux(script...)
	a := agent.NewAgent(agent.AgentOptions{SystemPrompt: "", Tools: nil, Messages: nil, Stream: faux.Stream})

	var steering sync.WaitGroup
	steering.Add(1)
	started := false
	a.Subscribe(func(e agent.AgentEvent) {
		if e.Type() != "agent_start" || started {
			return
		}
		started = true
		go func() {
			defer steering.Done()
			for i := range 100 {
				a.Steer(user(fmt.Sprintf("插话 %d", i)))
			}
		}()
	})

	if err := promptWithin(t, a, context.Background(), user("开始")); err != nil {
		t.Fatalf("first Prompt returned %v", err)
	}
	steering.Wait()
	if err := promptWithin(t, a, context.Background(), user("收尾")); err != nil {
		t.Fatalf("second Prompt returned %v", err)
	}

	seen := map[string]int{}
	for _, m := range a.Messages() {
		if u, ok := m.(ai.UserMessage); ok {
			seen[u.Text]++
		}
	}
	for i := range 100 {
		if n := seen[fmt.Sprintf("插话 %d", i)]; n != 1 {
			t.Errorf("插话 %d appears %d times, want 1", i, n)
		}
	}
}

func TestAgentContinueRunsSteeringThenFollowUp(t *testing.T) {
	faux := ai.NewFaux(
		ai.FauxMessage(ai.TextContent{Text: "收到甲"}),
		ai.FauxMessage(ai.TextContent{Text: "收到乙"}),
	)
	a := agent.NewAgent(agent.AgentOptions{SystemPrompt: "", Tools: nil, Messages: nil, Stream: faux.Stream})
	a.Steer(user("甲"))
	a.FollowUp(user("乙"))
	if !a.HasQueuedMessages() {
		t.Fatal("HasQueuedMessages() is false with two queued messages")
	}

	done := make(chan error, 1)
	go func() { done <- a.Continue(context.Background()) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Continue returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Continue did not return within 5 seconds: likely a deadlock")
	}

	calls := faux.Calls()
	if len(calls) != 2 {
		t.Fatalf("model called %d times, want 2", len(calls))
	}
	if got := calls[0].Messages; len(got) != 1 || got[0] != user("甲") {
		t.Errorf("first request = %#v, want only the steering message", got)
	}
	if sent := calls[1].Messages; sent[len(sent)-1] != user("乙") {
		t.Errorf("last message of second request = %#v, want the follow-up message", sent[len(sent)-1])
	}
	if a.HasQueuedMessages() {
		t.Error("HasQueuedMessages() is true after the run took both queues")
	}
}

func TestAgentContinueWithEmptyQueues(t *testing.T) {
	a, faux := newReadAgent(t)
	if err := a.Continue(context.Background()); !errors.Is(err, agent.ErrNothingQueued) {
		t.Errorf("Continue returned %v, want ErrNothingQueued", err)
	}
	if n := len(faux.Calls()); n != 0 {
		t.Errorf("model called %d times, want 0", n)
	}
	if a.IsStreaming() {
		t.Error("IsStreaming() is true after Continue refused to start")
	}
}

func TestAgentContinueWhileRunningReturnsErrBusy(t *testing.T) {
	// The queued follow-up is answered by the run in flight, which is what a busy Continue leaves it to.
	a, _ := newReadAgent(t, ai.FauxMessage(ai.TextContent{Text: "排队的回答"}))
	var busyErr error
	a.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "agent_start" {
			a.FollowUp(user("排队"))
			busyErr = a.Continue(context.Background())
		}
	})
	if err := promptWithin(t, a, context.Background(), user("package.json 里有什么？")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if !errors.Is(busyErr, agent.ErrBusy) {
		t.Errorf("nested Continue returned %v, want ErrBusy", busyErr)
	}
	if n := len(a.Messages()); n != 6 {
		t.Errorf("transcript has %d messages, want 6: the busy Continue must leave the follow-up queued", n)
	}
}

func TestAgentSetMessages(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "第三答"}), ai.FauxMessage(ai.TextContent{Text: "不会用到"}))
	a := agent.NewAgent(agent.AgentOptions{SystemPrompt: "", Tools: nil, Messages: []agent.AgentMessage{user("旧的")}, Stream: faux.Stream})
	replaced := []agent.AgentMessage{user("第一问"), ai.FauxMessage(ai.TextContent{Text: "第一答"})}
	if err := a.SetMessages(replaced); err != nil {
		t.Fatalf("SetMessages while idle returned %v", err)
	}
	if got := a.Messages(); !reflect.DeepEqual(got, replaced) {
		t.Fatalf("Messages() = %#v, want %#v", got, replaced)
	}

	var busyErr error
	a.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "agent_start" {
			busyErr = a.SetMessages(nil)
		}
	})
	if err := promptWithin(t, a, context.Background(), user("第二问")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if !errors.Is(busyErr, agent.ErrBusy) {
		t.Errorf("SetMessages during a run returned %v, want ErrBusy", busyErr)
	}
	sent := faux.Calls()[0].Messages
	if len(sent) != 3 || !reflect.DeepEqual(sent[:2], replaced) {
		t.Errorf("request carried %#v, want the two replaced messages and the new prompt", sent)
	}
}

func TestAgentPassesHooksToTheLoop(t *testing.T) {
	_, agentCtx := readSetup(t)
	faux := ai.NewFaux(append(readScript(), readScript()...)...)
	// AfterToolCall runs on the loop's tool goroutines, so the counters are atomic.
	var converts, transforms, befores, afters atomic.Int32
	a := agent.NewAgent(agent.AgentOptions{
		SystemPrompt: agentCtx.SystemPrompt,
		Tools:        agentCtx.Tools,
		Messages:     nil,
		Stream:       faux.Stream,
		ConvertToLLM: func(messages []agent.AgentMessage) []ai.Message {
			converts.Add(1)
			return slices.Clone(messages)
		},
		TransformContext: func(ctx context.Context, messages []agent.AgentMessage) []agent.AgentMessage {
			transforms.Add(1)
			return messages
		},
		BeforeToolCall: func(ctx context.Context, call ai.ToolCall) agent.BeforeToolCallResult {
			befores.Add(1)
			return agent.BeforeToolCallResult{}
		},
		AfterToolCall: func(ctx context.Context, call ai.ToolCall, result ai.ToolResultMessage) ai.ToolResultMessage {
			afters.Add(1)
			return result
		},
	})
	counts := func() []int32 {
		return []int32{converts.Swap(0), transforms.Swap(0), befores.Swap(0), afters.Swap(0)}
	}

	if err := promptWithin(t, a, context.Background(), user("package.json 里有什么？")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if got := counts(); !slices.Equal(got, []int32{2, 2, 1, 1}) {
		t.Errorf("after Prompt: ConvertToLLM, TransformContext, BeforeToolCall, AfterToolCall ran %v times, want [2 2 1 1]", got)
	}

	a.FollowUp(user("再读一遍"))
	done := make(chan error, 1)
	go func() { done <- a.Continue(context.Background()) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Continue returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Continue did not return within 5 seconds: likely a deadlock")
	}
	if got := counts(); !slices.Equal(got, []int32{2, 2, 1, 1}) {
		t.Errorf("after Continue: ConvertToLLM, TransformContext, BeforeToolCall, AfterToolCall ran %v times, want [2 2 1 1]", got)
	}
}

func TestAgentAppendMessage(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "说完了"}))
	a := agent.NewAgent(agent.AgentOptions{SystemPrompt: "", Tools: nil, Messages: []agent.AgentMessage{user("你好")}, Stream: faux.Stream})
	events := 0
	a.Subscribe(func(agent.AgentEvent) { events++ })

	if err := a.AppendMessage(user("我自己跑了个命令")); err != nil {
		t.Fatalf("AppendMessage returned %v", err)
	}
	if got, want := a.Messages(), []agent.AgentMessage{user("你好"), user("我自己跑了个命令")}; !reflect.DeepEqual(got, want) {
		t.Errorf("Messages() = %#v, want %#v", got, want)
	}
	if events != 0 {
		t.Errorf("AppendMessage emitted %d events, want none", events)
	}
	if n := len(faux.Calls()); n != 0 {
		t.Errorf("model called %d times, want 0", n)
	}

	var busyErr error
	a.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "agent_start" {
			busyErr = a.AppendMessage(user("插队"))
		}
	})
	if err := promptWithin(t, a, context.Background(), user("再来")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if !errors.Is(busyErr, agent.ErrBusy) {
		t.Errorf("AppendMessage during a run returned %v, want ErrBusy", busyErr)
	}
	if n := len(a.Messages()); n != 4 {
		t.Errorf("transcript has %d messages, want 4: the refused message must not be in it", n)
	}
}

// openAIServer answers each request with the next of responses, as an OpenAI-compatible endpoint
// would, and records the messages of every request body. A response is a status code and a body;
// 200 bodies are SSE.
func openAIServer(t *testing.T, responses ...openAIResponse) (stream ai.StreamFunc, requests func() [][]string) {
	t.Helper()
	var mu sync.Mutex
	var bodies [][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string  `json:"role"`
				Content *string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		var messages []string
		for _, m := range body.Messages {
			content := "<null>"
			if m.Content != nil {
				content = *m.Content
			}
			messages = append(messages, m.Role+": "+content)
		}
		mu.Lock()
		i := len(bodies)
		bodies = append(bodies, messages)
		mu.Unlock()
		if i >= len(responses) {
			http.Error(w, "no response left", http.StatusTeapot)
			return
		}
		w.WriteHeader(responses[i].status)
		w.Write(responses[i].body)
	}))
	t.Cleanup(srv.Close)
	return ai.NewOpenAI(ai.OpenAIConfig{BaseURL: srv.URL, APIKey: "k", Model: "m"}), func() [][]string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(bodies)
	}
}

type openAIResponse struct {
	status int
	body   []byte
}

func TestAgentRetry(t *testing.T) {
	stream, requests := openAIServer(t,
		openAIResponse{http.StatusTooManyRequests, []byte(`{"error":{"message":"Rate limit reached"}}`)},
		openAIResponse{http.StatusOK, replay.TextReply},
	)
	a := agent.NewAgent(agent.AgentOptions{SystemPrompt: "", Tools: nil, Messages: nil, Stream: stream})
	if err := promptWithin(t, a, context.Background(), user("你好")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if err := a.Retry(context.Background()); err != nil {
		t.Fatalf("Retry returned %v", err)
	}

	messages := a.Messages()
	if got, want := roles(messages), []ai.Role{ai.RoleUser, ai.RoleAssistant, ai.RoleAssistant}; !slices.Equal(got, want) {
		t.Fatalf("roles = %v, want %v", got, want)
	}
	failed, answered := messages[1].(ai.AssistantMessage), messages[2].(ai.AssistantMessage)
	if failed.StopReason != ai.StopReasonError || !strings.HasPrefix(failed.ErrorMessage, "openai: HTTP 429: ") {
		t.Errorf("second message = %#v, want the failed request", failed)
	}
	if answered.StopReason != ai.StopReasonStop || answered.Text() != "你好，我是一个编程助手。" {
		t.Errorf("third message = %#v, want the answer", answered)
	}
	// The failed message stays in the transcript, but the endpoint never sees it.
	got := requests()
	want := [][]string{{"user: 你好"}, {"user: 你好"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("requests carried %q, want %q", got, want)
	}

	if err := a.Retry(context.Background()); !errors.Is(err, agent.ErrNothingToRetry) {
		t.Errorf("Retry after an answer returned %v, want ErrNothingToRetry", err)
	}
	if err := agent.NewAgent(agent.AgentOptions{Stream: stream}).Retry(context.Background()); !errors.Is(err, agent.ErrNothingToRetry) {
		t.Errorf("Retry on an empty transcript returned %v, want ErrNothingToRetry", err)
	}
	aborted := agent.NewAgent(agent.AgentOptions{Stream: stream, Messages: []agent.AgentMessage{user("你好"), ai.AssistantMessage{StopReason: ai.StopReasonAborted, ErrorMessage: "Request aborted"}}})
	if err := aborted.Retry(context.Background()); !errors.Is(err, agent.ErrNothingToRetry) {
		t.Errorf("Retry after an abort returned %v, want ErrNothingToRetry: the user stopped it", err)
	}
	if n := len(requests()); n != 2 {
		t.Errorf("the endpoint got %d requests, want 2", n)
	}
}

func TestAgentRetryWhileRunningReturnsErrBusy(t *testing.T) {
	a, _ := newReadAgent(t)
	var busyErr error
	a.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "agent_start" {
			busyErr = a.Retry(context.Background())
		}
	})
	if err := promptWithin(t, a, context.Background(), user("package.json 里有什么？")); err != nil {
		t.Fatalf("Prompt returned %v", err)
	}
	if !errors.Is(busyErr, agent.ErrBusy) {
		t.Errorf("Retry during a run returned %v, want ErrBusy", busyErr)
	}
}

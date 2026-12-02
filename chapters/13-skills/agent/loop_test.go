package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"afz/agent"
	"afz/ai"
	"afz/env"
	"afz/tools"
)

// recorder appends to an unlocked slice on purpose: under -race, any
// concurrent emit call is reported.
type recorder struct {
	events []agent.AgentEvent
}

func (r *recorder) emit(e agent.AgentEvent) { r.events = append(r.events, e) }

// types returns the event names without message_update.
func (r *recorder) types() []string {
	var out []string
	for _, e := range r.events {
		if e.Type() != "message_update" {
			out = append(out, e.Type())
		}
	}
	return out
}

func (r *recorder) count(eventType string) int {
	n := 0
	for _, e := range r.events {
		if e.Type() == eventType {
			n++
		}
	}
	return n
}

func roles(messages []agent.AgentMessage) []ai.Role {
	out := make([]ai.Role, len(messages))
	for i, m := range messages {
		out[i] = m.Role()
	}
	return out
}

func readScript() []ai.AssistantMessage {
	return []ai.AssistantMessage{
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"package.json"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "里面有 name 和 version"}),
	}
}

func readSetup(t *testing.T) (*ai.Faux, agent.AgentContext) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"demo","version":"1.0.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return ai.NewFaux(readScript()...), agent.AgentContext{
		SystemPrompt: "你是助手",
		Tools:        []agent.Tool{tools.NewRead(localEnv(t, dir))},
	}
}

func prompt(text string) []agent.AgentMessage {
	return []agent.AgentMessage{ai.UserMessage{Text: text}}
}

func TestLoopReadThenAnswerEventOrder(t *testing.T) {
	faux, agentCtx := readSetup(t)
	var rec recorder
	added := agent.RunAgentLoop(context.Background(), prompt("package.json 里有什么？"), agentCtx,
		agent.LoopConfig{Stream: faux.Stream}, rec.emit)

	want := []string{
		"agent_start", "turn_start", "message_start", "message_end",
		"message_start", "message_end",
		"tool_execution_start", "tool_execution_end",
		"message_start", "message_end",
		"turn_end", "turn_start",
		"message_start", "message_end",
		"turn_end", "agent_end",
	}
	if got := rec.types(); !slices.Equal(got, want) {
		t.Fatalf("event types:\n got %v\nwant %v", got, want)
	}
	if rec.count("message_update") == 0 {
		t.Error("no message_update event")
	}
	wantRoles := []ai.Role{ai.RoleUser, ai.RoleAssistant, ai.RoleToolResult, ai.RoleAssistant}
	if got := roles(added); !slices.Equal(got, wantRoles) {
		t.Errorf("roles = %v, want %v", got, wantRoles)
	}
	end := rec.events[len(rec.events)-1].(agent.AgentEnd)
	if len(end.Messages) != len(added) {
		t.Errorf("AgentEnd.Messages has %d messages, returned %d", len(end.Messages), len(added))
	}
}

func TestLoopSendsToolResultBackToModel(t *testing.T) {
	faux, agentCtx := readSetup(t)
	agent.RunAgentLoop(context.Background(), prompt("package.json 里有什么？"), agentCtx,
		agent.LoopConfig{Stream: faux.Stream}, func(agent.AgentEvent) {})

	calls := faux.Calls()
	if len(calls) != 2 {
		t.Fatalf("model called %d times, want 2", len(calls))
	}
	if calls[0].SystemPrompt != "你是助手" || len(calls[0].Messages) != 1 || calls[0].Tools[0].Name != "read" {
		t.Errorf("first request = %+v", calls[0])
	}
	if len(calls[1].Messages) != 3 {
		t.Fatalf("second request has %d messages, want 3", len(calls[1].Messages))
	}
	result, ok := calls[1].Messages[2].(ai.ToolResultMessage)
	if !ok || result.Text != `{"name":"demo","version":"1.0.0"}` {
		t.Errorf("last message of second request = %#v", calls[1].Messages[2])
	}
}

func TestLoopRunsToolCallsInParallel(t *testing.T) {
	release := make(chan struct{})
	slow := agent.NewTool("slow", "waits", []byte(`{"type":"object"}`),
		func(ctx context.Context, args struct{}) (string, error) {
			select {
			case <-release:
				return "slow done", nil
			case <-time.After(5 * time.Second):
				return "", errors.New("fast did not finish while slow was waiting: the tools did not run concurrently")
			}
		})
	fast := agent.NewTool("fast", "returns at once", []byte(`{"type":"object"}`),
		func(ctx context.Context, args struct{}) (string, error) {
			return "fast done", nil
		})
	faux := ai.NewFaux(
		ai.FauxMessage(
			ai.ToolCall{ID: "a", Name: "slow", Arguments: []byte(`{}`)},
			ai.ToolCall{ID: "b", Name: "fast", Arguments: []byte(`{}`)},
		),
		ai.FauxMessage(ai.TextContent{Text: "ok"}),
	)

	var rec recorder
	added := agent.RunAgentLoop(context.Background(), prompt("go"),
		agent.AgentContext{Tools: []agent.Tool{slow, fast}},
		agent.LoopConfig{Stream: faux.Stream}, func(e agent.AgentEvent) {
			rec.emit(e)
			// Releasing slow only after fast's end event is out makes the
			// end order b, a certain instead of a race.
			if end, ok := e.(agent.ToolExecutionEnd); ok && end.ToolCallID == "b" {
				close(release)
			}
		})

	var starts, ends []string
	var startsSeen int
	for _, e := range rec.events {
		switch e := e.(type) {
		case agent.ToolExecutionStart:
			starts = append(starts, e.ToolCallID)
			startsSeen++
		case agent.ToolExecutionEnd:
			if startsSeen != 2 {
				t.Errorf("tool_execution_end for %s came after only %d starts", e.ToolCallID, startsSeen)
			}
			ends = append(ends, e.ToolCallID)
		}
	}
	if !slices.Equal(starts, []string{"a", "b"}) {
		t.Errorf("start order = %v, want [a b]", starts)
	}
	if !slices.Equal(ends, []string{"b", "a"}) {
		t.Errorf("end order = %v, want [b a]", ends)
	}
	var resultIDs []string
	for _, m := range added {
		if r, ok := m.(ai.ToolResultMessage); ok {
			resultIDs = append(resultIDs, r.ToolCallID)
		}
	}
	if !slices.Equal(resultIDs, []string{"a", "b"}) {
		t.Errorf("result message order = %v, want [a b]", resultIDs)
	}
}

func TestLoopStopsOnModelError(t *testing.T) {
	faux := ai.NewFaux(ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "boom"})
	var rec recorder
	added := agent.RunAgentLoop(context.Background(), prompt("hi"), agent.AgentContext{},
		agent.LoopConfig{Stream: faux.Stream}, rec.emit)

	want := []string{
		"agent_start", "turn_start", "message_start", "message_end",
		"message_start", "message_end", "turn_end", "agent_end",
	}
	if got := rec.types(); !slices.Equal(got, want) {
		t.Fatalf("event types:\n got %v\nwant %v", got, want)
	}
	if len(added) != 2 {
		t.Fatalf("returned %d messages, want 2", len(added))
	}
	if last := added[1].(ai.AssistantMessage); last.StopReason != ai.StopReasonError {
		t.Errorf("StopReason = %q, want error", last.StopReason)
	}
}

func TestLoopAbortedBeforeStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	faux, agentCtx := readSetup(t)
	var rec recorder
	added := agent.RunAgentLoop(ctx, prompt("hi"), agentCtx, agent.LoopConfig{Stream: faux.Stream}, rec.emit)

	last, ok := added[len(added)-1].(ai.AssistantMessage)
	if !ok || last.StopReason != ai.StopReasonAborted {
		t.Fatalf("last message = %#v, want an aborted assistant message", added[len(added)-1])
	}
	if n := rec.count("tool_execution_start"); n != 0 {
		t.Errorf("%d tool_execution_start events, want none", n)
	}
}

func TestLoopAbortDuringToolsStillRecordsEveryResult(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	noop := agent.NewTool("noop", "does nothing", []byte(`{"type":"object"}`),
		func(ctx context.Context, args struct{}) (string, error) { return "ok", nil })
	faux := ai.NewFaux(
		ai.FauxMessage(
			ai.ToolCall{ID: "a", Name: "noop", Arguments: []byte(`{}`)},
			ai.ToolCall{ID: "b", Name: "noop", Arguments: []byte(`{}`)},
		),
		ai.FauxMessage(ai.TextContent{Text: "never reached"}),
	)

	added := agent.RunAgentLoop(ctx, prompt("go"), agent.AgentContext{Tools: []agent.Tool{noop}},
		agent.LoopConfig{Stream: faux.Stream}, func(e agent.AgentEvent) {
			if e.Type() == "tool_execution_start" {
				cancel()
			}
		})

	var results []ai.ToolResultMessage
	for _, m := range added {
		if r, ok := m.(ai.ToolResultMessage); ok {
			results = append(results, r)
		}
	}
	if len(results) != 2 {
		t.Fatalf("%d tool results, want 2", len(results))
	}
	for _, r := range results {
		if !r.IsError {
			t.Errorf("result %s is not an error: %q", r.ToolCallID, r.Text)
		}
	}
	last, ok := added[len(added)-1].(ai.AssistantMessage)
	if !ok || last.StopReason != ai.StopReasonAborted {
		t.Errorf("last message = %#v, want an aborted assistant message", added[len(added)-1])
	}
}

func TestLoopToolPanicBecomesErrorResult(t *testing.T) {
	boom := agent.NewTool("boom", "panics", []byte(`{"type":"object"}`),
		func(ctx context.Context, args struct{}) (string, error) { panic("kaboom") })
	faux := ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "a", Name: "boom", Arguments: []byte(`{}`)}),
		ai.FauxMessage(ai.TextContent{Text: "tool failed"}),
	)
	added := agent.RunAgentLoop(context.Background(), prompt("go"), agent.AgentContext{Tools: []agent.Tool{boom}},
		agent.LoopConfig{Stream: faux.Stream}, func(agent.AgentEvent) {})

	result, ok := added[2].(ai.ToolResultMessage)
	if !ok || !result.IsError {
		t.Fatalf("added[2] = %#v, want an error tool result", added[2])
	}
	if n := len(faux.Calls()); n != 2 {
		t.Errorf("model called %d times, want 2", n)
	}
}

func TestLoopDoesNotMutateCallerMessages(t *testing.T) {
	backing := make([]agent.AgentMessage, 1, 8)
	backing[0] = ai.UserMessage{Text: "earlier"}
	faux, agentCtx := readSetup(t)
	agentCtx.Messages = backing

	agent.RunAgentLoop(context.Background(), prompt("hi"), agentCtx,
		agent.LoopConfig{Stream: faux.Stream}, func(agent.AgentEvent) {})

	if len(backing) != 1 || backing[0] != (ai.UserMessage{Text: "earlier"}) {
		t.Errorf("caller slice changed: %v", backing)
	}
	for i, m := range backing[:cap(backing)][1:] {
		if m != nil {
			t.Errorf("backing array slot %d was written: %#v", i+1, m)
		}
	}
}

// queue returns a queue function that hands out the batches in order, then nothing.
func queue(batches ...[]agent.AgentMessage) func() []agent.AgentMessage {
	return func() []agent.AgentMessage {
		if len(batches) == 0 {
			return nil
		}
		next := batches[0]
		batches = batches[1:]
		return next
	}
}

// textOf returns the text of a user or assistant message, or "" for other roles.
func textOf(m agent.AgentMessage) string {
	switch m := m.(type) {
	case ai.UserMessage:
		return m.Text
	case ai.AssistantMessage:
		return m.Text()
	}
	return ""
}

func TestLoopInjectsSteeringAfterTheTurn(t *testing.T) {
	_, agentCtx := readSetup(t)
	faux := ai.NewFaux(append(readScript()[:1],
		ai.FauxMessage(ai.TextContent{Text: "好的"}),
		ai.FauxMessage(ai.TextContent{Text: "不应被用到"}),
	)...)
	steer := ai.UserMessage{Text: "改成读 b.txt"}
	var rec recorder
	agent.RunAgentLoop(context.Background(), prompt("package.json 里有什么？"), agentCtx,
		agent.LoopConfig{Stream: faux.Stream, GetSteeringMessages: queue(nil, []agent.AgentMessage{steer})}, rec.emit)

	calls := faux.Calls()
	if len(calls) != 2 {
		t.Fatalf("model called %d times, want 2", len(calls))
	}
	second := calls[1].Messages
	if _, ok := second[len(second)-2].(ai.ToolResultMessage); !ok {
		t.Errorf("second-to-last message of second request = %#v, want the tool result", second[len(second)-2])
	}
	if got := second[len(second)-1]; got != steer {
		t.Errorf("last message of second request = %#v, want %#v", got, steer)
	}

	turnStarts := 0
	for i, e := range rec.events {
		if e.Type() != "turn_start" {
			continue
		}
		turnStarts++
		if turnStarts != 2 {
			continue
		}
		start, ok1 := rec.events[i+1].(agent.MessageStart)
		end, ok2 := rec.events[i+2].(agent.MessageEnd)
		if !ok1 || !ok2 || start.Message != steer || end.Message != steer {
			t.Errorf("events after the second turn_start = %#v, %#v; want message_start and message_end of the steering message",
				rec.events[i+1], rec.events[i+2])
		}
	}
	if turnStarts != 2 {
		t.Errorf("%d turn_start events, want 2", turnStarts)
	}
}

func TestLoopRunsFollowUpOnlyWhenIdle(t *testing.T) {
	_, agentCtx := readSetup(t)
	faux := ai.NewFaux(append(readScript()[:1],
		ai.FauxMessage(ai.TextContent{Text: "完成"}),
		ai.FauxMessage(ai.TextContent{Text: "后续也完成了"}),
	)...)
	followUp := ai.UserMessage{Text: "再做一件事"}
	var rec recorder
	added := agent.RunAgentLoop(context.Background(), prompt("package.json 里有什么？"), agentCtx,
		agent.LoopConfig{Stream: faux.Stream, GetFollowUpMessages: queue([]agent.AgentMessage{followUp})}, rec.emit)

	if n := len(faux.Calls()); n != 3 {
		t.Fatalf("model called %d times, want 3", n)
	}
	wantRoles := []ai.Role{ai.RoleUser, ai.RoleAssistant, ai.RoleToolResult, ai.RoleAssistant, ai.RoleUser, ai.RoleAssistant}
	if got := roles(added); !slices.Equal(got, wantRoles) {
		t.Fatalf("roles = %v, want %v", got, wantRoles)
	}
	if textOf(added[3]) != "完成" || added[4] != followUp {
		t.Errorf("added[3:5] = %#v, %#v; want the second assistant message, then the follow-up", added[3], added[4])
	}
	if starts, ends := rec.count("turn_start"), rec.count("turn_end"); starts != 3 || ends != 3 {
		t.Errorf("turn_start=%d turn_end=%d, want 3 and 3", starts, ends)
	}
}

func TestLoopSteeringBeforeFollowUp(t *testing.T) {
	faux := ai.NewFaux(
		ai.FauxMessage(ai.TextContent{Text: "第一次回答"}),
		ai.FauxMessage(ai.TextContent{Text: "回答插话"}),
		ai.FauxMessage(ai.TextContent{Text: "回答后续"}),
	)
	steer := ai.UserMessage{Text: "插话"}
	followUp := ai.UserMessage{Text: "后续"}
	added := agent.RunAgentLoop(context.Background(), prompt("开始"), agent.AgentContext{},
		agent.LoopConfig{
			Stream:              faux.Stream,
			GetSteeringMessages: queue(nil, []agent.AgentMessage{steer}),
			GetFollowUpMessages: queue([]agent.AgentMessage{followUp}),
		}, func(agent.AgentEvent) {})

	var got []string
	for _, m := range added {
		got = append(got, textOf(m))
	}
	want := []string{"开始", "第一次回答", "插话", "回答插话", "后续", "回答后续"}
	if !slices.Equal(got, want) {
		t.Errorf("transcript:\n got %v\nwant %v", got, want)
	}
}

func TestLoopWithNilQueueFuncsMatchesChapter4(t *testing.T) {
	faux, agentCtx := readSetup(t)
	var rec recorder
	agent.RunAgentLoop(context.Background(), prompt("package.json 里有什么？"), agentCtx,
		agent.LoopConfig{Stream: faux.Stream, GetSteeringMessages: nil, GetFollowUpMessages: nil}, rec.emit)

	want := []string{
		"agent_start", "turn_start", "message_start", "message_end",
		"message_start", "message_end",
		"tool_execution_start", "tool_execution_end",
		"message_start", "message_end",
		"turn_end", "turn_start",
		"message_start", "message_end",
		"turn_end", "agent_end",
	}
	if got := rec.types(); !slices.Equal(got, want) {
		t.Fatalf("event types:\n got %v\nwant %v", got, want)
	}
}

func TestLoopSinkPanicReachesCaller(t *testing.T) {
	faux, agentCtx := readSetup(t)
	recovered := func() (r any) {
		defer func() { r = recover() }()
		agent.RunAgentLoop(context.Background(), prompt("package.json 里有什么？"), agentCtx,
			agent.LoopConfig{Stream: faux.Stream}, func(e agent.AgentEvent) {
				if e.Type() == "tool_execution_end" {
					panic("sink failed")
				}
			})
		return nil
	}()
	if recovered != "sink failed" {
		t.Errorf("recovered %v, want the sink's panic on the caller's goroutine", recovered)
	}
}

// noteMessage is a message type of the caller's own; the model layer knows nothing about it.
type noteMessage struct{ Text string }

func (noteMessage) Role() ai.Role { return "note" }

// toolResults returns the tool result messages among messages, in order.
func toolResults(messages []agent.AgentMessage) []ai.ToolResultMessage {
	var out []ai.ToolResultMessage
	for _, m := range messages {
		if r, ok := m.(ai.ToolResultMessage); ok {
			out = append(out, r)
		}
	}
	return out
}

// passThrough is a ConvertToLLM for transcripts that hold only messages of package ai.
func passThrough(messages []agent.AgentMessage) []ai.Message { return slices.Clone(messages) }

// countingTool wraps tool so every execution adds one to executions.
func countingTool(tool agent.Tool, executions *atomic.Int32) agent.Tool {
	execute := tool.Execute
	tool.Execute = func(ctx context.Context, args json.RawMessage) (string, error) {
		executions.Add(1)
		return execute(ctx, args)
	}
	return tool
}

// noopTool returns "ok" and counts its executions.
func noopTool(executions *atomic.Int32) agent.Tool {
	return agent.NewTool("noop", "does nothing", []byte(`{"type":"object"}`),
		func(ctx context.Context, args struct{}) (string, error) {
			executions.Add(1)
			return "ok", nil
		})
}

// filesSetup writes a.txt and b.txt and returns a counting read tool over them.
func filesSetup(t *testing.T, executions *atomic.Int32) agent.Tool {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{"a.txt": "content of a", "b.txt": "content of b"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return countingTool(tools.NewRead(localEnv(t, dir)), executions)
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

func TestLoopDefaultConvertDropsCustomMessages(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "你好呀"}))
	prompts := []agent.AgentMessage{noteMessage{"备注"}, ai.UserMessage{Text: "你好"}}
	added := agent.RunAgentLoop(context.Background(), prompts, agent.AgentContext{},
		agent.LoopConfig{Stream: faux.Stream}, func(agent.AgentEvent) {})

	sent := faux.Calls()[0].Messages
	if len(sent) != 1 || sent[0] != (ai.UserMessage{Text: "你好"}) {
		t.Errorf("model received %#v, want only the user message", sent)
	}
	if len(added) != 3 || added[0] != (noteMessage{"备注"}) || added[1] != (ai.UserMessage{Text: "你好"}) {
		t.Errorf("returned %#v, want the note, the user message and the answer", added)
	}
}

func TestLoopConvertToLLM(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "你好呀"}))
	convert := func(messages []agent.AgentMessage) []ai.Message {
		out := make([]ai.Message, 0, len(messages))
		for _, m := range messages {
			if note, ok := m.(noteMessage); ok {
				m = ai.UserMessage{Text: "[备注] " + note.Text}
			}
			out = append(out, m)
		}
		return out
	}
	prompts := []agent.AgentMessage{noteMessage{"备注"}, ai.UserMessage{Text: "你好"}}
	agent.RunAgentLoop(context.Background(), prompts, agent.AgentContext{},
		agent.LoopConfig{Stream: faux.Stream, ConvertToLLM: convert}, func(agent.AgentEvent) {})

	sent := faux.Calls()[0].Messages
	want := []ai.Message{ai.UserMessage{Text: "[备注] 备注"}, ai.UserMessage{Text: "你好"}}
	if !slices.Equal(sent, want) {
		t.Errorf("model received %#v, want %#v", sent, want)
	}
}

func TestLoopTransformContextRunsBeforeConvertAndLeavesTranscriptAlone(t *testing.T) {
	_, agentCtx := readSetup(t)
	faux := ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"package.json"}`)}),
		ai.FauxMessage(ai.ToolCall{ID: "call_2", Name: "read", Arguments: []byte(`{"path":"package.json"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "读了两遍"}),
	)
	var converted []int
	added := agent.RunAgentLoop(context.Background(), prompt("读两遍"), agentCtx, agent.LoopConfig{
		Stream: faux.Stream,
		TransformContext: func(ctx context.Context, messages []agent.AgentMessage) []agent.AgentMessage {
			return messages[len(messages)-1:]
		},
		ConvertToLLM: func(messages []agent.AgentMessage) []ai.Message {
			converted = append(converted, len(messages))
			return passThrough(messages)
		},
	}, func(agent.AgentEvent) {})

	if !slices.Equal(converted, []int{1, 1, 1}) {
		t.Errorf("ConvertToLLM received %v messages per request, want [1 1 1]", converted)
	}
	for i, call := range faux.Calls() {
		if len(call.Messages) != 1 {
			t.Errorf("request %d carried %d messages, want 1", i, len(call.Messages))
		}
	}
	wantRoles := []ai.Role{ai.RoleUser, ai.RoleAssistant, ai.RoleToolResult, ai.RoleAssistant, ai.RoleToolResult, ai.RoleAssistant}
	if got := roles(added); !slices.Equal(got, wantRoles) {
		t.Errorf("roles = %v, want %v", got, wantRoles)
	}
}

func TestLoopHooksRunOnEveryRequest(t *testing.T) {
	faux, agentCtx := readSetup(t)
	var transforms, converts int
	agent.RunAgentLoop(context.Background(), prompt("package.json 里有什么？"), agentCtx, agent.LoopConfig{
		Stream: faux.Stream,
		TransformContext: func(ctx context.Context, messages []agent.AgentMessage) []agent.AgentMessage {
			transforms++
			return messages
		},
		ConvertToLLM: func(messages []agent.AgentMessage) []ai.Message {
			converts++
			return passThrough(messages)
		},
	}, func(agent.AgentEvent) {})

	if transforms != 2 || converts != 2 {
		t.Errorf("TransformContext ran %d times, ConvertToLLM %d times; want 2 and 2", transforms, converts)
	}
}

func TestLoopBeforeToolCallBlocks(t *testing.T) {
	for _, tc := range []struct{ reason, want string }{
		{reason: "不许读 b", want: "不许读 b"},
		{reason: "", want: "Tool execution was blocked"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			var executions atomic.Int32
			read := filesSetup(t, &executions)
			faux := ai.NewFaux(
				ai.FauxMessage(
					ai.ToolCall{ID: "a", Name: "read", Arguments: []byte(`{"path":"a.txt"}`)},
					ai.ToolCall{ID: "b", Name: "read", Arguments: []byte(`{"path":"b.txt"}`)},
				),
				ai.FauxMessage(ai.TextContent{Text: "ok"}),
			)
			added := agent.RunAgentLoop(context.Background(), prompt("读 a 和 b"), agent.AgentContext{Tools: []agent.Tool{read}},
				agent.LoopConfig{
					Stream: faux.Stream,
					BeforeToolCall: func(ctx context.Context, call ai.ToolCall) agent.BeforeToolCallResult {
						return agent.BeforeToolCallResult{Block: strings.Contains(string(call.Arguments), "b.txt"), Reason: tc.reason}
					},
				}, func(agent.AgentEvent) {})

			results := toolResults(added)
			if len(results) != 2 {
				t.Fatalf("%d tool results, want 2", len(results))
			}
			if results[0].IsError || results[0].Text != "content of a" {
				t.Errorf("first result = %#v, want the content of a.txt", results[0])
			}
			if !results[1].IsError || results[1].Text != tc.want || results[1].ToolCallID != "b" {
				t.Errorf("second result = %#v, want an error result %q for call b", results[1], tc.want)
			}
			if n := executions.Load(); n != 1 {
				t.Errorf("read executed %d times, want 1", n)
			}
		})
	}
}

func TestLoopBeforeToolCallRunsSequentiallyInCallOrder(t *testing.T) {
	var executions, starts atomic.Int32
	faux := ai.NewFaux(
		ai.FauxMessage(
			ai.ToolCall{ID: "a", Name: "noop", Arguments: []byte(`{}`)},
			ai.ToolCall{ID: "b", Name: "noop", Arguments: []byte(`{}`)},
			ai.ToolCall{ID: "c", Name: "noop", Arguments: []byte(`{}`)},
		),
		ai.FauxMessage(ai.TextContent{Text: "ok"}),
	)
	// The log is locked so a concurrent hook shows up as interleaved entries rather than as a test race.
	var mu sync.Mutex
	var log []string
	var startsSeen []int32
	agent.RunAgentLoop(context.Background(), prompt("go"), agent.AgentContext{Tools: []agent.Tool{noopTool(&executions)}},
		agent.LoopConfig{
			Stream: faux.Stream,
			BeforeToolCall: func(ctx context.Context, call ai.ToolCall) agent.BeforeToolCallResult {
				mu.Lock()
				log = append(log, "enter "+call.ID)
				startsSeen = append(startsSeen, starts.Load())
				mu.Unlock()
				time.Sleep(20 * time.Millisecond)
				mu.Lock()
				log = append(log, "leave "+call.ID)
				mu.Unlock()
				return agent.BeforeToolCallResult{}
			},
		}, func(e agent.AgentEvent) {
			if e.Type() == "tool_execution_start" {
				starts.Add(1)
			}
		})

	want := []string{"enter a", "leave a", "enter b", "leave b", "enter c", "leave c"}
	if !slices.Equal(log, want) {
		t.Errorf("hook log:\n got %v\nwant %v", log, want)
	}
	if !slices.Equal(startsSeen, []int32{3, 3, 3}) {
		t.Errorf("tool_execution_start events seen by the hook = %v, want [3 3 3]", startsSeen)
	}
	if n := executions.Load(); n != 3 {
		t.Errorf("noop executed %d times, want 3", n)
	}
}

func TestLoopBeforeToolCallNotAskedForInvalidCalls(t *testing.T) {
	var executions atomic.Int32
	read := filesSetup(t, &executions)
	faux := ai.NewFaux(
		ai.FauxMessage(
			ai.ToolCall{ID: "a", Name: "read", Arguments: []byte(`{}`)},
			ai.ToolCall{ID: "b", Name: "missing", Arguments: []byte(`{}`)},
		),
		ai.FauxMessage(ai.TextContent{Text: "ok"}),
	)
	asked := 0
	added := agent.RunAgentLoop(context.Background(), prompt("go"), agent.AgentContext{Tools: []agent.Tool{read}},
		agent.LoopConfig{
			Stream: faux.Stream,
			BeforeToolCall: func(ctx context.Context, call ai.ToolCall) agent.BeforeToolCallResult {
				asked++
				return agent.BeforeToolCallResult{}
			},
		}, func(agent.AgentEvent) {})

	if asked != 0 {
		t.Errorf("BeforeToolCall was asked %d times, want 0", asked)
	}
	results := toolResults(added)
	if len(results) != 2 {
		t.Fatalf("%d tool results, want 2", len(results))
	}
	for _, r := range results {
		if !r.IsError {
			t.Errorf("result %s is not an error: %q", r.ToolCallID, r.Text)
		}
	}
}

func TestLoopAfterToolCallRewritesResult(t *testing.T) {
	var executions atomic.Int32
	read := filesSetup(t, &executions)
	fail := agent.NewTool("fail", "always fails", []byte(`{"type":"object"}`),
		func(ctx context.Context, args struct{}) (string, error) { return "", errors.New("disk on fire") })
	faux := ai.NewFaux(
		ai.FauxMessage(
			ai.ToolCall{ID: "a", Name: "read", Arguments: []byte(`{"path":"a.txt"}`)},
			ai.ToolCall{ID: "b", Name: "fail", Arguments: []byte(`{}`)},
			ai.ToolCall{ID: "c", Name: "read", Arguments: []byte(`{"path":"b.txt"}`)},
		),
		ai.FauxMessage(ai.TextContent{Text: "ok"}),
	)
	var mu sync.Mutex
	var rewritten []string
	agent.RunAgentLoop(context.Background(), prompt("go"), agent.AgentContext{Tools: []agent.Tool{read, fail}},
		agent.LoopConfig{
			Stream: faux.Stream,
			BeforeToolCall: func(ctx context.Context, call ai.ToolCall) agent.BeforeToolCallResult {
				return agent.BeforeToolCallResult{Block: call.ID == "c", Reason: "blocked"}
			},
			AfterToolCall: func(ctx context.Context, call ai.ToolCall, result ai.ToolResultMessage) ai.ToolResultMessage {
				mu.Lock()
				rewritten = append(rewritten, call.ID)
				mu.Unlock()
				result.Text = strings.ToUpper(result.Text)
				result.ToolCallID, result.ToolName = "garbled", "garbled"
				return result
			},
		}, func(agent.AgentEvent) {})

	slices.Sort(rewritten)
	if !slices.Equal(rewritten, []string{"a", "b"}) {
		t.Errorf("AfterToolCall saw calls %v, want [a b]", rewritten)
	}
	sent := toolResults(faux.Calls()[1].Messages)
	want := []ai.ToolResultMessage{
		{ToolCallID: "a", ToolName: "read", Text: "CONTENT OF A"},
		{ToolCallID: "b", ToolName: "fail", Text: "DISK ON FIRE", IsError: true},
		{ToolCallID: "c", ToolName: "read", Text: "blocked", IsError: true},
	}
	if !slices.Equal(sent, want) {
		t.Errorf("results sent to the model:\n got %#v\nwant %#v", sent, want)
	}
}

func TestLoopAfterToolCallSeesToolPanic(t *testing.T) {
	boom := agent.NewTool("boom", "panics", []byte(`{"type":"object"}`),
		func(ctx context.Context, args struct{}) (string, error) { panic("kaboom") })
	faux := ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "a", Name: "boom", Arguments: []byte(`{}`)}),
		ai.FauxMessage(ai.TextContent{Text: "ok"}),
	)
	var seen []ai.ToolResultMessage
	var mu sync.Mutex
	agent.RunAgentLoop(context.Background(), prompt("go"), agent.AgentContext{Tools: []agent.Tool{boom}},
		agent.LoopConfig{
			Stream: faux.Stream,
			AfterToolCall: func(ctx context.Context, call ai.ToolCall, result ai.ToolResultMessage) ai.ToolResultMessage {
				mu.Lock()
				seen = append(seen, result)
				mu.Unlock()
				return result
			},
		}, func(agent.AgentEvent) {})

	want := ai.ToolResultMessage{ToolCallID: "a", ToolName: "boom", Text: "Tool boom panicked: kaboom", IsError: true}
	if len(seen) != 1 || seen[0] != want {
		t.Errorf("AfterToolCall received %#v, want %#v", seen, want)
	}
}

func TestLoopAbortDuringBeforeToolCallStopsTheTool(t *testing.T) {
	for _, tc := range []struct {
		name     string
		cancelOn string
		wantEnds []string
	}{
		// Checked after the hook returns, so a ends during preflight, before b.
		{name: "cancelled in the call's own hook", cancelOn: "a", wantEnds: []string{"a", "b"}},
		// a passed preflight before the abort and is stopped right before it executes, after b ended in preflight.
		{name: "cancelled in a later call's hook", cancelOn: "b", wantEnds: []string{"b", "a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var executions, afters atomic.Int32
			faux := ai.NewFaux(
				ai.FauxMessage(
					ai.ToolCall{ID: "a", Name: "noop", Arguments: []byte(`{}`)},
					ai.ToolCall{ID: "b", Name: "noop", Arguments: []byte(`{}`)},
				),
				ai.FauxMessage(ai.TextContent{Text: "never reached"}),
			)
			var ends []string
			added := agent.RunAgentLoop(ctx, prompt("go"), agent.AgentContext{Tools: []agent.Tool{noopTool(&executions)}},
				agent.LoopConfig{
					Stream: faux.Stream,
					BeforeToolCall: func(ctx context.Context, call ai.ToolCall) agent.BeforeToolCallResult {
						if call.ID == tc.cancelOn {
							cancel()
						}
						return agent.BeforeToolCallResult{}
					},
					AfterToolCall: func(ctx context.Context, call ai.ToolCall, result ai.ToolResultMessage) ai.ToolResultMessage {
						afters.Add(1)
						return result
					},
				}, func(e agent.AgentEvent) {
					if end, ok := e.(agent.ToolExecutionEnd); ok {
						ends = append(ends, end.ToolCallID)
					}
				})

			if !slices.Equal(ends, tc.wantEnds) {
				t.Errorf("tool_execution_end order = %v, want %v", ends, tc.wantEnds)
			}
			results := toolResults(added)
			if len(results) != 2 {
				t.Fatalf("%d tool results, want 2", len(results))
			}
			for _, r := range results {
				if !r.IsError || r.Text != "Operation aborted" {
					t.Errorf("result %s = %#v, want the error result \"Operation aborted\"", r.ToolCallID, r)
				}
			}
			if n := executions.Load(); n != 0 {
				t.Errorf("tool executed %d times, want 0", n)
			}
			if n := afters.Load(); n != 0 {
				t.Errorf("AfterToolCall ran %d times, want 0", n)
			}
		})
	}
}

func TestLoopToolsStillRunInParallel(t *testing.T) {
	sleeper := agent.NewTool("sleep", "sleeps 200ms", []byte(`{"type":"object"}`),
		func(ctx context.Context, args struct{}) (string, error) {
			select {
			case <-time.After(200 * time.Millisecond):
				return "slept", nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		})
	faux := ai.NewFaux(
		ai.FauxMessage(
			ai.ToolCall{ID: "a", Name: "sleep", Arguments: []byte(`{}`)},
			ai.ToolCall{ID: "b", Name: "sleep", Arguments: []byte(`{}`)},
		),
		ai.FauxMessage(ai.TextContent{Text: "ok"}),
	)
	begin := time.Now()
	agent.RunAgentLoop(context.Background(), prompt("go"), agent.AgentContext{Tools: []agent.Tool{sleeper}},
		agent.LoopConfig{
			Stream: faux.Stream,
			BeforeToolCall: func(ctx context.Context, call ai.ToolCall) agent.BeforeToolCallResult {
				return agent.BeforeToolCallResult{}
			},
		}, func(agent.AgentEvent) {})

	if elapsed := time.Since(begin); elapsed >= 350*time.Millisecond {
		t.Errorf("two 200ms tools took %v, want under 350ms: they did not run in parallel", elapsed)
	}
}

func TestLoopHookPanicsBecomeErrorResults(t *testing.T) {
	run := func(t *testing.T, cfg agent.LoopConfig, executions *atomic.Int32) []agent.AgentMessage {
		t.Helper()
		faux := ai.NewFaux(
			ai.FauxMessage(ai.ToolCall{ID: "a", Name: "noop", Arguments: []byte(`{}`)}),
			ai.FauxMessage(ai.TextContent{Text: "done"}),
		)
		cfg.Stream = faux.Stream
		added := agent.RunAgentLoop(context.Background(), prompt("go"), agent.AgentContext{Tools: []agent.Tool{noopTool(executions)}},
			cfg, func(agent.AgentEvent) {})
		if textOf(added[len(added)-1]) != "done" {
			t.Errorf("last message = %#v, want the final answer: the loop did not end normally", added[len(added)-1])
		}
		return added
	}

	t.Run("BeforeToolCall", func(t *testing.T) {
		var executions atomic.Int32
		added := run(t, agent.LoopConfig{
			BeforeToolCall: func(ctx context.Context, call ai.ToolCall) agent.BeforeToolCallResult { panic("boom") },
		}, &executions)
		results := toolResults(added)
		if len(results) != 1 || !results[0].IsError || results[0].Text != "beforeToolCall hook failed: boom" {
			t.Errorf("results = %#v, want one error result from the hook", results)
		}
		if n := executions.Load(); n != 0 {
			t.Errorf("tool executed %d times, want 0", n)
		}
	})
	t.Run("AfterToolCall", func(t *testing.T) {
		var executions atomic.Int32
		added := run(t, agent.LoopConfig{
			AfterToolCall: func(ctx context.Context, call ai.ToolCall, result ai.ToolResultMessage) ai.ToolResultMessage {
				panic("boom")
			},
		}, &executions)
		results := toolResults(added)
		want := ai.ToolResultMessage{ToolCallID: "a", ToolName: "noop", Text: "afterToolCall hook failed: boom", IsError: true}
		if len(results) != 1 || results[0] != want {
			t.Errorf("results = %#v, want %#v", results, want)
		}
	})
}

func TestLoopBlockedCallEventOrder(t *testing.T) {
	var executions atomic.Int32
	faux := ai.NewFaux(
		ai.FauxMessage(
			ai.ToolCall{ID: "1", Name: "noop", Arguments: []byte(`{}`)},
			ai.ToolCall{ID: "2", Name: "noop", Arguments: []byte(`{}`)},
		),
		ai.FauxMessage(ai.TextContent{Text: "ok"}),
	)
	var rec recorder
	agent.RunAgentLoop(context.Background(), prompt("go"), agent.AgentContext{Tools: []agent.Tool{noopTool(&executions)}},
		agent.LoopConfig{
			Stream: faux.Stream,
			BeforeToolCall: func(ctx context.Context, call ai.ToolCall) agent.BeforeToolCallResult {
				return agent.BeforeToolCallResult{Block: call.ID == "1"}
			},
		}, rec.emit)

	var got []string
	var firstEnd agent.ToolExecutionEnd
	for _, e := range rec.events {
		switch e := e.(type) {
		case agent.ToolExecutionStart:
			got = append(got, "start("+e.ToolCallID+")")
		case agent.ToolExecutionEnd:
			got = append(got, "end("+e.ToolCallID+")")
			if e.ToolCallID == "1" {
				firstEnd = e
			}
		}
	}
	want := []string{"start(1)", "start(2)", "end(1)", "end(2)"}
	if !slices.Equal(got, want) {
		t.Errorf("tool events = %v, want %v", got, want)
	}
	if !firstEnd.Result.IsError {
		t.Errorf("end(1) result = %#v, want an error result", firstEnd.Result)
	}
}

func TestLoopRefusesToolCallsOfATruncatedMessage(t *testing.T) {
	var executions atomic.Int32
	read := filesSetup(t, &executions)
	truncated := ai.AssistantMessage{
		Content: []ai.AssistantContent{
			ai.ToolCall{ID: "1", Name: "read", Arguments: []byte(`{"path":"a.txt"}`)},
			ai.ToolCall{ID: "2", Name: "read", Arguments: []byte(`{"path":"b.t`)},
		},
		StopReason: ai.StopReasonLength,
	}
	faux := ai.NewFaux(truncated, ai.FauxMessage(ai.TextContent{Text: "好，我重新发"}))
	var rec recorder
	added := agent.RunAgentLoop(context.Background(), prompt("读两个文件"), agent.AgentContext{Tools: []agent.Tool{read}},
		agent.LoopConfig{Stream: faux.Stream}, rec.emit)

	if n := executions.Load(); n != 0 {
		t.Errorf("the read tool ran %d times, want 0", n)
	}
	var got []string
	for _, e := range rec.events {
		switch e := e.(type) {
		case agent.ToolExecutionStart:
			got = append(got, "start("+e.ToolCallID+")")
		case agent.ToolExecutionEnd:
			got = append(got, "end("+e.ToolCallID+")")
		}
	}
	if want := []string{"start(1)", "start(2)", "end(1)", "end(2)"}; !slices.Equal(got, want) {
		t.Errorf("tool events = %v, want %v", got, want)
	}
	const refused = `Tool call "read" was not executed: the response hit the output token limit, so its arguments may be truncated. Re-issue the tool call with complete arguments.`
	want := []ai.ToolResultMessage{
		{ToolCallID: "1", ToolName: "read", Text: refused, IsError: true},
		{ToolCallID: "2", ToolName: "read", Text: refused, IsError: true},
	}
	calls := faux.Calls()
	if len(calls) != 2 {
		t.Fatalf("model was called %d times, want 2: the loop goes on after the refusal", len(calls))
	}
	if got := calls[1].Messages[2:]; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("the second request ends with %#v, want %#v", got, want)
	}
	wantRoles := []ai.Role{ai.RoleUser, ai.RoleAssistant, ai.RoleToolResult, ai.RoleToolResult, ai.RoleAssistant}
	if got := roles(added); !slices.Equal(got, wantRoles) {
		t.Errorf("roles = %v, want %v", got, wantRoles)
	}
}

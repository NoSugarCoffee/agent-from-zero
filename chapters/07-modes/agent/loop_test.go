package agent_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"afz/agent"
	"afz/ai"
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
		Tools:        []agent.Tool{tools.NewRead(dir)},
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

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

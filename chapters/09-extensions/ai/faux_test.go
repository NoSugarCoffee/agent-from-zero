package ai

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func collectEvents(f *Faux, ctx context.Context, req Context) []AssistantEvent {
	return slices.Collect(f.Stream(ctx, req))
}

func TestFauxStreamsTextAsDeltas(t *testing.T) {
	f := NewFaux(FauxMessage(TextContent{Text: "你好，世界"}))
	f.ChunkRunes = 2
	events := collectEvents(f, context.Background(), Context{})

	if len(events) != 5 {
		t.Fatalf("got %d events, want 5: %+v", len(events), events)
	}
	if _, ok := events[0].(EventStart); !ok {
		t.Fatalf("events[0] = %T, want EventStart", events[0])
	}
	for i, want := range []string{"你好", "，世", "界"} {
		d, ok := events[i+1].(EventTextDelta)
		if !ok {
			t.Fatalf("events[%d] = %T, want EventTextDelta", i+1, events[i+1])
		}
		if d.Delta != want || d.ContentIndex != 0 {
			t.Errorf("delta %d = %q at index %d, want %q at index 0", i, d.Delta, d.ContentIndex, want)
		}
	}
	done, ok := events[4].(EventDone)
	if !ok {
		t.Fatalf("events[4] = %T, want EventDone", events[4])
	}
	if done.Message.StopReason != StopReasonStop || done.Message.Text() != "你好，世界" {
		t.Errorf("done = %+v", done.Message)
	}
}

func TestFauxStreamsToolCall(t *testing.T) {
	call := ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"a.txt"}`)}
	f := NewFaux(FauxMessage(TextContent{Text: "我来读"}, call))
	events := collectEvents(f, context.Background(), Context{})

	var args strings.Builder
	var sawStart, sawEnd bool
	for _, event := range events {
		switch e := event.(type) {
		case EventToolCallStart:
			sawStart = true
			if e.ContentIndex != 1 {
				t.Errorf("EventToolCallStart.ContentIndex = %d, want 1", e.ContentIndex)
			}
		case EventToolCallDelta:
			args.WriteString(e.Delta)
		case EventToolCallEnd:
			sawEnd = true
			got := e.ToolCall
			if got.ID != call.ID || got.Name != call.Name || string(got.Arguments) != string(call.Arguments) {
				t.Errorf("EventToolCallEnd.ToolCall = %+v, want %+v", got, call)
			}
		}
	}
	if !sawStart || !sawEnd {
		t.Fatalf("sawStart=%v sawEnd=%v", sawStart, sawEnd)
	}
	if args.String() != `{"path":"a.txt"}` {
		t.Errorf("joined deltas = %q", args.String())
	}
	done, ok := events[len(events)-1].(EventDone)
	if !ok {
		t.Fatalf("last event = %T, want EventDone", events[len(events)-1])
	}
	if done.Message.StopReason != StopReasonToolUse {
		t.Errorf("StopReason = %q, want toolUse", done.Message.StopReason)
	}
}

func TestFauxPartialsAreSnapshots(t *testing.T) {
	f := NewFaux(FauxMessage(TextContent{Text: "abcdefgh"}))
	f.ChunkRunes = 2
	events := collectEvents(f, context.Background(), Context{})

	first, ok := events[1].(EventTextDelta)
	if !ok {
		t.Fatalf("events[1] = %T, want EventTextDelta", events[1])
	}
	if first.Partial.Text() != "ab" {
		t.Errorf("first partial = %q, want %q", first.Partial.Text(), "ab")
	}
}

func TestFauxOneResponsePerCallThenError(t *testing.T) {
	f := NewFaux(FauxMessage(TextContent{Text: "one"}), FauxMessage(TextContent{Text: "two"}))
	for range 2 {
		collectEvents(f, context.Background(), Context{})
	}
	events := collectEvents(f, context.Background(), Context{})

	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	e, ok := events[0].(EventError)
	if !ok {
		t.Fatalf("events[0] = %T, want EventError", events[0])
	}
	if e.Message.StopReason != StopReasonError || e.Message.ErrorMessage != "faux: no scripted response left (call 3)" {
		t.Errorf("message = %+v", e.Message)
	}
}

func TestFauxScriptedErrorResponse(t *testing.T) {
	f := NewFaux(AssistantMessage{StopReason: StopReasonError, ErrorMessage: "boom"})
	events := collectEvents(f, context.Background(), Context{})

	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	e, ok := events[0].(EventError)
	if !ok || e.Message.ErrorMessage != "boom" {
		t.Errorf("events[0] = %+v", events[0])
	}
}

func TestFauxAbortKeepsPartialContent(t *testing.T) {
	f := NewFaux(FauxMessage(TextContent{Text: "你好，世界"}))
	f.ChunkRunes = 2
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var events []AssistantEvent
	for event := range f.Stream(ctx, Context{}) {
		events = append(events, event)
		if _, ok := event.(EventTextDelta); ok {
			cancel()
		}
	}

	last := events[len(events)-1]
	e, ok := last.(EventError)
	if !ok {
		t.Fatalf("last event = %T, want EventError", last)
	}
	if e.Message.StopReason != StopReasonAborted || e.Message.ErrorMessage != "Request aborted" || e.Message.Text() != "你好" {
		t.Errorf("message = %+v", e.Message)
	}
	if len(events) != 3 { // start, one delta, error
		t.Errorf("got %d events, want 3", len(events))
	}
}

func TestFauxCancelledCallDoesNotConsumeScript(t *testing.T) {
	f := NewFaux(FauxMessage(TextContent{Text: "one"}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	events := collectEvents(f, ctx, Context{})
	if e, ok := events[0].(EventError); !ok || e.Message.StopReason != StopReasonAborted {
		t.Fatalf("events[0] = %+v, want an aborted EventError", events[0])
	}
	done, err := Collect(f.Stream(context.Background(), Context{}))
	if err != nil || done.Text() != "one" {
		t.Errorf("after a cancelled call got %+v, %v; want the first response", done, err)
	}
}

func TestFauxCancelledBeatsExhaustedScript(t *testing.T) {
	f := NewFaux()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	got, err := Collect(f.Stream(ctx, Context{}))
	if err != nil || got.StopReason != StopReasonAborted {
		t.Errorf("got %+v, %v; want aborted", got, err)
	}
}

// Review Focus 1: a consumer that stops early must not panic the producer.
func TestFauxEarlyBreakDoesNotPanic(t *testing.T) {
	f := NewFaux(
		FauxMessage(TextContent{Text: "first"}),
		FauxMessage(TextContent{Text: "second"}),
	)
	for range f.Stream(context.Background(), Context{}) {
		break
	}
	got, err := Collect(f.Stream(context.Background(), Context{}))
	if err != nil || got.Text() != "second" {
		t.Errorf("second call got %+v, %v; want the second response", got, err)
	}
}

func TestFauxRecordsCallsAndUsage(t *testing.T) {
	f := NewFaux(FauxMessage(TextContent{Text: "abcdefghijkl"}))
	sent := UserMessage{Text: "abcdefgh"}
	got, err := Collect(f.Stream(context.Background(), Context{SystemPrompt: "abcd", Messages: []Message{sent}}))
	if err != nil {
		t.Fatal(err)
	}

	calls := f.Calls()
	if len(calls) != 1 {
		t.Fatalf("got %d calls, want 1", len(calls))
	}
	if calls[0].Messages[0] != Message(sent) {
		t.Errorf("recorded message = %+v, want %+v", calls[0].Messages[0], sent)
	}
	if got.Usage != (Usage{Input: 3, Output: 3}) {
		t.Errorf("Usage = %+v, want {3 3}", got.Usage)
	}
}

func TestFauxAbortBetweenBlocksHasNoUnseenBlock(t *testing.T) {
	f := NewFaux(FauxMessage(TextContent{Text: "ab"}, TextContent{Text: "cd"}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var last AssistantEvent
	for event := range f.Stream(ctx, Context{}) {
		last = event
		if d, ok := event.(EventTextDelta); ok && d.ContentIndex == 0 {
			cancel()
		}
	}
	e, ok := last.(EventError)
	if !ok {
		t.Fatalf("last event = %T, want EventError", last)
	}
	if len(e.Message.Content) != 1 || e.Message.Text() != "ab" {
		t.Errorf("aborted content = %+v, want only the block the consumer saw", e.Message.Content)
	}
}

func TestFauxEventsDoNotShareArguments(t *testing.T) {
	script := FauxMessage(ToolCall{ID: "c", Name: "read", Arguments: []byte(`{"a":1}`)})
	f := NewFaux(script, script)
	f.ChunkRunes = 3

	var deltaPartial, endPartial, endCall []byte
	var done AssistantMessage
	for event := range f.Stream(context.Background(), Context{}) {
		switch e := event.(type) {
		case EventToolCallDelta:
			if deltaPartial == nil {
				deltaPartial = e.Partial.ToolCalls()[0].Arguments
			}
		case EventToolCallEnd:
			endPartial = e.Partial.ToolCalls()[0].Arguments
			endCall = e.ToolCall.Arguments
		case EventDone:
			done = e.Message
		}
	}
	if string(deltaPartial) != `{"a` {
		t.Errorf("first delta partial arguments = %q, want %q", deltaPartial, `{"a`)
	}
	// A consumer scribbling on what it received must not reach later data.
	for _, b := range [][]byte{deltaPartial, endPartial, endCall, done.ToolCalls()[0].Arguments} {
		for i := range b {
			b[i] = 'X'
		}
	}
	got, err := Collect(f.Stream(context.Background(), Context{}))
	if err != nil || string(got.ToolCalls()[0].Arguments) != `{"a":1}` {
		t.Errorf("replay arguments = %q, %v; want the script unchanged", got.ToolCalls()[0].Arguments, err)
	}
}

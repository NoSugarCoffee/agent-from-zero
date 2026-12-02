package agent

import (
	"context"
	"fmt"
	"slices"

	"afz/ai"
)

// AgentContext is the state a run starts from.
type AgentContext struct {
	SystemPrompt string
	Messages     []AgentMessage
	Tools        []Tool
}

// LoopConfig holds what a run needs besides the conversation.
type LoopConfig struct {
	// Stream calls the model.
	Stream ai.StreamFunc
	// GetSteeringMessages returns and removes the messages to inject before the next model request.
	GetSteeringMessages func() []AgentMessage
	// GetFollowUpMessages returns and removes the messages to run when the agent would otherwise stop.
	GetFollowUpMessages func() []AgentMessage

	// ConvertToLLM turns the transcript into what the model is sent. nil keeps the three message
	// types of package ai and drops everything else.
	ConvertToLLM func(messages []AgentMessage) []ai.Message
	// TransformContext may rewrite the transcript for one request. It runs before ConvertToLLM;
	// the transcript itself is not changed.
	TransformContext func(ctx context.Context, messages []AgentMessage) []AgentMessage
	// BeforeToolCall runs after a call's arguments are validated and before its tool executes.
	BeforeToolCall func(ctx context.Context, call ai.ToolCall) BeforeToolCallResult
	// AfterToolCall receives the result of an executed tool and returns the result to use.
	// It runs on the tool's goroutine, concurrently with the other calls of the same message.
	AfterToolCall func(ctx context.Context, call ai.ToolCall, result ai.ToolResultMessage) ai.ToolResultMessage
}

// BeforeToolCallResult is the verdict of BeforeToolCall.
type BeforeToolCallResult struct {
	Block  bool
	Reason string // what the model is told; "Tool execution was blocked" when empty
}

// EventSink receives every event on the goroutine that called RunAgentLoop, one
// at a time. A sink must not block waiting for a later event: it would be
// waiting on itself.
type EventSink func(AgentEvent)

// RunAgentLoop adds prompts to the conversation and runs until the model stops
// calling tools and both queues are empty. It returns the messages the run
// added, prompts and queued messages included.
//
// Steering messages are taken at the start and after every turn, and go into
// the next turn before its model request. Follow-up messages are taken only
// when the agent would otherwise stop. Each take empties the whole queue.
// A model error or abort ends the run without consulting either queue.
//
// The tool calls of a message that the output limit cut off are not run: each gets an error
// result asking the model to send it again, and the run goes on.
//
// Before every model request, TransformContext (if set) rewrites a copy of the
// conversation and ConvertToLLM turns the result into the request's messages.
//
// The calls of one assistant message run in two phases. Preflight goes through
// the calls one at a time, in call order: abort check, tool lookup, argument
// validation, then BeforeToolCall. A call that fails preflight gets an error
// result and its tool_execution_end at once. Execution then runs every call that
// passed concurrently, each followed by AfterToolCall. ctx is checked again after
// BeforeToolCall returns and right before a tool executes; a call aborted at
// either point gets the error result "Operation aborted". A panic in either tool
// hook becomes an error result; a panic in ConvertToLLM or TransformContext is
// not recovered.
//
// Event order callers can rely on: tool_execution_start events and tool result
// messages follow the order of the calls in the assistant message; every
// tool_execution_start comes before BeforeToolCall is first called; the
// tool_execution_end events of calls that failed preflight come in call order,
// before those of executed calls, which follow completion order.
//
// All events are delivered on the goroutine that called RunAgentLoop, one at a
// time; a panicking sink unwinds through RunAgentLoop to its caller.
//
// The loop waits for every tool call to return, so tools must honour ctx.
func RunAgentLoop(ctx context.Context, prompts []AgentMessage, agentCtx AgentContext,
	cfg LoopConfig, emit EventSink) []AgentMessage {
	// Clone so appends never write into spare capacity of the caller's array.
	conversation := slices.Clone(agentCtx.Messages)
	var added []AgentMessage
	record := func(m AgentMessage) {
		conversation = append(conversation, m)
		added = append(added, m)
	}
	// deliver is for messages that arrive whole: prompts, queued messages, tool results.
	deliver := func(m AgentMessage) {
		emit(MessageStart{Message: m})
		record(m)
		emit(MessageEnd{Message: m})
	}

	emit(AgentStart{})
	emit(TurnStart{})
	for _, p := range prompts {
		deliver(p)
	}

	pending := take(cfg.GetSteeringMessages)
	firstTurn := true
run:
	for {
		hasToolCalls := true
		for hasToolCalls || len(pending) > 0 {
			if !firstTurn {
				emit(TurnStart{})
			}
			firstTurn = false
			for _, m := range pending {
				deliver(m)
			}
			pending = nil

			req := ai.Context{
				SystemPrompt: agentCtx.SystemPrompt,
				Messages:     requestMessages(ctx, conversation, cfg),
				Tools:        Declarations(agentCtx.Tools),
			}
			assistant := streamAssistantResponse(ctx, cfg.Stream, req, emit)
			record(assistant)

			if assistant.StopReason == ai.StopReasonError || assistant.StopReason == ai.StopReasonAborted {
				emit(TurnEnd{Message: assistant})
				break run
			}
			calls := assistant.ToolCalls()
			hasToolCalls = len(calls) > 0
			var results []ai.ToolResultMessage
			if hasToolCalls {
				if assistant.StopReason == ai.StopReasonLength {
					results = refuseToolCalls(calls, emit)
				} else {
					results = executeToolCalls(ctx, agentCtx.Tools, calls, cfg, emit)
				}
				for _, r := range results {
					deliver(r)
				}
			}
			emit(TurnEnd{Message: assistant, ToolResults: results})
			pending = take(cfg.GetSteeringMessages)
		}

		pending = take(cfg.GetFollowUpMessages)
		if len(pending) == 0 {
			break
		}
	}

	emit(AgentEnd{Messages: added})
	return added
}

// take empties a queue through its function; a nil function is an empty queue.
func take(queue func() []AgentMessage) []AgentMessage {
	if queue == nil {
		return nil
	}
	return queue()
}

// streamAssistantResponse requests one model answer and turns its stream into message events.
func streamAssistantResponse(ctx context.Context, stream ai.StreamFunc, req ai.Context, emit EventSink) ai.AssistantMessage {
	var final ai.AssistantMessage
	started := false
	// A stream that fails before ai.EventStart has no partial message, so the
	// final message opens the message itself; start/end events stay paired.
	finish := func(m ai.AssistantMessage) {
		if !started {
			emit(MessageStart{Message: m})
		}
		emit(MessageEnd{Message: m})
		final = m
	}

	for event := range stream(ctx, req) {
		switch e := event.(type) {
		case ai.EventStart:
			started = true
			emit(MessageStart{Message: e.Partial})
		case ai.EventTextDelta:
			emit(MessageUpdate{Message: e.Partial, AssistantEvent: e})
		case ai.EventToolCallStart:
			emit(MessageUpdate{Message: e.Partial, AssistantEvent: e})
		case ai.EventToolCallDelta:
			emit(MessageUpdate{Message: e.Partial, AssistantEvent: e})
		case ai.EventToolCallEnd:
			emit(MessageUpdate{Message: e.Partial, AssistantEvent: e})
		case ai.EventDone:
			finish(e.Message)
		case ai.EventError:
			finish(e.Message)
		}
	}
	return final
}

// requestMessages builds the messages of one model request from the conversation.
func requestMessages(ctx context.Context, conversation []AgentMessage, cfg LoopConfig) []ai.Message {
	if cfg.TransformContext == nil && cfg.ConvertToLLM == nil {
		return keepModelMessages(conversation)
	}
	// The hooks get a copy, so rewriting entries in place cannot reach the transcript.
	messages := slices.Clone(conversation)
	if cfg.TransformContext != nil {
		messages = cfg.TransformContext(ctx, messages)
	}
	if cfg.ConvertToLLM != nil {
		return cfg.ConvertToLLM(messages)
	}
	return keepModelMessages(messages)
}

// keepModelMessages keeps the message types the model layer understands.
func keepModelMessages(messages []AgentMessage) []ai.Message {
	kept := make([]ai.Message, 0, len(messages))
	for _, m := range messages {
		switch m.(type) {
		case ai.UserMessage, ai.AssistantMessage, ai.ToolResultMessage:
			kept = append(kept, m)
		}
	}
	return kept
}

// executeToolCalls preflights the calls in order, runs those that passed concurrently,
// and returns every result in call order.
func executeToolCalls(ctx context.Context, tools []Tool, calls []ai.ToolCall, cfg LoopConfig, emit EventSink) []ai.ToolResultMessage {
	for _, call := range calls {
		emit(ToolExecutionStart{ToolCallID: call.ID, ToolName: call.Name, Args: call.Arguments})
	}

	results := make([]ai.ToolResultMessage, len(calls))
	// Preflight is sequential so BeforeToolCall sees one call at a time in a fixed
	// order, which a hook that asks the user for permission depends on.
	var passed []int
	prepared := make([]Tool, len(calls))
	for i, call := range calls {
		tool, failure, ok := prepareToolCall(ctx, tools, call)
		if ok && cfg.BeforeToolCall != nil {
			failure, ok = runBeforeToolCall(ctx, cfg.BeforeToolCall, call)
			// The hook may have waited for a person who aborted meanwhile; an
			// approval given then must not start a tool that ignores ctx.
			if ok && ctx.Err() != nil {
				failure, ok = abortedResult(call), false
			}
		}
		if !ok {
			results[i] = failure
			emit(ToolExecutionEnd{ToolCallID: call.ID, ToolName: call.Name, Result: failure})
			continue
		}
		prepared[i] = tool
		passed = append(passed, i)
	}

	// Each goroutine writes only its own slot and then reports its index, so
	// this goroutine emits the end events itself, in completion order. The
	// buffer lets every tool finish even if a sink panics and nobody receives.
	done := make(chan int, len(passed))
	for _, i := range passed {
		go func() {
			results[i] = runPreparedCall(ctx, prepared[i], calls[i], cfg.AfterToolCall)
			done <- i
		}()
	}
	for range passed {
		i := <-done
		emit(ToolExecutionEnd{ToolCallID: calls[i].ID, ToolName: calls[i].Name, Result: results[i]})
	}
	return results
}

// refuseToolCalls answers every call of a message the output limit cut off with an error result,
// without running any. Here a cut JSON object fails validation, but a client that repairs partial JSON
// (pi's does) would hand a write half a file, and the calls before the cut were planned together with it.
// The model sees why and sends them all again.
func refuseToolCalls(calls []ai.ToolCall, emit EventSink) []ai.ToolResultMessage {
	results := make([]ai.ToolResultMessage, len(calls))
	for _, call := range calls {
		emit(ToolExecutionStart{ToolCallID: call.ID, ToolName: call.Name, Args: call.Arguments})
	}
	for i, call := range calls {
		results[i] = errorResult(call, `Tool call "`+call.Name+`" was not executed: the response hit the output token limit, so its arguments may be truncated. Re-issue the tool call with complete arguments.`)
		emit(ToolExecutionEnd{ToolCallID: call.ID, ToolName: call.Name, Result: results[i]})
	}
	return results
}

// runPreparedCall executes a call that passed preflight and lets AfterToolCall replace its result.
func runPreparedCall(ctx context.Context, tool Tool, call ai.ToolCall,
	afterToolCall func(context.Context, ai.ToolCall, ai.ToolResultMessage) ai.ToolResultMessage) ai.ToolResultMessage {
	// An abort during the preflight of later calls must still stop this one: the tool may ignore ctx.
	if ctx.Err() != nil {
		return abortedResult(call)
	}
	result := executeToolCall(ctx, tool, call)
	if afterToolCall != nil {
		result = runAfterToolCall(ctx, afterToolCall, call, result)
	}
	return result
}

// runBeforeToolCall asks the hook about call. When the call must not run, ok is false
// and failure is the error result to report instead.
func runBeforeToolCall(ctx context.Context, hook func(context.Context, ai.ToolCall) BeforeToolCallResult,
	call ai.ToolCall) (failure ai.ToolResultMessage, ok bool) {
	// A broken hook must not take the agent down; the call fails like any other.
	defer func() {
		if r := recover(); r != nil {
			failure, ok = errorResult(call, fmt.Sprintf("beforeToolCall hook failed: %v", r)), false
		}
	}()
	verdict := hook(ctx, call)
	if !verdict.Block {
		return ai.ToolResultMessage{}, true
	}
	reason := verdict.Reason
	if reason == "" {
		reason = "Tool execution was blocked"
	}
	return errorResult(call, reason), false
}

// runAfterToolCall lets the hook replace result.
func runAfterToolCall(ctx context.Context,
	hook func(context.Context, ai.ToolCall, ai.ToolResultMessage) ai.ToolResultMessage,
	call ai.ToolCall, result ai.ToolResultMessage) (replaced ai.ToolResultMessage) {
	defer func() {
		if r := recover(); r != nil {
			replaced = errorResult(call, fmt.Sprintf("afterToolCall hook failed: %v", r))
		}
	}()
	replaced = hook(ctx, call, result)
	// The result must still answer this call, or the model could not match it to its request.
	replaced.ToolCallID, replaced.ToolName = call.ID, call.Name
	return replaced
}

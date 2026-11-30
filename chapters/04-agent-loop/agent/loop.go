package agent

import (
	"context"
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
}

// EventSink receives every event on the goroutine that called RunAgentLoop, one
// at a time. A sink must not block waiting for a later event: it would be
// waiting on itself.
type EventSink func(AgentEvent)

// RunAgentLoop adds prompts to the conversation and runs until the model stops calling tools.
// It returns the messages the run added, prompts included.
//
// Event order callers can rely on: tool_execution_start events and tool result
// messages follow the order of the calls in the assistant message;
// tool_execution_end events follow completion order.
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

	emit(AgentStart{})
	emit(TurnStart{})
	for _, p := range prompts {
		emit(MessageStart{Message: p})
		record(p)
		emit(MessageEnd{Message: p})
	}

	for {
		req := ai.Context{
			SystemPrompt: agentCtx.SystemPrompt,
			Messages:     conversation,
			Tools:        Declarations(agentCtx.Tools),
		}
		assistant := streamAssistantResponse(ctx, cfg.Stream, req, emit)
		record(assistant)

		if assistant.StopReason == ai.StopReasonError || assistant.StopReason == ai.StopReasonAborted {
			emit(TurnEnd{Message: assistant})
			break
		}
		calls := assistant.ToolCalls()
		if len(calls) == 0 {
			emit(TurnEnd{Message: assistant})
			break
		}

		results := executeToolCalls(ctx, agentCtx.Tools, calls, emit)
		for _, r := range results {
			emit(MessageStart{Message: r})
			record(r)
			emit(MessageEnd{Message: r})
		}
		emit(TurnEnd{Message: assistant, ToolResults: results})
		emit(TurnStart{})
	}

	emit(AgentEnd{Messages: added})
	return added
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

// executeToolCalls runs the calls concurrently and returns their results in call order.
func executeToolCalls(ctx context.Context, tools []Tool, calls []ai.ToolCall, emit EventSink) []ai.ToolResultMessage {
	for _, call := range calls {
		emit(ToolExecutionStart{ToolCallID: call.ID, ToolName: call.Name, Args: call.Arguments})
	}

	// Each goroutine writes only its own slot and then reports its index, so
	// this goroutine emits the end events itself, in completion order. The
	// buffer lets every tool finish even if a sink panics and nobody receives.
	results := make([]ai.ToolResultMessage, len(calls))
	done := make(chan int, len(calls))
	for i, call := range calls {
		go func() {
			results[i] = RunToolCall(ctx, tools, call)
			done <- i
		}()
	}
	for range calls {
		i := <-done
		emit(ToolExecutionEnd{ToolCallID: calls[i].ID, ToolName: calls[i].Name, Result: results[i]})
	}
	return results
}

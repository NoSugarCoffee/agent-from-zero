package agent

import (
	"encoding/json"

	"afz/ai"
)

// AgentMessage is anything a transcript holds.
type AgentMessage = ai.Message

// AgentEvent is one of the nine types below. Type returns pi's event name.
type AgentEvent interface {
	Type() string
	isAgentEvent()
}

// AgentStart is "agent_start": the run begins.
type AgentStart struct{}

// AgentEnd is "agent_end"; Messages are the messages this run added.
type AgentEnd struct{ Messages []AgentMessage }

// TurnStart is "turn_start": one model request and its tool calls begin.
type TurnStart struct{}

// TurnEnd is "turn_end": the assistant message of the turn and the tool results it led to.
type TurnEnd struct {
	Message     ai.AssistantMessage
	ToolResults []ai.ToolResultMessage
}

// MessageStart is "message_start": a message begins.
type MessageStart struct{ Message AgentMessage }

// MessageUpdate is "message_update": the assistant message grew; Message is the partial so far.
type MessageUpdate struct {
	Message        ai.AssistantMessage
	AssistantEvent ai.AssistantEvent
}

// MessageEnd is "message_end": a message is complete.
type MessageEnd struct{ Message AgentMessage }

// ToolExecutionStart is "tool_execution_start": a tool call begins.
type ToolExecutionStart struct {
	ToolCallID string
	ToolName   string
	Args       json.RawMessage
}

// ToolExecutionEnd is "tool_execution_end": a tool call finished, successfully or not.
type ToolExecutionEnd struct {
	ToolCallID string
	ToolName   string
	Result     ai.ToolResultMessage
}

func (AgentStart) Type() string         { return "agent_start" }
func (AgentEnd) Type() string           { return "agent_end" }
func (TurnStart) Type() string          { return "turn_start" }
func (TurnEnd) Type() string            { return "turn_end" }
func (MessageStart) Type() string       { return "message_start" }
func (MessageUpdate) Type() string      { return "message_update" }
func (MessageEnd) Type() string         { return "message_end" }
func (ToolExecutionStart) Type() string { return "tool_execution_start" }
func (ToolExecutionEnd) Type() string   { return "tool_execution_end" }

func (AgentStart) isAgentEvent()         {}
func (AgentEnd) isAgentEvent()           {}
func (TurnStart) isAgentEvent()          {}
func (TurnEnd) isAgentEvent()            {}
func (MessageStart) isAgentEvent()       {}
func (MessageUpdate) isAgentEvent()      {}
func (MessageEnd) isAgentEvent()         {}
func (ToolExecutionStart) isAgentEvent() {}
func (ToolExecutionEnd) isAgentEvent()   {}

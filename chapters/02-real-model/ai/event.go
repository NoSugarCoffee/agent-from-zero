package ai

// AssistantEvent is one of the seven event types below. Every Partial is the
// message as built so far, and is safe to keep.
type AssistantEvent interface{ isAssistantEvent() }

type EventStart struct{ Partial AssistantMessage }

type EventTextDelta struct {
	ContentIndex int
	Delta        string
	Partial      AssistantMessage
}

type EventToolCallStart struct {
	ContentIndex int
	Partial      AssistantMessage
}

type EventToolCallDelta struct {
	ContentIndex int
	Delta        string // a fragment of the arguments JSON
	Partial      AssistantMessage
}

type EventToolCallEnd struct {
	ContentIndex int
	ToolCall     ToolCall
	Partial      AssistantMessage
}

type EventDone struct{ Message AssistantMessage }

type EventError struct{ Message AssistantMessage } // StopReason is error or aborted

func (EventStart) isAssistantEvent()         {}
func (EventTextDelta) isAssistantEvent()     {}
func (EventToolCallStart) isAssistantEvent() {}
func (EventToolCallDelta) isAssistantEvent() {}
func (EventToolCallEnd) isAssistantEvent()   {}
func (EventDone) isAssistantEvent()          {}
func (EventError) isAssistantEvent()         {}

package agent

import (
	"context"
	"errors"
	"slices"
	"sync"

	"afz/ai"
)

// ErrBusy is returned by Prompt while a run is active.
var ErrBusy = errors.New("agent is already processing a prompt; use Steer or FollowUp to queue a message, or wait for the run to finish")

// ErrNothingQueued is returned by Continue when both queues are empty.
var ErrNothingQueued = errors.New("nothing to continue from: the steering and follow-up queues are empty")

// ErrNothingToRetry is returned by Retry when the transcript does not end in a failed assistant message.
var ErrNothingToRetry = errors.New("nothing to retry: the last message is not a failed assistant message")

// AgentOptions configures NewAgent.
type AgentOptions struct {
	SystemPrompt string
	Tools        []Tool
	Messages     []AgentMessage // an earlier conversation to continue from
	Stream       ai.StreamFunc

	// The four hooks of LoopConfig, passed to every run; each may be nil.
	ConvertToLLM     func(messages []AgentMessage) []ai.Message
	TransformContext func(ctx context.Context, messages []AgentMessage) []AgentMessage
	BeforeToolCall   func(ctx context.Context, call ai.ToolCall) BeforeToolCallResult
	AfterToolCall    func(ctx context.Context, call ai.ToolCall, result ai.ToolResultMessage) ai.ToolResultMessage
}

// Agent owns one conversation and runs the loop on it.
//
// Listeners are called without mu held, so a listener may call any method of
// the Agent, including its own unsubscribe function.
type Agent struct {
	systemPrompt string
	tools        []Tool
	stream       ai.StreamFunc

	convertToLLM     func(messages []AgentMessage) []ai.Message
	transformContext func(ctx context.Context, messages []AgentMessage) []AgentMessage
	beforeToolCall   func(ctx context.Context, call ai.ToolCall) BeforeToolCallResult
	afterToolCall    func(ctx context.Context, call ai.ToolCall, result ai.ToolResultMessage) ai.ToolResultMessage

	mu        sync.Mutex
	messages  []AgentMessage
	steering  []AgentMessage
	followUp  []AgentMessage
	listeners []*subscription
	// cancel stops the run in flight; it is non-nil exactly while a run is active.
	cancel context.CancelFunc
}

// subscription boxes a listener so its pointer can identify it for unsubscribe; funcs are not comparable.
type subscription struct{ listener func(AgentEvent) }

// NewAgent returns an idle Agent holding opts.Messages as its transcript.
func NewAgent(opts AgentOptions) *Agent {
	return &Agent{
		systemPrompt: opts.SystemPrompt,
		tools:        opts.Tools,
		stream:       opts.Stream,

		convertToLLM:     opts.ConvertToLLM,
		transformContext: opts.TransformContext,
		beforeToolCall:   opts.BeforeToolCall,
		afterToolCall:    opts.AfterToolCall,

		// Clone so the caller's slice and the transcript never share an array.
		messages: slices.Clone(opts.Messages),
	}
}

// Prompt adds messages and blocks until the run ends. How the run ended is in the transcript.
func (a *Agent) Prompt(ctx context.Context, messages ...AgentMessage) error {
	return a.run(ctx, func() ([]AgentMessage, error) { return messages, nil })
}

// Continue starts a run from the queued messages: the steering queue if it holds any, otherwise the
// follow-up queue. It blocks like Prompt and returns ErrBusy while a run is active.
func (a *Agent) Continue(ctx context.Context) error {
	return a.run(ctx, a.takeQueuedLocked)
}

// Retry runs the loop again on the current transcript without new messages. The failed assistant
// message stays in the transcript; the model layer leaves it out of the request.
//
// Only an error counts as failed: an aborted answer is one the user stopped.
func (a *Agent) Retry(ctx context.Context) error {
	return a.run(ctx, func() ([]AgentMessage, error) {
		if len(a.messages) == 0 {
			return nil, ErrNothingToRetry
		}
		last, ok := a.messages[len(a.messages)-1].(ai.AssistantMessage)
		if !ok || last.StopReason != ai.StopReasonError {
			return nil, ErrNothingToRetry
		}
		return nil, nil
	})
}

// HasQueuedMessages reports whether a steering or follow-up message is waiting.
func (a *Agent) HasQueuedMessages() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.steering) > 0 || len(a.followUp) > 0
}

// takeQueuedLocked empties the queue Continue starts from. a.mu must be held.
// Only one queue is taken: the follow-ups stay queued for the loop, which
// delivers them when the run would otherwise stop, as during any other run.
func (a *Agent) takeQueuedLocked() ([]AgentMessage, error) {
	queue := &a.steering
	if len(*queue) == 0 {
		queue = &a.followUp
	}
	if len(*queue) == 0 {
		return nil, ErrNothingQueued
	}
	taken := *queue
	*queue = nil
	return taken, nil
}

// run starts a run with the prompts that takePrompts returns and blocks until it ends.
// takePrompts is called with a.mu held, so taking from a queue and starting the run
// are one step: nothing can start in between or see the queue half taken.
func (a *Agent) run(ctx context.Context, takePrompts func() ([]AgentMessage, error)) error {
	a.mu.Lock()
	if a.cancel != nil {
		a.mu.Unlock()
		return ErrBusy
	}
	messages, err := takePrompts()
	if err != nil {
		a.mu.Unlock()
		return err
	}
	runCtx, cancel := context.WithCancel(ctx)
	a.cancel = cancel
	// handle appends to a.messages while the loop runs, so the loop gets its own copy.
	agentCtx := AgentContext{SystemPrompt: a.systemPrompt, Messages: slices.Clone(a.messages), Tools: a.tools}
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		a.cancel = nil
		a.mu.Unlock()
		cancel()
	}()

	cfg := LoopConfig{
		Stream:              a.stream,
		GetSteeringMessages: func() []AgentMessage { return a.drain(&a.steering) },
		GetFollowUpMessages: func() []AgentMessage { return a.drain(&a.followUp) },
		ConvertToLLM:        a.convertToLLM,
		TransformContext:    a.transformContext,
		BeforeToolCall:      a.beforeToolCall,
		AfterToolCall:       a.afterToolCall,
	}
	RunAgentLoop(runCtx, messages, agentCtx, cfg, a.handle)
	return nil
}

// Steer queues a message for delivery after the current turn.
func (a *Agent) Steer(message AgentMessage) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.steering = append(a.steering, message)
}

// FollowUp queues a message for delivery when the agent would otherwise stop.
func (a *Agent) FollowUp(message AgentMessage) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.followUp = append(a.followUp, message)
}

// Abort cancels the active run. It does nothing when idle.
func (a *Agent) Abort() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
}

// Subscribe registers a listener and returns a function that removes it.
func (a *Agent) Subscribe(listener func(AgentEvent)) (unsubscribe func()) {
	sub := &subscription{listener: listener}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.listeners = append(a.listeners, sub)
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.listeners = slices.DeleteFunc(a.listeners, func(s *subscription) bool { return s == sub })
	}
}

// Messages returns a copy of the transcript.
func (a *Agent) Messages() []AgentMessage {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.messages)
}

// SetMessages replaces the transcript. It returns ErrBusy while a run is active.
func (a *Agent) SetMessages(messages []AgentMessage) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	// A run appends to the transcript it started with; swapping it mid-run would
	// mix the new conversation with the end of the old one.
	if a.cancel != nil {
		return ErrBusy
	}
	a.messages = slices.Clone(messages)
	return nil
}

// AppendMessage adds a message to the transcript without running the model. It returns ErrBusy while a run is active.
func (a *Agent) AppendMessage(message AgentMessage) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	// A run appends to the transcript too; a message slipped in mid-run would
	// land between a tool call and its result.
	if a.cancel != nil {
		return ErrBusy
	}
	a.messages = append(a.messages, message)
	return nil
}

// IsStreaming reports whether a run is active.
func (a *Agent) IsStreaming() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cancel != nil
}

// drain empties one of the queues and returns what it held.
func (a *Agent) drain(queue *[]AgentMessage) []AgentMessage {
	a.mu.Lock()
	defer a.mu.Unlock()
	taken := *queue
	*queue = nil
	return taken
}

// handle is the loop's event sink. It records finished messages before any
// listener runs, so a listener calling Messages sees the message it is told about.
func (a *Agent) handle(e AgentEvent) {
	a.mu.Lock()
	if end, ok := e.(MessageEnd); ok {
		a.messages = append(a.messages, end.Message)
	}
	// Call a snapshot after unlocking: a listener may re-enter the Agent, and
	// subscribing or unsubscribing during delivery must not disturb this loop.
	listeners := slices.Clone(a.listeners)
	a.mu.Unlock()

	for _, sub := range listeners {
		sub.listener(e)
	}
}

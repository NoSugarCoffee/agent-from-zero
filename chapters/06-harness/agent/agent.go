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

// AgentOptions configures NewAgent.
type AgentOptions struct {
	SystemPrompt string
	Tools        []Tool
	Messages     []AgentMessage // an earlier conversation to continue from
	Stream       ai.StreamFunc
}

// Agent owns one conversation and runs the loop on it.
//
// Listeners are called without mu held, so a listener may call any method of
// the Agent, including its own unsubscribe function.
type Agent struct {
	systemPrompt string
	tools        []Tool
	stream       ai.StreamFunc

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
		// Clone so the caller's slice and the transcript never share an array.
		messages: slices.Clone(opts.Messages),
	}
}

// Prompt adds messages and blocks until the run ends. How the run ended is in the transcript.
func (a *Agent) Prompt(ctx context.Context, messages ...AgentMessage) error {
	a.mu.Lock()
	if a.cancel != nil {
		a.mu.Unlock()
		return ErrBusy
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

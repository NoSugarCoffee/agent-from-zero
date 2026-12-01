package harness

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"afz/agent"
	"afz/ai"
)

// SessionOptions configures CreateAgentSession.
type SessionOptions struct {
	Cwd            string // where the search for AGENTS.md starts; a relative path is made absolute
	Stream         ai.StreamFunc
	Tools          []agent.Tool
	ContextCeiling string // passed to LoadContextFiles
}

// AgentSession is the harness around one Agent. Every interface talks to this object.
type AgentSession struct {
	agent        *agent.Agent
	systemPrompt string
}

// CreateAgentSession loads the context files, builds the system prompt and creates the Agent.
func CreateAgentSession(opts SessionOptions) (*AgentSession, error) {
	if opts.Cwd == "" {
		return nil, errors.New("harness: SessionOptions.Cwd is empty; set it to the directory the agent works in")
	}
	// The model is told the cwd in the system prompt; a relative path would tell it nothing.
	cwd, err := filepath.Abs(opts.Cwd)
	if err != nil {
		return nil, fmt.Errorf("harness: resolve SessionOptions.Cwd: %w", err)
	}
	info, err := os.Stat(cwd)
	if err != nil {
		return nil, fmt.Errorf("harness: SessionOptions.Cwd: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("harness: SessionOptions.Cwd %s is not a directory; set it to the directory the agent works in", cwd)
	}
	if opts.Stream == nil {
		return nil, errors.New("harness: SessionOptions.Stream is nil; pass the model's StreamFunc")
	}

	files, err := LoadContextFiles(cwd, opts.ContextCeiling)
	if err != nil {
		return nil, err
	}
	systemPrompt := BuildSystemPrompt(PromptOptions{Tools: opts.Tools, ContextFiles: files, Cwd: cwd})
	return &AgentSession{
		agent: agent.NewAgent(agent.AgentOptions{
			SystemPrompt: systemPrompt,
			Tools:        opts.Tools,
			Messages:     nil,
			Stream:       opts.Stream,
		}),
		systemPrompt: systemPrompt,
	}, nil
}

// Prompt sends text as a user message and blocks until the run ends. How the run ended is in Messages.
func (s *AgentSession) Prompt(ctx context.Context, text string) error {
	return s.agent.Prompt(ctx, ai.UserMessage{Text: text})
}

// Steer queues text for delivery after the current turn.
func (s *AgentSession) Steer(text string) { s.agent.Steer(ai.UserMessage{Text: text}) }

// FollowUp queues text for delivery when the agent would otherwise stop.
func (s *AgentSession) FollowUp(text string) { s.agent.FollowUp(ai.UserMessage{Text: text}) }

// Abort cancels the active run. It does nothing when idle.
func (s *AgentSession) Abort() { s.agent.Abort() }

// Subscribe registers a listener for the Agent's events and returns a function that removes it.
func (s *AgentSession) Subscribe(listener func(agent.AgentEvent)) (unsubscribe func()) {
	return s.agent.Subscribe(listener)
}

// Messages returns a copy of the transcript.
func (s *AgentSession) Messages() []agent.AgentMessage { return s.agent.Messages() }

// IsStreaming reports whether a run is active.
func (s *AgentSession) IsStreaming() bool { return s.agent.IsStreaming() }

// SystemPrompt returns the system prompt every request of this session carries.
func (s *AgentSession) SystemPrompt() string { return s.systemPrompt }

// HasQueuedMessages reports whether a steering or follow-up message is waiting.
func (s *AgentSession) HasQueuedMessages() bool { return s.agent.HasQueuedMessages() }

// Continue starts a run from the queued messages and blocks until it ends; see agent.Agent.Continue.
func (s *AgentSession) Continue(ctx context.Context) error { return s.agent.Continue(ctx) }

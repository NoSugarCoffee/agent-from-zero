package harness

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"afz/agent"
	"afz/ai"
)

// SessionOptions configures CreateAgentSession.
type SessionOptions struct {
	Cwd            string // where the search for AGENTS.md starts; a relative path is made absolute
	Stream         ai.StreamFunc
	Tools          []agent.Tool
	ContextCeiling string          // passed to LoadContextFiles
	Session        *SessionManager // required; InMemorySession() when nothing should be saved
}

// AgentSession is the harness around one Agent. Every interface talks to this object.
type AgentSession struct {
	agent        *agent.Agent
	systemPrompt string
	session      *SessionManager

	saveMu sync.Mutex
	// saveErr is the first failed save of the run in flight; the call that ran it takes it.
	saveErr error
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
	if opts.Session == nil {
		return nil, errors.New("harness: SessionOptions.Session is nil; pass OpenSession(path), or InMemorySession() when nothing should be saved")
	}

	files, err := LoadContextFiles(cwd, opts.ContextCeiling)
	if err != nil {
		return nil, err
	}
	systemPrompt := BuildSystemPrompt(PromptOptions{Tools: opts.Tools, ContextFiles: files, Cwd: cwd})
	if err := answerOpenCalls(opts.Session); err != nil {
		return nil, err
	}
	s := &AgentSession{
		agent: agent.NewAgent(agent.AgentOptions{
			SystemPrompt: systemPrompt,
			Tools:        opts.Tools,
			Messages:     opts.Session.BuildContext(),
			Stream:       opts.Stream,
		}),
		systemPrompt: systemPrompt,
		session:      opts.Session,
	}
	// Subscribed before anyone else can, so every other listener sees a
	// message_end whose line is already in the file.
	s.agent.Subscribe(s.save)
	return s, nil
}

// unfinishedToolText is the result recorded for a tool call that a session file
// left without one, for example because the process was killed while the tool ran.
const unfinishedToolText = "No result: the session ended before this tool finished."

// answerOpenCalls appends an error result for every tool call on the path to the
// leaf that has none. A model rejects a request with an unanswered call, so
// without this every later prompt of the session would fail.
func answerOpenCalls(m *SessionManager) error {
	for _, call := range m.openCallsAtLeaf() {
		result := ai.ToolResultMessage{ToolCallID: call.ID, ToolName: call.Name, Text: unfinishedToolText, IsError: true}
		if _, err := m.AppendMessage(result); err != nil {
			return fmt.Errorf("harness: answer the unfinished tool call %s (%s) of the session: %w", call.ID, call.Name, err)
		}
	}
	return nil
}

// save appends every finished message to the session. On the first failure it
// aborts the run: going on would show the user answers that are not saved.
func (s *AgentSession) save(e agent.AgentEvent) {
	end, ok := e.(agent.MessageEnd)
	if !ok {
		return
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	// The rest of this run would hang under the entry before the lost one, a
	// conversation that never happened.
	if s.saveErr != nil {
		return
	}
	if _, err := s.session.AppendMessage(end.Message); err != nil {
		s.saveErr = err
		s.agent.Abort()
	}
}

// finishRun turns the result of a run into the result of Prompt or Continue.
func (s *AgentSession) finishRun(err error) error {
	// An error here (ErrBusy, ErrNothingQueued) means this call started no run,
	// so a save error belongs to the run that another call is waiting for.
	if err != nil {
		return err
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	saveErr := s.saveErr
	s.saveErr = nil
	if saveErr == nil {
		return nil
	}
	// The transcript holds messages the file lacks. Back to what the file holds,
	// or the next run would be saved after a conversation the model never saw.
	// It fails only if another goroutine started a run since this one ended.
	if err := s.agent.SetMessages(s.session.BuildContext()); err != nil {
		return fmt.Errorf("save session: %w; the transcript could not be reset to the saved messages: %v", saveErr, err)
	}
	return fmt.Errorf("save session: %w", saveErr)
}

// Prompt sends text as a user message and blocks until the run ends. How the run ended is in
// Messages; an error means the run could not start or its messages could not be saved.
func (s *AgentSession) Prompt(ctx context.Context, text string) error {
	return s.finishRun(s.agent.Prompt(ctx, ai.UserMessage{Text: text}))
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
func (s *AgentSession) Continue(ctx context.Context) error {
	return s.finishRun(s.agent.Continue(ctx))
}

// Branch moves the session to an earlier entry and resets the Agent's transcript to that path.
// It returns agent.ErrBusy while a run is active.
func (s *AgentSession) Branch(entryID string) error {
	if s.agent.IsStreaming() {
		return agent.ErrBusy
	}
	messages, err := s.session.contextAt(entryID)
	if err != nil {
		return err
	}
	// Held so a run started from another goroutine cannot save its first message between the
	// two steps below, which would put it in the transcript of one path and under the leaf of the other.
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	// The transcript first: SetMessages refuses while a run is active, and the
	// leaf must then stay where that run appends.
	if err := s.agent.SetMessages(messages); err != nil {
		return err
	}
	s.session.setLeaf(entryID)
	return nil
}

// SessionManager returns the session tree this AgentSession appends to.
func (s *AgentSession) SessionManager() *SessionManager { return s.session }

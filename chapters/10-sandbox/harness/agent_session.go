package harness

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"afz/agent"
	"afz/ai"
	"afz/env"
	"afz/tools"
)

// SessionOptions configures CreateAgentSession.
type SessionOptions struct {
	Cwd            string // where the search for AGENTS.md starts; a relative path is made absolute
	Stream         ai.StreamFunc
	Tools          []agent.Tool
	ContextCeiling string           // passed to LoadContextFiles
	Session        *SessionManager  // required; InMemorySession() when nothing should be saved
	Extensions     []Extension      // called in this order
	Env            env.ExecutionEnv // required; RunBash executes here and the prompt's <cwd> is Env.Cwd()
}

// AgentSession is the harness around one Agent. Every interface talks to this object.
type AgentSession struct {
	agent        *agent.Agent
	systemPrompt string
	session      *SessionManager
	cwd          string
	env          env.ExecutionEnv
	extensions   registered

	// saveMu orders every append to the session file, so the file holds the
	// messages in the order of the transcript.
	saveMu sync.Mutex
	// saveErr is the first failed save of the run in flight; the call that ran it takes it.
	saveErr error

	// uiMu guards ui: a mode binds it while handlers read it on the run's goroutine.
	uiMu sync.Mutex
	ui   UI // nil until BindUI
}

// CreateAgentSession loads the extensions and the context files, builds the system prompt and creates the Agent.
func CreateAgentSession(opts SessionOptions) (*AgentSession, error) {
	if opts.Cwd == "" {
		return nil, errors.New("harness: SessionOptions.Cwd is empty; set it to the directory the agent works in")
	}
	// Extensions are told the cwd; a relative path would tell them nothing.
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
	if opts.Env == nil {
		return nil, errors.New("harness: SessionOptions.Env is nil; pass env.NewLocal(cwd) or another execution environment")
	}

	extensions, err := loadExtensions(opts.Tools, opts.Extensions)
	if err != nil {
		return nil, err
	}
	files, err := LoadContextFiles(cwd, opts.ContextCeiling)
	if err != nil {
		return nil, err
	}
	// The model works through Env, so it is told Env's directory, which may not exist on this machine.
	systemPrompt := BuildSystemPrompt(PromptOptions{Tools: extensions.tools, ContextFiles: files, Cwd: opts.Env.Cwd()})
	if err := answerOpenCalls(opts.Session); err != nil {
		return nil, err
	}
	s := &AgentSession{
		systemPrompt: systemPrompt,
		session:      opts.Session,
		cwd:          cwd,
		env:          opts.Env,
		extensions:   extensions,
	}
	s.agent = agent.NewAgent(agent.AgentOptions{
		SystemPrompt:     systemPrompt,
		Tools:            extensions.tools,
		Messages:         opts.Session.BuildContext(),
		Stream:           opts.Stream,
		ConvertToLLM:     ConvertToLLM,
		TransformContext: s.transformContext,
		BeforeToolCall:   s.beforeToolCall,
		AfterToolCall:    s.afterToolCall,
	})
	// Subscribed before anyone else can, so every other listener sees a
	// message_end whose line is already in the file.
	s.agent.Subscribe(s.save)
	for _, handler := range extensions.onEvent {
		s.agent.Subscribe(s.eventListener(handler))
	}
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
//
// Text that names a registered command, "/name rest of the line", runs that command
// instead, with the rest trimmed as its arguments, and returns the command's error.
func (s *AgentSession) Prompt(ctx context.Context, text string) error {
	if command, args, ok := s.findCommand(text); ok {
		return s.runCommand(ctx, command, args)
	}
	return s.finishRun(s.agent.Prompt(ctx, ai.UserMessage{Text: text}))
}

// findCommand returns the command text names; ok is false for any other text,
// which then goes to the model as it is.
func (s *AgentSession) findCommand(text string) (command Command, args string, ok bool) {
	rest, isCommand := strings.CutPrefix(text, "/")
	if !isCommand {
		return Command{}, "", false
	}
	name, args, _ := strings.Cut(rest, " ")
	for _, command := range s.extensions.commands {
		if command.Name == name {
			return command, strings.TrimSpace(args), true
		}
	}
	return Command{}, "", false
}

// runCommand runs command and turns a panic into an error, as the loop does for a tool hook:
// a broken extension must not end the program.
func (s *AgentSession) runCommand(ctx context.Context, command Command, args string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("command /%s panicked: %v", command.Name, r)
		}
	}()
	return command.Run(ctx, args, s.extensionContext())
}

// RunBash runs a shell command for the user, outside any model turn, and records it in the transcript
// and the session file. It returns agent.ErrBusy while a run is active.
//
// A command that the env could not start, or that ctx aborted, is not recorded. In
// every case where the command ran, the returned message holds what it printed.
// That includes ErrBusy from a run that started while the command ran: the
// command has run, but it is not recorded.
func (s *AgentSession) RunBash(ctx context.Context, command string) (BashExecutionMessage, error) {
	// Checked first so a command typed during a run never runs; AppendMessage
	// below checks again for a run that started while the command ran.
	if s.agent.IsStreaming() {
		return BashExecutionMessage{}, agent.ErrBusy
	}
	result, err := s.env.Exec(ctx, command, 0)
	message := BashExecutionMessage{
		Command:  command,
		Output:   tools.TruncateTail(result.Output, tools.MaxLines, tools.MaxBytes).Text,
		ExitCode: result.ExitCode,
	}
	switch {
	// Checked before err: an abort that comes before the command has started is an error from Exec.
	case ctx.Err() != nil:
		return message, fmt.Errorf("harness: command %q aborted: %w", command, ctx.Err())
	case err != nil:
		return BashExecutionMessage{}, fmt.Errorf("harness: run %q: %w", command, err)
	}

	// Held across both appends: a run starting in between saves its first
	// message only after this one, the order in which the transcript holds them.
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := s.agent.AppendMessage(message); err != nil {
		return message, err
	}
	if _, err := s.session.AppendMessage(message); err != nil {
		if resetErr := s.agent.SetMessages(s.session.BuildContext()); resetErr != nil {
			return message, fmt.Errorf("save session: %w; the transcript could not be reset to the saved messages: %v", err, resetErr)
		}
		return message, fmt.Errorf("save session: %w", err)
	}
	return message, nil
}

// BindUI gives the session the UI of the mode that drives it. BindUI(nil) unbinds it:
// handlers then see HasUI false and a UI that does nothing and answers every Confirm with false.
func (s *AgentSession) BindUI(ui UI) {
	s.uiMu.Lock()
	defer s.uiMu.Unlock()
	s.ui = ui
}

// Commands lists the registered slash commands in registration order.
func (s *AgentSession) Commands() []Command { return slices.Clone(s.extensions.commands) }

// extensionContext is what a handler is told right now; a mode may bind its UI at any time.
func (s *AgentSession) extensionContext() ExtensionContext {
	s.uiMu.Lock()
	defer s.uiMu.Unlock()
	if s.ui == nil {
		return ExtensionContext{UI: noUI{}, HasUI: false, Cwd: s.cwd}
	}
	return ExtensionContext{UI: s.ui, HasUI: true, Cwd: s.cwd}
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
	// Held so RunBash cannot record its command between the two steps below, which would
	// put it in the transcript of one path and under the leaf of the other.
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

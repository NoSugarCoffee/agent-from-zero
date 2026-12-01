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
	"unicode"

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
	Compaction     CompactionSettings
	Retry          RetrySettings
	Skills         []Skill          // listed in the system prompt and run with /skill:name; see LoadSkills
	Templates      []PromptTemplate // run with /name; see LoadPromptTemplates
}

// AgentSession is the harness around one Agent. Every interface talks to this object.
type AgentSession struct {
	agent        *agent.Agent
	systemPrompt string
	session      *SessionManager
	cwd          string
	env          env.ExecutionEnv
	extensions   registered
	stream       ai.StreamFunc
	compaction   CompactionSettings
	retry        RetrySettings
	skills       []Skill
	templates    []PromptTemplate
	// promptTokens estimates the system prompt, which every request carries but no message holds.
	promptTokens int

	// saveMu orders every append to the session file, so the file holds the
	// messages in the order of the transcript.
	saveMu sync.Mutex
	// saveErr is the first failed save of the run in flight; the call that ran it takes it.
	saveErr error

	// uiMu guards ui: a mode binds it while handlers read it on the run's goroutine.
	uiMu sync.Mutex
	ui   UI // nil until BindUI

	// listenersMu guards listeners, the subscribers that also get the session's own
	// events; the Agent knows only its own listeners and events.
	listenersMu sync.Mutex
	listeners   []*sessionListener

	// abortMu guards abortSignal, which the next Abort closes and replaces. A call takes it before
	// its run, so it sees every Abort after that, even one that came while the Agent was idle.
	abortMu     sync.Mutex
	abortSignal chan struct{}
}

// sessionListener boxes a listener so its pointer can identify it for unsubscribe; funcs are not comparable.
type sessionListener struct{ listener func(agent.AgentEvent) }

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
	// The part kept verbatim alone would be over the threshold, so every prompt would compact.
	if c := opts.Compaction; c.ContextWindow > 0 && c.ContextWindow <= c.ReserveTokens+c.KeepRecentTokens {
		return nil, fmt.Errorf("harness: SessionOptions.Compaction.ContextWindow %d must be larger than ReserveTokens %d plus KeepRecentTokens %d; a compaction could never get the context under the threshold",
			c.ContextWindow, c.ReserveTokens, c.KeepRecentTokens)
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
	systemPrompt := BuildSystemPrompt(PromptOptions{Tools: extensions.tools, ContextFiles: files, Skills: opts.Skills, Cwd: opts.Env.Cwd()})
	if err := answerOpenCalls(opts.Session); err != nil {
		return nil, err
	}
	s := &AgentSession{
		systemPrompt: systemPrompt,
		session:      opts.Session,
		cwd:          cwd,
		env:          opts.Env,
		extensions:   extensions,
		stream:       opts.Stream,
		compaction:   opts.Compaction,
		retry:        opts.Retry,
		skills:       opts.Skills,
		templates:    opts.Templates,
		promptTokens: ai.EstimateTokens(systemPrompt),
		abortSignal:  make(chan struct{}),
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
	// Through s.Subscribe, so extensions see the session's events too.
	for _, handler := range extensions.onEvent {
		s.Subscribe(s.eventListener(handler))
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
// A run that fails is recovered before Prompt returns: a context overflow is compacted once and
// retried, a retryable error is retried as Retry settings say. Abort stops either. The Agent is
// idle while a retry waits, so another Prompt may start a run then; the pending retry gives up
// (auto_retry_end with finalError "retry cancelled: another run started").
//
// Text that names a registered command, "/name rest of the line", runs that command
// instead, with the rest trimmed as its arguments, and returns the command's error.
// Otherwise "/skill:name args" and "/template args" are expanded before they are sent, so
// the model and the session file both get the expanded text; an unknown name is sent as typed.
func (s *AgentSession) Prompt(ctx context.Context, text string) error {
	if command, args, ok := s.findCommand(text); ok {
		return s.runCommand(ctx, command, args)
	}
	text, err := s.Expand(text)
	if err != nil {
		return err
	}
	if err := s.compactIfFull(ctx); err != nil {
		return err
	}
	aborted := s.currentAbortSignal()
	if err := s.finishRun(s.agent.Prompt(ctx, ai.UserMessage{Text: text})); err != nil {
		return err
	}
	return s.recoverFromFailure(ctx, aborted)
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

// Expand turns "/skill:name args" into the skill's instructions and "/template args" into the
// filled template; the name ends at the first whitespace. Any other text, an unknown name and a
// registered extension command included, is returned as it is. The error is for a skill file
// that can no longer be read.
func (s *AgentSession) Expand(text string) (string, error) {
	rest, isCommand := strings.CutPrefix(text, "/")
	if !isCommand {
		return text, nil
	}
	name, args := rest, ""
	if i := strings.IndexFunc(rest, unicode.IsSpace); i >= 0 {
		name, args = rest[:i], strings.TrimSpace(rest[i:])
	}
	if skillName, isSkill := strings.CutPrefix(name, "skill:"); isSkill {
		i := slices.IndexFunc(s.skills, func(skill Skill) bool { return skill.Name == skillName })
		if i < 0 {
			return text, nil
		}
		return s.expandSkill(s.skills[i], args)
	}
	i := slices.IndexFunc(s.templates, func(t PromptTemplate) bool { return t.Name == name })
	if i < 0 {
		return text, nil
	}
	return ExpandTemplate(s.templates[i].Body, args), nil
}

// expandSkill reads the skill file now, not at load time, so an edit to it takes effect without a
// restart, the same as when the model reads it with the read tool.
func (s *AgentSession) expandSkill(skill Skill, args string) (string, error) {
	data, err := os.ReadFile(filepath.Join(s.cwd, filepath.FromSlash(skill.Location)))
	if err != nil {
		return "", fmt.Errorf("harness: /skill:%s: %w", skill.Name, err)
	}
	_, body, err := ParseFrontmatter(string(data))
	if err != nil {
		return "", fmt.Errorf("harness: /skill:%s: %s: %w", skill.Name, skill.Location, err)
	}
	// The model resolves the skill's relative references against Dir, which read can open.
	block := fmt.Sprintf("<skill name=\"%s\" location=\"%s\">\nReferences are relative to %s.\n\n%s\n</skill>",
		xmlEscaper.Replace(skill.Name), xmlEscaper.Replace(skill.Location), xmlEscaper.Replace(skill.Dir), strings.TrimSpace(body))
	if args == "" {
		return block, nil
	}
	return block + "\n\n" + args, nil
}

// Skills returns the skills the session was created with.
func (s *AgentSession) Skills() []Skill { return slices.Clone(s.skills) }

// Templates returns the prompt templates the session was created with.
func (s *AgentSession) Templates() []PromptTemplate { return slices.Clone(s.templates) }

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

// Steer queues text for delivery after the current turn. It is expanded as in Prompt, so /name
// means the same whenever it is typed; when that fails nothing is queued.
func (s *AgentSession) Steer(text string) error {
	text, err := s.Expand(text)
	if err != nil {
		return err
	}
	s.agent.Steer(ai.UserMessage{Text: text})
	return nil
}

// FollowUp queues text for delivery when the agent would otherwise stop, expanded as in Steer.
func (s *AgentSession) FollowUp(text string) error {
	text, err := s.Expand(text)
	if err != nil {
		return err
	}
	s.agent.FollowUp(ai.UserMessage{Text: text})
	return nil
}

// Abort cancels the active run, and the waits and retries of a run that failed. It does nothing when idle.
// It does not stop the automatic compaction before a run: cancel the ctx given to Prompt for that.
func (s *AgentSession) Abort() {
	s.abortMu.Lock()
	close(s.abortSignal)
	s.abortSignal = make(chan struct{})
	s.abortMu.Unlock()
	s.agent.Abort()
}

// currentAbortSignal returns the channel the next Abort closes.
func (s *AgentSession) currentAbortSignal() <-chan struct{} {
	s.abortMu.Lock()
	defer s.abortMu.Unlock()
	return s.abortSignal
}

// Subscribe registers a listener for the Agent's events and the session's own, such as
// CompactionEndEvent, and returns a function that removes it.
func (s *AgentSession) Subscribe(listener func(agent.AgentEvent)) (unsubscribe func()) {
	sub := &sessionListener{listener: listener}
	s.listenersMu.Lock()
	s.listeners = append(s.listeners, sub)
	s.listenersMu.Unlock()
	unsubscribeAgent := s.agent.Subscribe(listener)
	return func() {
		unsubscribeAgent()
		s.listenersMu.Lock()
		defer s.listenersMu.Unlock()
		s.listeners = slices.DeleteFunc(s.listeners, func(l *sessionListener) bool { return l == sub })
	}
}

// emit sends one of the session's own events to every subscriber, on the caller's goroutine.
func (s *AgentSession) emit(e agent.AgentEvent) {
	// A snapshot, called unlocked: a listener may subscribe, unsubscribe or call back into the session.
	s.listenersMu.Lock()
	listeners := slices.Clone(s.listeners)
	s.listenersMu.Unlock()
	for _, l := range listeners {
		l.listener(e)
	}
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
// A failed run is recovered as in Prompt.
func (s *AgentSession) Continue(ctx context.Context) error {
	// With nothing queued Continue starts no run, and nothing needs the room.
	if s.agent.HasQueuedMessages() {
		if err := s.compactIfFull(ctx); err != nil {
			return err
		}
	}
	aborted := s.currentAbortSignal()
	if err := s.finishRun(s.agent.Continue(ctx)); err != nil {
		return err
	}
	return s.recoverFromFailure(ctx, aborted)
}

// errSessionMoved is returned by compact when the session changed while the summary was written.
var errSessionMoved = errors.New("harness: the session moved on while the summary was written; nothing was compacted, try again")

// Compact summarizes everything before the cut point and records it. It returns agent.ErrBusy
// while a run is active, ErrNothingToCompact when the cut point finds nothing to summarize and
// ErrCompactionNotSmaller when the summary would not make the context smaller.
//
// When the summary fails, nothing is recorded and the transcript stays as it was.
func (s *AgentSession) Compact(ctx context.Context, instructions string) (CompactionResult, error) {
	return s.compact(ctx, instructions, CompactionManual)
}

// compactIfFull compacts before a run when the context is near the window. A failure does not
// stop the run: it may still fit, and if not, the model's error says so. A cancelled ctx does:
// the user asked to stop, and the error it returns says so.
func (s *AgentSession) compactIfFull(ctx context.Context) error {
	settings := s.compaction
	if settings.ContextWindow <= 0 || s.agent.IsStreaming() {
		return nil
	}
	if s.session.contextTokens(s.promptTokens) <= settings.ContextWindow-settings.ReserveTokens {
		return nil
	}
	_, err := s.compact(ctx, "", CompactionThreshold)
	switch {
	case err == nil:
	case ctx.Err() != nil:
		return fmt.Errorf("harness: stopped during automatic compaction; the message was not sent: %w", ctx.Err())
	// None of these is a failure: the window is small for what there is, or another caller
	// started a run while the summary was written, and the run may still fit.
	case !errors.Is(err, ErrNothingToCompact) && !errors.Is(err, ErrCompactionNotSmaller) &&
		!errors.Is(err, errSessionMoved) && !errors.Is(err, agent.ErrBusy):
		// An event, not a UI notice: print and JSON mode bind no UI, and binding one
		// would tell the extensions that a person is there to ask.
		s.emit(CompactionFailedEvent{Error: err.Error()})
	}
	return nil
}

func (s *AgentSession) compact(ctx context.Context, instructions string, reason CompactionReason) (CompactionResult, error) {
	if s.agent.IsStreaming() {
		return CompactionResult{}, agent.ErrBusy
	}
	plan, ok := s.session.planCompaction(s.compaction.KeepRecentTokens, s.promptTokens)
	if !ok {
		return CompactionResult{}, ErrNothingToCompact
	}
	summary, err := Summarize(ctx, s.stream, plan.summarize, plan.previous, instructions)
	if err != nil {
		return CompactionResult{}, err
	}
	// Recording it would only make the context larger, and the next check would compact again.
	tokensAfter := plan.tokensAfter(summary, s.promptTokens)
	if tokensAfter >= plan.tokensBefore {
		return CompactionResult{}, ErrCompactionNotSmaller
	}

	// Held so a run that starts now saves its first message under the compaction, not beside it.
	s.saveMu.Lock()
	// The model took a while; whatever moved the leaf meanwhile made the summary describe the wrong path.
	if s.agent.IsStreaming() {
		s.saveMu.Unlock()
		return CompactionResult{}, agent.ErrBusy
	}
	if s.session.LeafID() != plan.leafID {
		s.saveMu.Unlock()
		return CompactionResult{}, errSessionMoved
	}
	if _, err := s.session.AppendCompaction(Compaction{Summary: summary, FirstKeptEntryID: plan.firstKeptID, TokensBefore: plan.tokensBefore}); err != nil {
		s.saveMu.Unlock()
		return CompactionResult{}, fmt.Errorf("save session: %w", err)
	}
	setErr := s.agent.SetMessages(s.session.BuildContext())
	s.saveMu.Unlock()
	if setErr != nil {
		// A run started between the check and SetMessages. It goes on with the whole
		// conversation; the file is compacted and the next session starts from it.
		return CompactionResult{}, fmt.Errorf("harness: compaction saved, but a run started before the transcript could take it: %w", setErr)
	}

	result := CompactionResult{TokensBefore: plan.tokensBefore, TokensAfter: tokensAfter}
	s.emit(CompactionEndEvent{TokensBefore: result.TokensBefore, TokensAfter: result.TokensAfter, Reason: reason})
	return result, nil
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
	// Held so a compaction cannot record itself and replace the transcript between the two
	// steps below, which would leave the transcript on its path and the leaf on this one.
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

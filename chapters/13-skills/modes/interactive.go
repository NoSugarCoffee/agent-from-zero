package modes

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"afz/agent"
	"afz/ai"
	"afz/harness"
)

// InteractiveOptions configures RunInteractive.
type InteractiveOptions struct {
	In        io.Reader // the user's input, one message per line
	Out       io.Writer
	Interrupt <-chan os.Signal // one value per Ctrl+C
}

const (
	promptMark     = "> "
	quitCommand    = "/quit"
	treeCommand    = "/tree"
	branchCommand  = "/branch"  // followed by an entry ID
	compactCommand = "/compact" // optionally followed by what the summary should focus on
	skillsCommand  = "/skills"
	promptsCommand = "/prompts"
	bashMark       = "!" // followed by a shell command the user runs themselves
	busyNotice     = "(运行中不能用这条命令)"
	bashBusy       = "(运行中不能执行 ! 命令)"
	steeredNotice  = "(已插话，这一轮结束后送到)"
	heldNotice     = "(有插话还没送到，会和你的下一条消息一起发出)"
	takenAsNo      = "(这一行当作了回答：不允许)"
	noCutPoint     = "(保留最近的对话后，没有可供摘要的完整轮次)"
	noSkills       = "(没有技能)"
	noTemplates    = "(没有模板)"
	resultRunes    = 80 // how much of a tool result's first line is shown
)

// RunInteractive reads lines until the input ends or the user quits.
//
// One goroutine reads In, one listener forwards events and the bound UI forwards
// notifications and questions; all three only send into channels. Everything
// else, the "is a run active" state and every write to Out, belongs to the loop
// below, so no two decisions can race. A line starting with "!" runs as a shell
// command, which counts as a run: lines typed meanwhile are steered and Ctrl+C
// aborts it.
//
// While a question from Confirm waits, the next line is its answer, not a steering
// line. Ctrl+C answers it no and aborts the run; the end of the input answers it no.
//
// While the session waits to retry a failed request, the run is still active: Ctrl+C ends the
// wait and no retry follows.
//
// A second Interrupt while the first abort is still in progress returns at once:
// it is the way out when a tool ignores cancellation. The run's goroutine is then
// still alive and ends whenever that tool returns; its remaining events are dropped.
func RunInteractive(ctx context.Context, s *harness.AgentSession, opts InteractiveOptions) error {
	// Unbuffered: the run waits until its event is shown. That keeps output in
	// order, and every event of a run arrives before the run's result does.
	events := make(chan agent.AgentEvent)
	// Closed on return, so a run left behind by a second Interrupt does not block on events forever.
	returned := make(chan struct{})
	defer close(returned)
	unsubscribe := s.Subscribe(func(e agent.AgentEvent) {
		select {
		case events <- e:
		case <-returned:
		}
	})
	defer unsubscribe()
	// Unbuffered for the same reason as events: a notification from a handler is
	// shown before anything the run does after it.
	notices := make(chan string)
	questions := make(chan question)
	s.BindUI(interactiveUI{notices: notices, questions: questions, asking: &sync.Mutex{}, returned: returned})
	defer s.BindUI(nil)

	lines := make(chan string)
	inputEnded := make(chan error, 1)
	stopReading := make(chan struct{})
	// The reader may stay blocked in In.Read after we return; closing stopReading
	// at least ends it when it is waiting to hand over a line.
	defer close(stopReading)
	go readLines(opts.In, lines, inputEnded, stopReading)

	out := &display{w: opts.Out}
	runDone := make(chan runResult, 1)
	running := false
	// cancelRun ends the context of the active run. The Agent's own Abort cannot
	// reach a shell command run with RunBash; this reaches both.
	cancelRun := context.CancelFunc(func() {})
	start := func(run func(context.Context) runResult) {
		running = true
		var runCtx context.Context
		runCtx, cancelRun = context.WithCancel(ctx)
		go func() { runDone <- run(runCtx) }()
	}
	inputOpen := true
	var inputErr error
	// aborting: the active run was told to stop and has not ended yet.
	// stopping: return as soon as it has.
	aborting, stopping := false, false
	// waiting is the question of the active run that has not been answered yet.
	var waiting *question
	answer := func(yes bool) {
		if waiting != nil {
			waiting.answer <- yes
			waiting = nil
		}
	}
	abort := func() {
		answer(false)
		aborting = true
		s.Abort()
		cancelRun()
	}
	cancelled := ctx.Done()

	out.prompt()
	for {
		select {
		case line := <-lines:
			// The user's Enter has moved the terminal to a new line.
			out.midLine = false
			if waiting != nil {
				// A steering line typed just before the question appeared is taken as its
				// answer; say so, or its text would be dropped without a trace.
				if !isYes(line) && !isPlainNo(line) {
					out.line(takenAsNo)
				}
				answer(isYes(line))
				continue
			}
			// Spaces around a command, or a line of only spaces, must not send it to the model as a prompt.
			command := strings.TrimSpace(line)
			switch {
			case command == "":
				if !running {
					out.prompt()
				}
			case command == quitCommand && running:
				stopping = true
				abort()
			case command == quitCommand:
				return nil
			case isSessionCommand(command) && running:
				// Not steered: the model should not receive a command meant for the program.
				out.line(busyNotice)
			case command == treeCommand:
				out.text(harness.RenderTree(s.SessionManager()))
				out.prompt()
			case isCommand(command, skillsCommand):
				listSkills(s, out)
				out.prompt()
			case isCommand(command, promptsCommand):
				listTemplates(s, out)
				out.prompt()
			case isCommand(command, compactCommand):
				// Run like a prompt: lines typed meanwhile are steered and Ctrl+C stops it.
				start(compact(s, strings.TrimSpace(strings.TrimPrefix(command, compactCommand))))
			case isSessionCommand(command):
				branch(s, out, strings.TrimSpace(strings.TrimPrefix(command, branchCommand)))
				out.prompt()
			case command == bashMark:
				// Nothing to run; like an empty line.
				if !running {
					out.prompt()
				}
			case strings.HasPrefix(command, bashMark) && running:
				out.line(bashBusy)
			case strings.HasPrefix(command, bashMark):
				start(runBash(s, strings.TrimSpace(strings.TrimPrefix(command, bashMark))))
			case running:
				if err := s.Steer(line); err != nil {
					out.line("[出错] " + err.Error())
					continue
				}
				out.line(steeredNotice)
			case s.HasQueuedMessages() && !isExtensionCommand(s, line):
				// Lines steered into a run that then failed are still queued; through
				// the same queue they reach the model before this one, in typed order.
				if err := s.Steer(line); err != nil {
					out.line("[出错] " + err.Error())
					out.prompt()
					continue
				}
				start(agentRun(s.Continue))
			default:
				start(agentRun(func(ctx context.Context) error { return s.Prompt(ctx, line) }))
			}

		case err := <-inputEnded:
			inputOpen = false
			// Nobody is left to answer.
			answer(false)
			if err != nil {
				inputErr = fmt.Errorf("read input: %w", err)
			}
			if !running {
				return inputErr
			}

		case <-opts.Interrupt:
			if !running || aborting {
				return nil
			}
			abort()

		case <-cancelled:
			// A closed Done channel is always ready; nil stops the select from spinning on it.
			cancelled = nil
			if !running {
				return nil
			}
			// The run's context derives from ctx, so the run is already ending aborted.
			aborting, stopping = true, true

		case e := <-events:
			out.event(e)

		case notice := <-notices:
			out.line("[通知] " + notice)

		case q := <-questions:
			// A question asked while the run is stopping, or with no input left, gets no at once.
			if aborting || !inputOpen {
				q.answer <- false
				continue
			}
			out.question(q.title, q.message)
			waiting = &q

		case result := <-runDone:
			running, aborting = false, false
			// A question whose Confirm gave up on a cancelled ctx was never answered.
			waiting = nil
			cancelRun()
			err := result.err
			if result.bash != nil {
				out.bash(*result.bash, err == nil)
			}
			switch {
			case result.compaction != nil && err == nil:
				out.line(fmt.Sprintf("(已压缩：%d → %d tokens)", result.compaction.TokensBefore, result.compaction.TokensAfter))
			case errors.Is(err, harness.ErrNothingToCompact):
				out.line(noCutPoint)
			case err != nil:
				out.line("[出错] " + err.Error())
			}
			if stopping {
				return nil
			}
			// A line typed after the run's last look at its queues waits there;
			// starting the next run at once is what keeps it from being lost.
			queued := s.HasQueuedMessages()
			if err == nil && !endedBadly(s.Messages()) && queued {
				start(agentRun(s.Continue))
				continue
			}
			if !inputOpen {
				return inputErr
			}
			if queued {
				out.line(heldNotice)
			}
			out.prompt()
		}
	}
}

// runResult is how a run ended; bash is set for a shell command run with RunBash,
// compaction for a /compact that succeeded.
type runResult struct {
	err        error
	bash       *harness.BashExecutionMessage
	compaction *harness.CompactionResult
}

// agentRun adapts Prompt or Continue to start.
func agentRun(run func(context.Context) error) func(context.Context) runResult {
	return func(ctx context.Context) runResult { return runResult{err: run(ctx)} }
}

// runBash runs command for the user; what it printed is shown when the run ends.
func runBash(s *harness.AgentSession, command string) func(context.Context) runResult {
	return func(ctx context.Context) runResult {
		message, err := s.RunBash(ctx, command)
		return runResult{err: err, bash: &message}
	}
}

// compact runs /compact; the result is shown when it ends.
func compact(s *harness.AgentSession, instructions string) func(context.Context) runResult {
	return func(ctx context.Context) runResult {
		result, err := s.Compact(ctx, instructions)
		if err != nil {
			return runResult{err: err}
		}
		return runResult{compaction: &result}
	}
}

// interactiveUI hands notifications and questions to the main loop, which owns Out and In.
type interactiveUI struct {
	notices   chan<- string
	questions chan<- question
	// asking lets one Confirm at a time reach the loop, which holds only one waiting question.
	asking   *sync.Mutex
	returned <-chan struct{}
}

// question is a Confirm waiting for the main loop. answer has room for one value,
// so the loop never blocks on a Confirm that has stopped listening.
type question struct {
	title, message string
	answer         chan bool
}

// Notify waits until the main loop has taken message; after RunInteractive returned it drops it.
func (u interactiveUI) Notify(message string) {
	select {
	case u.notices <- message:
	case <-u.returned:
	}
}

// Confirm waits until the main loop has an answer; concurrent calls take turns. It answers
// false when ctx is cancelled first or RunInteractive has returned.
func (u interactiveUI) Confirm(ctx context.Context, title, message string) bool {
	u.asking.Lock()
	defer u.asking.Unlock()
	q := question{title: title, message: message, answer: make(chan bool, 1)}
	select {
	case u.questions <- q:
	case <-ctx.Done():
		return false
	case <-u.returned:
		return false
	}
	select {
	case yes := <-q.answer:
		return yes
	case <-ctx.Done():
		return false
	case <-u.returned:
		return false
	}
}

// isYes reports whether an answer to a question means yes.
func isYes(line string) bool {
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes"
}

// isPlainNo reports whether an answer to a question is n, no or the empty default of (y/N).
func isPlainNo(line string) bool {
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "" || answer == "n" || answer == "no"
}

// isExtensionCommand reports whether Prompt runs line as a registered command
// instead of sending it to the model; such a line must not be steered.
func isExtensionCommand(s *harness.AgentSession, line string) bool {
	rest, ok := strings.CutPrefix(line, "/")
	name, _, _ := strings.Cut(rest, " ")
	return ok && slices.ContainsFunc(s.Commands(), func(c harness.Command) bool { return c.Name == name })
}

// isSessionCommand reports whether command is /tree, /branch, /compact, /skills or /prompts, the
// commands that only work while idle.
func isSessionCommand(command string) bool {
	return command == treeCommand || isCommand(command, skillsCommand) || isCommand(command, promptsCommand) ||
		isCommand(command, branchCommand) || isCommand(command, compactCommand)
}

// listSkills shows each skill's name, with its description on the line below.
func listSkills(s *harness.AgentSession, out *display) {
	skills := s.Skills()
	if len(skills) == 0 {
		out.line(noSkills)
	}
	for _, skill := range skills {
		out.line(skill.Name)
		out.line("  " + skill.Description)
	}
}

// listTemplates shows each prompt template's name, with its description on the line below.
func listTemplates(s *harness.AgentSession, out *display) {
	templates := s.Templates()
	if len(templates) == 0 {
		out.line(noTemplates)
	}
	for _, template := range templates {
		out.line(template.Name)
		out.line("  " + template.Description)
	}
}

// isCommand reports whether command is name, alone or followed by arguments.
func isCommand(command, name string) bool {
	return command == name || strings.HasPrefix(command, name+" ")
}

// branch moves the session to entry id and shows the tree, or says why it could not.
func branch(s *harness.AgentSession, out *display, id string) {
	if err := s.Branch(id); err != nil {
		out.line("[出错] " + err.Error())
		return
	}
	out.line("(已回到 " + id + ")")
	out.text(harness.RenderTree(s.SessionManager()))
}

// readLines sends each line of in without its line ending, then the error that
// ended the input (nil for EOF). bufio.Reader, unlike bufio.Scanner, has no line length limit.
func readLines(in io.Reader, lines chan<- string, ended chan<- error, stop <-chan struct{}) {
	r := bufio.NewReader(in)
	for {
		line, err := r.ReadString('\n')
		// A last line without a newline is still a line.
		if line != "" {
			select {
			case lines <- strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"):
			case <-stop:
				return
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = nil
			}
			ended <- err
			return
		}
	}
}

// endedBadly reports whether the run's last answer ended in error or aborted;
// the user should see that before anything queued runs.
func endedBadly(messages []ai.Message) bool {
	last, ok := lastAssistant(messages)
	return ok && (last.StopReason == ai.StopReasonError || last.StopReason == ai.StopReasonAborted)
}

// display writes the conversation for a person: text as it streams, one line per tool call and result.
type display struct {
	w io.Writer
	// midLine is true when streamed text has not ended its line, so the next
	// line of our own starts on a fresh one.
	midLine bool
}

func (d *display) prompt() {
	io.WriteString(d.w, promptMark)
}

func (d *display) line(text string) {
	d.endLine()
	io.WriteString(d.w, text+"\n")
}

// text writes text that ends its own lines, such as a rendered tree.
func (d *display) text(text string) {
	d.endLine()
	io.WriteString(d.w, text)
}

func (d *display) endLine() {
	if d.midLine {
		io.WriteString(d.w, "\n")
		d.midLine = false
	}
}

func (d *display) event(e agent.AgentEvent) {
	switch e := e.(type) {
	case agent.MessageUpdate:
		if delta, ok := e.AssistantEvent.(ai.EventTextDelta); ok && delta.Delta != "" {
			io.WriteString(d.w, delta.Delta)
			d.midLine = !strings.HasSuffix(delta.Delta, "\n")
		}
	case agent.MessageEnd:
		m, ok := e.Message.(ai.AssistantMessage)
		if !ok {
			return
		}
		d.endLine()
		switch m.StopReason {
		case ai.StopReasonError:
			d.line("[出错] " + m.ErrorMessage)
		case ai.StopReasonAborted:
			d.line("[已中断]")
		}
	case harness.CompactionEndEvent:
		// A /compact is reported when it returns; only one the session started itself needs a line here.
		switch e.Reason {
		case harness.CompactionThreshold:
			d.line(fmt.Sprintf("(上下文快满了，已自动压缩：%d → %d tokens)", e.TokensBefore, e.TokensAfter))
		case harness.CompactionOverflow:
			d.line(fmt.Sprintf("(上下文超出了窗口，已压缩后重试：%d → %d tokens)", e.TokensBefore, e.TokensAfter))
		}
	case harness.CompactionFailedEvent:
		d.line("[通知] auto-compaction failed: " + e.Error)
	case harness.AutoRetryStartEvent:
		first, _, _ := strings.Cut(e.ErrorMessage, "\n")
		d.line(fmt.Sprintf("[重试] 第 %d/%d 次，%g 秒后再试：%s", e.Attempt, e.MaxAttempts, e.Delay.Seconds(), first))
	case harness.AutoRetryEndEvent:
		// A success needs no line: the answer that follows says it.
		if !e.Success {
			d.line("[重试失败] " + e.FinalError)
		}
	case agent.ToolExecutionStart:
		d.line(fmt.Sprintf("[工具] %s %s", e.ToolName, e.Args))
	case agent.ToolExecutionEnd:
		tag := "[结果] "
		if e.Result.IsError {
			tag = "[出错] "
		}
		d.line(tag + resultSummary(e.Result.Text))
	}
}

// question asks a yes/no question. The answer is typed on the last line, so that line is left open.
func (d *display) question(title, message string) {
	d.line("[确认] " + title)
	for _, line := range strings.Split(strings.TrimSuffix(message, "\n"), "\n") {
		d.line("  " + line)
	}
	io.WriteString(d.w, "  (y/N) ")
	d.midLine = true
}

// bash shows what a shell command printed and, when it finished on its own, a non-zero exit code.
func (d *display) bash(m harness.BashExecutionMessage, finished bool) {
	if m.Output != "" {
		d.line(strings.TrimSuffix(m.Output, "\n"))
	}
	if finished && m.ExitCode != 0 {
		d.line(fmt.Sprintf("[退出码 %d]", m.ExitCode))
	}
}

// resultSummary keeps a tool result to the start of its first line; … marks that more followed.
func resultSummary(text string) string {
	first, _, more := strings.Cut(strings.TrimRight(text, "\n"), "\n")
	if utf8.RuneCountInString(first) > resultRunes {
		first = string([]rune(first)[:resultRunes])
		more = true
	}
	if more {
		return first + "…"
	}
	return first
}

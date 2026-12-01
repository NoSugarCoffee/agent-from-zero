package modes

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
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
	promptMark    = "> "
	quitCommand   = "/quit"
	treeCommand   = "/tree"
	branchCommand = "/branch" // followed by an entry ID
	busyNotice    = "(运行中不能用这条命令)"
	steeredNotice = "(已插话，这一轮结束后送到)"
	heldNotice    = "(有插话还没送到，会和你的下一条消息一起发出)"
	resultRunes   = 80 // how much of a tool result's first line is shown
)

// RunInteractive reads lines until the input ends or the user quits.
//
// One goroutine reads In and one listener forwards events; both only send into
// channels. Everything else, the "is a run active" state and every write to
// Out, belongs to the loop below, so no two decisions can race.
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

	lines := make(chan string)
	inputEnded := make(chan error, 1)
	stopReading := make(chan struct{})
	// The reader may stay blocked in In.Read after we return; closing stopReading
	// at least ends it when it is waiting to hand over a line.
	defer close(stopReading)
	go readLines(opts.In, lines, inputEnded, stopReading)

	out := &display{w: opts.Out}
	runDone := make(chan error, 1)
	running := false
	start := func(run func(context.Context) error) {
		running = true
		go func() { runDone <- run(ctx) }()
	}
	inputOpen := true
	var inputErr error
	// aborting: the active run was told to stop and has not ended yet.
	// stopping: return as soon as it has.
	aborting, stopping := false, false
	abort := func() {
		aborting = true
		s.Abort()
	}
	cancelled := ctx.Done()

	out.prompt()
	for {
		select {
		case line := <-lines:
			// The user's Enter has moved the terminal to a new line.
			out.midLine = false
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
			case isSessionCommand(command):
				branch(s, out, strings.TrimSpace(strings.TrimPrefix(command, branchCommand)))
				out.prompt()
			case running:
				s.Steer(line)
				out.line(steeredNotice)
			case s.HasQueuedMessages():
				// Lines steered into a run that then failed are still queued; through
				// the same queue they reach the model before this one, in typed order.
				s.Steer(line)
				start(s.Continue)
			default:
				start(func(ctx context.Context) error { return s.Prompt(ctx, line) })
			}

		case err := <-inputEnded:
			inputOpen = false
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

		case err := <-runDone:
			running, aborting = false, false
			if err != nil {
				out.line("[出错] " + err.Error())
			}
			if stopping {
				return nil
			}
			// A line typed after the run's last look at its queues waits there;
			// starting the next run at once is what keeps it from being lost.
			queued := s.HasQueuedMessages()
			if err == nil && !endedBadly(s.Messages()) && queued {
				start(s.Continue)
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

// isSessionCommand reports whether command is /tree or /branch, the commands that only work while idle.
func isSessionCommand(command string) bool {
	return command == treeCommand || command == branchCommand || strings.HasPrefix(command, branchCommand+" ")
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

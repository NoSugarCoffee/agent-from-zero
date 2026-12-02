package modes_test

import (
	"context"
	"fmt"
	"io"
	"iter"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"afz/agent"
	"afz/ai"
	"afz/extensions/hello"
	"afz/extensions/permissiongate"
	"afz/harness"
	"afz/modes"
	"afz/tools"
)

// gatedModel wraps a Faux so a test can hold a model call at its start, or at
// its end: after the last event, before the stream returns.
type gatedModel struct {
	faux    *ai.Faux
	holds   []string // points such as "1:start" or "2:end"; call numbers start at 1
	reached chan string
	release chan struct{}
	calls   atomic.Int32
}

func newGatedModel(faux *ai.Faux, holds ...string) *gatedModel {
	return &gatedModel{faux: faux, holds: holds, reached: make(chan string), release: make(chan struct{})}
}

func (g *gatedModel) Stream(ctx context.Context, req ai.Context) iter.Seq[ai.AssistantEvent] {
	call := g.calls.Add(1)
	return func(yield func(ai.AssistantEvent) bool) {
		g.hold(ctx, fmt.Sprintf("%d:start", call))
		for e := range g.faux.Stream(ctx, req) {
			if !yield(e) {
				return
			}
		}
		g.hold(ctx, fmt.Sprintf("%d:end", call))
	}
}

// hold blocks at a configured point until the test releases it; an abort releases it too,
// as a real model call would return when its context is cancelled.
func (g *gatedModel) hold(ctx context.Context, point string) {
	if !slices.Contains(g.holds, point) {
		return
	}
	select {
	case g.reached <- point:
	case <-ctx.Done():
		return
	}
	select {
	case <-g.release:
	case <-ctx.Done():
	}
}

// syncBuffer is the Out of a test: RunInteractive writes it while the test reads it.
type syncBuffer struct {
	mu      sync.Mutex
	buf     strings.Builder
	changed chan struct{} // one pending wake-up is enough: the waiter re-reads everything
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	b.buf.Write(p)
	b.mu.Unlock()
	select {
	case b.changed <- struct{}{}:
	default:
	}
	return len(p), nil
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// interactiveRun drives one RunInteractive call. Every wait ends at the
// test's 5-second deadline, so a deadlock fails the test instead of hanging it.
type interactiveRun struct {
	t         *testing.T
	timeout   context.Context
	in        *io.PipeWriter
	out       *syncBuffer
	interrupt chan os.Signal
	done      chan error
}

// interactiveSession works in a directory holding a.txt (two lines) and long.txt (one line of 100 x),
// with the coding tools and extra.
func interactiveSession(t *testing.T, stream ai.StreamFunc, extra ...agent.Tool) *harness.AgentSession {
	t.Helper()
	return newInteractiveSession(t, stream, extra, nil, harness.CompactionSettings{}, harness.RetrySettings{})
}

// compactingSession is interactiveSession with the given compaction settings.
func compactingSession(t *testing.T, stream ai.StreamFunc, compaction harness.CompactionSettings) *harness.AgentSession {
	t.Helper()
	return newInteractiveSession(t, stream, nil, nil, compaction, harness.RetrySettings{})
}

// extensionSession is interactiveSession with extensions instead of extra tools.
func extensionSession(t *testing.T, stream ai.StreamFunc, extensions ...harness.Extension) *harness.AgentSession {
	t.Helper()
	return newInteractiveSession(t, stream, nil, extensions, harness.CompactionSettings{}, harness.RetrySettings{})
}

// retryingInteractiveSession is interactiveSession with the default retry settings and sleep in place of the timer.
func retryingInteractiveSession(t *testing.T, stream ai.StreamFunc, sleep func(context.Context, time.Duration) error) *harness.AgentSession {
	t.Helper()
	retry := harness.DefaultRetrySettings
	retry.Sleep = sleep
	return newInteractiveSession(t, stream, nil, nil, harness.CompactionSettings{}, retry)
}

func newInteractiveSession(t *testing.T, stream ai.StreamFunc, extra []agent.Tool, extensions []harness.Extension,
	compaction harness.CompactionSettings, retry harness.RetrySettings) *harness.AgentSession {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"a.txt": "第一行\n第二行\n", "long.txt": strings.Repeat("x", 100) + "\n"}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	local := localEnv(t, dir)
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         stream,
		Tools:          append(tools.Coding(local), extra...),
		ContextCeiling: dir,
		Session:        harness.InMemorySession(),
		Env:            local,
		Extensions:     extensions,
		Compaction:     compaction,
		Retry:          retry,
	})
	if err != nil {
		t.Fatalf("CreateAgentSession returned %v", err)
	}
	return s
}

func startInteractive(t *testing.T, ctx context.Context, s *harness.AgentSession) *interactiveRun {
	t.Helper()
	timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	inR, inW := io.Pipe()
	r := &interactiveRun{
		t:         t,
		timeout:   timeout,
		in:        inW,
		out:       &syncBuffer{changed: make(chan struct{}, 1)},
		interrupt: make(chan os.Signal),
		done:      make(chan error, 1),
	}
	go func() {
		r.done <- modes.RunInteractive(ctx, s, modes.InteractiveOptions{In: inR, Out: r.out, Interrupt: r.interrupt})
	}()
	t.Cleanup(func() {
		// Closing the pipe ends the goroutine that RunInteractive leaves blocked reading In.
		inW.Close()
		cancel()
	})
	return r
}

func (r *interactiveRun) fail(format string, args ...any) {
	r.t.Helper()
	r.t.Fatalf(format+"\nOut so far:\n%s", append(args, r.out.String())...)
}

// write sends text to In; a pipe write blocks until RunInteractive reads it.
func (r *interactiveRun) write(text string) {
	r.t.Helper()
	written := make(chan error, 1)
	go func() {
		_, err := io.WriteString(r.in, text)
		written <- err
	}()
	select {
	case err := <-written:
		if err != nil {
			r.fail("writing %.40q to In: %v", text, err)
		}
	case <-r.timeout.Done():
		r.fail("RunInteractive did not read %.40q from In within 5 seconds", text)
	}
}

func (r *interactiveRun) closeInput() { r.in.Close() }

// waitOutput waits until Out contains want at or after byte from, and returns the byte after the match.
func (r *interactiveRun) waitOutput(want string, from int) int {
	r.t.Helper()
	for {
		if i := strings.Index(r.out.String()[from:], want); i >= 0 {
			return from + i + len(want)
		}
		select {
		case <-r.out.changed:
		case <-r.timeout.Done():
			r.fail("Out did not show %q after byte %d within 5 seconds", want, from)
		}
	}
}

func (r *interactiveRun) sendInterrupt() {
	r.t.Helper()
	select {
	case r.interrupt <- os.Interrupt:
	case <-r.timeout.Done():
		r.fail("RunInteractive did not take the interrupt within 5 seconds")
	}
}

func (r *interactiveRun) waitReached(g *gatedModel, point string) {
	r.t.Helper()
	select {
	case got := <-g.reached:
		if got != point {
			r.fail("model reached %s, want %s", got, point)
		}
	case <-r.timeout.Done():
		r.fail("model did not reach %s within 5 seconds", point)
	}
}

func (r *interactiveRun) releaseModel(g *gatedModel) {
	r.t.Helper()
	select {
	case g.release <- struct{}{}:
	case <-r.timeout.Done():
		r.fail("the held model call was not waiting for release")
	}
}

// wait returns what RunInteractive returned.
func (r *interactiveRun) wait() error {
	r.t.Helper()
	select {
	case err := <-r.done:
		return err
	case <-r.timeout.Done():
		r.fail("RunInteractive did not return within 5 seconds")
		return nil
	}
}

func (r *interactiveRun) waitNil() {
	r.t.Helper()
	if err := r.wait(); err != nil {
		r.fail("RunInteractive returned %v, want nil", err)
	}
}

func text(s string) ai.AssistantMessage { return ai.FauxMessage(ai.TextContent{Text: s}) }

func readCall(id, path string) ai.ToolCall {
	return ai.ToolCall{ID: id, Name: "read", Arguments: []byte(`{"path":"` + path + `"}`)}
}

func lastUserText(t *testing.T, req ai.Context) string {
	t.Helper()
	last, ok := req.Messages[len(req.Messages)-1].(ai.UserMessage)
	if !ok {
		t.Fatalf("request ends with %#v, want a user message", req.Messages[len(req.Messages)-1])
	}
	return last.Text
}

func TestInteractiveAnswersALine(t *testing.T) {
	faux := ai.NewFaux(text("你好！我在。"))
	r := startInteractive(t, context.Background(), interactiveSession(t, faux.Stream))

	r.waitOutput("> ", 0)
	r.write("你好\n")
	r.waitOutput("> ", r.waitOutput("你好！我在。", 0))
	r.closeInput()
	r.waitNil()

	if got, want := r.out.String(), "> 你好！我在。\n> "; got != want {
		t.Errorf("Out is %q, want %q", got, want)
	}
}

func TestInteractiveLineDuringRunSteers(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(readCall("call_1", "a.txt")), text("两个文件都看了"))
	g := newGatedModel(faux, "1:end")
	r := startInteractive(t, context.Background(), interactiveSession(t, g.Stream))

	r.write("看看 a.txt\n")
	r.waitReached(g, "1:end")
	r.write("顺便看看 long.txt\n")
	r.waitOutput("(已插话，这一轮结束后送到)\n", 0)
	r.releaseModel(g)
	r.waitOutput("> ", r.waitOutput("两个文件都看了\n", 0))
	r.closeInput()
	r.waitNil()

	calls := faux.Calls()
	if len(calls) != 2 {
		t.Fatalf("model called %d times, want 2", len(calls))
	}
	if got := lastUserText(t, calls[1]); got != "顺便看看 long.txt" {
		t.Errorf("second request ends with %q, want the line typed during the run", got)
	}
}

func TestInteractiveInterruptAbortsTheRunButNotTheProgram(t *testing.T) {
	// The aborted call returns before taking a scripted answer, so the next line gets the first one.
	faux := ai.NewFaux(text("这次说完了"))
	g := newGatedModel(faux, "1:start")
	r := startInteractive(t, context.Background(), interactiveSession(t, g.Stream))

	r.write("讲个故事\n")
	r.waitReached(g, "1:start")
	r.sendInterrupt()
	r.waitOutput("> ", r.waitOutput("[已中断]\n", 0))
	r.write("再讲一次\n")
	r.waitOutput("这次说完了\n", 0)
	r.closeInput()
	r.waitNil()
}

func TestInteractiveInterruptWhenIdleExits(t *testing.T) {
	faux := ai.NewFaux()
	r := startInteractive(t, context.Background(), interactiveSession(t, faux.Stream))

	r.waitOutput("> ", 0)
	r.sendInterrupt()
	r.waitNil()
	if n := len(faux.Calls()); n != 0 {
		t.Errorf("model called %d times, want 0", n)
	}
}

func TestInteractiveQuitCommand(t *testing.T) {
	faux := ai.NewFaux()
	r := startInteractive(t, context.Background(), interactiveSession(t, faux.Stream))

	r.write("\n")
	r.write("/quit\n")
	r.waitNil()
	if n := len(faux.Calls()); n != 0 {
		t.Errorf("model called %d times, want 0: neither the empty line nor /quit is a prompt", n)
	}
}

func TestInteractiveSpacesAroundQuitAndBlankLines(t *testing.T) {
	faux := ai.NewFaux()
	r := startInteractive(t, context.Background(), interactiveSession(t, faux.Stream))

	r.write("   \n")
	r.write("  /quit \n")
	r.waitNil()
	if n := len(faux.Calls()); n != 0 {
		t.Errorf("model called %d times, want 0: a line of spaces and a spaced /quit are not prompts", n)
	}
}

func TestInteractiveEOFWaitsForTheRun(t *testing.T) {
	faux := ai.NewFaux(text("完整的答案"))
	g := newGatedModel(faux, "1:start")
	r := startInteractive(t, context.Background(), interactiveSession(t, g.Stream))

	r.write("你好\n")
	r.waitReached(g, "1:start")
	r.closeInput()
	select {
	case err := <-r.done:
		r.fail("RunInteractive returned %v while the model call was still held", err)
	default:
	}
	r.releaseModel(g)
	r.waitNil()
	if !strings.Contains(r.out.String(), "完整的答案\n") {
		t.Errorf("Out lacks the full answer: %q", r.out.String())
	}
}

func TestInteractiveContextCancelStopsTheRun(t *testing.T) {
	faux := ai.NewFaux(text("不会出现"))
	g := newGatedModel(faux, "1:start")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := startInteractive(t, ctx, interactiveSession(t, g.Stream))

	r.write("你好\n")
	r.waitReached(g, "1:start")
	cancel()
	r.waitNil()
	if !strings.Contains(r.out.String(), "[已中断]\n") {
		t.Errorf("Out lacks [已中断]: %q", r.out.String())
	}
}

func TestInteractiveQueuedLineIsNotLost(t *testing.T) {
	// Held at the stream's end, the line is still taken by the run in flight.
	t.Run("held at the stream's end", func(t *testing.T) {
		faux := ai.NewFaux(text("第一个回答"), text("第二个回答"))
		g := newGatedModel(faux, "1:end")
		s := interactiveSession(t, g.Stream)
		r := startInteractive(t, context.Background(), s)
		checkQueuedLine(r, faux, func() {
			r.waitReached(g, "1:end")
			r.write("第二行\n")
			r.waitOutput("(已插话，这一轮结束后送到)\n", 0)
			r.releaseModel(g)
		})
	})

	// Held in agent_end, the run has taken its queues for the last time; only Continue delivers the line.
	t.Run("held at agent_end", func(t *testing.T) {
		faux := ai.NewFaux(text("第一个回答"), text("第二个回答"))
		s := interactiveSession(t, faux.Stream)
		atAgentEnd := make(chan struct{})
		release := make(chan struct{})
		var once sync.Once
		// Subscribed before RunInteractive, so this listener holds agent_end before the mode sees it.
		s.Subscribe(func(e agent.AgentEvent) {
			if e.Type() == "agent_end" {
				once.Do(func() {
					close(atAgentEnd)
					<-release
				})
			}
		})
		r := startInteractive(t, context.Background(), s)
		checkQueuedLine(r, faux, func() {
			select {
			case <-atAgentEnd:
			case <-r.timeout.Done():
				r.fail("the run did not reach agent_end within 5 seconds")
			}
			r.write("第二行\n")
			r.waitOutput("(已插话，这一轮结束后送到)\n", 0)
			close(release)
		})
	})
}

// checkQueuedLine sends a first line, lets hold time a second one, and checks
// that the second line reaches the model without any further input.
func checkQueuedLine(r *interactiveRun, faux *ai.Faux, hold func()) {
	r.t.Helper()
	r.write("第一行\n")
	hold()
	r.waitOutput("> ", r.waitOutput("第二个回答\n", 0))
	calls := faux.Calls()
	if len(calls) != 2 {
		r.fail("model called %d times, want 2", len(calls))
	}
	if got := lastUserText(r.t, calls[1]); got != "第二行" {
		r.t.Errorf("second request ends with %q, want the queued line", got)
	}
	r.closeInput()
	r.waitNil()
}

func TestInteractiveShowsToolsAndErrors(t *testing.T) {
	t.Run("tool results", func(t *testing.T) {
		faux := ai.NewFaux(
			ai.FauxMessage(readCall("call_1", "a.txt"), readCall("call_2", "missing.txt"), readCall("call_3", "long.txt")),
			text("看完了"),
		)
		r := startInteractive(t, context.Background(), interactiveSession(t, faux.Stream))
		r.write("看看这些文件\n")
		r.waitOutput("> ", r.waitOutput("看完了\n", 0))
		r.closeInput()
		r.waitNil()

		out := r.out.String()
		// The typed line ends with the user's Enter, so the first tool line follows the prompt directly.
		starts := "> " +
			`[工具] read {"path":"a.txt"}` + "\n" +
			`[工具] read {"path":"missing.txt"}` + "\n" +
			`[工具] read {"path":"long.txt"}` + "\n"
		if !strings.HasPrefix(out, starts) {
			t.Errorf("Out does not start with the three tool lines in call order:\n%s", out)
		}
		// Results arrive in completion order, so each is looked for on its own.
		for _, want := range []string{
			"\n[结果] 第一行…\n",
			"\n[结果] " + strings.Repeat("x", 80) + "…\n",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("Out lacks %q:\n%s", want, out)
			}
		}
		if !strings.Contains(out, "\n[出错] ") {
			t.Errorf("Out lacks a line starting with [出错] for missing.txt:\n%s", out)
		}
	})

	t.Run("model error", func(t *testing.T) {
		faux := ai.NewFaux(ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "boom"})
		r := startInteractive(t, context.Background(), interactiveSession(t, faux.Stream))
		r.write("你好\n")
		r.waitOutput("> ", r.waitOutput("[出错] boom\n", 0))
		r.closeInput()
		r.waitNil()
	})
}

func TestInteractiveLongLine(t *testing.T) {
	faux := ai.NewFaux(text("收到"))
	r := startInteractive(t, context.Background(), interactiveSession(t, faux.Stream))
	line := strings.Repeat("长", 100*1024/3+1) // over 100 KB in UTF-8

	r.write(line + "\n")
	r.waitOutput("收到\n", 0)
	r.closeInput()
	r.waitNil()
	if got := lastUserText(t, faux.Calls()[0]); got != line {
		t.Errorf("model got a line of %d bytes, want %d", len(got), len(line))
	}
}

func TestInteractiveSteeredLineSurvivesAnAbortedRun(t *testing.T) {
	// The aborted call returns before taking a scripted answer, so the next run gets the first one.
	faux := ai.NewFaux(text("两件事都回答"))
	g := newGatedModel(faux, "1:start")
	r := startInteractive(t, context.Background(), interactiveSession(t, g.Stream))

	r.write("第一行\n")
	r.waitReached(g, "1:start")
	r.write("插话\n")
	r.waitOutput("(已插话，这一轮结束后送到)\n", 0)
	r.sendInterrupt()
	held := r.waitOutput("(有插话还没送到，会和你的下一条消息一起发出)\n", r.waitOutput("[已中断]\n", 0))
	r.waitOutput("> ", held)
	r.write("新的一行\n")
	r.waitOutput("两件事都回答\n", 0)
	r.closeInput()
	r.waitNil()

	calls := faux.Calls()
	if len(calls) != 1 {
		t.Fatalf("model called %d times, want 1", len(calls))
	}
	sent := calls[0].Messages
	got := []ai.Message{sent[len(sent)-2], sent[len(sent)-1]}
	want := []ai.Message{ai.UserMessage{Text: "插话"}, ai.UserMessage{Text: "新的一行"}}
	if !slices.Equal(got, want) {
		t.Errorf("request ends with %#v, want the steered line, then the new line", got)
	}
}

func TestInteractiveQuitDuringRunAbortsAndReturns(t *testing.T) {
	faux := ai.NewFaux(text("不会出现"))
	g := newGatedModel(faux, "1:start")
	r := startInteractive(t, context.Background(), interactiveSession(t, g.Stream))

	r.write("讲个故事\n")
	r.waitReached(g, "1:start")
	r.write("/quit\n")
	r.waitNil()

	out := r.out.String()
	if !strings.Contains(out, "[已中断]\n") || strings.Contains(out, "已插话") {
		t.Errorf("Out is %q, want the run aborted and /quit not steered", out)
	}
	if n := len(faux.Calls()); n != 0 {
		t.Errorf("model answered %d requests, want 0", n)
	}
}

func TestInteractiveSecondInterruptReturnsWithoutWaiting(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	// The tool ignores cancellation, as a badly behaved one would; only the test ends it.
	stuck := agent.NewTool("stuck", "Blocks until the test releases it.", []byte(`{"type":"object"}`),
		func(ctx context.Context, args struct{}) (string, error) {
			close(started)
			<-release
			return "released", nil
		})
	t.Cleanup(func() { close(release) })
	faux := ai.NewFaux(ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "stuck", Arguments: []byte(`{}`)}))
	r := startInteractive(t, context.Background(), interactiveSession(t, faux.Stream, stuck))

	r.write("跑一下\n")
	select {
	case <-started:
	case <-r.timeout.Done():
		r.fail("the tool did not start within 5 seconds")
	}
	r.sendInterrupt()
	r.sendInterrupt()
	r.waitNil()
}

func TestInteractiveTreeAndBranchCommands(t *testing.T) {
	faux := ai.NewFaux(text("第一答"), text("第二答"))
	r := startInteractive(t, context.Background(), interactiveSession(t, faux.Stream))

	r.write("第一问\n")
	at := r.waitOutput("> ", r.waitOutput("第一答\n", 0))
	r.write("第二问\n")
	at = r.waitOutput("> ", r.waitOutput("第二答\n", at))
	// Stray spaces do not turn a command into a prompt.
	r.write("/tree \n")
	at = r.waitOutput("> ", r.waitOutput("4 assistant: 第二答 ←\n", at))
	r.write(" /branch   2 \n")
	at = r.waitOutput("(已回到 2)\n", at)
	at = r.waitOutput("> ", r.waitOutput("2 assistant: 第一答 ←\n", at))
	r.write("/branch 99\n")
	r.waitOutput("> ", r.waitOutput("[出错] ", at))
	r.closeInput()
	r.waitNil()

	if n := len(faux.Calls()); n != 2 {
		t.Errorf("model called %d times, want 2: the commands are not prompts", n)
	}
}

func TestInteractiveBranchWhileRunning(t *testing.T) {
	faux := ai.NewFaux(text("说完了"))
	g := newGatedModel(faux, "1:start")
	r := startInteractive(t, context.Background(), interactiveSession(t, g.Stream))

	r.write("讲个故事\n")
	r.waitReached(g, "1:start")
	r.write("/tree\n")
	r.waitOutput("(运行中不能用这条命令)\n", 0)
	r.write("/branch 1\n")
	r.waitOutput("(运行中不能用这条命令)\n(运行中不能用这条命令)\n", 0)
	r.releaseModel(g)
	r.waitOutput("> ", r.waitOutput("说完了\n", 0))
	r.closeInput()
	r.waitNil()

	if n := len(faux.Calls()); n != 1 {
		t.Errorf("model called %d times, want 1: a command typed during a run is not steered", n)
	}
}

func TestInteractiveBangRunsACommand(t *testing.T) {
	faux := ai.NewFaux(text("看到了"), text("说完了"))
	g := newGatedModel(faux, "2:start")
	r := startInteractive(t, context.Background(), interactiveSession(t, g.Stream))

	// A bare ! has nothing to run and is ignored like an empty line.
	r.write("!\n")
	r.waitOutput("> > ", 0)
	r.write("!echo hi\n")
	at := r.waitOutput("> ", r.waitOutput("> hi\n", 0))
	r.write("!exit 3\n")
	at = r.waitOutput("> ", r.waitOutput("[退出码 3]\n", at))
	r.write("看到了吗？\n")
	at = r.waitOutput("> ", r.waitOutput("看到了\n", at))
	sent := faux.Calls()[0].Messages
	if first, ok := sent[0].(ai.UserMessage); !ok || !strings.HasPrefix(first.Text, "Ran `echo hi`") {
		t.Errorf("the request after the command starts with %#v, want the user message of !echo hi", sent[0])
	}

	r.write("讲个故事\n")
	r.waitReached(g, "2:start")
	r.write("!ls\n")
	r.waitOutput("(运行中不能执行 ! 命令)\n", at)
	r.releaseModel(g)
	r.waitOutput("> ", r.waitOutput("说完了\n", at))
	r.closeInput()
	r.waitNil()
	if n := len(faux.Calls()); n != 2 {
		t.Errorf("model called %d times, want 2: a ! line is not a prompt", n)
	}
}

func TestInteractiveInterruptAbortsABangCommand(t *testing.T) {
	s := interactiveSession(t, ai.NewFaux().Stream)
	r := startInteractive(t, context.Background(), s)

	r.write("!sleep 30\n")
	// The refusal proves the command is running before the interrupt is sent.
	r.write("!ls\n")
	at := r.waitOutput("(运行中不能执行 ! 命令)\n", 0)
	r.sendInterrupt()
	r.waitOutput("> ", r.waitOutput("aborted", at))
	r.closeInput()
	r.waitNil()
	if n := len(s.Messages()); n != 0 {
		t.Errorf("transcript has %d messages, want 0: an aborted command is not recorded", n)
	}
}

func TestInteractiveExtensionCommandAndNotify(t *testing.T) {
	faux := ai.NewFaux()
	r := startInteractive(t, context.Background(), extensionSession(t, faux.Stream, hello.Extension))

	r.write("/hello 铁头\n")
	r.waitOutput("> ", r.waitOutput("[通知] Hello, 铁头!\n", 0))
	r.closeInput()
	r.waitNil()
	if n := len(faux.Calls()); n != 0 {
		t.Errorf("model called %d times, want 0", n)
	}
}

func TestInteractiveCommandWhileSteeringIsHeld(t *testing.T) {
	faux := ai.NewFaux(text("不会说完"))
	g := newGatedModel(faux, "1:start")
	var hasUI []bool
	s := extensionSession(t, g.Stream, hello.Extension, func(api *harness.ExtensionAPI) {
		api.RegisterCommand(harness.Command{Name: "ui", Description: "Report the UI.",
			Run: func(ctx context.Context, args string, ec harness.ExtensionContext) error {
				hasUI = append(hasUI, ec.HasUI)
				return nil
			}})
	})
	r := startInteractive(t, context.Background(), s)

	r.write("第一行\n")
	r.waitReached(g, "1:start")
	r.write("插话\n")
	r.waitOutput("(已插话，这一轮结束后送到)\n", 0)
	r.sendInterrupt()
	held := r.waitOutput("> ", r.waitOutput("(有插话还没送到，会和你的下一条消息一起发出)\n", 0))
	r.write("/hello 铁头\n")
	at := r.waitOutput("> ", r.waitOutput("[通知] Hello, 铁头!\n", held))
	r.write("/ui\n")
	r.waitOutput("> ", at)
	r.closeInput()
	r.waitNil()

	if n := g.calls.Load(); n != 1 {
		t.Errorf("model called %d times, want 1: a command is not steered to the model", n)
	}
	if !s.HasQueuedMessages() {
		t.Error("the held steering line is gone; the commands must leave it queued")
	}
	if err := s.Prompt(context.Background(), "/ui"); err != nil {
		t.Fatalf("Prompt(/ui) returned %v", err)
	}
	if !slices.Equal(hasUI, []bool{true, false}) {
		t.Errorf("HasUI was %v, want true during RunInteractive and false after it returned", hasUI)
	}
}

// confirmQuestion is what the interactive mode prints when the permission gate asks about rmCommand.
const (
	rmCommand       = "rm -rf build && echo 删了"
	confirmQuestion = "[确认] 允许执行这条命令吗？\n  " + rmCommand + "\n  (y/N) "
)

// gatedRun starts RunInteractive on a session with the permission gate whose model calls
// bash rmCommand and then answers after, and sends a line that starts the run.
func gatedRun(t *testing.T, after string) (*interactiveRun, *ai.Faux, *harness.AgentSession) {
	t.Helper()
	faux := ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "bash", Arguments: []byte(`{"command":"` + rmCommand + `"}`)}),
		text(after),
	)
	s := extensionSession(t, faux.Stream, permissiongate.New(permissiongate.AskDangerous))
	r := startInteractive(t, context.Background(), s)
	r.write("清理一下\n")
	return r, faux, s
}

// bashResult is the result of call_1 in the transcript.
func bashResult(t *testing.T, s *harness.AgentSession) ai.ToolResultMessage {
	t.Helper()
	for _, m := range s.Messages() {
		if r, ok := m.(ai.ToolResultMessage); ok && r.ToolCallID == "call_1" {
			return r
		}
	}
	t.Fatalf("the transcript has no result for call_1: %#v", s.Messages())
	return ai.ToolResultMessage{}
}

func TestInteractiveConfirmReadsTheNextLine(t *testing.T) {
	for _, answer := range []string{"y", " YES "} {
		t.Run("allowed by "+answer, func(t *testing.T) {
			r, _, s := gatedRun(t, "删好了")
			at := r.waitOutput(confirmQuestion, 0)
			r.write(answer + "\n")
			r.waitOutput("> ", r.waitOutput("删好了\n", at))
			r.closeInput()
			r.waitNil()

			if got := bashResult(t, s); got.IsError || got.Text != "删了\n" {
				t.Errorf("bash result %#v, want the command run", got)
			}
			for _, m := range s.Messages() {
				if u, ok := m.(ai.UserMessage); ok && u.Text != "清理一下" {
					t.Errorf("the transcript has the user message %q: the answer was steered", u.Text)
				}
			}
		})
	}
	t.Run("refused", func(t *testing.T) {
		r, _, s := gatedRun(t, "那就不删")
		at := r.waitOutput(confirmQuestion, 0)
		r.write("n\n")
		at = r.waitOutput("(y/N) [出错] Blocked by user\n", at-len("(y/N) "))
		r.waitOutput("> ", r.waitOutput("那就不删\n", at))
		r.closeInput()
		r.waitNil()
		if got := bashResult(t, s); !got.IsError {
			t.Errorf("bash result %#v, want it blocked", got)
		}
	})
}

func TestInteractiveConfirmOtherLineIsNoAndSaysSo(t *testing.T) {
	r, _, s := gatedRun(t, "那就不删")
	at := r.waitOutput(confirmQuestion, 0)
	r.write("顺便看看 README\n")
	at = r.waitOutput("(y/N) (这一行当作了回答：不允许)\n[出错] Blocked by user\n", at-len("(y/N) "))
	r.waitOutput("> ", r.waitOutput("那就不删\n", at))
	r.closeInput()
	r.waitNil()
	if got := bashResult(t, s); !got.IsError {
		t.Errorf("bash result %#v, want it blocked", got)
	}
}

func TestInteractiveConfirmInterruptedMeansNo(t *testing.T) {
	r, _, s := gatedRun(t, "不该说到这里")
	at := r.waitOutput(confirmQuestion, 0)
	r.sendInterrupt()
	r.waitOutput("> ", r.waitOutput("[已中断]\n", at))
	r.closeInput()
	r.waitNil()
	if got := bashResult(t, s); !got.IsError || strings.Contains(got.Text, "删了") {
		t.Errorf("bash result %#v, want it blocked", got)
	}
}

func TestInteractiveConfirmAtEOFMeansNo(t *testing.T) {
	r, _, s := gatedRun(t, "那就不删")
	r.waitOutput(confirmQuestion, 0)
	r.closeInput()
	r.waitNil()
	if got := bashResult(t, s); !got.IsError || got.Text != "Blocked by user" {
		t.Errorf("bash result %#v, want it blocked by the missing answer", got)
	}
	if !strings.Contains(r.out.String(), "那就不删\n") {
		t.Errorf("Out lacks the answer after the blocked call:\n%s", r.out.String())
	}
}

func TestInteractiveConfirmQuestionsTakeTurns(t *testing.T) {
	// Two goroutines ask at once; each must get its own answer, one question at a time.
	answers := make(chan bool, 2)
	s := extensionSession(t, ai.NewFaux().Stream, func(api *harness.ExtensionAPI) {
		api.RegisterCommand(harness.Command{Name: "ask", Description: "Ask twice at once.",
			Run: func(ctx context.Context, args string, ec harness.ExtensionContext) error {
				var wg sync.WaitGroup
				for range 2 {
					wg.Add(1)
					go func() {
						defer wg.Done()
						answers <- ec.UI.Confirm(ctx, "可以吗？", "同时问")
					}()
				}
				wg.Wait()
				return nil
			}})
	})
	r := startInteractive(t, context.Background(), s)
	r.write("/ask\n")
	at := r.waitOutput("(y/N) ", 0)
	// Time for the other goroutine to ask too; its question must wait for this answer.
	time.Sleep(50 * time.Millisecond)
	if n := strings.Count(r.out.String(), "(y/N) "); n != 1 {
		r.fail("%d questions are open at once, want 1", n)
	}
	r.write("y\n")
	at = r.waitOutput("(y/N) ", at)
	r.write("n\n")
	r.waitOutput("> ", at)
	r.closeInput()
	r.waitNil()
	if got := []bool{<-answers, <-answers}; got[0] == got[1] {
		t.Errorf("the two questions were answered %v, want one yes and one no", got)
	}
}

// longText is an answer far longer than a summary, so that compacting it saves room. It ends
// with s, so the output can be waited for by s.
func longText(s string) ai.AssistantMessage {
	return text(strings.Repeat("这一句只是为了让回答足够长，", 20) + s)
}

// keepLastTurn keeps only the newest turn when compacting and never compacts on its own.
var keepLastTurn = harness.CompactionSettings{ContextWindow: 0, ReserveTokens: 0, KeepRecentTokens: 1}

// twoTurns answers two lines and returns where the output after them starts.
func (r *interactiveRun) twoTurns() int {
	r.t.Helper()
	r.write("第一问\n")
	at := r.waitOutput("> ", r.waitOutput("第一答\n", 0))
	r.write("第二问\n")
	return r.waitOutput("> ", r.waitOutput("第二答\n", at))
}

var compactedLine = regexp.MustCompile(`\(已压缩：(\d+) → (\d+) tokens\)\n> $`)

func TestInteractiveCompactCommand(t *testing.T) {
	faux := ai.NewFaux(longText("第一答"), longText("第二答"), text("## Goal\n摘要"), text("第三答"))
	s := compactingSession(t, faux.Stream, keepLastTurn)
	r := startInteractive(t, context.Background(), s)

	at := r.twoTurns()
	r.write(" /compact 重点记下文件名 \n")
	at = r.waitOutput(" tokens)\n> ", at)
	if !compactedLine.MatchString(r.out.String()) {
		r.fail("Out does not end with the compaction line")
	}
	r.write("第三问\n")
	r.waitOutput("第三答\n", at)
	r.closeInput()
	r.waitNil()

	calls := faux.Calls()
	if got := lastUserText(t, calls[2]); !strings.HasSuffix(got, "\nAdditional focus: 重点记下文件名") {
		t.Errorf("the summary request does not carry the instructions:\n%s", got)
	}
	if got := calls[3].Messages[0].(ai.UserMessage).Text; !strings.Contains(got, "<summary>\n## Goal\n摘要\n</summary>") {
		t.Errorf("the request after /compact starts with %q, want the summary", got)
	}
}

func TestInteractiveCompactWithoutEarlierTurn(t *testing.T) {
	faux := ai.NewFaux(text("第一答"))
	r := startInteractive(t, context.Background(), compactingSession(t, faux.Stream, keepLastTurn))

	r.write("第一问\n")
	at := r.waitOutput("> ", r.waitOutput("第一答\n", 0))
	r.write("/compact\n")
	r.waitOutput("(保留最近的对话后，没有可供摘要的完整轮次)\n> ", at)
	r.closeInput()
	r.waitNil()
	if n := len(faux.Calls()); n != 1 {
		t.Errorf("model called %d times, want 1", n)
	}
}

func TestInteractiveCompactWhileRunning(t *testing.T) {
	faux := ai.NewFaux(text("说完了"))
	g := newGatedModel(faux, "1:start")
	r := startInteractive(t, context.Background(), compactingSession(t, g.Stream, keepLastTurn))

	r.write("讲个故事\n")
	r.waitReached(g, "1:start")
	r.write("/compact\n")
	r.waitOutput("(运行中不能用这条命令)\n", 0)
	r.releaseModel(g)
	r.waitOutput("> ", r.waitOutput("说完了\n", 0))
	r.closeInput()
	r.waitNil()
	if n := len(faux.Calls()); n != 1 {
		t.Errorf("model called %d times, want 1: /compact during a run is neither run nor steered", n)
	}
}

func TestInteractiveInterruptStopsCompaction(t *testing.T) {
	// The aborted summary call returns before taking a scripted answer.
	faux := ai.NewFaux(text("第一答"), text("第二答"), text("第三答"))
	g := newGatedModel(faux, "3:start")
	s := compactingSession(t, g.Stream, keepLastTurn)
	r := startInteractive(t, context.Background(), s)

	at := r.twoTurns()
	before := s.Messages()
	r.write("/compact\n")
	r.waitReached(g, "3:start")
	r.sendInterrupt()
	at = r.waitOutput("> ", r.waitOutput("[出错] summarize: aborted", at))
	if got := s.Messages(); !slices.EqualFunc(got, before, func(a, b ai.Message) bool { return a.Role() == b.Role() }) || len(got) != 4 {
		r.fail("the transcript changed after the interrupted compaction: %#v", got)
	}
	// Still running: the interrupt stopped the compaction, not the program.
	r.write("第三问\n")
	r.waitOutput("第三答\n", at)
	r.closeInput()
	r.waitNil()
}

func TestInteractiveShowsAutoCompaction(t *testing.T) {
	faux := ai.NewFaux(longText("第一答"), longText("第二答"), text("## Goal\n摘要"), text("第三答"))
	settings := harness.CompactionSettings{ContextWindow: 50, ReserveTokens: 10, KeepRecentTokens: 1}
	r := startInteractive(t, context.Background(), compactingSession(t, faux.Stream, settings))

	at := r.twoTurns()
	r.write("第三问\n")
	r.waitOutput("第三答\n", at)
	r.closeInput()
	r.waitNil()
	shown := regexp.MustCompile(`\n> \(上下文快满了，已自动压缩：\d+ → \d+ tokens\)\n第三答\n`)
	if !shown.MatchString(r.out.String()) {
		t.Errorf("Out does not show the automatic compaction before the answer:\n%s", r.out.String())
	}
}

func TestInteractiveInterruptStopsAutoCompaction(t *testing.T) {
	// The aborted summary call returns before taking a scripted answer.
	faux := ai.NewFaux(text("第一答"), text("第二答"), text("第四答"))
	g := newGatedModel(faux, "3:start")
	settings := harness.CompactionSettings{ContextWindow: 50, ReserveTokens: 10, KeepRecentTokens: 1}
	s := compactingSession(t, g.Stream, settings)
	r := startInteractive(t, context.Background(), s)

	at := r.twoTurns()
	r.write("第三问\n")
	r.waitReached(g, "3:start")
	r.sendInterrupt()
	at = r.waitOutput("> ", r.waitOutput("[出错] harness: stopped during automatic compaction; the message was not sent: context canceled\n", at))
	if strings.Contains(r.out.String(), "auto-compaction failed") {
		r.fail("a cancelled compaction was reported as a failure")
	}
	if n := len(s.Messages()); n != 4 {
		r.fail("the transcript has %d messages, want 4: the third line was not sent", n)
	}
	r.closeInput()
	r.waitNil()
}

func TestInteractiveShowsAutoCompactionFailure(t *testing.T) {
	failed := ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "openai: HTTP 500"}
	faux := ai.NewFaux(text("第一答"), text("第二答"), failed, text("第三答"))
	settings := harness.CompactionSettings{ContextWindow: 50, ReserveTokens: 10, KeepRecentTokens: 1}
	r := startInteractive(t, context.Background(), compactingSession(t, faux.Stream, settings))

	at := r.twoTurns()
	r.write("第三问\n")
	r.waitOutput("[通知] auto-compaction failed: summarize: openai: HTTP 500\n第三答\n", at)
	r.closeInput()
	r.waitNil()
}

func TestInteractiveShowsRetries(t *testing.T) {
	faux := ai.NewFaux(
		ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "openai: HTTP 429: slow down\nretry later"},
		text("答案"),
	)
	r := startInteractive(t, context.Background(), retryingInteractiveSession(t, faux.Stream, noSleep))
	r.write("你好\n")
	r.waitOutput("> ", r.waitOutput("答案", 0))
	r.closeInput()
	r.waitNil()
	// A retry that succeeds shows only its start: the answer says the rest.
	want := "> [出错] openai: HTTP 429: slow down\nretry later\n[重试] 第 1/3 次，2 秒后再试：openai: HTTP 429: slow down\n答案\n> "
	if got := r.out.String(); got != want {
		t.Errorf("Out is %q, want %q", got, want)
	}
}

func TestInteractiveShowsFailedRetries(t *testing.T) {
	failed := ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "openai: HTTP 503: overloaded"}
	faux := ai.NewFaux(failed, failed, failed, failed)
	r := startInteractive(t, context.Background(), retryingInteractiveSession(t, faux.Stream, noSleep))
	r.write("你好\n")
	at := r.waitOutput("[重试] 第 3/3 次，8 秒后再试：openai: HTTP 503: overloaded\n", 0)
	r.waitOutput("[出错] openai: HTTP 503: overloaded\n[重试失败] openai: HTTP 503: overloaded\n> ", at)
	r.closeInput()
	r.waitNil()
}

func TestInteractiveInterruptEndsTheRetryWait(t *testing.T) {
	failed := ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "openai: HTTP 503: overloaded"}
	faux := ai.NewFaux(failed, text("下一句的答案"))
	waiting := make(chan struct{})
	var once sync.Once
	wait := func(ctx context.Context, d time.Duration) error {
		once.Do(func() { close(waiting) })
		<-ctx.Done()
		return ctx.Err()
	}
	r := startInteractive(t, context.Background(), retryingInteractiveSession(t, faux.Stream, wait))
	r.write("你好\n")
	select {
	case <-waiting:
	case <-r.timeout.Done():
		r.fail("the session did not start waiting within 5 seconds")
	}
	r.sendInterrupt()
	at := r.waitOutput("[重试] 第 1/3 次，2 秒后再试：openai: HTTP 503: overloaded\n[重试失败] retry cancelled\n> ", 0)
	if n := len(faux.Calls()); n != 1 {
		r.fail("model was called %d times, want 1: the interrupt ended the retries", n)
	}
	// Back at the prompt, not out of the program.
	r.write("下一句\n")
	r.waitOutput("下一句的答案\n> ", at)
	r.closeInput()
	r.waitNil()
}

func TestInteractiveShowsOverflowCompaction(t *testing.T) {
	overflow := ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: `openai: HTTP 400: {"error":{"code":"context_length_exceeded"}}`}
	faux := ai.NewFaux(longText("第一答"), longText("第二答"), overflow, text("## Goal\n摘要"), text("第三答"))
	settings := harness.CompactionSettings{ContextWindow: 100000, ReserveTokens: 0, KeepRecentTokens: 1}
	r := startInteractive(t, context.Background(), compactingSession(t, faux.Stream, settings))

	at := r.twoTurns()
	r.write("第三问\n")
	r.waitOutput("第三答\n", at)
	r.closeInput()
	r.waitNil()
	shown := regexp.MustCompile(`\n\(上下文超出了窗口，已压缩后重试：\d+ → \d+ tokens\)\n第三答\n`)
	if !shown.MatchString(r.out.String()) {
		t.Errorf("Out does not show the overflow compaction before the answer:\n%s", r.out.String())
	}
}

// skillsSession is interactiveSession with two skills and one prompt template.
func skillsSession(t *testing.T, stream ai.StreamFunc) *harness.AgentSession {
	t.Helper()
	dir := t.TempDir()
	local := localEnv(t, dir)
	s, err := harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         stream,
		Tools:          tools.Coding(local),
		ContextCeiling: dir,
		Session:        harness.InMemorySession(),
		Env:            local,
		Skills: []harness.Skill{
			{Name: "release-notes", Description: "Write release notes from the git log.", Location: ".afz/skills/release-notes/SKILL.md", Dir: ".afz/skills/release-notes"},
			{Name: "review", Description: "Review a chapter.", Location: ".afz/skills/review/SKILL.md", Dir: ".afz/skills/review"},
		},
		Templates: []harness.PromptTemplate{{Name: "fix", Description: "Fix the typos in $1.", Body: "Fix the typos in $1."}},
	})
	if err != nil {
		t.Fatalf("CreateAgentSession returned %v", err)
	}
	return s
}

func TestInteractiveSkillsAndPromptsCommands(t *testing.T) {
	faux := ai.NewFaux()
	r := startInteractive(t, context.Background(), skillsSession(t, faux.Stream))

	r.write(" /skills \n")
	at := r.waitOutput("> ", r.waitOutput("Review a chapter.\n", 0))
	r.write("/prompts\n")
	r.waitOutput("> ", r.waitOutput("Fix the typos in $1.\n", at))
	r.closeInput()
	r.waitNil()

	want := "> release-notes\n  Write release notes from the git log.\nreview\n  Review a chapter.\n" +
		"> fix\n  Fix the typos in $1.\n> "
	if got := r.out.String(); got != want {
		t.Errorf("Out is %q, want %q", got, want)
	}
	if n := len(faux.Calls()); n != 0 {
		t.Errorf("model called %d times, want 0: the commands are not prompts", n)
	}
}

func TestInteractiveSkillsAndPromptsWhenNoneLoaded(t *testing.T) {
	r := startInteractive(t, context.Background(), interactiveSession(t, ai.NewFaux().Stream))

	r.write("/skills\n")
	at := r.waitOutput("> ", r.waitOutput("(没有技能)\n", 0))
	r.write("/prompts\n")
	r.waitOutput("> ", r.waitOutput("(没有模板)\n", at))
	r.closeInput()
	r.waitNil()
}

func TestInteractiveSkillsAndPromptsWhileRunning(t *testing.T) {
	faux := ai.NewFaux(text("说完了"))
	g := newGatedModel(faux, "1:start")
	r := startInteractive(t, context.Background(), skillsSession(t, g.Stream))

	r.write("讲个故事\n")
	r.waitReached(g, "1:start")
	r.write("/skills\n")
	r.waitOutput("(运行中不能用这条命令)\n", 0)
	r.write("/prompts\n")
	r.waitOutput("(运行中不能用这条命令)\n(运行中不能用这条命令)\n", 0)
	r.releaseModel(g)
	r.waitOutput("> ", r.waitOutput("说完了\n", 0))
	r.closeInput()
	r.waitNil()

	if n := len(faux.Calls()); n != 1 {
		t.Errorf("model called %d times, want 1: a command typed during a run is not steered", n)
	}
}

func TestInteractiveExpandsATemplate(t *testing.T) {
	faux := ai.NewFaux(text("改好了"))
	r := startInteractive(t, context.Background(), skillsSession(t, faux.Stream))

	r.write("/fix 第3章\n")
	r.waitOutput("> ", r.waitOutput("改好了\n", 0))
	r.closeInput()
	r.waitNil()

	if got := lastUserText(t, faux.Calls()[0]); got != "Fix the typos in 第3章." {
		t.Errorf("model received %q, want the expanded template", got)
	}
}

// The templates are loaded in harness, which must know every command this mode keeps for itself.
func TestBuiltinCommandsAreReservedForTemplates(t *testing.T) {
	for _, command := range modes.BuiltinCommands {
		if !slices.Contains(harness.BuiltinCommands, strings.TrimPrefix(command, "/")) {
			t.Errorf("%s is not in harness.BuiltinCommands %v; a template could shadow it", command, harness.BuiltinCommands)
		}
	}
}

func TestInteractiveSteeredTemplateIsExpanded(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(readCall("call_1", "a.txt")), text("改好了"))
	g := newGatedModel(faux, "1:end")
	r := startInteractive(t, context.Background(), skillsSession(t, g.Stream))

	r.write("看看 a.txt\n")
	r.waitReached(g, "1:end")
	r.write("/fix 第3章\n")
	r.waitOutput("(已插话，这一轮结束后送到)\n", 0)
	r.releaseModel(g)
	r.waitOutput("> ", r.waitOutput("改好了\n", 0))
	r.closeInput()
	r.waitNil()

	if got := lastUserText(t, faux.Calls()[1]); got != "Fix the typos in 第3章." {
		t.Errorf("second request ends with %q, want the expanded template", got)
	}
}

func TestInteractiveTemplateAfterHeldSteeringIsExpanded(t *testing.T) {
	// The aborted call returns before taking a scripted answer, so the next run gets the first one.
	faux := ai.NewFaux(text("两件事都回答"))
	g := newGatedModel(faux, "1:start")
	r := startInteractive(t, context.Background(), skillsSession(t, g.Stream))

	r.write("第一行\n")
	r.waitReached(g, "1:start")
	r.write("插话\n")
	r.waitOutput("(已插话，这一轮结束后送到)\n", 0)
	r.sendInterrupt()
	held := r.waitOutput("> ", r.waitOutput("(有插话还没送到，会和你的下一条消息一起发出)\n", 0))
	r.write("/fix 第3章\n")
	r.waitOutput("> ", r.waitOutput("两件事都回答\n", held))
	r.closeInput()
	r.waitNil()

	sent := faux.Calls()[0].Messages
	got := []ai.Message{sent[len(sent)-2], sent[len(sent)-1]}
	want := []ai.Message{ai.UserMessage{Text: "插话"}, ai.UserMessage{Text: "Fix the typos in 第3章."}}
	if !slices.Equal(got, want) {
		t.Errorf("request ends with %#v, want the steered line, then the expanded template", got)
	}
}

func TestInteractiveSteeredSkillThatCannotBeReadIsNotSent(t *testing.T) {
	faux := ai.NewFaux(text("说完了"))
	g := newGatedModel(faux, "1:start")
	r := startInteractive(t, context.Background(), skillsSession(t, g.Stream))

	r.write("讲个故事\n")
	r.waitReached(g, "1:start")
	// skillsSession lists release-notes without writing its file.
	r.write("/skill:release-notes\n")
	r.waitOutput("[出错] harness: /skill:release-notes: ", 0)
	r.releaseModel(g)
	r.waitOutput("> ", r.waitOutput("说完了\n", 0))
	r.closeInput()
	r.waitNil()

	if n := len(faux.Calls()); n != 1 {
		t.Errorf("model called %d times, want 1: the failed expansion is not steered", n)
	}
}

func TestInteractiveSkillsAndPromptsIgnoreExtraWords(t *testing.T) {
	faux := ai.NewFaux()
	r := startInteractive(t, context.Background(), skillsSession(t, faux.Stream))

	r.write("/skills all\n")
	at := r.waitOutput("> ", r.waitOutput("Review a chapter.\n", 0))
	r.write("/prompts all\n")
	r.waitOutput("> ", r.waitOutput("Fix the typos in $1.\n", at))
	r.closeInput()
	r.waitNil()

	if n := len(faux.Calls()); n != 0 {
		t.Errorf("model called %d times, want 0", n)
	}
}

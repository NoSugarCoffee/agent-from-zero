// Command demo runs the harness offline against a scripted model: it prints the
// system prompt a session builds from AGENTS.md, lets the agent edit and run a
// shell script while printing every event, and answers one prompt in print mode.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"afz/agent"
	"afz/ai"
	"afz/harness"
	"afz/modes"
	"afz/tools"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	tmp, err := os.MkdirTemp("", "afz-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	// On macOS the temp dir is reached through a symlink and OS errors name the
	// resolved path; resolving once means one replacement hides every spelling.
	dir, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("用中文回答。\n"), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "hello.sh"), []byte("echo hello\n"), 0o644); err != nil {
		return err
	}
	// The real temp path differs on every run; showing /work keeps the output identical.
	out := &pathMasker{w: os.Stdout, path: dir, mask: "/work"}

	editFaux := ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"hello.sh"}`)}),
		ai.FauxMessage(ai.ToolCall{ID: "call_2", Name: "edit", Arguments: []byte(`{"path":"hello.sh","oldText":"hello","newText":"你好"}`)}),
		ai.FauxMessage(ai.ToolCall{ID: "call_3", Name: "bash", Arguments: []byte(`{"command":"sh hello.sh"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "改好了，运行输出是：你好"}),
	)
	s, err := newSession(dir, editFaux)
	if err != nil {
		return err
	}

	fmt.Fprintln(out, "== 系统提示词 ==")
	fmt.Fprintln(out, s.SystemPrompt())

	fmt.Fprintln(out)
	fmt.Fprintln(out, "== 改一个文件，再运行它 ==")
	printer := &eventPrinter{out: out}
	s.Subscribe(printer.print)
	if err := s.Prompt(context.Background(), "把 hello.sh 里的 hello 改成你好，再运行它"); err != nil {
		return err
	}
	var roles []string
	for _, m := range s.Messages() {
		roles = append(roles, string(m.Role()))
	}
	fmt.Fprintf(out, "对话：%s\n", strings.Join(roles, " "))
	script, err := os.ReadFile(filepath.Join(dir, "hello.sh"))
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "hello.sh 现在是：%s", script)

	fmt.Fprintln(out)
	fmt.Fprintln(out, "== 一次性输出 ==")
	printFaux := ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "bash", Arguments: []byte(`{"command":"sh hello.sh"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "hello.sh 打印一行：你好"}),
	)
	printSession, err := newSession(dir, printFaux)
	if err != nil {
		return err
	}
	return modes.RunPrint(context.Background(), printSession, "hello.sh 会打印什么？", out)
}

func newSession(dir string, faux *ai.Faux) (*harness.AgentSession, error) {
	return harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         faux.Stream,
		Tools:          tools.Coding(dir),
		ContextCeiling: dir,
	})
}

// pathMasker replaces a path in everything written through it. Every write
// here is one whole line, so the path never spans two writes.
type pathMasker struct {
	w          io.Writer
	path, mask string
}

func (m *pathMasker) Write(p []byte) (int, error) {
	if _, err := io.WriteString(m.w, strings.ReplaceAll(string(p), m.path, m.mask)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// eventPrinter prints one line per event. Updates arrive in long runs, so it
// folds each run into a single line.
type eventPrinter struct {
	out     io.Writer
	inTurn  bool
	updates int
}

func (p *eventPrinter) print(e agent.AgentEvent) {
	if _, ok := e.(agent.MessageUpdate); ok {
		p.updates++
		return
	}
	if p.updates > 0 {
		p.line(fmt.Sprintf("message_update       共 %d 个", p.updates))
		p.updates = 0
	}

	switch e := e.(type) {
	case agent.TurnStart:
		p.inTurn = false
		p.line("turn_start")
		p.inTurn = true
		return
	case agent.TurnEnd:
		p.inTurn = false
		p.line(fmt.Sprintf("turn_end             工具结果 %d 条", len(e.ToolResults)))
		return
	}
	p.line(describe(e))
}

func (p *eventPrinter) line(text string) {
	if p.inTurn {
		text = "  " + text
	}
	fmt.Fprintln(p.out, text)
}

func describe(e agent.AgentEvent) string {
	name := fmt.Sprintf("%-20s", e.Type())
	switch e := e.(type) {
	case agent.MessageStart:
		return fmt.Sprintf("%s 角色=%s", name, e.Message.Role())
	case agent.MessageEnd:
		return fmt.Sprintf("%s 角色=%s", name, e.Message.Role())
	case agent.ToolExecutionStart:
		return fmt.Sprintf("%s id=%s name=%s", name, e.ToolCallID, e.ToolName)
	case agent.ToolExecutionEnd:
		return fmt.Sprintf("%s id=%s name=%s is_error=%t", name, e.ToolCallID, e.ToolName, e.Result.IsError)
	case agent.AgentEnd:
		return fmt.Sprintf("%s 新增消息 %d 条", name, len(e.Messages))
	}
	return e.Type()
}

// Command demo runs the harness offline against a scripted model: it prints the
// system prompt a session builds from AGENTS.md, lets the agent edit and run a
// shell script while printing each tool call and its result, and answers one
// prompt in print mode.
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
	s.Subscribe(func(e agent.AgentEvent) { printToolTraffic(out, e) })
	if err := s.Prompt(context.Background(), "把 hello.sh 里的 hello 改成你好，再运行它"); err != nil {
		return err
	}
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

// printToolTraffic prints what the model asked each tool to do, what came
// back, and the model's answer, as the events arrive.
func printToolTraffic(out io.Writer, e agent.AgentEvent) {
	switch e := e.(type) {
	case agent.ToolExecutionStart:
		fmt.Fprintf(out, "[工具] %s %s\n", e.ToolName, e.Args)
	case agent.ToolExecutionEnd:
		tag := "[结果]"
		if e.Result.IsError {
			tag = "[出错]"
		}
		fmt.Fprintf(out, "%s %s\n", tag, firstLine(e.Result.Text))
	case agent.MessageEnd:
		if m, ok := e.Message.(ai.AssistantMessage); ok && m.Text() != "" {
			fmt.Fprintf(out, "[回答] %s\n", m.Text())
		}
	}
}

// firstLine keeps a tool result to one line; … marks that more followed.
func firstLine(text string) string {
	first, _, more := strings.Cut(strings.TrimRight(text, "\n"), "\n")
	if more {
		return first + "…"
	}
	return first
}

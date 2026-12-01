// Command demo runs the modes offline against a scripted model. By default it
// answers one prompt in JSON mode and prints every event as a line of JSON.
// With -i it starts the interactive mode on a fake model that answers slowly
// enough to try a steering line or Ctrl+C mid-answer.
package main

import (
	"context"
	"flag"
	"fmt"
	"iter"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"afz/ai"
	"afz/harness"
	"afz/modes"
	"afz/tools"
)

func main() {
	interactive := flag.Bool("i", false, "start the interactive mode on a fake model")
	flag.Parse()
	if err := run(*interactive); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(interactive bool) error {
	tmp, err := os.MkdirTemp("", "afz-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	// On macOS the temp dir is reached through a symlink and the system prompt
	// names the resolved path; resolving once means one replacement hides every spelling.
	dir, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "hello.sh"), []byte("echo hello\n"), 0o644); err != nil {
		return err
	}
	if interactive {
		return runInteractive(dir)
	}

	faux := ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"hello.sh"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "hello.sh 只有一行：echo hello，运行它会打印 hello。"}),
	)
	s, err := newSession(dir, maskPath(faux.Stream, dir))
	if err != nil {
		return err
	}
	fmt.Println("== JSON 模式 ==")
	return modes.RunJSON(context.Background(), s, "hello.sh 是做什么的？", os.Stdout)
}

func newSession(dir string, stream ai.StreamFunc) (*harness.AgentSession, error) {
	return harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         stream,
		Tools:          tools.Coding(dir),
		ContextCeiling: dir,
	})
}

// maskPath shows the model /work instead of the temp dir. The faux model counts
// the system prompt into the usage it reports, and the real temp path differs
// in length from run to run and machine to machine.
func maskPath(stream ai.StreamFunc, dir string) ai.StreamFunc {
	return func(ctx context.Context, req ai.Context) iter.Seq[ai.AssistantEvent] {
		req.SystemPrompt = strings.ReplaceAll(req.SystemPrompt, dir, "/work")
		return stream(ctx, req)
	}
}

func runInteractive(dir string) error {
	model := &slowModel{
		answers: []ai.AssistantMessage{
			ai.FauxMessage(ai.TextContent{Text: "你好！我是离线的演示模型，回答都是写好的。趁我还在说，输入一行试试插话，或者按 Ctrl+C 打断我。"}),
			ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"hello.sh"}`)}),
			ai.FauxMessage(ai.TextContent{Text: "写好的回答用完了，下一句从头开始。输入 /quit 退出。"}),
		},
		afterTool: ai.FauxMessage(ai.TextContent{Text: "看过了：hello.sh 只有一行 echo hello，运行它会打印 hello。"}),
	}
	s, err := newSession(dir, model.Stream)
	if err != nil {
		return err
	}
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	fmt.Println("== 交互模式（假模型）==")
	return modes.RunInteractive(context.Background(), s, modes.InteractiveOptions{
		In:        os.Stdin,
		Out:       os.Stdout,
		Interrupt: interrupts,
	})
}

// slowModel answers with its scripted answers in turn, starting over after the
// last, and waits 40 ms before every event. A request that ends with a tool
// result gets afterTool instead, so an aborted tool call cannot leave the
// answer about its result to the next prompt.
type slowModel struct {
	mu        sync.Mutex
	next      int
	answers   []ai.AssistantMessage
	afterTool ai.AssistantMessage
}

func (m *slowModel) Stream(ctx context.Context, req ai.Context) iter.Seq[ai.AssistantEvent] {
	answer := m.afterTool
	if _, ok := req.Messages[len(req.Messages)-1].(ai.ToolResultMessage); !ok {
		m.mu.Lock()
		answer = m.answers[m.next%len(m.answers)]
		m.next++
		m.mu.Unlock()
	}
	events := ai.NewFaux(answer).Stream(ctx, req)
	return func(yield func(ai.AssistantEvent) bool) {
		for e := range events {
			// An abort cuts the pause short; the faux model then ends the stream aborted.
			select {
			case <-time.After(40 * time.Millisecond):
			case <-ctx.Done():
			}
			if !yield(e) {
				return
			}
		}
	}
}

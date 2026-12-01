// Command demo shows sessions offline against a scripted model. By default it
// saves a conversation to a session file, continues it from the file in a new
// session object, and branches from an earlier entry. With -i it starts the
// interactive mode on a fake model that answers slowly enough to try a steering
// line or Ctrl+C mid-answer; the session lives in memory, so /tree and /branch
// can be tried without leaving a file behind.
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

	path := filepath.Join(dir, "sessions", "demo.jsonl")

	fmt.Println("== 第一次运行 ==")
	first, err := harness.OpenSession(path)
	if err != nil {
		return err
	}
	s, err := newSession(dir, maskPath(ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"hello.sh"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "hello.sh 只有一行：echo hello，运行它会打印 hello。"}),
	).Stream, dir), first)
	if err != nil {
		return err
	}
	if err := s.Prompt(context.Background(), "hello.sh 是做什么的？"); err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fmt.Println("会话文件：")
	os.Stdout.Write(data)

	fmt.Println()
	fmt.Println("== 退出，再启动，继续 ==")
	// Nothing of the first session object is reused: the file is all that carries over.
	reopened, err := harness.OpenSession(path)
	if err != nil {
		return err
	}
	faux := ai.NewFaux(
		ai.FauxMessage(ai.TextContent{Text: "在终端里输入 sh hello.sh。"}),
		ai.FauxMessage(ai.TextContent{Text: "可以，把 echo hello 改成 echo 你好。"}),
	)
	s, err = newSession(dir, maskPath(faux.Stream, dir), reopened)
	if err != nil {
		return err
	}
	if err := s.Prompt(context.Background(), "怎么运行它？"); err != nil {
		return err
	}
	sent := faux.Calls()[0].Messages
	var roles []string
	for _, m := range sent {
		roles = append(roles, string(m.Role()))
	}
	fmt.Printf("模型这一次收到了 %d 条消息：%s\n", len(sent), strings.Join(roles, "、"))

	fmt.Println()
	fmt.Println("== 从较早的记录分支 ==")
	fmt.Println("回到第一轮的最后一条助手消息（记录 4），换一个问题。")
	if err := s.Branch("4"); err != nil {
		return err
	}
	if err := s.Prompt(context.Background(), "能让它打印「你好」吗？"); err != nil {
		return err
	}
	fmt.Print(harness.RenderTree(s.SessionManager()))
	return nil
}

func newSession(dir string, stream ai.StreamFunc, session *harness.SessionManager) (*harness.AgentSession, error) {
	return harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         stream,
		Tools:          tools.Coding(dir),
		ContextCeiling: dir,
		Session:        session,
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
			ai.FauxMessage(ai.TextContent{Text: "你好！我是离线的演示模型，回答都是写好的，每一小段之间会停一会儿，好让你来得及动手。趁我还在说，输入一行再回车，试试插话：它会在这一轮结束后送到。也可以按 Ctrl+C 打断我，打断之后还能接着聊。"}),
			ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"hello.sh"}`)}),
			ai.FauxMessage(ai.TextContent{Text: "写好的回答用完了，下一句会从头开始。顺便说一下：插话会排在队列里，等这一轮结束再送到；Ctrl+C 只打断当前这次回答，不会退出程序；空闲时再按一次 Ctrl+C，或者输入 /quit，才会结束。"}),
		},
		afterTool: ai.FauxMessage(ai.TextContent{Text: "看过了：hello.sh 只有一行，内容是 echo hello，运行它会在终端打印 hello。刚才的 [工具] 和 [结果] 两行，就是我调用 read 工具读文件、拿回结果的过程。读完之后，我才根据结果写出这段回答。"}),
	}
	s, err := newSession(dir, model.Stream, harness.InMemorySession())
	if err != nil {
		return err
	}
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	fmt.Println("== 交互模式（假模型，会话只在内存里，可以试 /tree 和 /branch <id>）==")
	return modes.RunInteractive(context.Background(), s, modes.InteractiveOptions{
		In:        os.Stdin,
		Out:       os.Stdout,
		Interrupt: interrupts,
	})
}

// eventPause makes a run of the interactive demo last several seconds, long
// enough for a person to type a steering line or press Ctrl+C mid-answer.
const eventPause = 300 * time.Millisecond

// slowModel answers with its scripted answers in turn, starting over after the
// last, and waits eventPause before every event. A request that ends with a tool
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
			case <-time.After(eventPause):
			case <-ctx.Done():
			}
			if !yield(e) {
				return
			}
		}
	}
}

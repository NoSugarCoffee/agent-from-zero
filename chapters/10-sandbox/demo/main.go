// Command demo shows extensions offline against a scripted model. By default it
// runs four short sessions with the hello and protectedpaths extensions: a tool
// an extension adds, a write the guard blocks, a command the user runs with "!",
// and a slash command. With -i it starts the interactive mode on a fake model
// that answers slowly enough to try a steering line or Ctrl+C mid-answer, with
// the same two extensions; try "/hello 铁头" or "!cat hello.sh".
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"iter"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"afz/agent"
	"afz/ai"
	"afz/env"
	"afz/extensions/hello"
	"afz/extensions/protectedpaths"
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
	dir, err := os.MkdirTemp("", "afz-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "hello.sh"), []byte("echo hello\n"), 0o644); err != nil {
		return err
	}
	if interactive {
		return runInteractive(dir)
	}
	ctx := context.Background()

	fmt.Println("== 扩展加的工具 ==")
	s, err := newSession(dir, ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "hello", Arguments: []byte(`{"name":"铁头"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "打过招呼了。"}),
	).Stream)
	if err != nil {
		return err
	}
	fmt.Println(toolsSection(s.SystemPrompt()))
	s.Subscribe(printEvent)
	if err := s.Prompt(ctx, "跟铁头打个招呼"); err != nil {
		return err
	}

	fmt.Println()
	fmt.Println("== 被拦下的写入 ==")
	s, err = newSession(dir, ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "write", Arguments: []byte(`{"path":".env","content":"KEY=1\n"}`)}),
		ai.FauxMessage(ai.TextContent{Text: ".env 受保护，我没有写进去。"}),
	).Stream)
	if err != nil {
		return err
	}
	s.Subscribe(printEvent)
	if err := s.Prompt(ctx, "把 KEY=1 写进 .env"); err != nil {
		return err
	}
	exists := "存在"
	if _, err := os.Stat(filepath.Join(dir, ".env")); errors.Is(err, os.ErrNotExist) {
		exists = "不存在"
	}
	fmt.Println(".env " + exists)

	fmt.Println()
	fmt.Println("== 你自己跑的命令 ==")
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "它打印 hello。"}))
	s, err = newSession(dir, faux.Stream)
	if err != nil {
		return err
	}
	fmt.Println("> !cat hello.sh")
	result, err := s.RunBash(ctx, "cat hello.sh")
	if err != nil {
		return err
	}
	fmt.Print(result.Output)
	if err := s.Prompt(ctx, "这个脚本做什么？"); err != nil {
		return err
	}
	var roles []string
	for _, m := range s.Messages() {
		roles = append(roles, string(m.Role()))
	}
	fmt.Printf("对话里的消息：%s\n", strings.Join(roles, "、"))
	fmt.Println("模型这一次收到的消息：")
	for _, m := range faux.Calls()[0].Messages {
		fmt.Printf("  %s：%s\n", m.Role(), firstLine(m))
	}

	fmt.Println()
	fmt.Println("== 命令 ==")
	faux = ai.NewFaux()
	s, err = newSession(dir, faux.Stream)
	if err != nil {
		return err
	}
	s.BindUI(printUI{})
	fmt.Println("> /hello 铁头")
	if err := s.Prompt(ctx, "/hello 铁头"); err != nil {
		return err
	}
	fmt.Printf("模型被请求了 %d 次\n", len(faux.Calls()))
	return nil
}

func newSession(dir string, stream ai.StreamFunc) (*harness.AgentSession, error) {
	local, err := env.NewLocal(dir)
	if err != nil {
		return nil, err
	}
	return harness.CreateAgentSession(harness.SessionOptions{
		Cwd:            dir,
		Stream:         stream,
		Tools:          tools.Coding(local),
		ContextCeiling: dir,
		Session:        harness.InMemorySession(),
		Extensions:     []harness.Extension{hello.Extension, protectedpaths.New()},
		Env:            local,
	})
}

// toolsSection returns the <tools> block of a system prompt; the rest names the temp dir.
func toolsSection(systemPrompt string) string {
	start := strings.Index(systemPrompt, "<tools>")
	end := strings.Index(systemPrompt, "</tools>") + len("</tools>")
	return systemPrompt[start:end]
}

// printEvent shows a run the way the interactive mode does: tool calls, their results and the answer.
func printEvent(e agent.AgentEvent) {
	switch e := e.(type) {
	case agent.ToolExecutionStart:
		fmt.Printf("[工具] %s %s\n", e.ToolName, e.Args)
	case agent.ToolExecutionEnd:
		tag := "[结果]"
		if e.Result.IsError {
			tag = "[出错]"
		}
		fmt.Println(tag, e.Result.Text)
	case agent.MessageEnd:
		if m, ok := e.Message.(ai.AssistantMessage); ok && m.Text() != "" {
			fmt.Println("[回答]", m.Text())
		}
	}
}

// firstLine is the first line of a message's text.
func firstLine(m ai.Message) string {
	var text string
	switch m := m.(type) {
	case ai.UserMessage:
		text = m.Text
	case ai.AssistantMessage:
		text = m.Text()
	case ai.ToolResultMessage:
		text = m.Text
	}
	first, _, _ := strings.Cut(text, "\n")
	return first
}

// printUI is the UI of the demo: every notification becomes a line.
type printUI struct{}

func (printUI) Notify(message string) { fmt.Println("[通知]", message) }

func runInteractive(dir string) error {
	model := &slowModel{
		answers: []ai.AssistantMessage{
			ai.FauxMessage(ai.TextContent{Text: "你好！我是离线的演示模型，回答都是写好的，每一小段之间会停一会儿，好让你来得及动手。趁我还在说，输入一行再回车，试试插话：它会在这一轮结束后送到。也可以按 Ctrl+C 打断我，打断之后还能接着聊。"}),
			ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"hello.sh"}`)}),
			ai.FauxMessage(ai.TextContent{Text: "写好的回答用完了，下一句会从头开始。顺便说一下：插话会排在队列里，等这一轮结束再送到；Ctrl+C 只打断当前这次回答，不会退出程序；空闲时再按一次 Ctrl+C，或者输入 /quit，才会结束。"}),
		},
		afterTool: ai.FauxMessage(ai.TextContent{Text: "看过了：hello.sh 只有一行，内容是 echo hello，运行它会在终端打印 hello。刚才的 [工具] 和 [结果] 两行，就是我调用 read 工具读文件、拿回结果的过程。读完之后，我才根据结果写出这段回答。"}),
	}
	s, err := newSession(dir, model.Stream)
	if err != nil {
		return err
	}
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	fmt.Println("== 交互模式（假模型，会话只在内存里；可以试 /hello 铁头、!cat hello.sh、/tree 和 /branch <id>）==")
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

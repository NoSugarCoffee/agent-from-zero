// Command demo runs the stateful Agent. By default it replays three scripted
// runs offline (steering, a follow-up, an abort) and prints every event; with
// --real it asks the endpoint named by AFZ_BASE_URL, AFZ_API_KEY and AFZ_MODEL
// to answer a prompt using the read tool, and Ctrl+C aborts the run.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"afz/agent"
	"afz/ai"
	"afz/tools"
)

const defaultPrompt = "读一下 go.mod，告诉我模块名"

func main() {
	useReal := flag.Bool("real", false, "run the agent against the real model named by AFZ_BASE_URL, AFZ_API_KEY and AFZ_MODEL")
	flag.Parse()

	if *useReal {
		prompt := defaultPrompt
		if flag.NArg() > 0 {
			prompt = flag.Arg(0)
		}
		os.Exit(runReal(prompt))
	}
	os.Exit(runScripted())
}

func runScripted() int {
	dir, err := os.MkdirTemp("", "afz-demo-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte("{\"name\":\"demo\",\"version\":\"1.0.0\"}\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	fmt.Println("== 插话 ==")
	steerAgent := newPrintedAgent(ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"package.json"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "name 是 demo，版本号是 1.0.0"}),
	), []agent.Tool{tools.NewRead(dir)})
	steerAgent.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "tool_execution_start" {
			steerAgent.Steer(ai.UserMessage{Text: "顺便告诉我版本号"})
		}
	})
	promptPrinted(steerAgent, "package.json 里有什么？")

	fmt.Println()
	fmt.Println("== 后续消息 ==")
	followUpAgent := newPrintedAgent(ai.NewFaux(
		ai.FauxMessage(ai.TextContent{Text: "我是一个能读文件的助手。"}),
		ai.FauxMessage(ai.TextContent{Text: "能读文件"}),
	), nil)
	followUpAgent.FollowUp(ai.UserMessage{Text: "用四个字总结"})
	promptPrinted(followUpAgent, "介绍一下你自己")

	fmt.Println()
	fmt.Println("== 中断 ==")
	longFaux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "从前有座山，山里有座庙，庙里有个老和尚在给小和尚讲故事。"}))
	longFaux.ChunkRunes = 2
	abortAgent := newPrintedAgent(longFaux, nil)
	// Aborting at a fixed event, not on a timer, keeps the output the same on every run.
	updates := 0
	abortAgent.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "message_update" {
			updates++
			if updates == 3 {
				abortAgent.Abort()
			}
		}
	})
	promptPrinted(abortAgent, "讲个故事")
	messages := abortAgent.Messages()
	last := messages[len(messages)-1].(ai.AssistantMessage)
	fmt.Printf("结束原因=%s 已收到文本=%q\n", last.StopReason, last.Text())
	return 0
}

func newPrintedAgent(faux *ai.Faux, toolset []agent.Tool) *agent.Agent {
	a := agent.NewAgent(agent.AgentOptions{SystemPrompt: "你是助手", Tools: toolset, Messages: nil, Stream: faux.Stream})
	printer := &eventPrinter{}
	a.Subscribe(printer.print)
	return a
}

// promptPrinted runs one prompt, then prints the roles of the whole transcript.
func promptPrinted(a *agent.Agent, prompt string) {
	if err := a.Prompt(context.Background(), ai.UserMessage{Text: prompt}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	var roles []string
	for _, m := range a.Messages() {
		roles = append(roles, string(m.Role()))
	}
	fmt.Printf("对话：%s\n", strings.Join(roles, " "))
}

// eventPrinter prints one line per event. Updates arrive in long runs, so it
// folds each run into a single line.
type eventPrinter struct {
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
	fmt.Println(text)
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

func runReal(prompt string) int {
	cfg, err := ai.OpenAIConfigFromEnv(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	a := agent.NewAgent(agent.AgentOptions{
		SystemPrompt: "",
		Tools:        []agent.Tool{tools.NewRead(".")},
		Messages:     nil,
		Stream:       ai.NewOpenAI(cfg),
	})
	a.Subscribe(func(e agent.AgentEvent) {
		switch e := e.(type) {
		case agent.MessageUpdate:
			if delta, ok := e.AssistantEvent.(ai.EventTextDelta); ok {
				fmt.Print(delta.Delta)
			}
		case agent.MessageEnd:
			if m, ok := e.Message.(ai.AssistantMessage); ok && m.Text() != "" {
				fmt.Println()
			}
		case agent.ToolExecutionStart:
			fmt.Printf("调用    id=%s name=%s arguments=%s\n", e.ToolCallID, e.ToolName, e.Args)
		}
	})

	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	go func() {
		<-interrupts
		a.Abort()
		// Restore the default handler so a second Ctrl+C ends the process even if the abort hangs.
		signal.Stop(interrupts)
	}()

	if err := a.Prompt(context.Background(), ai.UserMessage{Text: prompt}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	messages := a.Messages()
	last := messages[len(messages)-1].(ai.AssistantMessage)
	fmt.Printf("结束原因=%s\n", last.StopReason)
	if last.StopReason == ai.StopReasonError {
		fmt.Fprintln(os.Stderr, last.ErrorMessage)
		return 1
	}
	return 0
}

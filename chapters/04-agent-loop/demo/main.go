// Command demo runs the agent loop. By default it replays two scripted runs
// offline and prints every event; with --real it asks the endpoint named by
// AFZ_BASE_URL, AFZ_API_KEY and AFZ_MODEL to answer a prompt using the read tool.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"afz/agent"
	"afz/ai"
	"afz/tools"
)

const defaultPrompt = "读一下 go.mod，告诉我模块名"

func main() {
	useReal := flag.Bool("real", false, "run the loop against the real model named by AFZ_BASE_URL, AFZ_API_KEY and AFZ_MODEL")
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

	fmt.Println("== 读文件再回答 ==")
	readFaux := ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"package.json"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "里面有 name 和 version"}),
	)
	runPrinted(readFaux, []agent.Tool{tools.NewRead(dir)}, "package.json 里有什么？", func(agent.AgentEvent) {})

	fmt.Println()
	fmt.Println("== 两个工具并行 ==")
	release := make(chan struct{})
	slow := agent.NewTool("slow", "Wait until the demo releases it.", []byte(`{"type":"object"}`),
		func(ctx context.Context, args struct{}) (string, error) {
			<-release
			return "slow 完成", nil
		})
	fast := agent.NewTool("fast", "Finish at once.", []byte(`{"type":"object"}`),
		func(ctx context.Context, args struct{}) (string, error) {
			return "fast 完成", nil
		})
	parallelFaux := ai.NewFaux(
		ai.FauxMessage(
			ai.ToolCall{ID: "a", Name: "slow", Arguments: []byte(`{}`)},
			ai.ToolCall{ID: "b", Name: "fast", Arguments: []byte(`{}`)},
		),
		ai.FauxMessage(ai.TextContent{Text: "两个都完成了"}),
	)
	// slow is released only after fast's end event is out, so the end order is always b, a.
	runPrinted(parallelFaux, []agent.Tool{slow, fast}, "同时运行 slow 和 fast", func(e agent.AgentEvent) {
		if end, ok := e.(agent.ToolExecutionEnd); ok && end.ToolCallID == "b" {
			close(release)
		}
	})
	return 0
}

func runPrinted(faux *ai.Faux, toolset []agent.Tool, prompt string, also agent.EventSink) {
	printer := &eventPrinter{}
	agent.RunAgentLoop(context.Background(), []agent.AgentMessage{ai.UserMessage{Text: prompt}},
		agent.AgentContext{SystemPrompt: "你是助手", Tools: toolset},
		agent.LoopConfig{Stream: faux.Stream}, func(e agent.AgentEvent) {
			printer.print(e)
			also(e)
		})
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
	added := agent.RunAgentLoop(context.Background(), []agent.AgentMessage{ai.UserMessage{Text: prompt}},
		agent.AgentContext{Tools: []agent.Tool{tools.NewRead(".")}},
		agent.LoopConfig{Stream: ai.NewOpenAI(cfg)},
		func(e agent.AgentEvent) {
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

	if last, ok := added[len(added)-1].(ai.AssistantMessage); ok &&
		(last.StopReason == ai.StopReasonError || last.StopReason == ai.StopReasonAborted) {
		fmt.Fprintln(os.Stderr, last.ErrorMessage)
		return 1
	}
	return 0
}

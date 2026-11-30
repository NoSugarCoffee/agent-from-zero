// Command demo runs the read tool. By default it executes two scripted calls
// offline; with --real it asks the endpoint named by AFZ_BASE_URL, AFZ_API_KEY
// and AFZ_MODEL to call the tool.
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

func main() {
	useReal := flag.Bool("real", false, "ask the real model named by AFZ_BASE_URL, AFZ_API_KEY and AFZ_MODEL to read go.mod")
	flag.Parse()

	if *useReal {
		os.Exit(runReal())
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

	toolset := []agent.Tool{tools.NewRead(dir)}
	calls := []ai.ToolCall{
		{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"package.json"}`)},
		{ID: "call_2", Name: "read", Arguments: []byte(`{}`)},
	}
	for i, call := range calls {
		if i > 0 {
			fmt.Println()
		}
		fmt.Printf("调用    id=%s name=%s arguments=%s\n", call.ID, call.Name, call.Arguments)
		printResult(agent.RunToolCall(context.Background(), toolset, call))
	}
	return 0
}

func runReal() int {
	cfg, err := ai.OpenAIConfigFromEnv(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	toolset := []agent.Tool{tools.NewRead(".")}
	req := ai.Context{
		Messages: []ai.Message{ai.UserMessage{Text: "读一下 go.mod"}},
		Tools:    agent.Declarations(toolset),
	}

	var final ai.AssistantMessage
	for event := range ai.NewOpenAI(cfg)(context.Background(), req) {
		switch e := event.(type) {
		case ai.EventDone:
			final = e.Message
		case ai.EventError:
			fmt.Fprintln(os.Stderr, e.Message.ErrorMessage)
			return 1
		}
	}

	calls := final.ToolCalls()
	if len(calls) == 0 {
		if text := final.Text(); text != "" {
			fmt.Printf("回复    %s\n", text)
		} else {
			fmt.Println("模型没有返回工具调用。")
		}
	}
	for _, call := range calls {
		fmt.Printf("调用    id=%s name=%s arguments=%s\n", call.ID, call.Name, call.Arguments)
		printResult(agent.RunToolCall(context.Background(), toolset, call))
	}
	fmt.Println()
	fmt.Println("结果还没有送回模型，这是下一章的事。")
	return 0
}

func printResult(result ai.ToolResultMessage) {
	fmt.Printf("结果    tool=%s is_error=%t\n", result.ToolName, result.IsError)
	fmt.Printf("内容    %q\n", result.Text)
}

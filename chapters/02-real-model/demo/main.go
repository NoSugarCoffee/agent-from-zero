// Command demo streams model replies and prints every stream event.
// By default it talks to a local replay server; with --real it calls the
// endpoint named by AFZ_BASE_URL, AFZ_API_KEY and AFZ_MODEL.
package main

import (
	"context"
	"flag"
	"fmt"
	"iter"
	"os"

	"afz/ai"
	"afz/replay"
)

func main() {
	useReal := flag.Bool("real", false, "call the real model named by AFZ_BASE_URL, AFZ_API_KEY and AFZ_MODEL")
	flag.Parse()

	if *useReal {
		os.Exit(runReal())
	}
	runReplay()
}

func runReplay() {
	baseURL, stop := replay.Serve(replay.TextReply, replay.ToolCallReply)
	defer stop()
	stream := ai.NewOpenAI(ai.OpenAIConfig{BaseURL: baseURL, APIKey: "replay-key", Model: "replay-model"})

	tools := []ai.ToolDeclaration{{
		Name:        "read",
		Description: "读取一个文件",
		Parameters:  []byte(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
	}}
	requests := []ai.Context{
		{SystemPrompt: "你是一个编程助手。", Messages: []ai.Message{ai.UserMessage{Text: "你好"}}},
		{SystemPrompt: "你是一个编程助手。", Messages: []ai.Message{ai.UserMessage{Text: "读一下 package.json"}}, Tools: tools},
	}
	for i, req := range requests {
		if i > 0 {
			fmt.Println()
		}
		printEvents(stream(context.Background(), req))
	}
}

func runReal() int {
	cfg, err := ai.OpenAIConfigFromEnv(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	req := ai.Context{Messages: []ai.Message{ai.UserMessage{Text: "用一句话介绍你自己"}}}
	for event := range ai.NewOpenAI(cfg)(context.Background(), req) {
		switch e := event.(type) {
		case ai.EventTextDelta:
			fmt.Print(e.Delta)
		case ai.EventError:
			fmt.Fprintln(os.Stderr, e.Message.ErrorMessage)
			return 1
		}
	}
	fmt.Println()
	return 0
}

func printEvents(events iter.Seq[ai.AssistantEvent]) {
	var final ai.AssistantMessage
	for event := range events {
		switch e := event.(type) {
		case ai.EventStart:
			fmt.Println("start")
		case ai.EventTextDelta:
			fmt.Printf("text_delta      index=%d delta=%q\n", e.ContentIndex, e.Delta)
		case ai.EventToolCallStart:
			fmt.Printf("toolcall_start  index=%d\n", e.ContentIndex)
		case ai.EventToolCallDelta:
			fmt.Printf("toolcall_delta  index=%d delta=%q\n", e.ContentIndex, e.Delta)
		case ai.EventToolCallEnd:
			fmt.Printf("toolcall_end    index=%d id=%s name=%s arguments=%s\n",
				e.ContentIndex, e.ToolCall.ID, e.ToolCall.Name, e.ToolCall.Arguments)
		case ai.EventDone:
			fmt.Println("done")
			final = e.Message
		case ai.EventError:
			fmt.Printf("error           %s\n", e.Message.ErrorMessage)
			final = e.Message
		}
	}
	fmt.Printf("结束原因：%s\n", final.StopReason)
	fmt.Printf("用量：输入 %d，输出 %d\n", final.Usage.Input, final.Usage.Output)
}

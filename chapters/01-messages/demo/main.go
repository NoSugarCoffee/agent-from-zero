// Command demo replays a scripted model response and prints every stream event.
package main

import (
	"context"
	"fmt"

	"afz/ai"
)

func main() {
	faux := ai.NewFaux(ai.FauxMessage(
		ai.TextContent{Text: "你好，我来读一下文件。"},
		ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"notes.txt"}`)},
	))
	req := ai.Context{
		SystemPrompt: "你是一个编程助手。",
		Messages:     []ai.Message{ai.UserMessage{Text: "读一下 notes.txt"}},
	}

	var final ai.AssistantMessage
	for event := range faux.Stream(context.Background(), req) {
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

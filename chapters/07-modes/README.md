# 第 7 章 两种界面：交互式终端与 JSON 事件流

第 6 章的 `afz -p` 是个闷葫芦：agent 读文件、改文件、跑命令的那段时间，屏幕上什么都没有，跑完才吐出一段回答。你想边跑边看它在干什么，想在它读文件的时候补一句，想喊停。另一边，你的编辑器插件和 CI 脚本也想盯着它跑，它们要的不是给人看的文字，是一行一行能解析的数据。给人看，给程序读，是不是得写两个 agent？

![一台标着 AgentSession 的大机器有三个出口：左边吐出长长的纸带，标着 JSON 模式；正面下方的缝里落下一张纸，标着 afz -p；右边开着一扇小窗，标着交互模式，小小的铁头踮着脚往窗里递纸条](illustration/01-one-session-three-windows.png)

不用。两边要的东西，第 5 章的 `Agent` 一直在往外发，就是事件。缺的只是把事件接到不同出口上的那一小段代码，这样一段代码就是一种界面。这一章写两种界面，它们和第 6 章的 `afz -p` 接的是同一个会话。第一种叫 JSON 模式，把每个事件写成一行 JSON，给程序读。第二种叫交互模式，一行一行读你的输入，边跑边显示，按 Ctrl+C 只打断这一次运行，不退出程序。代码已经写好了，先看给程序读的那一种：

```
cd chapters/07-modes
go run ./demo | head -8
```

```
== JSON 模式 ==
{"type":"agent_start"}
{"type":"turn_start"}
{"type":"message_start","message":{"role":"user","text":"hello.sh 是做什么的？"}}
{"type":"message_end","message":{"role":"user","text":"hello.sh 是做什么的？"}}
{"type":"message_start","message":{"role":"assistant","content":[],"stopReason":"","usage":{"input":0,"output":0}}}
{"type":"message_update","assistantEvent":{"type":"toolcall_start","contentIndex":0,"id":"call_1","toolName":"read"}}
{"type":"message_update","assistantEvent":{"type":"toolcall_delta","contentIndex":0,"delta":"{\"pa"}}
signal: broken pipe
```

## 一起读这段输出

头尾两行不算数。第一行 `== JSON 模式 ==` 是 demo 自己打的标题。最后一行 `signal: broken pipe` 也不是 agent 说的：`head` 拿够 8 行就退出了，demo 还要往管道里写，被系统结束，`go run` 把这件事报告了出来。你那边多半也有这一行，不用管它。

中间 7 行，每行是一个 JSON 对象，一个对象是一个事件。`"type"` 后面是事件的名字：`agent_start`、`turn_start`、`message_start`，和第 5 章 demo 打印的是同一批名字。那时每行只打了名字和一两个字段，这里是事件的全部内容。这种一行一个 JSON 对象的格式叫 JSON Lines，也写作 JSONL。读它的程序只要按换行切开，一行一行解析。

第 4、5 行里的 `{"role":"user","text":"hello.sh 是做什么的？"}` 是用户消息。第 6 行是助手消息刚开始的样子，`content` 还是空的。第 7 行，模型开始调用工具：`toolcall_start` 带着这次调用的 `id`（`call_1`）和工具名（`read`）。第 8 行是参数的第一段 `{\"pa`，也就是第 1 章就见过的那半截 `{"pa`。它装在 JSON 字符串里，所以引号前面多了一个反斜杠。

去掉 `head`，看完整的：

```
go run ./demo
```

```demo
== JSON 模式 ==
{"type":"agent_start"}
{"type":"turn_start"}
{"type":"message_start","message":{"role":"user","text":"hello.sh 是做什么的？"}}
{"type":"message_end","message":{"role":"user","text":"hello.sh 是做什么的？"}}
{"type":"message_start","message":{"role":"assistant","content":[],"stopReason":"","usage":{"input":0,"output":0}}}
{"type":"message_update","assistantEvent":{"type":"toolcall_start","contentIndex":0,"id":"call_1","toolName":"read"}}
{"type":"message_update","assistantEvent":{"type":"toolcall_delta","contentIndex":0,"delta":"{\"pa"}}
{"type":"message_update","assistantEvent":{"type":"toolcall_delta","contentIndex":0,"delta":"th\":"}}
{"type":"message_update","assistantEvent":{"type":"toolcall_delta","contentIndex":0,"delta":"\"hel"}}
{"type":"message_update","assistantEvent":{"type":"toolcall_delta","contentIndex":0,"delta":"lo.s"}}
{"type":"message_update","assistantEvent":{"type":"toolcall_delta","contentIndex":0,"delta":"h\"}"}}
{"type":"message_update","assistantEvent":{"type":"toolcall_end","contentIndex":0,"toolCall":{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"hello.sh\"}"}}}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"hello.sh\"}"}],"stopReason":"toolUse","usage":{"input":235,"output":5}}}
{"type":"tool_execution_start","toolCallId":"call_1","toolName":"read","args":"{\"path\":\"hello.sh\"}"}
{"type":"tool_execution_end","toolCallId":"call_1","toolName":"read","result":{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"echo hello\n","isError":false}}
{"type":"message_start","message":{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"echo hello\n","isError":false}}
{"type":"message_end","message":{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"echo hello\n","isError":false}}
{"type":"turn_end","message":{"role":"assistant","content":[{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"hello.sh\"}"}],"stopReason":"toolUse","usage":{"input":235,"output":5}},"toolResults":[{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"echo hello\n","isError":false}]}
{"type":"turn_start"}
{"type":"message_start","message":{"role":"assistant","content":[],"stopReason":"","usage":{"input":0,"output":0}}}
{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":"hell"}}
{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":"o.sh"}}
{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":" 只有一"}}
{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":"行：ec"}}
{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":"ho h"}}
{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":"ello"}}
{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":"，运行它"}}
{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":"会打印 "}}
{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":"hell"}}
{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":"o。"}}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"hello.sh 只有一行：echo hello，运行它会打印 hello。"}],"stopReason":"stop","usage":{"input":238,"output":10}}}
{"type":"turn_end","message":{"role":"assistant","content":[{"type":"text","text":"hello.sh 只有一行：echo hello，运行它会打印 hello。"}],"stopReason":"stop","usage":{"input":238,"output":10}},"toolResults":[]}
{"type":"agent_end","messages":[{"role":"user","text":"hello.sh 是做什么的？"},{"role":"assistant","content":[{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"hello.sh\"}"}],"stopReason":"toolUse","usage":{"input":235,"output":5}},{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"echo hello\n","isError":false},{"role":"assistant","content":[{"type":"text","text":"hello.sh 只有一行：echo hello，运行它会打印 hello。"}],"stopReason":"stop","usage":{"input":238,"output":10}}]}
```

一共 34 行，有几行很长。顺着往下看：

- 第 9 到 12 行是参数剩下的四段：`th":`、`"hel`、`lo.s`、`h"}`，和第 8 行的 `{"pa` 拼起来是 `{"path":"hello.sh"}`。第 13 行的 `toolcall_end` 带着拼好的整个工具调用。
- 第 14 行，`message_end`，助手消息完整了：`content` 里一个 `toolCall`，结束原因 `toolUse`，用量是输入 235、输出 5。这是假模型估的 token 数（第 1 章），235 里大部分是第 6 章的系统提示词。
- 第 15、16 行，`tool_execution_start` 和 `tool_execution_end`：`read` 跑了，结果是 `echo hello\n`。
- 第 17、18 行，一对 `role` 为 `toolResult` 的 `message_start`、`message_end`：工具结果进了对话。第 19 行 `turn_end`，第一轮结束。
- 第 20 行起是第二轮。第 22 到 31 行是 10 个 `text_delta`，每个带一小段字：`hell`、`o.sh`、` 只有一`，一直到 `o。`。第 32 行的 `message_end` 里是拼好的整句回答。
- 最后一行 `agent_end`，带着这次运行加进对话的四条消息。

有两处值得多看一眼。一处在第 13、14 行：`"arguments":"{\"path\":\"hello.sh\"}"`，`arguments` 的值是一个字符串，字符串里装着一段 JSON，而不是直接嵌一个对象。另一处在第 22 到 31 行：每个 `message_update` 只带新到的那一小段，不带到这一刻为止的整条消息，整条消息要等第 32 行的 `message_end`。这两处都是有意这样写的，试验 2 和试验 3 把它们改掉，看会出什么事。

### 让另一个程序来读

这一串事件是给程序读的，那就找个程序来读。下面这一行要用 `jq`，一个处理 JSON 的命令行工具。没装的话跳过，看贴出来的结果就行：

```
go run ./demo | tail -n +2 | jq -r 'select(.assistantEvent.type == "text_delta") | .assistantEvent.delta' | tr -d '\n'
```

```
hello.sh 只有一行：echo hello，运行它会打印 hello。
```

`tail -n +2` 去掉标题那一行，`jq` 挑出 `text_delta` 事件里的 `delta`，`tr` 把换行删掉。拼出来的就是模型的回答。把 `tr` 换成往窗口里画字的代码，就是一个会一段一段出字的界面。它不用知道 agent 的循环怎么转，循环也不知道有人在读。

### 给人用的那一种

```
go run ./demo -i
```

它打印一个标题和一个 `> `，然后停下等你。输入 `你好`，回车。等它说完，再输入 `/quit`，回车：

```
== 交互模式（假模型）==
> 你好
你好！我是离线的演示模型，回答都是写好的，每一小段之间会停一会儿，好让你来得及动手。趁我还在说，输入一行再回车，试试插话：它会在这一轮结束后送到。也可以按 Ctrl+C 打断我，打断之后还能接着聊。
> /quit
```

`> ` 是提示符，表示它闲着，等你说话。`你好` 回车以后，回答一小段一小段地冒出来，每一小段就是刚才 JSON 里的一个 `text_delta`。这个模式背后是另一个假模型：它每发一个事件之前停 300 毫秒，一次回答要说 10 秒左右，好让你来得及在它说话的时候动手。它照着写好的三条台词轮流回答，不看你说了什么。`/quit` 结束程序。

两个模式在 `demo/main.go` 里是这样开始的。JSON 模式：

```go
	fmt.Println("== JSON 模式 ==")
	return modes.RunJSON(context.Background(), s, "hello.sh 是做什么的？", os.Stdout)
```

交互模式：

```go
	fmt.Println("== 交互模式（假模型）==")
	return modes.RunInteractive(context.Background(), s, modes.InteractiveOptions{
		In:        os.Stdin,
		Out:       os.Stdout,
		Interrupt: interrupts,
	})
```

两处的 `s` 是同一种东西：第 6 章的 `harness.CreateAgentSession` 造出来的 `*harness.AgentSession`，工具、系统提示词、循环都在它里面。`RunJSON` 和 `RunInteractive` 就是两种界面，pi 管界面叫 mode，所以它们和第 6 章的 `RunPrint` 一起放在 `modes` 包里。界面用到的会话方法不多：`Prompt` 发一句话，`Subscribe` 看事件，`Steer` 插话，`Abort` 喊停，再加上读对话的 `Messages`，和第 9 步要讲的 `HasQueuedMessages`、`Continue`。

## 动手试七次

下面的试验，每个都写明改哪个文件。每做完一个，在本章目录用 `git restore -- 文件路径` 撤销本次练习的改动，再做下一个。

### 试验 1：删掉一个 `MarshalJSON`

消息是怎么变成 `{"role":"user","text":…}` 的？先看没人管的时候，Go 会把它写成什么。在 `ai/json.go` 里删掉这几行：

```diff
 
-// MarshalJSON writes {"role":"user","text":…}.
-func (m UserMessage) MarshalJSON() ([]byte, error) {
-	return marshalUnescaped(userWire{Role: RoleUser, Text: m.Text})
-}
-
 // MarshalJSON writes {"role":"assistant","content":[…],"stopReason":…,"usage":…}, with
```

运行 `go run ./demo | head -5`：

```
== JSON 模式 ==
{"type":"agent_start"}
{"type":"turn_start"}
{"type":"message_start","message":{"Text":"hello.sh 是做什么的？"}}
{"type":"message_end","message":{"Text":"hello.sh 是做什么的？"}}
signal: broken pipe
```

第 4、5 行的用户消息变成了 `{"Text":"hello.sh 是做什么的？"}`。`role` 没了，`text` 成了大写开头的 `Text`。`UserMessage` 是一个只有 `Text` 字段的结构体。标准库 `encoding/json` 的默认做法，是把结构体每个导出的字段写成一个键，键名照抄字段名。角色是 `Role()` 方法返回的，不是字段，默认做法看不见它。读这一行的程序分不清这句话是谁说的。

刚才删掉的那个方法就是来接管这件事的。一个类型有 `MarshalJSON` 方法，`json.Marshal` 遇到它就不自己动手，而是调用这个方法，拿它返回的字节当结果。改回去（`git restore -- ai/json.go`）。

### 试验 2：参数不是合法的 JSON

`arguments` 为什么是字符串里装 JSON？`"arguments":"{\"path\":\"hello.sh\"}"` 读起来别扭，直接写成 `"arguments":{"path":"hello.sh"}` 不是更好吗？

先让模型发一份坏掉的参数。模型给的参数不保证是合法的 JSON（第 3 章），比如输出到一半被截断，只剩 `{"pa`。在 `demo/main.go` 里把假模型的第一条台词改成这样：

```diff
 	faux := ai.NewFaux(
-		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"hello.sh"}`)}),
+		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"pa`)}),
 		ai.FauxMessage(ai.TextContent{Text: "hello.sh 只有一行：echo hello，运行它会打印 hello。"}),
```

只看两行，`go run ./demo | grep -E 'toolcall_end|tool_execution_end'`：

```
{"type":"message_update","assistantEvent":{"type":"toolcall_end","contentIndex":0,"toolCall":{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"pa"}}}
{"type":"tool_execution_end","toolCallId":"call_1","toolName":"read","result":{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"Invalid arguments for tool read: $: arguments are not valid JSON","isError":true}}
```

第一行里是 `"arguments":"{\"pa"`，半截参数原样写了出来。第二行是工具结果，`isError` 为 `true`，文字是 `Invalid arguments for tool read: $: arguments are not valid JSON`。这是第 3 章的校验在说话，这条结果会交还给模型，运行接着往下走。坏参数没有让任何东西停下。

现在照「更好看」的写法改。`ai/json.go` 里有两处，一处是字段的类型：

```diff
 	// and they must be stored and read back exactly as sent.
-	Arguments string `json:"arguments"`
+	Arguments json.RawMessage `json:"arguments"`
 }
```

一处是填这个字段的地方：

```diff
 func (c ToolCall) MarshalJSON() ([]byte, error) {
-	return marshalUnescaped(toolCallWire{Type: "toolCall", ID: c.ID, Name: c.Name, Arguments: string(c.Arguments)})
+	return marshalUnescaped(toolCallWire{Type: "toolCall", ID: c.ID, Name: c.Name, Arguments: c.Arguments})
 }
```

`json.RawMessage` 是一段已经编码好的 JSON，`json.Marshal` 遇到它就原样嵌进结果里。运行 `go run ./demo`：

```
== JSON 模式 ==
{"type":"agent_start"}
{"type":"turn_start"}
{"type":"message_start","message":{"role":"user","text":"hello.sh 是做什么的？"}}
{"type":"message_end","message":{"role":"user","text":"hello.sh 是做什么的？"}}
{"type":"message_start","message":{"role":"assistant","content":[],"stopReason":"","usage":{"input":0,"output":0}}}
{"type":"message_update","assistantEvent":{"type":"toolcall_start","contentIndex":0,"id":"call_1","toolName":"read"}}
{"type":"message_update","assistantEvent":{"type":"toolcall_delta","contentIndex":0,"delta":"{\"pa"}}
json: error calling MarshalJSON for type *ai.ToolCall: json: error calling MarshalJSON for type *jsontext.Value: unexpected end of JSON input
exit status 1
```

事件流写到第 8 行就断了，程序报错退出。最后的 `unexpected end of JSON input` 说的是：`json.Marshal` 嵌入之前要检查那段字节是不是合法的 JSON，`{"pa` 不是，这个事件就编码失败了。错误信息里类型名的写法随 Go 的版本变，你那边不一定和这里一字不差。

读事件流的程序这时看到的是：工具调用开始了，然后什么都没有了。写成字符串就没有这个问题。字符串里装什么都行，模型发来什么就写什么，读回来一个字节都不差。第 8 章把对话存进文件，用的也是这种写法，存进去的东西得能原样读回来。代价是读的人要多解析一次。把两个文件都改回去（`git restore -- ai/json.go demo/main.go`）。

### 试验 3：每次更新都带上整条消息

`MessageUpdate` 事件在程序里其实带着到这一刻为止的整条助手消息，就是它的 `Message` 字段，只是写成 JSON 时没有写出去。把它写出去试试。改之前先量一下输出有多大，`go run ./demo | wc -c`：

```
    4346
```

4346 个字节。在 `agent/json.go` 里给 `message_update` 加一个字段：

```diff
 	AssistantEvent json.RawMessage `json:"assistantEvent"`
+	Message        ai.Message      `json:"message"`
 }
```

再把它填上：

```diff
 		}
-		return messageUpdateWire{Type: e.Type(), AssistantEvent: update}, nil
+		return messageUpdateWire{Type: e.Type(), AssistantEvent: update, Message: e.Message}, nil
 	case TurnEnd:
```

看其中三行，`go run ./demo | grep text_delta | sed -n '2,4p'`：

```
{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":"o.sh"},"message":{"role":"assistant","content":[{"type":"text","text":"hello.sh"}],"stopReason":"","usage":{"input":0,"output":0}}}
{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":" 只有一"},"message":{"role":"assistant","content":[{"type":"text","text":"hello.sh 只有一"}],"stopReason":"","usage":{"input":0,"output":0}}}
{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":"行：ec"},"message":{"role":"assistant","content":[{"type":"text","text":"hello.sh 只有一行：ec"}],"stopReason":"","usage":{"input":0,"output":0}}}
```

每一行后面都拖着一份 `message`，里面的 `text` 一行比一行长：`hello.sh`、`hello.sh 只有一`、`hello.sh 只有一行：ec`。同样的字发了一遍又一遍。再量一次，`go run ./demo | wc -c`：

```
    7018
```

回答只有一句话，输出已经从 4346 涨到 7018。回答长了会怎样？把 `demo/main.go` 里的回答重复十遍：

```diff
 		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"hello.sh"}`)}),
-		ai.FauxMessage(ai.TextContent{Text: "hello.sh 只有一行：echo hello，运行它会打印 hello。"}),
+		ai.FauxMessage(ai.TextContent{Text: strings.Repeat("hello.sh 只有一行：echo hello，运行它会打印 hello。", 10)}),
 	)
```

`go run ./demo | wc -c`：

```
   57261
```

把 `agent/json.go` 改回去（`git restore -- agent/json.go`），回答还是十倍长，再量：

```
   14555
```

回答长到十倍，只带增量的输出从 4346 涨到 14555，带整条消息的从 7018 涨到 57261。带整条消息时，第 n 个更新要把前面 n 段重发一遍，总量跟着段数的平方涨。只带增量，总量和回答一样长。真实的回答常常有几千字，切成几百上千段。所以 `message_update` 只带增量，要整条消息就等 `message_end`。把 `demo/main.go` 也改回去。

![左边是一摞越往上越长的纸条，最下面三条写着 hello.sh、hello.sh 只有一、hello.sh 只有一行：ec，铁头把它丢在身后，手里只拿着一小张写着 o.sh 的纸条走向信箱](illustration/02-only-the-new-piece.png)

### 试验 4：趁它还在说，插一句

回到交互模式。运行 `go run ./demo -i`，输入 `你好` 回车。趁它还在说，输入 `看看 hello.sh`，回车。你敲的字会夹在它的话中间，屏幕有点乱，不要紧，敲完回车就行。下面是我们这边的屏幕。你的字夹在哪儿，要看你敲得多快：

```
== 交互模式（假模型）==
> 你好
你好！我是离线的演示模型，回答都是写好的，每一小段之间会停一会儿，好让你来得及动手。趁我还在说，看看 hello.sh
(已插话，这一轮结束后送到)
输入一行再回车，试试插话：它会在这一轮结束后送到。也可以按 Ctrl+C 打断我，打断之后还能接着聊。
[工具] read {"path":"hello.sh"}
[结果] echo hello
看过了：hello.sh 只有一行，内容是 echo hello，运行它会在终端打印 hello。刚才的 [工具] 和 [结果] 两行，就是我调用 read 工具读文件、拿回结果的过程。读完之后，我才根据结果写出这段回答。
```

`看看 hello.sh` 落在第三行的行尾，它前面的字是模型说的。回车以后，下一行是 `(已插话，这一轮结束后送到)`：这一行输入没有开始新的运行，它被交给了 `Steer`。模型接着把话说完，这一轮结束。然后没等你再敲什么，第二轮自己开始了。`[工具]` 一行是模型要 `read` 读 `hello.sh`，`[结果]` 一行是读到的内容的第一行，再往下是它看完以后的回答。说完才回到 `> `。

「还能接着聊。」之后屏幕会静两三秒。那是假模型在一段一段地交出工具调用的参数，就是 JSON 模式里那几个 `toolcall_delta`。交互模式只显示文字的增量，参数等拼完了才用 `[工具]` 一行显示。

插的话在哪儿送到，第 5 章讲过：这一轮做完以后，下一次模型请求之前。交互模式没有动这条规矩，它只是把你的一行输入接到了 `Steer` 上。提醒一句，假模型不看你说了什么，它念的是下一条台词，而下一条正好是读 `hello.sh`。

### 试验 5：Ctrl+C 的两个意思

别退出，接着上面的会话。输入 `再说一遍` 回车，它说到一半时按 Ctrl+C。等 `> ` 出来，再按一次 Ctrl+C：

```
> 再说一遍
写好的回答用完了，下一句会从头开始。顺便说一下：插话会排^C在队列里
[已中断]
> ^C
```

`^C` 是终端替你的 Ctrl+C 画出来的。第一个 `^C` 落在回答中间：回答停了，屏幕上多了一行 `[已中断]`，然后是 `> `。`^C` 后面多出来的「在队列里」，是假模型按键那一刻已经拿在手里的一段。程序没有退出，对话也还在，你可以接着说。第二个 `^C` 按在 `> ` 后面，那时它闲着，这一下程序才结束，回到 shell。

同一个键，两个意思：正在运行，就打断这次运行；闲着，就退出。Go 程序默认一收到 Ctrl+C 就整个退出，这里是把它接住了，怎么接的在第 7 步。

![铁头拉下标着 Ctrl+C 的拉杆，左边的传送带停了，挂着 \[已中断\] 的牌子；右边挂着 > 的小窗口还开着灯，没有受影响](illustration/03-stop-this-run.png)

### 试验 6：插的话还没送到，就中断了

插话要等这一轮结束才送到。要是这一轮被你打断了呢？重新运行 `go run ./demo -i`，输入 `你好`，趁它在说，输入 `看看 hello.sh` 回车，紧接着按 Ctrl+C。等 `> ` 出来，输入 `继续` 回车，最后 `/quit`：

```
== 交互模式（假模型）==
> 你好
你好！我是离线的演示模型，回答都是写好的，每一小段之间会看看 hello.sh
(已插话，这一轮结束后送到)
停一会儿，好让你来得及动手。趁我^C还在说，
[已中断]
(有插话还没送到，会和你的下一条消息一起发出)
> 继续
[工具] read {"path":"hello.sh"}
[结果] echo hello
看过了：hello.sh 只有一行，内容是 echo hello，运行它会在终端打印 hello。刚才的 [工具] 和 [结果] 两行，就是我调用 read 工具读文件、拿回结果的过程。读完之后，我才根据结果写出这段回答。
> /quit
```

`[已中断]` 下面多了一行 `(有插话还没送到，会和你的下一条消息一起发出)`。`看看 hello.sh` 还排在队列里。你喊了停，界面就停下等你，不会自作主张替你接着跑。等你输入 `继续`，两句话一起发了出去，先是 `看看 hello.sh`，再是 `继续`，和你敲的先后一样。模型的反应是去读文件。

### 试验 7：运行结束那一刻提交的一行

还有一个更窄的时机。循环在每一轮结束时看一眼插话队列，最后一轮也看，然后发 `agent_end`，运行结束。要是你的一行正好在最后那一眼之后、运行结束之前到，会怎样？这时界面还认为正在运行，会把它交给 `Steer`，可循环不会再来取了。第 5 章的试验 2 见过这种来晚了的插话。

这个空当只有一眨眼，手敲撞不上，所以我们用一个监听器把它撑开到 5 秒。在 `demo/main.go` 的 `runInteractive` 里加几行，文件开头的 `import` 里再加一行 `"afz/agent"`：

```diff
 	}
+	var cue sync.Once
+	s.Subscribe(func(e agent.AgentEvent) {
+		if e.Type() == "agent_end" {
+			cue.Do(func() {
+				fmt.Println("现在输入第二句")
+				time.Sleep(5 * time.Second)
+			})
+		}
+	})
 	interrupts := make(chan os.Signal, 1)
```

这个监听器比 `RunInteractive` 的监听器登记得早，第一次收到 `agent_end` 时，它先打印提示，再停 5 秒。再把交互模式里处理这种情况的两行注释掉，`modes/interactive.go`：

```diff
 			if err == nil && !endedBadly(s.Messages()) && queued {
-				start(s.Continue)
-				continue
+				// start(s.Continue)
+				// continue
 			}
```

运行 `go run ./demo -i`，输入 `你好`，看到 `现在输入第二句` 后，在 5 秒内输入 `第二句` 并回车，然后等 `> ` 出来，再输入 `第三句` 回车：

```
== 交互模式（假模型）==
> 你好
你好！我是离线的演示模型，回答都是写好的，每一小段之间会停一会儿，好让你来得及动手。趁我还在说，输入一行再回车，试试插话：它会在这一轮结束后送到。也可以按 Ctrl+C 打断我，打断之后还能接着聊。
现在输入第二句
第二句
(已插话，这一轮结束后送到)
(有插话还没送到，会和你的下一条消息一起发出)
> 第三句
[工具] read {"path":"hello.sh"}
[结果] echo hello
看过了：hello.sh 只有一行，内容是 echo hello，运行它会在终端打印 hello。刚才的 [工具] 和 [结果] 两行，就是我调用 read 工具读文件、拿回结果的过程。读完之后，我才根据结果写出这段回答。
> /quit
```

`第二句` 被当成插话收下了，接着是一行 `(有插话还没送到，会和你的下一条消息一起发出)`，然后回到 `> `。它没有送给模型，就那么搁着。你不再说话，它就一直搁着。直到 `第三句` 回车，它才跟着一起发出去。你说了话，对方没反应，要再说一句才有动静，这样的界面没法用。

![标着 agent_end 的卷帘门刚拉下来，铁头刚把写着「第二句」的纸条放进门外标着 Steer 的托盘，嘴张成小圆圈，指着关上的门：里面没人会再来取](illustration/04-a-moment-too-late.png)

把 `modes/interactive.go` 改回去（`git restore -- modes/interactive.go`），监听器留着，再来一遍。这次输入 `你好`，看到同一条提示再输入 `第二句`：

```
== 交互模式（假模型）==
> 你好
你好！我是离线的演示模型，回答都是写好的，每一小段之间会停一会儿，好让你来得及动手。趁我还在说，输入一行再回车，试试插话：它会在这一轮结束后送到。也可以按 Ctrl+C 打断我，打断之后还能接着聊。
现在输入第二句
第二句
(已插话，这一轮结束后送到)
[工具] read {"path":"hello.sh"}
[结果] echo hello
看过了：hello.sh 只有一行，内容是 echo hello，运行它会在终端打印 hello。刚才的 [工具] 和 [结果] 两行，就是我调用 read 工具读文件、拿回结果的过程。读完之后，我才根据结果写出这段回答。
> /quit
```

这回 `第二句` 没有搁着。运行一结束，界面发现队列里还有话，马上又开了一次运行，把它送了出去。那两行做的就是这件事，第 9 步再看它们。把 `demo/main.go` 也改回去。

## 现在把它写出来

代码在 `chapters/07-modes`，它是第 6 章的完整拷贝，加上这一章动过的文件，清单在最后。我们先让消息和事件会把自己写成 JSON，再写两个界面，最后把它们接进 `cmd/afz`。

### 第 1 步：消息把自己写成 JSON（`ai/json.go`）

每种消息配一个只管「写出去长什么样」的结构体。用户消息的是：

```go
type userWire struct {
	Role Role   `json:"role"`
	Text string `json:"text"`
}
```

反引号里的 `json:"role"` 叫结构体标签（struct tag），它告诉 `json.Marshal` 这个字段在 JSON 里叫什么。字段的先后就是键的先后。然后是试验 1 删掉的那个方法：

```go
// MarshalJSON writes {"role":"user","text":…}.
func (m UserMessage) MarshalJSON() ([]byte, error) {
	return marshalUnescaped(userWire{Role: RoleUser, Text: m.Text})
}
```

它把 `UserMessage` 的内容搬进 `userWire`，补上角色，再编码。为什么要多绕一个 `userWire`，不直接编码 `m`，旁白 1 有个试验。`marshalUnescaped` 是 `json.Marshal` 的一个小变体，差在哪儿见旁白 2，现在把它当 `json.Marshal` 读就行。

助手消息的字段多一些：

```go
type assistantWire struct {
	Role         Role               `json:"role"`
	Content      []AssistantContent `json:"content"`
	StopReason   StopReason         `json:"stopReason"`
	ErrorMessage string             `json:"errorMessage,omitempty"`
	Usage        usageWire          `json:"usage"`
}
```

`errorMessage` 后面的 `omitempty` 是说：这个字段是空字符串时，整个键都不写。所以 demo 的输出里没有 `errorMessage`，只有出错或被中断的消息才有。

`Content` 的类型是 `[]AssistantContent`。`AssistantContent` 是接口，切片的每一格里装的可能是 `TextContent`，也可能是 `ToolCall`。`json.Marshal` 走到每一格，看的是格子里实际装着的那个值：它是什么类型，就调用那个类型的 `MarshalJSON`。调哪个方法由运行时的值决定，不由变量声明的类型决定，这叫动态分派（dynamic dispatch）。所以这里不用写 `switch`，两种内容块各自带着自己的写法：

```go
// MarshalJSON writes {"type":"text","text":…}.
func (c TextContent) MarshalJSON() ([]byte, error) {
	return marshalUnescaped(textWire{Type: "text", Text: c.Text})
}

// MarshalJSON writes {"type":"toolCall","id":…,"name":…,"arguments":"…"}.
func (c ToolCall) MarshalJSON() ([]byte, error) {
	return marshalUnescaped(toolCallWire{Type: "toolCall", ID: c.ID, Name: c.Name, Arguments: string(c.Arguments)})
}
```

`"type":"text"` 和 `"type":"toolCall"` 是加上去的，读的人靠它分辨一格是文字还是工具调用。最后一行的 `string(c.Arguments)` 就是试验 2 动过的地方，它对着的字段上有一句注释：

```go
	// A string, not raw JSON: the model may have sent arguments that do not parse,
	// and they must be stored and read back exactly as sent.
	Arguments string `json:"arguments"`
```

还有一个小地方。助手消息的 `MarshalJSON` 开头是：

```go
	content := m.Content
	// A reader expects a list; null would make every consumer check for it.
	if content == nil {
		content = []AssistantContent{}
	}
```

Go 里没放过东西的切片是 `nil`，`json.Marshal` 会把它写成 `null`。读的人要的是一个列表，哪怕是空的，所以这里换成空切片。demo 第 6 行的 `"content":[]` 就是这么来的。

### 第 2 步：事件写成一行（`agent/json.go`）

事件有九种（第 4 章）。它们不各自带 `MarshalJSON`，由一个函数统一编码：

```go
func MarshalEvent(e AgentEvent) ([]byte, error) {
	wire, err := eventWire(e)
	if err != nil {
		return nil, err
	}
	data, err := encodeUnescaped(wire)
	if err != nil {
		return nil, fmt.Errorf("agent: encode %s event: %w", e.Type(), err)
	}
	return data, nil
}
```

`eventWire` 用类型分支给每种事件挑一个写出去的结构体，开头是这样：

```go
func eventWire(e AgentEvent) (any, error) {
	switch e := e.(type) {
	case AgentStart, TurnStart:
		return typeOnlyWire{Type: e.Type()}, nil
	case MessageStart:
		return messageWire{Type: e.Type(), Message: e.Message}, nil
	case MessageEnd:
		return messageWire{Type: e.Type(), Message: e.Message}, nil
```

`message_start` 和 `message_end` 用的是同一个结构体：

```go
type messageWire struct {
	Type    string     `json:"type"`
	Message ai.Message `json:"message"`
}
```

`Message` 字段的类型是接口 `ai.Message`。又是动态分派：里面装的是用户消息、助手消息还是工具结果，`json.Marshal` 就调用谁的 `MarshalJSON`。一个 `messageWire` 管了三种消息，demo 的第 4、6、17 行都是它写的。每个结构体的第一个字段都是 `Type`，所以每一行都以 `"type"` 开头。

![demo 输出的第 14 行拆成三层套着的框：最外层是 messageWire 写的 type 和 message，中间是 AssistantMessage 的 MarshalJSON 写的助手消息，最里面是 ToolCall 的 MarshalJSON 写的工具调用，红色是装着 JSON 的字符串 arguments 和 string(c.Arguments)，铁头指着它](diagram/event-layers.svg)

`message_update` 的结构体是试验 3 动过的那个：

```go
type messageUpdateWire struct {
	Type string `json:"type"`
	// Encoded from one of the four assistant event wires below: their shapes
	// differ, so only their encoding has a single type.
	AssistantEvent json.RawMessage `json:"assistantEvent"`
}
```

里面没有整条消息。`AssistantEvent` 是 `json.RawMessage`，一段已经编码好的 JSON。这里敢用它，是因为这段字节是我们自己刚编码出来的，不像模型发来的参数那样可能是坏的。编码它的函数只留增量，开头是：

```go
// encodeAssistantEvent keeps only the delta: the message so far is in Partial,
// and repeating it in every update would make the stream quadratic in size.
func encodeAssistantEvent(e ai.AssistantEvent) (json.RawMessage, error) {
	switch e := e.(type) {
	case ai.EventTextDelta:
		return encodeUnescaped(deltaWire{Type: "text_delta", ContentIndex: e.ContentIndex, Delta: e.Delta})
```

注释里的 quadratic 就是试验 3 量出来的那个平方。工具调用开始的那个事件要多做一点事：

```go
	case ai.EventToolCallStart:
		// The start event carries no call of its own; the partial holds its id and name.
		// ...
		call, ok := e.Partial.Content[e.ContentIndex].(ai.ToolCall)
		// ...
		return encodeUnescaped(toolCallStartWire{Type: "toolcall_start", ContentIndex: e.ContentIndex, ID: call.ID, ToolName: call.Name})
```

砍掉整条消息以后，读的人就看不到 `Partial` 了。可工具调用的 `id` 和名字原本只在 `Partial` 里，读的人马上要用它们来显示「正在调用 read」。所以这里把这两样取出来，放进 `toolcall_start`。它们的大小是固定的，不会越发越长。demo 的第 7 行就是这样来的。

跑一下这两个文件的测试：

```
go test ./ai ./agent -run TestMarshal
```

```
ok  	afz/ai	0.444s
ok  	afz/agent	0.870s
```

`ai/json_test.go` 和 `agent/json_test.go` 一个字节一个字节地核对了每种消息、每种事件写出来的样子，包括 `{"pa` 这样的半截参数。耗时每次不一样。

### 第 3 步：`RunJSON`（`modes/json.go`）

整个 JSON 模式是一个函数，上半是：

```go
func RunJSON(ctx context.Context, s *harness.AgentSession, prompt string, out io.Writer) error {
	// ...
	var writeErr error
	unsubscribe := s.Subscribe(func(e agent.AgentEvent) {
		if writeErr != nil {
			return
		}
		line, err := agent.MarshalEvent(e)
		if err != nil {
			writeErr = err
			return
		}
		_, writeErr = out.Write(append(line, '\n'))
	})
	err := s.Prompt(ctx, prompt)
	unsubscribe()
```

`Subscribe` 登记一个监听器：来一个事件，编码成一行，补一个换行，写出去。然后 `Prompt` 把问题发出去，一直等到运行结束（第 5 章说过 `Prompt` 会阻塞）。监听器是在 `Prompt` 里面、跑循环的那个 goroutine 上被调用的，`writeErr` 要等 `Prompt` 返回以后才读，所以这个变量不用加锁。

`writeErr` 管的是试验 2 见过的情况：有一个事件写不出去。这时后面的事件全都跳过，不再写。读的人宁可看到流断了，也不能看到中间少了一段还以为是全的。

`out` 的类型是 `io.Writer`，也就是「能往里写字节的东西」。demo 给的是 `os.Stdout`，测试给的是一块内存。函数的下半和第 6 章的 `RunPrint` 一样：运行以出错、中断或被输出上限截断结束时，返回一个错误，好让脚本知道这次不算成功。这段判断两个模式共用，在 `modes/print.go` 的 `finalAnswer` 和 `cutOff` 里。

这个文件一共 42 行。它不知道循环怎么转，只认识会话的 `Subscribe`、`Prompt` 和 `Messages`。

### 第 4 步：交互模式，六件事等在一个 `select` 上（`modes/interactive.go`）

JSON 模式简单，是因为它只有一条线：发问，等，结束。交互模式不一样，随时可能有事从不同的方向来：你敲了一行，输入结束了，你按了 Ctrl+C，调用方取消了 `ctx`，运行发来一个事件，运行结束了。

`Prompt` 会阻塞，所以运行得放到另一个 goroutine 上。读一行输入也会阻塞，又是一个 goroutine。它们都想往屏幕上写字，都想知道「现在是不是正在运行」，各做各的就会打架。`RunInteractive` 的办法是：别的 goroutine 只做一件事，往自己的 channel 里送一个值；所有的决定、所有往屏幕上写的动作，都留给一个循环。channel 是 goroutine 之间传值的管子，第 4 章收工具完成的通知时用过。

事件这一路，监听器只管转手：

```go
	events := make(chan agent.AgentEvent)
	// ...
	unsubscribe := s.Subscribe(func(e agent.AgentEvent) {
		select {
		case events <- e:
		case <-returned:
		}
	})
```

`case <-returned` 那一支留给旁白 3，现在只看 `events <- e`：把事件送进 `events`。输入这一路，一个 goroutine 专门读行：

```go
	lines := make(chan string)
	inputEnded := make(chan error, 1)
	// ...
	go readLines(opts.In, lines, inputEnded, stopReading)
```

运行这一路，`start` 把一次运行放到新的 goroutine 上，跑完把返回值送进 `runDone`：

```go
	runDone := make(chan error, 1)
	running := false
	start := func(run func(context.Context) error) {
		running = true
		go func() { runDone <- run(ctx) }()
	}
```

然后是主循环。去掉每个分支里面的代码，它的骨架是：

```go
	out.prompt()
	for {
		select {
		case line := <-lines:
			// ...
		case err := <-inputEnded:
			// ...
		case <-opts.Interrupt:
			// ...
		case <-cancelled:
			// ...
		case e := <-events:
			out.event(e)

		case err := <-runDone:
			// ...
		}
	}
```

`select` 同时等着这六个 channel，哪个先有值就走哪个 `case`，做完回到 `for` 接着等。`running` 这样的变量只有这个循环所在的 goroutine 读写，别的 goroutine 只往 channel 里送值，碰不到它们，所以不用锁。往 `Out` 写字的也只有这个循环，一行 `[工具]` 不会写到一半被另一个 goroutine 的回答插进来。

![左边六个发送方各往一个 channel 里送值，箭头指向中间红框里 select 的六个 case；只有这个循环往右边的屏幕写字，running 也只有它读写，铁头指着红框](diagram/select-loop.svg)

`events` 这个 channel 没有缓冲：监听器送一个事件，要等主循环把它接走才能返回。运行就这样被主循环一步一步牵着走，事件按顺序上屏。还有一个好处，一次运行的最后一个事件一定比它的 `runDone` 先到，轮到处理运行结束时，这次运行该显示的都已经显示了。

### 第 5 步：读一行（`readLines`）

从这一步到第 9 步，代码都在 `modes/interactive.go`。读输入的那个 goroutine 跑的是这个函数：

```go
func readLines(in io.Reader, lines chan<- string, ended chan<- error, stop <-chan struct{}) {
	r := bufio.NewReader(in)
	for {
		line, err := r.ReadString('\n')
		// A last line without a newline is still a line.
		if line != "" {
			select {
			case lines <- strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"):
			case <-stop:
				return
			}
		}
		// ...
	}
}
```

`r.ReadString('\n')` 一直读到换行为止，一行有多长就读多长。读到的一行去掉行尾的换行，送进 `lines`。省掉的那几行处理输入结束：把结束的原因送进 `ended`，然后返回。

用 Go 按行读输入，更常见的写法是 `bufio.Scanner`。这里没用它，原因试一下就知道。这是试验，新建 `modes/peek_test.go`，做完删掉：

```go
package modes

import (
	"bufio"
	"fmt"
	"strings"
	"testing"
)

func TestPeek(t *testing.T) {
	in := strings.NewReader("短的一行\n" + strings.Repeat("x", 100*1024) + "\n再来一行\n")
	scanner := bufio.NewScanner(in)
	for scanner.Scan() {
		fmt.Println("读到一行，长度", len(scanner.Text()))
	}
	fmt.Println("循环结束，Err() =", scanner.Err())
}
```

三行输入，中间一行有 100 KB。运行：

```
go test ./modes -run TestPeek -v
```

```
=== RUN   TestPeek
读到一行，长度 12
循环结束，Err() = bufio.Scanner: token too long
--- PASS: TestPeek (0.00s)
PASS
ok  	afz/modes	0.466s
```

只读到第一行。`Scanner` 默认一行最多 64 KB，碰到更长的，`Scan()` 就返回 `false`，循环结束，第三行也不读了。这和输入正常结束看起来一模一样，要去问 `Err()` 才知道出了事。往 agent 的输入里贴一大段日志是常有的事，贴完程序自己退出了，谁也猜不到是因为行太长。上限可以用 `scanner.Buffer` 调大，可调到多大都只是换一个数。`ReadString` 没有这个上限，`TestInteractiveLongLine` 拿一行 100 KB 的输入守着这一点。删掉 `modes/peek_test.go`。

### 第 6 步：一行输入的六个去处

`lines` 里来了一行，先处理三种不是消息的情况：

```go
		case line := <-lines:
			// The user's Enter has moved the terminal to a new line.
			out.midLine = false
			// Spaces around /quit, or a line of only spaces, must not send it to the model as a prompt.
			command := strings.TrimSpace(line)
			switch {
			case command == "":
				if !running {
					out.prompt()
				}
			case command == quitCommand && running:
				stopping = true
				abort()
			case command == quitCommand:
				return nil
```

`switch` 后面不带值时，从上往下找第一个为真的 `case`。认这三种情况时先去掉行首行尾的空格，只有空格的一行也算空行。空行什么也不做，闲着的时候重新打一个提示符。`/quit` 在闲着时直接返回；正在运行时先中断这次运行，等它结束再返回，这一行不会发给模型。

剩下三种才是消息：

```go
			case running:
				s.Steer(line)
				out.line(steeredNotice)
			case s.HasQueuedMessages():
				// Lines steered into a run that then failed are still queued; through
				// the same queue they reach the model before this one, in typed order.
				s.Steer(line)
				start(s.Continue)
			default:
				start(func(ctx context.Context) error { return s.Prompt(ctx, line) })
			}
```

正在运行，这一行就是插话，试验 4 的那行 `(已插话，这一轮结束后送到)` 是这里打的。闲着，而队列里还排着话，就是试验 6 的情况：先把新的一行也排进同一个队列，再用 `Continue` 从队列开始一次运行，模型收到的先后就是你敲的先后。都不是，才是最普通的一种：用 `Prompt` 开始一次运行。

### 第 7 步：Ctrl+C，从信号到 `Abort`

你按 Ctrl+C，终端给前台的程序发一个中断信号。Go 程序默认收到它就退出。`demo/main.go` 在进交互模式前改掉了这个默认：

```go
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
```

`signal.Notify` 来自标准库的 `os/signal` 包，它的意思是：以后每来一个中断信号，往 `interrupts` 里送一个值，程序接着跑。channel 的容量是 1，因为 `signal` 包送值时不等人，channel 里放不下，这个信号就丢了，留一格才接得住。`defer signal.Stop` 在函数返回时恢复默认。

这个 channel 作为 `Interrupt` 交给了 `RunInteractive`，主循环里等着它的那一支是：

```go
		case <-opts.Interrupt:
			if !running || aborting {
				return nil
			}
			abort()
```

闲着，返回，程序结束。正在运行，调用 `abort`：

```go
	abort := func() {
		aborting = true
		s.Abort()
	}
```

`s.Abort()` 之后的事第 5 章讲过：它取消这次运行的 `ctx`，模型请求随即结束，循环交出一条结束原因为 `aborted` 的助手消息。这条消息的 `message_end` 经过 `events` 回到主循环，屏幕上打出 `[已中断]`。接着运行返回，`runDone` 里来了值，主循环把 `running` 改回 `false`，打出 `> `。从按键到提示符，一路是：信号，channel，`select`，`Abort`，`ctx`，事件，屏幕。

`aborting` 记着「已经喊过停，运行还没停下来」。这时再来一个 Ctrl+C，也是直接返回，见旁白 3。

`RunInteractive` 自己不调用 `signal.Notify`，它只要一个 channel。输入是 `io.Reader`，输出是 `io.Writer`，也都是从外面给的。所以 `modes/interactive_test.go` 里的测试不用真的终端：往一根管子里写行，往 channel 里送 `os.Interrupt`，再读它写出来的字。

调用方取消 `ctx` 是另一支：

```go
		case <-cancelled:
			// A closed Done channel is always ready; nil stops the select from spinning on it.
			cancelled = nil
			if !running {
				return nil
			}
			// The run's context derives from ctx, so the run is already ending aborted.
			aborting, stopping = true, true
```

这里有两个关于 `select` 的知识。一个关闭了的 channel 永远是「有值可读」的，`ctx.Done()` 在取消后就是这样，不管它的话 `select` 每一圈都会走进这一支。一个 `nil` 的 channel 则永远等不到值，所以把 `cancelled` 设成 `nil`，这一支以后就不再被选中。

### 第 8 步：往屏幕上写（`display`）

主循环收到事件就交给 `display`。文字的增量原样写出去：

```go
func (d *display) event(e agent.AgentEvent) {
	switch e := e.(type) {
	case agent.MessageUpdate:
		if delta, ok := e.AssistantEvent.(ai.EventTextDelta); ok && delta.Delta != "" {
			io.WriteString(d.w, delta.Delta)
			d.midLine = !strings.HasSuffix(delta.Delta, "\n")
		}
```

增量里通常没有换行，写完光标停在行中间，`midLine` 记着这件事。后面要是该打一行 `[工具]`，得先补一个换行，不然它会接在回答的屁股后面。一条助手消息结束时：

```go
	case agent.MessageEnd:
		m, ok := e.Message.(ai.AssistantMessage)
		if !ok {
			return
		}
		d.endLine()
		switch m.StopReason {
		case ai.StopReasonError:
			d.line("[出错] " + m.ErrorMessage)
		case ai.StopReasonAborted:
			d.line("[已中断]")
		}
```

`endLine` 补上换行。消息以出错结束，打一行 `[出错]` 加错误信息；被中断，打一行 `[已中断]`。工具的开始和结束各一行：

```go
	case agent.ToolExecutionStart:
		d.line(fmt.Sprintf("[工具] %s %s", e.ToolName, e.Args))
	case agent.ToolExecutionEnd:
		tag := "[结果] "
		if e.Result.IsError {
			tag = "[出错] "
		}
		d.line(tag + resultSummary(e.Result.Text))
	}
}
```

`resultSummary` 只取结果的第一行，最多 80 个字符，后面还有内容就加一个 `…`。工具结果可能有几百行，全打出来就把对话淹了。完整的结果模型照样收得到，这里只是不给人看那么多。

### 第 9 步：运行结束时，看一眼队列

`runDone` 里来了值，一次运行结束了：

```go
		case err := <-runDone:
			running, aborting = false, false
			if err != nil {
				out.line("[出错] " + err.Error())
			}
			if stopping {
				return nil
			}
```

先把状态改回闲着。运行返回了错误，就打一行 `[出错]`。前面因为 `/quit` 或取消 `ctx` 定下了要退出（`stopping`），这里就返回。剩下的是看队列：

```go
			// A line typed after the run's last look at its queues waits there;
			// starting the next run at once is what keeps it from being lost.
			queued := s.HasQueuedMessages()
			if err == nil && !endedBadly(s.Messages()) && queued {
				start(s.Continue)
				continue
			}
			if !inputOpen {
				return inputErr
			}
			if queued {
				out.line(heldNotice)
			}
			out.prompt()
```

第一个 `if` 里就是试验 7 注释掉的两行。运行结束时队列里还有话，说明有一行来晚了，循环没取到。这时不回提示符，马上用 `Continue` 再开一次运行，`continue` 回到 `for` 等它的事件。

条件里还有两项。`err == nil` 是说上一次运行确实跑了。`!endedBadly(...)` 是说它不是以出错或中断结束的：

```go
// endedBadly reports whether the run's last answer ended in error or aborted;
// the user should see that before anything queued runs.
func endedBadly(messages []ai.Message) bool {
	last, ok := lastAssistant(messages)
	return ok && (last.StopReason == ai.StopReasonError || last.StopReason == ai.StopReasonAborted)
}
```

出了错，或者被你喊了停，界面先停下来让你看到，不自己接着跑。这时队列里要是还有话，就打出试验 6 见过的那行 `(有插话还没送到，会和你的下一条消息一起发出)`，再打提示符。输入已经结束（`!inputOpen`）时没人会再敲字，就不打提示符，直接返回，这是旁白 4 里管道输入的情况。

`HasQueuedMessages` 和 `Continue` 是 `Agent` 的两个方法，在 `agent/agent.go`。`HasQueuedMessages` 上锁，看两个队列是不是都空。`Continue` 和 `Prompt` 是同一个函数的两种用法：

```go
func (a *Agent) Prompt(ctx context.Context, messages ...AgentMessage) error {
	return a.run(ctx, func() ([]AgentMessage, error) { return messages, nil })
}
```

```go
func (a *Agent) Continue(ctx context.Context) error {
	return a.run(ctx, a.takeQueuedLocked)
}
```

`run` 的身体就是第 5 章讲过的 `Prompt`：上锁，查是不是正在运行，存 `cancel`，跑循环。不同的只有一处，这次运行从哪几条消息开始，由传进来的函数说了算，而且是在锁里问的：

```go
	a.mu.Lock()
	if a.cancel != nil {
		a.mu.Unlock()
		return ErrBusy
	}
	messages, err := takePrompts()
	if err != nil {
		a.mu.Unlock()
		return err
	}
```

`Prompt` 传的函数直接交出调用方给的消息。`Continue` 传的是 `takeQueuedLocked`：

```go
func (a *Agent) takeQueuedLocked() ([]AgentMessage, error) {
	queue := &a.steering
	if len(*queue) == 0 {
		queue = &a.followUp
	}
	if len(*queue) == 0 {
		return nil, ErrNothingQueued
	}
	taken := *queue
	*queue = nil
	return taken, nil
}
```

插话队列里有话就取走它，没有才取后续消息的队列，两个都空就返回 `ErrNothingQueued`。为什么要在锁里取？要是分成两步，先把队列取空，再去开始运行，万一这时已经有别的运行在跑，第二步拿到 `ErrBusy`，取出来的话就没处放了。放在同一次上锁里，是先查能不能跑，能跑才取，取了就一定送得出去。

`harness/agent_session.go` 里的 `AgentSession` 有同名的两个方法，各一行，只是转给里面的 `Agent`。

跑一下守着试验 7 的测试：

```
go test ./modes -run TestInteractiveQueuedLineIsNotLost -v
```

```
=== RUN   TestInteractiveQueuedLineIsNotLost
=== RUN   TestInteractiveQueuedLineIsNotLost/held_at_the_stream's_end
=== RUN   TestInteractiveQueuedLineIsNotLost/held_at_agent_end
--- PASS: TestInteractiveQueuedLineIsNotLost (0.01s)
    --- PASS: TestInteractiveQueuedLineIsNotLost/held_at_the_stream's_end (0.01s)
    --- PASS: TestInteractiveQueuedLineIsNotLost/held_at_agent_end (0.00s)
PASS
ok  	afz/modes	0.463s
```

两个子测试卡的位置不同。第一个把运行卡在模型刚说完的地方，这时提交的一行，循环自己还取得到。第二个和试验 7 一样卡在 `agent_end`，只有 `Continue` 能把这一行送出去。

### 第 10 步：接进 `afz`（`cmd/afz/main.go`）

`cmd/afz` 是接真实模型的程序。它先创建会话，再按命令行参数挑一个界面：

```go
	s, err := newSession(d)
	if err == nil {
		switch {
		case interactive:
			err = modes.RunInteractive(ctx, s, modes.InteractiveOptions{In: d.Stdin, Out: d.Stdout, Interrupt: d.Interrupt})
		case *mode == "json":
			err = runOnce(ctx, d.Interrupt, func(ctx context.Context) error { return modes.RunJSON(ctx, s, *prompt, d.Stdout) })
		default:
			err = runOnce(ctx, d.Interrupt, func(ctx context.Context) error { return modes.RunPrint(ctx, s, *prompt, d.Stdout) })
		}
	}
```

不带参数是交互模式，`afz -p "…"` 是第 6 章的一次性输出，再加 `--mode json` 是 JSON 模式。三个分支拿的是同一个 `s`。参数不对时它打印用法，这个可以不联网就试：

```
go run ./cmd/afz --mode json
```

```
usage: afz [-p "prompt" [--mode text|json]]
exit status 2
```

`--mode` 只能和 `-p` 一起用，所以这里报了用法，`go run` 报告退出码是 2。

`main` 一启动就用 `signal.Notify` 把 Ctrl+C 接到一个 channel 上，不管进哪个模式，用的都是这一个 channel：

```go
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
```

交互模式直接拿这个 channel 去用。两个一次性的模式没有「回到提示符」这回事，Ctrl+C 的意思只能是「别跑了」。`runOnce` 把它翻译成取消 `ctx`：

```go
func runOnce(ctx context.Context, interrupt <-chan os.Signal, mode func(context.Context) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-interrupt:
			cancel()
			// The default handler is back, so a second Ctrl+C ends the process
			// even if a tool ignores the cancellation.
			signal.Reset(os.Interrupt)
		case <-ctx.Done():
		}
	}()
	return mode(ctx)
}
```

第一次 Ctrl+C 调用 `cancel()`，运行以 `aborted` 结束，程序正常收尾退出，不会把跑到一半的工具晾在那儿。`signal.Reset` 接着把默认处理恢复回来，万一有工具不理会取消，第二次 Ctrl+C 还能照常结束程序。

配好第 6 章的三个环境变量 `AFZ_BASE_URL`、`AFZ_API_KEY`、`AFZ_MODEL`，`go run ./cmd/afz` 就是一个接真模型的交互式 agent。要说明两件事。这个入口没有在真实的端点上跑过，上面贴的输出全部来自假模型。还有，真模型拿着第 6 章的四个工具，它会真的在当前目录里改文件、跑命令，限制它是第 10 章的事，先找一个不要紧的目录试。

全部改回去以后，跑一遍全部测试：

```
go test -race ./...
```

```
ok  	afz/agent	1.543s
ok  	afz/ai	2.912s
ok  	afz/cmd/afz	2.394s
?   	afz/demo	[no test files]
ok  	afz/harness	1.978s
ok  	afz/modes	3.229s
ok  	afz/replay	4.067s
ok  	afz/schema	3.615s
ok  	afz/tools	7.782s
```

`modes/interactive_test.go` 给这一章讲到的交互模式的每一种行为都配了一个测试，一共 13 个。每个测试 5 秒等不到结果就判失败，死锁不会让测试一直挂着。

## 旁白

主线走完了。下面四段是路上绕开的东西，跳过去不影响后面的章节。

### 旁白 1：`MarshalJSON` 里为什么不直接编码自己

`UserMessage` 的 `MarshalJSON` 先把内容搬进 `userWire` 再编码。直接编码 `m` 行不行？试一下，`ai/json.go`：

```diff
 func (m UserMessage) MarshalJSON() ([]byte, error) {
-	return marshalUnescaped(userWire{Role: RoleUser, Text: m.Text})
+	return marshalUnescaped(m)
 }
```

运行 `go run ./demo`：

```
== JSON 模式 ==
{"type":"agent_start"}
{"type":"turn_start"}
runtime: goroutine stack exceeds 1000000000-byte limit
runtime: sp=0x481419260370 stack=[0x481419260000, 0x481439260000]
fatal error: stack overflow
```

后面还有很长的调用栈，这里没贴，`sp=` 和 `stack=` 后面的地址每次不一样。stack overflow 是调用一层套一层，把栈用光了。`marshalUnescaped(m)` 要编码一个 `UserMessage`，`json` 包发现它有 `MarshalJSON`，就调用它；这个方法又去编码同一个 `UserMessage`，又被调用，没有尽头。`userWire` 是另一个类型，它没有 `MarshalJSON`，`json` 包对它用默认做法，这个圈就断了。`ai/json.go` 里每种消息、每种内容块都配了这样一个结构体，原因都是这个。改回去。

### 旁白 2：`<` 为什么没有变成 `\u003c`

`marshalUnescaped` 和 `json.Marshal` 只差一件事。把 `TextContent` 的写法换回 `json.Marshal`，`ai/json.go`：

```diff
 func (c TextContent) MarshalJSON() ([]byte, error) {
-	return marshalUnescaped(textWire{Type: "text", Text: c.Text})
+	return json.Marshal(textWire{Type: "text", Text: c.Text})
 }
```

再让假模型说一句带 `<` 和 `&` 的话，`demo/main.go`：

```diff
 		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"hello.sh"}`)}),
-		ai.FauxMessage(ai.TextContent{Text: "hello.sh 只有一行：echo hello，运行它会打印 hello。"}),
+		ai.FauxMessage(ai.TextContent{Text: "if a < b && c"}),
 	)
```

看最后一条消息，`go run ./demo | grep message_end | tail -1`：

```
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"if a \u003c b \u0026\u0026 c"}],"stopReason":"stop","usage":{"input":238,"output":4}}}
```

`<` 成了 `\u003c`，`&` 成了 `\u0026`。这两种写法在 JSON 里是一个意思，解析出来还是 `<` 和 `&`。`json.Marshal` 默认这样做，是为了让结果能安全地嵌进网页。可 agent 的事件里全是代码和命令的输出，满屏的 `\u003c` 只会让读日志的人难受。把 `ai/json.go` 改回去，再运行同一条命令：

```
{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"if a < b && c"}],"stopReason":"stop","usage":{"input":238,"output":4}}}
```

`marshalUnescaped` 做的就是关掉这项转义：

```go
// marshalUnescaped is json.Marshal without HTML escaping. The encoder of the
// outer value only compacts what a MarshalJSON method returns, so a "<" escaped
// here as \u003c would stay escaped even when the caller asked for no escaping.
func marshalUnescaped(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	// Encode ends every value with a newline; a MarshalJSON result must not have one.
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}
```

`json.NewEncoder` 加 `SetEscapeHTML(false)` 是标准库里关掉它的办法。`Encode` 会在末尾多写一个换行，最后一行把它去掉。注释说的是为什么每个 `MarshalJSON` 里都得用它：外层的编码器对 `MarshalJSON` 交回来的字节只做压缩，里面已经转义的 `\u003c` 不会再变回来。`agent/json.go` 里的 `encodeUnescaped` 是同一件事。把 `demo/main.go` 也改回去。

### 旁白 3：第二次 Ctrl+C

第 7 步的那一支，条件是 `!running || aborting`。后一半是说：已经喊过停，运行还没停下来，这时又来一个 Ctrl+C，`RunInteractive` 立刻返回，不等了。

中断靠的是工具听 `ctx` 的话。第 6 章的四个工具里，真正听的只有 `bash`：`ctx` 一取消，它就杀掉正在跑的命令。`read`、`write`、`edit` 拿到了 `ctx` 却不看它，好在读写一个文件很快就返回，中断照样来得及。可工具是可以自己写的，一个既不理会取消、又迟迟不返回的工具，会让循环一直等下去。第一次 Ctrl+C 之后屏幕没反应，人会再按一次，这一次得让他出得去。

返回以后，那次运行的 goroutine 还活着，它的监听器还会往 `events` 里送事件，可主循环已经不在了，没人接。第 4 步跳过的那一支管的就是这个：`RunInteractive` 返回时关闭 `returned`，监听器在 `select` 里发现它关了，就不再等 `events`，事件直接丢掉。那个 goroutine 等工具自己返回时才结束。`TestInteractiveSecondInterruptReturnsWithoutWaiting` 用一个故意不理会取消的工具测这条路。

### 旁白 4：输入不一定来自键盘

`RunInteractive` 读的是 `io.Reader`，所以也能用管道喂它：

```
printf '你好\n' | go run ./demo -i
```

```
== 交互模式（假模型）==
> 你好！我是离线的演示模型，回答都是写好的，每一小段之间会停一会儿，好让你来得及动手。趁我还在说，输入一行再回车，试试插话：它会在这一轮结束后送到。也可以按 Ctrl+C 打断我，打断之后还能接着聊。
```

没有回显，因为没有终端替你把敲的字画出来。这一行读完，输入就结束了，可回答还是说完了才退出。主循环里输入结束的那一支只记下「没有输入了」，正在运行就接着等，运行结束时才返回。输入在闲着的时候结束，就直接返回。在终端里按 Ctrl+D 也是让输入结束，效果一样。

## 对照 pi

三种界面照的是 pi 的 `packages/coding-agent/src/modes/` 目录。下面每一条都对着 `v1.7.0` 的源码。

**JSON 模式和一次性输出是同一个函数，输出以一行会话头开始。** pi 的 `runPrintMode` 有一个 [`mode`，取值 `text` 或 `json`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/print-mode.ts#L21)。`json` 时它订阅会话，[每个事件写一行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/print-mode.ts#L87)。发第一个提示词之前，它先[写一行会话头](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/print-mode.ts#L129)，[里面是会话的 id、时间和工作目录](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/json.md#L26)。我们的输出没有这一行，第一行就是 `agent_start`。我们的会话没有 id，第 8 章把会话存成文件以后，靠文件名区分不同的会话。

**`message_update` 同样只带增量。** pi 的事件在写出去之前都经过 [`toJsonEvent`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/json-event.ts#L48)，它只改 `message_update` 一种：去掉累计的整条消息和事件里的 `partial`，[`toolcall_start` 另外带上 `id` 和 `toolName`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/json-event.ts#L29)。pi 选择了只发增量，理由写在文档里：[这样流的大小随内容线性增长](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/json.md#L72)。函数的注释还说，[工具调用的 id、名字和累计用量可以留下，因为它们的大小是固定的](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/json-event.ts#L41)。我们的 `encodeAssistantEvent` 照的就是它，只是没有带用量，pi 在每个 `message_update` 的顶层[多一个 `usage`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/json-event.ts#L58)。

**pi 的 `arguments` 是对象。** pi 的工具调用里，[`arguments` 是解析好的 JSON 对象](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L466)，事件里的 `args` 也是，[文档里的例子是 `"args":{"command":"ls -la"}`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/json.md#L112)。模型发来的参数不是合法的 JSON 对象时，pi 把 `arguments` 置成 `{}`，[另用一个 `argumentsError` 字段带上问题和模型发来的原文](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L471)。我们从第 1 章起就把参数当一段原文拿着，写出去时也只用一个字符串字段，好的坏的都装在里面。

**pi 的交互模式是全屏的终端界面。** pi 默认[占住整个终端窗口，输入框和状态栏固定，对话在中间滚动](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/usage.md#L86)。光是主文件 [`interactive-mode.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L3) 就有七千多行，文件头的注释说它管界面的绘制和用户的操作，业务逻辑交给 `AgentSession`。我们的交互模式按行读输入，260 行，所以试验 4 里你敲的字会和模型的话混在一起。pi 有自己的输入框，不会混。两边相同的是那条界线：界面只通过会话的几个方法和事件同它打交道。

**pi 用 Escape 中断，Ctrl+C 清空输入框。** pi 的默认键位里，[Escape 是「取消或中断」，Ctrl+C 是「清空输入框」](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/keybindings.ts#L26)。[按 Escape 时会话正在运行，就中断它](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L3283)。[Ctrl+C 不看是否正在运行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L4534)：第一次清空输入框，500 毫秒内再按一次才退出。我们按行读输入，单独的一个 Escape 要等回车才送得到程序手里，也没有输入框可清，所以把中断和退出都交给了 Ctrl+C，按是否正在运行来分。

**中断时，pi 把排着的话还给输入框。** pi 的 Escape 走的是 [`restoreQueuedMessagesToEditor`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L5023)：先清空两个队列，把里面的文字放回输入框，再中断。用户可以改一改再发，也可以删掉。试验 6 里我们没有输入框可放，就让它留在队列里，打一行字告诉你，下一条消息来时一起送。

**运行中，pi 的 Enter 是插话，Alt+Enter 是后续消息。** pi 的输入框在会话运行时提交，[用的是 `streamingBehavior: "steer"`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L3596)。[Alt+Enter 是另一个键位](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/keybindings.ts#L67)（Windows 和 WSL 上默认是 Ctrl+Q），它提交时[用的是 `"followUp"`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L4773)。排着的话[显示在输入框上方，前面标着 `Steering:` 或 `Follow-up:`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L5010)。我们的交互模式只接了插话，`AgentSession` 的 `FollowUp` 还没有界面用它。

**运行结束后队列里还有话就接着跑，pi 把这件事放在会话里。** pi 的会话在 `agent.prompt` 返回之后进一个循环：[`_handlePostAgentRun` 返回真，就调用 `agent.continue()`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1986)。这个函数的最后一行是[没被中断，而且 `agent.hasQueuedMessages()` 为真](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2099)，上面的注释说：底层的循环在 `agent_end` 之前已经取空了两个队列，`agent_end` 的处理器排进来的消息要一次新的运行才送得出去。注释说的是处理器自己排进来的消息；试验 7 里你敲的那一行落进的是同一个空当。[被中断时它返回假](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2067)，不接着跑，和我们一样。[`hasQueuedMessages`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L334) 看两个队列，[`continue()` 先取插话，没有才取后续消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L403)，我们的 `HasQueuedMessages` 和 `Continue` 照的是这两个方法。不同在位置：我们把「接着跑」写在了交互模式里，pi 写在会话里，三种界面都用得上。因为一次 `agent_end` 之后还可能接着跑，pi 另有一个事件 [`agent_settled`，表示这次真的没有后续了](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/json.md#L48)。

**pi 还有 RPC 模式。** 它让 pi 作为[一个长期运行的子进程，被另一个程序控制](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/rpc.md#L3)：[命令从标准输入一行一行进来，响应和事件从标准输出一行一行出去](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/rpc/rpc-types.ts#L4)。事件和 JSON 模式[经过同一个 `toJsonEvent`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/rpc/rpc-mode.ts#L330)。[命令的类型定义](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/rpc/rpc-types.ts#L20)把它们分成十一类：提示（`prompt`、`steer`、`follow_up`、`abort` 都在这一类）、状态、模型、思考级别、队列模式、压缩、重试、bash、会话、消息、命令列表。我们没有做 RPC 模式。

**三种模式从同一处分发。** pi 的 `main.ts` 先[创建一个会话运行时](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/main.ts#L954)，然后[按模式把它交给 `runRpcMode`、`InteractiveMode` 或 `runPrintMode`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/main.ts#L1042)，和我们 `cmd/afz` 里的那个 `switch` 是一个形状。选哪个模式，pi 除了看参数还看终端：[标准输入或标准输出不是终端时，自动用一次性输出](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/main.ts#L117)。我们只看有没有 `-p`。

## 你现在手里有什么

回到开头的问题：给人看和给程序读，要不要写两个 agent？不用。agent 只有一个，就是第 6 章的 `AgentSession`。界面是接在它外面的一小段代码，JSON 模式 42 行，交互模式 260 行，它们不知道循环怎么转，循环也不知道谁在看。

具体到代码：

- 三种消息和两种内容块各有一个 `MarshalJSON`，`json.Marshal(消息)` 写出小驼峰字段名的 JSON。`arguments` 是字符串，装着模型发来的原文。
- `agent.MarshalEvent(事件)` 把一个事件写成一行以 `"type"` 开头的 JSON。`message_update` 只带增量，整条消息在 `message_end` 里。
- `modes.RunJSON(ctx, s, 提示词, out)` 发一句话，把这次运行的每个事件写成一行。
- `modes.RunInteractive(ctx, s, 选项)` 一行一行读输入：闲着时的一行开始一次运行，运行中的一行是插话，`/quit` 或输入结束时退出。Ctrl+C 在运行中是中断，闲着时是退出。读输入、收事件、等运行结束都汇到一个 `select` 上，往屏幕上写字的只有它。
- `Agent` 的 `HasQueuedMessages` 和 `Continue`：界面靠它们把运行结束那一刻才到的一行送出去。
- `afz` 不带参数是交互模式，`afz -p "…"` 是一次性输出，`afz -p "…" --mode json` 是 JSON 模式，三者用同一个会话。

现在的对话还只活在内存里，`/quit` 一敲就没了。第 8 章把每条消息用这一章的 JSON 写法追加进一个文件，下次启动可以接着聊，还可以从较早的某一句分出另一条路。

## 这一章的文件

```changes
A agent/json.go
A agent/json_test.go
A ai/json.go
A ai/json_test.go
A modes/interactive.go
A modes/interactive_test.go
A modes/json.go
A modes/json_test.go
M agent/agent.go
M agent/agent_test.go
M cmd/afz/main.go
M cmd/afz/main_test.go
M demo/main.go
M harness/agent_session.go
M harness/agent_session_test.go
M modes/print.go
```

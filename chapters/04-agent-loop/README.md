# 第 4 章 Agent 循环

第 3 章的 `read` 工具已经能读文件了。可你问模型「package.json 里有什么？」，它不会自己去读。它只会回一句「请帮我执行 `read`，参数是 `{"path":"package.json"}`」，然后这次请求就结束了，结束原因是 `toolUse`。

文件得由我们的程序去读。读完还没完：模型一次请求只说一段话，它没看到文件内容，就答不出来。所以要有人把结果送回去，再问一次；它要是又要调工具，就再执行、再送回去，直到它不再调用工具为止。这个转圈的人就是 agent 循环。

![铁头在模型的窗口和文件柜之间沿着一圈红箭头跑，手里拿着夹了 package.json 的纸条往回送，窗口里又探出一张写着 read 的纸条](illustration/01-run-the-loop.png)

这一章做完，你手里有一个函数 `RunAgentLoop`：给它一句话、一个模型、几个工具，它一直转到模型给出答案，转的过程中每一步都发一个事件出来。代码已经写好了，先跑起来看。

```
cd chapters/04-agent-loop
go run ./demo
```

```demo
== 读文件再回答 ==
agent_start
turn_start
  message_start        角色=user
  message_end          角色=user
  message_start        角色=assistant
  message_update       共 8 个
  message_end          角色=assistant
  tool_execution_start id=call_1 name=read
  tool_execution_end   id=call_1 name=read is_error=false
  message_start        角色=toolResult
  message_end          角色=toolResult
turn_end             工具结果 1 条
turn_start
  message_start        角色=assistant
  message_update       共 5 个
  message_end          角色=assistant
turn_end             工具结果 0 条
agent_end            新增消息 4 条

== 两个工具并行 ==
agent_start
turn_start
  message_start        角色=user
  message_end          角色=user
  message_start        角色=assistant
  message_update       共 6 个
  message_end          角色=assistant
  tool_execution_start id=a name=slow
  tool_execution_start id=b name=fast
  tool_execution_end   id=b name=fast is_error=false
  tool_execution_end   id=a name=slow is_error=false
  message_start        角色=toolResult
  message_end          角色=toolResult
  message_start        角色=toolResult
  message_end          角色=toolResult
turn_end             工具结果 2 条
turn_start
  message_start        角色=assistant
  message_update       共 2 个
  message_end          角色=assistant
turn_end             工具结果 0 条
agent_end            新增消息 5 条
```

## 一起读这段输出

输出分上下两段，每段是循环完整地跑一次。先看上半段「读文件再回答」。

台词在 `demo/main.go` 里。假模型有两条台词，问一次念一条：

```go
	readFaux := ai.NewFaux(
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"package.json"}`)}),
		ai.FauxMessage(ai.TextContent{Text: "里面有 name 和 version"}),
	)
	runPrinted(readFaux, []agent.Tool{tools.NewRead(dir)}, "package.json 里有什么？", func(agent.AgentEvent) {})
```

第一条台词是一次工具调用：用 `read` 读 `package.json`。第二条是一句话：「里面有 name 和 version」。`dir` 是 demo 开头建的临时目录，里面放了一个 `package.json`，内容是 `{"name":"demo","version":"1.0.0"}`。最后一行把问题「package.json 里有什么？」交给循环。

### 每一行是一个事件

输出的每一行都是循环交出来的一样东西，叫一个事件（event）。第 1 章里假模型也交事件，不过那些是 `text_delta`、`toolcall_end` 这样的小碎片，说的是「一条回答长到哪儿了」。这里的事件高一层，说的是「循环做到哪一步了」。

最外面一层只有两行：第一行 `agent_start`，最后一行 `agent_end`。循环开始转，循环停下。`agent_end` 后面的「新增消息 4 条」是这一次运行往对话里添的消息：你的问题、模型的工具调用、工具结果、模型的答案。

### 一条消息，一对 start 和 end

缩进的行里，出现最多的是 `message_start` 和 `message_end`，它们总是成对出现，包住一条消息。`角色=` 后面是消息的种类，三种你在第 1 章都见过：`user` 是你说的话，`assistant` 是模型的回答，`toolResult` 是工具跑完的结果。

只有模型的回答中间夹着 `message_update`。它对应的就是第 1 章那些小碎片：第一条台词 `{"path":"package.json"}` 是 23 个字符，假模型 4 个字符一段，切成 6 个 `toolcall_delta`，前面一个 `toolcall_start`，后面一个 `toolcall_end`，一共 8 个。demo 把连着的一串 `message_update` 折成一行，只打印个数，不然屏幕上全是它。

### 执行工具，也是一对

`tool_execution_start` 和 `tool_execution_end` 包住一次工具执行。`id=call_1` 就是台词里那次调用的编号，`is_error=false` 说明文件读成功了。执行完，结果变成一条 `toolResult` 消息，也有自己的一对 `message_start` 和 `message_end`。

### 一轮

`turn_start` 和 `turn_end` 之间的东西，我们叫一轮（turn）：一次模型请求，加上这次请求带出来的工具执行。上半段有两轮：

- 第一轮：模型要读文件，循环读了，结果记进对话。`turn_end` 后面写着「工具结果 1 条」。
- 第二轮：模型看到了文件内容，给出答案，没再调工具。「工具结果 0 条」，循环停下。

第一轮的开头还包着你的问题。循环一开始就发 `turn_start`，再把问题记进对话，所以问题算在第一轮里。

### 下半段：两个工具一起跑

下半段的假模型在一条回答里调用了两个工具，`slow` 和 `fast`。看中间四行：

```
  tool_execution_start id=a name=slow
  tool_execution_start id=b name=fast
  tool_execution_end   id=b name=fast is_error=false
  tool_execution_end   id=a name=slow is_error=false
```

两个都先开始，然后 `fast` 先结束，`slow` 后结束。demo 里的 `slow` 有意等到 `fast` 结束才返回（第 6 步细说）。要是一个跑完再跑下一个，`slow` 等不到 `fast`，`fast` 也等不到 `slow` 让位，谁都动不了。它能跑完，说明这两个工具是同时跑的。

再往下看两条 `toolResult`。终端里没印编号，不过第一条是 `a` 的，第二条是 `b` 的（`agent/loop_test.go` 里的测试查过），按调用顺序排，不按谁先跑完。为什么这样排，写到那段代码时再说。

## 动手改三次

下面改三次代码，每次几行。都是试验，做完运行 `git checkout .` 把这一章的目录改回原样，再做下一个。

### 试验 1：只转一圈

循环为什么要转第二圈？把它拦下来看看。在 `agent/loop.go` 里，第一轮结束以后直接跳出：

```diff
 		emit(TurnEnd{Message: assistant, ToolResults: results})
+		break
 		emit(TurnStart{})
```

运行 `go run ./demo`，上半段变成这样：

```
== 读文件再回答 ==
agent_start
turn_start
  message_start        角色=user
  message_end          角色=user
  message_start        角色=assistant
  message_update       共 8 个
  message_end          角色=assistant
  tool_execution_start id=call_1 name=read
  tool_execution_end   id=call_1 name=read is_error=false
  message_start        角色=toolResult
  message_end          角色=toolResult
turn_end             工具结果 1 条
agent_end            新增消息 3 条
```

文件读了，结果也有了，可是第二轮没了，「里面有 name 和 version」那句答案也没了。新增消息只剩 3 条，最后一条是工具结果。

结果就在我们手里，模型却没看到它。模型只知道请求里发给它的东西，不把结果送回去再问一次，它就永远答不出来。下半段也一样，停在第一轮。

![铁头举着写着 toolResult 的纸条，站在模型那扇拉下了卷帘的窗口外面](illustration/02-result-never-sent.png)

改回去：`git checkout agent/loop.go`。

### 试验 2：两次请求各带了什么

送回去，送的是什么？假模型会记下每次收到的请求，`faux.Calls()` 能取出来。在 `demo/main.go` 的 `runPrinted` 里，循环跑完以后把每次请求里的消息角色打印出来：

```diff
 			printer.print(e)
 			also(e)
 		})
+	for i, c := range faux.Calls() {
+		fmt.Printf("第 %d 次请求：", i+1)
+		for _, m := range c.Messages {
+			fmt.Printf(" %s", m.Role())
+		}
+		fmt.Println()
+	}
 }
```

运行，上半段的 `agent_end` 后面多出两行：

```
第 1 次请求： user
第 2 次请求： user assistant toolResult
```

第一次请求只有你的问题。第二次请求是整段对话：你的问题，模型自己上一轮的工具调用，加上工具结果。模型每次都是从头读一遍整段对话，它「记得」自己要过文件，是因为我们把它说过的话也送回去了。工具结果里装的就是 `{"name":"demo","version":"1.0.0"}`，所以第二次它答得出来。

![上半段两次请求各带的消息：第 1 次只有 user，第 2 次是 user、assistant、toolResult，多出来的 assistant 和 toolResult 标成红色，铁头指着它们](diagram/two-requests.svg)

下半段多出的两行是：

```
第 1 次请求： user
第 2 次请求： user assistant toolResult toolResult
```

两个工具的结果都在第二次请求里，一次送回去。循环要等两个工具都跑完才发下一次请求。

改回去。

### 试验 3：模型出错了

第 1 章说过，模型出错不走 Go 的 error，而是一条结束原因为 `error` 的回答。循环碰到它会怎样？把上半段的第二条台词删掉，第二次请求时假模型就没台词可念了。为了看清结束原因，再让 demo 在每个 `turn_end` 后面打印一行。`demo/main.go`：

```diff
 		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"package.json"}`)}),
-		ai.FauxMessage(ai.TextContent{Text: "里面有 name 和 version"}),
 	)
-	runPrinted(readFaux, []agent.Tool{tools.NewRead(dir)}, "package.json 里有什么？", func(agent.AgentEvent) {})
+	runPrinted(readFaux, []agent.Tool{tools.NewRead(dir)}, "package.json 里有什么？", func(e agent.AgentEvent) {
+		if end, ok := e.(agent.TurnEnd); ok {
+			fmt.Printf("结束原因：%s，出错信息：%q\n", end.Message.StopReason, end.Message.ErrorMessage)
+		}
+	})
```

运行，上半段：

```
== 读文件再回答 ==
agent_start
turn_start
  message_start        角色=user
  message_end          角色=user
  message_start        角色=assistant
  message_update       共 8 个
  message_end          角色=assistant
  tool_execution_start id=call_1 name=read
  tool_execution_end   id=call_1 name=read is_error=false
  message_start        角色=toolResult
  message_end          角色=toolResult
turn_end             工具结果 1 条
结束原因：toolUse，出错信息：""
turn_start
  message_start        角色=assistant
  message_end          角色=assistant
turn_end             工具结果 0 条
结束原因：error，出错信息："faux: no scripted response left (call 2)"
agent_end            新增消息 4 条
```

有三处值得看：

- 第二轮的助手消息结束原因是 `error`，循环发完 `turn_end` 就停了，后面紧跟 `agent_end`。程序没有崩，`RunAgentLoop` 也没有返回 error。
- 这条出错的回答照样记进了对话，新增消息还是 4 条。用户能看到出了什么事，以后要重试，也知道上次停在哪儿。
- 第二轮的 `message_start` 后面直接是 `message_end`，一个 `message_update` 都没有。模型一个字还没说就失败了，没有碎片可发。可 `message_start` 照样有，start 和 end 始终成对。这是代码专门守住的，第 4 步会看到。

改回去。三个试验做完，循环会做的事你都见过了：转圈，送回整段对话，碰到出错就停。

## 现在把它写出来

这一章的代码在第 3 章的基础上写。第 3 章的 `agent` 包里有工具的定义 `Tool` 和执行一次调用的 `RunToolCall`，这一章往同一个包里放两个文件：`agent/event.go` 定义事件，`agent/loop.go` 是循环本身。另外还要在 `agent/tool.go` 里写两处注释，第 5 步末尾会看到。想自己敲，就把 `chapters/03-tools` 拷一份，跟着下面的顺序写。

### 第 1 步：九种事件（`agent/event.go`）

屏幕上的事件名一共九种。和第 1 章的内容块一样，「几种之一」用一个接口加一个小写的记号方法来表示：

```go
// AgentEvent is one of the nine types below. Type returns pi's event name.
type AgentEvent interface {
	Type() string
	isAgentEvent()
}
```

`Type()` 返回屏幕上印的名字，比如 `"turn_end"`。名字和 pi 里的一字不差，以后对着 pi 的源码读，不用换一套词。`isAgentEvent` 是小写的，别的包造不出第十种事件。

每种事件是一个结构体，带着这一步的数据。拿 `turn_end` 举例：

```go
// TurnEnd is "turn_end": the assistant message of the turn and the tool results it led to.
type TurnEnd struct {
	Message     ai.AssistantMessage
	ToolResults []ai.ToolResultMessage
}
```

屏幕上的「工具结果 1 条」就是 `len(e.ToolResults)`，试验 3 打印的结束原因就是 `e.Message.StopReason`。九种事件带的东西如下：

| 屏幕上的名字 | 类型 | 带着什么 |
| --- | --- | --- |
| `agent_start` | `AgentStart` | 什么都不带 |
| `agent_end` | `AgentEnd` | `Messages`：这次运行添进对话的消息 |
| `turn_start` | `TurnStart` | 什么都不带 |
| `turn_end` | `TurnEnd` | `Message`、`ToolResults` |
| `message_start` | `MessageStart` | `Message` |
| `message_update` | `MessageUpdate` | `Message`：到这一刻为止的回答；`AssistantEvent`：第 1 章的那个碎片 |
| `message_end` | `MessageEnd` | `Message` |
| `tool_execution_start` | `ToolExecutionStart` | `ToolCallID`、`ToolName`、`Args` |
| `tool_execution_end` | `ToolExecutionEnd` | `ToolCallID`、`ToolName`、`Result` |

文件里剩下的是九个 `Type()` 和九个 `isAgentEvent()`，一个一行，照着抄就行。

开头还有一行：

```go
// AgentMessage is anything a transcript holds.
type AgentMessage = ai.Message
```

中间的 `=` 表示 `AgentMessage` 只是 `ai.Message` 的另一个名字，两者完全是一个类型。agent 层用自己的名字称呼对话里的消息，这个名字照的是 pi，第 1 章「对照 pi」的最后一条说过它。

### 第 2 步：入口（`agent/loop.go`）

循环开始时需要的东西装在 `AgentContext` 里：

```go
// AgentContext is the state a run starts from.
type AgentContext struct {
	SystemPrompt string
	Messages     []AgentMessage
	Tools        []Tool
}
```

`Messages` 是这次运行前已有的对话，demo 里是空的。模型从哪儿来，放在 `LoopConfig` 里，现在只有一个字段 `Stream ai.StreamFunc`，就是第 1 章的那个函数类型。假模型的 `faux.Stream` 和第 2 章的真模型都能填进去。

事件交给谁？交给一个函数：

```go
// EventSink receives every event on the goroutine that called RunAgentLoop, one
// at a time. A sink must not block waiting for a later event: it would be
// waiting on itself.
type EventSink func(AgentEvent)
```

sink 是水槽，事件一个一个流进去。注释说了两件事。第一，所有事件都在调用 `RunAgentLoop` 的那个 goroutine（Go 的轻量线程）上交出，一次一个。第 5 步会看到，为了守住这一条，代码专门绕了一点路。第二，sink 不能停下来等后面的事件：后面的事件要等 sink 返回才发得出来，它等的其实是自己。

然后是 `RunAgentLoop` 的开头：

```go
func RunAgentLoop(ctx context.Context, prompts []AgentMessage, agentCtx AgentContext,
	cfg LoopConfig, emit EventSink) []AgentMessage {
	// Clone so appends never write into spare capacity of the caller's array.
	conversation := slices.Clone(agentCtx.Messages)
	var added []AgentMessage
	record := func(m AgentMessage) {
		conversation = append(conversation, m)
		added = append(added, m)
	}
```

五个参数：喊停用的 `ctx`、要说的话 `prompts`、起点 `agentCtx`、模型 `cfg`、收事件的 `emit`。返回值是这次运行添进对话的消息，也就是屏幕上「新增消息 4 条」的那 4 条。

`conversation` 是循环自己手里的整段对话，每次请求都发它。`added` 只装这次运行添的。两样都由 `record` 一起往后追加，所以不会一边记了一边漏了。

为什么要先 `slices.Clone` 拷一份？第 1 章旁白 2 见过，Go 的切片指向一块内存，几个切片可以共用。调用方传进来的切片后面要是还有空位，直接 `append` 就会写进调用方的那块内存里。拷一份，调用方的东西就不会被悄悄改掉。`loop_test.go` 里的 `TestLoopDoesNotMutateCallerMessages` 查的就是这件事。

接着发前三个事件：

```go
	emit(AgentStart{})
	emit(TurnStart{})
	for _, p := range prompts {
		emit(MessageStart{Message: p})
		record(p)
		emit(MessageEnd{Message: p})
	}
```

这就是输出的头四行：`agent_start`、`turn_start`，然后你的问题的那一对 `message_start`、`message_end`。

### 第 3 步：循环本身（`agent/loop.go`）

把一次运行拆开，是六步：

1. 发 `agent_start`、`turn_start`，把你的话记进对话。上面已经写完了。
2. 用系统提示词、整段对话、工具声明拼一个请求。
3. 请求模型，把它的回答记进对话。
4. 回答出错或被喊停，发 `turn_end`，停下。
5. 回答里没有工具调用，发 `turn_end`，停下。
6. 执行工具，把结果记进对话，发 `turn_end`、`turn_start`，回到第 2 步。

停下以后发 `agent_end`。第 2 到 6 步是一个没有条件的 `for`，先看前两步：

```go
	for {
		req := ai.Context{
			SystemPrompt: agentCtx.SystemPrompt,
			Messages:     conversation,
			Tools:        Declarations(agentCtx.Tools),
		}
		assistant := streamAssistantResponse(ctx, cfg.Stream, req, emit)
		record(assistant)
```

`Messages: conversation` 就是试验 2 看到的那件事：每次请求带上整段对话。`Declarations` 是第 3 章写的，把工具变成告诉模型的说明。`streamAssistantResponse` 请求一次模型，下一步再写。它交回来的回答，不管成没成，都先记进对话，试验 3 那条出错的回答就是这样留下来的。

然后是两个出口：

```go
		if assistant.StopReason == ai.StopReasonError || assistant.StopReason == ai.StopReasonAborted {
			emit(TurnEnd{Message: assistant})
			break
		}
		calls := assistant.ToolCalls()
		if len(calls) == 0 {
			emit(TurnEnd{Message: assistant})
			break
		}
```

第一个出口是试验 3 走的那条路。为什么出错的检查要放在工具调用前面？想想第 1 章的试验 3：喊停时，回答里留着半截参数 `{"pa`。被喊停的回答里可能有半截的工具调用，执行它没有意义，所以先看结束原因，出了事就停，不看里面有没有工具调用。

第二个出口是正常结束：模型不再调用工具了，上半段的第二轮就是从这里出去的。

剩下的是第 6 步：

```go
		results := executeToolCalls(ctx, agentCtx.Tools, calls, emit)
		for _, r := range results {
			emit(MessageStart{Message: r})
			record(r)
			emit(MessageEnd{Message: r})
		}
		emit(TurnEnd{Message: assistant, ToolResults: results})
		emit(TurnStart{})
	}
```

`executeToolCalls` 把这一轮的工具都跑完，按调用顺序交回结果，第 5 步再写。每条结果记进对话，前后一对 `message_start`、`message_end`。然后这一轮结束，下一轮开始，回到 `for` 的开头再请求一次模型。试验 1 加的 `break` 就插在最后两行中间。

`for` 外面只剩两行：

```go
	emit(AgentEnd{Messages: added})
	return added
```

### 事件是循环对外的唯一接口

写到这里，你可能会问：循环跑一次要发二十来个事件，谁要看这么多？

看事件的不止一个。界面要一个字一个字显示回答，看 `message_update`；要显示「正在读 package.json」，看 `tool_execution_start`。第 8 章要把对话存进文件，每到一个 `message_end` 就写一行。第 5 章的 `Agent` 要随时知道对话现在有哪些消息，也是在 `message_end` 时记一条。以后的扩展想在每轮结束时做点什么，就看 `turn_end`。

这些东西循环一个都不认识。它不知道有没有界面、存不存盘，它只管把事件交给 `emit`。谁想知道循环在干什么，就去 `emit` 那头听。`RunAgentLoop` 的返回值也只是 `agent_end` 里那份消息的另一种拿法。这样一来，加一个界面或者换一种存法，循环一行都不用改。

所以事件的顺序就是循环对外的承诺。`RunAgentLoop` 的注释把它写明了：

```go
// Event order callers can rely on: tool_execution_start events and tool result
// messages follow the order of the calls in the assistant message;
// tool_execution_end events follow completion order.
```

`tool_execution_start` 和工具结果消息按调用顺序，`tool_execution_end` 按完成顺序。这就是下半段那四行的样子。为什么偏偏 `tool_execution_end` 不一样，第 5 步说。

### 第 4 步：请求一次模型（`agent/loop.go`）

`streamAssistantResponse` 读第 1 章的那串碎片，把它们变成 `message_start`、`message_update`、`message_end`：

```go
	for event := range stream(ctx, req) {
		switch e := event.(type) {
		case ai.EventStart:
			started = true
			emit(MessageStart{Message: e.Partial})
		case ai.EventTextDelta:
			emit(MessageUpdate{Message: e.Partial, AssistantEvent: e})
```

`start` 变成 `message_start`。四种中途的碎片（文字增量，工具调用的开始、增量、结束）各变成一个 `message_update`，`Message` 是第 1 章的 `Partial`，到这一刻为止的回答，碎片本身原样放在 `AssistantEvent` 里。上面只贴了第一种，其余三个 `case` 一模一样。

收尾的 `done` 和 `error` 走同一个函数：

```go
	// A stream that fails before ai.EventStart has no partial message, so the
	// final message opens the message itself; start/end events stay paired.
	finish := func(m ai.AssistantMessage) {
		if !started {
			emit(MessageStart{Message: m})
		}
		emit(MessageEnd{Message: m})
		final = m
	}
```

这就是试验 3 里第二轮 `message_start` 直接接 `message_end` 的来历。假模型没台词可念，一上来就发 `error`，没有发 `start`。这时 `started` 还是假，`finish` 就拿最终那条回答补一个 `message_start`。界面看到 `message_start` 会准备显示一条新消息，要是只来 `message_end` 不来 `message_start`，界面就得为这种情况另写一套。

`done` 和 `error` 进的是同一个 `finish`，循环不在这里区分成败，成败写在回答的 `StopReason` 里，由第 3 步的出口去看。

### 第 5 步：几个工具一起跑（`agent/loop.go`）

一条回答里可能有好几个工具调用，比如模型想同时读三个文件。一个一个跑，三个文件要等三份时间。它们互不相干，可以同时跑。

先按调用顺序，把所有的 `tool_execution_start` 发出去：

```go
	for _, call := range calls {
		emit(ToolExecutionStart{ToolCallID: call.ID, ToolName: call.Name, Args: call.Arguments})
	}
```

然后每个调用开一个 goroutine 去跑：

```go
	results := make([]ai.ToolResultMessage, len(calls))
	done := make(chan int, len(calls))
	for i, call := range calls {
		go func() {
			results[i] = RunToolCall(ctx, tools, call)
			done <- i
		}()
	}
```

`go func() { ... }()` 让花括号里的代码在一个新的 goroutine 里跑，这一行本身马上返回，不等它。`RunToolCall` 是第 3 章写的，校验参数、执行工具、出了错也变成一条工具结果。

`results` 是一排格子，一个调用一格。第 `i` 个 goroutine 只往第 `i` 格里写结果，写完就把自己的号 `i` 发进 `done`。`done` 是一个 channel，Go 里在 goroutine 之间传东西的管子：一头 `done <- i` 往里放，另一头 `<-done` 往外取。

最后，循环自己从管子里取号，取到一个，发一个 `tool_execution_end`：

```go
	for range calls {
		i := <-done
		emit(ToolExecutionEnd{ToolCallID: calls[i].ID, ToolName: calls[i].Name, Result: results[i]})
	}
	return results
```

有几个调用就取几次。哪个工具先跑完，它的号就先进管子，所以 `tool_execution_end` 是按完成顺序发的，下半段里 `b` 在 `a` 前面。而交回去的 `results` 是按格子排的，第 0 格永远是第 0 个调用，所以工具结果消息按调用顺序。对话里的顺序因此不受谁跑得快影响，同一段对话每跑一次，记下来的都一样。

![下半段中间的八行分成三组：两个 tool_execution_start 按调用顺序，两个 tool_execution_end 按完成顺序并标成红色，四行工具结果消息又按调用顺序，铁头指着红色那组](diagram/event-order.svg)

### 为什么不让 goroutine 自己发事件

你可能觉得绕：工具跑完的那个 goroutine 手里就有结果，直接在那里 `emit` 不就行了，要管子干什么？我们试一下。这是个试验，要改两个文件。

`agent/loop.go`，让每个 goroutine 自己发 `tool_execution_end`：

```diff
 		go func() {
 			results[i] = RunToolCall(ctx, tools, call)
+			emit(ToolExecutionEnd{ToolCallID: call.ID, ToolName: call.Name, Result: results[i]})
 			done <- i
 		}()
 	}
 	for range calls {
-		i := <-done
-		emit(ToolExecutionEnd{ToolCallID: calls[i].ID, ToolName: calls[i].Name, Result: results[i]})
+		<-done
 	}
```

`demo/main.go`，下半段的 sink 记一个数：有几个工具还在跑。界面想显示「还有 2 个工具在跑」，就会这样记。同时让 `slow` 不再等，两个工具一起结束：

```diff
 		func(ctx context.Context, args struct{}) (string, error) {
-			<-release
 			return "slow 完成", nil
 		})
@@
+	running := 0
 	runPrinted(parallelFaux, []agent.Tool{slow, fast}, "同时运行 slow 和 fast", func(e agent.AgentEvent) {
+		switch e.(type) {
+		case agent.ToolExecutionStart:
+			running++
+		case agent.ToolExecutionEnd:
+			running--
+		}
```

用 `-race` 运行，它让 Go 盯着有没有两个 goroutine 同时动同一块内存：

```
go run -race ./demo
```

下半段的两个 `tool_execution_end` 后面冒出一段报告。开头是这样的，路径我们截短了，后面还有一段调用栈没贴：

```
==================
WARNING: DATA RACE
Read at 0x00c00011c6c8 by goroutine 8:
  main.runScripted.func4()
      .../04-agent-loop/demo/main.go:78 +0x110
  main.runPrinted.func1()
      .../04-agent-loop/demo/main.go:93 +0x58
  afz/agent.executeToolCalls.func1()
      .../04-agent-loop/agent/loop.go:140 +0x1c0

Previous write at 0x00c00011c6c8 by goroutine 9:
  main.runScripted.func4()
      .../04-agent-loop/demo/main.go:78 +0x120
```

最后两行是：

```
Found 1 data race(s)
exit status 66
```

`main.go:78` 是 `running--` 那一行。goroutine 8 和 goroutine 9 是跑两个工具的那两个，它们各自调用了 sink，同时去减同一个 `running`。两个都读到 2，各减一，写回去，结果可能是 1，而不是 0。这种错不是每次都现形，所以要靠 `-race` 抓。

能不能让 sink 自己加锁？能，可是 sink 不止一个。界面、存盘、`Agent`、每个扩展，每个听事件的人都得记着加锁，漏一个就是这样一个时有时无的错。我们的做法是从源头上掐掉：只有循环自己的 goroutine 调用 `emit`。工具的 goroutine 只写自己那一格，再往管子里放一个号，别的什么都不碰。这样一来，听事件的人永远是一个一个收到事件的，自己的东西不用加锁。

![左边两个人同时往写着 emit 的投递口里塞纸条，挤成一团谁也塞不进；右边铁头一个人从写着 done 的管子口取出一个号，把一张纸条投进另一个 emit 投递口](illustration/03-one-emitter.png)

把 `agent/loop.go` 改回去，`demo/main.go` 先留着，再用 `-race` 跑一次：

```
  tool_execution_start id=a name=slow
  tool_execution_start id=b name=fast
  tool_execution_end   id=a name=slow is_error=false
  tool_execution_end   id=b name=fast is_error=false
```

报告没了，整个程序正常结束。这次两个工具几乎同时跑完，谁先谁后每次可能不一样，这里是 `a` 在前。把 `demo/main.go` 也改回去。

`done` 建的时候带了容量 `len(calls)`，管子里能存下所有的号，放号的一方不用等有人来取。代码注释写了原因：要是某个 sink 在发 `tool_execution_end` 时 panic（Go 的崩溃），循环就从这里一路退出去，没人再取号。管子要是没有容量，还没跑完的工具就会卡在 `done <- i` 上，永远退不出来。sink 的 panic 本身会一路传到调用 `RunAgentLoop` 的人手里，`TestLoopSinkPanicReachesCaller` 查的就是这个。

### 循环会等每一个工具

取号的那个 `for` 要取满 `len(calls)` 次才往下走。要是有一个工具永远不返回呢？再做一个试验。demo 下半段的 `slow` 要等 `release` 被关上才返回，关它的是 sink，在看到 `b` 的 `tool_execution_end` 时。把关它的那一行删掉，`demo/main.go`：

```diff
 		if end, ok := e.(agent.ToolExecutionEnd); ok && end.ToolCallID == "b" {
-			close(release)
 		}
```

运行，下半段停在这里：

```
  tool_execution_start id=b name=fast
  tool_execution_end   id=b name=fast is_error=false
fatal error: all goroutines are asleep - deadlock!

goroutine 1 [chan receive]:
```

后面的调用栈没贴，其中一行指向 `loop.go:144`。`fast` 结束了，`slow` 永远等着，循环卡在 `loop.go` 的第 144 行，也就是 `i := <-done`。这个 demo 里除了它们没有别的 goroutine 了，Go 发现谁都动不了，就报了 `deadlock` 退出。真实的程序里往往还有别的 goroutine 在跑，Go 看不出来，程序就一声不吭地卡住。

![铁头站在写着 done 的管子口下面，双手捧着等号掉下来，旁边挂着 slow 牌子的人趴在地上睡着了](illustration/04-wait-for-slow.png)

循环自己不会丢下一个工具不管。想让它停，唯一的办法是 `ctx`：调用方喊停，工具看到 `ctx` 被取消，自己返回。所以 `agent/tool.go` 里，`Execute` 上面写着这条要求，从第 3 章拷来的文件里没有这两行，要自己加上：

```go
	// Execute must honour ctx: the agent loop waits for every tool call to
	// return, so a tool that ignores cancellation keeps the loop from returning.
	Execute func(ctx context.Context, args json.RawMessage) (string, error)
```

`NewTool` 的注释里也有同样一句，同样要加上：

```go
// NewTool builds a Tool whose arguments are decoded into A before run is called.
// run must honour ctx, because the agent loop waits for it to return.
```

试验做完，改回去。

### 第 6 步：demo 和测试（`demo/main.go`）

demo 的上半段你已经看全了。下半段有一处要说：`slow` 等 `release`，sink 看到 `b` 结束才关 `release`。所以 `slow` 一定在 `b` 的 `tool_execution_end` 发出去以后才返回，输出里永远是 `b` 在 `a` 前面，每次一字不差。这个 sink 只是关一个 channel，不等任何东西，没有违反 `EventSink` 注释里「不能等后面的事件」那一条。

其余的是管道：`eventPrinter` 一行打印一个事件，把连着的 `message_update` 折成一行，在 `turn_start` 和 `turn_end` 之间加两格缩进。`demo/main.go` 里还有一个 `--real` 开关，`go run ./demo --real` 用 `AFZ_BASE_URL`、`AFZ_API_KEY`、`AFZ_MODEL` 指定的真实模型跑一次读 `go.mod` 的问题，工具同样是 `read`。这个入口没有对真实接口跑过。真模型可以让 `read` 读它想读的任何路径，绝对路径也行（第 3 章第 3 步说过 `read` 不限制路径），读到的内容会发给模型服务；限制是第 10 章的事。

循环的测试在 `agent/loop_test.go`：

```
go test -race ./agent -run TestLoop -v
```

```
=== RUN   TestLoopReadThenAnswerEventOrder
--- PASS: TestLoopReadThenAnswerEventOrder (0.01s)
=== RUN   TestLoopSendsToolResultBackToModel
--- PASS: TestLoopSendsToolResultBackToModel (0.01s)
=== RUN   TestLoopRunsToolCallsInParallel
--- PASS: TestLoopRunsToolCallsInParallel (0.00s)
=== RUN   TestLoopStopsOnModelError
--- PASS: TestLoopStopsOnModelError (0.00s)
=== RUN   TestLoopAbortedBeforeStart
--- PASS: TestLoopAbortedBeforeStart (0.00s)
=== RUN   TestLoopAbortDuringToolsStillRecordsEveryResult
--- PASS: TestLoopAbortDuringToolsStillRecordsEveryResult (0.00s)
=== RUN   TestLoopToolPanicBecomesErrorResult
--- PASS: TestLoopToolPanicBecomesErrorResult (0.00s)
=== RUN   TestLoopDoesNotMutateCallerMessages
--- PASS: TestLoopDoesNotMutateCallerMessages (0.00s)
=== RUN   TestLoopSinkPanicReachesCaller
--- PASS: TestLoopSinkPanicReachesCaller (0.00s)
PASS
ok  	afz/agent	1.496s
```

前四个是这一页做过的事：事件顺序、第二次请求带着工具结果、两个工具并行、模型出错就停。`TestLoopAbortDuringToolsStillRecordsEveryResult` 在工具开始时喊停，查的是每个调用仍然有一条工具结果，只是都标成出错。测试里收事件的 `recorder` 往一个不加锁的切片里追加，有意的：只要哪天 `emit` 被两个 goroutine 同时调用，`-race` 就会叫。耗时每次不一样。

## 旁白

主线走完了。下面两段是路上绕开的东西，跳过不影响后面的章节。

### 旁白 1：循环变量和 goroutine

`for i, call := range calls` 里开的 goroutine 直接用了 `i` 和 `call`。在 Go 1.22 以前，整个循环只有一个 `i`、一个 `call`，每一圈改它的值，goroutine 真正跑起来时，读到的可能已经是最后一圈的值，三个 goroutine 都去跑最后一个调用。当时的写法是把它们当参数传进去：`go func(i int, call ai.ToolCall) { ... }(i, call)`。从 Go 1.22 起，每一圈都有自己的 `i` 和 `call`，直接用就是对的。这一章的 `go.mod` 写的是 `go 1.23`，所以代码里没有那层参数。

### 旁白 2：一个大锁也能消掉报告

试验里的数据竞争，也可以在循环里加一把锁来消：goroutine 调用 `emit` 前先上锁，发完再开。这样 sink 不会同时被调用两次，`-race` 也不会报。我们没这样做，因为 sink 仍然会在工具的 goroutine 上跑。sink 一旦 panic，崩在一个没人能接住的 goroutine 上，整个程序就退出了，调用方没有机会处理。我们的写法里，所有事件都在调用方自己的 goroutine 上交出，sink 出了事，调用方用 `recover` 就能接住。

## 对照 pi

这一章照的是 pi 的 [`packages/agent/src/agent-loop.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts)，下面每一条都对着 `v1.7.0` 的源码。

**事件是同一套，顺序也一样。** pi 的[事件类型](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L528)和我们的名字一一对应，注释里对一轮的定义也一样：[一次模型回答，加上它带出来的工具调用和结果](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L532)。pi 的文档画了[带工具调用时的事件顺序](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/README.md#L83)，和 demo 的上半段一行一行对得上。pi 多一种事件 [`tool_execution_update`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L542)，让跑得久的工具中途报告进度，我们没做。

**事件也是 pi 的循环对外的唯一接口。** pi 的 [`runAgentLoop`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L111) 和我们一样，收一个 `emit`，把所有事件交给它。听事件的人里，`Agent` 在 [`processEvents`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L575) 里[收到 `message_end` 时把消息记进自己的状态](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L585)，coding agent 的会话[收到 `message_end` 时把消息写进会话文件](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1216)。循环里没有一行认识它们。

**pi 的循环是两层。** pi 的 [`runLoop`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L172) 有一个[外层循环](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L187)和一个[内层循环](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L191)。内层就是我们这个循环：请求模型，执行工具，再请求，另外还处理用户在运行中插的话。外层在 agent 本来要停下时，看看有没有排着队的后续消息，有就接着转。插话和后续消息是第 5 章的事。出错时的出口和我们一样：结束原因是 `error` 或 `aborted` 时，[发 `turn_end` 和 `agent_end`，直接返回](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L254)，不看里面的工具调用。没 `start` 就失败的回答，pi 同样[先补一个 `message_start`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L461)。

**pi 默认并行，也能一个一个跑。** pi 的 [`executeToolCalls`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L518) 在两种跑法之间选：配置里的 `toolExecution` 是 `sequential`，或者这批调用里有哪个工具[声明了自己的 `executionMode` 是 `sequential`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L503)，[整批就一个一个跑](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L529)，否则走 [`executeToolCallsParallel`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L592)。`toolExecution` 的[默认值是 `parallel`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L315)。我们只做了并行这一种。

**并行时的事件顺序，pi 和我们一样。** pi 的[注释](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L39)写明：`tool_execution_end` 按完成顺序发，工具结果消息在后面按调用顺序发。代码里，pi [按调用顺序逐个发 `tool_execution_start`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L602)，每发一个就[检查这个调用](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L610)（找工具、校验参数、跑执行前的钩子）。这一步就失败的调用，当场[发它的 `tool_execution_end`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L617)，然后才轮到下一个调用的 start。所以 pi 的 start 并不总是全在 end 前面：参数不合法的调用，它的 end 会夹在后面几个 start 中间。我们把校验放进了 `RunToolCall`，和执行一起在 goroutine 里跑，所以 start 全在前面。通过检查的调用各自执行，[跑完自己发 `tool_execution_end`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L641)，全部跑完以后，[工具结果消息按调用顺序发](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L650)。

**pi 的工具自己发结束事件，我们不能。** 上一条里，pi 让每个跑完的工具在自己那段代码里调用 `emit`，也就是我们那个试验的写法。pi 跑在 Node.js 上，JavaScript 代码只在一个线程里跑，两段代码不会真的同时执行，所以这样写不会出数据竞争。pi 的 `emit` 还可以是异步的，[循环会等它完成](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L126)。Go 的 goroutine 是真的同时跑，所以我们多了一根管子，把所有的 `emit` 收回循环自己的 goroutine 上。

**pi 在请求前和工具前后各有几处可以插手，我们都没有。** 请求模型前，pi 先调用 [`prepareRequest`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L228)，可以换掉这次请求用的上下文和模型；再用 [`transformContext`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L399) 改写消息，比如删掉太旧的；最后用 [`convertToLlm`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L404) 把 agent 层的消息翻译成模型认识的消息。工具执行前有 [`beforeToolCall`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L737)，可以拦下这次调用；执行后有 [`afterToolCall`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L873)，可以改写结果。`transformContext`、`convertToLlm`、`beforeToolCall`、`afterToolCall` 这四个第 9 章加上。`prepareRequest` 在 pi 的 coding agent 里[由会话装上](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L854)：每次请求前，[从会话记录重建要发的消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L858)；请求要转给按需选路的虚拟模型时，还在这里[检查是否超过压缩阈值，超过就先压缩](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L903)。普通模型的阈值压缩不在这里，而是在[两轮之间](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L970)。这两件事在这本教程里是第 8 章（从会话文件重建上下文）和第 11 章（上下文压缩）的内容。

**输出被截断时，pi 不执行工具调用。** 结束原因是 `length`，说明回答写到一半碰到了长度上限，里面的工具参数可能是残的。pi 这时[不执行这条消息里的任何工具调用](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L272)，而是用 [`failToolCallsFromTruncatedMessage`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L488) 给每个调用回一条出错的结果，让模型重发。我们的循环碰到这种回答会照样执行，第 12 章加上这一条。

## 你现在手里有什么

回到开头：模型说要读文件，然后呢？然后循环去读，把结果连同整段对话送回去，再问一次，直到模型不再调用工具。

具体到代码，你手里有这些：

- `RunAgentLoop(ctx, prompts, agentCtx, cfg, emit)`：转到模型不再调用工具，或者模型出错、被喊停为止，交回这次运行添进对话的消息。
- 九种事件。每条消息一对 `message_start`、`message_end`；每次工具执行一对 `tool_execution_start`、`tool_execution_end`；每轮一对 `turn_start`、`turn_end`。
- 几条能依赖的规矩：所有事件在调用方的 goroutine 上一个一个交出；`tool_execution_start` 和工具结果按调用顺序，`tool_execution_end` 按完成顺序；循环等每一个工具，所以工具要听 `ctx` 的。

现在每跑一次都要重新调用 `RunAgentLoop`，对话也得调用方自己攒着。第 5 章做一个有状态的 `Agent`：它自己记着对话，运行中可以喊停，可以插一句话，也可以排一句等它说完再问。

## 这一章的文件

```changes
A agent/event.go
A agent/loop.go
A agent/loop_test.go
M agent/tool.go
M demo/main.go
```

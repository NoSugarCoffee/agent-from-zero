# 第 5 章 有状态的 Agent：订阅、中断、插话与排队

你用编程 agent 的时候大概碰到过这种事：它正在读一个文件，你想起来还要它顺便看点别的，于是又打了一句。这句话什么时候到模型那里？马上塞进去，还是等它手头的事做完？

![屋里的人正在读 package.json，铁头拿着写有「顺便告诉我版本号」的纸条在门口等着，没有往里塞](illustration/01-wait-at-the-door.png)

第 4 章的 `RunAgentLoop` 回答不了这个问题。它是一个函数：调用，跑到模型不再调工具，返回。跑的时候外面插不进话，也喊不了停；跑完它就把这段对话忘了，下次调用又从零开始。

这一章做完，你手里有一个 `Agent`。它记着整段对话，允许好几处代码同时看它的事件，跑着的时候可以喊停（`Abort`），可以插一句话（`Steer`），也可以排一句等它忙完再说的话（`FollowUp`）。代码已经写好了，先跑起来：

```
cd chapters/05-agent
go run ./demo
```

```demo
== 插话 ==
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
  message_start        角色=user
  message_end          角色=user
  message_start        角色=assistant
  message_update       共 6 个
  message_end          角色=assistant
turn_end             工具结果 0 条
agent_end            新增消息 5 条
对话：user assistant toolResult user assistant

== 后续消息 ==
agent_start
turn_start
  message_start        角色=user
  message_end          角色=user
  message_start        角色=assistant
  message_update       共 3 个
  message_end          角色=assistant
turn_end             工具结果 0 条
turn_start
  message_start        角色=user
  message_end          角色=user
  message_start        角色=assistant
  message_update       共 1 个
  message_end          角色=assistant
turn_end             工具结果 0 条
agent_end            新增消息 4 条
对话：user assistant user assistant

== 中断 ==
agent_start
turn_start
  message_start        角色=user
  message_end          角色=user
  message_start        角色=assistant
  message_update       共 3 个
  message_end          角色=assistant
turn_end             工具结果 0 条
agent_end            新增消息 2 条
对话：user assistant
结束原因=aborted 已收到文本="从前有座山，"
```

## 一起读这三段

demo 用假模型跑了三次，每次用一个新的 `Agent`。每行一个事件，名字和第 4 章的一样。缩进的行属于同一轮（turn），一轮就是一次模型请求，加上它引出的工具调用。每段最后的 `对话：` 是跑完以后 `Agent` 手里的整段对话，每条消息只打印了角色。

### 插话：等这一轮做完

第一段，用户问「package.json 里有什么？」，模型要读文件。demo 在工具开始执行时插了一句话，`demo/main.go`：

```go
	steerAgent.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "tool_execution_start" {
			steerAgent.Steer(ai.UserMessage{Text: "顺便告诉我版本号"})
		}
	})
```

`Subscribe` 登记一个监听器（listener），也就是一个函数，`Agent` 每发一个事件就调用它一次。这个监听器等到 `tool_execution_start`，就调用 `Steer`，把「顺便告诉我版本号」交给 `Agent`。

可这句话没有马上出现在输出里。往下看：工具跑完（`tool_execution_end`），结果进了对话（`角色=toolResult`），这一轮结束（`turn_end`）。第二轮一开头，才是一条 `角色=user` 的消息，那就是插进来的话。接着模型回答，这次没有工具调用，`Agent` 停下。最后一行把顺序写得清清楚楚：`user assistant toolResult user assistant`。

为什么不马上塞进去？看看它会落在对话的哪个位置。用户打字的那一刻，模型已经交出了工具调用 `call_1`，`read` 正在跑。要是这时就放进对话，它会夹在 `call_1` 和它的结果中间：

```
user        package.json 里有什么？
assistant   调用 read，id=call_1
user        顺便告诉我版本号      ← 夹在这里
toolResult  call_1 的结果
```

模型接口要求一个工具调用后面紧跟着它的结果，这样的对话发过去会被拒绝。再说，就算能放进去也没用：模型这一次的请求早就发出去了，新的话只能搭下一次请求的车，而下一次请求要等工具结果回来才发。所以插话就等到那个时候：这一轮的工具全部做完，下一次请求之前。这种运行中插进来、等这一轮做完才进对话的话，pi 叫它 steering，我们叫它插话，方法名是 `Steer`。

![左边是插话马上塞进去时夹在 call_1 和它的结果之间，右边是它实际排在 turn_end 之后、第二轮的开头，红色是它实际的位置，铁头指着它](diagram/steer-position.svg)

### 后续消息：等它本来要停

第二段，demo 在 `Prompt` 之前就排好了一句：

```go
	followUpAgent.FollowUp(ai.UserMessage{Text: "用四个字总结"})
	promptPrinted(followUpAgent, "介绍一下你自己")
```

第一轮是「介绍一下你自己」和模型的回答。模型没调工具，照第 4 章的循环，运行到这里就结束了。但 `Agent` 发现还有一句排着，于是开了第二轮：先送进「用四个字总结」，再请求一次模型，模型答「能读文件」，就是那 `共 1 个` 的 `message_update`。这种话叫后续消息（follow-up），方法名是 `FollowUp`。

插话和后续消息都是排着队的话，区别在等到什么时候：插话等这一轮做完，后续消息等 agent 没事可做。

![turn_end 的铃一响，铁头就把 Steer 盘子里的纸条倒进窗口，另一只手按住 FollowUp 盘子不动，窗口里的人还在忙](illustration/02-two-plates.png)

### 中断：说了一半的话留下

中断就是前几章说的喊停。第三段，假模型念一个故事，每段两个字。demo 数着 `message_update`，数到第 3 个就调用 `Abort()`：

```go
	updates := 0
	abortAgent.Subscribe(func(e agent.AgentEvent) {
		if e.Type() == "message_update" {
			updates++
			if updates == 3 {
				abortAgent.Abort()
			}
		}
	})
```

输出里 `共 3 个` 之后，助手消息就结束了，接着是 `turn_end` 和 `agent_end`。最后一行，结束原因 `aborted`，收到的文本「从前有座山，」，正好三段。说了一半的话没有丢，它作为一条结束原因为 `aborted` 的助手消息留在了对话里。第 1 章的试验 3 见过同样的事，那次是我们自己调 `cancel()`，这次是 `Abort` 替我们调。

还有一处值得看：三段的最后都有一行 `对话：`。`Prompt` 返回以后，`Agent` 还记着整段对话，下一次 `Prompt` 会接着往下说。下面的试验 1 就从这一点开始。

## 动手改六次

下面的试验都改 `demo/main.go`，改完运行 `go run ./demo`。每做完一个，就用 `git checkout demo/main.go` 改回原样，再做下一个。

### 试验 1：循环记不住，`Agent` 记得住

先让问题发生。在 `runScripted` 末尾的 `return 0` 前面加几行，用第 4 章的 `RunAgentLoop` 连着问两次：

```diff
 	fmt.Printf("结束原因=%s 已收到文本=%q\n", last.StopReason, last.Text())
+
+	fmt.Println()
+	loopFaux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "你好"}), ai.FauxMessage(ai.TextContent{Text: "不知道"}))
+	for _, text := range []string{"我叫小王", "我叫什么？"} {
+		agent.RunAgentLoop(context.Background(), []agent.AgentMessage{ai.UserMessage{Text: text}},
+			agent.AgentContext{}, agent.LoopConfig{Stream: loopFaux.Stream}, func(agent.AgentEvent) {})
+	}
+	fmt.Println("第二次请求里的消息条数：", len(loopFaux.Calls()[1].Messages))
 	return 0
```

`loopFaux.Calls()` 是假模型记下的每一次请求。运行，原来的输出后面多出一个空行和一行：

```
第二次请求里的消息条数： 1
```

问「我叫什么？」的时候，模型只收到了这一句。「我叫小王」和模型的「你好」，在第一次 `RunAgentLoop` 返回时就扔掉了。想接着聊，调用方得自己把对话存起来，下次再传进去。

`Agent` 替我们存。把 `for` 那几行换掉：

```diff
-	for _, text := range []string{"我叫小王", "我叫什么？"} {
-		agent.RunAgentLoop(context.Background(), []agent.AgentMessage{ai.UserMessage{Text: text}},
-			agent.AgentContext{}, agent.LoopConfig{Stream: loopFaux.Stream}, func(agent.AgentEvent) {})
-	}
+	keeper := agent.NewAgent(agent.AgentOptions{SystemPrompt: "", Tools: nil, Messages: nil, Stream: loopFaux.Stream})
+	for _, text := range []string{"我叫小王", "我叫什么？"} {
+		keeper.Prompt(context.Background(), ai.UserMessage{Text: text})
+	}
```

再运行，最后一行变成：

```
第二次请求里的消息条数： 3
```

3 条：「我叫小王」、模型的「你好」、「我叫什么？」。改回去。

### 试验 2：插话来得早，来得晚

插话落在哪儿，看它什么时候到。把第一段里的 `"tool_execution_start"` 换成 `"agent_start"`，一开始跑就插：

```diff
-		if e.Type() == "tool_execution_start" {
+		if e.Type() == "agent_start" {
```

这个试验和下一个试验的输出大半和 demo 的第一段一样，下面只贴变了的部分。第一段的开头变成：

```
agent_start
turn_start
  message_start        角色=user
  message_end          角色=user
  message_start        角色=user
  message_end          角色=user
  message_start        角色=assistant
  message_update       共 8 个
  message_end          角色=assistant
```

中间没有贴的 11 行和 demo 一样，只是第二轮开头不再有那一对 `角色=user`。最后一行是：

```
对话：user user assistant toolResult assistant
```

插的话紧跟在问题后面，还在第一轮里。`agent_start` 的时候模型一次都没被请求过，所以「下一次请求之前」就是第一次请求之前，模型头一回就看到了两句话。

再换成最晚的 `"agent_end"`：

```diff
-		if e.Type() == "tool_execution_start" {
+		if e.Type() == "agent_end" {
```

从开头到第一个 `turn_end` 和 demo 一样，没有贴。从第二个 `turn_start` 起是：

```
turn_start
  message_start        角色=assistant
  message_update       共 6 个
  message_end          角色=assistant
turn_end             工具结果 0 条
agent_end            新增消息 4 条
对话：user assistant toolResult assistant
```

这回插的话没进对话，`新增消息 4 条`。`agent_end` 是一次运行的最后一个事件，循环已经不再看队列了。话没丢，它还排在 `Agent` 的队列里，下一次 `Prompt` 一开始就会被取走，`agent/agent_test.go` 里的 `TestAgentKeepsLateSteeringForTheNextRun` 测的就是这件事。改回去。

### 试验 3：一次插两句

在 `Steer` 下面再插一句：

```diff
 			steerAgent.Steer(ai.UserMessage{Text: "顺便告诉我版本号"})
+			steerAgent.Steer(ai.UserMessage{Text: "再告诉我 name"})
```

第一段从开头到第一个 `turn_end` 和 demo 一样，没有贴。从第二个 `turn_start` 起是：

```
turn_start
  message_start        角色=user
  message_end          角色=user
  message_start        角色=user
  message_end          角色=user
  message_start        角色=assistant
  message_update       共 6 个
  message_end          角色=assistant
turn_end             工具结果 0 条
agent_end            新增消息 6 条
对话：user assistant toolResult user user assistant
```

第二轮开头是两条 `角色=user`：两句一起进了对话，模型一次请求就看到两句。我们的队列每次都整个取空。pi 默认不是这样取的，见「对照 pi」。改回去。

### 试验 4：后续消息换成插话

把第二段的 `FollowUp` 换成 `Steer`：

```diff
-	followUpAgent.FollowUp(ai.UserMessage{Text: "用四个字总结"})
+	followUpAgent.Steer(ai.UserMessage{Text: "用四个字总结"})
```

第二段变成：

```
== 后续消息 ==
agent_start
turn_start
  message_start        角色=user
  message_end          角色=user
  message_start        角色=user
  message_end          角色=user
  message_start        角色=assistant
  message_update       共 3 个
  message_end          角色=assistant
turn_end             工具结果 0 条
agent_end            新增消息 3 条
对话：user user assistant
```

只剩一轮了。「用四个字总结」在模型第一次回答之前就进了对话，和「介绍一下你自己」挨在一起，假模型的第二条台词「能读文件」没用上。同一句话，排成后续消息是「你先答完，再答这个」，排成插话是「答之前先看看这个」。改回去。

### 试验 5：跑着的时候再调 `Prompt`

插话和后续消息都要排队。那不排队，跑着的时候直接再调一次 `Prompt` 行不行？在 `return 0` 前面加：

```diff
 	fmt.Printf("结束原因=%s 已收到文本=%q\n", last.StopReason, last.Text())
+
+	fmt.Println()
+	busy := agent.NewAgent(agent.AgentOptions{SystemPrompt: "", Tools: nil, Messages: nil,
+		Stream: ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "好"})).Stream})
+	busy.Subscribe(func(e agent.AgentEvent) {
+		if e.Type() == "agent_start" || e.Type() == "agent_end" {
+			fmt.Println(e.Type(), "里再调 Prompt：", busy.Prompt(context.Background(), ai.UserMessage{Text: "插队"}))
+		}
+	})
+	busy.Prompt(context.Background(), ai.UserMessage{Text: "你好"})
 	return 0
```

运行，原来的输出后面多出一个空行和两行：

```
agent_start 里再调 Prompt： agent is already processing a prompt; use Steer or FollowUp to queue a message, or wait for the run to finish
agent_end 里再调 Prompt： agent is already processing a prompt; use Steer or FollowUp to queue a message, or wait for the run to finish
```

两次拿到的都是 `agent.ErrBusy`。一个 `Agent` 同一时间只跑一次运行，跑着的时候 `Prompt` 不排队，直接拒绝，错误信息告诉你改用 `Steer` 或 `FollowUp`，或者等这次跑完。注意第二行。`IsStreaming()` 报告 `Agent` 是否正在运行，而 `agent_end` 的监听器运行时它仍然是 true，所以在那里调 `Prompt` 也拿到 `ErrBusy`。

你可能会问，`Prompt` 为什么不干脆等前一次跑完再跑？从另一个 goroutine 调用时，等一等确实行得通；可监听器就跑在这次运行里面，在监听器里等，就是监听器在等运行结束，运行在等监听器返回，永远等不到。所以 `Prompt` 一律拒绝，不等。改回去。

### 试验 6：工具跑着的时候喊停

把第一段的 `Steer` 换成 `Abort`，再打印最后两条消息的细节：

```diff
 		if e.Type() == "tool_execution_start" {
-			steerAgent.Steer(ai.UserMessage{Text: "顺便告诉我版本号"})
+			steerAgent.Abort()
 		}
 	})
 	promptPrinted(steerAgent, "package.json 里有什么？")
+	msgs := steerAgent.Messages()
+	fmt.Printf("工具结果=%q 结束原因=%s\n", msgs[2].(ai.ToolResultMessage).Text, msgs[3].(ai.AssistantMessage).StopReason)
```

第一段变成：

```
== 插话 ==
agent_start
turn_start
  message_start        角色=user
  message_end          角色=user
  message_start        角色=assistant
  message_update       共 8 个
  message_end          角色=assistant
  tool_execution_start id=call_1 name=read
  tool_execution_end   id=call_1 name=read is_error=true
  message_start        角色=toolResult
  message_end          角色=toolResult
turn_end             工具结果 1 条
turn_start
  message_start        角色=assistant
  message_end          角色=assistant
turn_end             工具结果 0 条
agent_end            新增消息 4 条
对话：user assistant toolResult assistant
工具结果="Operation aborted" 结束原因=aborted
```

两处变了。`is_error=true`，工具结果是 `Operation aborted`：`read` 根本没去读文件。第二轮的助手消息只有 `message_start` 和 `message_end`，中间一个 `message_update` 也没有，结束原因 `aborted`：模型请求一开始就被拦下了。一次 `Abort`，工具和模型请求都听到了。它是怎么传过去的，写到第 6 步再看。改回去。

## 现在把它写出来

代码在 `chapters/05-agent`，它是第 4 章的完整拷贝，加上这一章动过的文件，清单在最后。我们先给循环开两个取队列的口子，再在外面包一层 `Agent`。

### 第 1 步：循环去两个队列里取话（`agent/loop.go`）

循环自己不存排队的话，它只知道去哪儿取。`LoopConfig` 里除了 `Stream`，还有两个函数：

```go
	// GetSteeringMessages returns and removes the messages to inject before the next model request.
	GetSteeringMessages func() []AgentMessage
	// GetFollowUpMessages returns and removes the messages to run when the agent would otherwise stop.
	GetFollowUpMessages func() []AgentMessage
```

两个都是「取走并清空」：调用一次，拿走队列里的话，队列变空。循环通过一个小函数 `take` 调它们：

```go
// take empties a queue through its function; a nil function is an empty queue.
func take(queue func() []AgentMessage) []AgentMessage {
	if queue == nil {
		return nil
	}
	return queue()
}
```

看第 3 行。函数是 `nil` 就当队列是空的，所以直接调用 `RunAgentLoop` 又不给这两个函数时，循环和第 4 章跑得一模一样，测试 `TestLoopWithNilQueueFuncsMatchesChapter4` 守着这一点。

用户的问题、插话、后续消息、工具结果，都是整条到达的消息。它们用同一个小函数 `deliver` 送进对话：

```go
	// deliver is for messages that arrive whole: prompts, queued messages, tool results.
	deliver := func(m AgentMessage) {
		emit(MessageStart{Message: m})
		record(m)
		emit(MessageEnd{Message: m})
	}
```

所以屏幕上它们都是一对挨着的 `message_start`、`message_end`。问题送进对话以后，第一次请求之前，先取一次插话：

```go
	emit(AgentStart{})
	emit(TurnStart{})
	for _, p := range prompts {
		deliver(p)
	}

	pending := take(cfg.GetSteeringMessages)
	firstTurn := true
```

`pending` 是等着进对话的话。试验 2 里 `agent_start` 时插的那句，就是在这一行被取走的，所以它紧跟在问题后面。

然后是两层循环。里层的开头：

```go
run:
	for {
		hasToolCalls := true
		for hasToolCalls || len(pending) > 0 {
			if !firstTurn {
				emit(TurnStart{})
			}
			firstTurn = false
			for _, m := range pending {
				deliver(m)
			}
			pending = nil
```

里层的条件是「还有工具调用，或者还有话等着进对话」。每一轮先把 `pending` 送进对话，然后才请求模型。`firstTurn` 只管 `turn_start`：第一轮的 `turn_start` 在送问题之前已经发过了。

请求模型这一段和第 4 章一样，只是被中断或出错时跳出两层：

```go
			assistant := streamAssistantResponse(ctx, cfg.Stream, req, emit)
			record(assistant)

			if assistant.StopReason == ai.StopReasonError || assistant.StopReason == ai.StopReasonAborted {
				emit(TurnEnd{Message: assistant})
				break run
			}
```

`break run` 跳出的是贴着 `run:` 标签的外层 `for`，也就是整个循环。所以模型请求以 `aborted` 结束以后，两个队列都不会再看。试验 6 的第二轮就停在这里。要是 `Abort` 落在工具执行期间，像试验 6 那样，那一轮的 `turn_end` 之后还会照常取一次插话，下一次模型请求一开始就以 `aborted` 结束，运行才停。

里层的结尾和外层的剩下部分：

```go
			emit(TurnEnd{Message: assistant, ToolResults: results})
			pending = take(cfg.GetSteeringMessages)
		}

		pending = take(cfg.GetFollowUpMessages)
		if len(pending) == 0 {
			break
		}
	}
```

每轮 `turn_end` 之后取一次插话，取到了，里层就再转一轮。里层停下，说明既没有工具调用也没有插话，agent 本来要停了，这时才取后续消息。取到了，它们成为新的 `pending`，外层再转一圈，进入新的一轮。没取到，`break`，发 `agent_end`。

![RunAgentLoop 的里外两层循环，三处 take 标成红色：开始时、每轮 turn_end 之后、本来要停时，铁头指着它们](diagram/two-loops.svg)

拿第一段输出对一遍。第一轮读文件，`turn_end` 之后 `take` 取到「顺便告诉我版本号」，里层再转。第二轮先送进这句话，模型直接回答，`turn_end` 之后插话队列已经空了，里层结束。外层取后续消息，也是空的，运行结束。

`agent/loop_test.go` 里有四个测试专管队列，跑一下：

```
go test ./agent -run 'TestLoopInjects|TestLoopRunsFollowUp|TestLoopSteeringBefore|TestLoopWithNil' -v
```

```
=== RUN   TestLoopInjectsSteeringAfterTheTurn
--- PASS: TestLoopInjectsSteeringAfterTheTurn (0.01s)
=== RUN   TestLoopRunsFollowUpOnlyWhenIdle
--- PASS: TestLoopRunsFollowUpOnlyWhenIdle (0.00s)
=== RUN   TestLoopSteeringBeforeFollowUp
--- PASS: TestLoopSteeringBeforeFollowUp (0.00s)
=== RUN   TestLoopWithNilQueueFuncsMatchesChapter4
--- PASS: TestLoopWithNilQueueFuncsMatchesChapter4 (0.00s)
PASS
ok  	afz/agent	0.460s
```

第三个测试同时排了插话和后续消息，检查插话先进对话。耗时每次不一样。

### 第 2 步：`Agent` 手里有什么（`agent/agent.go`）

```go
type Agent struct {
	systemPrompt string
	tools        []Tool
	stream       ai.StreamFunc

	mu        sync.Mutex
	messages  []AgentMessage
	steering  []AgentMessage
	followUp  []AgentMessage
	listeners []*subscription
	// cancel stops the run in flight; it is non-nil exactly while a run is active.
	cancel context.CancelFunc
}
```

上面三个字段由 `NewAgent` 填好，以后不再变。`mu` 下面的五个会在运行中变：对话 `messages`，两个队列，监听器列表，这次运行的 `cancel` 函数。它们都由一把锁 `mu` 保护，碰它们之前先上锁。为什么非锁不可？因为改它们的代码可能跑在不同的 goroutine 上，第 8 步让 Go 当场抓给你看。

`cancel` 有一个额外的用处：它不是 `nil`，就说明正在运行。`IsStreaming` 读的就是它。

`NewAgent` 把 `opts.Messages` 用 `slices.Clone` 拷一份，作为对话的开头。这样调用方手里的切片和 `Agent` 的对话不共用一块内存，谁改了都不影响对方。

### 第 3 步：`Prompt`（`agent/agent.go`）

上半在锁里做准备：

```go
func (a *Agent) Prompt(ctx context.Context, messages ...AgentMessage) error {
	a.mu.Lock()
	if a.cancel != nil {
		a.mu.Unlock()
		return ErrBusy
	}
	runCtx, cancel := context.WithCancel(ctx)
	a.cancel = cancel
	// handle appends to a.messages while the loop runs, so the loop gets its own copy.
	agentCtx := AgentContext{SystemPrompt: a.systemPrompt, Messages: slices.Clone(a.messages), Tools: a.tools}
	a.mu.Unlock()
```

`a.cancel != nil` 就是正在运行，解锁，返回 `ErrBusy`，这是试验 5。否则，从调用方给的 `ctx` 派生一个可以取消的 `runCtx`，把 `cancel` 存下来给 `Abort` 用。最后把对话拷一份交给循环，注释写了原因：运行中 `handle` 会往 `a.messages` 里追加，循环得有自己的一份。检查和存 `cancel` 在同一次上锁里完成，所以两个 goroutine 同时调 `Prompt`，只有一个能跑起来。

下半：

```go
	defer func() {
		a.mu.Lock()
		a.cancel = nil
		a.mu.Unlock()
		cancel()
	}()

	cfg := LoopConfig{
		Stream:              a.stream,
		GetSteeringMessages: func() []AgentMessage { return a.drain(&a.steering) },
		GetFollowUpMessages: func() []AgentMessage { return a.drain(&a.followUp) },
	}
	RunAgentLoop(runCtx, messages, agentCtx, cfg, a.handle)
	return nil
}
```

`defer` 保证运行结束时把 `cancel` 清回 `nil`，监听器 panic 时也一样，`Agent` 重新空闲。两个取队列的函数都交给 `a.drain`，第 4 步看它。倒数第二行在当前 goroutine 上跑循环，跑完 `Prompt` 才返回。

也就是说 `Prompt` 会阻塞：它在调用它的那个 goroutine 上把整次运行跑完。除了 `ErrBusy`，它总是返回 `nil`。运行是正常结束、被中断还是出了错，看对话最后一条消息的 `StopReason`，和第 1 章把喊停和调用失败都写成一条回答、装进 `EventError` 交出来是一个路数。想让它不阻塞，调用方自己写 `go a.Prompt(ctx, ...)`。要不要另开 goroutine，Go 的习惯是留给调用方决定。

阻塞还有一个后果。调用 `Prompt` 的 goroutine 被占住了，运行中能调 `Steer`、`Abort` 的代码只能在两种地方：一是监听器，demo 的第一段（插话）和第三段（中断）都是这样；二是另一个 goroutine，比如 `--real` 模式里等 Ctrl+C 的那个（旁白 2）。监听器和循环在同一个 goroutine 上，另一个 goroutine 不在。另一个 goroutine 上的调用，就是要加锁的原因。

### 第 4 步：排队和喊停（`agent/agent.go`）

`Steer` 上锁，往队列末尾追加：

```go
func (a *Agent) Steer(message AgentMessage) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.steering = append(a.steering, message)
}
```

`defer a.mu.Unlock()` 是「函数返回前开锁」。`FollowUp` 和它一样，只是追加到 `a.followUp`。循环来取的时候调 `drain`：

```go
// drain empties one of the queues and returns what it held.
func (a *Agent) drain(queue *[]AgentMessage) []AgentMessage {
	a.mu.Lock()
	defer a.mu.Unlock()
	taken := *queue
	*queue = nil
	return taken
}
```

参数是队列的指针，所以一个 `drain` 能给两个队列用。它拿走整个切片，把队列设成 `nil`，这就是试验 3 两句一起进去的原因。`drain` 和 `Steer` 都在锁里，所以一句话要么在这次 `drain` 之前进队列，被这次取走；要么在之后进，留给下一次。不会被取两次，也不会丢。

`Abort` 只是在锁里调用存下来的 `cancel`：

```go
func (a *Agent) Abort() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
}
```

没在运行时 `cancel` 是 `nil`，`Abort` 什么也不做，不会影响下一次 `Prompt`。

### 第 5 步：先记下，再通知（`agent/agent.go`）

循环发出的每个事件都交给 `a.handle`：

```go
func (a *Agent) handle(e AgentEvent) {
	a.mu.Lock()
	if end, ok := e.(MessageEnd); ok {
		a.messages = append(a.messages, end.Message)
	}
	// Call a snapshot after unlocking: a listener may re-enter the Agent, and
	// subscribing or unsubscribing during delivery must not disturb this loop.
	listeners := slices.Clone(a.listeners)
	a.mu.Unlock()

	for _, sub := range listeners {
		sub.listener(e)
	}
}
```

它做两件事。第一件，遇到 `message_end` 就把消息追加进对话，而且在调用任何监听器之前。所以监听器收到 `message_end` 时调 `Messages()`，已经能看到这条消息。demo 最后读到的那条 `aborted` 消息，就是这样进的对话。

第二件，调用监听器时锁已经放开了，调的是拷贝出来的列表 `listeners`。为什么不能拿着锁调？我们试一下。这是试验，改的是 `agent/agent.go`，把 `a.mu.Unlock()` 挪到循环后面：

```diff
 	listeners := slices.Clone(a.listeners)
-	a.mu.Unlock()
 
 	for _, sub := range listeners {
 		sub.listener(e)
 	}
+	a.mu.Unlock()
 }
```

运行 `go run ./demo`：

```
== 插话 ==
agent_start
turn_start
  message_start        角色=user
  message_end          角色=user
  message_start        角色=assistant
  message_update       共 8 个
  message_end          角色=assistant
  tool_execution_start id=call_1 name=read
fatal error: all goroutines are asleep - deadlock!

goroutine 1 [sync.Mutex.Lock]:
```

后面还有一长段调用栈，这里没贴。从上往下读，是 `(*Agent).Steer` 停在上锁那一行，它被 demo 的监听器调用，监听器又是 `(*Agent).handle` 调的。锁在 `handle` 手里，`handle` 在等监听器返回，监听器在等锁。Go 的锁不认人，同一个 goroutine 再锁一次也得等。所有 goroutine 都在等，Go 就报死锁（deadlock）退出了。

![铁头攥着标着 mu 的钥匙，把活交给帮手，帮手转身面对挂着 Steer 牌子、上了锁的门，等的正是她手里那把钥匙](illustration/03-key-deadlock.png)

监听器回过头来调 `Agent` 是常事，demo 的插话和中断两段都在监听器里调 `Steer` 或 `Abort`。所以 `handle` 在锁里给监听器列表拷一份快照，放开锁，再挨个调用。为什么要拷一份，而不是放开锁以后直接遍历 `a.listeners`，旁白 1 有个试验。把 `agent/agent.go` 改回去（`git checkout agent/agent.go`）。

监听器是怎么登记的？`Subscribe` 把它包进一个 `subscription`，存的是指针：

```go
// subscription boxes a listener so its pointer can identify it for unsubscribe; funcs are not comparable.
type subscription struct{ listener func(AgentEvent) }
```

注释说了原因：Go 的函数值不能用 `==` 比较，没法在列表里认出要删的那一个。包一层之后比较指针就行。`Subscribe` 返回一个函数，调用它就取消订阅：

```go
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.listeners = slices.DeleteFunc(a.listeners, func(s *subscription) bool { return s == sub })
	}
```

最后说一个监听器可以放心依赖的事实：所有事件都是在跑循环的那个 goroutine 上交给监听器的，一次一个。第 4 章并行跑工具的 goroutine 自己不发事件，它们跑完只往 channel 里报一个编号，`tool_execution_end` 还是循环自己发。所以 demo 里数事件的 `updates++` 不用加锁。

### 第 6 步：喊停传到了哪儿

试验 6 里，一次 `Abort` 让工具和模型请求都停了。路线是这样的：

1. `Abort` 调用存下来的 `cancel`，也就是 `Prompt` 里 `context.WithCancel` 给的那个。
2. `runCtx` 被取消。它是 `RunAgentLoop` 的第一个参数，循环把它原样传给每一次模型请求和每一个工具调用。
3. 工具这边，`RunToolCall`（`agent/tool.go`）进门先查它。试验 6 的 `Operation aborted` 就是这里来的：

```go
	if ctx.Err() != nil {
		result.Text = "Operation aborted"
		return result
	}
```

已经在跑的工具也拿着这个 `ctx`。`Tool` 的注释要求工具听 `ctx` 的话（must honour ctx），因为循环会等每个工具返回。

4. 模型这边，第 2 章的 OpenAI 客户端拿它发 HTTP 请求，`ai/openai.go`：

```go
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL+"/chat/completions", bytes.NewReader(payload))
```

`ctx` 一取消，Go 的 HTTP 客户端就断开连接。读响应的代码发现 `ctx.Err()` 不是 `nil`，交出一条 `aborted` 的助手消息，里面装着到这一刻收到的内容。假模型没有连接可断，它在念每一段之前查 `ctx`，第 1 章第 4 步看过。

![a.cancel() 取消 runCtx，runCtx 经 RunAgentLoop 同时传到 RunToolCall 和 HTTP 请求，红色是 runCtx，铁头指着它](diagram/abort-path.svg)

### 第 7 步：被中断的消息不再发出去（`ai/openai.go`）

被中断的那条助手消息留在了对话里，下一次 `Prompt` 会把整段对话发给模型。可它可能装着半截工具调用：要是喊停时参数才到 `{"pa`，它就是一个参数为 `{"pa` 的 `call_1`。这样的消息发出去会怎样？用一个临时测试看看请求体。这是试验，新建 `ai/peek_test.go`，做完删掉：

```go
package ai

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestPeek(t *testing.T) {
	aborted := AssistantMessage{
		Content:    []AssistantContent{ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"pa`)}},
		StopReason: StopReasonAborted,
	}
	req := Context{Messages: []Message{UserMessage{Text: "读一下 a.txt"}, aborted, UserMessage{Text: "算了，打个招呼"}}}
	body, _ := json.Marshal(buildOpenAIRequest(OpenAIConfig{Model: "m"}, req).Messages)
	fmt.Println(string(body))
}
```

`buildOpenAIRequest` 是 `ai/openai.go` 里把我们的消息翻译成 OpenAI 请求体的函数。它是小写开头的，所以测试文件得放在 `ai` 包里面才调得到。运行：

```
go test ./ai -run TestPeek -v
```

```
=== RUN   TestPeek
[{"role":"user","content":"读一下 a.txt"},{"role":"user","content":"算了，打个招呼"}]
--- PASS: TestPeek (0.00s)
PASS
ok  	afz/ai	0.464s
```

三条消息进去，只出来两条，中间被中断的那条不见了。挡住它的是 `buildOpenAIRequest` 里的这三行：

```go
			if m.StopReason == StopReasonError || m.StopReason == StopReasonAborted {
				continue // an unfinished turn may hold a half-arrived tool call, which the endpoint rejects
			}
```

把这三行删掉，再跑一次：

```
=== RUN   TestPeek
[{"role":"user","content":"读一下 a.txt"},{"role":"assistant","content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"read","arguments":"{\"pa"}}]},{"role":"user","content":"算了，打个招呼"}]
--- PASS: TestPeek (0.00s)
PASS
ok  	afz/ai	0.530s
```

请求里多了一条助手消息，带着工具调用 `call_1`，参数是 `"{\"pa"`，也就是 JSON 字符串里装着的 `{"pa`。它后面没有工具结果，参数也不是合法的 JSON。注释说端点会拒绝这样的请求，而且被拒的不只这一次：这条消息一直在对话里，以后的每次请求都会带着它。所以客户端发请求时跳过结束原因为 `error` 或 `aborted` 的助手消息。对话里还留着它，用户看到的半句话有记录，只是不再发给模型。把三行改回去（`git checkout ai/openai.go`），删掉 `ai/peek_test.go`。

![铁头把挂着 aborted 标签的撕坏纸条 {"pa 放进档案柜，只把两张完整的纸条递进窗口](illustration/04-file-it-away.png)

### 第 8 步：锁和 `-race`

第 2 步说，那五个字段碰之前都要上锁。不锁会怎样？还是试验，删掉 `Steer` 里的锁，`agent/agent.go`：

```diff
 func (a *Agent) Steer(message AgentMessage) {
-	a.mu.Lock()
-	defer a.mu.Unlock()
 	a.steering = append(a.steering, message)
 }
```

`agent/agent_test.go` 里的 `TestAgentConcurrentSteer` 专门测这种情况：运行一开始，另开一个 goroutine 连着插 100 句话，同时循环在取队列。先不带 `-race` 跑：

```
go test -run TestAgentConcurrentSteer ./agent
```

```
ok  	afz/agent	0.461s
```

居然过了。再带上 `-race` 跑：

```
go test -race -run TestAgentConcurrentSteer ./agent
```

```
==================
WARNING: DATA RACE
Read at 0x00c000098c30 by goroutine 9:
  afz/agent.(*Agent).Steer()
  afz/agent_test.TestAgentConcurrentSteer.func1.1()

Previous write at 0x00c000098c30 by goroutine 8:
  afz/agent.(*Agent).drain()
  afz/agent.(*Agent).Prompt.func2()
  afz/agent.take()
  afz/agent.RunAgentLoop()
  afz/agent.(*Agent).Prompt()
  afz/agent_test.promptWithin.func1()
```

这是报告的开头。真实输出里每个函数名下面还有一行文件路径和行号，这里删掉了；后面还有两个 goroutine 是在哪儿创建的，最后是：

```
--- FAIL: TestAgentConcurrentSteer (0.00s)
    testing.go:1865: race detected during execution of test
FAIL
FAIL	afz/agent	0.397s
FAIL
```

地址和耗时每次不一样。`-race` 让 Go 在编译时给每次内存读写加上记录，两个 goroutine 访问同一块内存，其中至少一个在写，而且这两次访问之间没有同步，就发生了数据竞争（data race）。检测器在运行时发现这种情况，就会打印上面的报告。报告读两段就够：goroutine 9 在 `Steer` 里读 `a.steering`，goroutine 8 在 `drain` 里写过它，中间没有锁。

不带 `-race` 时测试照样通过，这才是麻烦的地方。数据竞争不是每次都出事，出了事也不一定被这个测试看出来。它出事时可能是丢了一句插话，或者一句话进了两次对话，而且偶尔才发生一次。所以这套代码的测试总是带着 `-race` 跑。把 `agent/agent.go` 改回去。

全部改回去以后，跑一遍全部测试：

```
go test -race ./...
```

```
ok  	afz/agent	1.555s
ok  	afz/ai	2.104s
?   	afz/demo	[no test files]
ok  	afz/replay	2.859s
ok  	afz/schema	2.406s
ok  	afz/tools	3.301s
```

`agent/agent_test.go` 把这一章做过的试验都固定成了测试：对话跨 `Prompt` 保留，`ErrBusy`，在监听器里插话，后续消息，运行中途 `Abort`，调用方取消自己的 `ctx` 也能中断，监听器里取消订阅，来晚的插话留给下一次，监听器 panic 传到 `Prompt` 的调用方，以及上面的并发插话。每个测试都在 5 秒内等不到 `Prompt` 返回就判失败，死锁不会让测试一直挂着。

## 旁白

主线走完了。下面两段是路上绕开的东西，跳过去不影响后面的章节。

### 旁白 1：为什么要给监听器列表拷一份

`handle` 放开锁以后，遍历的是 `slices.Clone` 出来的拷贝。直接遍历 `a.listeners` 行不行？反正锁已经放开了，监听器想调什么都能调。试一下，`agent/agent.go`：

```diff
-	listeners := slices.Clone(a.listeners)
+	listeners := a.listeners
```

运行一个会在监听器里取消订阅的测试：

```
go test ./agent -run TestAgentListenerReentrancy -v
```

```
=== RUN   TestAgentListenerReentrancy
panic: runtime error: invalid memory address or nil pointer dereference
[signal SIGSEGV: segmentation violation code=0x2 addr=0x0 pc=0x100b58338]
```

`pc=` 后面的地址每次不一样，下面是调用栈，第一帧就是 `(*Agent).handle`。这个测试登记了两个监听器，第一个在收到 `agent_start` 时取消自己的订阅。取消订阅用的 `slices.DeleteFunc` 在原来那块内存上删除：把第二个监听器挪到第 0 格，再把空出来的第 1 格清成 `nil`。而 `handle` 的 `for range` 开始时就记下了长度是 2，于是第二圈取到第 1 格的 `nil`，一调用就崩了。

拷一份就没事了：删除改的是 `a.listeners` 的那块内存，`handle` 手里的拷贝不受影响。代价是刚取消订阅的监听器还会收到这一个事件，从下一个事件起才收不到。改回去。

### 旁白 2：`--real` 模式和 Ctrl+C

`go run ./demo --real` 用 `AFZ_BASE_URL`、`AFZ_API_KEY`、`AFZ_MODEL` 这三个环境变量连真实模型，让它用 `read` 工具读 `go.mod`。要说明的是，这个模式没有在真实的端点上跑过，上面贴的输出全部来自假模型。真模型可以让 `read` 读它想读的任何路径，绝对路径也行（第 3 章第 3 步说过 `read` 不限制路径），读到的内容会发给模型服务；限制是第 10 章的事。

它的 Ctrl+C 处理正是第 3 步说的「另一个 goroutine」，`demo/main.go`：

```go
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	go func() {
		<-interrupts
		a.Abort()
		// Restore the default handler so a second Ctrl+C ends the process even if the abort hangs.
		signal.Stop(interrupts)
	}()
```

`signal.Notify` 让 Ctrl+C 不再直接结束程序，而是往 `interrupts` 里送一个值。这个 goroutine 收到以后调 `a.Abort()`，主 goroutine 的 `Prompt` 随后返回，程序打印结束原因。`Abort` 和循环跑在不同的 goroutine 上，`cancel` 字段要锁，就是为了这种情况。注释说了最后一行的用处：万一中断卡住了，第二次 Ctrl+C 还能照常结束程序。

## 对照 pi

`Agent` 照的是 pi 的 [`packages/agent/src/agent.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts)，循环那一半照的是 [`agent-loop.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts)。下面每一条都对着 `v1.7.0` 的源码。

**什么时候取队列。** pi 的 `runLoop` [开始时取一次插话](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L185)，注释说用户可能在等的时候打了字；[每轮 `turn_end` 之后再取](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L304)；[agent 本来要停时取后续消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L311)。如果上一次没有取到插话，pi 在准备好下一轮后[还会再查一次](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L209)，接住准备期间到达的消息。教程的循环省略了这一步。内外两层循环、[出错或中断时直接结束](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L254)，我们照的就是这些。pi 的文档对插话的描述是：[插话被取到时，当前助手消息里的工具调用都已经做完](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/README.md#L422)；后续消息[只在没有工具调用、也没有插话时才看](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/README.md#L427)。

**pi 的队列有两种取法，默认一次一条。** pi 的队列是 [`PendingMessageQueue`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L149)，它有一个 `mode`：[`all` 取走全部，`one-at-a-time` 只取最早的一条](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L165)，剩下的[留给下一个取队列的时机](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L53)。两个队列[默认都是 `one-at-a-time`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L255)。照 pi 的默认，试验 3 那两句会分两轮进对话，模型先回答第一句，再看到第二句。我们只做了「一次取全部」这一种，pi 的源码和文档没有写为什么默认一次一条。

**消息在 `message_end` 时进入状态，然后才通知监听器。** pi 的 `processEvents` 先更新状态，遇到 `message_end` 就[把消息推进 `messages`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L585)，然后[按订阅的顺序一个一个等监听器](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L619)。我们的 `handle` 是同一个顺序。

**一次运行一个 `AbortController`。** pi 每次运行在 `runWithLifecycle` 里[新建一个 `AbortController`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L522)，[`abort()`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L350) 就是调用它的 `abort`。它的 `signal` 一路传给[模型请求](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L412)和工具；工具执行前发现已经中断，结果是一条 [`Operation aborted`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L623)，和我们的文字一样。`AbortController` 相当于 `context.WithCancel` 返回的那一对 ctx 和 cancel：它的 `signal` 对应 ctx，它的 `abort()` 对应我们存的 `cancel`。

**运行中再调 `prompt` 会报错。** pi 的 `prompt` 发现有运行在进行，就[抛出一个错误](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L383)：`Agent is already processing a prompt. Use steer() or followUp() to queue messages, or wait for completion.` 我们的 `ErrBusy` 几乎是它的原文。`agent_end` 的情况也一样，pi 的注释写明 [`agent_end` 的监听器全部结束以后，agent 才变回空闲](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L272)。

**pi 的 `Agent` 没有锁。** JavaScript 的代码跑在一个线程上，一段同步代码执行时不会有别的代码插进来。所以 pi 的 [`steer`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L308) 只是调用队列的 `enqueue`，[`enqueue` 里一行 `push`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L157)，取队列也不用任何保护。Go 的 goroutine 真的会同时跑，同样的事就要第 8 步的那把锁。

**被中断的助手消息不发给模型。** pi 在把对话转成请求的 `transformMessages` 里[整条跳过结束原因为 `error` 或 `aborted` 的助手消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/transform-messages.ts#L216)。注释给的理由是：这些是没做完的一轮，可能带着半截内容，比如没写完的工具调用，原样发回去会引起接口报错，模型应该从最后一个完整的状态接着来。我们的 `buildOpenAIRequest` 里那三行就是照它写的。

**pi 还会把工具调用和结果之间的空缺补上。** 我们靠循环的结构保证用户消息不会夹在工具调用和结果中间。pi 在转换对话时另有一道保险：要是一条用户消息出现在还没有结果的工具调用后面，它会在用户消息前面[为每个这样的调用补一条 `No result provided` 的出错结果](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/transform-messages.ts#L243)。注释说这样做是为了[满足接口的要求](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/transform-messages.ts#L179)，也就是一开头讲的那条规矩。

## 你现在手里有什么

回到开头的问题：agent 读文件时你补的那句话，什么时候到模型那里？现在你能答了：这一轮的工具全部做完以后，下一次模型请求之前。它不能更早，因为工具调用和它的结果之间不能夹别的消息。

具体到代码，你手里有一个 `Agent`：

- `agent.NewAgent(agent.AgentOptions{...})` 创建，`Messages` 可以给一段已有的对话接着聊。
- `Prompt(ctx, 消息...)` 跑一次运行，跑完才返回；对话留在 `Agent` 里，`Messages()` 拿一份拷贝。运行中再调，拿到 `ErrBusy`。
- `Subscribe(监听器)` 看事件，返回的函数取消订阅。所有事件都在跑循环的 goroutine 上一个一个送到，监听器里可以调 `Agent` 的任何方法。
- `Steer` 插话，这一轮做完就进对话；`FollowUp` 排一句后续消息，agent 本来要停时才进对话。
- `Abort` 喊停，正在进行的模型请求和工具调用都会收到；留下的那条 `aborted` 消息记在对话里，不会再发给模型。
- 一把锁 `mu` 保护运行中会变的五个字段，调用监听器时不拿着它。测试一律带 `-race`。

第 6 章开始做 harness。我们组装系统提示词，读项目里的 `AGENTS.md`，配上读、写、改文件和执行命令四个工具，把它们和这里的 `Agent` 接在一起，做出第一个能用 `-p "..."` 在命令行里跑的 agent。

## 这一章的文件

```changes
A agent/agent.go
A agent/agent_test.go
M agent/loop.go
M agent/loop_test.go
M ai/openai.go
M ai/openai_test.go
M demo/main.go
```

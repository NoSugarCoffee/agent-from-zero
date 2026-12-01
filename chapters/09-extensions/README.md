# 第 9 章 钩子与扩展：不改循环，加工具、拦调用

你想让 agent 别去碰 `.env`。最顺手的写法是在第 4 章的 `executeToolCalls` 里加一个 `if`：工具是 `write`、路径里有 `.env`，就不执行。接着你又想多一个工具，又想让你自己在终端里跑的命令也让模型看见。每个需求都去改一次循环，要不了多久，循环就认识了整个 harness：哪些路径要保护，终端里敲了什么，怎么在屏幕上提示人。

![一个标着 loop.go 的巨大圆鼓合着外壳，纸条在鼓面上一圈圈地转，鼓的侧面留着四个插座，小小的铁头把一根插头插进最下面那个，线的另一头连着标着 protectedpaths 的小盒子](illustration/01-plug-into-the-shell.png)

换个做法：循环只在几个固定的时刻调用配置里给的函数，函数里做什么它不管。这样的口子叫钩子（hook）。这一章做完，循环上有四个钩子；harness 用它们加了一种自己的消息，别人写的扩展（extension）用它们加工具、拦调用，不改一行核心代码。代码已经写好了，先跑起来：

```
cd chapters/09-extensions
go run ./demo
```

```demo
== 扩展加的工具 ==
<tools>
- read: Read the contents of a file. Output is limited to 2000 lines or 50KB; use offset and limit to read large files in parts.
- bash: Execute a bash command in the working directory. Returns stdout and stderr together, limited to the last 2000 lines or 50KB. Optionally give a timeout in seconds.
- edit: Edit a file by replacing exact text. oldText must match exactly one place in the file.
- write: Write content to a file. Creates the file and its parent directories if needed, and overwrites it if it exists.
- hello: Say hello to someone by name.
</tools>
[工具] hello {"name":"铁头"}
[结果] Hello, 铁头!
[回答] 打过招呼了。

== 被拦下的写入 ==
[工具] write {"path":".env","content":"KEY=1\n"}
[出错] Path ".env" is protected
[回答] .env 受保护，我没有写进去。
.env 不存在

== 你自己跑的命令 ==
> !cat hello.sh
echo hello
对话里的消息：bashExecution、user、assistant
模型这一次收到的消息：
  user：Ran `cat hello.sh`
  user：这个脚本做什么？

== 命令 ==
> /hello 铁头
[通知] Hello, 铁头!
模型被请求了 0 次
```

## 一起读这四段

demo 在一个临时目录里放了 `hello.sh`，用假模型跑了四段，每段一个新会话。四个会话都带着同样的两个扩展：`hello` 和 `protectedpaths`。`[工具]`、`[结果]`、`[出错]`、`[回答]` 的打印方式和第 7 章的交互模式一样。

### 扩展加的工具

`<tools>` 是第 6 章系统提示词里列工具的那一段。前四行是第 6 章的内置工具，最后一行 `hello` 不是：它是扩展 `hello` 注册的。模型调用了它，参数 `{"name":"铁头"}`，结果 `Hello, 铁头!`。扩展加的工具和内置工具走同一条路：写进系统提示词，声明给模型，由循环执行。

### 被拦下的写入

模型想把 `KEY=1` 写进 `.env`。这次 `write` 没有执行，结果是一行 `[出错] Path ".env" is protected`，最后一行确认 `.env 不存在`。拦下它的是扩展 `protectedpaths`。工具执行之前，循环问了一句「这个调用能不能跑」，它答「不能」，还给了理由。理由就是模型收到的工具结果，模型据此回答「.env 受保护」。

### 你自己跑的命令

`> !cat hello.sh` 这一行是 demo 自己打印的，样子照着你在交互模式里敲下的一行；打印完，demo 直接调用会话的 `RunBash` 跑 `cat hello.sh`。交互模式里，以 `!` 开头的行就是这样一条 shell 命令，你自己跑，不经过模型。命令打印出 `echo hello`。接着 demo 问了一句「这个脚本做什么？」。

看最后几行。对话里有三条消息，第一条的角色是 `bashExecution`。它是 harness 自己的消息类型，记着你跑的命令和命令的输出。可模型这一次收到的是两条 `user`，第一条以 ``Ran `cat hello.sh` `` 开头。同一条消息，在对话里是一个样子，发给模型时成了另一个样子。

为什么要变？模型接口只认三种消息：用户、助手、工具结果。`bashExecution` 它不认识，得有人在发出去之前把它翻译成模型认识的样子。你跑的命令，就由「用户」来告诉模型。

![左边摊开的账本上记着 bashExecution，这一条原样留着；中间的铁头给一张纸片套上写着 user 的纸衣服，红箭头指向墙上开着的小窗口](illustration/02-dressed-as-user.png)

### 命令

`/hello 铁头` 是一条斜杠命令（slash command），也是扩展 `hello` 注册的。它打出一行 `[通知] Hello, 铁头!`，模型被请求了 0 次。空闲时，以 `/` 开头、又正好是某条命令的文字，在发给模型之前就被截下来，交给扩展处理。

四段里，循环做的事和前几章一样：请求模型，执行工具，送回结果。新东西都在循环外面。下面先让它们一个个出点状况。

## 动手试六次

试验 1 改 `harness/agent_session.go`，试验 2 到 5 改 `demo/main.go`，改完运行 `go run ./demo`；试验 6 不改代码。每做完一个，就用 `git checkout` 把改过的文件改回原样，再做下一个。

### 试验 1：拿掉 `ConvertToLLM`

发给模型之前，是谁把 `bashExecution` 翻译成那条 `Ran` 开头的用户消息的？在 `harness/agent_session.go` 里删掉一行：

```diff
 		Stream:           opts.Stream,
-		ConvertToLLM:     ConvertToLLM,
 		TransformContext: s.transformContext,
```

第三段变成：

```
== 你自己跑的命令 ==
> !cat hello.sh
echo hello
对话里的消息：bashExecution、user、assistant
模型这一次收到的消息：
  user：这个脚本做什么？
```

对话里还是三条，`bashExecution` 还在；模型那边只剩一条。你跑过 `cat hello.sh` 这件事，从模型的视野里消失了，你问「这个脚本」，它不知道是哪个。

没人告诉循环怎么翻译时，循环只留下它认识的三种消息，其余的扔掉。它不知道 `bashExecution` 是什么意思，也不该知道，懂这个类型的是定义它的 harness。所以由 harness 交给循环一个翻译函数，这就是四个钩子里的 `ConvertToLLM`。改回去（`git checkout harness/agent_session.go`）。

### 试验 2：拿掉 `protectedpaths`

`demo/main.go` 的 `newSession` 里列着每个会话用的扩展。把 `protectedpaths` 从列表里拿掉，import 里的 `"afz/extensions/protectedpaths"` 也要删，Go 不许留着没用的 import：

```diff
 	"afz/extensions/hello"
-	"afz/extensions/protectedpaths"
 	"afz/harness"
```

```diff
-		Extensions:     []harness.Extension{hello.Extension, protectedpaths.New()},
+		Extensions:     []harness.Extension{hello.Extension},
```

第二段变成：

```
== 被拦下的写入 ==
[工具] write {"path":".env","content":"KEY=1\n"}
[结果] Successfully wrote 6 bytes to .env
[回答] .env 受保护，我没有写进去。
.env 存在
```

`write` 照常执行，`.env` 写出来了。假模型的台词是写死的，所以它还在说「受保护，我没有写进去」；真模型这时会看到 `Successfully wrote 6 bytes`。拦截全在扩展里：拿掉扩展，循环、`write` 工具一行没改，保护就没了。改回去。

### 试验 3：换 `bash` 来写

`protectedpaths` 拦住了 `write`。换一个工具呢？把第二段台词里的工具调用换成 `bash`：

```diff
-		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "write", Arguments: []byte(`{"path":".env","content":"KEY=1\n"}`)}),
+		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "bash", Arguments: []byte(`{"command":"echo KEY=1 > .env"}`)}),
```

第二段变成：

```
== 被拦下的写入 ==
[工具] bash {"command":"echo KEY=1 > .env"}
[结果] (no output)
[回答] .env 受保护，我没有写进去。
.env 存在
```

没拦住。`protectedpaths` 只看 `write` 和 `edit` 两个工具的 `path` 参数；`bash` 的参数是一整条命令，它根本不看。就算去解析命令，`cat > .env`、`cp`、`python -c` 也写得进去，列不完。所以按路径拦截挡的是失手，比如模型顺手改了 `.env`；挡不住存心要绕过去的调用。命令能碰到哪些文件，要靠执行命令的环境来限制，那是第 10 章的事。改回去。

![两条路通向标着 .env 的柜门，铁头按着上面那条路的栏杆，挡住标着 write 的小车；下面那条路没有栏杆，标着 bash 的小车沿着红箭头一路开到门前，铁头嘴张成小圆圈指着它](illustration/03-the-road-without-a-gate.png)

### 试验 4：谁先被问到

两个扩展都对同一个工具调用有意见时，听谁的？在 `demo/main.go` 里加一个只打印、什么都不拦的扩展 `logCalls`，排在列表最后：

```diff
-		Extensions:     []harness.Extension{hello.Extension, protectedpaths.New()},
+		Extensions:     []harness.Extension{hello.Extension, protectedpaths.New(), logCalls},
 	})
 }
+
+func logCalls(api *harness.ExtensionAPI) {
+	api.OnToolCall(func(ctx context.Context, e harness.ToolCallEvent, ec harness.ExtensionContext) harness.ToolCallResult {
+		fmt.Println("[logCalls] 问到了", e.ToolName)
+		return harness.ToolCallResult{}
+	})
+}
```

前两段变成：

```
[工具] hello {"name":"铁头"}
[logCalls] 问到了 hello
[结果] Hello, 铁头!
[回答] 打过招呼了。

== 被拦下的写入 ==
[工具] write {"path":".env","content":"KEY=1\n"}
[出错] Path ".env" is protected
[回答] .env 受保护，我没有写进去。
.env 不存在
```

`hello` 那次问到了它；`write` 那次没有。`protectedpaths` 排在前面，它一拦，后面的扩展就不再被问。再把 `logCalls` 挪到最前面：

```diff
-		Extensions:     []harness.Extension{hello.Extension, protectedpaths.New(), logCalls},
+		Extensions:     []harness.Extension{logCalls, hello.Extension, protectedpaths.New()},
```

第二段多了一行：

```
[工具] write {"path":".env","content":"KEY=1\n"}
[logCalls] 问到了 write
[出错] Path ".env" is protected
```

这回它在 `protectedpaths` 之前，问到了；它放行，轮到 `protectedpaths`，照样拦下。规则是：按扩展列表的顺序一个个问，第一个说「拦」的说了算。改回去。

### 试验 5：两个扩展起了同一个名字

把 `hello` 在列表里写两遍：

```diff
-		Extensions:     []harness.Extension{hello.Extension, protectedpaths.New()},
+		Extensions:     []harness.Extension{hello.Extension, hello.Extension, protectedpaths.New()},
```

运行：

```
== 扩展加的工具 ==
harness: two tools are named "hello"; give the extension's tool another name
exit status 1
```

会话没建起来。模型按名字挑工具，两个工具同名，它只能叫到其中一个，另一个白注册了。这种错误越早报出来越好，所以创建会话时就检查，命令同名也一样。`exit status 1` 是 `go run` 报的 demo 的退出码。改回去。

### 试验 6：在交互模式里敲 `!` 和 `/`

这个试验不用改代码。运行 `go run ./demo -i`，然后依次输入：

1. `!cat hello.sh`
2. `!exit 3`
3. `/hello 铁头`
4. `你好`，趁它还在说，输入 `!ls`
5. 等它说完，输入 `/tree`，再输入 `/quit`

你敲的 `!ls` 会夹在它的话中间。下面是我们这边的屏幕：

```
== 交互模式（假模型，会话只在内存里；可以试 /hello 铁头、!cat hello.sh、/tree 和 /branch <id>）==
> !cat hello.sh
echo hello
> !exit 3
[退出码 3]
> /hello 铁头
[通知] Hello, 铁头!
> 你好
你好！我是离线的演示模型，回答都是写好的!ls
(运行中不能执行 ! 命令)
，每一小段之间会停一会儿，好让你来得及动手。趁我还在说，输入一行再回车，试试插话：它会在这一轮结束后送到。也可以按 Ctrl+C 打断我，打断之后还能接着聊。
> /tree
1 bashExecution: !cat hello.sh
2 bashExecution: !exit 3
3 user: 你好
4 assistant: 你好！我是离线的演示模型，回答都是写好的，每一小段之间会停一… ←
> /quit
```

`!exit 3` 让 shell 以退出码 3 结束，屏幕上是 `[退出码 3]`。模型说话的时候敲 `!ls`，命令没有跑，只有一行 `(运行中不能执行 ! 命令)`，原因在第 6 步。

最有意思的是 `/tree`，它画的是第 8 章那棵记录的树。两条 `!` 命令是记录 1 和 2，角色 `bashExecution`，和对话里的其他消息排在一起。demo 的会话只在内存里；在 `afz` 里，它们会和别的记录一样存进会话文件。`/hello 铁头` 不在树里：命令没有碰对话。

## 现在把它写出来

代码在 `chapters/09-extensions`，它是第 8 章的完整拷贝，加上这一章动过的文件，清单在最后。我们先在循环上开四个钩子（第 1 到 4 步），再在 harness 里用它们：自己的消息类型（第 5、6 步），扩展（第 7 到 9 步），最后接进交互模式和 `afz`（第 10 步）。

### 第 1 步：四个钩子（`agent/loop.go`）

第 5 章的 `LoopConfig` 里已经有三个函数：`Stream` 和取两个队列的函数。四个钩子也是函数，排在它们后面：

```go
	// ConvertToLLM turns the transcript into what the model is sent. nil keeps the three message
	// types of package ai and drops everything else.
	ConvertToLLM func(messages []AgentMessage) []ai.Message
	// TransformContext may rewrite the transcript for one request. It runs before ConvertToLLM;
	// the transcript itself is not changed.
	TransformContext func(ctx context.Context, messages []AgentMessage) []AgentMessage
	// BeforeToolCall runs after a call's arguments are validated and before its tool executes.
	BeforeToolCall func(ctx context.Context, call ai.ToolCall) BeforeToolCallResult
	// AfterToolCall receives the result of an executed tool and returns the result to use.
	// It runs on the tool's goroutine, concurrently with the other calls of the same message.
	AfterToolCall func(ctx context.Context, call ai.ToolCall, result ai.ToolResultMessage) ai.ToolResultMessage
```

按调用的时刻排：每次请求模型之前，先 `TransformContext`，再 `ConvertToLLM`；每个工具调用执行之前问 `BeforeToolCall`，执行之后交给 `AfterToolCall`。四个都可以是 `nil`，那样循环和第 8 章跑得一模一样，前几章的测试原样通过。

`BeforeToolCall` 的回答是一个小结构体：

```go
type BeforeToolCallResult struct {
	Block  bool
	Reason string // what the model is told; "Tool execution was blocked" when empty
}
```

`Block` 为 true 就是拦下，`Reason` 是模型看到的那句话。demo 第二段的 `Path ".env" is protected` 就是一个 `Reason`。

`agent/agent.go` 的 `AgentOptions` 有同名同类型的四个字段，`Prompt` 和 `Continue` 每次运行都把它们原样放进 `LoopConfig`，这部分只是传递，不贴了。

### 第 2 步：发给模型之前（`requestMessages`）

第 4 章的循环把整段对话直接放进请求。现在中间多了一步 `requestMessages`：

```go
func requestMessages(ctx context.Context, conversation []AgentMessage, cfg LoopConfig) []ai.Message {
	if cfg.TransformContext == nil && cfg.ConvertToLLM == nil {
		return keepModelMessages(conversation)
	}
	// The hooks get a copy, so rewriting entries in place cannot reach the transcript.
	messages := slices.Clone(conversation)
	if cfg.TransformContext != nil {
		messages = cfg.TransformContext(ctx, messages)
	}
	if cfg.ConvertToLLM != nil {
		return cfg.ConvertToLLM(messages)
	}
	return keepModelMessages(messages)
}
```

`keepModelMessages` 只留下 `ai.UserMessage`、`ai.AssistantMessage`、`ai.ToolResultMessage`，其余扔掉。没有 `ConvertToLLM` 时，函数总是用它收尾：两个钩子都没配，直接走开头那个分支；只配了 `TransformContext`，先改写，再走最后一行。试验 1 就是后一种：删掉 `ConvertToLLM` 以后 `TransformContext` 还在，`bashExecution` 是在最后一行的 `keepModelMessages` 里被扔掉的。配了 `ConvertToLLM`，翻译就全交给它。

为什么要两个钩子，一个不够吗？它们干的是两件事。`TransformContext` 拿到的还是对话里的原样消息，`bashExecution` 还认得出来，它决定这一次请求带上哪些消息，比如去掉太早的几条。`ConvertToLLM` 只管翻译，把每条消息变成模型认识的样子。先挑，再翻译。

注释说了钩子拿到的是拷贝：`slices.Clone` 拷的是切片，钩子在里面删、换、重排，都碰不到对话本身。`TransformContext` 的注释也写着，对话不会被改。`harness/extension_test.go` 里的 `TestExtensionContextHandlersChain` 测的就是这件事：每次请求，模型收到的消息比对话少一条，`Messages()` 一条不少。

### 第 3 步：执行之前，一个一个问（`executeToolCalls`）

第 4 章的 `executeToolCalls` 给每个调用开一个 goroutine，里面调 `RunToolCall`，一口气做完查工具、校验参数、执行。现在它分成两段。先给每个调用发 `tool_execution_start`，然后是第一段，预检（preflight）：

```go
	for i, call := range calls {
		tool, failure, ok := prepareToolCall(ctx, tools, call)
		if ok && cfg.BeforeToolCall != nil {
			failure, ok = runBeforeToolCall(ctx, cfg.BeforeToolCall, call)
			// ...
		}
		if !ok {
			results[i] = failure
			emit(ToolExecutionEnd{ToolCallID: call.ID, ToolName: call.Name, Result: failure})
			continue
		}
		prepared[i] = tool
		passed = append(passed, i)
	}
```

`prepareToolCall` 在 `agent/tool.go` 里，是从第 3 章的 `RunToolCall` 拆出来的前半：查是否已中断，找工具，校验参数。这三关都过了，才问 `BeforeToolCall`。所以钩子看到的参数一定是合法的，`protectedpaths` 可以放心地按 `path` 读，测试 `TestLoopBeforeToolCallNotAskedForInvalidCalls` 守着这一点。

没过预检的调用，当场得到一条出错的结果，当场发出它的 `tool_execution_end`。demo 第二段的 `[出错]` 就是在这里打出来的，`write` 一次都没执行。

注意这一段是普通的 `for` 循环，没有 goroutine：一个调用问完，才问下一个。上面一点的注释说了为什么：

```go
	// Preflight is sequential so BeforeToolCall sees one call at a time in a fixed
	// order, which a hook that asks the user for permission depends on.
```

设想一个钩子要问你「允许写 a.txt 吗？」。模型一次要了三个写入，三个问题同时冒出来，你在一个终端里没法一个个答。第 10 章的权限确认就是这样一个钩子。

上面省略的几行，是问完钩子以后再查一次 `ctx`：

```go
			// The hook may have waited for a person who aborted meanwhile; an
			// approval given then must not start a tool that ignores ctx.
			if ok && ctx.Err() != nil {
				failure, ok = abortedResult(call), false
			}
```

注释说了原因：钩子可能在等人回答，等的时候人按了 Ctrl+C。这时就算钩子说「放行」，也不能再开始执行工具，因为工具不一定听 `ctx` 的话。

`runBeforeToolCall` 把钩子的回答变成结果：

```go
	verdict := hook(ctx, call)
	if !verdict.Block {
		return ai.ToolResultMessage{}, true
	}
	reason := verdict.Reason
	if reason == "" {
		reason = "Tool execution was blocked"
	}
	return errorResult(call, reason), false
```

拦下时，`Reason` 是空的就用 `Tool execution was blocked`。钩子是别人写的代码，它要是 panic 呢？函数开头还有一段：

```go
	// A broken hook must not take the agent down; the call fails like any other.
	defer func() {
		if r := recover(); r != nil {
			failure, ok = errorResult(call, fmt.Sprintf("beforeToolCall hook failed: %v", r)), false
		}
	}()
```

`recover` 把 panic 变成一条出错的结果，文字以 `beforeToolCall hook failed: ` 开头，工具不执行，agent 接着跑。

### 第 4 步：执行还是并行，执行完再改一次（`runPreparedCall`）

第二段和第 4 章一样，每个通过预检的调用一个 goroutine：

```go
	done := make(chan int, len(passed))
	for _, i := range passed {
		go func() {
			results[i] = runPreparedCall(ctx, prepared[i], calls[i], cfg.AfterToolCall)
			done <- i
		}()
	}
```

预检要一个一个来，执行为什么不也一个一个来？因为工具可能很慢。第 4 章说过，模型想同时读三个文件，一个一个跑要等三份时间，它们互不相干，可以同时跑。预检多数时候只是查一查，很快。会问人的钩子确实会让后面的调用等着，可那正是要的：人一次只答得了一个问题，答完一个才轮到下一个。

![纸条 c 在窄槽里排队，铁头在只容一张纸条的小桌后面检查纸条 b，检查过的 a 已经站在右边三条并排跑道的起跑线上，等着一起出发](illustration/04-one-desk-three-lanes.png)

`runPreparedCall` 里先再查一次 `ctx`，然后执行，执行完交给 `AfterToolCall`：

```go
	result := executeToolCall(ctx, tool, call)
	if afterToolCall != nil {
		result = runAfterToolCall(ctx, afterToolCall, call, result)
	}
	return result
```

`executeToolCall` 是从 `RunToolCall` 拆出来的后半，执行工具，返回错误和 panic 都变成出错的结果。`AfterToolCall` 拿到结果，交回一个结果，它可以整个换掉。只有两个字段它换不掉，`runAfterToolCall` 最后会改回来：

```go
	replaced = hook(ctx, call, result)
	// The result must still answer this call, or the model could not match it to its request.
	replaced.ToolCallID, replaced.ToolName = call.ID, call.Name
```

模型靠 `ToolCallID` 把结果对回它的调用。钩子要是改乱了，这条结果就对不上任何调用。`runAfterToolCall` 同样有 `recover`，panic 时结果换成 `afterToolCall hook failed: ` 开头的出错结果。

`RunToolCall` 还在，是 `prepareToolCall` 加 `executeToolCall`，不经过钩子，行为和第 8 章一样。

![三行站点：上面一行是每次请求前的 conversation、slices.Clone、TransformContext、ConvertToLLM；中间是预检的 ctx.Err()、findTool、schema.Validate、BeforeToolCall、ctx.Err()，每站下面写着停在这里得到的出错结果；下面是并行执行的 ctx.Err()、executeToolCall、AfterToolCall 和改回 ToolCallID、ToolName；红色是四个钩子，铁头指着 ConvertToLLM](diagram/hook-stations.svg)

`agent/loop_test.go` 里有三个测试专看这两段，跑一下：

```
go test ./agent -run 'TestLoopBeforeToolCallRunsSequentiallyInCallOrder|TestLoopToolsStillRunInParallel|TestLoopBlockedCallEventOrder' -v
```

```
=== RUN   TestLoopBeforeToolCallRunsSequentiallyInCallOrder
--- PASS: TestLoopBeforeToolCallRunsSequentiallyInCallOrder (0.07s)
=== RUN   TestLoopToolsStillRunInParallel
--- PASS: TestLoopToolsStillRunInParallel (0.20s)
=== RUN   TestLoopBlockedCallEventOrder
--- PASS: TestLoopBlockedCallEventOrder (0.00s)
PASS
ok  	afz/agent	3.472s
```

第一个让 `BeforeToolCall` 每次停 20 毫秒，三个调用，检查进出的记录是「进 a、出 a、进 b、出 b、进 c、出 c」，没有交叠；还检查钩子第一次被调用时，三个 `tool_execution_start` 都已经发出。三次 20 毫秒，加起来 0.06 秒，和 `0.07s` 对得上。第二个是两个各睡 200 毫秒的工具，带一个什么都不拦的钩子，总共 `0.20s`，执行确实是并行的。第三个检查被拦的调用的 `tool_execution_end` 先发。耗时每次不一样。

### 第 5 步：harness 自己的消息（`harness/messages.go`）

钩子有了，harness 先用 `ConvertToLLM` 加一种消息：

```go
// RoleBashExecution is the role of a BashExecutionMessage.
const RoleBashExecution ai.Role = "bashExecution"

// BashExecutionMessage records a command the user ran themselves with "!".
type BashExecutionMessage struct {
	Command  string
	Output   string
	ExitCode int
}

// Role returns RoleBashExecution.
func (BashExecutionMessage) Role() ai.Role { return RoleBashExecution }
```

它定义在 `harness` 包里，可对话的类型是 `[]agent.AgentMessage`，第 4 章说过 `AgentMessage` 就是 `ai.Message` 的另一个名字。一个 `harness` 里的类型，怎么放得进 `ai` 定义的接口？看第 1 章写的这个接口，`ai/message.go`：

```go
// Message is one entry of a conversation. Packages above this one add their own roles.
type Message interface{ Role() Role }
```

接口里只有一个方法 `Role()`，而且是大写开头、导出的。Go 的接口不用声明「我实现了它」，一个类型有接口要的全部方法，就算实现了。`BashExecutionMessage` 有 `Role()`，所以它就是一个 `ai.Message`。接口里要是有小写开头的方法，只有 `ai` 包里的类型能实现它，别的包就加不了消息了。注释写的正是这个意图：上层的包加自己的角色。

翻译在 `ConvertToLLM` 里：

```go
	for _, m := range messages {
		switch m := m.(type) {
		case BashExecutionMessage:
			// The model knows only user, assistant and tool result; the user ran
			// the command, so it is the user who tells the model about it.
			converted = append(converted, ai.UserMessage{Text: bashExecutionText(m)})
		case ai.UserMessage, ai.AssistantMessage, ai.ToolResultMessage:
			converted = append(converted, m)
		}
	}
```

`bashExecutionText` 拼出那段文字。demo 只打印了第一行，想看全文，把第三段打印的那一行换掉：

```diff
-		fmt.Printf("  %s：%s\n", m.Role(), firstLine(m))
+		fmt.Printf("  %s：%q\n", m.Role(), m.(ai.UserMessage).Text)
```

`%q` 把字符串连引号和 `\n` 一起打出来。第三段的最后两行变成：

```
  user："Ran `cat hello.sh`\n```\necho hello\n```"
  user："这个脚本做什么？"
```

一行 ``Ran `cat hello.sh` ``，下面是用三个反引号围起来的输出。输出末尾的换行被去掉了，`hello.sh` 打印的是 `echo hello\n`，代码块里只有 `echo hello`，不留空行。退出码不是 0 时，后面再加一个空行和 `Command exited with code 3` 这样一句；没有输出时，代码块里写 `(no output)`。改回去。

这条消息还要能存进会话文件。`MarshalJSON` 把它写成 `{"role":"bashExecution","command":"ls","output":"a.txt\n","exitCode":0}`，字段名照第 7 章定下的规矩。读回来用 `UnmarshalMessage`：先看 `role`，是 `bashExecution` 就自己解，否则交给第 8 章的 `ai.UnmarshalMessage`。`harness/session_manager.go` 读记录时改用它：

```go
	message, err := UnmarshalMessage(w.Message)
```

`ai` 包不知道 `bashExecution`，也就读不了它，所以读的活落在定义这个类型的 `harness` 上。试验 6 里 `/tree` 显示的 `!cat hello.sh`，是 `RenderTree` 给这种消息写的摘要。

### 第 6 步：`!` 命令进对话（`RunBash`）

`AgentSession.RunBash` 替你跑命令，记进对话和会话文件。先查是不是正在运行，再用第 6 章 `bash` 工具底下的 `tools.RunCommand` 在工作目录里跑：

```go
	if s.agent.IsStreaming() {
		return BashExecutionMessage{}, agent.ErrBusy
	}
	result, err := tools.RunCommand(ctx, s.cwd, command, 0)
	message := BashExecutionMessage{
		Command:  command,
		Output:   tools.TruncateTail(result.Output, tools.MaxLines, tools.MaxBytes).Text,
		ExitCode: result.ExitCode,
	}
```

最后一个参数 0 是不限时。输出和 `bash` 工具一样，用 `TruncateTail` 留最后 2000 行或 50 KB，这条消息以后每次请求都要发给模型。

跑完了，消息要进两处：`Agent` 记着的对话，和会话文件。进对话用 `agent/agent.go` 里的 `AppendMessage`：

```go
func (a *Agent) AppendMessage(message AgentMessage) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	// A run appends to the transcript too; a message slipped in mid-run would
	// land between a tool call and its result.
	if a.cancel != nil {
		return ErrBusy
	}
	a.messages = append(a.messages, message)
	return nil
}
```

它不请求模型，也不发事件，只往对话末尾加一条。注释说了为什么运行中不行：运行中循环也在往对话里加消息，这时插进来的一条，可能正好落在一个工具调用和它的结果中间。第 5 章说过，模型接口不收这样的对话。所以运行中 `RunBash` 返回 `ErrBusy`，交互模式打印试验 6 那行 `(运行中不能执行 ! 命令)`。

进会话文件是第 8 章的 `SessionManager.AppendMessage`。两次追加都拿着 `AgentSession` 上的一把锁 `saveMu` 做。第 8 章存盘的监听器 `save` 每追加一条消息，也先拿这把锁；所以就算一次运行恰好在这时开始，它的第一条消息也只能等这条存完再存，文件里的顺序和对话里的一样。`RunBash` 里还有出错时的处理，比如存盘失败就把对话重置回会话文件里的样子，和第 8 章 `Prompt` 的做法一样，不贴了。

### 第 7 步：扩展是一个函数（`harness/extension.go`）

harness 自己的东西写完了，轮到别人。一个扩展就是一个函数：

```go
// Extension is a factory. It is called once while the session is created and registers what it adds.
type Extension func(api *ExtensionAPI)
```

创建会话时，`harness` 依次调用每个扩展，交给它一个 `*ExtensionAPI`。扩展在函数里调 `api` 的方法，登记它要加的东西。登记下来的都存在这个结构体里：

```go
type registered struct {
	tools        []agent.Tool
	commands     []Command
	onToolCall   []func(ctx context.Context, e ToolCallEvent, ec ExtensionContext) ToolCallResult
	onToolResult []func(ctx context.Context, e ToolResultEvent, ec ExtensionContext) ai.ToolResultMessage
	onContext    []func(ctx context.Context, messages []agent.AgentMessage) []agent.AgentMessage
	onEvent      []func(e agent.AgentEvent)
}
```

字段的类型 `[]func(...) ...` 是函数的切片：Go 里函数和别的值一样，能放进切片，一个元素就是一个登记下来的函数。前两个是工具和命令，对应 `RegisterTool` 和 `RegisterCommand`。后四个是处理器（handler），对应 `OnToolCall`、`OnToolResult`、`OnContext`、`OnEvent`：前三种分别在工具执行前、工具执行后、请求模型前被调用，最后一种收到每个事件。处理器拿到的 `ExtensionContext` 有三个字段：`UI` 是通知你的办法，`HasUI` 说有没有人在看，`Cwd` 是工作目录。

`extensions/hello/hello.go` 用了前两种：

```go
func Extension(api *harness.ExtensionAPI) {
	api.RegisterTool(agent.NewTool("hello", "Say hello to someone by name.",
		[]byte(`{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`),
		func(ctx context.Context, args helloArgs) (string, error) { return greeting(args.Name), nil }))
	api.RegisterCommand(harness.Command{
		Name:        "hello",
		Description: "Say hello to someone by name: /hello <name>",
		Run: func(ctx context.Context, args string, ec harness.ExtensionContext) error {
			ec.UI.Notify(greeting(args))
			return nil
		},
	})
}
```

工具用的是第 3 章的 `agent.NewTool`，和内置工具一模一样。命令的 `Run` 拿到 `/hello` 后面的文字，调 `ec.UI.Notify` 通知你。demo 第四段的 `[通知] Hello, 铁头!` 就是这里来的。

`extensions/protectedpaths/protectedpaths.go` 只用了 `OnToolCall`，主体是：

```go
			if e.ToolName != "write" && e.ToolName != "edit" {
				return harness.ToolCallResult{}
			}
			// ...
			path := strings.ToLower(args.Path)
			if !slices.ContainsFunc(patterns, func(p string) bool { return strings.Contains(path, p) }) {
				return harness.ToolCallResult{}
			}
			if ec.HasUI {
				ec.UI.Notify("Blocked write to protected path: " + args.Path)
			}
			return harness.ToolCallResult{Block: true, Reason: `Path "` + args.Path + `" is protected`}
```

不是 `write` 或 `edit` 就放行，试验 3 的 `bash` 就是从第一行溜过去的。省略的几行把参数解出 `path`，并在扩展创建时把模式也转成小写。路径里含有任何一个模式就拦下，用的是转成小写后的 `strings.Contains`，所以 `sub/.git/config`、`.ENV` 和 `sub/.GIT/config` 都拦。模式默认是 `DefaultPatterns`，也就是 `.env`、`.git/`、`node_modules/`。有人看着时，它还发一条通知。

工厂函数都调用完以后，`loadExtensions` 把登记的东西冻结起来，之后再调注册方法不起作用。然后查重名：

```go
	// The model picks a tool by name; with two of one name it could reach only one of them.
	seen := map[string]bool{}
	for _, tool := range loaded.tools {
		if seen[tool.Name] {
			return registered{}, fmt.Errorf("harness: two tools are named %q; give the extension's tool another name", tool.Name)
		}
		seen[tool.Name] = true
	}
```

`loaded.tools` 是会话自己的工具接上扩展注册的，所以扩展的工具和内置工具同名也算，比如扩展注册一个 `read`。试验 5 的错误就是这里返回的。命令也这样查一遍。

### 第 8 步：会话把处理器接到钩子上（`harness/agent_session.go`）

`CreateAgentSession` 加载完扩展，系统提示词按完整的工具表生成，demo 第一段的 `<tools>` 里于是有了 `hello`。然后创建 `Agent`，四个钩子都由会话提供：

```go
	s.agent = agent.NewAgent(agent.AgentOptions{
		SystemPrompt:     systemPrompt,
		Tools:            extensions.tools,
		Messages:         opts.Session.BuildContext(),
		Stream:           opts.Stream,
		ConvertToLLM:     ConvertToLLM,
		TransformContext: s.transformContext,
		BeforeToolCall:   s.beforeToolCall,
		AfterToolCall:    s.afterToolCall,
	})
```

`ConvertToLLM` 是第 5 步那个函数，试验 1 删掉的就是这一行。另外三个是会话的方法，在 `harness/extension.go` 里，每个都把同一种处理器按登记的顺序走一遍。`beforeToolCall` 是试验 4 的规则：

```go
	e := ToolCallEvent{ToolCallID: call.ID, ToolName: call.Name, Args: call.Arguments}
	for _, handler := range s.extensions.onToolCall {
		if verdict := handler(ctx, e, s.extensionContext()); verdict.Block {
			return agent.BeforeToolCallResult{Block: true, Reason: verdict.Reason}
		}
	}
	return agent.BeforeToolCallResult{}
```

一个个问，第一个返回 `Block` 的直接返回，后面的不再问。`afterToolCall` 和 `transformContext` 是接力：上一个处理器交回的结果，交给下一个处理器，最后一个交回的发给模型。

处理器 panic 了怎么办？`OnToolCall` 和 `OnToolResult` 的处理器是在循环的两个工具钩子里被调用的，第 3、4 步的 `recover` 已经接住了，变成出错的工具结果。另外两种不归循环管，会话自己接：`OnContext` 的处理器 panic 时被跳过，消息原样交给下一个；`OnEvent` 的处理器 panic 时只丢掉这一个事件。这两种都调 `UI.Notify` 报一句 `extension handler failed: ` 加 panic 的值。

`OnEvent` 的处理器就是普通的监听器，排在存盘的监听器后面订阅：

```go
	s.agent.Subscribe(s.save)
	for _, handler := range extensions.onEvent {
		s.agent.Subscribe(s.eventListener(handler))
	}
```

第 8 章说过存盘的监听器要排第一，扩展的处理器收到 `message_end` 时，这一行已经在文件里了。

`UI` 从哪来？交互模式启动时调 `BindUI` 把自己的界面交给会话。`-p` 和 JSON 模式不绑定，这时处理器拿到的 `HasUI` 是 false，`UI` 是一个什么都不做的 `noUI`，调 `Notify` 不会出错，只是没人看见。

### 第 9 步：命令在发给模型之前截下（`Prompt`）

`AgentSession.Prompt` 进门先看是不是命令：

```go
func (s *AgentSession) Prompt(ctx context.Context, text string) error {
	if command, args, ok := s.findCommand(text); ok {
		return s.runCommand(ctx, command, args)
	}
	return s.finishRun(s.agent.Prompt(ctx, ai.UserMessage{Text: text}))
}
```

是命令就运行它，返回它的错误，`Agent` 碰都没碰，所以 demo 第四段模型被请求了 0 次。`findCommand` 这样认命令：

```go
	rest, isCommand := strings.CutPrefix(text, "/")
	if !isCommand {
		return Command{}, "", false
	}
	name, args, _ := strings.Cut(rest, " ")
	for _, command := range s.extensions.commands {
		if command.Name == name {
			return command, strings.TrimSpace(args), true
		}
	}
	return Command{}, "", false
```

`/` 后面到第一个空格是命令名，剩下的去掉首尾空白是参数。`/hello 铁头` 的名字是 `hello`，参数是 `铁头`。名字对不上任何命令，比如 `/nosuch x`，整段文字照常作为提示词发给模型。`runCommand` 同样接住命令的 panic，变成一个错误返回。

### 第 10 步：接进交互模式和 `afz`

第 7 章 `RunInteractive` 的主循环里，管 `!` 的是这几个分支：

```go
			case strings.HasPrefix(command, bashMark) && running:
				out.line(bashBusy)
			case strings.HasPrefix(command, bashMark):
				start(runBash(s, strings.TrimSpace(strings.TrimPrefix(command, bashMark))))
```

运行中打印 `(运行中不能执行 ! 命令)`；空闲时把命令交给 `RunBash`，在另一个 goroutine 上跑，和 `Prompt` 一样算一次运行，所以跑命令的时候按 Ctrl+C 能停下它。跑完打印输出，退出码不是 0 时再打印 `[退出码 3]` 这样一行。通知走第 7 章的老办法：交互模式绑定的 `UI` 不直接写屏幕，而是把文字送进一个 channel，由主循环打印成 `[通知] …`，屏幕仍然只有主循环一个人在写。

`cmd/afz/main.go` 创建会话时列出要用的扩展：

```go
		Extensions:     []harness.Extension{protectedpaths.New()},
```

扩展就是在这里接入的，在编译期。想多用一个扩展，就 import 它的包，加进这个列表，重新编译 `afz`。`hello` 只在 demo 里用。`afz` 连真实模型的部分没有实际跑过，`cmd/afz/main_test.go` 里的 `TestRunProtectsPaths` 用假模型检查了 `afz -p` 写不进 `.env`。

全部改回去以后，跑一遍全部测试：

```
go test -race ./...
```

```
ok  	afz/agent	1.827s
ok  	afz/ai	2.056s
ok  	afz/cmd/afz	3.120s
?   	afz/demo	[no test files]
ok  	afz/extensions/hello	2.602s
ok  	afz/extensions/protectedpaths	2.151s
ok  	afz/harness	4.375s
ok  	afz/modes	3.526s
ok  	afz/replay	4.660s
ok  	afz/schema	5.082s
ok  	afz/tools	7.069s
```

耗时每次不一样。`harness/extension_test.go` 把这一章的几个试验固定成了测试：`TestExtensionFirstBlockWins` 是试验 4，`TestExtensionDuplicateToolOrCommandIsAnError` 是试验 5，`TestExtensionCommandRunsInsteadOfTheModel` 是 demo 的第四段；`harness/agent_session_test.go` 里的 `TestAgentSessionRunBash` 检查模型收到了那条 `Ran` 开头的消息。

## 回到第 4 章

循环多了四个钩子，它是不是也认识 harness 了？看看它依赖谁：

```
go list -f '{{join .Imports " "}}' ./agent
```

```
afz/ai afz/schema bytes context encoding/json errors fmt slices sync
```

`agent` 包只 import 了 `ai` 和 `schema`，没有 `harness`，也没有 `extensions`。反过来，`harness` import 了 `agent`。Go 不允许两个包互相 import，所以就算想，循环也认识不了 harness。`bashExecution`、`.env`、`/hello`、终端，全都在循环上面一层。

循环里和钩子有关的代码有几行？

```
grep -n "cfg\.ConvertToLLM\|cfg\.TransformContext\|cfg\.BeforeToolCall\|cfg\.AfterToolCall\|afterToolCall != nil" agent/loop.go
```

```
201:	if cfg.TransformContext == nil && cfg.ConvertToLLM == nil {
206:	if cfg.TransformContext != nil {
207:		messages = cfg.TransformContext(ctx, messages)
209:	if cfg.ConvertToLLM != nil {
210:		return cfg.ConvertToLLM(messages)
241:		if ok && cfg.BeforeToolCall != nil {
242:			failure, ok = runBeforeToolCall(ctx, cfg.BeforeToolCall, call)
264:			results[i] = runPreparedCall(ctx, prepared[i], calls[i], cfg.AfterToolCall)
283:	if afterToolCall != nil {
```

都是同一个句式：有就调用，没有就照旧。把第 4 章的 `chapters/04-agent-loop/agent/loop.go` 和这一章的并排看，循环的骨架没变，变的是两处。请求模型时，第 4 章是

```go
			Messages:     conversation,
```

这一章是

```go
				Messages:     requestMessages(ctx, conversation, cfg),
```

（多一个 tab 是第 5 章加了外层循环。）执行工具时，第 4 章的 goroutine 里是

```go
			results[i] = RunToolCall(ctx, tools, call)
```

这一章是第 3 步的预检循环，加上 goroutine 里的

```go
			results[i] = runPreparedCall(ctx, prepared[i], calls[i], cfg.AfterToolCall)
```

查工具、校验参数、执行，第 4 章就在做；新加的只是中间问一句、最后改一次。循环只管「什么时候问」，「问谁、怎么答」由配置里的函数决定。所以 harness 加一种消息、扩展加一种拦截，都不用再打开 `loop.go`。

## 旁白

主线走完了。下面两段是路上绕开的东西，跳过去不影响后面的章节。

### 旁白 1：Go 为什么不在运行时加载扩展

`afz` 要多一个扩展，得重新编译。能不能像有的程序那样，把扩展文件丢进一个目录，下次启动自动加载？

Go 的标准库有一个 `plugin` 包，能在运行时打开一个编译好的 `.so` 文件。可它要求插件和主程序用完全相同的 Go 版本、完全相同版本的依赖来编译，差一点就加载失败，还不支持 Windows。实际项目很少用它。

Go 程序要在运行时接入外部代码，通常走另一条路：把外部代码跑成一个子进程，两边通过标准输入输出，按约定的协议交换消息。外部代码用什么语言写都行，崩了也带不走主程序。接别人写好的工具的协议 MCP，它的标准输入输出（stdio）传输就是这么做的，放在终章讲。

这一章教的是钩子这个接口面：循环在哪些时刻问、问什么、答案怎么用。扩展是编译进来的，还是从子进程接进来的，都要经过同样的口子。

### 旁白 2：`OnToolResult` 可能同时被调用

第 4 步说，`AfterToolCall` 在工具自己的 goroutine 上运行。一条助手消息里有两个调用，两个工具同时跑完，`afterToolCall` 就会在两个 goroutine 上同时运行，`OnToolResult` 的处理器也就同时被调用。`OnToolResult` 的注释写明了这一点：

```go
// OnToolResult lets handler replace the result of every tool call that ran. The calls of one
// assistant message run concurrently, so handler may be called from several goroutines at once.
```

处理器要是只看参数、交回结果，什么都不用管。要是它往一个共享的计数器、map 里写东西，就得像第 5 章那样自己加锁，并且用 `-race` 跑测试。`OnToolCall` 没有这个问题，预检是一个一个来的，它的处理器一次只会被调用一次。

## 对照 pi

钩子照的是 pi 的 [`packages/agent/src/types.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts) 和 [`agent-loop.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts)，扩展照的是 coding-agent 的 [`src/core/extensions/types.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/types.ts) 和 [`runner.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/runner.ts)。下面每一条都对着 `v1.7.0` 的源码。

**四个钩子同名，调用的时刻一样。** pi 的 `streamAssistantResponse` 每次请求前[先调 `transformContext`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L399)，[再调 `convertToLlm`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L404)。注释给两个钩子的分工和我们一样：`transformContext` 在消息这一层做[裁剪旧消息、注入外部上下文](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L227)，`convertToLlm` 把每条消息[变成模型认识的消息，变不了的过滤掉](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L198)。两个钩子的注释都写着不许抛错（[`convertToLlm`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L203)、[`transformContext`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L231)），所以我们的循环也不接住这两个钩子的 panic。

**没配 `convertToLlm` 时只留模型认识的消息。** pi 循环的配置里 [`convertToLlm` 是必填的](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L222)，默认值在 `Agent` 上：[没给就用 `defaultConvertToLlm`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L242)，它[只留下角色是 `system`、`user`、`assistant`、`toolResult` 的消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L39)，其余丢掉，和我们的 `keepModelMessages` 一样。pi 多一种 `system` 消息，我们的系统提示词不在对话里。

**预检一个一个来，执行并行。** pi 默认的并行分支里，[一个 `for` 循环逐个 `await` `prepareToolCall`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L602)，没过的[当场发 `tool_execution_end`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L617)；过了的放进一个列表，最后[用 `Promise.all` 一起执行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L646)，工具结果消息再[按调用的顺序送回](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L650)。`prepareToolCall` 里也是[参数校验之后才问 `beforeToolCall`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L736)，[钩子返回后再查一次是否已中断](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L747)。有一处不同：pi 是[发一个调用的 `tool_execution_start`、预检这一个](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L603)，再轮到下一个；我们先把所有 `tool_execution_start` 发完，再开始预检。pi 还有[一个顺序模式](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L529)，配置里选了它，或者这批调用里有一个工具声明自己要顺序执行，整批就一个接一个做完。pi 的源码没有写为什么预检要一个一个来。并行执行时，pi 和我们都让改同一个文件的 `edit`、`write` 排队：pi 用的是 [`withFileMutationQueue`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/file-mutation-queue.ts#L32)，我们用的是[第 6 章](../06-harness/)的 `lockFile`。

**被拦下的文字一样。** pi 拦下时的结果是 [`beforeResult.reason || "Tool execution was blocked"`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L755)。校验和钩子包在[同一个 `try` 里](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L772)，钩子抛错，结果的文字是错误本身的消息；我们在前面加了 `beforeToolCall hook failed: `。pi 的 `BeforeToolCallResult` [另有一个 `terminate`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L66)，一批调用全都要求停时，agent 做完这批就停，我们没有。

**pi 的 `afterToolCall` 按字段替换。** pi 的钩子交回的 [`AfterToolCallResult`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L92) 每个字段都可以不给：给了 `content` 就整个换掉内容，给了 `isError` 就换掉出错标记，没给的字段[保留原值](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L890)。我们的钩子交回整条结果，再由循环把 `ToolCallID` 和 `ToolName` 改回来。pi 的工具结果里没有这两个字段可改，它们是循环[从调用本身取的](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L936)。

**pi 用声明合并加消息类型。** pi 的 `AgentMessage` 是[模型消息加上 `CustomAgentMessages` 里所有类型的联合](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L374)，[`CustomAgentMessages` 默认是空的](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L365)，应用用 TypeScript 的声明合并往里加。coding-agent [加了四种](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/messages.ts#L71)：`bashExecution`、扩展注入的 `custom`、分支摘要、压缩摘要，它的 [`convertToLlm`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/messages.ts#L157) 把四种都变成用户消息。我们靠 Go 的接口做同一件事。

**`bashExecution` 转成的文字以 ``Ran `命令` `` 开头。** pi 的 [`bashExecutionToText`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/messages.ts#L84) 先写 ``Ran `命令` ``，再是用三个反引号围起来的输出，退出码不是 0 时加 `Command exited with code N`。几处细节不同：pi 没有输出时直接写 `(no output)`，不放进代码块；输出原样放进去，不去掉末尾的换行；另外有[被取消](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/messages.ts#L91)和[被截断](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/messages.ts#L96)两种附注。pi 的交互模式还认 [`!!`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L3561)：命令照样跑、照样记下，但[不发给模型](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/messages.ts#L163)。

**运行中跑的命令，pi 先存着。** 我们运行中拒绝 `!` 命令。pi 的 `recordBashResult` 发现正在运行，就[把消息放进一个待写的列表](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L4067)，注释说的理由和我们的 `AppendMessage` 一样：免得打乱工具调用和结果的顺序；不在运行时[直接写进会话](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L4072)。

**扩展同样是一个工厂函数，事件用字符串名字。** pi 的扩展是 [`ExtensionFactory`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/types.ts#L2102)，拿到 `pi` 这个 API 对象，可以是异步的。订阅事件写成 [`pi.on("tool_call", …)`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/types.ts#L1715)，`on` 按事件名重载，[一共 41 种事件](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/types.ts#L1651)，从会话开始、请求发出前到用户输入都有。我们的处理器只有四种，每种一个带类型的注册方法，对应 pi 的 `tool_call`、`tool_result`、`context` 和 agent 的那几个事件。

**第一个拦下的说了算。** pi 的 `emitToolCall` [按扩展的顺序、每个扩展里按注册的顺序逐个等处理器，有一个返回 `block` 就立刻返回](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/runner.ts#L1265)。文档的说法是[处理器先按扩展的加载顺序，再按注册顺序运行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/extensions.md#L414)。

**同名不报错。** pi 的扩展注册了同名工具，[先注册的那个算数](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/runner.ts#L641)，而扩展的工具[会盖掉同名的内置工具](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3694)。同名命令[都保留，按加载顺序加上数字后缀](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/extensions.md#L1741)，比如 `/review:1` 和 `/review:2`。pi 的 `registerTool` [启动以后也能调](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/extensions.md#L1586)，新工具当场生效；我们的注册在工厂函数返回后就冻结了。

**命令同样在 `prompt` 里先被截下。** pi 的 `AgentSession.prompt` 遇到以 `/` 开头的文字，[先试着当扩展命令执行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2186)，执行了就返回，不发给模型。注释说[命令自己管和模型的交互](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2185)，想让模型接着干，命令自己去发消息。[`_tryExecuteExtensionCommand`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2283) 也是取第一个空格之前当命令名，找不到命令就当作普通的提示词。有一处不同：pi 的注释写明命令[在运行中也立即执行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2184)；我们的交互模式在运行中，除了空行、`!` 命令、`/quit`、`/tree` 和 `/branch`，每一行都当插话，`/hello 铁头` 也会作为一句话送给模型，命令只在空闲时运行。

**pi 在运行时加载扩展。** pi 的扩展加载器[用 jiti 加载 TypeScript 模块](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/loader.ts#L2)，[导入模块、取默认导出的工厂函数](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/loader.ts#L609)。扩展从这些地方找：[项目里的 `.pi/extensions/`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/loader.ts#L877)、[全局的 `~/.pi/agent/extensions/`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/loader.ts#L881)、再加上配置里写明的路径。pi 选择了运行时加载，理由是文档里的一句：[扩展经 jiti 加载，TypeScript 不用编译就能用](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/extensions.md#L211)；放在自动发现的目录里的扩展，还能[用 `/reload` 热加载](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/extensions.md#L9)。Go 没有对等的办法，见旁白 1。

**`protected-paths.ts` 的规则和我们的相同。** pi 的示例扩展 [`protected-paths.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/protected-paths.ts) 保护的也是 [`.env`、`.git/`、`node_modules/`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/protected-paths.ts#L11)，[只看 `write` 和 `edit`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/protected-paths.ts#L14)，[路径里含有就算](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/protected-paths.ts#L19)，[有界面时发通知，拦下的理由是 `Path "<path>" is protected`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/protected-paths.ts#L22)。它开头的注释也说这是[用来防止误改敏感文件的](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/protected-paths.ts#L5)，和试验 3 的结论一样：防失手，不防绕过。pi 的 [`hello.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/hello.ts#L24) 只注册一个工具，我们的 `hello` 多了一条命令。

## 你现在手里有什么

回到开头：让 agent 别碰 `.env`，要不要改循环？不用。循环在四个时刻调用配置里的函数，拦写入的是一个扩展，在工具执行之前说一句「拦」；它的边界你也看到了，换 `bash` 就绕过去了。

具体到代码，你手里有：

- `LoopConfig` 和 `AgentOptions` 的四个钩子：`TransformContext`、`ConvertToLLM` 在每次请求之前，`BeforeToolCall` 在工具执行之前，`AfterToolCall` 在之后。预检一个一个来，执行并行。都不配时，循环和第 8 章一样。
- `harness.BashExecutionMessage`：你用 `!` 跑的命令。它在对话和会话文件里是 `bashExecution`，发给模型时由 `harness.ConvertToLLM` 变成一条 ``Ran `命令` `` 开头的用户消息。`AgentSession.RunBash` 跑它，运行中返回 `ErrBusy`。
- `harness.Extension`：一个拿到 `*ExtensionAPI` 的函数，能注册工具、命令，和 `OnToolCall`、`OnToolResult`、`OnContext`、`OnEvent` 四种处理器。处理器按扩展列表的顺序运行，`OnToolCall` 第一个拦下的说了算；工具或命令重名，会话建不起来。
- 以 `/` 开头的命令在 `Prompt` 里被截下，不发给模型。
- 两个扩展：`hello` 和 `protectedpaths`。`afz` 在编译期接入 `protectedpaths`。

第 10 章处理试验 3 留下的问题：模型的命令能碰到整台机器。我们给工具加一个执行环境，把文件操作限制在工作目录里，或者整个放进容器；再用这一章的 `BeforeToolCall`，在命令执行之前问你一句。

## 这一章的文件

```changes
M agent/agent.go
M agent/agent_test.go
M agent/loop.go
M agent/loop_test.go
M agent/tool.go
M cmd/afz/main.go
M cmd/afz/main_test.go
M demo/main.go
A extensions/hello/hello.go
A extensions/hello/hello_test.go
A extensions/protectedpaths/protectedpaths.go
A extensions/protectedpaths/protectedpaths_test.go
M harness/agent_session.go
M harness/agent_session_test.go
A harness/extension.go
A harness/extension_test.go
A harness/messages.go
A harness/messages_test.go
M harness/session_manager.go
M harness/session_manager_test.go
A harness/ui.go
M modes/interactive.go
M modes/interactive_test.go
M modes/print.go
M modes/print_test.go
```

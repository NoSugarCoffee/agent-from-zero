# 第 12 章 出错与重试：哪些错误值得再试一次

模型接口不是每次都答得上来。发得太快，它回 HTTP 429；服务器忙不过来，回 503；网络断了，回答写到一半就没了下文。到第 11 章为止，这样的失败是一条以 `error` 结束的回答，屏幕上一行 `[出错]`，这次运行就结束了，你得把话再说一遍。让程序自己再发一次不就行了？

![一台巨大的自动售货机的小屏幕上显示 HTTP 503，刚投进去的硬币退回了出币口，小小的铁头站在旁边，一只手举着硬币，另一只手拿着正在漏的沙漏，等一会儿再试](illustration/01-try-again-later.png)

不全对。有的错误等几秒就好，有的等多久都不会好，有的原样再发只会再错一次。这一章让会话分清它们：限流和服务端出错，等一会儿再试，最多三次，等待中按 Ctrl+C 马上停；额度用完，不试；请求超出了上下文窗口，先压缩一次再试。还有一种不报错的失败：回答撞上了输出上限，里面的工具调用一个都不执行。代码已经写好了，先跑起来：

```
cd chapters/12-retry
go run ./demo
```

```demo
== 先失败两次再成功 ==
> 你好
[出错] openai: HTTP 429: {"error":{"message":"Rate limit reached for requests"}}
[事件] {"type":"auto_retry_start","attempt":1,"maxAttempts":3,"delayMs":2000,"errorMessage":"openai: HTTP 429: {\"error\":{\"message\":\"Rate limit reached for requests\"}}"}
（等 2s）
[出错] openai: HTTP 503: {"error":{"message":"The engine is currently overloaded"}}
[事件] {"type":"auto_retry_start","attempt":2,"maxAttempts":3,"delayMs":4000,"errorMessage":"openai: HTTP 503: {\"error\":{\"message\":\"The engine is currently overloaded\"}}"}
（等 4s）
[回答] 你好！这次请求成功了。
[事件] {"type":"auto_retry_end","success":true,"attempt":2}
模型一共被请求了 3 次。对话里的消息：
  1 user: 你好
  2 assistant (error)
  3 assistant (error)
  4 assistant (stop)
两条出错的回答留在对话和会话文件里；发请求时模型层跳过它们，模型看不到。

== 配额用完不重试 ==
> 你好
[出错] openai: HTTP 429: {"error":{"message":"You exceeded your current quota, please check your plan and billing details.","type":"insufficient_quota"}}
同样是 HTTP 429，但说的是配额：等多久都不会好，所以不重试。模型被请求了 1 次。

== 输出被截断的工具调用 ==
> 写一个两行的 hello.txt
[截断] 回答撞上了输出上限
[工具] write {"path":"hello.txt","content":"第一行\n第二
[出错] Tool call "write" was not executed: the response hit the output token limit, so its arguments may be truncated. Re-issue the tool call with complete arguments.
[工具] write {"path":"hello.txt","content":"第一行\n第二行\n"}
[结果] Successfully wrote 20 bytes to hello.txt
[回答] 写好了。
hello.txt 的内容："第一行\n第二行\n"

== 上下文溢出：压缩一次再试 ==
> 周一做什么？
[回答] 周一改登录页：表单换成单栏布局，按钮和输入框换成设计稿里的新样式，错误提示挪到对应的输入框下面，…
> 周二呢？
[回答] 周二给登录接口加限流：同一个账号一分钟最多试 5 次，同一个 IP 一分钟最多试 20 次，…
> 先做哪个？
[出错] openai: HTTP 400: {"error":{"message":"This model's maximum context length is 128000 tokens. However, your messages resulted in 131072 tokens.","code":"context_length_exceeded"}}
[事件] {"type":"compaction_end","tokensBefore":321,"tokensAfter":280,"reason":"overflow"}
[回答] 先改页面再加限流：限流的倒计时要显示在新页面上。
压缩后对话里的消息：
  1 compactionSummary: ## Goal…
  2 user: 先做哪个？
  3 assistant (error)
  4 assistant (stop)
```

## 一起读这四段

demo 用的是第 1 章的假模型，台词写死，每一段换一个新会话。`[出错]` 是一条以 `error` 结束的回答，`[截断]` 是一条以 `length` 结束的回答，`[事件]` 是会话自己发的事件，按 JSON 模式的格式印出来，和第 11 章一样。

### 先失败两次再成功

假模型前两次的回答都是失败：`openai: HTTP 429: …` 和 `openai: HTTP 503: …`。这就是第 2 章的客户端碰到非 2xx 状态码时写下的文字：`openai: HTTP`、状态码，再接上接口返回的正文。

第一次失败后，会话发出事件 `auto_retry_start`（自动重试开始）：第 1 次，最多 3 次，等 2000 毫秒，原因是刚才那条错误。接着一行 `（等 2s）`。demo 并没有真等，等待的函数换成了只打印一行字的版本，不然每跑一次 demo 都要白等好几秒。第二次又失败，这回等 4 秒。第三次请求成功，`[回答]` 后面是 `auto_retry_end`（自动重试结束）：`success` 为 true，`attempt` 是 2，一共重试了两次。

2 秒、4 秒，要是还有第三次就是 8 秒，每次是上一次的两倍。这叫指数退避（exponential backoff）。为什么不马上再发？429 的意思是这段时间里你发得太多，503 的意思是服务器忙不过来，马上再发只会撞上同一堵墙，还给忙着的服务器多添一份活。那为什么不一上来就等久一点？多数时候几秒就恢复了，第一次等得短，好了就不耽误你；越等越不好，说明问题不小，等待也就拉长。三次一共 14 秒，还不行就把错误交给你。

![三个沙漏从左到右一个比一个高一倍，挂着 2s、4s、8s 的牌子，前两个的沙已经漏完，铁头扶着刚翻过来的最大那个，一道红箭头从小沙漏升到大沙漏](illustration/02-twice-as-long.png)

最后看对话：4 条消息，用户的一句话，两条出错的回答，一条正常的回答。出错的回答没有删掉，可模型第二次、第三次收到的请求里只有「你好」这一句。发请求时，第 5 章的模型层跳过以 `error` 或 `aborted` 结束的助手消息。试验 2 看看不跳过会怎样。

### 配额用完不重试

同样是 HTTP 429，正文说的是 `You exceeded your current quota`，类型 `insufficient_quota`：账户的额度用完了。额度要等充值或者下一个计费周期才回来，等几秒、几分钟都没用。所以模型只被请求了 1 次，一个重试事件都没有。

两条 429 的区别只在正文的文字里。该不该重试，看的正是这段文字，第 1 步细说。

![两个一模一样的信封都盖着 429 的邮戳，左边的信写着 Rate limit reached，右边的写着 insufficient_quota，铁头举着放大镜照着右边那封，红圈圈住 insufficient_quota](illustration/03-read-the-body.png)

### 输出被截断的工具调用

这一段没有报错。假模型的第一次回答以 `length` 结束：它撞上了输出上限，也就是一次回答最多能写多少个 token。回答里有一个 `write` 调用，参数停在 `"第一行\n第二`，后面的 `行\n"}` 没来得及写出来。

这个调用没有执行，它得到一条出错的工具结果：`Tool call "write" was not executed: …`。意思是回答撞上了输出上限，参数可能被截断了，请带上完整的参数重新调用。这条结果照常发给模型，于是第二次回答里是一个完整的 `write`，这回执行了，写了 20 个字节，文件里是两行。这里用不着重试：工具结果发回去，模型自己重发，走的就是第 4 章的循环。

输出上限是多少？接口有自己的默认值，`afz` 里可以用环境变量 `AFZ_MAX_TOKENS` 设，第 2 步讲。

### 上下文溢出：压缩一次再试

前两句正常回答。第三句「先做哪个？」，接口回了 HTTP 400，正文是 `This model's maximum context length is 128000 tokens. However, your messages resulted in 131072 tokens.`，代码 `context_length_exceeded`：请求比上下文窗口还大，这叫上下文溢出（context overflow）。第 11 章的会话在发每句话之前估算对话有多大，快满了先压缩；可估算总有不准的时候。demo 故意让它不准：窗口设成 128000，对话只有三百多个 token，估算离阈值远着呢，接口却说超了。

原样再发只会再超一次，等多久都一样。会话做的是压缩：`compaction_end` 的 `reason` 是 `overflow`，321 个 token 压到 280。压缩后立即重发请求。这次模型给出了回答，期间没有退避等待，也没有发出自动重试事件。

![一个大纸箱被一根带子勒细了腰，铁头拽紧带子，脚边一只沙漏倒在地上没人管，红箭头指向墙上标着 128000 的门洞：箱子压一次就能过去](illustration/04-strap-it-once.png)

压缩后的对话是：摘要，「先做哪个？」，那条溢出的回答，最后的回答。溢出的回答同样留着，发请求时同样被跳过。

## 动手试六次

试验 1、2、4、5 改代码再运行，每做完一个就在本章目录用 `git restore -- 文件路径` 撤销本次练习的改动，再做下一个。试验 3 和 6 不改代码。

### 试验 1：不重试，只重试一次

重试几次由 `RetrySettings.MaxRetries` 决定，demo 用的是默认值 3。在 `demo/main.go` 的 `newSession` 里把它改成 0：

```diff
 	retry := harness.DefaultRetrySettings
+	retry.MaxRetries = 0
 	retry.Sleep = func(ctx context.Context, d time.Duration) error {
```

第一段变成：

```
== 先失败两次再成功 ==
> 你好
[出错] openai: HTTP 429: {"error":{"message":"Rate limit reached for requests"}}
模型一共被请求了 1 次。对话里的消息：
  1 user: 你好
  2 assistant (error)
两条出错的回答留在对话和会话文件里；发请求时模型层跳过它们，模型看不到。
```

这就是第 11 章的样子：一次失败，运行结束，没有任何事件。最后那行说明是 demo 里写死的，这回其实只有一条。再把 0 改成 1：

```
== 先失败两次再成功 ==
> 你好
[出错] openai: HTTP 429: {"error":{"message":"Rate limit reached for requests"}}
[事件] {"type":"auto_retry_start","attempt":1,"maxAttempts":1,"delayMs":2000,"errorMessage":"openai: HTTP 429: {\"error\":{\"message\":\"Rate limit reached for requests\"}}"}
（等 2s）
[出错] openai: HTTP 503: {"error":{"message":"The engine is currently overloaded"}}
[事件] {"type":"auto_retry_end","success":false,"attempt":1,"finalError":"openai: HTTP 503: {\"error\":{\"message\":\"The engine is currently overloaded\"}}"}
模型一共被请求了 2 次。对话里的消息：
  1 user: 你好
  2 assistant (error)
  3 assistant (error)
两条出错的回答留在对话和会话文件里；发请求时模型层跳过它们，模型看不到。
```

重试了一次，又失败，次数用完。`auto_retry_end` 的 `success` 是 false，`finalError` 是最后一次的错误，503，不是第一次的 429。改回去。

### 试验 2：把出错的回答也发出去

出错的回答留在对话里，凭什么说模型看不到？证据在一个测试里。先照常跑一次：

```
go test ./harness -run 'TestAgentSessionRetriesWithBackoff$' -v
```

```
=== RUN   TestAgentSessionRetriesWithBackoff
--- PASS: TestAgentSessionRetriesWithBackoff (0.01s)
PASS
ok  	afz/harness	0.573s
```

这个测试没用假模型。假模型记下的是交给模型层的对话，出错的回答就在里面，跳没跳过它看不出来。所以测试用 Go 的 `httptest` 在本机起了一个说 OpenAI 协议的测试服务器，依次回 429、503 和一个正常回答，把收到的每个请求体解码，记下里面的消息。客户端用的是第 2 章真正的 `ai.NewOpenAI`。

现在去掉跳过。`ai/openai.go` 的 `buildOpenAIRequest` 里：

```diff
-			if m.StopReason == StopReasonError || m.StopReason == StopReasonAborted {
+			if m.StopReason == StopReasonAborted {
```

再跑：

```
=== RUN   TestAgentSessionRetriesWithBackoff
    retry_test.go:179: requests carried [["user: 你好"] ["user: 你好" "assistant: <null>"] ["user: 你好" "assistant: <null>" "assistant: <null>"]], want [["user: 你好"] ["user: 你好"] ["user: 你好"]]
--- FAIL: TestAgentSessionRetriesWithBackoff (0.01s)
FAIL
FAIL	afz/harness	0.460s
FAIL
```

第二个请求多了一条 `assistant: <null>`，第三个多了两条：出错的回答没有文字，也没有工具调用，到了请求里就是一条 `content` 为 `null` 的助手消息。模型会看到自己在「你好」后面一声不吭地答了两次，最后一条消息还是它自己的。第 5 章说过另一面：一条中途断掉的回答可能带着半截的工具调用，接口会拒绝整个请求。所以重试不用从对话里删掉什么，第 5 章那几行已经让模型看不到它。改回去。

### 试验 3：在等待里按 Ctrl+C

这个试验不用改代码。`go run ./demo -i` 起一个交互模式，假模型对每句话的第一次回答都是 503，会话真的等 2 秒再重试。运行它，然后：

1. 说一句 `你好`，看它失败、等待、再回答。
2. 再说一句，出现 `[重试]` 那一行以后、2 秒到之前，按 Ctrl+C。
3. 输入 `/quit`。

下面是我们在伪终端里按时间敲出来的屏幕：

```
== 交互模式（假模型，每句话的第一次回答都是 HTTP 503；等待重试时按 Ctrl+C 可以停下）==
> 你好
[出错] openai: HTTP 503: {"error":{"message":"The engine is currently overloaded"}}
[重试] 第 1/3 次，2 秒后再试：openai: HTTP 503: {"error":{"message":"The engine is currently overloaded"}}
你好！我是离线的演示模型。你刚才看到的 [出错] 是故意的：我对每句话的第一次回答都是 HTTP 503，会话等了 2 秒，重试了一次，才拿到这个回答。
> 等的时候按 Ctrl+C 会怎样？
[出错] openai: HTTP 503: {"error":{"message":"The engine is currently overloaded"}}
[重试] 第 1/3 次，2 秒后再试：openai: HTTP 503: {"error":{"message":"The engine is currently overloaded"}}
^C[重试失败] retry cancelled
> /quit
```

第一句：`[重试]` 那行出现后，屏幕停了两秒，然后回答一小段一小段地出来。成功的重试不另外印一行，回答本身就说明了。

第二句：`[重试]` 出来不到一秒按下 Ctrl+C。`^C` 是终端回显的按键，紧跟着就是 `[重试失败] retry cancelled`，然后回到提示符。没有等满 2 秒，也没有再请求模型。这里没有第 7 章的 `[已中断]`：中断的不是一条正在写的回答，对话的最后一条仍是那条 503。

为什么等待一定要能打断？等待的时候屏幕上什么都不动。你可能想换个说法，可能发现模型名写错了，也可能只想退出。等待要是一口气睡满 8 秒，Ctrl+C 就得等它醒来才算数。

### 试验 4：去掉截断的处理

被截断的 `write` 要是照常执行，会写出什么？`agent/loop.go` 里，让截断的消息也走正常的执行：

```diff
-				if assistant.StopReason == ai.StopReasonLength {
+				if false && assistant.StopReason == ai.StopReasonLength {
```

第三段变成：

```
== 输出被截断的工具调用 ==
> 写一个两行的 hello.txt
[截断] 回答撞上了输出上限
[工具] write {"path":"hello.txt","content":"第一行\n第二
[出错] Invalid arguments for tool write: $: arguments are not valid JSON
[工具] write {"path":"hello.txt","content":"第一行\n第二行\n"}
[结果] Successfully wrote 20 bytes to hello.txt
[回答] 写好了。
hello.txt 的内容："第一行\n第二行\n"
```

什么也没写坏。`"第一行\n第二` 少了引号和右括号，不是合法的 JSON，第 3 章的参数校验先挡住了。我们的客户端把模型发来的参数原样存下来，一个被截断的 JSON 对象缺了结尾，一定不是合法的 JSON，也就一定过不了校验。

可有的客户端不是这样。pi 的客户端会把半截的 JSON 补全再交给工具（对照 pi 里说）。在 demo 里模拟一下：给参数补上 `"}`，再删掉假模型的第二次回答，让它拿到工具结果就收工：

```diff
-			Content:    []ai.AssistantContent{toolCall("call_1", "write", `{"path":"hello.txt","content":"第一行\n第二`)},
+			Content:    []ai.AssistantContent{toolCall("call_1", "write", `{"path":"hello.txt","content":"第一行\n第二"}`)},
 			StopReason: ai.StopReasonLength,
 		},
-		ai.FauxMessage(toolCall("call_2", "write", `{"path":"hello.txt","content":"第一行\n第二行\n"}`)),
 		answer("写好了。"),
```

`loop.go` 的改动留着，第三段变成：

```
== 输出被截断的工具调用 ==
> 写一个两行的 hello.txt
[截断] 回答撞上了输出上限
[工具] write {"path":"hello.txt","content":"第一行\n第二"}
[结果] Successfully wrote 16 bytes to hello.txt
[回答] 写好了。
hello.txt 的内容："第一行\n第二"
```

半个文件写进去了，工具结果说成功，模型也就以为写好了。参数能解析，不等于参数完整：截断发生在哪里，从一个能解析的参数上是看不出来的。所以以 `length` 结束的消息，里面的工具调用一个都不执行。

那排在前面的调用呢？截断只切在回答的末尾，前面调用的参数是写完了的，为什么也不执行？因为一条回答里的几个调用是模型一起打算的。比如它要同时写 `a.go` 和它的测试 `a_test.go`，第二个被截断：只执行第一个，项目就停在改了一半的样子，测试文件没有，模型下一轮得先弄清哪些做了、哪些没做。全部拒绝，什么都没发生，状态和模型发出这条回答之前一样，它把整批重发就行，代价只是多一轮请求。pi 也是这样选的，对照 pi 里说。还有一个好处在第一次运行里：校验报的是 `not valid JSON`，模型会以为自己写错了格式；拒绝的那句话直接说了原因，撞上了输出上限。两个文件都改回去。

![托盘上放着两个包裹，a.go 捆得好好的，a_test.go 的箱子被切掉了半边、里面是空的，托盘边挂着 length 的牌子，铁头把整个托盘连同完整的 a.go 一起沿着红箭头推回墙上的小窗口，右边的工作台上什么都没拆](illustration/05-send-back-the-tray.png)

### 试验 5：连续两次溢出

压缩一次，要是还装不下呢？把 `demo/main.go` 第四段压缩之后的那次回答也换成溢出：

```diff
-		answer("先改页面再加限流：限流的倒计时要显示在新页面上。"),
+		failure(`openai: HTTP 400: {"error":{"message":"This model's maximum context length is 128000 tokens. However, your messages resulted in 129000 tokens.","code":"context_length_exceeded"}}`),
```

第四段变成：

```
== 上下文溢出：压缩一次再试 ==
> 周一做什么？
[回答] 周一改登录页：表单换成单栏布局，按钮和输入框换成设计稿里的新样式，错误提示挪到对应的输入框下面，…
> 周二呢？
[回答] 周二给登录接口加限流：同一个账号一分钟最多试 5 次，同一个 IP 一分钟最多试 20 次，…
> 先做哪个？
[出错] openai: HTTP 400: {"error":{"message":"This model's maximum context length is 128000 tokens. However, your messages resulted in 131072 tokens.","code":"context_length_exceeded"}}
[事件] {"type":"compaction_end","tokensBefore":321,"tokensAfter":280,"reason":"overflow"}
[出错] openai: HTTP 400: {"error":{"message":"This model's maximum context length is 128000 tokens. However, your messages resulted in 129000 tokens.","code":"context_length_exceeded"}}
压缩后对话里的消息：
  1 compactionSummary: ## Goal…
  2 user: 先做哪个？
  3 assistant (error)
  4 assistant (error)
```

第二次溢出就停了：没有第二个 `compaction_end`，第二条溢出的回答留在最后，屏幕上就是那条 `[出错]`。为什么不再压缩一次？压缩后留下的是最近的原文，这里是「先做哪个？」这一轮；一次压缩之后还装不下，说明最近这一轮本身就太大，再压缩，摘要掉的还是更早的那点东西，帮不上忙，还要多请求一次模型写摘要。一次就够：第一次压缩已经把能摘要的都摘要了。

还有一种情况，压缩本身就帮不上忙。把这一行改回去，换成让摘要比它替换掉的对话还长：

```diff
-		answer("## Goal\n排这周的工作。\n## Progress\n周一改登录页。\n## Key Decisions\n无。\n## Next Steps\n回答下一个问题。"),
+		answer("## Goal\n排这周的工作。\n## Progress\n" + mondayPlan + tuesdayPlan + "\n## Key Decisions\n无。\n## Next Steps\n回答下一个问题。"),
```

第四段变成：

```
== 上下文溢出：压缩一次再试 ==
> 周一做什么？
[回答] 周一改登录页：表单换成单栏布局，按钮和输入框换成设计稿里的新样式，错误提示挪到对应的输入框下面，…
> 周二呢？
[回答] 周二给登录接口加限流：同一个账号一分钟最多试 5 次，同一个 IP 一分钟最多试 20 次，…
> 先做哪个？
[出错] openai: HTTP 400: {"error":{"message":"This model's maximum context length is 128000 tokens. However, your messages resulted in 131072 tokens.","code":"context_length_exceeded"}}
压缩后对话里的消息：
  1 user: 周一做什么？
  2 assistant (stop)
  3 user: 周二呢？
  4 assistant (stop)
  5 user: 先做哪个？
  6 assistant (error)
```

摘要把周一、周二的安排原样抄了一遍，还多了几行标题，压缩后的估算不比压缩前小。第 11 章的 `compact` 这时不记录压缩，返回 `ErrCompactionNotSmaller`。对话原封不动，没有重试，溢出的回答留着。照原样再发一次，结果只会一样。改回去。

### 试验 6：不连模型也看得到重试

这个试验不改代码，也不连真实的模型。把 `afz` 指向本机一个没有程序在听的端口，`127.0.0.1:1`，每次请求都会立刻被拒绝连接：

```
go build -o /tmp/afz ./cmd/afz
mkdir -p /tmp/afz-empty && cd /tmp/afz-empty
AFZ_BASE_URL=http://127.0.0.1:1/v1 AFZ_API_KEY=k AFZ_MODEL=m /tmp/afz --no-session -p 你好
```

先编译，再换到一个空目录里运行，`--no-session` 不写会话文件。输出：

```
retrying in 2s (attempt 1/3): openai: request failed: Post "http://127.0.0.1:1/v1/chat/completions": dial tcp 127.0.0.1:1: connect: connection refused
retrying in 4s (attempt 2/3): openai: request failed: Post "http://127.0.0.1:1/v1/chat/completions": dial tcp 127.0.0.1:1: connect: connection refused
retrying in 8s (attempt 3/3): openai: request failed: Post "http://127.0.0.1:1/v1/chat/completions": dial tcp 127.0.0.1:1: connect: connection refused
error: openai: request failed: Post "http://127.0.0.1:1/v1/chat/completions": dial tcp 127.0.0.1:1: connect: connection refused
```

三行 `retrying` 一行一行冒出来，中间的停顿越来越长，最后是 `error:`，退出码 1。我们用 `time` 量过，整条命令花了 14.6 秒，差不多就是 2 + 4 + 8 = 14 秒，多出的零点几秒是程序启动和四次请求本身花的时间。网络错误的文字是 `openai: request failed:` 加上 Go 的错误，`connection refused` 在可重试的那一类里。

`AFZ_MAX_TOKENS` 不是正整数时，`afz` 一启动就退出：

```
AFZ_BASE_URL=http://127.0.0.1:1/v1 AFZ_API_KEY=k AFZ_MODEL=m AFZ_MAX_TOKENS=abc /tmp/afz --no-session -p 你好
```

```
error: AFZ_MAX_TOKENS must be a positive integer, got "abc"
```

跑完删掉 `/tmp/afz` 和 `/tmp/afz-empty`，回到 `chapters/12-retry`。

## 现在把它写出来

代码在 `chapters/12-retry`，它是第 11 章的完整拷贝，加上这一章动过的文件，清单在最后。我们从下往上写：先在 `ai` 里给错误分类、加上输出上限（第 1、2 步）；再在 `agent` 里拒绝被截断的工具调用、加一个「从失败处再跑一次」（第 3、4 步）；然后是 `harness` 里的重试本身：设置和事件，主循环，等待和喊停，等待期间别人插了进来，溢出时压缩（第 5 到 9 步）；最后是三种模式和 `afz`（第 10 步）。

### 第 1 步：哪些错误值得再试（`ai/errors.go`）

失败的回答带着一段文字 `ErrorMessage`，判断全靠它：

```go
func IsRetryable(m AssistantMessage) bool {
	if m.StopReason != StopReasonError || IsContextOverflow(m) {
		return false
	}
	text := strings.ToLower(m.ErrorMessage)
	// An exhausted quota often comes as HTTP 429 too, but waiting a minute does not refill it; nor
	// does it shrink a request larger than the per-minute token limit.
	if containsAny(text, notRetryable) {
		return false
	}
	return containsAny(text, retryable)
}
```

只有以 `error` 结束的回答才算失败；被你中断的回答（`aborted`）是你自己叫停的，不重试。文字先转成小写，然后按顺序问三件事：是不是上下文溢出，是不是不值得再试的那类，是不是值得再试的那类。前两问只要说「是」，就不重试。两张表：

```go
	// "insufficient" alone would also catch "insufficient capacity", an overload worth retrying.
	notRetryable = []string{"insufficient_quota", "quota", "billing", "request too large"}
	retryable    = []string{
		"http 429", "http 500", "http 502", "http 503", "http 504",
		"rate limit", "overloaded", "timeout", "connection reset", "connection refused", "eof",
		strings.ToLower(errStreamCut),
	}
```

值得再试的有三类。限流和服务端出错：429、500、502、503、504 这几个状态码，以及正文里的 `rate limit`、`overloaded`。网络出错：超时、连接被重置、连接被拒绝，试验 6 那条就是 `connection refused`；`eof` 是连接被对方突然关掉了。最后是第 2 章那句 `openai: stream ended before the model finished`，流在模型写完之前就结束了，代码里用的是同一个常量 `errStreamCut`。

不值得再试的有三种说法。`quota` 和 `billing` 是额度和账单，demo 第二段那条 `insufficient_quota` 就在这里。第一行注释说了为什么不写更短的 `insufficient`：有的服务忙不过来时说 `insufficient capacity`（容量不足），这是 503，值得再试。`request too large` 是 OpenAI 的另一种 429：一个请求本身就超过了每分钟的 token 上限（TPM，tokens per minute），比如上限 30000、这个请求要 45000，等到下一分钟也一样超。

为什么看文字，不看状态码？同一个 429 可能是限流，也可能是额度用完，只有正文分得开。而且到了这一层，状态码本来就只是文字的一部分：第 2 章把它写进了 `ErrorMessage`。

试一下这条规则管不管用。把 `request too large` 从表里拿掉：

```diff
-	notRetryable = []string{"insufficient_quota", "quota", "billing", "request too large"}
+	notRetryable = []string{"insufficient_quota", "quota", "billing"}
```

```
go test ./ai -run TestIsRetryableAndOverflow
```

```
--- FAIL: TestIsRetryableAndOverflow (0.00s)
    --- FAIL: TestIsRetryableAndOverflow/request_too_large (0.00s)
        errors_test.go:40: IsRetryable = true, want false
FAIL
FAIL	afz/ai	0.461s
FAIL
```

那条超过每分钟 token 上限的 429 带着 `HTTP 429`，又没有别的词拦住它，就成了可重试的：等 14 秒，三次全败。`ai/errors_test.go` 的表里每一类都有一两条真实格式的错误文字，加上 `insufficient capacity` 这样的反例。改回去。

上下文溢出是另一张表：

```go
func IsContextOverflow(m AssistantMessage) bool {
	return m.StopReason == StopReasonError && containsAny(strings.ToLower(m.ErrorMessage), overflow)
}
```

```go
	// Providers word this differently; 413 is a body too large for the endpoint to accept at all.
	overflow = []string{
		"http 413", "context length", "context_length_exceeded", "maximum context",
		"too many tokens", "prompt is too long", "exceeds the context window",
	}
```

各家接口说法不一样，demo 那条 OpenAI 的报错里有 `maximum context length` 和 `context_length_exceeded`；`prompt is too long` 是 Anthropic 的说法。HTTP 413 是请求体大到接口根本不收。溢出排在最前面判断：一条报错要是同时说了溢出和 `timeout`，它也是溢出，原样重发没有用。

### 第 2 步：输出上限（`ai/openai.go`）

`OpenAIConfig` 多一个字段：

```go
	MaxTokens  int          // the most tokens one answer may have; 0 leaves the limit to the endpoint
```

请求体里对应的字段：

```go
	MaxTokens     int             `json:"max_tokens,omitempty"`
```

`omitempty` 第 7 章讲过：值是 0 时整个键都不写。所以没设 `AFZ_MAX_TOKENS` 时请求里没有 `max_tokens`，由接口按自己的默认值来；设了 512，请求里就是 `"max_tokens":512`。`TestOpenAIMaxTokens` 检查这两种情况。

### 第 3 步：截断的工具调用一个都不执行（`agent/loop.go`）

循环拿到一条有工具调用的回答，先看它是怎么结束的：

```go
			if hasToolCalls {
				if assistant.StopReason == ai.StopReasonLength {
					results = refuseToolCalls(calls, emit)
				} else {
					results = executeToolCalls(ctx, agentCtx.Tools, calls, cfg, emit)
				}
```

以 `length` 结束就不执行，交给 `refuseToolCalls`。试验 4 改的就是第二行。

```go
func refuseToolCalls(calls []ai.ToolCall, emit EventSink) []ai.ToolResultMessage {
	results := make([]ai.ToolResultMessage, len(calls))
	for _, call := range calls {
		emit(ToolExecutionStart{ToolCallID: call.ID, ToolName: call.Name, Args: call.Arguments})
	}
	for i, call := range calls {
		results[i] = errorResult(call, `Tool call "`+call.Name+`" was not executed: the response hit the output token limit, so its arguments may be truncated. Re-issue the tool call with complete arguments.`)
		emit(ToolExecutionEnd{ToolCallID: call.ID, ToolName: call.Name, Result: results[i]})
	}
	return results
}
```

每个调用一条出错的结果，文字里带上工具的名字。事件照常发，所以 demo 里照样看得见 `[工具]` 和 `[出错]` 两行。为什么分两个循环？第 9 章给循环定过事件的顺序：一条消息里所有调用的 `tool_execution_start` 先按调用顺序发完，没通过预检的调用再按顺序发 `tool_execution_end`。被拒绝的调用就当作没通过预检，顺序和它们一样。`TestLoopRefusesToolCallsOfATruncatedMessage` 用两个 `read` 调用检查了这个顺序，还检查了工具一次都没执行、下一次请求里有这两条结果。

结果交回去以后，循环照常往下走，模型重发。没有工具调用的截断回答不经过这里，这次运行就以它结束，print 模式照第 6 章的做法说一句回答被截断了。

### 第 4 步：从失败处再跑一次（`agent/agent.go`）

重试要的是：对话原样不动，再请求一次模型。`Prompt` 要带新消息，第 7 章的 `Continue` 要排队的消息，都不合适。`Agent` 多一个方法：

```go
func (a *Agent) Retry(ctx context.Context) error {
	return a.run(ctx, func() ([]AgentMessage, error) {
		if len(a.messages) == 0 {
			return nil, ErrNothingToRetry
		}
		last, ok := a.messages[len(a.messages)-1].(ai.AssistantMessage)
		if !ok || last.StopReason != ai.StopReasonError {
			return nil, ErrNothingToRetry
		}
		return nil, nil
	})
}
```

`a.run` 是第 7 章起 `Prompt` 和 `Continue` 共用的那个：拿锁，有运行在进行就返回 `ErrBusy`，再调用传进来的函数，问它这次运行要先加哪些消息。这里一条都不加，只检查对话是不是以一条失败的回答结束；不是，就返回 `ErrNothingToRetry`。以 `aborted` 结束的也不算：那是你叫停的。

失败的回答没有删，也用不着删。`buildOpenAIRequest` 从第 5 章起就有这几行：

```go
		case AssistantMessage:
			if m.StopReason == StopReasonError || m.StopReason == StopReasonAborted {
				continue // an unfinished turn may hold a half-arrived tool call, which the endpoint rejects
			}
```

试验 2 删掉的就是第一个条件。不删的好处是会话文件不用改。第 8 章的会话文件只往后追加，每条记录挂在上一条下面；失败的回答已经写进去了，重试的回答挂在它下面，路径是 用户、出错、出错、回答，一条连贯的线。重开文件，`BuildContext` 得到的还是这四条，发请求时同样跳过两条出错的。`TestAgentSessionRetriesWithBackoff` 最后就是这样检查的。

![左边是 demo 第一段写进会话文件的五行，两条回答的 "stopReason":"error" 标成红色；右边是三次请求的 messages，和文件逐行对齐，每次都只带着 {"role":"user","content":"你好"}，出错的两条打了红叉写着跳过，铁头指着它们](diagram/file-and-requests.svg)

### 第 5 步：重试的设置和事件（`harness/retry.go`）

会话的设置多一组：

```go
type RetrySettings struct {
	MaxRetries int           // 0 turns automatic retry off
	BaseDelay  time.Duration // the first wait; each next one doubles
	MaxDelay   time.Duration // a wait longer than this ends the retries instead; 0 means no limit
	// Sleep waits d or until ctx is done. nil means a real timer. Demos and tests replace it.
	Sleep func(ctx context.Context, d time.Duration) error
}

// DefaultRetrySettings are pi's defaults.
var DefaultRetrySettings = RetrySettings{MaxRetries: 3, BaseDelay: 2 * time.Second, MaxDelay: 60 * time.Second}
```

最多 3 次，第一次等 2 秒，之后每次翻倍。`MaxDelay` 是 60 秒：算出来的等待要是超过它，就不等了，直接放弃。默认设置下最长只等 8 秒，碰不到它；把 `MaxRetries` 调到 6 以上才会：第 6 次要等 64 秒。`Sleep` 是等待的函数，`nil` 用真的计时器，demo 和测试换成自己的，demo 那行 `（等 2s）` 就是它印的。`SessionOptions` 多一个字段 `Retry RetrySettings`，`MaxRetries` 为 0 就是不重试，试验 1 就是这样。

两个事件，照第 11 章的样子，都只有大写的 `Type()`：

```go
type AutoRetryStartEvent struct {
	Attempt, MaxAttempts int
	Delay                time.Duration
	ErrorMessage         string
}
```

`AutoRetryEndEvent` 有 `Success`、`Attempt`、`FinalError` 三个字段。`harness/event.go` 的 `MarshalEvent` 多两支，把它们写成线上格式：`Delay` 写成 `delayMs`，用 `e.Delay.Milliseconds()` 换成毫秒；`finalError` 带 `omitempty`，成功时没有这个键，demo 第一段最后那行就是。

### 第 6 步：一次运行之后（`recoverFromFailure`）

重试放在哪儿？`Prompt` 的最后：

```go
	aborted := s.currentAbortSignal()
	if err := s.finishRun(s.agent.Prompt(ctx, ai.UserMessage{Text: text})); err != nil {
		return err
	}
	return s.recoverFromFailure(ctx, aborted)
```

`finishRun` 是第 9 章那个：运行结束后把新消息存进会话文件。存完了，`recoverFromFailure` 看对话的最后一条。`Continue` 的结尾一模一样。`aborted` 是什么，第 7 步说。

`recoverFromFailure` 是一个循环，每一圈先取最后一条消息，看属于哪种情况。可重试的失败：

```go
		case ai.IsRetryable(last) && attempt < s.retry.MaxRetries:
			delay := retryDelay(s.retry.BaseDelay, attempt+1)
			if s.retry.MaxDelay > 0 && delay > s.retry.MaxDelay {
				s.endRetries(attempt, last.ErrorMessage)
				return nil
			}
			attempt++
			s.emit(AutoRetryStartEvent{Attempt: attempt, MaxAttempts: s.retry.MaxRetries, Delay: delay, ErrorMessage: last.ErrorMessage})
			if !s.waitToRetry(ctx, delay) {
				s.emit(AutoRetryEndEvent{Success: false, Attempt: attempt, FinalError: retryCancelled})
				return nil
			}
```

算出等待，先发 `auto_retry_start`，再等。`retryDelay` 是一行：

```go
	return base << min(attempt-1, 30)
```

`time.Duration` 是一个整数，单位纳秒；`<<` 左移一位就是乘 2，第 `attempt` 次左移 `attempt-1` 位：2 秒、4 秒、8 秒。`min(…, 30)` 防止移得太多溢出，那么长的等待早就超过 `MaxDelay` 了。

等完了，在 `switch` 后面发起重试：

```go
		// A new run on the same path: saved like any other, and the failed answer before it is
		// left out of the request by the model layer.
		err := s.agent.Retry(ctx)
```

后面接着 `finishRun(err)`，重试的回答也存进文件。然后回到循环开头，再看最后一条。这回成功了：

```go
		case !failed:
			if attempt > 0 {
				// An aborted retry is the user stopping it, not a success.
				if last.StopReason == ai.StopReasonAborted {
					s.emit(AutoRetryEndEvent{Success: false, Attempt: attempt, FinalError: retryCancelled})
				} else {
					s.emit(AutoRetryEndEvent{Success: true, Attempt: attempt})
				}
			}
			return nil
```

重试过才发 `auto_retry_end`，一次没失败过就什么都不发。重试的请求写到一半被你中断，最后一条是 `aborted`，这不算成功，同样报 `retry cancelled`。剩下的情况走 `default`：不可重试的失败，或者次数用完，`endRetries` 在重试过的时候发一个失败的 `auto_retry_end`，`finalError` 是最后一条的错误，试验 1 第二次运行的那行。

`Prompt` 返回的 error 不管这些：重试成没成功都返回 nil，结果在对话的最后一条里。只有会话文件写不进去这种 harness 自己做不下去的事才返回 error。

### 第 7 步：等待能被打断（`waitToRetry`、`Abort`）

等待不能用 `time.Sleep`，它一睡就是一整段，谁也叫不醒。默认的 `sleepTimer` 同时等两样东西：

```go
func sleepTimer(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
```

计时器到点，或者 `ctx` 被取消，哪个先来算哪个。`waitToRetry` 调用它之前先看一眼 `ctx.Err()`：换上来的 `Sleep` 不一定理会 `ctx`，已经取消了就别再等。

谁来取消这个 `ctx`？调用 `Prompt` 的人可以取消自己传进来的 `ctx`。可还有 `Abort`。到第 11 章为止，`AgentSession.Abort` 只有一行，`s.agent.Abort()`，它取消的是 `Agent` 正在进行的运行。等待的时候，失败的那次运行已经结束了，`Agent` 闲着，`Abort` 什么都够不着。试一下，这是试验，把 `harness/agent_session.go` 的 `Abort` 改回只有那一行：

```diff
 func (s *AgentSession) Abort() {
-	s.abortMu.Lock()
-	close(s.abortSignal)
-	s.abortSignal = make(chan struct{})
-	s.abortMu.Unlock()
 	s.agent.Abort()
 }
```

跑在等待中调用 `Abort` 的那个测试，它的 `Sleep` 一直等到 `ctx` 被取消才返回：

```
go test ./harness -run 'TestAgentSessionAbortDuringBackoff/^Abort$' -v
```

```
=== RUN   TestAgentSessionAbortDuringBackoff
=== RUN   TestAgentSessionAbortDuringBackoff/Abort
    retry_test.go:318: Prompt did not return within 5 seconds of the stop
--- FAIL: TestAgentSessionAbortDuringBackoff (5.00s)
    --- FAIL: TestAgentSessionAbortDuringBackoff/Abort (5.00s)
FAIL
FAIL	afz/harness	5.480s
FAIL
```

`Abort` 调了，`Prompt` 5 秒后还没返回：等待根本没收到。改回去。试验 3 的 Ctrl+C 没受这个影响，因为交互模式按 Ctrl+C 时除了 `Abort`，还取消了这次运行的 `ctx`；可扩展、别的 goroutine 只能调 `Abort`。

所以会话自己留一个信号，由 `Abort` 发出：

```go
func (s *AgentSession) Abort() {
	s.abortMu.Lock()
	close(s.abortSignal)
	s.abortSignal = make(chan struct{})
	s.abortMu.Unlock()
	s.agent.Abort()
}
```

`abortSignal` 是一个通道（channel），`Abort` 把它关掉，再换上一个新的。Go 里关掉一个通道，所有正在等它的地方都会同时收到，之后再等它也立刻返回，所以关一次就通知到每一个等的人。换新的，是为了下一次 `Abort` 还有东西可关。

`recoverFromFailure` 一开头把这个信号接到自己的 `ctx` 上：

```go
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// An Abort that already came cancels now, not whenever the goroutine below gets to run.
	select {
	case <-aborted:
		cancel()
	default:
	}
	go func() {
		select {
		case <-aborted:
			cancel()
		case <-ctx.Done():
		}
	}()
```

派生一个 `ctx`，等待、压缩、重试的运行都用它。后面的 goroutine 等着 `aborted` 被关，一关就取消；`recoverFromFailure` 返回时 `defer cancel()` 让它也结束。前面那个带 `default` 的 `select` 是不等待的检查：已经关了就马上取消，没关就走 `default` 过去。注释说了为什么要先查一次：`Abort` 可能已经来过了，不能指望 goroutine 及时跑起来。

`aborted` 是 `Prompt` 在运行开始之前取的。为什么不在等待开始时再取？失败的运行正在收尾时你按下 `Abort`：`Agent` 的运行快结束了，够不着；它关掉的是当时那个通道，又换上了新的。要是等待开始时才取，取到的是新的、没关的那个，这次 `Abort` 就丢了。运行之前取，这个空档就没了。反过来，运行开始之前、会话闲着时调的 `Abort` 不算数，它关的是更早的通道。测试 `Abort before the wait` 和 `Abort while idle` 分别检查这两种情况。

### 第 8 步：等待期间，另一次运行插了进来

等待的那几秒里 `Agent` 是闲着的，所以别的 goroutine 可以调 `Prompt`，开始一次新的运行，甚至跑完。交互模式里不会这样，它把等待当成运行的一部分，那时敲的一行是插话；可直接用 `AgentSession` 的程序可能会。一个具体的过程：

1. `Prompt("第一问")` 收到 503，开始等 2 秒。
2. 等的时候，另一个 goroutine 调 `Prompt("第二问")`。它也许还在运行，也许已经答上了，也许也收到 503、自己等过一次、重试成功了。
3. 第一问醒来，调 `Agent.Retry`。

第三步会怎样？第二问还在运行，`Retry` 返回 `ErrBusy`；第二问已经结束，对话的最后一条是它的回答，`Retry` 返回 `ErrNothingToRetry`。要是第二问正好也在等待，最后一条是它的 503，第一问会把别人的失败再重试一遍。试一下，这是试验，把 `harness/retry.go` 里重试之前的那个检查删掉：

```diff
-		if s.moved(here) {
-			s.endRetries(attempt, retryPreempted)
-			return nil
-		}
 		// A new run on the same path: saved like any other, and the failed answer before it is
```

跑三个模拟这件事的测试：

```
go test ./harness -run 'TestAgentSessionPrompt.*Preempts'
```

```
--- FAIL: TestAgentSessionPromptFinishedDuringTheWaitPreemptsTheRetry (0.00s)
    --- FAIL: TestAgentSessionPromptFinishedDuringTheWaitPreemptsTheRetry/second_run_answers (0.00s)
        retry_test.go:571: the first Prompt returned nothing to retry: the last message is not a failed assistant message, want nil: its retry gave up
    --- FAIL: TestAgentSessionPromptFinishedDuringTheWaitPreemptsTheRetry/second_run_fails_and_retries_itself (0.00s)
        retry_test.go:571: the first Prompt returned nothing to retry: the last message is not a failed assistant message, want nil: its retry gave up
FAIL
FAIL	afz/harness	0.464s
FAIL
```

两个子测试里，第二问都在第一问的等待里跑完了，一个直接答上，一个失败后自己重试成功。第一问醒来去重试，`Retry` 说没有可重试的，这个错误一路返回给调用 `Prompt("第一问")` 的人。可没有什么出了错：第一问的那次失败，已经被后来的对话盖过去了。改回去。

所以每一圈开始时记下当时的位置：

```go
		here := position{leaf: s.session.LeafID(), messages: len(messages)}
```

会话树的叶子（第 8 章，最后存下的那条记录）和对话的长度。别的运行存下任何一条消息，叶子都会挪；存文件失败时叶子不挪，但对话会变长。重试之前检查：

```go
		if s.moved(here) {
			s.endRetries(attempt, retryPreempted)
			return nil
		}
```

`moved` 在有运行正在进行、叶子挪了、或者对话长度变了时为真。这时放弃，发 `auto_retry_end`，`finalError` 是 `retry cancelled: another run started`，让新的那次运行自己处理自己的事。检查完到 `Retry` 拿到锁之间恰好有运行开始，`Retry` 返回 `ErrBusy`，也一样放弃。再跑一次：

```
ok  	afz/harness	0.418s
```

三个测试都通过了。删掉检查时没失败的两个：一个是第二问在第一问醒来时还在运行，靠的是 `ErrBusy` 那条路；另一个是同样的事发生在溢出的压缩期间，那里另有一处检查，下一步说。

### 第 9 步：溢出时压缩一次（`compactForOverflow`）

`recoverFromFailure` 里溢出的那一支：

```go
		case ai.IsContextOverflow(last):
			// A second overflow right after compacting means the newest turn alone is too big.
			if compacted {
				s.endRetries(attempt, last.ErrorMessage)
				return nil
			}
			compacted = true
```

`compacted` 是这次 `Prompt` 里的一个局部变量，压缩过一次就不再压缩，试验 5 的第一次运行停在这里。下一次 `Prompt` 又是新的一次机会：对话又长了一轮，再压缩是有东西可摘要的。往下调用 `compactForOverflow`：

```go
func (s *AgentSession) compactForOverflow(ctx context.Context, here position) overflowOutcome {
	if s.compaction.ContextWindow <= 0 {
		return overflowNotCompacted
	}
	_, err := s.compact(ctx, "", CompactionOverflow)
	switch {
	case err == nil:
		return overflowCompacted
	case s.moved(here) || errors.Is(err, agent.ErrBusy):
		return overflowPreempted
	case ctx.Err() == nil && !errors.Is(err, ErrNothingToCompact) && !errors.Is(err, ErrCompactionNotSmaller):
		s.emit(CompactionFailedEvent{Error: err.Error()})
	}
	return overflowNotCompacted
}
```

`ContextWindow` 为 0 是关掉了自动压缩，那就不压缩。压缩调用的是第 11 章的 `compact`，原因换成 `CompactionOverflow`，`compaction_end` 里的 `reason` 就是 `overflow`。结果有三种：压缩成了，回去重试；写摘要的时候别的运行插了进来，和第 8 步一样放弃；其余都是没压缩，溢出的回答留着。

没压缩的里面，只有真正的失败才发 `compaction_failed`，比如写摘要的请求出错了。三种不算失败：你按了 Ctrl+C（`ctx.Err()` 不为 nil）；没有可摘要的；摘要比它替换的还长。最后一种是第 11 章的 `compact` 写完摘要后检查的：

```go
	// Recording it would only make the context larger, and the next check would compact again.
	tokensAfter := plan.tokensAfter(summary, s.promptTokens)
	if tokensAfter >= plan.tokensBefore {
		return CompactionResult{}, ErrCompactionNotSmaller
	}
```

试验 5 的第二次运行停在这里：压缩不会让对话变小，就不记录，对话原样，也就不值得再发一遍。

压缩成功后，`recoverFromFailure` 重新记一次位置，因为压缩自己就挪了叶子、换掉了对话。然后走到和普通重试同一段代码，`Agent.Retry`。溢出的重试不等待，也不发 `auto_retry_start`：等待解决不了溢出，有用的是压缩，屏幕上已经有 `compaction_end` 了。

### 第 10 步：三种模式和 `afz`

交互模式（`modes/interactive.go`）显示事件的 `switch` 多两支：

```go
	case harness.AutoRetryStartEvent:
		first, _, _ := strings.Cut(e.ErrorMessage, "\n")
		d.line(fmt.Sprintf("[重试] 第 %d/%d 次，%g 秒后再试：%s", e.Attempt, e.MaxAttempts, e.Delay.Seconds(), first))
	case harness.AutoRetryEndEvent:
		// A success needs no line: the answer that follows says it.
		if !e.Success {
			d.line("[重试失败] " + e.FinalError)
		}
```

错误只印第一行，有的接口回一整页 HTML。`%g` 把 2 秒印成 `2`，不印成 `2.000000`。压缩的那一支按原因分开：`threshold` 还是第 11 章的「上下文快满了」，`overflow` 印 `(上下文超出了窗口，已压缩后重试：A → B tokens)`。Ctrl+C 不用改：等待发生在 `Prompt` 里面，交互模式眼里运行还没结束，Ctrl+C 照常走 `abort`，试验 3 看到了。

print 模式（`modes/print.go`）把 `auto_retry_start` 写到标准错误：

```go
		case harness.AutoRetryStartEvent:
			fmt.Fprintf(errOut, "retrying in %s (attempt %d/%d): %s\n", e.Delay, e.Attempt, e.MaxAttempts, e.ErrorMessage)
```

`%s` 印 `time.Duration` 就是 `2s` 这样的写法。标准输出里仍然只有回答；退出码看最后一条助手消息，试验 6 三次都失败，所以是 1。JSON 模式不用改，它本来就用 `harness.MarshalEvent` 写每个事件。

`afz`（`cmd/afz/main.go`）用默认的重试设置，`Retry: harness.DefaultRetrySettings`，再读 `AFZ_MAX_TOKENS`。它和第 11 章的 `AFZ_CONTEXT_WINDOW` 规则一样，所以两个共用一个函数：

```go
func positiveInt(getenv func(string) string, name string) (int, error) {
	value := getenv(name)
	if value == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", name, value)
	}
	return n, nil
}
```

没设返回 0，`MaxTokens` 为 0 就不带 `max_tokens`；不是正整数就是试验 6 最后那句报错。`afz` 连真实模型的部分没有实际跑过；`cmd/afz/main_test.go` 用假的接口检查了 `AFZ_MAX_TOKENS=abc` 退出码是 1，`AFZ_MAX_TOKENS=512` 时请求里带着 `"max_tokens":512`。

全部改回去以后，跑一遍全部测试：

```
go test -race ./...
```

```
ok  	afz/agent	3.168s
ok  	afz/ai	2.192s
ok  	afz/cmd/afz	3.600s
?   	afz/demo	[no test files]
ok  	afz/env	18.036s
ok  	afz/extensions/hello	4.223s
ok  	afz/extensions/permissiongate	3.971s
ok  	afz/extensions/protectedpaths	2.723s
ok  	afz/harness	15.722s
ok  	afz/modes	10.502s
ok  	afz/replay	4.560s
ok  	afz/schema	4.625s
ok  	afz/tools	11.487s
```

这是没有 `debian:bookworm-slim` 镜像时的结果，`env` 里的 Docker 测试跳过了。耗时每次不一样。

## 旁白

主线走完了。下面两段是路上绕开的东西，跳过去不影响后面的章节。

### 旁白 1：重试不会把工具再执行一遍

一次运行里模型可能先读了三个文件，第四次请求才收到 503。重试时这三个 `read` 会再执行吗？不会。`Agent.Retry` 从对话的现状接着跑：三次调用和它们的结果都已经在对话里，请求里照样带着，只有最后那条出错的回答被跳过。模型看到的是「三个文件都读完了」，接着往下写。重新执行的只有那一次模型请求。

### 旁白 2：按文字匹配有多粗

第 1 步的表是子串匹配，`timeout` 和 `eof` 这样的短词撒的网很宽。比如一条假设的报错 `openai: HTTP 400: {"error":{"message":"Invalid value for 'timeout': must be a number"}}`，是参数写错了，原样再发只会再错；可它的正文里有 `timeout`，我们在副本里试过，`IsRetryable` 返回 true，会白等 14 秒。表写得宽是有意的：网络错误的说法很多，漏掉一种就少一次本该成功的重试，多试一种只是多等几秒。错判的代价是时间，不是错误的结果。

## 对照 pi

重试对照的是 pi 的 [`agent-session.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3936) 和 [`retry.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/retry.ts#L315)，溢出对照 [`overflow.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/overflow.ts#L144)，截断对照 [`agent-loop.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L488)。下面每一条都对着 `v1.7.0` 的源码。

**判断规则同样是文字匹配，不看状态码字段。** [`isRetryableAssistantError`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/retry.ts#L315) 只看[以 `error` 结束、带着 `errorMessage` 的回答](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/retry.ts#L316)，先用不可重试的模式排除，再用可重试的模式判断。两组模式都[拼成一个不分大小写的正则](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/retry.ts#L4)。状态码也是文字里的一段：[`429|500|502|503|504|520|524|525` 前后不能紧挨字母或数字](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/retry.ts#L54)，注释说是为了不把请求编号、字节数里的数字当成状态码；我们要求前面是 `http `，也是这个用意。pi 的两张表比我们长得多：[不可重试的](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/retry.ts#L7)有 [`insufficient_quota`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/retry.ts#L20)、[`billing`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/retry.ts#L23) 和各家订阅额度的说法，注释说它们[几小时后才重置，不是几秒](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/retry.ts#L26)；[可重试的](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/retry.ts#L37)从过载、限流、网络错误到各家「请重试」的原话都有。溢出在这之前就排除了：[`_isRetryableError`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3883) 先问[是不是上下文溢出，是就交给压缩](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3885)。

**默认 3 次，2、4、8 秒，没有随机抖动。** [`settings.md`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/settings.md#L131) 的默认值是开、[最多 3 次](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/settings.md#L132)、[首次 2000 毫秒](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/settings.md#L133)、[上限 60000 毫秒](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/settings.md#L134)。等待由 [`retryDelayMs`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/retry.ts#L191) 算，[`policy.baseDelayMs * 2 ** Math.max(0, attempt - 1)`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/retry.ts#L192)，没有随机数，虽然字段的注释写着[「抖动之前」](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/retry.ts#L183)。上限的用法不同：pi [取等待和上限中较小的那个](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/retry.ts#L194)，等 60 秒照样重试；我们超过上限就放弃。默认 3 次时两边都碰不到上限。次数的算法相同：[第几次超过 `maxRetries` 就不再重试](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3944)，`auto_retry_start` 里的 [`maxAttempts` 就是 `maxRetries`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3955)。

**这一层不读 `Retry-After`。** agent 层的等待[只由设置和次数算出](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3950)。读响应头 `retry-after-ms` 和 `retry-after` 的是另一层，模型客户端自己的重试 [`getRetryDelayMs`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/provider-retry.ts#L61)，服务器要求的等待[超过上限就直接报错](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/provider-retry.ts#L53)，没有这个头时[最多 8 秒，再乘一个随机的系数](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/provider-retry.ts#L75)，抖动在这里。可这一层[默认 0 次](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/settings.md#L136)，文档建议保持 0，理由是[客户端层的重试会拖住 pi，让它没法自己处理额度和用量的报错](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/settings.md#L139)。我们只有 agent 层这一层，第 2 章的客户端也不保留响应头，错误文字里只有状态码和正文。

**事件的字段一样。** 两个事件的类型定义是 [`auto_retry_start`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L235) 和 [`auto_retry_end`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L236)，字段名和我们的线上格式逐个对得上。成功的 `auto_retry_end` 在[下一条不是 `error` 的回答到来时发](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1248)；用完次数时[带上最后的错误](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2083)；取消时 `finalError` 是 [`Retry cancelled`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3928)，我们是小写的 `retry cancelled`。pi 的交互模式等待时[按 Esc 取消重试](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L3968)，只在失败时[印一行错误](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L3987)，成功时什么都不印，和我们一样。

**等待用自己的取消信号，`abort` 也会触发它。** [`_prepareRetry`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3936) 为每次等待[新建一个 `AbortController`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3964)，带着它的信号去睡；[被打断就发取消的 `auto_retry_end`，不再重试](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3967)。[`abortRetry`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3981) 触发这个信号，会话的 [`abort` 也会调用它](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2620)，然后才中止 `Agent`。这和我们的 `abortSignal` 是一回事：等待的时候 `Agent` 没在运行，得由会话自己去叫醒。重试也同样在低层的运行结束之后发起：pi 在 [`agent.prompt` 返回后的循环里](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1984)，`_handlePostAgentRun` 说要重试，就[调用 `agent.continue()`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1988)，每次重试是一次新的低层运行。

**失败的回答都留在历史里，pi 另外记一笔「从上下文里去掉」。** pi 的请求转换和我们的模型层一样，[跳过以 `error` 或 `aborted` 结束的助手消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/transform-messages.ts#L216)（第 5 章说过）。重试时它还做了一件事：等待之前调用 [`_omitRecoveryAttempt`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1313)，注释是[失败的这次留在原始历史里，但持久地从给模型看的那份里去掉](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3960)。做法是给这条回答和紧随其后、属于它的工具结果各[追加一条 `context_edit` 记录](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1336)，注释说一条落了单的工具结果[会让下一次请求失败](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1311)。去掉之后对话的最后一条不再是助手消息，pi 才能用 `continue` 重试，我们则需要 `Retry`。文档也说，原始历史、导出和计费总数里[仍然看得到被去掉的那次](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/compaction.md#L98)。我们只靠模型层跳过：我们重试的失败回答不带工具结果，用不着另记。

**截断时一个都不执行，那句话逐字相同。** pi 的循环在[回答以 `length` 结束时，把所有工具调用交给 `failToolCallsFromTruncatedMessage`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L273)，注释是：被截断的回答里每个调用都可能带着截断的参数，全部判失败，不去执行可能坏掉的调用。函数的说明给了原因：流式到达的参数最后由[一个尽力补全的 JSON 解析器收尾](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L483)，截断的回答可能产生能解析、能通过校验、内容却不完整的参数，试验 4 第二次运行模拟的就是这种。结果的文字[就是我们用的那句](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L503)，之后[循环照常继续](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L512)，让模型重发。

**溢出的识别更多，还有「静默溢出」。** [`OVERFLOW_PATTERNS`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/overflow.ts#L39) 有二十多条，文件开头的注释[逐家列出了原话](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/overflow.ts#L11)。还有一张[排除表](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/overflow.ts#L82)：带 `rate limit`、`too many requests` 的不算溢出，注释举的例子是一条限流报错里恰好有 `Too many tokens`。我们反过来，溢出优先。除了报错，[`isContextOverflow`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/overflow.ts#L144) 还认两种不报错的：回答正常结束，[用量却超过了窗口](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/overflow.ts#L159)，这是静默溢出；回答以 `length` 结束、[一个 token 都没输出、输入占满了窗口](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/overflow.ts#L167)，注释说这是服务器把过长的输入截到窗口那么大，没地方写回答了。静默溢出的回答是完整的，pi [只压缩，不重试](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3185)。另外，以 `length` 结束而输出[没达到本来的上限](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/overflow.ts#L186)，文档也算作[可以压缩一次再重试的情况](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/compaction.md#L39)。我们只认报错。

**压缩重试只给一次机会。** pi 用一个标志 [`_overflowRecoveryAttempted`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L439)：第一次溢出时[置上，去掉失败的回答，压缩，成功就重试](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3212)；标志已经置上又溢出，就发一个 `compaction_end`，带着 [`Context overflow recovery failed after one compact-and-retry attempt. Try reducing context or switching to a larger-context model.`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3191)，不再处理。标志在[一条用户消息开始时](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1188)，或者[一条不是 `error`、`length` 的回答到来时](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1242)清掉。我们的 `compacted` 每次 `Prompt` 从头算，第二次溢出时不发额外的事件，只留着那条出错的回答。文档还写了压缩失败或被取消时的做法：[去掉失败回答的记录保留，不追加压缩记录，也不重试](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/compaction.md#L98)。

## 你现在手里有什么

回到开头：失败了，让程序自己再发一次行不行？要看是哪种失败。限流、服务端出错、网络断了，等一等再发，等待一次比一次长，随时能叫停；额度用完、请求太大，不发；上下文溢出，先压缩一次，压缩帮不上就不发。失败的回答留在文件里，模型看不到它。回答写到一半撞上输出上限，里面的工具调用一个都不执行，模型拿到原因自己重发。

具体到代码，你手里有：

- `ai.IsRetryable`、`ai.IsContextOverflow`：按错误文字给失败分类，不可重试和溢出优先。
- `ai.OpenAIConfig.MaxTokens` 和 `afz` 的 `AFZ_MAX_TOKENS`：一次回答的输出上限，0 就不带。
- 循环拒绝以 `length` 结束的回答里的全部工具调用，每个一条逐字是 pi 原话的出错结果。
- `agent.Agent.Retry`：对话不动，再跑一次；不是以失败结束时返回 `ErrNothingToRetry`。
- `harness.RetrySettings`、`DefaultRetrySettings`（3 次，2、4、8 秒，超过 60 秒放弃），事件 `auto_retry_start`、`auto_retry_end`。
- `Prompt` 和 `Continue` 结束后的恢复：可重试的等待再试，溢出压缩一次再试；`Abort` 和 `ctx` 都能停下等待；等待期间别的运行插进来，就让给它。
- 交互模式的 `[重试]`、`[重试失败]` 和溢出压缩的一行，print 模式标准错误上的 `retrying in …`。

到这里，出了错的请求自己会恢复。下一章让 agent 按需加载能力：把一套做法写成技能文件，用到时再读进来；常用的提示词写成模板，一个命令就能展开。

## 这一章的文件

```changes
M agent/agent.go
M agent/agent_test.go
M agent/loop.go
M agent/loop_test.go
A ai/errors.go
A ai/errors_test.go
M ai/openai.go
M ai/openai_test.go
M cmd/afz/main.go
M cmd/afz/main_test.go
M demo/main.go
M harness/agent_session.go
M harness/compaction.go
M harness/event.go
M harness/event_test.go
A harness/retry.go
A harness/retry_test.go
M modes/interactive.go
M modes/interactive_test.go
M modes/json_test.go
M modes/print.go
M modes/print_test.go
```

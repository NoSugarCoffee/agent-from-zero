# 第 11 章 上下文压缩：对话装不下的时候

聊得越久，模型记得越多吗？它其实什么都不记。第 4 章的循环每次请求都把整段对话从头发一遍，模型靠这一遍才知道前面说过什么。而一次请求能装的长度有上限，叫上下文窗口（context window），按 token 计。编程助手读一个文件，整个文件就进了对话，聊上一下午，窗口迟早会满。满了，接口就拒绝这次请求，比如 OpenAI 回的是 `Your input exceeds the context window of this model`，出处在最后的对照 pi 里。

![左边一摞快顶到天的纸条，右边墙上只有一道窄窄的投信口，小小的铁头把一张写着 \<summary\> 的卡片塞进去，脚边还有两张纸条等着跟进去](illustration/01-through-the-slot.png)

这一章让会话在快满的时候自己腾地方：估算现在有多满，把较早的对话交给模型写成一份摘要，以后的请求用摘要代替那一段。会话文件里多写一条压缩记录，原来的记录一条不删。做完，你手里有会话的 `Compact` 方法、交互模式的 `/compact` 命令，以及每次开始运行前的自动压缩。代码已经写好了，先跑起来：

```
cd chapters/11-compaction
go run ./demo
```

```demo
== 估算 ==
三轮对话后有 10 条消息，估算 458 tokens：
  最后一条助手消息报告的用量：输入 452 + 输出 6 = 458
  它之后没有消息，估算部分是 0
再加一句「把这两天的安排写成一张待办清单，每一项后面注明是哪天的。」：估算 465 tokens
  用量 458 + 这句话 28 个字符 / 4 向上取整 = 7

== 压缩 ==
压缩前模型收到的消息：
  1 user: a.txt 里写了什么？
  2 assistant: [read {"path":"a.txt"}]
  3 toolResult: 周一：登录页改成新设计。
  4 assistant: a.txt 是周一的安排：登录页改成新设计，一共十二项，从单栏布局、新样式、错误提示的位置、验证码到深色模式，最后请设计师走查。
  5 user: b.txt 呢？
  6 assistant: [read {"path":"b.txt"}]
  7 toolResult: 周二：登录接口加限流。
  8 assistant: b.txt 是周二的安排：登录接口加限流，按账号每分钟 5 次、按 IP 每分钟 20 次，超了返回 429，计数放 Redis，阈值进配置，还要加监控、日志和上线前压测。
  9 user: 两个文件合起来说了什么？
  10 assistant: 两件事都和登录有关：周一改页面，周二给接口限流。
Compact：458 → 295 tokens。会话文件新增的一行：
{"type":"compaction","id":"11","parentId":"10","summary":"## Goal\n弄清 a.txt 和 b.txt 里的安排。\n## Progress\n读了两个文件：周一改登录页，周二给接口限流。\n## Key Decisions\n无。\n## Next Steps\n回答用户的下一个问题。","firstKeptEntryId":"9","tokensBefore":458}
压缩后模型收到的消息：
  1 user: The conversation history before this point was compacted into the following summary:
  2 user: 两个文件合起来说了什么？
  3 assistant: 两件事都和登录有关：周一改页面，周二给接口限流。

== 窗口快满时自动压缩 ==
（窗口 180 tokens，给回答留 20：估算超过 160 时，下一句发出之前先压缩）
> 周一做什么？
[回答] 周一：登录页改成新设计。…（上下文估算 156 tokens）
> 周二呢？
[回答] 周二给登录接口加限流，细节在 b.txt 里。（上下文估算 163 tokens）
> 先做哪个？
[事件] {"type":"compaction_end","tokensBefore":163,"tokensAfter":125,"reason":"threshold"}
[回答] 先改页面再加限流：限流的倒计时要显示在新页面上。（上下文估算 133 tokens）
1 user: 周一做什么？
2 assistant: 周一：登录页改成新设计。 1. 表单换成单栏布局，输入框和按…
3 user: 周二呢？
4 assistant: 周二给登录接口加限流，细节在 b.txt 里。
5 compaction: ## Goal 排周一、周二的工作。 ## Progress…
6 user: 先做哪个？
7 assistant: 先改页面再加限流：限流的倒计时要显示在新页面上。 ←
```

## 一起读这三段

demo 在临时目录里放了两个文件：`a.txt` 是周一的十二项安排，`b.txt` 是周二的十二项。模型是第 1 章的假模型，台词写死，它报告的用量也是按字数算出来的，下面会说它怎么数，所以这些数字都能对着算出来。

还有一处安排要先说。系统提示词里写着工作目录（第 6 章），临时目录的路径每台机器不一样，长度一变，提示词的 token 数就变，后面所有数字都跟着变。所以 demo 告诉模型的工作目录是 `/work`，和第 10 章一样。假模型只用 `a.txt` 这样的相对路径，文件照样在真实的临时目录里读到。

### 估算

第一段先聊三轮：读 `a.txt` 再回答，读 `b.txt` 再回答，最后总结一句。10 条消息，估算 458 个 token。

token 是模型数文字的单位，一个 token 大约是一个英文单词的一部分。我们没有分词器，怎么知道 458？其实是模型告诉我们的。每次回答都带着用量（usage）：这次请求输入了多少 token，回答输出了多少。最后那次请求输入 452，回答输出 6，加起来 458，正好是「把这 10 条消息再发一次」的大小。真接口的用量由它的分词器数出来；假模型的用量按字符数除以 4 算，所以这里的 6 是那句 24 个字的回答除以 4。它数输入时只数系统提示词和各条消息的文字，两次 `read` 调用不算：系统提示词 231，加上 10 条消息按字数估的 237，是 468，比 458 多出的 10 就是那两次调用。

再加一句话，模型还没见过它，没有用量可用，只能估：28 个字符除以 4，向上取整是 7，总共 465。也就是说，估算 = 最后一次的用量 + 它后面每条消息的字符数 / 4。

### 压缩

第二段换一个会话，同样聊三轮，然后调用 `Compact`。压缩前模型收到 10 条消息，压缩后只剩 3 条。

后两条是最后一轮的原文：问「两个文件合起来说了什么」和它的回答。demo 给这个会话的设置是 `KeepRecentTokens: 1`，意思是至少原样留下最近 1 个 token 的消息；切分点只落在用户消息上，所以留下的是整整最后一轮。第 1 到 8 条被模型写成了一份摘要，就是会话文件新增那一行里的 `summary`：四个小节 `## Goal`、`## Progress`、`## Key Decisions`、`## Next Steps`。

摘要放在哪？压缩后的第 1 条，一条用户消息，第一行是 `The conversation history before this point was compacted into the following summary:`，后面跟着用 `<summary>` 包起来的摘要，demo 只印了第一行。

会话文件那一行是压缩记录（compaction entry）。它和消息记录一样有 `id` 和 `parentId`，挂在第 10 条下面。`firstKeptEntryId` 是 9：从记录 9 起原样保留。`tokensBefore` 是压缩前的 458。第 1 到 10 条记录都还在文件里，只是以后发给模型的不再是它们。

![左边是压缩后的会话文件：会话头、十条消息记录和压缩记录 11，1 到 8 是灰的，写进了摘要但还在文件里；右边是模型收到的三条消息，分别来自记录 11 的摘要、记录 9 和记录 10；红色是压缩记录的 firstKeptEntryId "9" 和它指回记录 9 的箭头，铁头指着压缩记录](diagram/file-and-context.svg)

`458 → 295`，省下了 163。295 里有 231 是系统提示词：它每次都发，压缩省不掉它。剩下 64 是摘要和最后一轮。试验 5 细看这两个数为什么这样算。

### 窗口快满时自动压缩

第三段是一个小窗口，第一行把设置印出来了：`ContextWindow` 180，`ReserveTokens` 20。估算超过 180 − 20 = 160，会话就在发出下一句话前先压缩。留出的 20 是给回答的地方。这个会话没给工具，系统提示词只有 70 个 token。

第一句的回答是周一那十二项，估算 156，还差一点；第二句只回答了一句话，估算 163，超过了 160。于是第三句「先做哪个？」发出去前，订阅者先收到一个事件 `compaction_end`：压缩前 163，压缩后 125，原因 `threshold`（到了阈值）。然后才是第三句的回答。

回答之后的估算是 133，这回是假模型报告的真实用量。对一下：压缩后 125，加上「先做哪个？」2 个 token，再加回答 6 个，正好 133。压缩后的估算和模型随后数出来的对上了。133 也低于 160，要是还有第四句，它发出去前不用再压缩。

最后是会话树（第 8 章的 `RenderTree`）。记录 5 是压缩记录，挂在 4 和 6 之间，前面四条都还在树上。树上看不出哪些原样留下了；按 `KeepRecentTokens: 1`，留下的是最后一轮，记录 3 和 4，所以第三句发出去时，模型看到的是摘要、记录 3 和 4、再加第三句。被摘要掉的是周一那条长回答，所以省得多。

## 动手试九次

试验 1 到 6 和试验 8 改代码再运行，每做完一个就用 `git checkout` 把改过的文件改回原样，再做下一个。试验 7 和 9 不改代码。

### 试验 1：留多一点，留少一点

`KeepRecentTokens` 决定切在哪。`demo/main.go` 第二段的设置是：

```go
	keepLastTurn := harness.CompactionSettings{ContextWindow: 0, ReserveTokens: 0, KeepRecentTokens: 1}
```

把 1 改成 100，第二段的后半变成：

```
Compact：458 → 415 tokens。会话文件新增的一行：
{"type":"compaction","id":"11","parentId":"10","summary":"## Goal\n弄清 a.txt 和 b.txt 里的安排。\n## Progress\n读了两个文件：周一改登录页，周二给接口限流。\n## Key Decisions\n无。\n## Next Steps\n回答用户的下一个问题。","firstKeptEntryId":"5","tokensBefore":458}
压缩后模型收到的消息：
  1 user: The conversation history before this point was compacted into the following summary:
  2 user: b.txt 呢？
  3 assistant: [read {"path":"b.txt"}]
  4 toolResult: 周二：登录接口加限流。
  5 assistant: b.txt 是周二的安排：登录接口加限流，按账号每分钟 5 次、按 IP 每分钟 20 次，超了返回 429，计数放 Redis，阈值进配置，还要加监控、日志和上线前压测。
  6 user: 两个文件合起来说了什么？
  7 assistant: 两件事都和登录有关：周一改页面，周二给接口限流。
```

`firstKeptEntryId` 从 9 挪到了 5，留下了后两轮。切分从最新的消息往回，按字符数估每条有多大：最后一轮是 3 + 6 = 9 个 token，不够 100；再往回，记录 8 的回答 22 个，累计 31；记录 7 是 `b.txt` 的内容，91 个，累计 122，过了 100，可它是工具结果，不能切；再往回两条，到用户消息「b.txt 呢？」，累计 129，切在这里。

再改成 200：

```
nothing to compact: no earlier turn to summarize while keeping the required recent context
exit status 1
```

这 10 条消息按字符数估一共 237 个 token，要留 200，只有从第一条用户消息开始保留才够 200 个 token，这样就没有更早的一轮可以写进摘要，`Compact` 返回 `ErrNothingToCompact`，demo 把它当错误退出了。`exit status 1` 是 `go run` 打印的退出码。默认值是 20000：留下最近两万个 token 的原文，再往前的才写进摘要。改回去。

### 试验 2：切在工具结果上

为什么非得切在用户消息上？我们放开这条规则看看。`harness/compaction.go` 的 `FindCutPoint` 里：

```diff
-		if _, isUser := entries[i].Message.(ai.UserMessage); isUser && kept >= keepRecentTokens {
+		if kept >= keepRecentTokens {
```

再把试验 1 的 100 也改上，运行：

```
Compact：458 → 408 tokens。会话文件新增的一行：
{"type":"compaction","id":"11","parentId":"10","summary":"## Goal\n弄清 a.txt 和 b.txt 里的安排。\n## Progress\n读了两个文件：周一改登录页，周二给接口限流。\n## Key Decisions\n无。\n## Next Steps\n回答用户的下一个问题。","firstKeptEntryId":"7","tokensBefore":458}
压缩后模型收到的消息：
  1 user: The conversation history before this point was compacted into the following summary:
  2 toolResult: 周二：登录接口加限流。
  3 assistant: b.txt 是周二的安排：登录接口加限流，按账号每分钟 5 次、按 IP 每分钟 20 次，超了返回 429，计数放 Redis，阈值进配置，还要加监控、日志和上线前压测。
  4 user: 两个文件合起来说了什么？
  5 assistant: 两件事都和登录有关：周一改页面，周二给接口限流。
```

切在了记录 7，那条工具结果。摘要后面紧跟着 `toolResult`，可调用它的那条 `[read {"path":"b.txt"}]` 被摘要掉了。第 2 章把工具结果翻译成 OpenAI 的 `role` 为 `tool` 的消息，靠 `tool_call_id` 对上前面助手消息里的 `tool_calls`；现在前面没有这个调用，接口会拒绝这个请求。第 5 章和第 8 章碰到过反过来的情况，有调用没结果，同样被拒。

![桌上一排纸条：\[read\] 和 toolResult 用回形针别在一起，后面是 assistant；铁头侧身站在 assistant 后面，把张开的剪刀伸到红色虚线上，右边是 user 和 assistant](illustration/02-cut-before-user.png)

假模型不检查这条规则，所以 demo 照样跑完了，这正是它危险的地方：离线测试看不出来，接上真模型，压缩后的每一次请求都会失败。测试会抓住它：

```
go test ./harness -run TestFindCutPointNeverSplitsAToolCall
```

```
--- FAIL: TestFindCutPointNeverSplitsAToolCall (0.00s)
    compaction_test.go:71: keep 0: cut at entry 8, a assistant message, want a user message
    compaction_test.go:71: keep 5: cut at entry 7, a toolResult message, want a user message
    compaction_test.go:71: keep 10: cut at entry 7, a toolResult message, want a user message
```

后面还有几十行同样的报告。这个测试拿两轮「读文件再回答」，`keepRecentTokens` 从 0 试到 400，每个切分点都必须是用户消息，保留段里每个工具结果都要有它的调用。切在助手消息上（`keep 0` 那行）不会拆开调用和结果，但会把一轮拦腰切断，这一章也不做。把两个文件都改回去。

### 试验 3：重开文件，再弄坏它

压缩记录写进了文件，那重新打开文件，得到的还是压缩后的对话吗？在 `demo/main.go` 第二段最后的 `printRequest(s.Messages())` 下面加几行，再在 import 里加上 `"bytes"`：

```go
	reopened, err := harness.OpenSession(path)
	if err != nil {
		return err
	}
	fmt.Println("重新打开会话文件：")
	printRequest(reopened.BuildContext())
	broken := bytes.Replace(after, []byte(`"firstKeptEntryId":"9",`), nil, 1)
	if err := os.WriteFile(path, broken, 0o644); err != nil {
		return err
	}
	_, err = harness.OpenSession(path)
	fmt.Println("删掉 firstKeptEntryId 再打开：", strings.ReplaceAll(err.Error(), dir, "<临时目录>"))
```

前半段重开文件，打印 `BuildContext` 给出的对话；后半段从文件里删掉 `"firstKeptEntryId":"9",` 这个字段，再打开一次。最后一行把临时目录的真实路径换成 `<临时目录>`。第二段多出这几行：

```
重新打开会话文件：
  1 user: The conversation history before this point was compacted into the following summary:
  2 user: 两个文件合起来说了什么？
  3 assistant: 两件事都和登录有关：周一改页面，周二给接口限流。
删掉 firstKeptEntryId 再打开： harness: session file <临时目录>/session.jsonl: line 12: compaction 11 names firstKeptEntryId "", which is not an entry on the way to it
```

重开得到的三条和压缩后的一模一样。文件里明明有 11 条记录，为什么只出来三条？因为 `BuildContext` 沿着树从根走到叶子，碰到压缩记录，就用它的摘要代替记录 9 以前的部分。规则写在文件里，谁打开都得到同样的对话。

删掉字段以后，打开被拒绝了，报错指到第 12 行（第 1 行是会话头）：压缩记录 11 说从 `""` 开始保留，可通往它的路上没有这条记录。不知道从哪里接着保留，就拼不出对话，所以加载时就拒绝，不等到发请求时才出错。改回去。

### 试验 4：摘要请求长什么样

第二段的摘要是怎么要来的？我们偷看一下 `Summarize` 发给模型的请求。新建 `harness/peek_test.go`：

```go
func TestPeek(t *testing.T) {
	faux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "## Goal\n…"}))
	messages := []agent.AgentMessage{
		ai.UserMessage{Text: "a.txt 里写了什么？"},
		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"a.txt"}`)}),
		ai.ToolResultMessage{ToolCallID: "call_1", ToolName: "read", Text: "周一：登录页改成新设计。"},
		ai.FauxMessage(ai.TextContent{Text: "a.txt 是周一的安排。"}),
	}
	if _, err := harness.Summarize(context.Background(), faux.Stream, messages, "", "重点记下文件名"); err != nil {
		t.Fatal(err)
	}
	req := faux.Calls()[0]
	fmt.Println(req.SystemPrompt)
	fmt.Println("---")
	fmt.Println(req.Messages[0].(ai.UserMessage).Text)
}
```

文件开头是 `package harness_test`，import `context`、`fmt`、`testing` 和 `afz/agent`、`afz/ai`、`afz/harness`。四条消息是第二段第一轮的缩写；最后一个参数 `重点记下文件名` 是 `/compact` 后面可以跟的说明。假模型的 `Calls()` 记着它收到的每个请求。运行：

```
go test ./harness -run TestPeek -v
```

```
=== RUN   TestPeek
You are a context summarization assistant. Read the conversation and write a structured summary that another assistant can continue from. Do not continue the conversation.
---
<conversation>
[User] a.txt 里写了什么？
[Tool call read] {"path":"a.txt"}
[Tool result read] 周一：登录页改成新设计。
[Assistant] a.txt 是周一的安排。
</conversation>

Summarize the conversation above.
Write the summary in four sections: ## Goal, ## Progress, ## Key Decisions, ## Next Steps. Be concise: keep file names, commands and decisions; drop small talk.
Additional focus: 重点记下文件名
--- PASS: TestPeek (0.00s)
PASS
ok  	afz/harness	0.447s
```

系统提示词说明它的身份：摘要助手，写一份另一个助手能接着干活的摘要，不要接着聊。对话不是一条条消息发过去的，而是变成了一段文字，夹在 `<conversation>` 里，每行开头标出谁说的。最后是要求：四个小节，简洁，留下文件名、命令和决定。你的说明接在最后一行 `Additional focus:` 后面。

为什么要规定四个小节？摘要是给下一个模型接着干活用的，它最需要知道的是目标是什么、做到哪了、定了什么、下一步干什么。不规定，模型可能写成一段流水账，把「读了 a.txt」写进去，却漏掉「决定先改页面」。固定的小节逼它每一样都交代。

再试一次：把 `Summarize` 的倒数第二个参数 `""` 换成 `"## Goal\n弄清 a.txt 里的安排。"`，最后一个参数换成 `""`。这是第二次压缩的情形，上次的摘要也要交给模型：

```
<previous-summary>
## Goal
弄清 a.txt 里的安排。
</previous-summary>

<conversation>
[User] a.txt 里写了什么？
[Tool call read] {"path":"a.txt"}
[Tool result read] 周一：登录页改成新设计。
[Assistant] a.txt 是周一的安排。
</conversation>

Update the previous summary with the conversation above: keep what still holds, add what is new.
Write the summary in four sections: ## Goal, ## Progress, ## Key Decisions, ## Next Steps. Be concise: keep file names, commands and decisions; drop small talk.
```

上次的摘要放在最前面，要求换成「在上次的摘要上更新：还成立的留着，新的加上」。没有它，第二次压缩只看得到新对话，第一次摘要里的东西就丢了。删掉 `harness/peek_test.go`。

### 试验 5：压缩前后的数字

`458 → 295` 这两个数，是按同一套算法估出来的吗？表面上看，估算就是 `EstimateContextTokens`：最后一次用量加后面的字符数。可压缩后的对话里，最后一条助手消息是记录 10，它的用量 458 量的是压缩前的整段对话。照搬它，压缩后还是 458。

动手看看。`harness/compaction.go` 的 `estimatePathContext` 里，有一个循环把这种过期的用量清零，把它删掉：

```diff
-	for i := offset; i < offset+c.stale; i++ {
-		if m, ok := messages[i].(ai.AssistantMessage); ok {
-			m.Usage = ai.Usage{}
-			messages[i] = m
-		}
-	}
+	_ = offset
```

`_ = offset` 只是让编译器不抱怨变量没用上。运行，第二段的最后变成：

```
  10 assistant: 两件事都和登录有关：周一改页面，周二给接口限流。
compaction would not shrink the conversation: the summary is longer than what it replaces
exit status 1
```

`Compact` 拒绝了，说压缩不会让对话变小。它在写记录前先估一下压缩后的大小，没有变小就什么都不记（第 8 步）。可这里估出来的「压缩后」是 458：记录 10 的用量被当成了现在的大小，摘要替换掉多少都看不出来。照这个数，哪次压缩都不会有用，窗口满了也腾不出地方。改回去。

清零以后，压缩后的对话里一个用量都没有了，就全靠字符数估。可字符数只数得到消息，数不到系统提示词，用量里却一直包含着它。再做一个试验，删掉 `estimatePathContext` 里补上系统提示词的三行：

```diff
-	if !counted {
-		total += promptTokens
-	}
+	_ = counted
```

第二段变成 `Compact：458 → 64 tokens。`，第三段变成 `"tokensBefore":163,"tokensAfter":55`。看上去省了一大半，可其中 231（第三段是 70）是系统提示词，下一次请求照样要发它。第三段的回答之后，假模型报告的是 133，而 55 + 2 + 6 = 63，差的 70 就是系统提示词。补上它，125 + 2 + 6 = 133，正好对上。改回去。

所以会话自己估算时有两处修正：压缩记录前面留下来的用量不算，没有可用的用量时把系统提示词也估进去。`TokensBefore`、`TokensAfter`、自动压缩的判断和「会不会变小」的检查都用这一个估算，前后才对得上。

### 试验 6：摘要失败了

自动压缩要再请求一次模型，这次请求也会失败。失败了怎么办？把第三段写摘要的那条台词换成一个出错的回答，再让订阅者把失败的事件也打印出来，`demo/main.go`：

```diff
-		answer("## Goal\n排周一、周二的工作。\n## Progress\n周一改登录页，列了 12 项。\n## Key Decisions\n无。\n## Next Steps\n无。"),
+		ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "503 Service Unavailable"},
```

```diff
-		case harness.CompactionEndEvent:
+		case harness.CompactionEndEvent, harness.CompactionFailedEvent:
```

第三段变成：

```
> 先做哪个？
[事件] {"type":"compaction_failed","error":"summarize: 503 Service Unavailable"}
[回答] 先改页面再加限流：限流的倒计时要显示在新页面上。（上下文估算 171 tokens）
1 user: 周一做什么？
2 assistant: 周一：登录页改成新设计。 1. 表单换成单栏布局，输入框和按…
3 user: 周二呢？
4 assistant: 周二给登录接口加限流，细节在 b.txt 里。
5 user: 先做哪个？
6 assistant: 先改页面再加限流：限流的倒计时要显示在新页面上。 ←
```

订阅者收到 `compaction_failed`，然后第三句照常发出去、照常回答了。树上没有压缩记录，什么都没写。为什么不挡住这次运行？阈值留了余量，没压缩的对话多半还装得下；真装不下，接口的报错会说清楚。挡住它，用户的话就因为一次后台的整理而发不出去。改回去。

### 试验 7：在交互模式里看它压缩

这个试验不用改代码。运行 `go run ./demo -i`，然后：

1. 输入 `你好`，等它说完。
2. 再说四句，比如 `压缩是怎么回事？`、`还有呢？`、`再说一句`、`再来一句`，每句等它说完。
3. 输入 `/tree`，再输入 `/quit`。

下面是我们这边的屏幕：

```
== 交互模式（假模型，上下文窗口 380 tokens，会话只在内存里；聊几句会自动压缩，也可以试 /compact 和 /tree）==
> 你好
你好！我是离线的演示模型，回答都是写好的，你说什么都一样。这个会话的上下文窗口只有 380 个 token，光系统提示词就占了一大半，所以再聊三四句就会满。满了以后，下一句话发出去之前会先自动压缩一次，屏幕上会多一行提示，写着压缩前后各有多少 token。压缩之后又能再聊几句，然后再压缩一次。
> 压缩是怎么回事？
压缩的时候，较早的对话会交给模型写成一份摘要，只有最近的一轮原样留下。摘要以一条用户消息的样子放在对话最前面，模型照样能接着聊。原来的消息并没有删掉：会话文件里多了一条压缩记录，输入 /tree 就能看到它挂在树上的位置，前面的消息都还在它上面。
> 还有呢？
也可以随时输入 /compact 手动压缩，后面可以跟一句说明，比如 /compact 重点记下文件名，这句话会原样写进摘要请求。对话太短时它会告诉你没有可压缩的；摘要要是比它替换的内容还长，它也不压缩。压缩要等模型写完摘要，这时按 Ctrl+C 会停下压缩，对话保持原样。
> 再说一句
你好！我是离线的演示模型，回答都是写好的，你说什么都一样。这个会话的上下文窗口只有 380 个 token，光系统提示词就占了一大半，所以再聊三四句就会满。满了以后，下一句话发出去之前会先自动压缩一次，屏幕上会多一行提示，写着压缩前后各有多少 token。压缩之后又能再聊几句，然后再压缩一次。
> 再来一句
(上下文快满了，已自动压缩：376 → 312 tokens)
压缩的时候，较早的对话会交给模型写成一份摘要，只有最近的一轮原样留下。摘要以一条用户消息的样子放在对话最前面，模型照样能接着聊。原来的消息并没有删掉：会话文件里多了一条压缩记录，输入 /tree 就能看到它挂在树上的位置，前面的消息都还在它上面。
> /tree
1 user: 你好
2 assistant: 你好！我是离线的演示模型，回答都是写好的，你说什么都一样。这…
3 user: 压缩是怎么回事？
4 assistant: 压缩的时候，较早的对话会交给模型写成一份摘要，只有最近的一轮…
5 user: 还有呢？
6 assistant: 也可以随时输入 /compact 手动压缩，后面可以跟一句说…
7 user: 再说一句
8 assistant: 你好！我是离线的演示模型，回答都是写好的，你说什么都一样。这…
9 compaction: ## Goal 试压缩 ## Progress 聊了几句 #…
10 user: 再来一句
11 assistant: 压缩的时候，较早的对话会交给模型写成一份摘要，只有最近的一轮… ←
```

这个会话的窗口是 380，阈值是 380 − 20 = 360，系统提示词占了 231。第四句说完，估算是 376，超过了 360。第五句发出去前，屏幕上先出现一行 `(上下文快满了，已自动压缩：376 → 312 tokens)`，然后才是回答。假模型的台词只有三段，第四句又从头说起。`/tree` 里，压缩记录 9 挂在第四轮后面。312 离 360 还有一段，所以又能聊一两句。我们另跑了一次，用 `二`、`三` 这样的短句一直说到第九句：第五、七、九句发出去前各压缩一次，`375 → 312`、`380 → 310`、`380 → 306`。

再跑一次，试试手动压缩。说完两句以后，输入 `/compact`，趁它在写摘要按 Ctrl+C，假模型写摘要只要一秒多，手要快；然后输入 `/compact 重点记下文件名`；再说一句 `还有呢？`，再输入一次 `/compact 重点记下文件名`；最后 `/tree` 和 `/quit`：

```
> /compact
^C[出错] summarize: aborted before the summary was complete
> /compact 重点记下文件名
[出错] compaction would not shrink the conversation: the summary is longer than what it replaces
> 还有呢？
也可以随时输入 /compact 手动压缩，后面可以跟一句说明，比如 /compact 重点记下文件名，这句话会原样写进摘要请求。对话太短时它会告诉你没有可压缩的；摘要要是比它替换的内容还长，它也不压缩。压缩要等模型写完摘要，这时按 Ctrl+C 会停下压缩，对话保持原样。
> /compact 重点记下文件名
(已压缩：338 → 310 tokens)
> /tree
1 user: 你好
2 assistant: 你好！我是离线的演示模型，回答都是写好的，你说什么都一样。这…
3 user: 压缩是怎么回事？
4 assistant: 压缩的时候，较早的对话会交给模型写成一份摘要，只有最近的一轮…
5 user: 还有呢？
6 assistant: 也可以随时输入 /compact 手动压缩，后面可以跟一句说…
7 compaction: ## Goal 试压缩 ## Progress 聊了几句 #… ←
> /quit
```

前面两句和上一次一样，这里没贴。第一次 `/compact` 被 Ctrl+C 停住，`[出错]` 说摘要没写完就中断了，什么都没记。

第二次 `/compact` 摘要写完了，却被拒绝：压缩不会让对话变小。两句之后只能摘要第一轮：「你好」1 个 token，加上回答 37 个，一共 38；换上的摘要消息有 43 个，光是那句英文开头和 `<summary>` 标签就占了 27。记下来，对话反而大了 5 个 token。所以 `Compact` 不记，对话原样。

![天平左盘放着写着「你好」的小纸条，高高翘起；右盘写着 \<summary\> 的卡片更重，压得很低，旁边红箭头朝下，铁头嘴张成小圆圈指着它](illustration/03-heavier-than-it-replaces.png)

说完第三句再 `/compact`，能摘要的是前两轮，比摘要长得多，`338 → 310`，记下了。`/tree` 里压缩记录 7 是新的叶子。

最后试一下在自动压缩时按 Ctrl+C。重新运行，照第一次那样说四句，第五句 `再来一句` 回车后马上按 Ctrl+C：

```
> 再来一句
^C[出错] harness: stopped during automatic compaction; the message was not sent: context canceled
```

和试验 6 的失败不同，这次这句话没有发出去，`/tree` 里也没有它。你按 Ctrl+C 是要它停下，不是只停压缩。

### 试验 8：不变小也记下来

不会变小的压缩为什么不记？把这条检查去掉看看。`harness/agent_session.go` 的 `compact` 里删掉三行：

```diff
-	if tokensAfter >= plan.tokensBefore {
-		return CompactionResult{}, ErrCompactionNotSmaller
-	}
```

运行 `go run ./demo -i`，说两句，再输入 `/compact`：

```
> /compact
(已压缩：302 → 307 tokens)
```

记下了，对话从 302 变成 307，大了 5 个，就是上面算的那 5 个。这条记录不光没用，还有害：对话更大了，离阈值更近；要是已经过了阈值，下一句发出去前又会压缩，每次都花一次摘要请求，每次都可能更大。所以 `Compact` 在写记录前先估一下，不会变小就返回 `ErrCompactionNotSmaller`，什么都不记。改回去。

### 试验 9：设置窗口大小

`afz` 用的窗口默认是 128000 个 token，用环境变量 `AFZ_CONTEXT_WINDOW` 改。它要连真模型，可设置在连接前就会检查，所以 `AFZ_BASE_URL` 等三项随便填一个连不上的地址，也看得到报错：

```
AFZ_BASE_URL=http://127.0.0.1:9 AFZ_API_KEY=x AFZ_MODEL=x AFZ_CONTEXT_WINDOW=abc go run ./cmd/afz --no-session -p hi
```

```
error: AFZ_CONTEXT_WINDOW must be a positive integer, got "abc"
exit status 1
```

换成 `AFZ_CONTEXT_WINDOW=8000`：

```
error: AFZ_CONTEXT_WINDOW must be larger than 36384 (16384 kept free for the answer plus 20000 kept verbatim), got "8000"
exit status 1
```

窗口要大于 36384，也就是留给回答的 16384 加上原样保留的 20000。为什么是这两个数的和？压缩之后，对话里至少还有原样保留的那 20000 个 token，而阈值是窗口减去 16384。窗口不比两者之和大，阈值就不比 20000 大，刚压缩完的对话自己就过了阈值，下一句发出去前又要压缩，每次能摘要的只有最新的那一点。`CreateAgentSession` 对传进来的 `CompactionSettings` 做同样的检查，第 9 步再看。demo 的小窗口也满足它：380 大于 20 + 1。

设对了以后真的去连模型，我们没有在真实接口上跑过；`cmd/afz/main_test.go` 用假模型检查了这两种报错和默认值。

## 现在把它写出来

代码在 `chapters/11-compaction`，它是第 10 章的完整拷贝，加上这一章动过的文件，清单在最后。我们先定数据：摘要消息和压缩记录（第 1 到 3 步）；再写三个纯函数：估算、切分、要摘要（第 4 到 6 步）；然后让会话能发自己的事件（第 7 步），把它们串成 `Compact` 和自动压缩（第 8、9 步）；最后是三种模式和 `afz`（第 10 步）。

### 第 1 步：摘要消息（`harness/messages.go`）

压缩后的对话里，第一条是摘要。它是一种新的消息，和第 9 章的 `BashExecutionMessage` 一样定义在 `harness` 里：

```go
type CompactionSummaryMessage struct {
	Summary      string
	TokensBefore int
}

// Role returns RoleCompactionSummary.
func (CompactionSummaryMessage) Role() ai.Role { return RoleCompactionSummary }
```

`RoleCompactionSummary` 是 `"compactionSummary"`。它有 `Role()`，就是一个 `ai.Message`，能放进 `Agent` 的对话。模型不认识这个角色，所以 `ConvertToLLM` 发请求前把它变成一条用户消息：

```go
		case CompactionSummaryMessage:
			// Summaries read best as context the user hands over, ahead of the kept messages.
			converted = append(converted, ai.UserMessage{Text: compactionSummaryText(m)})
```

```go
func compactionSummaryText(m CompactionSummaryMessage) string {
	return "The conversation history before this point was compacted into the following summary:\n\n<summary>\n" + m.Summary + "\n</summary>"
}
```

这就是 demo 里压缩后第 1 条消息的全文。它只活在内存里的对话中，`MarshalJSON` 把它写成 `{"role":"compactionSummary","summary":"…","tokensBefore":458}`；会话文件里不写它，写的是压缩记录，下一步。

### 第 2 步：压缩记录（`harness/session_manager.go`）

会话文件里，会话头之后的每一行是一条消息，或者一条压缩记录。`SessionEntry` 用两个字段装它们，只有一个不是 nil：

```go
type SessionEntry struct {
	ID         string
	ParentID   string             // "" for an entry without a parent
	Message    agent.AgentMessage // nil for a compaction
	Compaction *Compaction        // nil for a message
}
```

```go
// Compaction records that the entries before FirstKeptEntryID were replaced by Summary.
// The replaced entries stay in the file; only the context built from the path changes.
type Compaction struct {
	Summary          string
	FirstKeptEntryID string // an ancestor of the compaction entry
	TokensBefore     int
}
```

注释说了为什么不删旧记录：被替换的记录留在文件里，变的只是从路径拼出来的对话。删了，就再也回不去了，`/branch` 到压缩前的某条记录、看当时完整的对话，都要靠它们。写入时，`compactionLine` 把三个字段写成 `summary`、`firstKeptEntryId`、`tokensBefore`，就是 demo 里那一行。

![铁头把一张标着 compaction 的分隔页扣进 session.jsonl 活页夹的环里，旧的纸页一张不少地夹在下面，旁边的废纸篓是空的](illustration/04-one-more-divider.png)

`AppendCompaction` 把它挂在叶子下面，再让它当叶子，和 `AppendMessage` 共用写文件的那段代码。它先检查 `FirstKeptEntryID` 在通往叶子的路上。加载时也查一遍，试验 3 的报错就出在这里，`decodeCompaction`：

```go
	// BuildContext walks back from the compaction to this entry; one elsewhere would never be found.
	if !slices.ContainsFunc(m.pathLocked(entry.ParentID), func(e SessionEntry) bool { return e.ID == w.FirstKeptEntryID }) {
		return SessionEntry{}, fmt.Errorf("compaction %s names firstKeptEntryId %q, which is not an entry on the way to it", w.ID, w.FirstKeptEntryID)
	}
```

`pathLocked(entry.ParentID)` 是从根到这条记录的父记录的路径，`FirstKeptEntryID` 必须是其中一条。别的分支上的记录也不行：从这条压缩记录往回走，永远走不到它。

`RenderTree` 遇到压缩记录，印成 `<id> compaction: <摘要的前 30 个字>`，demo 第三段和试验 7 的树里都有。`Branch` 也可以落在压缩记录上：以它为叶子，对话就是它的摘要加上保留段，和压缩刚做完时一样。

### 第 3 步：从路径拼出对话（`BuildContext`）

`BuildContext` 拼对话的规则：路径上有压缩记录，取最后一条；对话是它的摘要，接上从 `FirstKeptEntryID` 起到这条压缩记录为止的消息，再接上压缩记录之后的消息。`contextEntries` 做的就是这件事：

```go
	c := path[at].Compaction
	// Loading and AppendCompaction have checked that the first kept entry is on the path before the compaction.
	first := slices.IndexFunc(path[:at], func(e SessionEntry) bool { return e.ID == c.FirstKeptEntryID })
	// An earlier compaction between the two is skipped: its summary went into this one.
	kept := messageEntries(path[first:at])
	return pathContext{compaction: c, entries: append(kept, messageEntries(path[at+1:])...), stale: len(kept)}
```

`at` 是最后一条压缩记录在路径上的位置，前面一个循环找出来的。`path[first:at]` 是保留的那段，`path[at+1:]` 是压缩之后的。`messageEntries` 只挑消息记录，更早的压缩记录在它这里被跳过：注释说，它的摘要已经写进了这一次的摘要里（试验 4 的 `<previous-summary>`）。`stale` 记下保留段有几条，第 8 步用它。

`pathContext` 的 `messages()` 在最前面放一条 `CompactionSummaryMessage`，后面是这些记录的消息。路径上没有压缩记录时，结果就是第 8 章那样，全部消息。

### 第 4 步：估算（`harness/compaction.go`）

试验做完，规则已经清楚了：最后一次用量，加上它后面每条消息的字符数 / 4。

```go
func estimateTokens(messages []agent.AgentMessage) (total int, counted bool) {
	// The model counted the whole request when it answered. That count is
	// better than any estimate, so text is estimated only after it.
	start := 0
	for i := len(messages) - 1; i >= 0; i-- {
		if m, ok := messages[i].(ai.AssistantMessage); ok && reportsUsage(m) {
			start, total, counted = i+1, m.Usage.Input+m.Usage.Output, true
			break
		}
	}
	for _, m := range messages[start:] {
		total += ai.EstimateTokens(messageText(m))
	}
	return total, counted
}
```

从后往前找最后一条报告了用量的助手消息，输入加输出就是那时整段对话的大小，模型亲自数的，包括系统提示词和工具的说明，比我们估的准。它后面的消息模型还没见过，只能用第 1 章的 `ai.EstimateTokens` 估：字符数除以 4，向上取整。`counted` 告诉调用方结果里有没有用量，第 8 步要用。导出的 `EstimateContextTokens` 只返回 `total`，demo 第一段打印的就是它。

哪些用量不能信？`reportsUsage`：

```go
	if m.StopReason == ai.StopReasonError || m.StopReason == ai.StopReasonAborted {
		return false
	}
	return m.Usage.Input > 0 || m.Usage.Output > 0
```

出错或被中断的回答，用量可能没报，可能只报了一半，跳过它，往前找。`messageText` 给每种消息取出模型会读到的文字：工具调用是工具名加参数，第 9 章的 `!` 命令是命令加输出，摘要消息是第 1 步那段全文。

### 第 5 步：切在哪（`FindCutPoint`）

试验 1 和 2 已经看过它怎么走了：

```go
func FindCutPoint(entries []SessionEntry, keepRecentTokens int) (index int, ok bool) {
	kept := 0
	for i := len(entries) - 1; i > 0; i-- {
		kept += ai.EstimateTokens(messageText(entries[i].Message))
		if _, isUser := entries[i].Message.(ai.UserMessage); isUser && kept >= keepRecentTokens {
			return i, true
		}
	}
	return 0, false
}
```

从最新的一条往回加，加够了 `keepRecentTokens`，还得正好停在用户消息上，才切。为什么是用户消息？一轮从用户消息开始，工具调用和它的结果都在这一轮里面，切在两轮之间就拆不开它们，试验 2 拆开过。循环到 `i > 0` 为止，不会切在第一条：切在那里，前面什么都没有，摘要无从写起，返回 `ok` 为假，就是试验 1 里的 `ErrNothingToCompact`。

这里每条消息都用字符数估，不用用量：用量是整段对话的大小，算不出单独一条有多大。`entries` 是第 3 步 `contextEntries` 挑出来的消息记录，已经压缩过的部分不在里面。

### 第 6 步：请模型写摘要（`Summarize`）

试验 4 看过请求的样子。`Summarize` 的主体：

```go
	// The conversation goes in as text, not as messages: as messages the model
	// would answer the last one instead of describing them all, and without
	// tools it could not take up a tool call it sees.
	req := ai.Context{
		SystemPrompt: summarizeSystemPrompt,
		Messages:     []ai.Message{ai.UserMessage{Text: summaryRequest(messages, previous, instructions)}},
	}
	reply, err := ai.Collect(stream(ctx, req))
```

注释说了为什么把对话写成文字：要是原样当消息发过去，最后一条是用户的问题，模型会去回答它，而不是概括整段对话。请求里也不带工具。`ai.Collect` 是第 1 章的，把流收成一条完整的消息。`summaryRequest` 按试验 4 的样子拼那段文字，`writeConversation` 给每条消息的每一行加上 `[User]`、`[Tool call read]` 这样的前缀。

摘要请求失败的几种情况：

```go
	switch reply.StopReason {
	case ai.StopReasonError:
		return "", fmt.Errorf("summarize: %s", reply.ErrorMessage)
	case ai.StopReasonAborted:
		return "", errors.New("summarize: aborted before the summary was complete")
	case ai.StopReasonLength:
		// Half a summary would silently lose whatever its missing sections held.
		return "", errors.New("summarize: the summary was cut off at the model's output limit")
	}
```

出错是试验 6 的 `summarize: 503 Service Unavailable`，中断是试验 7 按 Ctrl+C 看到的那句。被截断（第 2 章的 `length`）也算失败：半份摘要会悄悄丢掉没写出来的那几节，而原文马上就不发了。下面还有一种：模型回了一段空白，同样返回错误。四种都以 `summarize: ` 开头。这里的失败是 Go 的 `error`，不是消息：模型的回答要进对话，摘要请求的回答不进，它失败了，是 harness 自己做不下去。

### 第 7 步：会话自己的事件（`agent/event.go`、`harness/compaction.go`）

`compaction_end` 是谁发的？不是循环，循环根本不知道有压缩这回事。是会话发的。可订阅者收到的是 `agent.AgentEvent`，第 4 章把它定成了一个封闭的接口，里面有一个小写的方法 `isAgentEvent`，`agent` 包以外的类型实现不了它，造不出第十种事件。

`agent/event.go` 的接口只剩一个方法：

```go
// AgentEvent is one of the nine types below, or an event a package above this one adds,
// as the harness adds its own. Type returns pi's event name.
type AgentEvent interface {
	Type() string
}
```

道理和第 1 章的 `ai.Message` 一样：接口里只有大写的 `Role()`，所以第 9 章能在 `harness` 里加 `BashExecutionMessage`。现在 `AgentEvent` 也只有大写的 `Type()`，`harness` 就能加自己的事件：

```go
type CompactionEndEvent struct {
	TokensBefore, TokensAfter int
	Reason                    CompactionReason
}

// Type returns "compaction_end".
func (CompactionEndEvent) Type() string { return "compaction_end" }
```

`Reason` 是 `manual`（`/compact`）或 `threshold`（到了阈值）。`CompactionFailedEvent` 只有一个 `Error` 字段，`Type()` 返回 `compaction_failed`。代价是什么？凡是对事件做类型分支的地方，都可能收到不认识的事件。交互模式和 demo 的 `switch` 不认识的就不管；`agent.MarshalEvent` 遇到不认识的返回错误，所以 JSON 模式改用 `harness/event.go` 的 `MarshalEvent`，它先编码这两个事件，别的交给 `agent.MarshalEvent`。

事件怎么送到订阅者手里？`Agent` 只给它自己的订阅者发它自己的事件，所以 `AgentSession` 自己也记一份订阅者名单。`harness/agent_session.go` 的 `Subscribe` 两边都登记：

```go
	sub := &sessionListener{listener: listener}
	s.listenersMu.Lock()
	s.listeners = append(s.listeners, sub)
	s.listenersMu.Unlock()
	unsubscribeAgent := s.agent.Subscribe(listener)
```

`emit` 把会话的事件发给名单上的每一个，在调用方的 goroutine 上。第 9 章扩展的事件处理器也是通过 `s.Subscribe` 登记的，所以扩展也收得到压缩的事件。

### 第 8 步：`Compact`（`harness/agent_session.go`）

```go
	plan, ok := s.session.planCompaction(s.compaction.KeepRecentTokens, s.promptTokens)
	if !ok {
		return CompactionResult{}, ErrNothingToCompact
	}
	summary, err := Summarize(ctx, s.stream, plan.summarize, plan.previous, instructions)
	if err != nil {
		return CompactionResult{}, err
	}
```

运行中调用，开头就返回 `agent.ErrBusy`。`planCompaction` 在锁里看一眼会话树，拿到这几样：要摘要的消息、上次的摘要、`firstKeptID`、压缩前的估算，还有当时的叶子。要摘要的是从上次的 `FirstKeptEntryID` 到这次切分点的消息，不只是上次压缩记录之后的：上次原样留下的那几条，这次也该写进摘要，不然它们既不在摘要里，也不在对话里。然后请模型写摘要。失败就直接返回，什么都没写，试验 7 里中断的 `/compact` 就是这样。

摘要拿到了，先别急着记，估一下记下以后对话有多大：

```go
	// Recording it would only make the context larger, and the next check would compact again.
	tokensAfter := plan.tokensAfter(summary, s.promptTokens)
	if tokensAfter >= plan.tokensBefore {
		return CompactionResult{}, ErrCompactionNotSmaller
	}
```

`plan.tokensAfter` 拼出「摘要加上保留段」的样子，交给下面要讲的 `estimatePathContext` 估。不比压缩前小，就返回 `ErrCompactionNotSmaller`，什么都不记，试验 7 里两句之后的 `/compact` 停在这里，试验 8 去掉过它。注释说了理由：记下来只会让对话更大，下一次检查又要压缩。

写摘要要等好一会儿。等回来，世界可能变了：

```go
	// The model took a while; whatever moved the leaf meanwhile made the summary describe the wrong path.
	if s.agent.IsStreaming() {
		s.saveMu.Unlock()
		return CompactionResult{}, agent.ErrBusy
	}
	if s.session.LeafID() != plan.leafID {
		s.saveMu.Unlock()
		return CompactionResult{}, errSessionMoved
	}
```

`errSessionMoved` 是同一个文件里的一个错误变量，文字是「the session moved on while the summary was written; nothing was compacted, try again」，单独命名是为了让自动压缩认得它。这一段在 `saveMu` 里，就是第 9 章保证文件写入顺序的那把锁。等摘要的时候有运行开始了，或者叶子挪了（别的调用往会话里存了消息），摘要描述的就不是现在这条路了，不写。都没变，就 `AppendCompaction`，再用 `SetMessages` 把 `Agent` 的对话换成新的 `BuildContext()`，最后 `emit` 一个 `compaction_end`，带着前面估好的 `TokensBefore` 和 `TokensAfter`。

这两个数都来自 `harness/compaction.go` 的 `estimatePathContext`，试验 5 拆过它：

```go
	messages := c.messages()
	// The summary, when there is one, comes before the entries.
	offset := len(messages) - len(c.entries)
	for i := offset; i < offset+c.stale; i++ {
		if m, ok := messages[i].(ai.AssistantMessage); ok {
			m.Usage = ai.Usage{}
			messages[i] = m
		}
	}
	total, counted := estimateTokens(messages)
	if !counted {
		total += promptTokens
	}
```

循环把保留段（第 3 步的 `stale` 条）里助手消息的用量清零，它们量的是压缩前的对话。`m` 是一份拷贝，改的是 `messages` 里的这一格，会话树上的记录不受影响。然后估算；一个用量都没用上，就加上 `promptTokens`，它是创建会话时用 `ai.EstimateTokens(systemPrompt)` 估好的系统提示词。压缩后的下一次回答带着新的用量回来，估算就又以它为准了。

### 第 9 步：开始运行前检查（`compactIfFull`）

`Prompt` 发出用户的话前先调用它；`Continue` 有排队的消息要发时也调用它：

```go
	settings := s.compaction
	if settings.ContextWindow <= 0 || s.agent.IsStreaming() {
		return nil
	}
	if s.session.contextTokens(s.promptTokens) <= settings.ContextWindow-settings.ReserveTokens {
		return nil
	}
	_, err := s.compact(ctx, "", CompactionThreshold)
```

`ContextWindow` 为 0 就不自动压缩，demo 前两段就是这样。估算用的是第 8 步那一个，过期的用量不会让刚压缩完的对话看起来还是满的。超过阈值，调用 `compact`，原因是 `threshold`。后面处理结果：

```go
	switch {
	case err == nil:
	case ctx.Err() != nil:
		return fmt.Errorf("harness: stopped during automatic compaction; the message was not sent: %w", ctx.Err())
	// None of these is a failure: the window is small for what there is, or another caller
	// started a run while the summary was written, and the run may still fit.
	case !errors.Is(err, ErrNothingToCompact) && !errors.Is(err, ErrCompactionNotSmaller) &&
		!errors.Is(err, errSessionMoved) && !errors.Is(err, agent.ErrBusy):
		// An event, not a UI notice: print and JSON mode bind no UI, and binding one
		// would tell the extensions that a person is there to ask.
		s.emit(CompactionFailedEvent{Error: err.Error()})
	}
	return nil
```

你按了 Ctrl+C，`ctx` 被取消，返回错误，`Prompt` 就不发这句话，试验 7 的最后一次。别的失败只发一个 `compaction_failed`，返回 nil，运行照常，试验 6。没有可压缩的、压缩了也不会变小的，还有写摘要时别的调用开始了运行（`ErrBusy`）或把叶子挪了（`errSessionMoved`），都不算失败，连事件也不发：注释说，窗口对现有的对话来说小了，或者别的调用抢先开了运行，这次运行也许照样装得下。注释说了为什么失败走事件，而不是第 9 章的 `UI.Notify`：print 和 JSON 模式不绑定界面，为了通知而绑一个，第 10 章的 `permissiongate` 会以为有人可问。

压缩了也压不到阈值以下的情况，`CreateAgentSession` 在创建会话时就挡掉了：

```go
	// The part kept verbatim alone would be over the threshold, so every prompt would compact.
	if c := opts.Compaction; c.ContextWindow > 0 && c.ContextWindow <= c.ReserveTokens+c.KeepRecentTokens {
```

条件成立就返回错误，说窗口必须大于 `ReserveTokens` 加 `KeepRecentTokens`。道理就是试验 9 说的：保留的部分本身就过了阈值，每句话都要压缩。`afz` 的 `AFZ_CONTEXT_WINDOW` 是同一条规则，只是报错先在读环境变量时给出，说得更贴近那个变量。

只在一次运行开始前检查。一次运行里模型可能连着调用十几次工具，每次工具结果都会让对话变长，这一章不在两轮之间检查，pi 会，对照 pi 里说。

### 第 10 步：三种模式和 `afz`

交互模式（`modes/interactive.go`）认 `/compact`，后面的文字去掉首尾空白，当作说明：

```go
			case isCommand(command, compactCommand):
				// Run like a prompt: lines typed meanwhile are steered and Ctrl+C stops it.
				start(compact(s, strings.TrimSpace(strings.TrimPrefix(command, compactCommand))))
```

它像一次运行那样启动：期间敲的行当插话，Ctrl+C 取消它的 `ctx`。结束时，成功印 `(已压缩：A → B tokens)`，`ErrNothingToCompact` 印 `(保留最近的对话后，没有可供摘要的完整轮次)`，别的错误印 `[出错]`，`ErrCompactionNotSmaller` 也在其中，就是试验 7 里那行。运行中输入 `/compact`，印第 8 章的 `(运行中不能用这条命令)`。显示事件的 `switch` 多两支：

```go
	case harness.CompactionEndEvent:
		// A /compact is reported when it returns; only one the session started itself needs a line here.
		if e.Reason != harness.CompactionManual {
			d.line(fmt.Sprintf("(上下文快满了，已自动压缩：%d → %d tokens)", e.TokensBefore, e.TokensAfter))
		}
	case harness.CompactionFailedEvent:
		d.line("[通知] auto-compaction failed: " + e.Error)
```

`/compact` 自己的结果在它返回时已经印了，所以事件只给自动压缩印一行。

print 模式（`modes/print.go`）的 `RunPrint` 多一个参数 `errOut`，`afz` 传标准错误。自动压缩成功写一行 `auto-compaction: A → B tokens`，失败写 `auto-compaction failed: …`，都写到标准错误，标准输出里仍然只有回答，拿 `-p` 的输出去用的脚本不会读到多出来的字。JSON 模式改用 `harness.MarshalEvent`，事件照线上格式写一行。

`afz`（`cmd/afz/main.go`）的 `compactionSettings` 从 `DefaultCompactionSettings` 出发，它定义在 `harness/compaction.go`：

```go
var DefaultCompactionSettings = CompactionSettings{ContextWindow: 128000, ReserveTokens: 16384, KeepRecentTokens: 20000}
```

三个数是 pi 的默认值，窗口那一项可以用 `AFZ_CONTEXT_WINDOW` 改，试验 9 看过它的两种报错。

全部改回去以后，跑一遍全部测试：

```
go test -race ./...
```

```
ok  	afz/agent	3.405s
ok  	afz/ai	2.124s
ok  	afz/cmd/afz	2.368s
?   	afz/demo	[no test files]
ok  	afz/env	9.116s
ok  	afz/extensions/hello	2.294s
ok  	afz/extensions/permissiongate	2.875s
ok  	afz/extensions/protectedpaths	2.958s
ok  	afz/harness	3.568s
ok  	afz/modes	4.180s
ok  	afz/replay	3.499s
ok  	afz/schema	3.041s
ok  	afz/tools	6.312s
```

这是没有 `debian:bookworm-slim` 镜像时的结果，`env` 里的 Docker 测试跳过了。耗时每次不一样。

## 旁白

主线走完了。下面三段是路上绕开的东西，跳过去不影响后面的章节。

### 旁白 1：字符数除以 4 有多准

`ai.EstimateTokens` 按字符数除以 4，这个比例是照英文定的。中文每个字合多少 token，要看模型用的分词器，不一定合这个比例，估出来和真实的可能差得不少。所以它只用来估「最后一次用量之后」的那一小段，大头靠模型报告的用量。

这里还有一处不精确：真接口的用量里包括工具的说明（第 3 章的参数 schema），我们估系统提示词时没算它们。假模型也不算，所以 demo 的数字对得上；接上真模型，没有用量可用的那一刻（刚压缩完），估算会比真实的小一些，少算的部分会挤占留给回答的空间。现在知道有这么回事就够了。

### 旁白 2：为什么不在一轮中间切

第 5 步只切在用户消息上。要是最近的一轮本身就很长，比如模型一口气读了二十个文件，这一轮就大过 `KeepRecentTokens`，切分点只能落在这一轮的开头，整轮原样留下，能摘要的只有更早的部分。要是连这一轮都装不下窗口，压缩就帮不上了。

切在一轮中间的助手消息上，调用和结果不会被拆开（试验 2 里 `keep 0` 那行就切在助手消息上），可这一轮的开头，用户的那句话，就进了摘要，留下的部分从半截开始，模型不知道这些工具调用是为了什么。pi 处理了这种情况，代价是另写一份摘要，对照 pi 里说。

### 旁白 3：demo 的窗口有多小

demo 为了让你聊几句就看见压缩，窗口设得极小：第三段 180，交互模式 380，系统提示词就占了 70 和 231。交互模式里压缩一次只撑两句。`afz` 默认的窗口是 128000，阈值 111616，压缩后留下两万个 token 的原文，加上几百个 token 的摘要和系统提示词，离阈值还远，压缩一次能撑很久。

## 对照 pi

压缩对照的是 pi 的 [`compaction.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L1) 和文档 [`docs/compaction.md`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/compaction.md#L1)，压缩记录对照 `session-manager.ts`，检查时机对照 `agent-session.ts`。下面每一条都对着 `v1.7.0` 的源码。

**阈值和默认值相同。** pi 的 [`shouldCompact`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L267) 判断的就是[估算大于窗口减去 `reserveTokens`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L269)，[默认值](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L126)是 `reserveTokens` 16384、`keepRecentTokens` 20000，另有一个 `enabled` 开关。文档说 `reserveTokens` [只决定什么时候开始压缩](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/compaction.md#L35)。窗口大小 pi [取自模型](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L833)，我们没有模型目录，就用环境变量。

**估算的办法相同。** [`estimateContextTokens`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L196) 取最后一条有效用量，加上它后面每条消息的估算；一条用量都没有时全部靠估算。[`getAssistantUsage`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L148) 跳过 `aborted`、`error` 和用量全为 0 的回答，和我们的 `reportsUsage` 一样。单条消息的估算 [`estimateTokens`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L298) 也是字符数除以 4 向上取整，注释说它[偏保守，会估多](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L296)。

**过期的用量 pi 也不信。** [`estimateProjectedContextTokens`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L227) 的注释是[不信任最近一次编辑或压缩前记下的用量](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L226)：用量所在的记录早于最近的压缩记录时，[整段改用估算，系统消息也估进去](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L256)。pi 的压缩前估算 [`tokensBefore`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L886) 就用它。这和试验 5 的两处修正是同一个想法。

**切分点：pi 能切在助手消息上，也就是一轮中间。** pi 的合法切分点 [`isCutPointMessage`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L353) 包括用户消息和助手消息，[工具结果不行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L362)，文档写的是[永远不切在工具结果上，它们要和调用待在一起](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/compaction.md#L136)。切分从最新的往回累加，够了 `keepRecentTokens` 就[取这个位置或它后面最近的合法切分点](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L815)。切点不是一轮的开头时，[`isSplitTurn`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L857) 为真。文档解释了为什么要这样：通常切在两次用户消息之间，[一段超过了 `keepRecentTokens`，才切在里面的助手消息上](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/compaction.md#L104)，这时[生成两份摘要再合并](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/compaction.md#L124)：一份是更早的历史，一份是被切开的这一轮的前半段，用专门的[提示词](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L931)，合并时中间加一行 [`Turn Context (split turn)`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L1020)。这就是旁白 2 说的那种很长的一轮。我们只切在用户消息上，少了这份摘要，也就处理不了一轮本身太长的情况。

**摘要的提示词比我们的长，小节更多。** pi 的 [`SUMMARIZATION_PROMPT`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L509) 要求 `Goal`、`Constraints & Preferences`、`Progress`（下分 `Done`、`In Progress`、`Blocked`）、`Key Decisions`、`Next Steps`、`Critical Context` 六节，每节给出格式，结尾要求[原样保留文件路径、函数名和错误信息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L540)。系统提示词 [`SUMMARIZATION_SYSTEM_PROMPT`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/utils.ts#L162) 要它只输出摘要，不接着聊、不回答对话里的问题。我们的四节是从中挑出来的，提示词也短得多。

**增量摘要。** 有上次的摘要时，pi [换用 `UPDATE_SUMMARIZATION_PROMPT`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L716)，它说[上面是要并进 `<previous-summary>` 的新消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L579)，规则包括[保留上次摘要里的全部信息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L543)，把完成的事从 `In Progress` 挪到 `Done`。请求里[先是 `<conversation>`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L727)，[后是 `<previous-summary>`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L729)，顺序和我们相反。要摘要的范围也一样从上次保留的地方开始：文档说[重复压缩时，摘要的范围从上次的 `firstKeptEntryId` 起](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/compaction.md#L83)，这样上次保留下来的消息也进了这次的摘要。

**对话写成文字，工具结果截短。** pi 的 [`serializeConversation`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/utils.ts#L121) 用 `[User]:`、`[Assistant]:`、`[Assistant tool calls]:`、`[Tool result]:` 标出每段，文档说这样[模型就不会把它当成要接着聊的对话](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/compaction.md#L287)。工具结果[截到 2000 个字符](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/utils.ts#L95)，理由是 `read` 和 `bash` 的结果[通常是对话里最大的部分](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/compaction.md#L291)。我们不截，摘要请求可能比被摘要的对话还大，窗口快满时它自己也可能装不下。

**摘要失败的判断。** pi 的 [`getSummarizationFailure`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L587) 把 `error` 和 `length` 都当失败，注释说[被截断的回答只有半截，不能当成会话的检查点](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L585)；回答里有工具调用[也算失败](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L748)。

**摘要末尾的文件列表，我们没有。** pi 从被摘要的消息里的工具调用[收集读过和改过的文件](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L60)，并接上上次压缩记下的列表，最后[接在摘要后面](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L1046)，写成 [`<read-files>` 和 `<modified-files>`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/utils.ts#L78) 两段。列表由程序生成，不靠模型记得，压缩几次都不丢。我们只在提示词里请模型留下文件名。

**摘要消息的前缀逐字相同。** pi 的 [`COMPACTION_SUMMARY_PREFIX`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/messages.ts#L11) 就是 `The conversation history before this point was compacted into the following summary:` 加 `<summary>`，后缀是 `</summary>`；`convertToLlm` 把 `compactionSummary` [转成一条用户消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/messages.ts#L185)。

**压缩记录多几个字段。** pi 的 [`CompactionEntry`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L91) 有 `summary`、`firstKeptEntryId`、`tokensBefore`，还有扩展自用的 `details`（文件列表就存在这里）、写摘要花掉的 `usage`、扩展提供摘要时的 `fromHook`，以及压缩时的系统提示词 `systemMessage`。[`appendCompaction`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1283) 和我们一样挂在叶子下面。重建对话的 [`buildContextEntries`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L476) 也是取路径上最后一条压缩记录，[接上从 `firstKeptEntryId` 起的记录](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L503)，再接上压缩之后的。不同的是 pi 不在加载时检查 `firstKeptEntryId`：路上找不到它时，压缩前的记录一条都不接。原始记录 pi 也都留着：[`appendCompaction`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1282) 只是在叶子下面追加一条，写入时[把它加到已有的记录后面](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1205)，不删任何一条。

**pi 没有我们那两条检查。** pi 读压缩设置时只要求 `reserveTokens`、`keepRecentTokens` [是非负整数](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/settings-manager.ts#L868)，不拿它们和窗口比，所以不挡「窗口不大于两者之和」的设置。压缩时 pi [先写下压缩记录](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3021)，[然后才估压缩后的大小](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3024)，交给事件报告，不和压缩前比，摘要比原文长也照样记下。防止接连压缩，pi 靠的是另外两处：自动检查时[跳过比最近一次压缩还早的回答](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3137)，不让过期的用量再触发一次；路径上最后一条已经是压缩记录时，[`prepareCompaction` 不再准备新的压缩](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L865)。

**pi 检查自动压缩的时机有三处，我们只有一处。** 一是一次运行里、工具执行完、下一次请求模型前，[`_compactBeforeNextAssistantResponse`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L841)，文档说[多轮运行中，工具结果加进来以后、下一次回答开始前检查](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/compaction.md#L37)；二是新的用户消息发出前，[`_prepareRun` 里检查](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2016)，对应我们的 `compactIfFull`；三是一次运行结束以后，[`_handlePostAgentRun` 里检查](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2093)。第一处正是第 9 步说的情形：一次运行里连着读十几个文件，等不到下一句话，窗口在运行中途就满了。这一章只做了第二处。

**自动压缩失败、被取消。** pi 失败时同样不挡住后面的事，发的是一个带 [`Auto-compaction failed: …`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3390) 的 `compaction_end`，我们分成了 `compaction_end` 和 `compaction_failed` 两个事件。pi 在压缩时[把 Esc 换成取消压缩](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L3899)，[`_prepareRun` 不看压缩的结果](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2016)，取消的只是压缩；我们的 Ctrl+C 连这句话一起取消。

**`/compact` 的说明。** pi 的交互模式认 [`/compact` 和 `/compact ` 开头的输入](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L3522)，后面的文字去掉首尾空白，作为说明交给 `compact`；说明[接在提示词后面，前缀 `Additional focus:`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L718)，和我们一样。不同的是运行中：pi 的 [`compact` 第一件事是中止当前运行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2939)，我们印一句「运行中不能用这条命令」。

**接口说「装不下了」时，压缩再重试，留到第 12 章。** pi 的文档说，接口报上下文溢出，或者回答过早以 `length` 结束时，[可以压缩一次再重试](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/compaction.md#L39)。各家接口报溢出的文字不一样，pi 收集了一长串，比如 Anthropic 的 [`prompt is too long: 213462 tokens > 200000 maximum`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/overflow.ts#L11)、OpenAI 的 [`Your input exceeds the context window of this model`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/overflow.ts#L13)。我们的估算再准，也有估错的时候，开头说的「接口拒绝这次请求」仍会发生。在我们的客户端里，它是一条以 `error` 结束的回答，文字以 `openai: HTTP` 和状态码开头，后面是接口返回的正文。下一章接住它。

## 你现在手里有什么

回到开头：模型不记得对话，每次请求都从头发一遍，窗口满了就发不出去。现在会话会估算有多满，快满时把早先的对话换成一份摘要，最近的原文照旧，模型照样能接着聊。被换掉的记录还在文件里，重开文件得到同样的对话。

具体到代码，你手里有：

- `harness.CompactionSummaryMessage`：摘要消息，发给模型时是一条带固定开头的用户消息。
- 会话文件里的压缩记录：`summary`、`firstKeptEntryId`、`tokensBefore`；`BuildContext` 用最后一条压缩记录拼出对话，加载时检查 `firstKeptEntryId` 在路上。
- `EstimateContextTokens`：最后一次用量加后面的字符数 / 4；会话自己的估算再去掉过期的用量、补上系统提示词。
- `FindCutPoint`：只切在用户消息上，留下至少 `KeepRecentTokens`。
- `Summarize`：把对话写成文字，要一份四节的摘要，可以带上次的摘要和你的说明；出错、中断、截断、空白都返回 `summarize: ` 开头的错误。
- `AgentSession.Compact`、开始运行前的自动压缩，事件 `compaction_end` 和 `compaction_failed`；压缩不会让对话变小时返回 `ErrCompactionNotSmaller`，什么都不记；`agent.AgentEvent` 只剩 `Type()`，上层可以加自己的事件。
- 窗口必须大于 `ReserveTokens` 加 `KeepRecentTokens`，`CreateAgentSession` 和 `afz` 都检查。
- 交互模式的 `/compact [说明]`，print 模式在标准错误上的一行，`afz` 的 `AFZ_CONTEXT_WINDOW`。

估算总有不准的时候，接口也会因为别的原因出错：限流、服务暂时不可用，回答写到一半被截断。下一章处理出错与重试：哪些错误值得再试一次，等多久，上下文溢出时先压缩再重试。

## 这一章的文件

```changes
M agent/event.go
M cmd/afz/main.go
M cmd/afz/main_test.go
M demo/main.go
M harness/agent_session.go
M harness/agent_session_test.go
A harness/compaction.go
A harness/compaction_test.go
A harness/event.go
A harness/event_test.go
M harness/messages.go
M harness/messages_test.go
M harness/session_manager.go
M harness/session_manager_test.go
M modes/interactive.go
M modes/interactive_test.go
M modes/json.go
M modes/json_test.go
M modes/print.go
M modes/print_test.go
```

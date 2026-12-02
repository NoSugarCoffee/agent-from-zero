# 第 8 章 会话文件：存下来，接着聊，换条路走

第 7 章的 `afz` 已经能在终端里一句一句地聊了。可你退出再启动，问一句「刚才那个文件改好了吗？」，它一个字都不记得。对话只在 `Agent` 的内存里，进程一退出就没了。

存下来以后，马上还有两个需求。一是接着聊：下次启动时把上次的对话原样接上。二是回到之前的某一步，换个问法重来，而且原来那条路不能丢，说不定待会儿还要回去。

![一根很长的晾衣绳上夹着四张大纸条，依次写着 user、assistant、toolResult、assistant，小小的铁头站在凳子上，把第五张纸条夹在绳子末尾](illustration/01-pin-it-to-the-line.png)

这一章做完，你手里有一个会话文件（session file）：每条消息结束的那一刻追加一行，进程被杀通常只坏最后一行。`afz -c` 接着上次的对话聊，交互模式里 `/tree` 画出整段对话，`/branch 2` 从第 2 条记录换一条路走。代码已经写好了，先跑起来：

```
cd chapters/08-sessions
go run ./demo
```

```demo
== 第一次运行 ==
会话文件：
{"type":"session","version":1}
{"type":"message","id":"1","parentId":null,"message":{"role":"user","text":"hello.sh 是做什么的？"}}
{"type":"message","id":"2","parentId":"1","message":{"role":"assistant","content":[{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"hello.sh\"}"}],"stopReason":"toolUse","usage":{"input":235,"output":5}}}
{"type":"message","id":"3","parentId":"2","message":{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"echo hello\n","isError":false}}
{"type":"message","id":"4","parentId":"3","message":{"role":"assistant","content":[{"type":"text","text":"hello.sh 只有一行：echo hello，运行它会打印 hello。"}],"stopReason":"stop","usage":{"input":238,"output":10}}}

== 退出，再启动，继续 ==
模型这一次收到了 5 条消息：user、assistant、toolResult、assistant、user

== 从较早的记录分支 ==
回到第一轮的最后一条助手消息（记录 4），换一个问题。
1 user: hello.sh 是做什么的？
2 assistant: [read]
3 toolResult: echo hello
4 assistant: hello.sh 只有一行：echo hello，运行它会打…
├─ 5 user: 怎么运行它？
│  6 assistant: 在终端里输入 sh hello.sh。
└─ 7 user: 能让它打印「你好」吗？
   8 assistant: 可以，把 echo hello 改成 echo 你好。 ←
```

## 一起读这三段

demo 在一个临时目录里放了 `hello.sh`，用假模型跑了三段。三段用的是同一个会话文件，它也在这个临时目录里，demo 结束时连目录一起删掉。

### 第一次运行：一条消息一行

第一段问「hello.sh 是做什么的？」，模型调用 `read` 读文件，再回答。跑完以后，demo 把会话文件原样打印出来，一共 5 行，每行是一个 JSON 对象。

第一行 `{"type":"session","version":1}` 是会话头（header），说明这是一个会话文件，格式是第 1 版。

后面每行装一条消息，这样的一行叫一条记录（entry）。记录里 `message` 的写法你在第 7 章的 JSON 模式里见过，是同一种。

4 条记录正好是这一轮的 4 条消息：用户的问题，带工具调用 `call_1` 的助手消息，工具结果，最后的回答。`usage` 里的 235 和 238 是假模型数出来的，不用管。

每条记录比消息多两个字段。`id` 是记录的编号，从 `"1"` 数到 `"4"`。`parentId` 写的是它挂在哪条记录下面，这一段里每条都挂在前一条下面：记录 2 的 `parentId` 是 `"1"`，记录 3 的是 `"2"`，记录 4 的是 `"3"`。第一条上面什么都没有，写的是 `null`。

### 退出，再启动，继续

第二段模拟退出再启动。demo 扔掉第一段的 `AgentSession`，只拿着文件路径重新打开，新建一个 `AgentSession`，问「怎么运行它？」。

模型收到了 5 条消息：前 4 条是第一段的那一轮，第 5 条是新问题。前 4 条是从哪儿来的？从文件里读回来的。第一段的对象一样都没留下，带过来的只有那个文件。

### 从较早的记录分支

第三段，demo 回到记录 4，也就是第一轮的最后一条助手消息，问了另一个问题「能让它打印「你好」吗？」，然后打印整段对话的树。一条记录一行，格式是 `编号 角色: 开头的 30 个字`。带工具调用的助手消息，在文字后面加上方括号括起来的工具名；记录 2 没有文字，只剩一个 `[read]`。

看记录 4 下面。它有两个孩子：`5 user: 怎么运行它？` 是第二段问的，`7 user: 能让它打印「你好」吗？` 是刚才问的。也就是说，记录 7 的 `parentId` 是 `"4"`，不是上一条的 `"6"`。原来那条路 5、6 还在，新的路 7、8 从记录 4 岔出去，这就是分支（branch）。

![一根挂在钉子上的绳子夹着纸条，到 4 号纸条往下分成两根：原来的灰绳还挂着 5 和 6，铁头在 4 号下面系了一根红绳，正把 7 号纸条夹上去](illustration/02-tie-a-new-string.png)

最后一行结尾的 ` ←` 标出叶子（leaf），下一条消息会挂在它下面。发给模型的对话，就是从叶子沿着 `parentId` 一路往上走到根，再倒过来。现在叶子是 8，对话就是 1、2、3、4、7、8，5 和 6 不在里面。

![左边是 demo 跑完三段后的会话文件，每条记录有一个箭头指向它的 parentId，7 号的箭头越过 6 和 5 指向 4；右边是逐行对齐的树，红色标出从叶子 8 走到根 1 的那条路，铁头指着叶子](diagram/file-and-tree.svg)

## 动手改五次

前三个试验需要一个留在磁盘上的会话文件，可 demo 结束时会删掉临时目录。所以先改 `demo/main.go` 的两处：把会话文件放在当前目录，第一段跑完就返回。

```diff
-	path := filepath.Join(dir, "sessions", "demo.jsonl")
+	path := "demo.jsonl"
```

```diff
 	fmt.Println("会话文件：")
 	os.Stdout.Write(data)
+	return nil
```

`return nil` 后面的代码执行不到了，Go 照样编译。前三个试验都在这份改动上做，做完用 `git checkout demo/main.go` 改回去，再删掉 `demo.jsonl`。

### 试验 1：进程退出了，文件还在

运行 `go run ./demo`，输出就是 demo 的第一段。程序退出以后，看看当前目录：

```
cat demo.jsonl
```

```
{"type":"session","version":1}
{"type":"message","id":"1","parentId":null,"message":{"role":"user","text":"hello.sh 是做什么的？"}}
{"type":"message","id":"2","parentId":"1","message":{"role":"assistant","content":[{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"hello.sh\"}"}],"stopReason":"toolUse","usage":{"input":235,"output":5}}}
{"type":"message","id":"3","parentId":"2","message":{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"echo hello\n","isError":false}}
{"type":"message","id":"4","parentId":"3","message":{"role":"assistant","content":[{"type":"text","text":"hello.sh 只有一行：echo hello，运行它会打印 hello。"}],"stopReason":"stop","usage":{"input":238,"output":10}}}
```

进程没了，对话还在。再运行一次 `go run ./demo`，这回文件已经存在。打印出来的文件有 9 行，前 5 行和上面一样，后面多了 4 行：

```
{"type":"message","id":"5","parentId":"4","message":{"role":"user","text":"hello.sh 是做什么的？"}}
{"type":"message","id":"6","parentId":"5","message":{"role":"assistant","content":[{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"hello.sh\"}"}],"stopReason":"toolUse","usage":{"input":252,"output":5}}}
{"type":"message","id":"7","parentId":"6","message":{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"echo hello\n","isError":false}}
{"type":"message","id":"8","parentId":"7","message":{"role":"assistant","content":[{"type":"text","text":"hello.sh 只有一行：echo hello，运行它会打印 hello。"}],"stopReason":"stop","usage":{"input":255,"output":10}}}
```

文件没有被覆盖，新的一轮接在后面：记录 5 的 `parentId` 是 `"4"`，编号接着往下数。`input` 比第一次大，因为模型这次还收到了上一轮的 4 条消息。删掉 `demo.jsonl`，做下一个。

### 试验 2：最后一行写到一半

进程可能在任何时候被杀，也包括正往文件里写一行的时候。我们手动造一个这样的文件。先运行 `go run ./demo` 得到一个新的 `demo.jsonl`，再把最后一行从 `"content"` 起删掉，连同结尾的换行。用编辑器删可以，用下面这条命令也可以：

```
perl -0pi -e 's/"content".*\n\z//' demo.jsonl
tail -n 2 demo.jsonl
```

```
{"type":"message","id":"3","parentId":"2","message":{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"echo hello\n","isError":false}}
{"type":"message","id":"4","parentId":"3","message":{"role":"assistant",
```

最后一行只剩半截，结尾也没有换行。再运行 `go run ./demo`，打印出来的文件是：

```
{"type":"session","version":1}
{"type":"message","id":"1","parentId":null,"message":{"role":"user","text":"hello.sh 是做什么的？"}}
{"type":"message","id":"2","parentId":"1","message":{"role":"assistant","content":[{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"hello.sh\"}"}],"stopReason":"toolUse","usage":{"input":235,"output":5}}}
{"type":"message","id":"3","parentId":"2","message":{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"echo hello\n","isError":false}}
{"type":"message","id":"4","parentId":"3","message":{"role":"assistant",
{"type":"message","id":"4","parentId":"3","message":{"role":"user","text":"hello.sh 是做什么的？"}}
{"type":"message","id":"5","parentId":"4","message":{"role":"assistant","content":[{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"hello.sh\"}"}],"stopReason":"toolUse","usage":{"input":242,"output":5}}}
{"type":"message","id":"6","parentId":"5","message":{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"echo hello\n","isError":false}}
{"type":"message","id":"7","parentId":"6","message":{"role":"assistant","content":[{"type":"text","text":"hello.sh 只有一行：echo hello，运行它会打印 hello。"}],"stopReason":"stop","usage":{"input":245,"output":10}}}
```

文件照样打开了。半截的那行还留在原处，打开时被跳过，读回来的是记录 1 到 3，丢的只有写坏的那条回答。新的记录另起了一行；要是它直接接在半截后面，两行粘成一行，新写的这条也读不回来了，第 3 步会看到防住这件事的代码。编号 `4` 又用了一次，因为半截那行没读出来，程序不知道 4 用过。

![晾衣绳上前三个夹子已经空了，1、2、3 三张完整的纸条进了铁头脚边的篮子，最后一个夹子上挂着撕掉下半截的 4 号纸条，铁头朝它摆手不要](illustration/03-skip-the-torn-slip.png)

这就是一行一条记录、只往后追加的好处：写好的行再也不会被碰，坏的最多是正在写的最后一行。要是每存一次都把整个文件重写一遍，进程死在重写的半路上，丢的就是整段对话。删掉 `demo.jsonl`。

### 试验 3：工具跑着的时候被杀

还有一种更麻烦的死法：模型已经交出了工具调用，工具还没跑完，进程就没了。文件里有工具调用，却没有它的结果。再运行一次 `go run ./demo`，然后只留文件的前 3 行：

```
perl -ni -e 'print if $. <= 3' demo.jsonl
```

现在文件的最后一条记录是带 `call_1` 的助手消息。再运行 `go run ./demo`，打印出来的文件是：

```
{"type":"session","version":1}
{"type":"message","id":"1","parentId":null,"message":{"role":"user","text":"hello.sh 是做什么的？"}}
{"type":"message","id":"2","parentId":"1","message":{"role":"assistant","content":[{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"hello.sh\"}"}],"stopReason":"toolUse","usage":{"input":235,"output":5}}}
{"type":"message","id":"3","parentId":"2","message":{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"No result: the session ended before this tool finished.","isError":true}}
{"type":"message","id":"4","parentId":"3","message":{"role":"user","text":"hello.sh 是做什么的？"}}
{"type":"message","id":"5","parentId":"4","message":{"role":"assistant","content":[{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"hello.sh\"}"}],"stopReason":"toolUse","usage":{"input":253,"output":5}}}
{"type":"message","id":"6","parentId":"5","message":{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"echo hello\n","isError":false}}
{"type":"message","id":"7","parentId":"6","message":{"role":"assistant","content":[{"type":"text","text":"hello.sh 只有一行：echo hello，运行它会打印 hello。"}],"stopReason":"stop","usage":{"input":256,"output":10}}}
```

记录 3 是新的：一条出错的工具结果，`toolCallId` 是 `call_1`，文字说会话在这个工具跑完之前就结束了。新的问题挂在它下面。

为什么要补这一条？第 5 章说过，模型接口要求一个工具调用后面跟着它的结果。不补的话，这个文件以后每次打开、每次提问，发出去的对话里都有一个没有结果的 `call_1`，每次都会被拒绝。所以打开会话时先补上，补的结果和别的记录一样写进文件。改回 `demo/main.go`，删掉 `demo.jsonl`。

![晾衣绳上最后一张纸条挂着写有 call_1 的小牌子，后面空着，铁头站在凳子上把一张虚线框、写着 isError 的纸条夹在它旁边](illustration/04-answer-the-call.png)

### 试验 4：在交互模式里分支

剩下两个试验用交互模式，`demo/main.go` 不用改。交互模式的会话只在内存里，`/tree` 和 `/branch` 一样能用。运行 `go run ./demo -i`，然后依次：

1. 输入 `你好`，等回答说完；
2. 输入 `hello.sh 里是什么？`，等它读完文件、回答完；
3. 输入 `/tree`，再输入 `/branch 2`。

下面是我们这边的屏幕：

```
== 交互模式（假模型，会话只在内存里，可以试 /tree 和 /branch <id>）==
> 你好
你好！我是离线的演示模型，回答都是写好的，每一小段之间会停一会儿，好让你来得及动手。趁我还在说，输入一行再回车，试试插话：它会在这一轮结束后送到。也可以按 Ctrl+C 打断我，打断之后还能接着聊。
> hello.sh 里是什么？
[工具] read {"path":"hello.sh"}
[结果] echo hello
看过了：hello.sh 只有一行，内容是 echo hello，运行它会在终端打印 hello。刚才的 [工具] 和 [结果] 两行，就是我调用 read 工具读文件、拿回结果的过程。读完之后，我才根据结果写出这段回答。
> /tree
1 user: 你好
2 assistant: 你好！我是离线的演示模型，回答都是写好的，每一小段之间会停一…
3 user: hello.sh 里是什么？
4 assistant: [read]
5 toolResult: echo hello
6 assistant: 看过了：hello.sh 只有一行，内容是 echo hel… ←
> /branch 2
(已回到 2)
1 user: 你好
2 assistant: 你好！我是离线的演示模型，回答都是写好的，每一小段之间会停一… ←
3 user: hello.sh 里是什么？
4 assistant: [read]
5 toolResult: echo hello
6 assistant: 看过了：hello.sh 只有一行，内容是 echo hel…
```

两轮对话是 6 条记录，排成一列，叶子在 6。`/branch 2` 之后，树一点没变，只有 ` ←` 从 6 挪到了 2。分支本身什么都不写，它只是挪了叶子。

接着输入 `换个话题：你能做什么？`，等回答说完，再输入 `/tree`：

```
> 换个话题：你能做什么？
写好的回答用完了，下一句会从头开始。顺便说一下：插话会排在队列里，等这一轮结束再送到；Ctrl+C 只打断当前这次回答，不会退出程序；空闲时再按一次 Ctrl+C，或者输入 /quit，才会结束。
> /tree
1 user: 你好
2 assistant: 你好！我是离线的演示模型，回答都是写好的，每一小段之间会停一…
├─ 3 user: hello.sh 里是什么？
│  4 assistant: [read]
│  5 toolResult: echo hello
│  6 assistant: 看过了：hello.sh 只有一行，内容是 echo hel…
└─ 7 user: 换个话题：你能做什么？
   8 assistant: 写好的回答用完了，下一句会从头开始。顺便说一下：插话会排在队… ←
```

假模型的台词用完了，这句回答的是「写好的回答用完了」，它不看你问了什么，不要紧，这里要看的是树。新问题成了记录 7，挂在 2 下面，树在 2 那里岔开了。注意 3 到 6 这一段没有越排越靠右：只有一个孩子的记录，孩子和它排在同一列，只有岔开的地方才缩进。

### 试验 5：分支到工具调用上

接着上面，输入 `/branch 4`，再输入 `/quit` 退出。记录 4 是那条调用 `read` 的助手消息：

```
> /branch 4
[出错] harness: cannot branch to entry 4: tool call call_1 (read) in entry 4 has no result on the way there; branch to entry 5 instead
> /quit
```

被拒绝了。叶子要是停在 4，下一个问题会挂在 4 下面，发出去的对话就是「调用 `read`」后面紧跟一个新问题，`call_1` 没有结果，又是试验 3 那种会被模型接口拒绝的请求。所以 `Branch` 不让叶子落在工具调用和它的结果之间，报错里还告诉你可以改从记录 5 分支，那是 `call_1` 的结果。

## 现在把它写出来

代码在 `chapters/08-sessions`，它是第 7 章的完整拷贝，加上这一章动过的文件，清单在最后。我们从下往上写：先让消息能从 JSON 读回来，再写管文件和树的 `SessionManager`，然后把它接到第 6 章的 `AgentSession` 上，最后是交互模式的两条命令和 `afz` 的开关。

### 第 1 步：把消息读回来（`ai/json.go`）

第 7 章给三种消息写了 `MarshalJSON`，能写不能读。读回来的难处在于，拿到一行 JSON 时还不知道它是哪种消息，得先看 `role`。`UnmarshalMessage` 先只解出 `role`：

```go
func UnmarshalMessage(data []byte) (Message, error) {
	var head struct {
		Role Role `json:"role"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("ai: decode message: %w", err)
	}
	switch head.Role {
	case RoleUser:
	// ...
```

`json.Unmarshal` 遇到结构体里没有的字段就跳过，所以 `head` 只拿到 `role`。然后按 `role` 选结构体，把同一份 `data` 再解一遍。

助手消息里面还有一层：`content` 里每个块可能是文字，也可能是工具调用，同样要先看 `type`。所以读的时候，`content` 先不解：

```go
type assistantReadWire struct {
	Content      []json.RawMessage `json:"content"`
	StopReason   StopReason        `json:"stopReason"`
	ErrorMessage string            `json:"errorMessage"`
	Usage        usageWire         `json:"usage"`
}
```

`json.RawMessage` 就是一段原样的 JSON 字节。解到这个类型的字段，`json.Unmarshal` 不往里看，把那一段字节原封不动地存下。`unmarshalContent` 再对每一段做同样的事：先解出 `type`，是 `"text"` 就解成 `TextContent`，是 `"toolCall"` 就解成 `ToolCall`，别的返回错误。

`arguments` 在文件里是一个字符串，装着模型发来的原文，读回来原样放进 `ToolCall.Arguments`。第 3 章说过，模型给的参数可能不是合法的 JSON，`{"pa` 也得能原样存、原样读。`TestUnmarshalMessageRoundTrips` 就拿一个参数是 `{"pa` 的工具调用写进去再读出来，检查两边一模一样。

### 第 2 步：记录和树（`harness/session_manager.go`）

一条记录在内存里是这样的：

```go
type SessionEntry struct {
	ID       string
	ParentID string // "" for an entry without a parent
	Message  agent.AgentMessage
}
```

写进文件时换一个结构体，因为第一条记录的 `parentId` 要写成 `null`：

```go
// entryLine is an entry as it is written. ParentID is a pointer so a root entry writes null.
type entryLine struct {
	Type     string     `json:"type"`
	ID       string     `json:"id"`
	ParentID *string    `json:"parentId"`
	Message  ai.Message `json:"message"`
}
```

`*string` 是指向字符串的指针。指针是 `nil` 时，`json` 写出 `null`；不是 `nil` 时，写出它指着的字符串。`Message` 字段的类型是接口 `ai.Message`，`json` 编码时会调用里面那条消息自己的 `MarshalJSON`，所以 `message` 里的写法和第 7 章一样。

管一个会话的是 `SessionManager`：

```go
type SessionManager struct {
	path string // "" for an in-memory session

	mu      sync.Mutex
	entries []SessionEntry
	index   map[string]int // entry ID → position in entries
	leafID  string
	lastID  int
	// onDisk: the header is in the file, so the next write appends one line.
	onDisk bool
	// tornTail: the file ends without a newline, the rest of a write that did not finish.
	tornTail bool
	// ...
}
```

`entries` 按文件里的顺序存着所有记录，`index` 从编号查到它在 `entries` 里的位置。`leafID` 是叶子，`lastID` 是用过的最大编号，下一条记录的编号就是它加一。`onDisk` 和 `tornTail` 第 3 步用。`path` 是空字符串时，这是一个只在内存里的会话（`InMemorySession()`），交互模式的 demo 用的就是它，什么都不写。省掉的最后一个字段是给测试换掉打开文件的函数用的。

`mu` 这把锁为什么要有，第 7 步再说。

### 第 3 步：追加一行（`harness/session_manager.go`）

`AppendMessage` 把一条消息挂在叶子下面：

```go
func (m *SessionManager) AppendMessage(message agent.AgentMessage) (SessionEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := SessionEntry{ID: strconv.Itoa(m.lastID + 1), ParentID: m.leafID, Message: message}
	// The tree changes only after the line is written, so a failed write leaves it as it was.
	if m.path != "" {
		if err := m.writeLocked(entry); err != nil {
			return SessionEntry{}, err
		}
	}
	m.addLocked(entry)
	m.leafID = entry.ID
	return entry, nil
}
```

第 4 行定下新记录的编号和父亲：编号是 `lastID` 加一，父亲是当前的叶子。注释说了顺序：先写文件，写成了才改内存里的树，然后新记录成为叶子。写失败时直接返回，树还是原来的样子。要是反过来先改树，写失败的记录就留在了内存里，后面的记录会挂在它下面，可文件里根本没有它。

`writeLocked` 先把要写的字节准备好：

```go
	var buf bytes.Buffer
	flags := os.O_WRONLY | os.O_APPEND
	if !m.onDisk {
		if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
			return fmt.Errorf("harness: create the session directory: %w", err)
		}
		flags |= os.O_CREATE
		encodeLine(&buf, headerLine{Type: "session", Version: SessionVersion})
	} else if m.tornTail {
		// Without it the new line would continue the half line and both would be lost.
		buf.WriteByte('\n')
	}
```

文件还不存在（`!m.onDisk`）时，先建好目录，这一次连会话头一起写。所以打开一个新会话不会马上建文件，一句话没说就退出，磁盘上什么都不留；第一条消息存进来时，会话头和它一起出现。文件结尾是半行（`tornTail`）时，先补一个换行。试验 2 里新记录能另起一行，靠的就是第 11 行。

然后把这条记录编码成一行，加到 `buf` 后面，打开文件，一次写出去：

```go
	f, err := m.openFile(m.path, flags, 0o644)
	if err != nil {
		return fmt.Errorf("harness: append to the session file: %w; check that the file and its directory are writable", err)
	}
	n, err := f.Write(buf.Bytes())
```

`m.openFile` 平时就是 `os.OpenFile`。它的第二个参数是几个标志按位或起来的：`O_WRONLY` 只写，`O_CREATE` 文件不存在就建，`O_APPEND` 每次写都写到文件末尾。有了 `O_APPEND`，写的位置由系统在每次写之前定到当时的末尾，代码里不用自己找位置，也不会盖住已经写好的行。最后的 `0o644` 是新建文件时的权限，`0o` 开头是八进制数。

`n` 是实际写进去的字节数。写失败时，这一行可能已经写进去一部分，这种情况旁白 1 再说。

### 第 4 步：读回来（`harness/session_manager.go`）

`OpenSession(path)` 读整个文件，交给 `load`。文件不存在不算错，那是一个新会话，第一次 `AppendMessage` 才建文件。

`load` 先检查第一行是不是会话头，`version` 是不是比程序认识的大。再做一次试验：把「动手改五次」开头那两处改动做上，运行 `go run ./demo` 得到一个 `demo.jsonl`，把它的第一行改成 `"version":2`，再运行：

```
perl -pi -e 's/"version":1/"version":2/ if $. == 1' demo.jsonl
go run ./demo
```

```
== 第一次运行 ==
harness: session file demo.jsonl: line 1: written in session format version 2, and this program reads up to version 1; open it with a newer afz
exit status 1
```

更新的格式里可能有这个程序不懂的东西，硬读下去只会读错，所以直接拒绝，告诉你换新版的 `afz`。会话头里写版本号，就是为了这一刻。最后一行 `exit status 1` 是 `go run` 打印的退出码。改回 `demo/main.go`，删掉 `demo.jsonl`。

然后一行一行读记录：

```go
	for i, line := range lines[1:] {
		lineNo := i + 2
		var head struct {
			Type string `json:"type"`
		}
		// A line that is not JSON is the half line of a write that did not finish.
		if len(line) == 0 || json.Unmarshal(line, &head) != nil {
			continue
		}
		if head.Type != "message" {
			return fmt.Errorf("line %d: unknown entry type %q; this program knows only message entries", lineNo, head.Type)
		}
```

不是 JSON 的行跳过，注释说了原因：那是没写完的半行，试验 2 的半截就是在第 8 行被跳过的。`type` 不是 `"message"` 的记录则返回错误，写明第几行。它是一行完整的 JSON，不是写坏的半行，而是这个程序不认识的记录，和版本号太大一样，不硬读。

这行之后，`decodeEntry` 解出整条记录：编号得是从 1 起的十进制数，不能重复，`parentId` 得指向前面已经读过的记录，最后用第 1 步的 `UnmarshalMessage` 解出消息。全部读完，叶子是文件里的最后一条记录。分支之后又追加过记录的话，最后一条就是最新追加的那条，所以重新打开时，叶子正好停在上次聊到的地方。反过来，`/branch` 之后一句没说就退出，挪叶子这件事没有写进文件，重新打开时叶子回到文件的最后一条，那次分支就丢了。

### 第 5 步：从叶子走到根（`harness/session_manager.go`）

发给模型的对话，是从根到叶子这条路上的消息。`pathLocked` 从一条记录出发，一路找父亲：

```go
func (m *SessionManager) pathLocked(id string) []SessionEntry {
	var path []SessionEntry
	for id != "" {
		entry := m.entries[m.index[id]]
		path = append(path, entry)
		id = entry.ParentID
	}
	slices.Reverse(path)
	return path
}
```

走到 `ParentID` 是空字符串的那条，就到根了。走的方向是从叶子到根，`slices.Reverse` 再倒过来，变成从根到叶子。`BuildContext` 拿叶子调用它，取出每条记录的消息。demo 的第二段，模型收到的那 5 条消息，前 4 条就是这么来的。

每条记录只记着自己的父亲，所以一个文件装得下一整棵树：岔出去的路不用复制前面的记录，只要新记录的 `parentId` 指向岔开的那一条。

分支也就简单了。`Branch(id)` 检查一下 `id`，把 `leafID` 改成它，不写文件。试验 4 里 `/branch 2` 之后树一点没变，就是这个原因。下一次 `AppendMessage` 时，新记录挂在 2 下面，写进文件的也只是普通的一行。

### 第 6 步：叶子不能停在工具调用和结果之间（`harness/session_manager.go`）

`Branch` 检查的是试验 5 的那件事。`openCalls` 沿着路径数一遍，看哪些工具调用还没等到结果：

```go
	for _, entry := range path {
		switch m := entry.Message.(type) {
		case ai.AssistantMessage:
			// The loop never runs the calls of a failed or aborted answer and the
			// provider leaves that answer out of requests, so its calls wait for nothing.
			if m.StopReason == ai.StopReasonError || m.StopReason == ai.StopReasonAborted {
				continue
			}
			for _, call := range m.ToolCalls() {
				open = append(open, openCall{entryID: entry.ID, call: call})
			}
		case ai.ToolResultMessage:
			open = slices.DeleteFunc(open, func(c openCall) bool { return c.call.ID == m.ToolCallID })
		}
	}
```

遇到助手消息，把它的工具调用都记下；遇到工具结果，把对应的调用划掉。走完还剩下的，就是没有结果的调用。有一种助手消息不算，注释说了：以出错或中断结束的回答，循环不会执行它的工具调用，第 5 章的 `buildOpenAIRequest` 发请求时也会去掉这条消息，它的调用不等任何结果。

路径上有没结果的调用，`Branch` 就返回试验 5 那个错误。错误里推荐的记录，是往下找到的第一条路径上所有调用都有结果的记录，试验 5 里就是 5。

### 第 7 步：在 `message_end` 时存（`harness/agent_session.go`）

`SessionManager` 能写了，还得有人在对的时候调它。第 6 章的 `SessionOptions` 里有一个必填的字段：

```go
	Session        *SessionManager // required; InMemorySession() when nothing should be saved
```

不想存就传 `InMemorySession()`，不能不传。`CreateAgentSession` 先做两件事，然后才创建 `Agent`。第一件是试验 3 的修补：`answerOpenCalls` 找出从根到叶子的路上没有结果的工具调用，按调用的顺序各存一条出错的工具结果。第二件，`Agent` 的初始对话是修补之后的 `BuildContext()`，这就是 demo 第二段接着聊的那一步。

`Agent` 创建好以后，马上订阅：

```go
	// Subscribed before anyone else can, so every other listener sees a
	// message_end whose line is already in the file.
	s.agent.Subscribe(s.save)
```

`save` 只看 `message_end`，每来一个就调 `AppendMessage`，把这条消息存进去。为什么是 `message_end`？第 5 章说过，`Agent` 正是在这个事件里把消息记进对话的，消息到这时才是完整的。用户的问题、工具结果、助手的回答，各有各的 `message_end`，所以每条消息一结束就有一行，不用等一轮做完。循环自己什么都不存，它连有没有文件都不知道。

注释说这个监听器排在所有人前面，这样别的监听器收到 `message_end` 时，这一行已经在文件里了。看一眼。这是试验，在 `demo/main.go` 第一段的 `s.Prompt` 前面登记一个监听器，每到 `message_end` 就数一下文件有几行，import 里加上 `"afz/agent"`：

```diff
+	s.Subscribe(func(e agent.AgentEvent) {
+		if e.Type() == "message_end" {
+			data, _ := os.ReadFile(path)
+			fmt.Println("message_end 时文件有", strings.Count(string(data), "\n"), "行")
+		}
+	})
 	if err := s.Prompt(context.Background(), "hello.sh 是做什么的？"); err != nil {
```

运行 `go run ./demo`，第一段的开头变成：

```
== 第一次运行 ==
message_end 时文件有 2 行
message_end 时文件有 3 行
message_end 时文件有 4 行
message_end 时文件有 5 行
会话文件：
```

后面和 demo 一样。第一个 `message_end` 是用户的问题，这时文件已经有 2 行，会话头和这个问题；之后每个 `message_end` 多一行。行就是这样一条一条多出来的。改回去。

存盘失败怎么办？`save` 记下第一个错误，调用 `Abort` 中断这次运行，这次运行后面的消息一条也不再存。接着往下跑的话，用户看到的回答都没存下来，而且它们在树里会挂到丢掉的那条记录的父亲下面，成了一段从没发生过的对话。运行结束后，`Prompt` 返回这个错误，文字以 `save session: ` 开头，`Agent` 的对话也重置回 `BuildContext()`，让内存和文件重新一致。

现在说 `SessionManager` 那把锁。`save` 是监听器，第 5 章说过，监听器跑在调用 `Prompt` 的那个 goroutine 上。第 7 章的交互模式在另一个 goroutine 上跑 `Prompt`，`RunInteractive` 的主循环则在自己的 goroutine 上调 `RenderTree` 和 `Branch`。两个 goroutine 碰同一棵树，所以 `SessionManager` 的每个方法都先上锁。`/tree` 和 `/branch` 只在空闲时能用（第 8 步），可锁不靠这个约定，谁什么时候调都不会出数据竞争。

`AgentSession` 的 `Branch` 比 `SessionManager` 的多做一件事：

```go
	messages, err := s.session.contextAt(entryID)
	if err != nil {
		return err
	}
	// Held so a run started from another goroutine cannot save its first message between the
	// two steps below, which would put it in the transcript of one path and under the leaf of the other.
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	// The transcript first: SetMessages refuses while a run is active, and the
	// leaf must then stay where that run appends.
	if err := s.agent.SetMessages(messages); err != nil {
		return err
	}
	s.session.setLeaf(entryID)
```

`contextAt` 做第 6 步的检查，拿到分支以后的那段对话。`agent/agent.go` 里的 `SetMessages` 把 `Agent` 记着的对话整个换掉，运行中调用返回 `ErrBusy`。注释说了顺序：先换对话，换成了才挪叶子；要是正好有运行在跑，`SetMessages` 拒绝，叶子留在原处，那次运行的消息照样往原来的叶子下面存。两步都拿着 `saveMu`，就是 `save` 存每条消息时拿的那把锁。不拿的话，另一个 goroutine 上的 `Prompt` 可能正好在两步之间开始：对话已经换成了分支，第一条消息却按旧叶子存进了文件，叶子再挪走，内存里的对话和文件里的路径就成了两条。拿着锁，这条消息要等叶子挪好才存，挂在分支下面，和对话一致。

### 第 8 步：`/tree` 和 `/branch`（`modes/interactive.go`）

第 7 章 `RunInteractive` 的主循环里，管这两条命令的是三个分支：

```go
			case isSessionCommand(command) && running:
				// Not steered: the model should not receive a command meant for the program.
				out.line(busyNotice)
			case command == treeCommand:
				out.text(harness.RenderTree(s.SessionManager()))
				out.prompt()
			case isSessionCommand(command):
				branch(s, out, strings.TrimSpace(strings.TrimPrefix(command, branchCommand)))
				out.prompt()
```

运行中输入这两条命令，打印 `(运行中不能用这条命令)`。注释说了为什么不当作插话：这是给程序的命令，不该送到模型那里。空闲时，`/tree` 打印 `RenderTree` 画的树，`/branch 2` 调 `AgentSession.Branch("2")`，成功打印 `(已回到 2)` 和新的树，失败打印 `[出错] ` 加原因，就是试验 4 和试验 5 看到的。

`RenderTree` 在 `harness/session_manager.go` 里，就是普通的递归：先按 `parentId` 把孩子分组，按编号排好，从根开始画。只有一个孩子时，孩子用和自己一样的前缀；有几个孩子时，每个孩子前面加 `├─ `，最后一个加 `└─ `，孩子下面的行加 `│  ` 或三个空格。试验 4 里 3 到 6 排成一列、7 前面是 `└─ `，就是这么来的。

### 第 9 步：「上次」是哪个文件（`harness/session_files.go`、`cmd/afz/main.go`）

demo 自己给了文件路径。`afz` 得自己决定会话存在哪儿，以及 `-c` 接着的「上次」是哪一个。

每个工作目录有自己的会话目录。`SessionDir` 对工作目录的完整绝对路径求 SHA-256，把结果写成 64 位十六进制目录名。`/work/a-b` 和 `/work/a/b` 因此会找到各自的会话。在 `/work/a-b` 里运行 `afz`，会话文件的路径如下。文件名里的时间是会话开始的 UTC 时刻，精确到纳秒。

```
~/.afz/sessions/812eaaeb954ad14b8dc93eec80cd38196f84eea8f6007ca945063020b6af5933/20261201T063015.482913000Z.jsonl
```

`-c` 调用 `MostRecentProjectSession`，先在当前项目的会话目录里找修改时间最新的 `.jsonl`。文件名记录创建时间，修改时间反映最近一次写入。如果这个目录里还没有会话，函数会检查旧版目录名能否唯一确定工作目录；找不到可用的会话就开始一段新对话。

`cmd/afz/main.go` 里的 `openSession` 按开关选：

```go
	switch {
	case choice.none:
		return harness.InMemorySession(), nil
	case choice.path != "":
		path := choice.path
		// Relative to the directory the agent works in, which tests set apart from the process's own.
		if !filepath.IsAbs(path) {
			path = filepath.Join(cwd, path)
		}
		return harness.OpenSession(path)
	}
```

`--no-session` 什么都不存，`--session <文件>` 用指定的文件。两个都没给时往下走：给了 `-c` 并且找到了，就打开那个文件；否则用 `NewSessionPath` 起一个新文件名。三个开关最多给一个，多给了退出码是 2。这一点不用连模型就能看到：

```
go run ./cmd/afz -c --no-session
```

```
usage: afz [-c | --session <file> | --no-session] [-p "prompt" [--mode text|json]]
exit status 2
```

`afz` 连真实模型的部分没有实际跑过。存盘和 `-c` 由 `cmd/afz/main_test.go` 用假模型测：`TestRunSavesAndContinuesASession` 先跑一次 `-p 甲`，检查临时的家目录下出现一个 `.jsonl`，再跑 `-c -p 乙`，检查模型收到了甲那一轮。

**升级后怎样接着旧会话聊？** 旧版把工作目录的分隔符换成短横线，会话头也没有记录工作目录。比如 `/work/a-b` 和 `/work/a/b` 的会话都可能存进 `--work-a-b--`。对于家目录下的多级项目路径，新版 `-c` 找不到新格式的会话时会直接开始新对话。旧文件仍然保留。要续聊，先在旧目录里选定对应的 `.jsonl`，再用 `--session` 打开它。例如：

```
afz --session ~/.afz/sessions/--work-a-b--/20261201T063015.482913000Z.jsonl
```

运行时换成你选定的实际文件路径。少数旧目录名能唯一对应工作目录，例如 `--work--` 只对应 `/work`，这种情况下 `-c` 可以自动接上旧会话。

全部改回去以后，跑一遍全部测试：

```
go test -race ./...
```

```
ok  	afz/agent	2.467s
ok  	afz/ai	1.680s
ok  	afz/cmd/afz	2.056s
?   	afz/demo	[no test files]
ok  	afz/harness	2.980s
ok  	afz/modes	4.226s
ok  	afz/replay	3.623s
ok  	afz/schema	4.505s
ok  	afz/tools	6.514s
```

耗时每次不一样。`harness/session_manager_test.go` 把这一章的几个试验固定成了测试：`TestSessionFileExactBytes` 逐字节检查文件内容，`TestSessionTornLastLine` 是试验 2，`TestSessionBranchRejectsUnknownIDAndOpenToolCalls` 是试验 5，`TestRenderTree` 逐字检查画出来的树；`harness/agent_session_test.go` 里的 `TestCreateAgentSessionAnswersUnfinishedToolCalls` 是试验 3。

## 旁白

主线走完了。下面两段是路上绕开的东西，跳过去不影响后面的章节。

### 旁白 1：写失败了，编号还能不能再用

第 3 步说，写失败时树不变。那失败的这条记录的编号，下次还能不能给别的记录？`writeLocked` 写完以后有这么几行：

```go
	if n > 0 {
		m.onDisk = true
		m.tornTail = buf.Bytes()[n-1] != '\n'
		// The whole line may be in the file even when the write reports failure
		// (a failed Close, a short write that missed only the newline). Handing
		// out its id again would put the id in the file twice, and a file with a
		// duplicate id does not load.
		id, _ := strconv.Atoi(entry.ID)
		m.lastID = max(m.lastID, id)
	}
```

只要有字节进了文件（`n > 0`），这一行就可能整行都在，比如写全了但关文件时报错，或者只差最后一个换行。注释说了后果：再把这个编号发给下一条记录，文件里就有两个同样的编号，第 4 步的 `decodeEntry` 会拒绝加载这个文件。所以编号作废，`lastID` 跳过它。同时记下文件结尾是不是半行，下次写之前补换行。

试验 2 里编号 4 却又用了一次，两件事不矛盾。那次的半行是进程上一次运行留下的，这次打开时读不出来，程序没有办法知道 4 用过；而同一次运行里自己写坏的行，程序知道。

### 旁白 2：`O_APPEND` 保证了什么，没保证什么

`O_APPEND` 保证的是位置：每次 `Write` 之前，系统把写的位置挪到文件当时的末尾。所以就算有别的程序在这期间往文件后面写了东西，我们的这一行也不会盖住它。

它不保证一次 `Write` 要么全写进去、要么一点不写。进程在写的半路上被杀，或者磁盘满了，文件里就会留下半行，试验 2 造的就是这种情况。我们的对策是事后收拾：读的时候跳过半行，下次写之前先补一个换行。

`Write` 返回也不等于数据到了磁盘上。我们写完没有调用 `f.Sync()`，数据可能还在操作系统的缓存里。进程被杀不要紧，缓存里的数据系统照样会写下去；可要是整台机器断电，丢的可能就不止最后一行了。

还有一件事这一章没做：两个 `afz` 同时打开同一个会话文件。它们各自记着自己的 `lastID`，会写出同样的编号，文件就加载不了了。平时一个会话只在一个终端里聊，现在知道有这回事就够了。

## 对照 pi

会话文件照的是 pi 的 [`packages/coding-agent/src/core/session-manager.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts)，格式写在 [`docs/session-format.md`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/session-format.md)。下面每一条都对着 `v1.7.0` 的源码。

**会话头多三个字段，版本到了 3。** pi 的会话头是 [`SessionHeader`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L43)，除了 `type` 和 `version`，还有会话的 `id`、创建时间 `timestamp` 和工作目录 `cwd`。[当前版本是 3](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L41)；文档列了[三个版本各改了什么](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/session-format.md#L22)，旧版本的文件打开时自动升级。我们只有第 1 版，碰到更新的版本就拒绝。

**pi 的记录有 11 种。** pi 的 [`SessionEntry`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L183) 是 11 种记录的联合，除了 `message`，还有换模型、压缩、分支摘要、标签等等。我们只有 `message` 一种，碰到别的就报错；第 11 章做上下文压缩时加压缩记录。

**pi 的编号是随机的。** pi 的 [`generateId`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L276) 取随机 UUID 的前 8 个十六进制字符，和已有的编号查重，试 100 次都撞上才用完整的 UUID。我们用递增的数字，`/branch 2` 敲起来方便，代价是旁白 2 那种两个进程写同一个文件的情况会撞号。pi 的源码没有写为什么选随机编号。

**pi 的每条记录带时间戳。** pi 的记录都有 [`timestamp` 字段](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L61)，`appendMessage` 里[用当前时间填上](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1231)。我们的记录没有时间。

**pi 也是第一句话才建文件。** pi 选择了等会话里出现第一条用户或助手消息才建文件，[理由写在注释里](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1172)：只有设置类记录（模型、思考级别）时留在内存里，打开 pi 不聊就退出，不会留下文件；从用户消息而不是第一条助手回答开始写，第一轮没做完时问题也已经在磁盘上。[建文件时一次写出会话头和已有的记录，之后每条记录追加一行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1184)。我们没有设置类记录，第一次 `AppendMessage` 存的就是用户的问题，效果一样。

**写失败时退回去，理由和我们一样。** pi 的 `_appendEntry` 先改内存再写文件，[写失败就把内存改回去](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1208)，注释说没写进文件的记录不能成为后面记录的父亲，不然文件里会有指向不存在的父亲的记录。我们换了个顺序，先写再改，为的是同一件事。

**坏行同样跳过，结尾同样补换行。** pi 读文件时[解析不了的行直接跳过](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L619)；读完以后，[文件结尾不是换行就补一个](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L673)，补在读的时候，我们补在下一次写之前。第一行不是会话头时，pi [把整个文件当成没有记录](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L666)，我们返回错误。

**在 `message_end` 时存。** pi 的 `AgentSession` 处理事件时，遇到 `message_end` 就[调用 `appendMessage`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1216)，用户、助手、工具结果每条一行。顺序和我们相反：pi [先把事件交给扩展和监听器](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1211)，然后才存盘。

**从叶子走到根。** pi 的 [`buildSessionPath`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L390) 从叶子沿 `parentId` 往上找，最后 `reverse`，和我们的 `pathLocked` 一样。pi 的 [`branch`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1601) 也只是挪叶子，注释写着已有的记录不会被修改或删除。文档的说法是：[记录存成一棵树，回到之前某一点，不会抹掉你离开的那条路](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/sessions.md#L38)。

**pi 有两种分支。** 第一种是 [`/tree`，在同一个文件里挪叶子](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/sessions.md#L42)，文档说适合几条相关的路放在一起，和我们的 `/branch` 是一回事。差别在选中用户消息时：pi 的 `navigateTree` [把叶子退到这条消息的父亲，把消息的文字放回输入框](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L4268)，让你改一改再发；选别的记录，叶子就停在那条记录上。第二种是 [`/fork`，从一条较早的用户消息另开一个会话](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/sessions.md#L43)，文档说适合岔出去的路要变成另一件事的时候。它调用 [`createBranchedSession`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1654)，把从根到那里的路径复制进一个新文件，新文件的会话头用 [`parentSession` 记下来源文件](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1703)。[`/clone`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/sessions.md#L44) 用的也是新文件这个办法，复制的是当前整条路。我们只做了第一种。

**pi 不拦分支，发请求时再补结果。** pi 的 `navigateTree` 开始前检查[没有在运行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L4143)、[没有在压缩](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L4146)、[目标记录存在](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L4165)，不看路径上的工具调用有没有结果，叶子可以停在工具调用上。没有结果的工具调用，由第 5 章对照 pi 里说过的那道保险处理：把对话转成请求时，[遇到新的用户消息，先给没有结果的调用补上结果](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/transform-messages.ts#L243)，文字是 [`No result provided`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/transform-messages.ts#L196)。这道保险补的是每次发出去的请求，在模型层。我们的模型层没有它，所以在会话这一层做了两件事：打开时补结果并写进文件，分支时拒绝停在工具调用上。

**会话放在哪，「上次」怎么找。** pi 的会话默认放在 [`~/.pi/agent/sessions/` 下按工作目录分的子目录里](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/sessions.md#L66)，子目录名是[工作目录去掉开头的分隔符，把 `/`、`\` 和 `:` 换成 `-`，两头加 `--`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L592)。教程用完整路径的 SHA-256 区分包含短横线的目录。pi 的文件名是[时间戳加会话 id](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1091)。`--continue` 调 [`continueRecent`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1815)，它找的是[修改时间最新、会话头合法的那个 `.jsonl`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L754)，找不到就新建。`--no-session` [用一个只在内存里的会话](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/main.ts#L406)。

**pi 的 `SessionManager` 没有锁。** JavaScript 的代码跑在一个线程上，pi 写文件用的是同步的 [`appendFileSync`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1199)，一次追加从头到尾不会有别的代码插进来。Go 的存盘监听器和 `RunInteractive` 的主循环真的跑在两个 goroutine 上，所以要第 7 步的那把锁。

## 你现在手里有什么

回到开头：退出再启动，`afz` 还记不记得刚才的对话？现在记得了。每条消息结束时，它在 `~/.afz/sessions/` 下的会话文件里追加一行；`afz -c` 打开最近的那个文件，从叶子走到根，把对话交给 `Agent` 接着聊。

具体到代码，你手里有：

- `harness.OpenSession(路径)` 打开或新建一个会话文件，`InMemorySession()` 只在内存里。文件不存在时，第一次 `AppendMessage` 才建它。
- 文件第一行是会话头，之后一行一条记录，`id` 从 1 数起，`parentId` 指向父亲。只往后追加，写坏的最多是最后一行，打开时跳过。
- `BuildContext()` 返回从根到叶子的消息；`Branch(id)` 挪叶子，不让它停在工具调用和结果之间；`RenderTree` 把树画出来。
- `SessionOptions.Session` 必填。`AgentSession` 创建时补上没有结果的工具调用，运行中在每个 `message_end` 存一条，存盘的监听器排在最前面，存盘失败就中断这次运行。
- 交互模式的 `/tree` 和 `/branch <id>`；`afz` 的 `-c`、`--session <文件>`、`--no-session`。

第 9 章在循环上开四个钩子：发给模型之前转换消息、改写上下文、工具执行之前和之后各一个。有了它们，harness 能加自己的消息类型，扩展能不改核心代码就加工具、拦下对 `.env` 的写入。

## 这一章的文件

```changes
M agent/agent.go
M agent/agent_test.go
M ai/json.go
M ai/json_test.go
M cmd/afz/main.go
M cmd/afz/main_test.go
M demo/main.go
A harness/export_test.go
M harness/agent_session.go
M harness/agent_session_test.go
A harness/session_files.go
A harness/session_files_test.go
A harness/session_manager.go
A harness/session_manager_test.go
M modes/interactive.go
M modes/interactive_test.go
M modes/print_test.go
```

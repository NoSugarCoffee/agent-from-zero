# 第 1 章 消息、流式事件和假模型

你在 ChatGPT 里见过回答一个字一个字往外冒。屏幕后面，程序收到的到底是什么？很容易以为是一个越变越长的字符串，等它长完就行了。

不是这样。程序收到的是一连串小东西，一次来一个：有的是几个字，有的是半截 JSON，有的只是说一声「我说完了」。想自己做一个 agent，第一件事就是把这一串东西读明白。

![一台大机器一张一张往外吐纸条，铁头在出口接着](illustration/01-one-at-a-time.png)

这一章做完，你手里有一个假模型。它不联网，不要 API key，照你写的台词回答，回答送过来的样子和真模型一样。后面每一章的例子和测试都拿它跑。代码已经写好了，我们先跑起来看。你需要 Go 1.23 或更新的版本。

```
cd chapters/01-messages
go run ./demo
```

```demo
start
text_delta      index=0 delta="你好，我"
text_delta      index=0 delta="来读一下"
text_delta      index=0 delta="文件。"
toolcall_start  index=1
toolcall_delta  index=1 delta="{\"pa"
toolcall_delta  index=1 delta="th\":"
toolcall_delta  index=1 delta="\"not"
toolcall_delta  index=1 delta="es.t"
toolcall_delta  index=1 delta="xt\"}"
toolcall_end    index=1 id=call_1 name=read arguments={"path":"notes.txt"}
done
结束原因：toolUse
用量：输入 7，输出 8
```

## 一起读这 14 行

你的屏幕上应该也是这 14 行，一个字都不差，因为假模型每次念的都是同一份台词。

台词在哪儿？打开 `demo/main.go`，开头就是：

```go
	faux := ai.NewFaux(ai.FauxMessage(
		ai.TextContent{Text: "你好，我来读一下文件。"},
		ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"notes.txt"}`)},
	))
	req := ai.Context{
		SystemPrompt: "你是一个编程助手。",
		Messages:     []ai.Message{ai.UserMessage{Text: "读一下 notes.txt"}},
	}
```

前四行是台词：先说一句「你好，我来读一下文件。」，再提出要用 `read` 这个工具读 `notes.txt`。后四行的 `req` 是我们发给模型的东西：一句系统提示词（给模型定规矩的话），一句用户说的话。假模型不管你问了什么，只管照台词念。

现在对着台词看输出。

### 一句话，分三次到

第 1 行 `start` 是开场，这时候还一个字都没有。

第 2 到 4 行是台词里的那句话，分三次到的：「你好，我」「来读一下」「文件。」。`delta` 后面就是这一次新到的那一小段。假模型每次给 4 个字，最后只剩 3 个，所以第三段短一点。你在聊天产品里看到字往外冒，后面就是程序在这样一小段一小段地收。

### 模型说：帮我读个文件

第 5 到 11 行都以 `toolcall_` 开头。这是模型在提要求：请帮我执行 `read`，参数是 `{"path":"notes.txt"}`。

等等，模型不是只会吐字吗，怎么还会「调用工具」？它确实只会吐字。所谓调用工具，就是它在回答里写明「我要用哪个工具、参数是什么」，这叫一次工具调用（tool call）。真正去读文件的是我们的程序。程序读完，把文件内容发回给模型，模型再接着往下说。这样一来一回转下去的程序，就是 agent。转圈的那个循环第 4 章才写，这一章只管把模型的回答读明白。

![模型从窗口递出一张写着 read 的纸条，铁头拿着它跑向装着 notes.txt 的文件柜](illustration/02-tool-call-errand.png)

再看第 6 到 10 行。参数也是一小段一小段到的，第一段是 `{"pa`。屏幕上印的是 `"{\"pa"`，外面那对引号和里面的反斜杠是打印时加的，实际到的就是 `{"pa` 这四个字符。`{"pa` 可不是一段能用的 JSON。先记住它，后面的试验 1 就拿它开刀。

第 11 行 `toolcall_end` 把完整的调用交了出来：工具名 `read`，参数 `{"path":"notes.txt"}`，还有一个编号 `call_1`。以后把工具的结果发回给模型时，要靠这个编号对上是哪一次调用。

### 一条回答，两块

把这 14 行归一归类：

![铁头把写着 index=1 的纸条放进「第 1 块」的盘子，旁边「第 0 块」的盘子里已经有三张 index=0 的纸条](illustration/03-two-blocks.png)

模型这一次的回答里有两样东西：一段文字，一次工具调用。它们按先后排了号，我们叫它第 0 块、第 1 块。输出里的 `index` 就是这个号：`index=0` 的三行拼成第 0 块，`index=1` 的七行拼成第 1 块。

前 12 行，每一行是假模型交给程序的一样东西，我们管它叫一个**事件**（event）。

最后两行不是模型发来的，是 demo 自己打印的小结。`结束原因：toolUse` 说的是模型为什么停下：它提了一次工具调用，在等结果。`用量` 是这次调用花了多少 token。token 是模型计费、算长度的单位，大致几个字符算一个。7 和 8 是怎么来的，等写到那一行代码时再算。

### 每到一行，手里的回答长一点

每个事件除了带来新到的那一小段，还随身带着另一样东西：到这一刻为止拼好的回答。终端里没有把它打印出来，所以画在这里：

![铁头把新到的一小段「文件。」接到长纸条「你好，我来读一下」的末尾，纸条上挂着 Partial 的标签](illustration/04-answer-grows.png)

前 11 个事件用 `Partial` 保存这一刻已经收到的回答。最后的 `done` 用 `Message` 保存最终回答。下面把两个字段里的内容按到达顺序排在一起。

![12 个事件一行一行列出来，左边是屏幕上的一行，右边是此时已经收到的回答，红色是这一行新到的部分，铁头指着它](diagram/growing.svg)

界面可以用最新的 `Partial` 显示进度，收到 `done` 时再用 `Message` 显示最终回答。

好，14 行读完了。

## 动手改四次

光看不过瘾。下面我们改四次 `demo/main.go`，每次只动几行，跑一下，看它怎么反应。这四个都是试验，试完就运行 `git checkout demo/main.go` 把文件改回原样，再做下一个。

### 试验 1：参数才到一半，现在就拿来用

工具参数是一小段一小段到的。那能不能性子急一点，每到一段就解析一次？我们试试。在 `demo/main.go` 里改两处：

```diff
 import (
 	"context"
+	"encoding/json"
 	"fmt"
@@
 		case ai.EventToolCallDelta:
 			fmt.Printf("toolcall_delta  index=%d delta=%q\n", e.ContentIndex, e.Delta)
+			args := e.Partial.ToolCalls()[0].Arguments
+			var v any
+			fmt.Printf("                拼到这里：%s  解析：%v\n", args, json.Unmarshal(args, &v))
 		case ai.EventToolCallEnd:
```

`e.Partial.ToolCalls()[0].Arguments` 取的就是上面那张图右边 `[1]` 里的参数。`json.Unmarshal` 是 Go 标准库里解析 JSON 的函数，解析成功时返回 `nil`（打印出来是 `<nil>`），失败时返回一个 error，里面写着出了什么错。

运行 `go run ./demo`：

```
start
text_delta      index=0 delta="你好，我"
text_delta      index=0 delta="来读一下"
text_delta      index=0 delta="文件。"
toolcall_start  index=1
toolcall_delta  index=1 delta="{\"pa"
                拼到这里：{"pa  解析：unexpected end of JSON input
toolcall_delta  index=1 delta="th\":"
                拼到这里：{"path":  解析：unexpected end of JSON input
toolcall_delta  index=1 delta="\"not"
                拼到这里：{"path":"not  解析：unexpected end of JSON input
toolcall_delta  index=1 delta="es.t"
                拼到这里：{"path":"notes.t  解析：unexpected end of JSON input
toolcall_delta  index=1 delta="xt\"}"
                拼到这里：{"path":"notes.txt"}  解析：<nil>
toolcall_end    index=1 id=call_1 name=read arguments={"path":"notes.txt"}
done
结束原因：toolUse
用量：输入 7，输出 8
```

看缩进的那五行。前四次都报 `unexpected end of JSON input`，也就是 JSON 还没写完。到第五段才解析成功。

![铁头举着撕下来的一截 {"pa 发愣，桌上还有四个空位，旁边写着 unexpected end of JSON input](illustration/05-half-a-json.png)

那是不是到了第五段就可以去读文件了？还不行。我们事先看过台词，知道一共五段，可程序不知道。它分不清「写完了」和「后面还有」。告诉它写完了的，是 `toolcall_end`。`toolcall_delta` 可以用来显示进度。`toolcall_end` 表示这次调用的参数片段收完了。执行工具之前，还要等整条回答结束，检查结束原因并校验参数。第 12 章会处理回答达到输出上限的情况。

改回去：`git checkout demo/main.go`。

### 试验 2：每次只给两个字

假模型每段给几个字，由它的 `ChunkRunes` 决定，默认是 4。改成 2 看看。在台词下面加一行：

```diff
 		ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"notes.txt"}`)},
 	))
+	faux.ChunkRunes = 2
 	req := ai.Context{
```

运行：

```
start
text_delta      index=0 delta="你好"
text_delta      index=0 delta="，我"
text_delta      index=0 delta="来读"
text_delta      index=0 delta="一下"
text_delta      index=0 delta="文件"
text_delta      index=0 delta="。"
toolcall_start  index=1
toolcall_delta  index=1 delta="{\""
toolcall_delta  index=1 delta="pa"
toolcall_delta  index=1 delta="th"
toolcall_delta  index=1 delta="\":"
toolcall_delta  index=1 delta="\"n"
toolcall_delta  index=1 delta="ot"
toolcall_delta  index=1 delta="es"
toolcall_delta  index=1 delta=".t"
toolcall_delta  index=1 delta="xt"
toolcall_delta  index=1 delta="\"}"
toolcall_end    index=1 id=call_1 name=read arguments={"path":"notes.txt"}
done
结束原因：toolUse
用量：输入 7，输出 8
```

有三处值得看：

- 14 行变成了 22 行，但是 `toolcall_end` 那一行一个字没变，拼出来的回答还是原来那条。一小段有多长是模型那边的事，真模型每次给的长短还不一样。所以程序不能指望「一段正好是一个词」。
- 「你好」「，我」「来读」，每个汉字都是完整的。在 UTF-8 里，「你」占 3 个字节，「𠮷」占 4 个。按固定字节数切分，可能切在一个字的中间。假模型按 Unicode 码点切分，`ChunkRunes` 里的 rune 指的就是码点。
- 最后一行还是输入 7、输出 8。用量是照整段内容算的，和切成几段没有关系。

改回去。

### 试验 3：读到一半喊停

你在聊天产品里按过「停止」。按下去以后，已经冒出来的半句话还留在屏幕上。程序这边怎么喊停？已经收到的那半句又去哪儿了？

Go 里喊停用标准库的 `context`。`context.WithCancel` 给我们两样东西：一个 `ctx`，一个 `cancel` 函数。把 `ctx` 交给干活的一方，之后调用 `cancel()`，对方就知道该停了。我们在收到参数的第一段 `{"pa` 之后喊停，改三处：

```diff
 	var final ai.AssistantMessage
-	for event := range faux.Stream(context.Background(), req) {
+	ctx, cancel := context.WithCancel(context.Background())
+	for event := range faux.Stream(ctx, req) {
 		switch e := event.(type) {
@@
 		case ai.EventToolCallDelta:
 			fmt.Printf("toolcall_delta  index=%d delta=%q\n", e.ContentIndex, e.Delta)
+			cancel()
 		case ai.EventToolCallEnd:
@@
 		case ai.EventError:
 			fmt.Printf("error           %s\n", e.Message.ErrorMessage)
+			fmt.Printf("留下的内容：%q %s\n", e.Message.Text(), e.Message.ToolCalls()[0].Arguments)
 			final = e.Message
```

第一处把 `ctx` 交给假模型，第二处喊停，第三处把最后留下的东西打印出来。运行：

```
start
text_delta      index=0 delta="你好，我"
text_delta      index=0 delta="来读一下"
text_delta      index=0 delta="文件。"
toolcall_start  index=1
toolcall_delta  index=1 delta="{\"pa"
error           Request aborted
留下的内容："你好，我来读一下文件。" {"pa
结束原因：aborted
用量：输入 0，输出 0
```

`toolcall_end` 没有了，`done` 也没有了，最后一个事件换成了 `error`，写着 `Request aborted`。但是看「留下的内容」那一行：那句话还在，`{"pa` 也在。

![铁头拉下机器上写着 cancel() 的拉杆，出口最后送出一个标着 error 的信封，里面是一张纸条和半截 {"pa](illustration/06-stop-and-keep.png)

回答没有丢。假模型被喊停以后不是扭头就走，它用一个 `error` 事件收尾，把我们已经看到的东西原样装在里面交回来，一段不多，一段不少。结束原因是 `aborted`，意思是被喊停了。

为什么要这么讲究？因为用户已经在屏幕上看到那句话了。对话记录里要是没有它，记录和用户看到的就对不上，下一轮模型也不知道自己说过什么。至于 `{"pa`，试验 1 已经告诉我们它用不了，所以这次工具调用不会被执行。

用量那一行成了 0。这个假模型只在正常说完时才填用量，被喊停的回答里没填。

改回去。

### 试验 4：台词念完了，再问一次

台词只有一条。再问一次会怎样？在 `main` 的最后加两行：

```diff
 	fmt.Printf("用量：输入 %d，输出 %d\n", final.Usage.Input, final.Usage.Output)
+
+	second, err := ai.Collect(faux.Stream(context.Background(), req))
+	fmt.Printf("第二次：%s，%s，err=%v\n", second.StopReason, second.ErrorMessage, err)
 }
```

`ai.Collect` 是 `ai` 包里的一个小函数（Go 里一个目录就是一个包）。它替我们把事件读完，只交回最后那条回答。运行，前 14 行和原来一样，后面多了一行：

```
第二次：error，faux: no scripted response left (call 2)，err=<nil>
```

假模型没有台词可念了。它没有崩，而是回了一条结束原因为 `error` 的回答，里面写着原因：台词用完了，这是第 2 次调用。以后写测试，agent 要是多问了模型一次，看到这句话就知道。

再看行尾的 `err=<nil>`。调用明明失败了，Go 的 error 却是空的？对，这是有意的。失败的原因写在回答里，和试验 3 是一个路数。为什么这样设计，下面写到 `Collect` 时再说。

台词用完是我们自己的疏忽。那模型那边真出了错，比如被限流了，怎么演？台词可以直接写成一次失败。先别改回去，给假模型添上第二条台词：

```diff
 		ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"notes.txt"}`)},
-	))
+	), ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "rate limited"})
 	req := ai.Context{
```

再运行，最后一行变成：

```
第二次：error，rate limited，err=<nil>
```

第二次问，假模型把这条写着失败的台词原样交了出来。以后要测「模型报错了，agent 怎么办」，台词就这样写，不用真去撞厂商的限流。

改回去。四个试验做完，这个包会干什么，你已经都见过了。

## 现在把它写出来

代码都在 `chapters/01-messages` 里。想自己敲一遍，就建一个空目录，运行 `go mod init afz`，再跟着下面的顺序建文件。模块名要叫 `afz`，因为 demo 引用 `ai` 包时写的是 `afz/ai`。不想敲，就打开文件对着看。每块代码前面都写了它在哪个文件里。

### 第 1 步：回答长什么样（`ai/message.go`）

先说为什么要自己定一套类型。各家模型接口发回来的格式都不一样。同样是工具调用，OpenAI 的接口把它放在一个叫 `tool_calls` 的数组里，参数是一段 JSON 字符串；Anthropic 的接口把它做成内容里的一块，类型叫 `tool_use`，参数是一个 JSON 对象。所以我们定一套自己的，以后各章的代码只认这一套。第 2 章接真模型时，再把厂商的格式翻译过来。

从回答里的那两块写起。`ai/message.go`：

```go
type TextContent struct{ Text string }

type ToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage // as the model sent it; not yet validated
}
```

对着 `toolcall_end` 那一行看：`ID` 是 `call_1`，`Name` 是 `read`，`Arguments` 是 `{"path":"notes.txt"}`。`json.RawMessage` 是标准库的类型，意思是一段原样留着的 JSON 字节。试验 1 里我们看到了，参数在路上的时候根本解析不了，所以这一层干脆不解析，原样往上交。到齐以后字段对不对，是第 3 章校验参数时的事。

一条回答里的块，要么是文字，要么是工具调用。怎么让 Go 知道只能是这两种？还是 `ai/message.go`：

```go
// AssistantContent is TextContent or ToolCall.
type AssistantContent interface{ isAssistantContent() }
```

```go
func (TextContent) isAssistantContent() {}
func (ToolCall) isAssistantContent()    {}
```

Go 的接口（interface）是一张方法清单，哪个类型有清单上的方法，哪个类型就算数，不用另外声明。`isAssistantContent` 什么都不干，只是个记号。它的名字是小写开头的，而 Go 里小写开头的名字出了这个包就看不见，所以别的包造不出第三种块。

有了块，就能写回答了：

```go
type AssistantMessage struct {
	Content      []AssistantContent
	StopReason   StopReason
	ErrorMessage string // set when StopReason is error or aborted
	Usage        Usage
}
```

名字里的 assistant 是模型在对话里的角色名。四个字段你在屏幕上都见过：`Content` 是那两块，`StopReason` 是「结束原因」，`ErrorMessage` 是试验 3 的 `Request aborted` 和试验 4 的 `faux: no scripted response left (call 2)`，`Usage` 是「用量」。

结束原因一共五种：

```go
const (
	StopReasonStop    StopReason = "stop"
	StopReasonToolUse StopReason = "toolUse"
	StopReasonLength  StopReason = "length"
	StopReasonError   StopReason = "error"
	StopReasonAborted StopReason = "aborted"
)
```

`toolUse`、`aborted`、`error` 我们各见过一次。`stop` 是模型把话说完了，什么工具都不要，第 4 步就会看到。`length` 是回答太长被截断了，这一章用不上，后面讲截断时再说。

然后是用量：

```go
type Usage struct{ Input, Output int } // tokens

// EstimateTokens is the rune count divided by four, rounded up.
func EstimateTokens(text string) int {
	return (utf8.RuneCountInString(text) + 3) / 4
}
```

现在可以算开头欠下的 7 和 8 了。假模型没有真的 token，就按「4 个字算 1 个，有零头进一位」估一个数。Go 里两个整数相除会丢掉小数，所以先加 3 再除以 4，正好是进一位。

- 输入 7：系统提示词「你是一个编程助手。」9 个字，估 3；用户那句「读一下 notes.txt」连空格 13 个字符，估 4。
- 输出 8：那句话 11 个字，估 3；参数 `{"path":"notes.txt"}` 20 个字符，估 5。

`utf8.RuneCountInString` 数的是字，不是字节，所以一个汉字算 1 个。

回答写完了，还差我们发给模型的东西，也就是 demo 里的 `req`：

```go
// Context is everything one model request carries.
type Context struct {
	SystemPrompt string
	Messages     []Message
	Tools        []ToolDeclaration
}
```

`Messages` 是到目前为止的整段对话。对话里有三种消息：用户说的 `UserMessage`，模型答的 `AssistantMessage`，工具跑完的结果 `ToolResultMessage`。三种都能放进 `[]Message`，因为它们都有 `Message` 接口要的那个方法：

```go
// Message is one entry of a conversation. Packages above this one add their own roles.
type Message interface{ Role() Role }
```

这回的方法名 `Role` 是大写开头的，和块正好相反。注释说了原因：后面的章节要在别的包里加自己的消息种类，得让它们够得着这个方法。

`ToolResultMessage` 和 `Tools`（告诉模型有哪些工具可用）这一章都用不上，类型先放在这儿，第 3 章做工具时再用。这几样没贴出来的东西（`UserMessage`、`ToolResultMessage`、`ToolDeclaration`，还有区分三种消息的 `Role`）都只有几行，照着文件抄就行。还要提醒一句：这个 `Context` 和试验 3 里喊停用的 `context.Context` 只是撞了名字，不是一回事。代码里前者写成 `ai.Context`，后者的变量习惯叫 `ctx`。

`message.go` 里还有两个小方法，试验 3 用过。`Text()` 把回答里的文字连起来，`ToolCalls()` 把工具调用挑出来。挑的办法是挨个问「你是不是这一种」：

```go
	for _, c := range m.Content {
		if t, ok := c.(TextContent); ok {
			b.WriteString(t.Text)
		}
	}
```

`c.(TextContent)` 就是在问 `c` 是不是文字块。是，`ok` 为真，`t` 就是那块文字。不是，`ok` 为假，跳过。

### 第 2 步：十二行，七种事件（`ai/event.go`）

屏幕上那 12 行事件，行名只有六种，加上试验 3 里见到的 `error`，一共七种。`ai/event.go` 里一种行名对应一个类型。先看出现最多的 `text_delta`：

```go
type EventTextDelta struct {
	ContentIndex int
	Delta        string
	Partial      AssistantMessage
}
```

`ContentIndex` 是屏幕上的 `index=0`，`Delta` 是 `delta="你好，我"`，`Partial` 是那张图右边的一格。其余几种差不多：

| 屏幕上的行名 | 类型 | 带着什么 |
| --- | --- | --- |
| `start` | `EventStart` | `Partial` |
| `text_delta` | `EventTextDelta` | `ContentIndex`、`Delta`、`Partial` |
| `toolcall_start` | `EventToolCallStart` | `ContentIndex`、`Partial` |
| `toolcall_delta` | `EventToolCallDelta` | `ContentIndex`、`Delta`、`Partial` |
| `toolcall_end` | `EventToolCallEnd` | `ContentIndex`、`ToolCall`、`Partial` |
| `done` | `EventDone` | `Message` |
| `error` | `EventError` | `Message` |

最后两种不一样。它们是收尾的，带的不是 `Partial`，而是最终的回答 `Message`：

```go
type EventDone struct{ Message AssistantMessage }

type EventError struct{ Message AssistantMessage } // StopReason is error or aborted
```

这两行里有这一章最要紧的一个决定：出了事（被喊停，或者调用失败），也用一条回答来表示，装在 `EventError` 里交出来。你可能会问，Go 不是习惯让函数返回一个 error 吗？试验 3 就是答案。喊停的时候用户已经看到了半句话，这半句得有个地方放。要是走 Go 的 error，已经收到的内容就得另想办法带出来，读事件的代码也得写两套。现在只要一套：拿到一条回答，放进对话，再看 `StopReason` 决定下一步。

七种事件也是「几种之一」，所以写法和块一样：

```go
// AssistantEvent is one of the seven event types below. Every Partial is the
// message as built so far, and is safe to keep.
type AssistantEvent interface{ isAssistantEvent() }
```

注释里的 safe to keep 是说 `Partial` 可以放心留着，后面的事件不会改它。这句话是有代价的，旁白 2 里有个试验。

拿到一个事件，怎么知道它是七种里的哪一种？demo 是这样读的，`demo/main.go`：

```go
	for event := range faux.Stream(context.Background(), req) {
		switch e := event.(type) {
		case ai.EventStart:
			fmt.Println("start")
		case ai.EventTextDelta:
			fmt.Printf("text_delta      index=%d delta=%q\n", e.ContentIndex, e.Delta)
```

`switch e := event.(type)` 是按 `event` 实际的类型挑分支。进了 `case ai.EventTextDelta`，`e` 就是一个 `EventTextDelta`，可以直接读 `e.Delta`。屏幕上的每一行就是这么打印出来的。格式里的 `%q` 会给字符串加上引号和反斜杠，`{"pa` 就是这样印成 `"{\"pa"` 的。

### 第 3 步：「调用一次模型」是什么类型（`ai/stream.go`）

上面那个 `for` 读的是 `faux.Stream(...)` 交回来的东西。它的类型写在 `ai/stream.go` 里：

```go
// StreamFunc calls a model. The sequence always ends with exactly one EventDone or EventError.
type StreamFunc func(ctx context.Context, req Context) iter.Seq[AssistantEvent]
```

这是一个函数类型：给它 `ctx`（喊停用的）和 `req`（请求），它交回一串事件。`iter.Seq[AssistantEvent]` 现在只要知道一点就够了：它是能放在 `for ... range` 后面一个一个读的东西。它里面是怎么回事，下一步写假模型时就看到了。

假模型的 `Stream` 是这个类型，第 2 章的真模型也是这个类型。读事件的代码只认 `StreamFunc`，不关心对面是谁。

注释里有一条规矩：这一串事件的最后一定有一个 `EventDone` 或者 `EventError`，而且只有一个。我们跑过的每一次都是这样：第一次以 `done` 收尾，试验 3 被喊停、试验 4 再问一次，都以 `error` 收尾。

有了这条规矩，试验 4 用过的 `Collect` 就好写了：

```go
// Collect drains a stream and returns its final message.
// It returns an error when the stream ends without EventDone or EventError.
func Collect(events iter.Seq[AssistantEvent]) (AssistantMessage, error) {
	for event := range events {
		switch e := event.(type) {
		case EventDone:
			return e.Message, nil
		case EventError:
			return e.Message, nil
		}
	}
	return AssistantMessage{}, errors.New("ai: stream ended without EventDone or EventError; the model call was cut off")
}
```

看两个 `case`。`EventError` 和 `EventDone` 一样，返回的 error 都是 `nil`，这就是试验 4 行尾的 `err=<nil>`。那 Go 的 error 留给谁？留给最后一行：事件都读完了，却没等到收尾的那一个。这只可能是某个 `StreamFunc` 坏了规矩，是程序写错了，不是模型出了事。

跑一下它的测试：

```
go test ./ai -run TestCollect -v
```

```
=== RUN   TestCollect
=== RUN   TestCollect/done
=== RUN   TestCollect/error_event
=== RUN   TestCollect/no_terminal_event
--- PASS: TestCollect (0.00s)
    --- PASS: TestCollect/done (0.00s)
    --- PASS: TestCollect/error_event (0.00s)
    --- PASS: TestCollect/no_terminal_event (0.00s)
PASS
ok  	afz/ai	0.338s
```

三个子测试正好是三条路：`done`，`error_event`，还有 `no_terminal_event`，也就是故意喂给它一串没有收尾的事件，看它报不报错。都过了。最后一行的耗时每次不一样。

### 第 4 步：假模型（`ai/faux.go`）

为什么要造一个假的？拿真模型做测试，每跑一次都要花钱，同一个问题两次的回答还不一样。想让它在第一段参数之后正好被喊停，它更不会配合。假模型照台词念，这些情况都能一遍一遍原样重演。

![铁头站在画成机器的纸板后面，照着台词把纸条从出口递出去](illustration/07-faux-model-script.png)

`ai/faux.go` 有 214 行，是这一章最长的文件。别被行数吓到，要紧的只有三处，其余都是管道。我们只看这三处。

**第一处：台词。**

```go
// Faux replays scripted assistant messages, one per call.
type Faux struct {
	ChunkRunes int // runes per delta; NewFaux sets 4

	mu        sync.Mutex // Stream may be called from several goroutines
	responses []AssistantMessage
	calls     []Context
}
```

`responses` 是台词，问一次念一条。`ChunkRunes` 是试验 2 改过的那个数。`calls` 把每次收到的请求记下来，以后写测试时可以查 agent 到底给模型发了什么。`mu` 是一把锁，见旁白 3。

台词用 `FauxMessage` 来写：

```go
// FauxMessage builds a scripted response. StopReason is toolUse when content has a ToolCall, else stop.
func FauxMessage(content ...AssistantContent) AssistantMessage {
	m := AssistantMessage{Content: content, StopReason: StopReasonStop}
	if len(m.ToolCalls()) > 0 {
		m.StopReason = StopReasonToolUse
	}
	return m
}
```

参数里的 `...` 表示可以传任意多块。结束原因由它替我们填：台词里有工具调用就是 `toolUse`，没有就是 `stop`。demo 的台词里有一个 `ToolCall`，所以我们看到的一直是 `toolUse`。把那一行删掉试试，`demo/main.go`：

```diff
 	faux := ai.NewFaux(ai.FauxMessage(
 		ai.TextContent{Text: "你好，我来读一下文件。"},
-		ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"notes.txt"}`)},
 	))
```

运行：

```
start
text_delta      index=0 delta="你好，我"
text_delta      index=0 delta="来读一下"
text_delta      index=0 delta="文件。"
done
结束原因：stop
用量：输入 7，输出 3
```

`toolcall_` 开头的行全没了，结束原因果然变成了 `stop`：模型把话说完了，不等任何东西。输出用量从 8 掉到 3，少的正是参数那 5 个。改回去。

**第二处：问一次，走哪条路。** `Stream` 分成两半来看，上半：

```go
// Stream is a StreamFunc.
func (f *Faux) Stream(ctx context.Context, req Context) iter.Seq[AssistantEvent] {
	return func(yield func(AssistantEvent) bool) {
		// The abort check comes first so a cancelled call neither records the
		// request nor consumes a scripted response.
		if ctx.Err() != nil {
			yield(EventError{Message: abortedMessage(nil)})
			return
		}
```

先看第三行。`Stream` 交回去的是一个函数，这个函数收一个叫 `yield` 的参数。`iter.Seq` 就是这么回事：我们的 `for ... range` 开始读的时候，Go 才调用这个函数，并且递给它一个 `yield`。假模型每调用一次 `yield(事件)`，我们的循环体就拿着这个事件跑一遍。

下半：

```go
		script, call, ok := f.next(req)
		if !ok {
			yield(EventError{Message: AssistantMessage{
				StopReason:   StopReasonError,
				ErrorMessage: fmt.Sprintf("faux: no scripted response left (call %d)", call),
			}})
			return
		}
		if script.StopReason == StopReasonError || script.StopReason == StopReasonAborted {
			yield(EventError{Message: script})
			return
		}
		f.replay(ctx, req, script, yield)
	}
}
```

两半连起来，从上往下是四条路：

1. 还没开始就已经被喊停了。`ctx.Err()` 不是 `nil`，说明有人调用过 `cancel()`。这时发一个 `aborted` 的 `EventError`，不记请求，也不动台词。
2. `f.next(req)` 记下请求，取下一条台词。取不到，就是试验 4，那句 `faux: no scripted response left (call 2)` 是在这里拼出来的。
3. 台词本身写的就是一次失败。原样交出去，这是试验 4 后半的 `rate limited`。
4. 其余的，交给 `replay` 一小段一小段地念。

每条路的最后都恰好 `yield` 了一个收尾事件。第 3 步那条规矩就是这样守住的。

**第三处：一小段一小段地念。** `replay` 挨个处理台词里的块。文字块是这样念的：

```go
			for _, chunk := range f.chunks(b.Text) {
				if aborted() {
					return
				}
				text += chunk
				content[i] = TextContent{Text: text}
				if !yield(EventTextDelta{ContentIndex: i, Delta: chunk, Partial: snapshot()}) {
					return
				}
			}
```

`f.chunks(b.Text)` 把「你好，我来读一下文件。」切成「你好，我」「来读一下」「文件。」。`content` 是假模型自己手里的那份「到这一刻为止的回答」。每念一段做三件事，顺序很要紧：

1. 先问一句有没有人喊停，也就是 `aborted()`。
2. 没有，才把这一段拼进 `content`。
3. 把事件 `yield` 出去，`Partial` 是 `content` 的一份拷贝，也就是 `snapshot()`。

`aborted` 是 `replay` 里就地定义的一个小函数，它能直接用外面的 `ctx` 和 `content`：

```go
	// aborted reports whether the call was cancelled, and if so ends the stream
	// with the content delivered so far. It runs before the content changes, so
	// the partial never holds a chunk the consumer has not seen.
	aborted := func() bool {
		if ctx.Err() == nil {
			return false
		}
		yield(EventError{Message: abortedMessage(content)})
		return true
	}
```

拿试验 3 走一遍。参数那一支的循环和上面念文字的是一个套路，只是把文字换成了参数。`{"pa` 这一段发出去，我们的循环体把它打印出来，然后调用了 `cancel()`。回到假模型这边，下一轮要念 `th":`，但第 1 件事是 `aborted()`。它发现 `ctx` 已经被喊停，就拿现在的 `content` 发一个 `EventError`。这时 `th":` 还没拼进去，所以交回来的正好停在 `{"pa`。要是把第 1、2 件事倒过来，交回来的回答里就会多出一段我们从没见过的 `th":`。

再看第 3 件事外面那层 `if !yield(...)`。`yield` 是有返回值的：`true` 是「收到了，接着来」，`false` 是「别发了」。什么时候是 `false`？读的一方中途不读了的时候。假模型要是不理会它呢？我们故意写错一次看看。这是个试验，要改两个文件。

`demo/main.go`，读到第一段文字就走人：

```diff
 		case ai.EventTextDelta:
 			fmt.Printf("text_delta      index=%d delta=%q\n", e.ContentIndex, e.Delta)
+			return
 		case ai.EventToolCallStart:
```

`ai/faux.go`，不看 `yield` 的返回值：

```diff
 				content[i] = TextContent{Text: text}
-				if !yield(EventTextDelta{ContentIndex: i, Delta: chunk, Partial: snapshot()}) {
-					return
-				}
+				yield(EventTextDelta{ContentIndex: i, Delta: chunk, Partial: snapshot()})
 			}
```

运行 `go run ./demo`：

```
start
text_delta      index=0 delta="你好，我"
panic: runtime error: range function continued iteration after function for loop body returned false
```

崩了。下面还有一段调用栈，这里没有贴。Go 说得很直白：循环体已经不要了，你这个函数还在接着发。

![铁头拿着纸条走开，回头举着写有 false 的牌子，写着 yield 的窗口里那张纸条停在半路](illustration/08-yield-false.png)

把 `ai/faux.go` 改回去（`git checkout ai/faux.go`），`demo/main.go` 先留着，再跑一次：

```
start
text_delta      index=0 delta="你好，我"
```

这回安安静静地结束了。所以 `replay` 里每发一个中途的事件，都包在 `if !yield(...) { return }` 里，一共五处。收尾的事件不用查，因为发完它函数本来就结束了。把 `demo/main.go` 也改回去。

剩下的都是管道，照着 `ai/faux.go` 抄就行。工具调用那一支有三十行，和念文字是一个套路：先发 `EventToolCallStart`，再一段一段发 `EventToolCallDelta`，最后发 `EventToolCallEnd`。其余每个函数都不超过 15 行：`next` 取下一条台词并记下请求，`chunks` 按字切段，`snapshot` 和 `cloneContent` 给每个事件拷一份 `Partial`，`abortedMessage` 拼出那条被喊停的回答，`inputTokens` 估输入用量。

### 第 5 步：demo 和全部测试（`demo/main.go`）

`demo/main.go` 我们其实已经看全了。开头是台词和请求，就是「一起读这 14 行」里的那 8 行。中间是 `for ... range` 加 `switch`，第 2 步贴了前两个 `case`，后面还有五个长得差不多的。最后两行打印结束原因和用量。

写完以后把全部测试跑一遍：

```
go test -race ./...
```

```
ok  	afz/ai	1.437s
?   	afz/demo	[no test files]
```

`-race` 让 Go 顺便检查有没有两处代码同时改同一块内存。耗时每次不一样。`ai/faux_test.go` 把我们手动做过的试验都固定成了测试：切段、喊停、台词用完、读到一半走人，都在里面。以后谁把假模型改坏了，它会先叫。

## 旁白

主线到这里就走完了。下面三段是路上绕开的东西，跳过去不影响读后面的章节。

### 旁白 1：没选的那条路，channel

写过一点 Go 的话，你可能想问：一边产生一边消费，不是该用 channel 吗？确实可以。让假模型在另一个 goroutine（Go 的轻量线程）里把事件发进 channel，读的一方从 channel 里取。麻烦出在「读到一半不读了」：发的一方会卡在下一次发送上，没人再取，它就永远退不出去，还得另加一套办法通知它停下。`iter.Seq` 没有这个麻烦。发的一方和读的一方在同一条线上轮流跑，读的一方一走，`yield` 返回 `false`，发的一方跟着收手：

![读事件的循环和发事件的函数一来一回；循环不读了，yield 返回 false，铁头指着这一步](diagram/yield.svg)

所以这本教程里的事件全部用 `iter.Seq`。

### 旁白 2：每个事件为什么都要拷一份

`event.go` 的注释说 `Partial` 可以放心留着。这是花了代价的：`snapshot()` 每发一个事件，就把已有的内容拷一遍。不拷行不行？又是一个试验。先让 demo 把每个 `text_delta` 的 `Partial` 留下来，最后一起打印。`demo/main.go`：

```diff
 	var final ai.AssistantMessage
+	var kept []ai.AssistantMessage
 	for event := range faux.Stream(context.Background(), req) {
@@
 		case ai.EventTextDelta:
 			fmt.Printf("text_delta      index=%d delta=%q\n", e.ContentIndex, e.Delta)
+			kept = append(kept, e.Partial)
 		case ai.EventToolCallStart:
@@
 	fmt.Printf("用量：输入 %d，输出 %d\n", final.Usage.Input, final.Usage.Output)
+	for _, p := range kept {
+		fmt.Printf("留着的：%s\n", p.Text())
+	}
 }
```

运行，前 14 行不变，后面多出三行：

```
留着的：你好，我
留着的：你好，我来读一下
留着的：你好，我来读一下文件。
```

三份各是各的，留下时什么样，现在还是什么样。接着把拷贝去掉，`ai/faux.go`：

```diff
 	snapshot := func() AssistantMessage {
-		return AssistantMessage{Content: cloneContent(content)}
+		return AssistantMessage{Content: content}
 	}
```

再运行，最后三行变成：

```
留着的：你好，我来读一下文件。
留着的：你好，我来读一下文件。
留着的：你好，我来读一下文件。
```

早先留下的两份也跟着变了。Go 的切片（slice）本身不装数据，它指向一块内存。不拷贝的话，三个 `Partial` 指着同一块内存，后来的字一写进去，先留下的也就变了样。把两个文件都改回去。

要不要拷，是个取舍。pi 在这里选了另一边，见下面「对照 pi」的第二条。

### 旁白 3：那把锁

`Faux` 里的 `mu sync.Mutex` 是一把锁。以后同一个假模型可能被几个 goroutine 同时调用，它们一起改 `responses` 和 `calls` 就会乱套。所以 `next` 一进门先上锁，`ai/faux.go`：

```go
// next records the request and takes the scripted response for this call.
func (f *Faux) next(req Context) (script AssistantMessage, call int, ok bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, req)
	call = len(f.calls)
	if call > len(f.responses) {
		return AssistantMessage{}, call, false
	}
	return f.responses[call-1], call, true
}
```

`f.mu.Lock()` 之后，别的 goroutine 再来就得等着。`defer f.mu.Unlock()` 的意思是：这个函数不管从哪一行返回，返回之前都把锁打开。这一章的 demo 只有一个 goroutine，用不上这把锁。上一步的 `go test -race` 查的就是这一类毛病。

## 对照 pi

这一章的设计不是我们想出来的。它照的是 pi（[`earendil-works/pi`](https://github.com/earendil-works/pi)）的模型层 `packages/ai`，缩小以后用 Go 重写了一遍。上面碰到的问题，每个 agent 都会碰到。pi 的做法是其中一种，不是唯一的一种。下面每一条都对着 `v1.7.0` 的源码。

**失败不抛异常，写进事件里。** pi 的文档写道，流一旦交到调用方手里，请求失败就[不再抛异常](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/README.md#L1228)，而是发一个 `error` 事件，细节在最后那条消息里。`StreamFunction` 的[约定](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L412)也这样要求：出错收尾时，要交出一条 `stopReason` 为 `error` 或 `aborted` 的消息。这样做换来什么，文档里有例子：被喊停的那条消息[可以放回对话，下一次请求接着聊](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/README.md#L1288)。pi 的 agent 循环读事件时，`done` 和 `error` [走的是同一个分支](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L453)。我们的 `EventError` 和 `Collect` 照的就是这个。

**`partial` 是共享的，不是每个事件一份。** pi 的文档说这是有意的：接厂商的代码一边生成一边改同一个对象，所以要你[在处理事件的当下看它，不要留着当历史](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/README.md#L734)。[事件协议的注释](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L845)说的是同一件事。我们反过来，每个事件拷一份。旁白 2 的试验演的就是这个差别：我们多花了拷贝，换来随便留。

**工具参数交出来时已经解析好了。** 我们的 `Arguments` 是原样的字节。pi 的 `ToolCall.arguments` 是一个解析好的对象。模型写完的参数如果不是一个合法的 JSON 对象，`arguments` 就给 `{}`，毛病写进 [`argumentsError`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L474)。注释写明，之后校验参数时会带着这条信息失败。我们把这件事整个留给了第 3 章。

**系统提示词和工具的增减，记成对话里的消息。** 我们的系统提示词只是 `Context` 的一个字段。pi 的 [`Message`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L683) 多一种系统消息：[第一条是系统提示词，后面的可以追加说明，也可以增减工具](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L578)。理由写在 pi 的文档里：这样提示词或工具集[可以中途改，而不用改写前面的对话](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/README.md#L1699)；能接受对话中途出现系统消息的模型，[会在原来的位置收到每一条，已经缓存的前缀原样不动](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/README.md#L1728)。

**块和事件都更多。** pi 多两种块：思考 [`ThinkingContent`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L446) 和图片 [`ImageContent`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L456)。思考块装的是模型在回答之前写下的推理。为了以后的请求能把这段推理带回给厂商，块上还挂着一段不透明的 [`thinkingSignature`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L449)。事件相应地有 [12 种](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L852)，多出来的是文字块的开始和结束，还有三个思考事件。这两种块我们都没做。

**假模型是同一个主意。** pi 的 [`faux.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/providers/faux.ts) 也是排好一串台词，问一次[取走最前面的一条](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/providers/faux.ts#L529)，取完了就回一条 [`No more faux responses queued`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/providers/faux.ts#L537) 的错误。它的花样更多：一条台词可以是一个[函数](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/providers/faux.ts#L110)，看了请求再决定说什么；每段的长短是[随机的](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/providers/faux.ts#L293)。pi 的源码没有写为什么用随机长度。我们把段长固定成 4，为的是这一页贴的输出你跑出来一字不差。

**消息的种类留了口子。** pi 的 agent 层用 [`AgentMessage`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L374) 表示对话，它是模型认识的消息加上应用自己定义的消息。注释说，这是为了让应用能加自己的消息种类，同时保住类型安全。我们 `Message` 接口里那个大写的 `Role()`，留的是同一个口子。

## 你现在手里有什么

回到开头的问题：屏幕后面，程序收到的是什么？现在你能答了。是一串事件，每个事件带着新到的一小段和到这一刻为止的回答，最后以 `done` 或 `error` 收尾。

具体到代码，你手里有这些：

- 一条回答 `AssistantMessage`：按顺序排的块（文字 `TextContent`、工具调用 `ToolCall`），加上结束原因和用量。
- 七种事件，和两条规矩。工具参数要等 `toolcall_end` 才能用。一串事件一定以 `EventDone` 或 `EventError` 收尾，出了事也是一条回答。
- 一个假模型，后面每一章都要用：
  - 写台词：`ai.NewFaux(ai.FauxMessage(...))`，写几条就能问几次。
  - 让模型「报错」：台词直接写成 `ai.AssistantMessage{StopReason: ai.StopReasonError, ErrorMessage: "..."}`。
  - 中途喊停：`context.WithCancel`，再调用 `cancel()`。
  - 只要最后那条回答：`ai.Collect(faux.Stream(ctx, req))`。
  - 查 agent 给模型发了什么：`faux.Calls()`。

第 2 章把假模型换成真的。我们接一个 OpenAI 兼容的接口，把它发来的一小段一小段翻译成这里的七种事件。读事件的代码不用改，因为真模型也是一个 `StreamFunc`。

## 这一章的文件

```changes
A go.mod
A ai/message.go
A ai/event.go
A ai/stream.go
A ai/stream_test.go
A ai/faux.go
A ai/faux_test.go
A demo/main.go
```

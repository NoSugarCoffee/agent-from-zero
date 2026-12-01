# 第 2 章 接上真模型

第 1 章的假模型把回答一小段一小段地交出来。换成真模型，是不是就简单了：发一个 HTTP 请求，等响应体到齐，解析一个 JSON？

不是。真模型的接口也是一段一段地发，而且每一段都是一行要你自己拆开的文字。一个工具调用的参数会被切成 `{"path":`、`"package`、`.json"}` 这样三截，前两截都不是能解析的 JSON。HTTP 连接还可能在任何一截之后断掉。

![一根管子里出来一长条纸带，每一截以 data: 开头，铁头撕下最后一截，上面写着 [DONE]](illustration/01-data-lines.png)

这一章做完，你手里有一个真模型的 `StreamFunc`。它接 OpenAI 的 Chat Completions 接口（以及兼容它的接口），把对方发来的一行行文字翻译成第 1 章的七种事件，读事件的代码一行不用改。为什么先接这一种？因为用它的厂商最多：pi 接的模型服务（序章里叫 provider）里，有 29 家都用它，数字见最后的「对照 pi」。

demo 不联网，也不要 API key：它在本机起一个小 HTTP 服务器，假装自己是 OpenAI 的接口。代码已经写好了，先跑起来。

```
cd chapters/02-real-model
go run ./demo
```

```demo
start
text_delta      index=0 delta="你好"
text_delta      index=0 delta="，我是"
text_delta      index=0 delta="一个编程助手。"
done
结束原因：stop
用量：输入 12，输出 9

start
toolcall_start  index=0
toolcall_delta  index=0 delta="{\"path\":"
toolcall_delta  index=0 delta="\"package"
toolcall_delta  index=0 delta=".json\"}"
toolcall_end    index=0 id=call_abc name=read arguments={"path":"package.json"}
done
结束原因：toolUse
用量：输入 30，输出 14
```

## 一起读这 17 行

行名你都认识，和第 1 章是同一套事件。这次是两次请求，中间空一行隔开。请求写在 `demo/main.go` 里：

```go
	baseURL, stop := replay.Serve(replay.TextReply, replay.ToolCallReply)
	defer stop()
	stream := ai.NewOpenAI(ai.OpenAIConfig{BaseURL: baseURL, APIKey: "replay-key", Model: "replay-model"})
```

第一行起那个本机服务器，叫回放服务器（replay），它按顺序把两份事先写好的回答发回来，一次请求一份。第三行的 `ai.NewOpenAI` 是这一章写的真模型，它不知道对面是个假装的服务器，照样发 HTTP 请求、读响应。下面两次请求，一次只说「你好」，一次请它「读一下 package.json」，并告诉它有个叫 `read` 的工具可用。

### 第一次：一句话，长短不齐的三段

「你好」「，我是」「一个编程助手。」，三段分别是 2、3、7 个字。第 1 章的假模型每段固定 4 个字，这回段长由服务器决定，我们管不着。

用量那一行的 12 和 9 也不是估出来的，是服务器在回答里报的数。

### 第二次：参数切成三截

`toolcall_delta` 的三行分别带来 `{"path":`、`"package`、`.json"}`。拼起来才是 `{"path":"package.json"}`，前两截单独拿出来都解析不了。编号 `call_abc` 和工具名 `read` 也是服务器给的。

![铁头把写着 {"path":、"package、.json"} 的三张碎纸按顺序首尾粘成一条](illustration/02-glue-arguments.png)

那么服务器发来的到底是什么？打开第二份回答的文件看看：

```
cat replay/toolcall.sse
```

文件里有 7 行字，每两行字之间隔一个空行。每行都很长，我们分几组看。先是第 1 行和它下面的空行（空行也是格式的一部分）：

```
data: {"id":"chatcmpl-tool","object":"chat.completion.chunk","created":1700000001,"model":"replay-model","choices":[{"index":0,"delta":{"role":"assistant","content":null,"tool_calls":[{"index":0,"id":"call_abc","type":"function","function":{"name":"read","arguments":""}}]},"finish_reason":null}],"usage":null}

```

每一行都以 `data: ` 开头，后面跟一个 JSON，再空一行。这种格式叫 SSE（Server-Sent Events），服务器靠它在一个 HTTP 响应里一条一条往下发消息。

每条 `data:` 后面的 JSON，OpenAI 管它叫一个 chunk（行里写着 `"object":"chat.completion.chunk"`），我们叫它一个**分片**。

这个分片里要紧的只有 `delta`，也就是这一片新带来的东西：一个 `tool_calls` 数组，里面一项，`"index":0`，编号 `call_abc`，工具名 `read`，参数 `""`，还是空的。它对应输出里的 `toolcall_start`。

接下来三个分片，每个只带来一截参数：

```
data: {"id":"chatcmpl-tool","object":"chat.completion.chunk","created":1700000001,"model":"replay-model","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"path\":"}}]},"finish_reason":null}],"usage":null}
```

这一行的 `arguments` 是 `{\"path\":`，是 JSON 字符串里转义过的 `{"path":`。注意它没再带编号和工具名，只有 `"index":0`。程序得靠这个 `index` 知道：这一截接在第 0 个工具调用后面。后两个分片一样，带来 `"package` 和 `.json"}`。

然后是收尾的三行：

```
data: {"id":"chatcmpl-tool","object":"chat.completion.chunk","created":1700000001,"model":"replay-model","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}],"usage":null}

data: {"id":"chatcmpl-tool","object":"chat.completion.chunk","created":1700000001,"model":"replay-model","choices":[],"usage":{"prompt_tokens":30,"completion_tokens":14,"total_tokens":44}}

data: [DONE]
```

第一行的 `delta` 是空的，带来的是 `"finish_reason":"tool_calls"`：模型说完了，停下的原因是它要调用工具。屏幕上的 `结束原因：toolUse` 就是从这里翻译过来的。第二行的 `choices` 是空数组，只带用量：输入 30，输出 14。最后一行 `[DONE]` 不是 JSON，意思是「流到此结束」。

这里先说一件要紧的事：这两份文件是我们照着 OpenAI 公开文档里的格式手写的，不是从真实接口录下来的。真接口发来的分片长什么样，各家还有出入，后面会说。

## 动手改五次

下面五个试验，有的改回答文件，有的改代码。每个做完都用 `git checkout <文件>` 改回原样，再做下一个。

### 试验 1：先说一句话，再调两个工具

模型有时先说一句话，再一口气提好几个工具调用。我们把 `replay/toolcall.sse` 改成这样。在文件最前面加两行：

```
data: {"choices":[{"index":0,"delta":{"content":"我来读两个文件。"}}]}

```

再在原来的第 8 行（参数是 `.json\"}` 那一行下面的空行）后面加两行：

```
data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":1,"id":"call_def","function":{"name":"read","arguments":"{\"path\":\"go.mod\"}"}}]}}]}

```

加的行比原来的短，因为 `id`、`model` 这些字段程序用不上，省掉了。运行 `go run ./demo`，第二段变成：

```
start
text_delta      index=0 delta="我来读两个文件。"
toolcall_start  index=1
toolcall_delta  index=1 delta="{\"path\":"
toolcall_delta  index=1 delta="\"package"
toolcall_delta  index=1 delta=".json\"}"
toolcall_start  index=2
toolcall_delta  index=2 delta="{\"path\":\"go.mod\"}"
toolcall_end    index=1 id=call_abc name=read arguments={"path":"package.json"}
toolcall_end    index=2 id=call_def name=read arguments={"path":"go.mod"}
done
结束原因：toolUse
用量：输入 30，输出 14
```

看 `call_abc` 那一组。文件里它的 `"index"` 还是 0，屏幕上却成了 `index=1`。两个 index 不是一回事：文件里的是「第几个工具调用」，屏幕上的是第 1 章说的「回答里的第几块」。前面多了一块文字，它就排到了第 1 块。翻译的一方要把前一种换算成后一种。

![左边是文件里每个分片带的 "index"，右边是屏幕上的行，call_abc 那一组文件里是 "index":0、屏幕上是 index=1，铁头指着这一组](diagram/wire-index.svg)

还有一处：两个 `toolcall_end` 都排在最后，`call_def` 已经开始了，`call_abc` 才收尾。一个 `"index":1` 的分片到了，并不说明第 0 个调用的参数已经到齐，后面还可能有 `"index":0` 的分片。程序要等 `"finish_reason":"tool_calls"` 那一行，模型说完了，才知道每个调用都收齐了，这时按块的顺序一个一个收尾。旁白 1 会看分片真的交错着来是什么样。

改回去：`git checkout replay/toolcall.sse`。

### 试验 2：流在半路断了

网络会断，服务器会崩。我们让回答在第二截参数之后就没了：把 `replay/toolcall.sse` 从第 7 行到文件末尾全删掉，只留前 6 行。运行，第二段：

```
start
toolcall_start  index=0
toolcall_delta  index=0 delta="{\"path\":"
toolcall_delta  index=0 delta="\"package"
error           openai: stream ended before the model finished
结束原因：error
用量：输入 0，输出 0
```

最后是一个 `error`，写着模型还没说完流就结束了。可是从 HTTP 的角度看，服务器把文件发完、正常关了连接，什么错都没有。程序凭什么说这是出错？

先看看不这么判会怎样。`ai/openai.go` 里有四行专门干这件事，删掉它们：

```diff
-	if s.finishWire == "" {
-		yield(EventError{Message: s.errorMessage(errStreamCut)})
-		return
-	}
```

再运行：

```
start
toolcall_start  index=0
toolcall_delta  index=0 delta="{\"path\":"
toolcall_delta  index=0 delta="\"package"
done
结束原因：
用量：输入 0，输出 0
```

`done` 来了，就好像一切正常。结束原因却是空的，参数停在 `{"path":"package`，`toolcall_end` 也没来。拿到这条回答的 agent 会以为模型说完了。所以规矩是：没见到 `finish_reason` 的流，不管连接怎么结束的，都算出错。把两个文件都改回去。

![管子已经不出东西了，铁头拿着只到 {"path":"package 的半截纸条，指着板上标着 finish_reason 的空位](illustration/03-stream-cut.png)

### 试验 3：一个没见过的结束原因

`finish_reason` 只有几种值。我们认识 `stop`、`tool_calls`、`length`。要是来了别的呢？把 `replay/toolcall.sse` 第 9 行的 `"finish_reason":"tool_calls"` 改成 `"finish_reason":"content_filter"`。OpenAI 用这个值表示回答被内容审核拦下了。运行，第二段：

```
start
toolcall_start  index=0
toolcall_delta  index=0 delta="{\"path\":"
toolcall_delta  index=0 delta="\"package"
toolcall_delta  index=0 delta=".json\"}"
error           openai: unexpected finish_reason "content_filter"
结束原因：error
用量：输入 0，输出 0
```

不认识的值一律当出错，错误信息里写着那个值。参数虽然齐了，`toolcall_end` 也没发，所以这次调用不会被执行。改回去。

### 试验 4：接口不报用量

不是每个兼容接口都在流里报用量。把 `replay/text.sse` 的第 11、12 行删掉（带 `"usage":{"prompt_tokens":12` 的那行和它下面的空行）。运行，第一段：

```
start
text_delta      index=0 delta="你好"
text_delta      index=0 delta="，我是"
text_delta      index=0 delta="一个编程助手。"
done
结束原因：stop
用量：输入 0，输出 0
```

回答照样是 `done`，只是用量成了 0。没有用量不算出错，这一章就是这样处理的。改回去。

### 试验 5：读到一半喊停

和第 1 章的试验 3 一样，收到第一截参数就喊停。`demo/main.go` 改三处：

```diff
-		printEvents(stream(context.Background(), req))
+		ctx, cancel := context.WithCancel(context.Background())
+		printEvents(stream(ctx, req), cancel)
@@
-func printEvents(events iter.Seq[ai.AssistantEvent]) {
+func printEvents(events iter.Seq[ai.AssistantEvent], cancel func()) {
@@
 			fmt.Printf("toolcall_delta  index=%d delta=%q\n", e.ContentIndex, e.Delta)
+			cancel()
```

运行，第二段：

```
start
toolcall_start  index=0
toolcall_delta  index=0 delta="{\"path\":"
error           Request aborted
结束原因：aborted
用量：输入 0，输出 0
```

和假模型一模一样：喊停之后不再有新的一截，最后一个事件是 `aborted` 的 `error`。

这有什么难的？`demo/main.go` 先别改回去，再删掉 `ai/openai.go` 里读分片的循环开头那四行：

```diff
 	for data, err := range readSSE(body) {
-		if ctx.Err() != nil {
-			yield(EventError{Message: abortedMessage(s.content)})
-			return
-		}
```

再运行，第二段成了：

```
start
toolcall_start  index=0
toolcall_delta  index=0 delta="{\"path\":"
toolcall_delta  index=0 delta="\"package"
toolcall_delta  index=0 delta=".json\"}"
toolcall_end    index=0 id=call_abc name=read arguments={"path":"package.json"}
error           Request aborted
结束原因：aborted
用量：输入 0，输出 0
```

喊停以后，又来了两截参数和一个 `toolcall_end`。agent 要是看到 `toolcall_end` 就去执行工具，那用户按了停止，工具照样跑了。

为什么会这样？回放服务器一下子把整个文件发了过来，这些字节在喊停的时候就已经躺在程序的缓冲区里了。读缓冲区不碰网络，所以喊停拦不住它。只有每读一行都问一句「喊停了没有」，才拦得住。把两个文件都改回去。

![铁头拉下管子上写着 cancel() 的拉杆，管子不出东西了，桶里早已到手的纸条 "package、.json"} 和 toolcall_end 还在从出口往外滑](illustration/04-cancel-buffer.png)

五个试验做完，要处理的问题你都见过了：按 `index` 把参数拼回各自的调用，没有 `finish_reason` 算出错，认不出的结束原因算出错，用量可能没有，喊停要每一行都查。下面把代码写出来。

## 现在把它写出来

想自己敲，就把 `chapters/01-messages` 拷一份，在里面建 `ai/sse.go` 和 `ai/openai.go`（真模型）、`replay/`（回放服务器），再改 `demo/main.go`。第 1 章的其余文件原样不动。下面按敲的顺序走。

### 第 1 步：请求长什么样（`ai/openai.go`）

先是连接要的三样东西，`ai/openai.go`：

```go
// OpenAIConfig points NewOpenAI at an OpenAI-compatible Chat Completions endpoint.
type OpenAIConfig struct {
	BaseURL    string // includes /v1
	APIKey     string
	Model      string
	HTTPClient *http.Client // nil means http.DefaultClient
}
```

`BaseURL` 是接口地址，要带上 `/v1`，比如 `https://api.openai.com/v1`。请求会发到它后面加 `/chat/completions` 的地方。`HTTPClient` 不填就用 Go 标准库默认的那个。

`NewOpenAI` 交回一个 `StreamFunc`，和第 1 章假模型的 `Stream` 是同一个类型：

```go
// NewOpenAI returns a StreamFunc for an OpenAI-compatible Chat Completions endpoint.
func NewOpenAI(cfg OpenAIConfig) StreamFunc {
	return func(ctx context.Context, req Context) iter.Seq[AssistantEvent] {
		return func(yield func(AssistantEvent) bool) {
			streamOpenAI(ctx, cfg, req, yield)
		}
	}
}
```

三层 `func` 看着绕，其实每层各管一件事：最外层记住配置，中间一层就是 `StreamFunc`，最里层是第 1 章见过的 `iter.Seq`，读的一方开始 `range` 时才真正发请求。

发出去的请求体由 `buildOpenAIRequest` 拼出来。开头三个字段：

```go
	body := openAIRequest{
		Model:         cfg.Model,
		Stream:        true,
		StreamOptions: openAIStreamOpt{IncludeUsage: true},
	}
```

`Stream: true` 让接口一段一段地发，不然它会等整个回答生成完再一次发回来。`IncludeUsage` 请接口在最后多发一个只带用量的分片，就是我们在文件里见过的 `"choices":[]` 那一行。试验 4 删掉的就是它。

然后把我们的 `ai.Context` 翻译成 OpenAI 的消息列表：

```go
	if req.SystemPrompt != "" {
		body.Messages = append(body.Messages, openAIMessage{Role: "system", Content: text(req.SystemPrompt)})
	}
	for _, m := range req.Messages {
		switch m := m.(type) {
		case UserMessage:
			body.Messages = append(body.Messages, openAIMessage{Role: "user", Content: text(m.Text)})
```

系统提示词在 OpenAI 这里是消息列表里的第一条，角色叫 `system`。下面的 `switch` 你在第 1 章见过：按消息的实际类型挑分支。模型的回答翻成角色 `assistant`，工具调用放进它的 `tool_calls`；工具结果翻成角色 `tool`，用 `tool_call_id` 对上是哪一次调用。后两种到第 4 章才第一次发出去，代码已经写好，照着文件抄就行。`text` 是函数开头定义的一个小函数，交回字符串的指针：OpenAI 允许助手消息的 `content` 是 `null`（只有工具调用、没有文字的时候），所以这个字段是 `*string`，不填就是 `null`。`Tools` 翻成 `"type":"function"` 的工具声明。

### 第 2 步：一行一行读 SSE（`ai/sse.go`）

响应体是一长串字节。我们要从里面挑出每个 `data:` 后面的东西。`ai/sse.go`：

```go
		br := bufio.NewReader(r)
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				// A line without its newline is an incomplete event: the SSE spec discards it.
				if !errors.Is(err, io.EOF) {
					yield("", err)
				}
				return
			}
```

`br.ReadString('\n')` 读到下一个换行为止，交回这一行。读到头（`io.EOF`）就安静地结束；读出了别的错，就把错交出去。注释说的是一种边角情况：最后一行要是没有换行就结束了，说明它没发完，按 SSE 的规范丢掉。

拿到一行，挑出 `data:` 后面的内容：

```go
			if payload, ok := dataPayload(line); ok {
				if payload == "[DONE]" || !yield(payload, nil) {
					return
				}
			}
```

见到 `[DONE]` 就收工。别的行（空行、以冒号开头的注释行）`dataPayload` 都不认，跳过。`readSSE` 交回的是 `iter.Seq2[string, error]`，比第 1 章的 `iter.Seq` 多一个值，每次交出一对：一行内容和一个 error。

它的测试把这些情况都过了一遍：

```
go test ./ai -run TestReadSSE -v
```

```
=== RUN   TestReadSSE
=== RUN   TestReadSSE/stops_after_DONE
=== RUN   TestReadSSE/no_space_and_CRLF
=== RUN   TestReadSSE/comment_line
=== RUN   TestReadSSE/other_fields_and_multibyte
=== RUN   TestReadSSE/no_DONE
=== RUN   TestReadSSE/unterminated_last_line_is_dropped
=== RUN   TestReadSSE/line_longer_than_the_Scanner_limit
--- PASS: TestReadSSE (0.00s)
    --- PASS: TestReadSSE/stops_after_DONE (0.00s)
    --- PASS: TestReadSSE/no_space_and_CRLF (0.00s)
    --- PASS: TestReadSSE/comment_line (0.00s)
    --- PASS: TestReadSSE/other_fields_and_multibyte (0.00s)
    --- PASS: TestReadSSE/no_DONE (0.00s)
    --- PASS: TestReadSSE/unterminated_last_line_is_dropped (0.00s)
    --- PASS: TestReadSSE/line_longer_than_the_Scanner_limit (0.00s)
=== RUN   TestReadSSEYieldsReadError
--- PASS: TestReadSSEYieldsReadError (0.00s)
PASS
ok  	afz/ai	1.153s
```

子测试的名字就是规则：`[DONE]` 之后的不读，`data:` 后面没有空格、行尾是 `\r\n` 也认，注释行跳过，没换行的最后一行丢掉。最后一个说的是很长的行，见旁白 2。测试是一个字节一个字节喂进去的（`iotest.OneByteReader`），因为网络上的数据在哪儿断开是说不准的。

### 第 3 步：发请求，喊停，收拾连接（`ai/openai.go`）

`streamOpenAI` 发请求。建请求的这一行最要紧：

```go
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL+"/chat/completions", bytes.NewReader(payload))
```

`ctx` 交给了请求。从这以后，只要有人调用 `cancel()`，Go 的 HTTP 客户端就会掐掉这个连接：还在等响应的，等待立刻结束；正在读响应体的，下一次从网络读就会报错。喊停不用我们自己去关连接。

请求发出去，有三种结局：

```go
	resp, err := client.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			yield(EventError{Message: abortedMessage(nil)})
			return
		}
		fail("openai: request failed: %v", err)
		return
	}
	// Runs when the consumer breaks out early too, which frees the connection.
	defer resp.Body.Close()
```

发送失败时先问 `ctx.Err()`：是被喊停的，就交一条 `aborted` 的回答（`abortedMessage` 是第 1 章 `faux.go` 里的，原样拿来用）；不是，就是真的出错了，交一条 `error` 的回答。`fail` 是这个函数开头定义的小函数，专门拼这种回答。

最后一行的 `defer resp.Body.Close()` 是说：这个函数不管从哪里返回，返回前都把响应体关掉，连接就还回去了。注释里提到的「读的一方中途 break」是什么情况？第 1 章说过，读的一方不读了，`yield` 会返回 `false`，我们的代码一路 `return` 出来，`defer` 就在这时候执行。

这两件事各有一个测试，用的是一个特别的服务器：发出一个分片之后就一直不说话，直到客户端走掉。跑一下：

```
go test ./ai -run 'TestOpenAIAbort|TestOpenAIEarlyBreak' -v
```

```
=== RUN   TestOpenAIAbort
--- PASS: TestOpenAIAbort (0.00s)
=== RUN   TestOpenAIEarlyBreakClosesConnection
--- PASS: TestOpenAIEarlyBreakClosesConnection (0.05s)
PASS
ok  	afz/ai	0.520s
```

`TestOpenAIAbort` 在服务器不说话的时候喊停，看程序会不会一直等下去。`TestOpenAIEarlyBreakClosesConnection` 读到第一个事件就 `break`，然后看服务器那边两秒之内有没有发现客户端走了。

那句 `defer` 删掉会怎样？试一下。删掉 `defer resp.Body.Close()` 这一行，再跑第二个测试。这次加上 `-timeout 10s`，不然它会一直卡着：

```
go test ./ai -run TestOpenAIEarlyBreak -v -timeout 10s
```

```
=== RUN   TestOpenAIEarlyBreakClosesConnection
    openai_test.go:396: the server still sees the connection 2s after the consumer stopped
2026/11/30 18:53:04 httptest.Server blocked in Close after 5 seconds, waiting for connections:
  *net.TCPConn 0x5802aa882010 127.0.0.1:54731 in state active
panic: test timed out after 10s
```

后面还有一长段调用栈，没贴。时间、地址和端口每次不一样。读的一方早就走了，连接却一直挂着，测试结束时测试服务器想关门都关不上。真接口上这就是一条占着不放的连接，agent 每中途停一次就漏一条。改回去：`git checkout ai/openai.go`。

![铁头拿着一张纸条走开了，挂着 resp.Body 标签的水管还插在服务器上没拔](illustration/05-hose-left.png)

状态码不是 2xx 的也是失败，比如被限流的 429。这时候把响应体的前 500 个字节放进错误信息，告诉你对方说了什么。回放服务器在回答用完以后会回 500，可以看一眼：在 `demo/main.go` 的 `requests` 里加第三个请求：

```diff
 		{SystemPrompt: "你是一个编程助手。", Messages: []ai.Message{ai.UserMessage{Text: "读一下 package.json"}}, Tools: tools},
+		{Messages: []ai.Message{ai.UserMessage{Text: "再来一次"}}},
 	}
```

运行，最后多出一段：

```

error           openai: HTTP 500: replay: no fixture left for request 3

结束原因：error
用量：输入 0，输出 0
```

没有 `start`，因为一个分片都没收到。错误信息里间隔的那个空行，是回放服务器发来的文字自带的换行。失败照样是一条回答，和第 1 章是一个路数。改回去。

### 第 4 步：一个分片变成几个事件（`ai/openai.go`）

现在进到这一章的主体：读着分片，把回答一块一块地拼起来。拼的过程中要记几样东西：

```go
type openAIStream struct {
	content    []AssistantContent
	usage      Usage
	started    bool
	calls      map[int]int // wire "index" -> content index, for every tool call not ended yet
	finishWire string
}
```

`content` 是到这一刻为止拼好的回答。`calls` 是一张表，把试验 1 里那两种 index 对上：键是接口那边的第几个调用，值是它在回答里是第几块。还没收尾的工具调用都在表里，一个分片带着 `"index":0` 来，查表就知道这一截该接到哪一块上。`finishWire` 记下接口发来的 `finish_reason` 原文。

每个分片交给 `apply`。它先发 `start`（只发一次），记下用量，然后看 `delta` 里有什么：

```go
	if delta := choice.Delta.Content; delta != "" {
		if !s.applyText(delta, yield) {
			return false
		}
	}
	for _, tc := range choice.Delta.ToolCalls {
		if !s.applyToolCall(tc.Index, tc.ID, tc.Function.Name, tc.Function.Arguments, yield) {
			return false
		}
	}
```

有文字，交给 `applyText`；有工具调用，一项一项交给 `applyToolCall`。每个调用都包在 `if !...{ return false }` 里，第 1 章说过为什么：读的一方不读了，就不能接着发。

`applyToolCall` 的上半，决定这一截是不是一个新调用：

```go
	index, ok := s.calls[wireIndex]
	if !ok {
		s.content = append(s.content, ToolCall{ID: id, Name: name})
		index = len(s.content) - 1
		s.calls[wireIndex] = index
		if !yield(EventToolCallStart{ContentIndex: index, Partial: s.snapshot()}) {
			return false
		}
	}
```

表里查不到这个 `index`，就是一个新调用：在回答末尾加一块 `ToolCall`，把两个 index 记进表里，发 `toolcall_start`。查得到，就是接着一个已经开始的调用，什么都不用新建。试验 1 里 `"index":1` 一到，表里多了一项，`call_abc` 那一项还留着。

下半，把这一截接上：

```go
	call := s.content[index].(ToolCall)
	// Usually only the first item carries the id and the name, but some endpoints send them later.
	call.ID, call.Name = cmp.Or(call.ID, id), cmp.Or(call.Name, name)
	call.Arguments = append(call.Arguments, arguments...)
	s.content[index] = call
	if arguments == "" {
		return true
	}
	return yield(EventToolCallDelta{ContentIndex: index, Delta: arguments, Partial: s.snapshot()})
```

编号和工具名一般只在一个调用的第一个分片里有，注释说的是例外：有的接口晚一点才发。`cmp.Or` 返回两个参数里第一个不是空字符串的那个，所以已经有的编号不会被后来的空字符串盖掉，还空着的会被晚到的填上。第 1 章说过，参数在路上的时候解析不了，所以这里只管往后接字节，不解析。顺序还是第 1 章那条规矩：先改 `content`，紧接着发宣布这次改动的事件。只有一个例外：晚到的编号或工具名要是跟着空参数来，这一截没有事件可发，读的一方要到下一个事件的 `Partial` 里才看到它，最晚在 `toolcall_end` 里。

`endToolCalls` 给还开着的调用收尾：

```go
	open := slices.Sorted(maps.Values(s.calls))
	clear(s.calls)
	for _, index := range open {
```

Go 的 map 遍历起来顺序不定，所以先把表里的块号取出来排好序，再按回答里的顺序，每个调用发一个 `toolcall_end`，带上拼好的完整参数，最后表清空。它只在 `finish_reason` 到的时候被叫到：在那之前，任何一个调用都可能还有分片要来。收尾时参数要是一个字都没有，就填成 `{}`，因为不带参数的工具调用，参数也该是一个空的 JSON 对象。

### 第 5 步：流怎么结束（`ai/openai.go`）

最后是 `parseOpenAIStream`，它把上面这些串起来，也是五个试验的答案所在。循环开头：

```go
	for data, err := range readSSE(body) {
		if ctx.Err() != nil {
			yield(EventError{Message: abortedMessage(s.content)})
			return
		}
		if err != nil {
			message := fmt.Sprintf("openai: reading the stream failed: %v", err)
			if errors.Is(err, io.ErrUnexpectedEOF) {
				message = errStreamCut
			}
			yield(EventError{Message: s.errorMessage(message)})
			return
		}
```

开头四行就是试验 5 后半删掉的那四行：每读一行先问喊停了没有，喊停了就带着已经拼好的 `content` 交一条 `aborted` 的回答。再往下处理读的错误。`io.ErrUnexpectedEOF` 是 HTTP 响应体没收完连接就断了，这时候的说法和试验 2 一样，都是 `stream ended before the model finished`。

一个分片的 JSON 解析不了，也是出错，错误信息里带着那一行原文。`data:` 后面什么都没有的空行跳过。

`finish_reason` 怎么翻译，写在一张表里：

```go
var stopReasons = map[string]StopReason{
	"stop":       StopReasonStop,
	"tool_calls": StopReasonToolUse,
	"length":     StopReasonLength,
}
```

三种值对应第 1 章的三种结束原因。`apply` 里查这张表，查不到的值就是试验 3 的 `unexpected finish_reason "content_filter"`。查到了，记进 `finishWire`，再给还开着的工具调用收尾。

循环结束以后：

```go
	if s.finishWire == "" {
		yield(EventError{Message: s.errorMessage(errStreamCut)})
		return
	}
	// The usage chunk follows the finish_reason chunk, so Done waits for the end of the stream.
	yield(EventDone{Message: AssistantMessage{
		Content:    cloneContent(s.content),
		StopReason: stopReasons[s.finishWire],
		Usage:      s.usage,
	}})
```

前四行就是试验 2 删掉的那四行：没见过 `finish_reason`，就是被截断了。后面的注释解释了为什么 `done` 不在 `finish_reason` 一到就发：用量是在它后面单独来的，得等流读完。接口不报用量时 `s.usage` 一直是零值，就是试验 4 看到的 0 和 0。

（循环结束后还有一次喊停检查，和循环开头那次一样，管的是最后一行之后才喊停的情况。）

### 第 6 步：回放服务器和 demo（`replay/`、`demo/main.go`）

回放服务器在 `replay/replay.go`，五十来行。两份回答文件是用 `//go:embed` 编进程序里的，Go 编译时会把文件内容放进紧跟着的那个变量：

```go
// ToolCallReply is a streamed call of the read tool.
//
//go:embed toolcall.sse
var ToolCallReply []byte
```

`Serve` 在 `127.0.0.1` 上挑一个空闲端口起服务器，每收到一个 `POST /chat/completions` 就按顺序回一份文件，回完了回 500。它在 `replay` 包里而不在 `ai` 包里，因为它是测试和 demo 用的道具，不是模型层的一部分。

`demo/main.go` 的 `printEvents` 和第 1 章读事件的 `for` 一样，只是放在一个函数里，好让两次请求共用。另外有一个 `--real` 开关，用来接你自己的真接口。

### 接你自己的接口

`--real` 从三个环境变量读配置：

- `AFZ_BASE_URL`：接口地址，带 `/v1`。
- `AFZ_API_KEY`：密钥，放在请求头 `Authorization: Bearer` 后面发出去。
- `AFZ_MODEL`：模型名。

少设了哪个，它会告诉你。三个都不设，运行 `go run ./demo --real`：

```
openai: missing environment variables; set them, for example:
  export AFZ_BASE_URL=https://api.openai.com/v1
  export AFZ_API_KEY=sk-...
  export AFZ_MODEL=gpt-4o-mini
exit status 1
```

最后一行是 `go run` 自己打印的，说程序以状态 1 退出。照着设好，再运行，它会问模型「用一句话介绍你自己」，把回答的文字边收边打印出来。

有四件事要先说清楚：

- `--real` 这条路我们没有对着真接口跑过。自动测试只用回放服务器和测试里的本机服务器，两份回答文件又是照文档手写的。「OpenAI 兼容」是一族接口，各家在工具调用怎么分片、结束原因、用量上都有出入。你接上以后要是看到奇怪的结果，先怀疑这里。
- 不支持要求把思考内容原样传回去的推理模型。这类模型会在回答里多带一段推理，下一轮还要求你把它送回去。我们的消息里没有地方放它（第 1 章没做思考块），所以一到工具调用的那一轮就会被接口拒绝。请选普通的对话模型。
- 有的接口不报用量，这时候你会看到试验 4 那样的 0 和 0。
- 接口发来的结束原因不在 `stop`、`tool_calls`、`length` 里，回答就会以试验 3 那样的 `error` 收尾。

### 全部测试

```
go test -race ./...
```

```
ok  	afz/ai	1.564s
?   	afz/demo	[no test files]
ok  	afz/replay	1.915s
```

耗时每次不一样。`ai/openai_test.go` 把试验里做过的不少事固定成了测试：两个工具调用、两个调用的分片交错着来、编号和工具名晚到、参数为空、`length`、`content_filter`、HTTP 429、流在两行之间断、流在一行中间断、空的 `data:` 行、解析不了的分片、喊停、中途 `break`。

## 旁白

主线走完了。下面两段是绕开的东西，跳过不影响后面的章节。

### 旁白 1：两个调用的分片交错着来

试验 1 里两个调用的分片是一个接一个来的。要是交错着来呢？每一截都带着 `index`，接收的一方该靠它，而不是靠先后顺序，认出这一截属于哪个调用。我们在 `replay/toolcall.sse` 第 4 行（参数是 `{\"path\":` 那个分片下面的空行）之后，插进试验 1 里 `call_def` 的那两行。运行，第二段：

```
start
toolcall_start  index=0
toolcall_delta  index=0 delta="{\"path\":"
toolcall_start  index=1
toolcall_delta  index=1 delta="{\"path\":\"go.mod\"}"
toolcall_delta  index=0 delta="\"package"
toolcall_delta  index=0 delta=".json\"}"
toolcall_end    index=0 id=call_abc name=read arguments={"path":"package.json"}
toolcall_end    index=1 id=call_def name=read arguments={"path":"go.mod"}
done
结束原因：toolUse
用量：输入 30，输出 14
```

`call_def` 插在 `call_abc` 的两截参数中间，两个调用照样各拼各的。后两截带着 `"index":0`，`calls` 表里查到第 0 块，就接在 `call_abc` 后面。要是换一种更省事的写法，手上一次只开一个调用，`index` 一变就把它收尾，这里就会拼出三个调用：`call_abc` 只有半截参数 `{"path":`，后两截成了一个没有编号、没有名字的第三个调用，第 4 章的循环会拿着它去执行工具。所以收尾要等 `finish_reason`。真接口会不会这样交错着发，我们没有验证过；代码只认 `index`，两种来法都拼得对。`ai/openai_test.go` 里的 `TestOpenAIInterleavedToolCalls` 把这种情况固定了下来。改回去。

![五个分片按 0、0、1、0、0 的 index 到达，第 4、5 个分片按 index 接回 call_abc，拼成两个完整的调用，铁头指着 call_abc](diagram/interleaved.svg)

### 旁白 2：为什么不用 bufio.Scanner

Go 里按行读，最常见的是 `bufio.Scanner`。它有个上限：默认一行最多 64KB，超过就报错停下。而一个分片可以很长，比如模型一口气把一整个文件的内容写进工具参数里。所以 `readSSE` 用的是 `bufio.Reader` 的 `ReadString`，它没有这个上限。代码里那行注释说的就是这件事，测试 `line_longer_than_the_Scanner_limit` 喂了一行 20 万个字符进去。

## 对照 pi

pi 的模型层 `packages/ai` 也接 OpenAI 的 Chat Completions，但它要接的远不止这一种。下面每条都对着 `v1.7.0` 的源码。

**接口和模型服务是两层。** 在 pi 里，一家模型服务就是一个能接的地方，比如 DeepSeek、Groq：它有哪些模型、密钥怎么取、流里有哪些怪癖，都归它管。接口是线上协议，也就是请求和分片长什么样。pi 的文档写道，很多家模型服务[共用同一种接口的实现](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/README.md#L247)。三个数字：

- [`KnownApi`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L66) 列了 10 种对话接口。数法：数 `types.ts` 里 `KnownApi` 的联合类型有几个字符串。图片和分类各有自己的类型，不算在内。
- [`KnownProvider`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L93) 列了 43 家模型服务。数法同上。
- [`packages/ai/src/providers/`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/providers) 下有 30 个文件含有字符串 `openai-completions`。数法：`git grep -l 'openai-completions' v1.7.0 -- packages/ai/src/providers/ | wc -l`。其中 `compat-schema.ts` 是兼容开关的定义，不是模型服务，其余 29 个都是模型服务的定义，比如 [DeepSeek](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/providers/deepseek.ts#L6)。开头说的 29 就是这个数。OpenAI 自家的模型服务反而不在里面，它走的是 [`openai-responses`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/providers/openai.ts#L9)。

我们只有一种接口，也没有模型服务这一层：三个环境变量指到哪儿，就连哪儿。

**两种接口长得不一样。** 拿 OpenAI Chat Completions 和 Anthropic Messages 比：

| 接口 | 系统提示词放在哪 | 工具调用怎么表示和分片 | 工具结果怎么送回 |
| --- | --- | --- | --- |
| `openai-completions` | 消息列表里一条[角色为 `system` 的消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L1152)；pi 对 OpenAI 自家的推理模型改用 `developer` | 助手消息的 [`tool_calls`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L1274)，参数是一段 JSON 字符串；流里每个分片的 [`delta.tool_calls`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L569) 带 `index`，参数一截一截在 `function.arguments` 里 | 一条[角色为 `tool` 的消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L1340)，用 `tool_call_id` 对上调用 |
| `anthropic-messages` | 请求顶层的 [`system` 字段](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/anthropic-messages.ts#L1393)，不在消息列表里 | 内容里的一块 [`tool_use`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/anthropic-messages.ts#L1631)，参数 `input` 是 JSON 对象；流里先来 [`content_block_start`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/anthropic-messages.ts#L892)，参数由 [`input_json_delta`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/anthropic-messages.ts#L929) 的 `partial_json` 一截一截送来，[`content_block_stop`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/anthropic-messages.ts#L945) 收尾，靠块的 `index` 对上 | `user` 消息里的 [`tool_result` 块](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/anthropic-messages.ts#L1490)，用 `tool_use_id` 对上；同一轮的几个结果[合进一条 `user` 消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/anthropic-messages.ts#L1674) |

Anthropic 这边，一个工具调用什么时候开始、什么时候结束，接口自己会说；OpenAI 这边只有 `index`，一个调用的参数什么时候到齐，接口不说，只能等 `finish_reason`，这就是旁白 1 里收尾要等到最后的来历。其余 8 种接口只列名字：`mistral-conversations`、`openai-responses`、`azure-openai-responses`、`openai-codex-responses`、`bedrock-converse-stream`、`google-generative-ai`、`google-vertex`、`pi-messages`。

**工具调用的增量，pi 不急着收尾。** pi 的 OpenAI 实现按 `index` 把工具调用记在[一张表里](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L405)，`index` 查不到时再按编号查。新来的一截参数接到表里对应的那个调用上，同时[边收边解析](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L585)，解析靠的是 [`ToolCallArgumentsStream`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/utils/streaming-json.ts#L452)，所以半截参数里已经能读到的字段，界面就能先显示。所有的块等流读完了才[一起收尾](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L602)，发出各自的 `toolcall_end`。这样交错着来的分片也拼得对。源码没有写为什么选这种写法。我们的 `calls` 和 pi 的 [`toolCallBlocksByIndex`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L331) 是同一个做法。我们这样做，为的是旁白 1 那件事：一截参数接到哪个调用上，只看它带的 `index`，不看它排在第几。我们没有按编号查的那一步，收尾也早一点，在 `finish_reason` 那一行，不等流读完。

**结束原因和截断。** pi 的 [`mapStopReason`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L1505) 比我们的表多认几个值：`end` 也算 `stop`，`function_call` 也算 `toolUse`，`content_filter` 翻成带说明的 `error`，其余的值都翻成 `error`，说明里写着原值。流读完了没见过 `finish_reason`，它也当出错，说法是 [`Stream ended without finish_reason`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L622)，和试验 2 是同一个判断。喊停也一样走 `ctx` 这样的路：它把调用方的 `signal` [交给 HTTP 请求](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L292)，出错时[看 `signal` 有没有被喊停](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L633)，决定结束原因是 `aborted` 还是 `error`。

**同一种接口，各家不一样，模型服务这层就大了。** pi 的文档说，[很多家模型服务都实现了 `openai-completions`，彼此有细小的差别](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/README.md#L1521)，所以它按地址自动判断，判断不了的由使用者通过 `compat` 字段说明。这些开关的定义[一共 30 个](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/providers/compat-schema.ts#L196)。和这一章直接相关的就有好几个：

- 接口支不支持在流里报用量，[`supportsUsageInStreaming`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/providers/compat-schema.ts#L211)。还有接口把用量放错了地方，pi 的注释点了 Moonshot 的名，[到 `choice.usage` 里去找](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L479)。
- 接口发不发 `finish_reason`，[`supportsFinishReason`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/providers/compat-schema.ts#L218)。不发的，pi 在流结束时按有没有工具调用推断 `stop` 还是 `toolUse`。
- 有的接口不让用户消息紧跟在工具结果后面，pi 就[在中间垫一条助手消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L1161)。
- 推理模型要求传回思考内容的，DeepSeek 默认[打开 `requiresReasoningContentOnAssistantMessages`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L1601)。这就是我们不支持这类模型的那件事。

判断按的是模型服务的名字和地址，见 [`detectCompat`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L1536)。我们一个开关都没有，接上的接口要是有这些差别，就会碰上「接你自己的接口」里说的那些情况。

**密钥从每家模型服务自己的环境变量取。** pi 有一张表，[一家模型服务对应一个或几个变量](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/env-api-keys.ts#L73)，比如 OpenAI 是 [`OPENAI_API_KEY`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/env-api-keys.ts#L91)，DeepSeek 是 `DEEPSEEK_API_KEY`，Anthropic 列了 `ANTHROPIC_AUTH_TOKEN`、`ANTHROPIC_OAUTH_TOKEN`、`ANTHROPIC_API_KEY` 三个。文档里有[完整的对照表](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/README.md#L488)。地址不用设，写在模型服务的定义里，比如 DeepSeek 的 [`baseUrl`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/providers/deepseek.ts#L10)。我们没有模型服务这一层，所以地址、密钥、模型名都由你用 `AFZ_` 开头的三个变量给。

## 你现在手里有什么

回到开头的问题：接真模型，是不是等响应到齐、解析一个 JSON 就行？现在你知道不是。响应是一行一行的 SSE，每行一个分片；工具参数要按 `index` 一截一截拼回去；没有 `finish_reason` 就是被截断了；喊停要每一行都查。

具体到代码，你手里有这些：

- `ai.NewOpenAI(cfg)`：一个接 OpenAI Chat Completions 的 `StreamFunc`，和假模型可以互换。
- `ai.OpenAIConfigFromEnv(os.Getenv)`：从 `AFZ_BASE_URL`、`AFZ_API_KEY`、`AFZ_MODEL` 读配置，少了哪个就说哪个。
- `replay.Serve(...)`：一个本机的假接口，按顺序回放你给的 SSE 文件，写测试时不用联网。
- 一份清单，写着这条路上没验证过、不支持的东西。

到这里，模型会提出「帮我读个文件」，可还没有人去读。第 3 章做工具：声明工具、校验参数，再写出第一个真能读文件的 `read`。

## 这一章的文件

```changes
A ai/openai.go
A ai/openai_test.go
A ai/sse.go
A ai/sse_test.go
M demo/main.go
A replay/replay.go
A replay/replay_test.go
A replay/text.sse
A replay/toolcall.sse
```

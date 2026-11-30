# agent-from-zero

一本中文教程，带你用 Go 从零写出一个 LLM agent，以及包在它外面、让它真正能用的 harness。读者设定是这样一个人：每天写代码，用过 ChatGPT 这类产品，没做过 agent，会别的语言，刚接触 Go。每一章都有一条 `go run ./demo` 命令，不要 API key，不联网，一分钟之内出结果。代码只用 Go 标准库，没有第三方依赖。参照实现是开源项目 [pi](https://github.com/earendil-works/pi)，版本固定在 `v1.7.0`；每章都有一节「对照 pi」，指到它源码里具体的文件和行。

在线阅读：<https://nosugarcoffee.github.io/agent-from-zero/>

要解决的问题对任何 harness 都一样：回答一小段一小段地到，模型给的参数不可信，对话会超出模型的窗口，模型生成的命令不能随便执行。解决的办法，教程只给一种：pi 这一派的设计，用 Go 简化重写。它是被实际产品验证过的一种设计，不是唯一的一种，教程也不拿它和别的设计比。学完以后，你手里有一个能跑的 harness，也知道每个设计决定背后的理由；将来换一种设计，你会知道自己改的是哪个决定。

## 全景地图

```
┌─ 界面 ──────────────────────────────────────────────┐
│ 一次性输出 · JSON 事件流 · 交互式终端 · RPC · SDK     │
├─ Harness ───────────────────────────────────────────┤
│ 上下文组装    内置工具      执行环境与安全（沙箱）     │
│ 会话持久化    上下文压缩    出错与重试                │
│ 扩展机制      外部工具接入  多 agent        配置      │
├─ Agent 核心 ────────────────────────────────────────┤
│ 循环 · 工具调用与校验 · 事件 · 中断 · 消息排队        │
├─ 模型层 ────────────────────────────────────────────┤
│ 统一消息格式 · 流式事件 · provider 适配 · 鉴权        │
└─────────────────────────────────────────────────────┘
  贯穿各层：可观测性（事件、用量、成本） · 测试与评测
```

每一块解决什么问题、在 pi 的哪里，见[序章](chapters/00-map/)。

## 章节

[**序章：地图与一条 prompt 的旅程**](chapters/00-map/)：agent 和 harness 各是什么，全景地图，pi 的仓库结构，以及一条 prompt 在 pi 里从命令行走到会话文件的全过程。没有代码。

**第一部分：模型层**

- [第 1 章 消息、流式事件和假模型](chapters/01-messages/)：把模型的回答拆成一串事件来读，写一个照台词回答、不联网的假模型，后面每一章都拿它跑。
- [第 2 章 接上真模型](chapters/02-real-model/)：接 OpenAI 的 Chat Completions 流式接口，解析 SSE，把分片到达的工具参数拼回来，翻译成第 1 章的事件。

**第二部分：Agent 核心**

- [第 3 章 工具：定义、校验、执行](chapters/03-tools/)：声明工具，手写一个 JSON Schema 校验器，把每一种失败都变成交还给模型的工具结果。
- [第 4 章 Agent 循环](chapters/04-agent-loop/)：请求模型、执行工具、送回结果，一直转到模型不再调用工具，每一步发一个事件；一条消息里的多个工具并行执行。
- [第 5 章 有状态的 Agent：订阅、中断、插话与排队](chapters/05-agent/)：一个记着整段对话的 `Agent`，运行中可以喊停、插话、排一句后续消息。

**第三部分：Harness**

下面八章和终章只列标题：

- 第 6 章 最小 harness
- 第 7 章 两种界面：交互式终端与 JSON 事件流
- 第 8 章 会话持久化
- 第 9 章 钩子与扩展
- 第 10 章 执行环境与权限
- 第 11 章 上下文压缩
- 第 12 章 出错与重试
- 第 13 章 技能与提示词模板

**终章：地图上没写代码的部分**（MCP、多 agent、可观测性与评测、崩溃恢复）

## 怎么学

按顺序读。每一章只加一种能力，后一章建立在前一章之上。

每一章先跑 demo，再读正文。进入章节目录，运行：

```
cd chapters/01-messages
go run ./demo
```

正文从这段输出讲起，然后带你改几行代码再运行，让这一章要处理的问题先在你的终端里发生，最后才把代码一块一块写出来。

每一章的目录都是一份完整的快照：包含到这一章为止的全部代码，是一个独立的 Go 模块，单独拷走也能跑。章节之间不互相 import。所以想看这一章比上一章多了什么，直接比较两个目录：

```
diff -r chapters/03-tools chapters/04-agent-loop
```

`README.md` 和配图每章各不相同，其余文件只要没出现在这一章末尾的文件清单里，就和上一章逐字节相同。

## 环境要求

- Go 1.23 或更新的版本。事件流用的是 Go 1.23 加入的迭代器函数 `iter.Seq`。
- macOS 或 Linux。教程不支持 Windows。

仓库根目录有两条命令，各自遍历所有带代码的章节：

- `make check`：每章 `gofmt` 没有改动、`go vet` 通过、`go.mod` 里没有第三方依赖；没出现在文件清单里的文件和上一章逐字节相同；README 里 `demo` 代码块和 `go run ./demo` 的真实输出一字不差；所有指向 pi 的链接都写的是 `v1.7.0`。
- `make test`：每章运行 `go test -race ./...`。测试只用假模型和本机的回放服务器，不联网。在 Linux 上，`-race` 要用 cgo，机器上得有 C 编译器（比如 gcc）。

`make check` 默认只看 pi 链接的版本号。把环境变量 `PI_REPO` 设成本地 pi 仓库的路径，它还会核对 `v1.7.0` 这个标签指向记录在案的提交 `fb0fe823539f6d04850f6e34748c01f01f212e1f`，每个链接指向的文件在这个版本里存在，行号不超过文件的长度：

```
PI_REPO=/path/to/pi make check
```

`/path/to/pi` 换成你本地 pi 仓库的路径。还没有的话，先用 `git clone https://github.com/earendil-works/pi` 克隆一份。

## 接真实模型

第 2 至 5 章的 demo 都能加 `--real` 接你自己的模型接口：

```
cd chapters/02-real-model
export AFZ_BASE_URL=https://api.openai.com/v1
export AFZ_API_KEY=sk-...
export AFZ_MODEL=gpt-4o-mini
go run ./demo --real
```

- `AFZ_BASE_URL`：接口地址，带 `/v1`。
- `AFZ_API_KEY`：密钥，放在请求头 `Authorization: Bearer` 后面发出去。
- `AFZ_MODEL`：模型名。

少设了哪个，程序会报错，并告诉你要设什么。

接口要兼容 OpenAI 的 Chat Completions 流式格式。这条路没有对着真实接口实测过：自动测试只用本机的回放服务器，回放的素材是按 OpenAI 公开文档的格式手写的。「OpenAI 兼容」是一族接口，各家在工具调用怎么分片、结束原因、用量、报错格式上都有出入。你接上以后要是看到奇怪的结果，先怀疑这里。

不支持的情况：

- 要求把思考内容原样传回去的推理模型。我们的消息里没有思考块，这类模型在工具调用的那一轮会报错。请选普通的对话模型。
- 有的接口不在流里返回用量。第 11 章的压缩要估算对话有多长，遇到这种接口只能退回到按字符估算。
- 限流和上下文溢出的报错格式各家不同。第 12 章只认 HTTP 状态码和 OpenAI 公开文档里的报错格式。

## 术语表

代码里的名字沿用 pi 的词汇，写法按 Go 的习惯；事件名的字符串和 pi 完全一样。

| 中文 | 英文 | 代码里 | 意思 |
| --- | --- | --- | --- |
| agent | agent | `RunAgentLoop`、`Agent` | 一个循环：把对话发给模型，执行模型要求的工具，把结果送回去，直到模型不再调用工具 |
| harness | harness | 第 6 章起 | 包在循环外面、让它真正能用的那一层：系统提示词、内置工具、会话存盘、压缩、重试、权限、界面 |
| 轮 | turn | `turn_start`、`turn_end` | 请求一次模型，加上执行它要的工具 |
| 工具调用 | tool call | `ToolCall` | 模型在回答里写明要用哪个工具、参数是什么 |
| 工具结果 | tool result | `ToolResultMessage` | 工具执行完交还给模型的消息；失败时 `IsError` 为真 |
| 插话 | steer | `Steer` | 运行中插进来的一句话，这一轮的工具做完就进对话 |
| 后续消息 | follow-up | `FollowUp` | 排着队的一句话，agent 本来要停下时才进对话 |
| 流式事件 | stream event | `AssistantEvent` | 模型回答一小段一小段到达时，每到一段交出的一个事件 |
| 结束原因 | stop reason | `StopReason` | 模型为什么停下：`stop`、`toolUse`、`length`、`error`、`aborted` |
| 上下文 | context | `ai.Context`、`AgentContext` | 一次请求发给模型的全部内容：系统提示词、对话、工具声明 |
| 会话 | session | 第 8 章 | 存在文件里、能恢复和分支的一段对话 |
| 压缩 | compaction | 第 11 章 | 对话超出窗口时，用摘要代替旧消息 |
| 系统提示词 | system prompt | `SystemPrompt` | 给模型定规矩的话，放在对话前面 |
| 模型服务 | provider | 第 2 章 | 提供模型接口的厂商或网关 |
| 假模型 | faux model | `ai.NewFaux` | 照台词回答、不联网的模型，测试和 demo 都用它 |

## Go 和 TypeScript 对照

pi 是 TypeScript 写的。读「对照 pi」时，下面这些概念是一一对应的：

| TypeScript（pi） | Go（本教程） | 在哪里 |
| --- | --- | --- |
| `AbortSignal`，作为参数传给要中断的函数 | `context.Context`，总是第一个参数；调用 `cancel()` 喊停 | 第 1 章起，例如 `RunAgentLoop(ctx, ...)` |
| `Promise.all` 等一批并行的工具调用 | 每个工具调用起一个 goroutine，各自写进结果切片里属于自己的一格，再从一个容量等于调用数的 channel 里收完成通知，收齐为止 | 第 4 章 `agent/loop.go` 的 `executeToolCalls` |
| 异步迭代器，`for await (const event of stream)` | 迭代器函数 `iter.Seq`，用 `for event := range stream` 读 | 第 1 章 `ai/stream.go` 的 `StreamFunc` |
| 联合类型，`switch (event.type)` 分支 | 带未导出方法的接口加几个结构体，`switch e := event.(type)` 分支；消息接口例外，只有导出方法 `Role()` | 第 1 章 `ai/event.go`、`ai/message.go` |
| 动态 `import()`，运行时从目录加载扩展 | 编译期注册：主程序创建会话时把要用的扩展列出来 | 第 9 章 |
| 单线程事件循环，两段代码不会同时改同一个状态 | goroutine 真的会同时跑，运行中会变的状态用 `sync.Mutex` 保护 | 第 5 章 `agent/agent.go` 的 `mu` |

## 致谢与许可

教程的设计借鉴自 [pi](https://github.com/earendil-works/pi) 的 [`v1.7.0`](https://github.com/earendil-works/pi/tree/v1.7.0) 版本，pi 以 [MIT 许可](https://github.com/earendil-works/pi/blob/v1.7.0/LICENSE)发布。教程的代码全部重写，没有照抄 pi 的源码；借鉴的每一处设计都在对应章节的「对照 pi」里注明出处。

本项目以 [MIT 许可](LICENSE)发布。

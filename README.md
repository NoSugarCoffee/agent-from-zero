# agent-from-zero

一本中文教程，带你用 Go 从零写出一个 LLM agent，以及包在它外面、让它真正能用的 harness。读者设定是这样一个人：每天写代码，用过 ChatGPT 这类产品，没做过 agent，会别的语言，刚接触 Go。第 1 到 13 章各有一条 `go run ./demo` 命令，不要 API key，不联网，一分钟之内出结果。代码只用 Go 标准库，没有第三方依赖。参照实现是开源项目 [pi](https://github.com/earendil-works/pi)，版本固定在 `v1.7.0`；每章都有一节「对照 pi」，指到它源码里具体的文件和行。

在线阅读：<https://nosugarcoffee.github.io/agent-from-zero/>

要解决的问题对任何 harness 都一样：回答一小段一小段地到，模型给的参数不可信，对话会超出模型的窗口，模型生成的命令不能随便执行。解决的办法，教程只给一种：pi 这一派的设计，用 Go 简化重写。它是被实际产品验证过的一种设计，不是唯一的一种，教程也不拿它和别的设计比。学完以后，你手里有一个能跑的 harness，也知道每个设计决定背后的理由；将来换一种设计，你会知道自己改的是哪个决定。

## 全景地图

![全景地图：从下往上四层，模型层、Agent 核心、Harness、界面，每块标着写它的那一章；第 1 到 13 章的块都已写好；外部工具接入、多 agent 和 RPC · SDK 是点线框，只在终章讲；底部一条贯穿各层的可观测性与测试](chapters/00-map/diagram/map.svg)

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

- [第 6 章 最小 harness](chapters/06-harness/)：从工作目录往上找 `AGENTS.md`，拼出系统提示词，配上读、写、改文件和执行命令四个工具，包住第 5 章的 `Agent`；`afz -p` 问一句，打印回答，退出。
- [第 7 章 两种界面：交互式终端与 JSON 事件流](chapters/07-modes/)：同一个会话接两种界面，一种把每个事件写成一行 JSON 给程序读，一种是边跑边显示、运行中能插话和喊停的交互式终端。
- [第 8 章 会话文件：存下来，接着聊，换条路走](chapters/08-sessions/)：每条消息结束时往会话文件里追加一行，`afz -c` 接着上次的对话聊，`/branch` 从较早的一条记录换一条路走。
- [第 9 章 钩子与扩展：不改循环，加工具、拦调用](chapters/09-extensions/)：循环上开四个钩子，harness 用它们加自己的消息，扩展用它们加工具、拦下对 `.env` 的写入，不改一行核心代码。
- [第 10 章 执行环境与权限：工具碰得到什么，执行前问不问](chapters/10-sandbox/)：工具都经过一个执行环境，本机目录版让文件工具出不了工作目录，容器版把文件和命令都放进 Docker 容器；危险的命令执行之前先问你。
- [第 11 章 上下文压缩：对话装不下的时候](chapters/11-compaction/)：估算对话有多满，快满时把较早的对话交给模型写成一份摘要，以后的请求用摘要代替那一段；会话文件里多一条压缩记录，原来的记录一条不删；交互模式里 `/compact` 随时压缩。
- [第 12 章 出错与重试：哪些错误值得再试一次](chapters/12-retry/)：限流和服务端出错，等一会儿再试，一次比一次等得久，等待中按 Ctrl+C 马上停；额度用完不试；上下文溢出先压缩一次再试；撞上输出上限的回答，里面的工具调用一个都不执行。
- [第 13 章 技能与提示词模板：用到时再读进来](chapters/13-skills/)：系统提示词里只放每个技能的名字、描述和路径，模型用得上再自己读正文，`/skill:名字` 直接展开；常敲的一段话写成提示词模板，`/名字 参数` 在发出之前展开。

[**终章：地图上没写代码的部分**](chapters/14-beyond/)：图上点线框的那几块（外部工具接入、多 agent、RPC · SDK）、底部贯穿带上的可观测性与评测、序章表里的崩溃恢复。每一块讲它解决什么问题、用手里已有的零件最小怎么做、pi 怎么做、什么时候才需要，不写代码；最后给一个读 pi 源码的顺序。

## 怎么学

按顺序读。每一章只加一种能力，后一章建立在前一章之上。

每一章先跑 demo，再读正文。进入章节目录，运行：

```
cd chapters/01-messages
go run ./demo
```

正文从这段输出讲起，然后带你改几行代码再运行，让这一章要处理的问题先在你的终端里发生，最后才把代码一块一块写出来。

第 1 到 13 章的目录各是一份完整的快照：包含到这一章为止的全部代码，是一个独立的 Go 模块，单独拷走也能跑。章节之间不互相 import。所以想看这一章比上一章多了什么，在仓库根目录比较两个目录。如果刚跑完上面的第 1 章 demo，先用 `cd ../..` 回到根目录。

```
diff -r chapters/03-tools chapters/04-agent-loop
```

`README.md` 和配图每章各不相同，其余文件只要没出现在这一章末尾的文件清单里，就和上一章逐字节相同。

## 环境要求

- Go 1.23 或更新的版本。事件流用的是 Go 1.23 加入的迭代器函数 `iter.Seq`。
- macOS 或 Linux。教程不支持 Windows。
- Docker，只有第 10 章的容器版用到。没有 Docker 就跳过那一部分（第 10 章的试验 4 和 `afz --docker`），其余照样能跑；`make test` 里容器版的测试会跳过，并说明原因。

仓库根目录有两条命令，各自遍历所有带代码的章节：

- `make check`：每章 `gofmt` 没有改动、`go vet` 通过、`go.mod` 里没有第三方依赖；没出现在文件清单里的文件和上一章逐字节相同；README 里 `demo` 代码块和 `go run ./demo` 的真实输出一字不差；所有指向 pi 的链接都写的是 `v1.7.0`。
- `make test`：每章运行 `go test -race ./...`。测试只用假模型和本机的回放服务器，不联网。在 Linux 上，`-race` 要用 cgo，机器上得有 C 编译器（比如 gcc）。

`make check` 默认只看 pi 链接的版本号。把环境变量 `PI_REPO` 设成本地 pi 仓库的路径，它还会核对 `v1.7.0` 这个标签指向记录在案的提交 `fb0fe823539f6d04850f6e34748c01f01f212e1f`，每个链接指向的文件在这个版本里存在，行号不超过文件的长度：

```
PI_REPO=/path/to/pi make check
```

`/path/to/pi` 换成你本地 pi 仓库的路径。还没有的话，先用 `git clone https://github.com/earendil-works/pi` 克隆一份。

## 接真实模型

先设好三个环境变量：

```
export AFZ_BASE_URL=https://api.openai.com/v1
export AFZ_API_KEY=sk-...
export AFZ_MODEL=gpt-4o-mini
```

- `AFZ_BASE_URL`：接口地址，带 `/v1`。
- `AFZ_API_KEY`：密钥，放在请求头 `Authorization: Bearer` 后面发出去。
- `AFZ_MODEL`：模型名。

少设了哪个，程序会报错，并告诉你要设什么。

另有两个选填的，只有 `afz` 读：

- `AFZ_CONTEXT_WINDOW`：模型的上下文窗口，单位 token，不设就是 `128000`。对话快到这个长度时，`afz` 先压缩再发（第 11 章）。它必须大于 36384，也就是留给回答的 16384 加上压缩时原样保留的 20000。
- `AFZ_MAX_TOKENS`：一次回答最多多少 token（第 12 章）。不设就不在请求里带 `max_tokens`，由接口按自己的默认值来。

这两个值不是正整数，或者窗口不够大，`afz` 一启动就打印哪个变量错了，比如 `error: AFZ_CONTEXT_WINDOW must be a positive integer, got "abc"`，退出码是 1。

第 2 至 5 章的 demo 都能加 `--real` 接你自己的模型接口：

```
cd chapters/02-real-model
go run ./demo --real
```

第 6 章起，接真模型的是命令 `afz`，代码在每章的 `cmd/afz`：

```
cd chapters/13-skills
go run ./cmd/afz
```

`afz` 把当前目录当工作目录，真模型拿着它的工具会真的在这里改文件、跑命令，先找一个不要紧的目录试。不带开关是交互模式，一行一句。第 13 章的 `afz` 的全部开关：

- `-p "提示词"`：一次性输出，问一句，打印回答，退出（第 6 章）。
- `--mode json`：和 `-p` 一起用，把每个事件写成一行 JSON（第 7 章）。
- `-c`：接着当前目录最近的一次会话聊（第 8 章）。
- `--session <文件>`：用指定的会话文件（第 8 章）。
- `--no-session`：什么都不存（第 8 章）。
- `--docker`：文件和命令都放进一个 Docker 容器，容器里只看得到当前目录，挂在 `/workspace`（第 10 章）。
- `--docker-image <镜像>`：容器用的镜像，默认 `debian:bookworm-slim`；只能和 `--docker` 一起用（第 10 章）。
- `--no-network`：不给容器网络；只能和 `--docker` 一起用（第 10 章）。
- `--ask dangerous|all`：执行哪些命令之前先问你，默认 `dangerous` 只问危险的命令，`all` 每条都问；`-p` 模式没有人可问，要问的命令直接拦下（第 10 章）。

每章的 `afz` 只认到这一章为止的开关，开关用错时退出码是 2，并打印用法。

交互模式里还认这些命令：`/quit` 退出（第 7 章）；`/tree` 看会话树，`/branch <记录 ID>` 从那条记录换一条路走（第 8 章）；`/compact [说明]` 马上压缩（第 11 章）；`/skills`、`/prompts` 列出技能和模板，`/skill:名字` 把技能的正文放进消息，`/模板名 参数` 展开一个模板（第 13 章）。技能放在当前目录的 `.afz/skills/<名字>/SKILL.md`，模板放在 `.afz/prompts/<名字>.md`。

接口要兼容 OpenAI 的 Chat Completions 流式格式。`--real` 和 `afz` 这两条路都没有对着真实接口实测过：自动测试只用假模型和本机的回放服务器，回放的素材是按 OpenAI 公开文档的格式手写的。「OpenAI 兼容」是一族接口，各家在工具调用怎么分片、结束原因、用量、报错格式上都有出入。你接上以后要是看到奇怪的结果，先怀疑这里。

不支持的情况：

- 要求把思考内容原样传回去的推理模型。我们的消息里没有思考块，这类模型在工具调用的那一轮会报错。请选普通的对话模型。
- 有的接口不在流里返回用量。第 11 章的压缩要估算对话有多长，遇到这种接口只能退回到按字符估算。
- 限流和上下文溢出的报错格式各家不同。第 12 章按报错文字里的状态码和一小组关键词判断（限流、过载、网络错误、上下文溢出），别家的说法可能认不出来。

## 术语表

代码里的名字沿用 pi 的词汇，写法按 Go 的习惯；核心循环沿用 pi 的事件名。harness 还定义了自己的事件，例如第 11 章的 `compaction_failed`。

「第一次出现」一栏是引出并讲清这个词的那一章。

| 中文 | 英文 | 代码里 | 第一次出现 | 意思 |
| --- | --- | --- | --- | --- |
| 流式事件 | stream event | `AssistantEvent` | 第 1 章 | 模型回答一小段一小段到达时，每到一段交出的一个事件 |
| 工具调用 | tool call | `ToolCall` | 第 1 章 | 模型在回答里写明要用哪个工具、参数是什么 |
| 工具结果 | tool result | `ToolResultMessage` | 第 1 章 | 工具执行完交还给模型的消息；失败时 `IsError` 为真 |
| 结束原因 | stop reason | `StopReason` | 第 1 章 | 模型为什么停下：`stop`、`toolUse`、`length`、`error`、`aborted` |
| 上下文 | context | `ai.Context`、`AgentContext` | 第 1 章 | 一次请求发给模型的全部内容：系统提示词、对话、工具声明 |
| 假模型 | faux model | `ai.NewFaux` | 第 1 章 | 照台词回答、不联网的模型，测试和 demo 都用它 |
| 系统提示词 | system prompt | `SystemPrompt`、`harness.BuildSystemPrompt` | 第 1 章 | 给模型定规矩的话，放在对话前面；第 6 章起由 harness 拼出来，写明工作目录、工具、规矩和项目说明文件 |
| 模型服务 | provider | `ai.NewOpenAI` | 第 2 章 | 提供模型接口的厂商或网关 |
| agent | agent | `RunAgentLoop`、`Agent` | 第 4 章 | 一个循环：把对话发给模型，执行模型要求的工具，把结果送回去，直到模型不再调用工具 |
| 轮 | turn | `turn_start`、`turn_end` | 第 4 章 | 请求一次模型，加上执行它要的工具 |
| 插话 | steer | `Steer` | 第 5 章 | 运行中插进来的一句话，这一轮的工具做完就进对话 |
| 后续消息 | follow-up | `FollowUp` | 第 5 章 | 排着队的一句话，agent 本来要停下时才进对话 |
| harness | harness | `AgentSession` | 第 6 章 | 包在循环外面、让它真正能用的那一层：系统提示词、内置工具、会话存盘、压缩、重试、权限、界面 |
| 项目说明文件 | context file | `AGENTS.md`、`harness.LoadContextFiles` | 第 6 章 | 放在项目目录里、写给 agent 看的规矩，harness 从工作目录往上找，原文放进系统提示词 |
| 内置工具 | built-in tools | `tools.Coding` | 第 6 章 | harness 交给模型的 `read`、`write`、`edit`、`bash` |
| 界面 | mode | `modes.RunPrint`、`RunJSON`、`RunInteractive` | 第 6 章 | 把同一个会话接到一个入口上的那段代码：一次性输出、JSON 事件流、交互式终端 |
| 会话 | session | `SessionManager` | 第 8 章 | 存在文件里、能恢复和分支的一段对话 |
| 会话文件 | session file | `harness.OpenSession` | 第 8 章 | 存会话的 JSONL 文件：第一行是会话头，之后一行一条记录，每条记录的 `parentId` 指向父亲 |
| 叶子 | leaf | `LeafID` | 第 8 章 | 会话树上当前的那条记录，下一条消息挂在它下面；从叶子走到根就是发给模型的对话 |
| 分支 | branch | `Branch`、`/branch` | 第 8 章 | 把叶子挪到较早的一条记录，从那里换一条路走，原来的路还留在文件里 |
| 钩子 | hook | `TransformContext`、`ConvertToLLM`、`BeforeToolCall`、`AfterToolCall` | 第 9 章 | 循环在固定时刻调用的、由配置给出的函数 |
| 扩展 | extension | `harness.Extension` | 第 9 章 | 一个函数，通过钩子加工具、命令，拦截工具调用，不改核心代码 |
| 执行环境 | execution environment | `env.ExecutionEnv` | 第 10 章 | 工具读写文件和执行命令都经过的接口；本机目录版是 `env.Local`，容器版是 `env.Docker` |
| 权限确认 | permission prompt | `harness.UI.Confirm`、`extensions/permissiongate` | 第 10 章 | 危险的命令执行之前问你一句是或否，没有界面时直接拦下 |
| 压缩 | compaction | `AgentSession.Compact`、`/compact` | 第 11 章 | 对话快满窗口时，把较早的对话换成一份摘要；会话文件里多一条压缩记录，原来的记录不删 |
| 切分点 | — | `harness.FindCutPoint` | 第 11 章 | 压缩时从哪条记录起原样保留；只落在用户消息上，一轮对话不会被切开 |
| 摘要 | summary | `harness.Summarize`、`CompactionSummaryMessage` | 第 11 章 | 模型把切分点之前的对话写成的一段文字，以后的请求用它代替那一段 |
| 退避 | backoff | `harness.RetrySettings` | 第 12 章 | 重试之前先等一会儿，每次等的时间是上一次的两倍：2 秒、4 秒、8 秒 |
| 溢出 | context overflow | `ai.IsContextOverflow` | 第 12 章 | 请求比上下文窗口还大，接口拒绝了它；会话先压缩一次再试 |
| 技能 | skill | `harness.LoadSkills`、`/skill:` | 第 13 章 | 写在 `SKILL.md` 里的一套做法；系统提示词里只放名字、描述和路径，用到时再读正文 |
| 提示词模板 | — | `harness.LoadPromptTemplates`、`ExpandTemplate` | 第 13 章 | 写成文件的一段常用的话，`/名字 参数` 在发出之前把它展开成一条普通消息 |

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

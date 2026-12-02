# 终章：地图上没写代码的部分

十三章写完，你手里的 `afz` 能读写文件、执行命令、存盘续聊、挂扩展、问权限、压缩上下文、出错重试、按需加载技能。回到[序章](../00-map/)那张地图，图上还有三块标着终章：外部工具接入、多 agent、RPC · SDK。底部那条贯穿各层的带子写着可观测性与测试，测试每章都在做，可观测性还没碰过。序章的表里还有一块不在图上：崩溃恢复。

![地上铺着一张巨大的手绘地图，大多数格子涂了灰，靠右边缘三个虚线空格写着外部工具接入、多 agent、RPC · SDK；几条铅笔小路从地图边缘延伸出去，小小的铁头站在纸外一条红色虚线小路的起点，手搭凉棚往远处看](illustration/01-road-past-the-map.png)

这些都不写代码。它们都不是让 agent 第一次跑起来必需的，而且每一块真做起来都比一章大。下面分四节：外部工具接入（MCP）、多 agent（RPC · SDK 放在这一节的末尾）、可观测性与评测、崩溃恢复。每一节回答四件事：它解决什么问题；用你手里已有的零件，最小的做法是什么；pi 是怎么做的；什么情况下才需要它。文中有三段代码是示意，仓库里没有；多 agent 一节里那条 `afz` 命令不是示意，参数都是现成的。

最后一节给一个接下来读 pi 源码的顺序。

## 外部工具接入（MCP）

### 它解决什么

查 GitHub issue、读数据库、搜公司文档，这类工具别人已经写好了。你不想给自己的 agent 再写一遍；工具的作者也不想给每一个 agent 各写一份插件。

[第 9 章](../09-extensions/)的旁白说过，Go 程序要在运行时接入外部代码，通常把它跑成一个子进程，两边按约定的协议交换消息。MCP（Model Context Protocol）就是这样一份协议：工具住在一个独立的程序里，这个程序叫 MCP 服务器，用什么语言写都行；agent 这边是客户端。

### 最小的做法

MCP 客户端就是第 9 章的一个扩展。扩展加载时起一个子进程，把它列出的工具一个个注册成工具。

子进程走标准输入输出：客户端往它的标准输入写，从它的标准输出读，一行一条 JSON-RPC 消息。JSON-RPC 是一种请求带编号、响应带同一个编号的消息格式。客户端依次发出这几条（示意，省略了参数的细节）：

```
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{...}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"search","arguments":{"query":"MCP"}}}
```

`initialize` 是握手，双方商定协议版本。`tools/list` 的响应里，每个工具有名字、说明和参数的 JSON Schema（`inputSchema`），这三样正好对上第 3 章 `agent.Tool` 的 `Name`、`Description`、`Parameters`。模型调用这个工具时，`Execute` 发一条 `tools/call`，把响应里的文字交回去。注册那一段大致是这样（示意）：

```go
for _, t := range listed { // tools/list 返回的工具
	api.RegisterTool(agent.Tool{
		Name:        "mcp__fs__" + t.Name,
		Description: t.Description,
		Parameters:  t.InputSchema,
		Execute: func(ctx context.Context, args json.RawMessage) (string, error) {
			return callTool(ctx, t.Name, args) // 发 tools/call，等编号相同的响应
		},
	})
}
```

真写的时候有四处要留心：

- **名字。** 加上服务器名做前缀，两个服务器都有 `search` 也不会撞。provider 对工具名有字符和长度的限制，前缀加完可能超长，要截短。
- **参数 schema。** provider 要求参数是一个 object，有的还拒绝没有 `properties` 的 schema，所以缺了要补上。第 3 章的校验器只认 `type`、`properties`、`required`、`enum`、`items`，别的关键字直接忽略，接进来的 schema 在我们这边会校验得松一些。
- **失败。** MCP 工具失败时，`tools/call` 照样正常响应，失败写在结果的 `isError` 字段里。所以 `isError` 为真时，`Execute` 要返回一个 error，第 3 章再把它变成 `IsError` 为真的工具结果。
- **长度。** 服务器返回多少字都有可能，照第 6 章的办法截断再交给模型。

注册后，MCP 工具也会触发第 9 章的 `OnToolCall` 钩子。第 10 章的权限扩展只检查 `bash`。要让某个 MCP 工具在执行前询问用户，还要为它添加确认规则。

### pi 怎么做

pi 自己写了一个 MCP 客户端包 `packages/mcp`，[不依赖官方 SDK，也不依赖 pi 的其他包](https://github.com/earendil-works/pi/blob/v1.7.0/packages/mcp/README.md#L3)。它把职责分成两层：[传输只管成帧和读写，客户端管请求和响应的对应、初始化、超时和取消](https://github.com/earendil-works/pi/blob/v1.7.0/packages/mcp/README.md#L30)。stdio 传输就是[标准输出上一行一条 JSON-RPC 消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/mcp/src/transports/lines.ts#L16)。另一种传输是 Streamable HTTP，用来接远程服务器；[旧的 SSE 传输不支持](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/mcp.md#L64)。

这个包的 README 里有一段十几行的示例，[把 MCP 工具包成 agent 工具](https://github.com/earendil-works/pi/blob/v1.7.0/packages/mcp/README.md#L58)，就是上面的最小做法。前面那四处里的三处，示例里都写了注释：[工具名最多 64 个字符](https://github.com/earendil-works/pi/blob/v1.7.0/packages/mcp/README.md#L59)，[schema 要是 object 且带 `properties`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/mcp/README.md#L63)，[失败在结果里而不是协议错误](https://github.com/earendil-works/pi/blob/v1.7.0/packages/mcp/README.md#L67)。

在 `pi` 命令行里，MCP 支持本身是一个[内置扩展](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/extensions/mcp/index.ts#L277)，[`--no-mcp` 可以关掉它](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/mcp.md#L268)。服务器配置在 `~/.pi/agent/mcp.json` 和项目的 `.pi/mcp.json` 里，[项目级的配置要等项目被信任后才读](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/mcp.md#L32)，文档也建议[只在可信的项目里用项目级配置](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/mcp.md#L73)。每个工具由 [`createMcpToolDefinition`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/extensions/mcp/tools.ts#L121) 包成工具，名字是 [`mcp__<server>__<tool>`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/mcp/src/naming.ts#L23)，太长，或者字符替换以后和另一个 MCP 工具成了同一个名字（`a-b` 和 `a_b` 都变成 `a_b`）时，[截短并加 8 位哈希](https://github.com/earendil-works/pi/blob/v1.7.0/packages/mcp/src/naming.ts#L25)。它的 [`execute`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/extensions/mcp/tools.ts#L148) 调 `callTool`，服务器发来的进度通知转成工具的中途更新。

pi 还多做了一层：MCP 工具默认不直接声明给模型。服务器的[暴露方式](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/mcp.md#L193)有几种，默认的 `codemode` 让模型写一段脚本，在脚本里搜索、调用工具；`deferred` 要先经 `tool_search` 找到才声明；只有 `direct` 和内置工具一样直接声明，文档说它适合[小而常用的工具集](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/mcp.md#L199)，`deferred` 适合[工具很多的大服务器](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/mcp.md#L198)。为什么工具多了就不该全声明？这是我们的说明，不是 pi 文档的原话：声明给模型的每个工具，每次请求都要带上它的名字、说明和 schema，一个服务器有几十个工具时，这些字要占不少 token。

权限照常生效：[每次 MCP 调用都走 pi 的工具管线](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/mcp.md#L254)，扩展的 `tool_call` 和 `tool_result` 处理器都看得到。还有一处取舍和后面的崩溃恢复有关：读资源遇到临时的 HTTP 错误会重试一次，[工具调用不重试，因为服务器可能已经执行过了](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/mcp.md#L250)。

### 什么时候才需要

要接的工具已经有人做成了 MCP 服务器，或者工具必须用别的语言写、跑在另一台机器上。只是给自己的 agent 加一个工具的话，第 3 章的 `agent.NewTool` 更直接：少一个进程，少一层协议。

## 多 agent：子 agent 和后台任务

### 它解决什么

有的任务中途要读很多东西，读完只需要一句结论。比如「找出所有调用 `Validate` 的地方」：主 agent 自己做，要读几十个文件，这些文件的内容全留在对话里，之后每次请求都带着它们，[第 11 章](../11-compaction/)的压缩迟早要来收拾。交给一个子 agent，它在一段空白的对话里做完，只把结论交回来，主 agent 的对话里只多一条工具结果。

另一种情况是几件互不相干的事，可以同时做。

### 最小的做法

子 agent 就是另起一个 `afz`：

```
afz --no-session -p "Task: 找出所有调用 Validate 的地方" --mode json
```

`--no-session` 让它不读也不写会话文件，对话从空白开始。`--mode json` 是[第 7 章](../07-modes/)的 JSON 事件流，一行一个事件。父进程逐行读取标准输出，从 `message_end` 取最后一条助手消息的文字作为结论。把这些助手消息的 `usage` 相加，可以统计对话回答的用量。压缩上下文时还会发出一次摘要请求。目前的 JSON 事件没有报告这次请求的用量，所以父进程只能统计对话回答这一部分。`compaction_end` 里的 `tokensBefore` 和 `tokensAfter` 是压缩前后对话长度的估算值。

![右边一间被拆掉前墙的小棚子门上写着 subagent，里面堆满纸箱和文件，墙上钉着 Task: 的卡片，一个无脸小人坐在中间读纸；一根缆绳从棚顶拉到左边，挂在上面的篮子带着标着 message_end 的纸条沿红箭头送过来，铁头在空荡荡的小桌旁一手摇着绞盘，一手伸向篮子](illustration/02-only-the-note-comes-back.png)

把这些包成一个工具，名字叫 `subagent`，参数是任务的文字，用第 9 章的 `RegisterTool` 注册。它的 `Execute` 起进程、读到进程退出、返回结论。第 3 章说过 `Execute` 必须理会 `ctx`：用户按 Ctrl+C 时，`ctx` 被取消，这里要把子进程杀掉。几件事要同时做，就同时起几个进程，每个 goroutine 读一个。

子进程跑在 `-p` 模式下，没有人回答[第 10 章](../10-sandbox/)权限门的问题。子 agent 要执行一条危险命令，权限门直接拦下，工具结果是 `Command blocked (no UI for confirmation)`；子 agent 的模型看得到这条出错结果，父 agent 只看得到子 agent 最后怎么说。

后台任务是不等它做完。`Execute` 起了进程就返回「已开始」，主 agent 接着干别的；子进程退出时，把结论排成一条后续消息，也就是[第 5 章](../05-agent/)的 `FollowUp`，主 agent 本来要停的时候读到它，接着处理。主 agent 要是已经停了，就得用结论发起一次新的提问（`Prompt`）。

这一步第 9 章的接口不够用。扩展拿到的 `ExtensionAPI` 只能注册工具、命令和钩子，`ExtensionContext` 里只有 `UI`、`HasUI` 和 `Cwd`，碰不到会话。所以要给扩展多开一个口子，比如在 `cmd/afz/main.go` 里把会话的 `FollowUp` 和 `Prompt` 包成函数交给扩展。还有一个前提：只有交互模式这种回答完还会接着等输入的界面，后台的结论才有人接；`-p` 模式回答完就退出，结论来不及送回去。

### pi 怎么做

pi 的经典栈不内置子 agent。README 说 pi [跳过了子 agent 和计划模式这类功能，让你自己让 pi 做一个，或者装一个按你的方式做的包](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/README.md#L19)。

示例扩展 `subagent` 就是上面的做法：[每个子 agent 是一个独立的 `pi` 进程](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/subagent/README.md#L7)，启动参数是 [`--mode json -p --no-session`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/subagent/index.ts#L389)，再按需加 [`--model`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/subagent/index.ts#L392)、[`--tools`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/subagent/index.ts#L396) 和 [`--append-system-prompt`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/subagent/index.ts#L425)。任务作为[最后一个命令行参数 `Task: ...`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/subagent/index.ts#L434) 传进去。读事件时[只处理 `message_end`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/subagent/index.ts#L453)，[累加 token 和成本](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/subagent/index.ts#L466)，结论取[最后一条带文字的助手消息里的第一段文字](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/subagent/index.ts#L176)。

它比我们多的是这几样。每种子 agent 是一个 markdown 文件，开头写着它能用的工具和模型，比如 `scout` 只有[只读工具加 `bash`，用一个便宜的模型](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/subagent/agents/scout.md#L4)。工具有[三种用法](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/subagent/index.ts#L622)：一个任务、几个任务并行、几个任务排成链，后一个用 `{previous}` 拿到前一个的结论；并行[最多 8 个任务，同时跑 4 个](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/subagent/index.ts#L38)。仓库里定义的子 agent 等于仓库指定的提示词，所以[运行前要你确认](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/subagent/README.md#L65)，和第 10 章的道理一样。

后台结论要送回主 agent，pi 的扩展接口里就有那个口子：[`pi.sendUserMessage`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/types.ts#L1798) 给 agent 发一条用户消息，[总会触发一轮；agent 正在跑时，用 `deliverAs` 选插话还是后续消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/types.ts#L1794)。

Durable 栈走的是另一条路：子 agent 是同一个进程、同一份存储里的一段子对话，[归派它出去的那次工具调用所有](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L886)。所有权定了三条规矩：[中止这次调用就中止子对话；子对话没停，父对话也不算空闲；标了 `background: true` 的任务是边界，父对话被中止时它还活着](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L920)。后台的例子里，子 agent 的回答[由一个后台任务作为后续输入送回父对话](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L927)，和上面用 `FollowUp` 的想法一样。

### 什么时候才需要

子任务的中间过程很长、结论很短，或者几件事互不相干、能并行。代价要先想清楚：每个子 agent 从空白开始，它需要的东西得自己再读一遍，token 各算各的；父 agent 只看得到结论，子 agent 中途读错了什么，父 agent 不知道。大多数任务，一个 agent 加第 11 章的压缩就够了。

### 地图上挨着的一块：RPC · SDK

子进程加 JSON 事件流是一问一答：一个任务进去，一串事件出来，进程退出。RPC · SDK 解决的是另一件事：别的程序要长时间驱动一个 agent，一句接一句地发，中途还要喊停。

最小的做法还是第 7 章的 JSON 事件流做输出，再加一个输入：从标准输入一行读一条命令。pi 的命令格式可以直接借来用：[`{"type": "prompt", "message": "..."}`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/rpc-commands.md#L12)、[`{"type": "steer", "message": "..."}`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/rpc-commands.md#L51)、[`{"type": "follow_up", "message": "..."}`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/rpc-commands.md#L75)、[`{"type": "abort"}`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/rpc-commands.md#L99)，正好对上会话的 `Prompt`、`Steer`、`FollowUp`、`Abort`。pi 对每条命令都回一条 `response`；`prompt` 的回应只表示[这句话被接受了，不表示模型做完了](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/rpc.md#L60)，做没做完还得接着读事件流。SDK 是不起子进程，在同一个进程里直接调用这些方法；我们的 demo 直接调用 `harness` 包，就是这种用法。

pi 的 RPC 模式是[一个长期运行、通过标准输入输出上的 JSON 记录来控制的子进程](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/rpc.md#L3)，第 7 章的对照 pi 讲过。[文档里有一张表对比它和 SDK](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/rpc.md#L7)：同一个进程里的 Node.js 或 Bun 程序用 SDK；别的语言、要隔离进程、编辑器、自己做的界面用 RPC。

什么时候需要：编辑器插件、网页界面、别的语言写的程序，要把 agent 当零件长期控制。一次性的任务，`-p` 就够了。

## 可观测性与评测

### 它解决什么

两个问题。一是这次运行里发生了什么、花了多少钱，这是可观测性。二是改了提示词、换了模型、加了工具之后，agent 整体是变好了还是变坏了，这是评测。

### 最小的做法

可观测性的原料你已经有了：第 7 章的事件流加[第 1 章](../01-messages/)的用量。第 7 章 JSON 模式的 demo 里有两条助手消息的 `message_end`，用量分别是输入 235、输出 5 和输入 238、输出 10，加起来，这一次运行花了输入 473、输出 15 个 token。乘上模型的价格，就是这次的成本。

还缺时间。我们的事件不带时间戳，那就写一个第 9 章的扩展，用 `OnEvent` 收下每个事件，记下收到的时刻，一行一个写进日志文件。`tool_execution_start` 和 `tool_execution_end` 之间是一个工具跑了多久，`message_start` 和 `message_end` 之间是模型回答了多久。

日志要给别人看的话，有一件事要先决定：事件里有文件内容、命令输出和模型的回答。只记类型、编号、用量和时长，内容留在会话文件里，要看时按编号去查。

![传送带上的信封都封着口，铁头在桌上给标着 message_end 的信封盖章，旁边的拆信刀没动；一条红箭头从信封指向右边摊开的日志本，最新一行写着 473](illustration/03-stamp-the-outside.png)

评测的最小做法是一组固定的任务，每个任务配一段判分程序。判分要是确定的：比如问「hello.sh 是做什么的？」，回答里必须出现 `echo hello`；或者检查工作目录里的文件被改成了什么。每个任务用 `afz --no-session -p ... --mode json` 跑，记下最终回答、有没有出错和用量；每个任务跑好几次，看通过率。

评测和每章的 `go test` 是两回事。测试用第 1 章的假模型，答案是写死的，量的是 harness 的代码对不对，每次结果一样。评测用真模型，量的是模型、提示词和工具合在一起的效果，每次结果会抖，所以要重复。

### pi 怎么做

pi 的用量比我们多几样。[`Usage`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L477) 除了输入、输出，还有缓存读、缓存写、思考 token 和一份成本；成本里的总数，是 [provider 报来的账单金额，没有就按价格表估算](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L506)。[`calculateCost`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/models.ts#L1289) 按[每百万 token 的价格](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/models.ts#L1307)算，输入超过某一档时[换成那一档的价格](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/models.ts#L1293)。

`packages/telemetry` 是一套[和厂商无关的接口](https://github.com/earendil-works/pi/blob/v1.7.0/packages/telemetry/README.md#L3)，[不带导出器，也不依赖任何后端](https://github.com/earendil-works/pi/blob/v1.7.0/packages/telemetry/README.md#L13)，应用自己接 [OpenTelemetry、Sentry 或者日志](https://github.com/earendil-works/pi/blob/v1.7.0/packages/telemetry/README.md#L15)。`v1.7.0` 里用这套接口的是 [pi-ai 和 pi-durable](https://github.com/earendil-works/pi/blob/v1.7.0/packages/telemetry/README.md#L502)。pi-ai 给每次模型请求开一个 span（一段有开始、有结束、带属性的记录），叫 [`pi.ai.request`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/telemetry.ts#L67)，结束时记下[停止原因、四种 token 数和成本](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/telemetry.ts#L31)；每个内容块只记类型、序号和字符数，[内容从不记录](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/telemetry.ts#L43)。

不记内容是 pi 定下的规矩：属性值只能是数、字符串这类标量和它们的数组，[避免提示词、回答、工具参数和输出、文件内容、凭据](https://github.com/earendil-works/pi/blob/v1.7.0/packages/telemetry/README.md#L517)。Durable 也一样，[属性里只有编号和控制信息，编号指向对话记录](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L82)。这正是上面「内容留在会话文件里」的做法。

评测在 `packages/evals`，是 [pi 给自己的 coding agent 做的行为评测](https://github.com/earendil-works/pi/blob/v1.7.0/packages/evals/README.md#L3)，[不对外发布](https://github.com/earendil-works/pi/blob/v1.7.0/packages/evals/package.json#L4)。最小的一个用例[问法国的首都，断言回答是 `Paris`、没有错误、用掉的 token 大于 0](https://github.com/earendil-works/pi/blob/v1.7.0/packages/evals/evals/smoke.eval.ts#L9)。另一类是文档增益评测：同一个任务在[有文档和没文档两个隔离的容器里各跑一遍](https://github.com/earendil-works/pi/blob/v1.7.0/packages/evals/README.md#L9)，比较通过率。它对结果很较真：哪一对里有一边缺了或出错，[整组就不给通过率](https://github.com/earendil-works/pi/blob/v1.7.0/packages/evals/README.md#L103)；报告直说[跑一次说明不了稳定](https://github.com/earendil-works/pi/blob/v1.7.0/packages/evals/README.md#L105)；评测文件里[只放场景、任务和确定的判分](https://github.com/earendil-works/pi/blob/v1.7.0/packages/evals/README.md#L127)，[分数低是数据，不是基础设施出了故障](https://github.com/earendil-works/pi/blob/v1.7.0/packages/evals/README.md#L129)。

### 什么时候才需要

可观测性：别人在用你的 agent，或者账单要有人看。你自己坐在终端前盯着的时候，第 7 章的输出就够了。评测：改提示词、换模型、加减工具之后，想知道整体效果。只改 harness 的代码时，`go test` 加假模型更快，也更稳。

## 崩溃恢复

### 它解决什么

[第 8 章](../08-sessions/)不是已经做到进程被杀以后接着聊了吗？是，`afz -c` 能接着聊。可那只是对话还在，干到一半的活没有人接着干。第 8 章的试验 3 里，工具跑着的时候进程被杀，下次打开会话时补上一条出错的工具结果，文字是 `No result: the session ended before this tool finished.`。模型请求发到一半进程被杀，文件里最后一条是你的问题，回答没有留下，也没有人重发；你得自己再问一次。

你坐在终端前，这样就够了：崩了你看得见，再问一次就行。可一个无人值守、一跑几个小时的 agent，或者跑在服务器上、随时可能被平台重启的 agent，需要进程重启以后自己接着干，而且不能把已经做过的事再做一遍。

### 最小的做法

差别在什么时候写盘。第 8 章在一条消息结束时写一行。崩溃恢复要在做一件会改变外界的事之前，先写下「要做什么」；做完了，再写下「做完了，结果是什么」。比如第 8 章那个 `call_1`，会话文件里会多出一行意图（示意，第 8 章的文件里没有这种记录）：

```
{"type":"intent","toolCallId":"call_1"}
...这时执行 read hello.sh...
{"type":"message",...,"message":{"role":"toolResult","toolCallId":"call_1",...}}
```

重新打开时，有意图、没结果，说明这件事可能做了，也可能没做。分三种情况处理：

- 重做一遍没有坏处的，比如 `read`，就重做。
- 不能重做的，比如 `bash` 里的 `git push`，不重做，给模型一条「被打断了」的出错结果，就是第 8 章补的那一条。
- 死在半路的模型请求，算[第 12 章](../12-retry/)重试里的一次失败尝试，等一会儿再发。第 12 章数尝试次数的变量只在内存里，进程一死就归零，所以要在重启后接着数，得先把每次尝试写进会话文件。

还有两件事。打开会话以后不等用户开口，自己把没做完的接着做。一个每次都把进程弄崩的任务，比如内存撑爆，会重启、再崩、再重启，所以要数它被打断了几次，到上限就放弃，报给人看。

![灯泡刚重新亮起，地上倒着一张凳子，墙上钉着只写了 intent 的便签；铁头站在控制台后面，一只手再按一次标着 read 的按钮，旁边打了红勾，另一只手按住 git push 按钮上合着的透明罩，罩上挂着 interrupted 的标签](illustration/04-press-only-the-safe-one.png)

### pi 怎么做

pi 的经典栈和第 8 章在同一个层次：[每条记录追加一行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1199)，[读的时候补上半行留下的缺口](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L673)；没有结果的工具调用，[发请求时补一条 `No result provided`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/transform-messages.ts#L196)，第 8 章的对照 pi 讲过。

真正做崩溃恢复的是 Durable 栈，README 开头标着[实验性，接口会变](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L3)。它的第一段就说：[对话、模型的每一轮、每次工具调用都先提交到存储再显示；进程死在一轮中间，重新打开存储就从停下的地方接着做](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L5)。规范里的核心规则是[原子地提交，只有提交了的状态才能被看到](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/docs/spec.md#L38)。上面的意图、执行、结果，规范里叫[效应三明治](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/docs/spec.md#L2429)：先提交意图，再做外部的事，再提交结果；在意图阶段重新打开，说明那件事可能已经发生了。

为了做到这一点，Durable 把循环拆开了。工作单位是任务（task），[一个每走一步都存一次检查点的状态机](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L99)。第 4 章那个 `for` 循环，在这里是 [`pi.generation` 任务](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/src/harness/generation.ts#L184)的一串阶段，主要的三个是：[`prepare`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/src/harness/generation.ts#L202) 准备提示词和工具，[`request`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/src/harness/generation.ts#L289) 请求模型，[`tools`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/src/harness/generation.ts#L366) 为每个工具调用建一个任务并等它们。此外还有重试、轮询、收尾这类阶段。每个阶段结束都是一次提交。

上面三种情况，Durable 都有对应的规矩。`request` 阶段重新打开时，[那次请求算一次失败的尝试，不直接重发](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/src/harness/generation.ts#L292)，交给重试的退避。每个工具调用是一个单独的任务，[意图在 `execute()` 之前提交；进程死在调用中间，只有声明了 `replay: "safe"` 的工具才重跑，否则模型收到一条 `interrupted` 出错结果](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L336)。被崩溃打断的次数[到了 `settings.restartLimit`（默认 5）就不再重跑](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L265)，报告给宿主程序。

剩下的两件事也有。打开存储以后调用 [`resume()`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L124)，[上一个进程没做完的活接着做](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L127)。重启后再提交一次同一个 `requestId` 的输入，[拿回的是原来那一次，不会提交两遍](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L129)。存储可以选 SQLite，[进程崩溃不丢已提交的内容，断电可能丢最新的一次](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L1026)，和第 8 章旁白里不调用 `Sync` 的代价是同一类问题。

### 什么时候才需要

无人值守、一跑很久、进程什么时候重启由不得你，而且工具有不能重做的副作用。人坐在终端前用的命令行 agent，第 8 章的会话文件加第 12 章的重试就够了。

## 接下来读 pi 的源码

pi 的源码比教程大得多，从下往上读最省力：每一层只依赖它下面的层，读到哪一层，你都已经认得它用到的东西。每一步一个入口，读完再顺着它的调用往外走。

| 顺序 | 入口 | 为什么从这里读 | 对回 |
| --- | --- | --- | --- |
| 1 | [`packages/ai/src/types.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/types.ts#L852) 的 `AssistantMessageEvent` | 每家 provider 都翻译成这几种事件和消息，上面每一层只认它们 | [第 1 章](../01-messages/) |
| 2 | [`packages/ai/src/api/openai-completions.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/openai-completions.ts#L651) 的 `streamSimple` | 一家厂商的流式响应怎样变成第 1 步的事件 | [第 2 章](../02-real-model/) |
| 3 | [`packages/agent/src/types.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L478) 的 `AgentTool` | 工具长什么样；同一个文件里的循环配置列出了 harness 能挂的全部钩子 | [第 3 章](../03-tools/) |
| 4 | [`packages/agent/src/agent-loop.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L172) 的 `runLoop` | 循环本体，不到一千行 | [第 4 章](../04-agent-loop/) |
| 5 | [`packages/agent/src/agent.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L194) 的 `Agent` | 对话状态、喊停、插话和后续消息两个队列 | [第 5 章](../05-agent/) |
| 6 | [`packages/coding-agent/src/core/system-prompt.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L207) 的 `buildSystemPrompt` | harness 交给模型的第一样东西 | [第 6 章](../06-harness/) |
| 7 | [`packages/coding-agent/src/modes/print-mode.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/print-mode.ts#L34) 的 `runPrintMode` | 最短的入口，从它读进 `AgentSession`，也就是序章那条旅程 | [第 7 章](../07-modes/) |
| 8 | [`packages/coding-agent/src/core/session-manager.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1226) 的 `appendMessage` | 会话文件里的一行是怎么来的 | [第 8 章](../08-sessions/) |
| 9 | [`packages/coding-agent/src/core/extensions/types.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/types.ts#L1646) 的 `ExtensionAPI` | 扩展能做的事全在这个接口上 | [第 9 章](../09-extensions/) |
| 10 | [`packages/coding-agent/examples/extensions/permission-gate.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/permission-gate.ts) | 最短的权限扩展，再配着读 `docs/security.md` | [第 10 章](../10-sandbox/) |
| 11 | [`packages/coding-agent/src/core/compaction/compaction.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/compaction/compaction.ts#L954) 的 `compact` | 切分点和摘要请求都从这里出发 | [第 11 章](../11-compaction/) |
| 12 | [`packages/coding-agent/src/core/agent-session.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2064) 的 `_handlePostAgentRun` | 循环返回以后，重试和压缩在这里接上 | [第 12 章](../12-retry/) |
| 13 | [`packages/coding-agent/src/core/skills.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L414) 的 `loadSkills` | 技能从哪里找、怎样进系统提示词 | [第 13 章](../13-skills/) |
| 14 | [`packages/mcp/README.md`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/mcp/README.md#L58) 的示例，再读 [`packages/coding-agent/src/extensions/mcp/tools.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/extensions/mcp/tools.ts#L121) | 十几行的最小版和 pi 真用的版本放在一起看 | 这一章的 MCP |
| 15 | [`packages/coding-agent/examples/extensions/subagent/index.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/subagent/index.ts#L362) 的 `runSingleAgent` | 起一个子进程、读它的事件流，一个函数看完 | 这一章的多 agent |
| 16 | [`packages/ai/src/telemetry.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/telemetry.ts#L64) 的 `AI_TELEMETRY_SCHEMA` | 一次模型请求记下哪些数，哪些故意不记 | 这一章的可观测性 |
| 17 | [`packages/durable/README.md`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L92) 的 Concepts 一节，再读 [`packages/durable/src/harness/generation.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/src/harness/generation.ts#L184) | Durable 体量最大，放在最后；先弄清它的名词，再看循环怎样拆成阶段 | 这一章的崩溃恢复 |

## 回到地图

现在回头看[序章](../00-map/)的地图和它下面的表，每一块你都见过了。标着第 1 到 13 章的块，你亲手写过；图上标着终章的三块、底部贯穿带上的可观测性，还有表里的崩溃恢复，你在这一章里看过它们最小的做法和 pi 的做法。

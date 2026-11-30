# agent-from-zero 设计文档

日期：2026-11-28
状态：已确认

## 1. 要做什么，为什么

做一个中文教程项目，教读者从零写出自己的 agent 和 harness。

- **agent**：一个循环。把对话发给模型，执行模型要求的工具，把结果送回去，直到模型不再调用工具。
- **harness**：包在循环外面、让它真正能用的那一层。系统提示词、内置工具、会话存盘、上下文压缩、重试、权限、界面，都属于它。

读者是想自己做 agent/harness 的工程师（包括项目发起人自己）。目的有两个：弄懂一个 agent/harness 和它的各个组成部分是怎么工作的；知道从零做一个需要做哪些事。pi（`earendil-works/pi`）是用来学习的参照实现，不是依赖。

章节顺序跟着 pi 的结构走：pi 的核心循环很小，harness 的能力通过几个钩子挂在循环上，所以先写循环，再一层一层加能力。

教程的代码用 Go 写。pi 是 TypeScript，「对照 pi」按概念对照，不按行对照。

**定位：问题是通用的，答案是一种。** 要解决哪些问题（回答分片到达、模型给的参数不可信、对话超出窗口、命令不能随便执行）对任何 harness 都一样，全景地图和每章的「问题」一节按通用的讲，不依赖 pi。怎么解决，教程只给一种答案：pi 这一派的设计，用 Go 简化重写。它是被实际产品验证过的一种设计，不是唯一的设计，教程不比较其他设计。读者学完得到一个能跑的 harness 和每个设计决定背后的理由，换一种设计时知道自己在改哪个决定。

读者做完之后应该能：

1. 说清楚一个 agent/harness 由哪几部分组成，每部分解决什么问题。
2. 不看教程，独立写出一个能读写文件、执行命令的 agent。
3. 打开 pi 的源码，知道每一块对应教程里的哪一章。

## 2. 目标、不做的事、要避免的事

**目标**

- 一张全景地图，覆盖 agent/harness 的所有组成部分，每章对应地图上的一块。
- 每章都有能跑的代码：一条 `go run` 命令，不需要 API key，一分钟内出结果。
- 每章有一节「对照 pi」，指向 pi 源码的具体文件和行号，说明 pi 多做了什么、为什么。
- 记录这次读 pi 源码的过程：仓库地图，以及一条 prompt 从命令行到会话文件的完整链路（见附录）。

**不做**

- 不做可以直接用于生产的框架。
- 不做多家 provider 适配，只接一种真实模型接口。
- 不做终端 UI 库，也不做行编辑。交互界面按行读取标准输入。
- MCP、多 agent、可观测性与评测、崩溃恢复这四块只上地图，不写代码。
- 不支持 Windows。执行命令的工具只保证 macOS 和 Linux。

**要避免**（出现任何一条都算失败，即使代码能跑）

- 某一章必须有 API key 才能运行。
- 照抄 pi 的源码。代码全部重写，只借鉴设计并注明出处。
- 代码里出现教程正文没有解释过的抽象。
- 章节之间互相 import。
- 「对照 pi」里的说法没有对着源码核对过。
- 在「怎么解决」这一层介绍 pi 源码里看不到的方案。每个主题的做法只讲两样：教程自己的，和 pi 的。pi 里有几种就讲几种。「一共有哪些部分」由全景地图回答，教程不做「每一部分业界有几种做法」的综述。
- 把 pi 的取舍写成唯一正确的做法。pi 做了取舍的地方写成「pi 选择了 X，理由是 Y」，理由要能在 pi 的源码或文档里找到。

## 3. 约束

- **语言是 Go，零第三方依赖。** 只用标准库，`go.mod` 里没有 `require`。
- **Go ≥ 1.23。** 本机是 1.27.1。
- **测试用 `go test`，格式化用 `gofmt`，静态检查用 `go vet`。** 都是工具链自带的。
- **代码规范：**
  - 结构化数据用结构体，不用 `map[string]any`。唯一的例外是信任边界上的原始 JSON（模型给的工具参数、JSON Schema 本身）：先校验，再解码成该工具自己的参数结构体，之后的代码只接触结构体。
  - 内容块、事件这类「几种之一」的数据，用一个带未导出方法的接口加几个具体结构体表示，用 `switch v := x.(type)` 分支。第一次出现时在正文里解释这个写法。
  - 消息是例外：接口只有一个导出方法 `Role()`。第 9 章 harness 要在另一个包里加自己的消息类型，未导出方法会挡住它。
  - 业务逻辑写成不改入参的函数；带方法的类型只用于有状态的对象和外部系统的客户端。
  - 错误要具体，说明出了什么问题、为什么、怎么办；用 `%w` 包装以保留根因；只处理处理得了的错误，其余向上返回。
  - 中断正在进行的工作（模型请求、工具执行）一律通过 `context.Context`：它是函数的第一个参数，由调用方传入，不存进结构体字段或全局变量。
- **Go 和 TypeScript 的概念对照**要在根 README 里给一张表，至少包括：`AbortSignal` 对 `context.Context`；`Promise.all` 对 goroutine 加 `sync.WaitGroup`；异步迭代器对 channel 或迭代器函数；联合类型对接口加类型分支；动态 `import()` 对编译期注册。
- **pi 的引用固定到发布版本 `v1.7.0`。** 链接格式是 `https://github.com/earendil-works/pi/blob/v1.7.0/<路径>#L<行号>`。pi 更新后行号会变，固定版本才能保证链接一直有效；用发布版本而不是某个提交，读者可以装同一个版本的 pi 来对照（`@earendil-works/pi-coding-agent@1.7.0`）。标签理论上可以被移动，所以检查程序同时记录它对应的提交 `fb0fe823539f6d04850f6e34748c01f01f212e1f`，并核对本地 pi 仓库里的 `v1.7.0` 指向这个提交。
- **许可证 MIT。** pi 也是 MIT。

## 4. 考虑过的三种做法

| 做法 | 内容 | 好处 | 代价 |
| --- | --- | --- | --- |
| A. 用 Go 全部手写，零依赖 | 模型层、循环、harness 都自己写 | 每一行读者都看得懂，最符合「从零」；标准库覆盖 HTTP、JSON、子进程、并发、取消 | 模型层只能写简化版；和 pi 只能按概念对照 |
| B. 用 TypeScript，模型层用 pi-ai | 循环和 harness 手写，调用模型用 `@earendil-works/pi-ai` | 马上能接任何 provider；能和 pi 逐行对照 | 流式事件、消息格式变成黑盒，而它们是理解循环的前提 |
| C. 用 TypeScript，用 pi 的包组装 | 用 `pi-ai` 加 `pi-agent-core` 搭 harness | 最快，最贴近 pi | 核心循环是黑盒，不算从零 |

**采用 A。** pi 的核心循环不到 1000 行，手写一个教学版可行；手写之后再读 pi 源码会容易很多；模型层的简化由「对照 pi」一节补上。

## 5. 全景地图

这张图是教程的骨架，放在序章和根目录的 README 里。每章开头标出自己在图上的位置。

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

| 部分 | 解决什么问题 | pi 里在哪 | 教程 |
| --- | --- | --- | --- |
| 模型层 | 不同厂商的接口统一成一种消息和事件 | `packages/ai` | 第 1、2 章 |
| 工具调用与校验 | 模型给的参数不可信，先校验再执行 | `packages/agent/src/types.ts`、`packages/schema` | 第 3 章 |
| Agent 循环 | 请求模型、执行工具、送回结果，直到结束 | `packages/agent/src/agent-loop.ts` | 第 4 章 |
| 中断与排队 | 运行中打断、插话、排后续消息 | `packages/agent/src/agent.ts` | 第 5 章 |
| 上下文组装、内置工具 | 系统提示词、项目说明文件、读写改文件和执行命令 | `core/system-prompt.ts`、`core/resource-loader.ts`、`core/tools/` | 第 6 章 |
| 界面 | 同一个会话接到不同入口 | `modes/`、`packages/tui` | 第 6、7 章 |
| 会话持久化 | 对话存盘、恢复、分支 | `core/session-manager.ts` | 第 8 章 |
| 扩展机制 | 不改核心就能加工具、拦截调用 | `core/extensions/` | 第 9 章 |
| 执行环境与安全 | 模型生成的命令不可信：沙箱、权限确认 | `docs/security.md`、`docs/containerization.md`、`packages/durable/src/env/` | 第 10 章 |
| 上下文压缩 | 对话超出窗口时摘要旧内容 | `core/compaction/` | 第 11 章 |
| 出错与重试 | 限流、断流、输出被截断 | `core/agent-session.ts` | 第 12 章 |
| 技能与模板 | 说明按需加载，不占上下文 | `core/skills.ts`、`core/prompt-templates.ts` | 第 13 章 |
| 测试 | 用假模型让 agent 的行为可重复 | `packages/ai/src/providers/faux.ts` | 贯穿每章 |
| 外部工具接入（MCP） | 接别人写好的工具 | `packages/mcp` | 终章，只讲不写 |
| 多 agent | 子 agent、后台任务 | `examples/extensions/subagent`、`packages/durable` | 终章，只讲不写 |
| 可观测性与评测 | 用量、成本、回归评测 | `packages/telemetry`、`packages/evals` | 终章，只讲不写 |
| 崩溃恢复 | 进程死掉后从断点继续 | `packages/durable` | 终章，只讲不写 |

表中 `core/`、`modes/`、`docs/`、`examples/` 开头的路径都在 `packages/coding-agent/` 下（`core/` 和 `modes/` 在其 `src/` 里）。

## 6. 章节

共 15 篇：序章、13 个带代码的章、终章。带代码的每一章只加一种能力。

### 序章：地图与一条 prompt 的旅程（无代码）

全景地图；pi 仓库的包结构和两套 agent 栈；一条 prompt 在 pi 里从命令行到会话文件的完整链路。素材见附录。这是唯一没有代码的正文章节，因为它记录的是读源码的过程。

### 第一部分：模型层

**第 1 章 消息、流式事件与假模型**
- 加什么：消息类型（用户、助手、工具结果）；内容块（文本、工具调用）；流式事件（开始、文本增量、工具调用的开始、增量、结束、完成、出错）；结束原因（正常、要调工具、长度截断、出错、被中断）；用量；一个统一的「调用模型」函数签名；按脚本回放的假模型。
- 演示：假模型流式输出一段文字，逐个打印事件。
- 对照 pi：`packages/ai/src/types.ts`、`packages/ai/src/providers/faux.ts`。pi 多了思考块、图片、把系统提示词做成对话里的系统消息。

**第 2 章 接一个真实模型**
- 加什么：一个 OpenAI 兼容的 Chat Completions 流式实现（选它是因为大多数网关和本地模型服务都支持这种接口）。用 `net/http` 发请求，解析 SSE，拼接分片到达的工具参数 JSON，把厂商的结束原因映射到自己的类型，支持通过 `context.Context` 取消。地址、密钥、模型名从环境变量读。
- 演示：默认连本地的回放服务器（用 `net/http` 回放一段 SSE），不需要密钥；加 `--real` 连真实接口。
- 对照 pi：`packages/ai/src/types.ts` 的 `KnownApi`、`packages/ai/src/api/openai-completions.ts`、`packages/ai/src/api/anthropic-messages.ts`、`packages/ai/src/providers/`。这一节要写出：
  - pi 区分**接口**（请求和流的格式）和 **provider**（厂商或网关）。`KnownApi` 列出 pi 支持的对话接口，provider 比接口多得多，其中多数走 OpenAI Chat Completions。数字从 `v1.7.0` 的源码数出来。
  - OpenAI Chat Completions 和 Anthropic Messages 在三件事上的差别：系统提示词放在哪、工具调用怎么表示和分片、工具结果怎么送回去。只对比这两个，其余接口只列名字。
  - 同一种接口下各家仍有差异，所以 pi 的 provider 文件有几十个。

### 第二部分：Agent 核心

**第 3 章 工具：定义、校验、执行**
- 加什么：工具的定义（名字、描述、JSON Schema 参数、执行函数）；一个手写的 JSON Schema 子集校验器（类型、必填、属性、枚举、数组元素）；工具结果消息；校验失败和执行出错都变成返回给模型的结果，不抛异常。
- 演示：手工构造两次 `read` 调用，一次成功，一次参数不合法，打印两条工具结果。
- 对照 pi：`packages/agent/src/types.ts`、`packages/agent/src/agent-loop.ts` 的 `prepareToolCall`、`packages/schema`。

**第 4 章 Agent 循环**
- 加什么：循环本身；事件（`agent_start`、`turn_start`、`message_start/update/end`、`tool_execution_start/end`、`turn_end`、`agent_end`）；一条助手消息里的多个工具调用用 goroutine 并行执行，结果按调用顺序送回。
- 演示：假模型按脚本先调用 `read` 再回答，打印事件顺序。输出和附录里那条链路的事件顺序一致，只少开头那条系统消息和最后的 `agent_settled`：系统提示词在这里是请求的一个字段，不是对话里的一条消息；`agent_settled` 属于 harness。
- 对照 pi：`packages/agent/src/agent-loop.ts` 的 `runLoop`、`streamAssistantResponse`、`executeToolCalls`。

**第 5 章 有状态的 Agent：订阅、中断、插话与排队**
- 加什么：一个持有对话状态的 `Agent` 类型；订阅事件；通过取消 `context.Context` 来中断；插话（当前这轮结束后送进去）和后续消息（agent 本来要停下时再送进去）两个队列。运行中的 agent 和调用方在不同的 goroutine 里，正文要讲清楚哪些状态需要加锁。
- 演示：运行中插一句话，观察它在哪个时机进入对话；流式输出到一半时中断。
- 对照 pi：`packages/agent/src/agent.ts`。

### 第三部分：Harness

**第 6 章 最小 harness**
- 加什么：系统提示词的组装；从当前目录向上查找项目说明文件（`AGENTS.md`）；四个内置工具（读、写、改文件，执行命令），输出过长时截断；把这些接起来的 `createAgentSession`；一次性输出的命令行（`-p "..."`）。
- 演示：在临时目录里，假模型按脚本改一个文件并运行它。另有一个命令行程序，配好环境变量后可以用真实模型。
- 对照 pi：`core/system-prompt.ts`、`core/resource-loader.ts`、`core/tools/`、`core/sdk.ts`、`modes/print-mode.ts`。

**第 7 章 两种界面：交互式终端与 JSON 事件流**
- 加什么：JSON 模式（每个事件一行 JSON）；交互模式（按行读标准输入，流式显示，用 `os/signal` 接住 Ctrl+C 来中断当前运行而不是退出程序，运行中输入的行作为插话）。说明所有界面用的是同一个会话对象。
- 演示：JSON 模式按脚本运行；交互模式手动体验，测试通过注入 `io.Reader` 和 `io.Writer` 完成。
- 对照 pi：`modes/` 下的 `print-mode.ts`、`interactive/`、`rpc/`。

**第 8 章 会话持久化**
- 加什么：JSONL 会话文件；每条记录有 `id` 和 `parentId`，形成一棵树；在 `message_end` 时追加一行；从叶子走到根重建上下文；继续上次会话；从较早的记录分支。
- 演示：跑一轮，退出，再启动并继续；从第一条消息分支出另一条路径，打印这棵树。
- 对照 pi：`core/session-manager.ts`、`docs/session-format.md`。

**第 9 章 钩子与扩展**
- 加什么：harness 自己的消息类型，以及发给模型前的转换（`convertToLlm`）；改写上下文的钩子（`transformContext`）；工具执行前后的钩子（`beforeToolCall`、`afterToolCall`）；扩展是一个 Go 包，导出一个工厂函数，拿到注册接口后可以注册工具、事件处理器、命令。扩展在编译期接入：主程序在创建会话时把要用的扩展列出来。
- 演示：一个扩展加一个新工具，另一个扩展拦截对 `.env` 的写入。
- 对照 pi：`core/extensions/`、`examples/extensions/protected-paths.ts`。回到第 4 章，说明循环为什么只调用钩子而不认识 harness。
- 要写明的差异：pi 在运行时从目录加载 TypeScript 模块，用户不用重新编译。Go 没有对等的办法：标准库的 `plugin` 包要求插件和主程序用完全相同的工具链和依赖版本编译，实际项目很少用。Go 程序要在运行时接入外部代码，通常走子进程加协议这条路，这正是 MCP 的做法，放在终章讲。本章教的是钩子这个接口面，它和加载方式无关。

**第 10 章 执行环境与权限**
- 加什么：一个「执行环境」接口（读文件、写文件、执行命令）；内置工具改为通过它工作；两个实现；一个权限确认钩子（命令执行前问人，可配置成全部询问或只问匹配规则的命令）。
- 两个实现：
  - 本机目录版（默认）：文件工具不能访问工作目录之外的路径。
  - Docker 版：命令和文件操作都在容器里进行，只挂载工作目录，可以关掉网络。
- **必须写清楚边界**：本机目录版只限制文件工具，执行命令的工具仍然能访问整台机器，它不是安全边界。真正的隔离来自 Docker 版，或者把整个 agent 放进容器。
- 演示：越界路径被拒绝；权限确认（演示里自动回答）；检测到 Docker 时再跑容器版，没有就跳过并说明。
- 对照 pi：`docs/security.md`、`docs/containerization.md`、`packages/durable/src/env/`、`examples/extensions/permission-gate.ts`、`examples/extensions/gondolin`。说明 pi 经典栈没有内置沙箱，以及它给出的三种隔离方式。

**第 11 章 上下文压缩**
- 加什么：估算 token（上次响应的用量加上新增内容的字符估算）；超过窗口的一定比例时触发；选切分点时不能把工具调用和它的结果拆开；用模型给旧消息写摘要；会话文件里记一条压缩记录，原始记录保留；重建上下文时用摘要代替旧消息；交互模式里的 `/compact` 命令。
- 演示：把假模型的上下文窗口设得很小来强制压缩，打印压缩前后发给模型的消息。
- 对照 pi：`core/compaction/`、`docs/compaction.md`。

**第 12 章 出错与重试**
- 加什么：判断哪些错误可以重试（限流、服务端错误、网络错误）；指数退避，等待期间可以中断；重试次数上限；重试事件；输出被长度截断时，不执行那条消息里的工具调用，而是全部报错让模型重发；上下文溢出时压缩一次再重试。
- 演示：假模型先失败两次再成功；一条被截断的工具调用被拒绝执行。
- 对照 pi：`core/agent-session.ts` 的 `_prepareRetry`、`_handlePostAgentRun`，`packages/agent/src/agent-loop.ts` 的 `failToolCallsFromTruncatedMessage`。

**第 13 章 技能与提示词模板**
- 加什么：技能是一个带 `name` 和 `description` 的 `SKILL.md`（文件头只支持 `键: 值` 这种单行写法，手写解析，因为标准库没有 YAML）；系统提示词里只放描述，正文在模型需要时用读文件工具加载；`/skill:名字` 直接展开；提示词模板（`/名字 参数`）在提交前展开成用户消息。
- 演示：假模型按脚本根据描述选中一个技能，读取它，然后照着做。
- 对照 pi：`core/skills.ts`、`core/prompt-templates.ts`、`docs/skills.md`。

### 终章：地图上没写代码的部分（无代码）

MCP、多 agent、可观测性与评测、崩溃恢复，各写一小节：解决什么问题、最小的做法是什么、pi 怎么做、什么情况下才需要。最后给出接下来读 pi 源码的顺序。

## 7. 项目结构

位置：`~/codespace/github.com/agent-from-zero`，独立于 pi 仓库。

```
agent-from-zero/
  README.md              全景地图（带章节链接）、学习路线、环境要求、术语表、Go 和 TypeScript 对照表
  LICENSE
  chapters/
    00-map/              README.md
    01-messages/         README.md  go.mod  demo/main.go  各个包（含 _test.go）
    02-real-model/       同上
    ...
    13-skills/           同上
    14-beyond/           README.md
  checks/                检查程序，自己是一个 Go 模块（见第 9 节）
  docs/superpowers/specs/  本文档
```

**每章是一份完整快照，也是一个独立的 Go 模块。** 第 N 章的目录包含到这一章为止的全部代码，有自己的 `go.mod`。读者进入任何一章的目录，`go run ./demo` 就能跑；把这个目录单独拷走也能用。用 `diff -r` 可以看这一章相比上一章加了什么。重复是有意的：教程里「每章自成一体」比「不重复」重要。重复带来的风险用第 9 节的检查控制。

**所有章节的模块名相同。** 这样同一个文件在各章里的 import 路径一样，没改过的文件才能逐字节相同，`diff -r` 也只显示真正的改动。因为模块名相同，根目录不放 `go.work`；章节之间也因此无法互相 import，由编译器保证。

**包的划分跟着地图的层走**：模型层一个包，agent 核心一个包，harness 的各项能力按需分包。具体划分由实现者定，但一个包一旦出现，后面各章不改名、不搬家。

**每章 README 写给一个人**：每天写代码的工程师，用过 ChatGPT 这类产品，没做过 agent，会别的语言，刚接触 Go。全章对这个人的预期保持一致。

**每章 README 的顺序：**

1. 第一屏：读者的一个疑问或误解，读完这章手里有什么，然后是第一条运行命令和它的真实输出。
2. 带读者读这段输出。名词在这里出现。
3. 几个试验：每个改几行代码再运行，让本章要处理的问题先在读者的终端里发生。
4. 把代码写出来：按读者自己写的顺序走一遍新增和改动的代码，每块对回前面在屏幕上见过的东西。
5. 旁白：主线绕开的东西。
6. 对照 pi。
7. 你现在手里有什么，下一章做什么。
8. 这一章的文件清单。

**每章 README 的十二条写法**（依据见 `docs/research/2026-11-29-tutorial-writing-styles.md`）：

1. **第一屏给理由和终点，然后就跑。** 第一条运行命令在前 30 行之内。全系列的地图只放在序章和根 README，章节里不放。不放文件清单。
2. **先看后叫。** 一个新名词出现时，读者已经在输出或例子里看见了它指的东西。一段只立一个新名字。读者会在屏幕上看到、会敲的词（`EventTextDelta`、`Partial`）保留英文，用代码字体，旁边配一个日常的中文词。读者不会敲的概念用中文名，英文只在括号里出现一次。
3. **小步，多跑。** 每讲一个能力就让读者运行一次，贴真实输出，用一两句话说该看哪一行、它说明什么。一章至少运行五次。
4. **让问题先发生。** 一个机制出场之前，先让读者在自己的终端里看到它在处理什么。这类步骤明说是试验，做完让读者把文件改回去。
5. **代码块小，说清放哪。** 一个代码块十行上下。块前一句说接下来要做成什么，块后一句说该看哪一行。每块写明文件名。只起管道作用的代码可以不贴，但要说明它在哪个文件、做什么。
6. **正文只走一条路。** 取舍在做决定的地方用一两句话说完。没选的方案、Go 语法的补充、更深的原理，放进旁白。对照 pi 放在最后，每条写成「pi 决定了什么，为什么」，带链接。
7. **跳过了什么，说出来。** 没讲的、讲得不精确的、留到后面的，当场用一句话告诉读者，并说现在知道到哪一步就够了。Go 语法用到时才讲，一次一句。
8. **一个贯穿的例子，句子里写具体的值。** 句子里写 `{"pa`、`call_1`、「输入 7，输出 8」，不写「片段」「标识」「用量信息」。比方最多一两句。
9. **有人说话。** 一起做的事用「我们」；读者屏幕上的东西、读者的处境用「你」；泛指的「可以这样做」用无主语句。读者会卡住的地方，把那句疑问写出来再回答。对刚跑出来的结果有反应。不用「本章」作主语。
10. **是中文。** 不写要在脑子里译回英文才懂的句子。句子之间的关系用连接词说出来。写完朗读一遍。
11. **图分两种，每张都有铁头。** 插画讲直觉：固定角色「铁头」把这件事演出来，把纸条分进两个盘子，拉下喊停的拉杆。一章一张章首图，其余的放在读者最容易卡住的地方，图里的字不超过五处。示意图讲细节：要和代码、输出逐行逐字对上的内容，字由脚本写，铁头站在旁边指着要看的那一处，一章一到三张。两种图用同一套画风：白纸，黑色墨线，灰色淡彩，一种红色。红色就是铁头头绳的红，在一张图里只标重点。同一个点可以先放插画，再放示意图。终端里看得见的贴真实输出。不画架构图，不把清单画成图。
12. **结尾。** 小结写成「你现在手里有什么」，加一两句下一章的预告。「改一处再跑」的练习放进正文当试验。

**图放在哪。** 插画是 PNG，连同生成它的提示词放在章节目录的 `illustration/` 下，文件名是两位序号加英文短横线短语，序号是它在 README 里出现的顺序。示意图是 SVG，放在章节目录的 `diagram/` 下；画它的脚本放在 `docs/diagrams/<章号>/` 下，用铁头配图 skill 的 `sketch.py` 画。`diagram/`、`illustration/` 和 README 一样每章各不相同，不进文件清单，不参加快照比较。

**命名沿用 pi 的词汇，写法按 Go 的习惯**：`AgentMessage`、`Steer`、`FollowUp`、`ConvertToLLM`、`TransformContext`、`BeforeToolCall`、`AfterToolCall`、`ExecutionEnv`。事件名的字符串和 pi 完全一致（`agent_start`、`message_end` 等）。这样读者从教程切到 pi 源码时不用换一套词。根 README 里放一张中英对照的术语表。

**语言**：README 正文和演示程序里的说明性输出用中文；标识符和代码注释用英文。

## 8. 模型配置

真实模型通过环境变量配置。必填三个：接口地址、密钥、模型名。选填两个，带默认值：上下文窗口大小（第 11 章的压缩阈值要用）、单次输出上限（第 12 章的截断处理要用）。变量名由实现者定，要在根 README 和第 2 章里写明。

**不支持的情况要写明：**

- 不支持要求把思考内容原样回传的推理模型。第 1 章不做思考块，这类模型在工具调用的轮次会报错。README 里建议读者选普通的对话模型。
- 有的接口不在流里返回用量。这时第 11 章退回到纯字符估算，并在正文里说明这个差异。
- 限流和上下文溢出的报错格式各家不同。第 12 章只识别 HTTP 状态码和 OpenAI 公开文档里的报错格式，并指向 pi 的 `packages/ai/src/utils/overflow.ts`，说明真实项目里这部分为什么会变长。

**回放素材按 OpenAI 公开文档的格式构造。** 正文里如实写「按文档构造」。「OpenAI 兼容」是一族接口，各家在工具调用的分片方式、结束原因、用量、报错格式上有差异，所以接真实模型的入口不在自动测试的范围内：由读者用自己的接口运行，每批的交付说明里标明这部分没有实测过。拿到一个可用的接口后，改为从它录制素材并实测。

从第 2 章起，每章有两个入口：

- `go run ./demo`：假模型按脚本运行，结果确定，README 里贴的就是它的真实输出。
- 接真实模型的入口（第 2 至 5 章是 `go run ./demo --real`，第 6 章起是一个单独的命令行程序）：需要环境变量，缺少时报错并说明要设置什么。

## 9. 怎么算做完

根目录提供两条命令，一条检查，一条测试，各自遍历所有章节。形式由实现者定。

- **检查**：每章 `gofmt` 无改动、`go vet` 通过、`go.mod` 没有第三方依赖，加上两项专门的检查。
  - **快照一致性**：一个文件如果不在某章的改动清单里，就必须和上一章的同名文件逐字节相同（`README.md`、`diagram/`、`illustration/` 除外）。这样修了前面章节的 bug 却忘了同步到后面，检查会失败。
  - **pi 引用**：给定本地 pi 仓库的路径时，核对 `v1.7.0` 指向记录的提交，教程里每个 pi 链接指向的文件在该版本里存在，行号不超过文件长度。没给路径时只核对链接都写的是 `v1.7.0`，并提示其余检查被跳过。
- **测试**：每章 `go test -race ./...` 通过。测试只用假模型和本地回放服务器，不联网。Docker 相关的测试在没有 Docker 时跳过。
- 每章 README 里的输出是从 `go run ./demo` 实际运行中截取的，不是手写的。
- 「对照 pi」里的每个说法都对着 `v1.7.0` 的源码核对过。本地 pi 仓库在 `~/codespace/github.com/pi`。

## 10. 交付顺序

工作量大，分三批，每批做完请发起人看过再做下一批。每批结束时项目都是完整可用的。

1. 项目骨架、序章、第 1 至 5 章。做完后有一个能跑的 agent。
2. 第 6 至 10 章。做完后有一个能用真实模型干活、带会话、扩展和沙箱的 harness。
3. 第 11 至 13 章、终章、根 README 定稿。

## 11. 留给实现者决定的

- 包、文件和函数的具体划分，每章的目录名，各章共用的模块名。
- 环境变量的名字、演示里的具体脚本内容、每章做哪几个试验。
- 改动清单的格式（只要检查程序读得了）。
- 假模型脚本的表达方式。
- 流式事件用 channel 还是迭代器函数。选一种，全书一致，并在第 1 章说明理由。
- 根目录两条命令的形式（Makefile、脚本或 Go 程序）。
- Docker 版执行环境用的镜像和具体参数。

## 附录：读 pi 源码的记录（序章素材）

以下内容对应 pi `v1.7.0`。路径相对 pi 仓库根目录。

### 仓库地图

| 层 | 包 | 作用 |
| --- | --- | --- |
| 模型访问 | `packages/ai` | 所有 provider 之上的统一流式接口；消息和工具的类型 |
| Agent 循环 | `packages/agent` | 请求模型、执行工具、送回结果、重复，并发出事件 |
| 经典 harness | `packages/coding-agent` | `pi` 命令行：会话、工具、系统提示词、压缩、扩展、各种模式 |
| 终端 UI | `packages/tui` | 交互模式用的渲染库 |
| Durable harness | `packages/durable` | 另一套 harness，每一步先写入存储，崩溃后可恢复 |
| 对象运行时 | `packages/chord` | 文档、存储、插件；Durable 和应用建在它上面 |
| 应用 | `apps/p2`、`apps/p3` | 建在 Chord 和 Durable 上，不用 `coding-agent` |

辅助包：`schema`（JSON Schema 校验）、`mcp`（MCP 客户端）、`codemode`（只能调用工具的沙箱 JavaScript）、`env`（通过 SSH 的远程执行）、`telemetry`、`evals`。

两套栈只共用 `packages/ai`。Durable 不用 `packages/agent`，它在 `packages/durable/src/harness/` 里有自己的循环。

### 一条 prompt 的完整链路

场景：`pi -p "package.json 里有什么？"`，模型调用一次 `read` 后回答。

1. **入口。** `packages/coding-agent/src/cli.ts` 调用 `main()`。`main` 解析参数，决定模式（`main.ts:709`），创建会话运行时（`:954`），交给 `runPrintMode`（`:1085`）。
2. **组装。** 运行时经 `createAgentSessionFromServices`（`main.ts:924`，`core/agent-session-services.ts:223`）调用 `createAgentSession`（`core/sdk.ts:191`），凑齐三个对象：`SessionManager`（JSONL 会话树；命令行路径上由 `main` 创建（`main.ts:751`），经 `main.ts:924-926` 和 `agent-session-services.ts:223-229` 传进来，`sdk.ts:201` 只在没传时自己建一个）；`Agent`（`sdk.ts:403`，循环的状态持有者，拿到 `streamFn`、`convertToLlm`、`transformContext`）；`AgentSession`（`sdk.ts:455`，harness 本体，它创建内置工具和扩展运行器，并订阅 agent 的事件，`agent-session.ts:550`）。
3. **提交。** `runPrintMode` 订阅会话事件，然后调用 `session.prompt(...)`（`modes/print-mode.ts:138`）。
4. **预检。** `AgentSession.prompt`（`agent-session.ts:2177`）先处理扩展的斜杠命令（`:2186-2192`），是就执行并返回。其余交给 `_preparePrompt`（`:2217`，注释在 `:2213-2216`），它依次：跑 `input` 处理器（`:2222`）；展开技能和提示词模板（`:2237-2238`）；如果正在运行（`:2242`），调用方给了 `streamingBehavior` 就把文字排进插话或后续消息队列并返回，没给就抛错（`:2243-2247`）；检查模型和鉴权（`:2257`、`:2262`）。
5. **启动运行。** `_startRun`（`:1958`）调用 `_prepareRun`（`:2011`）：必要时先压缩；向扩展发出 `before_agent_start`；构造用户消息；提示词和对话里记着的不同时生成一条系统消息（`_preparePromptAndToolLoadout`，`:1836`，比较在 `:1843`），放在最前面（`:2058-2060`）。新会话里还没有系统消息，`diffSystemPromptSections`（`core/system-prompt.ts:216-227`）返回全部小节，所以第一次运行一定带着它。然后调用 `agent.prompt(messages)`（`:1984`）。
6. **进入循环。** `Agent.prompt`（`packages/agent/src/agent.ts:382`）复制一份消息和工具，用自己的钩子和队列组出循环配置，调用 `runAgentLoop`（`agent-loop.ts:111`）。后者发出 `agent_start`、`turn_start`，为每条开头的消息（系统消息和用户消息）发一对 `message_start`、`message_end`（`agent-loop.ts:128-131`），进入 `runLoop`（`:172`）。
7. **第一轮请求。** 循环调用 `prepareRequest`（`:228`）。harness 在 `_installAgentRequestProjection`（`agent-session.ts:852`）里装的实现（`:854`）从会话重建上下文（`:858`）；普通模型在 `:879` 就返回，只有虚拟模型的路径会在这里压缩（`:903-905`）。普通路径上，轮与轮之间的压缩由 `_installAgentNextTurnRefresh`（`:963`）负责：它给 `agent.prepareNextTurnWithContext` 赋值（`:969`），其中调用 `_compactBeforeNextAssistantResponse`（`:970`，定义在 `:841`，阈值判断在 `:845`）；`Agent.createLoopConfig` 把它接到循环配置的 `prepareNextTurn`（`agent.ts:494`），循环在第一轮之后的每一轮开始前调用（`agent-loop.ts:195`）。第一次请求之前的压缩由 `_prepareRun` 的 `_checkCompaction`（`agent-session.ts:2016`）完成。`streamAssistantResponse`（`:390`）先跑 `transformContext`，再跑 `convertToLlm`（`core/messages.ts:157`），把 harness 自己的消息类型转成模型认识的消息，然后调用 `streamFn`。
8. **到 provider。** `streamFn`（`sdk.ts:412`）调用 `modelRuntime.streamSimple`（`core/model-runtime.ts:749`），解析鉴权后调用 provider 的 `streamSimple`（`packages/ai/src/api/anthropic-messages.ts:1091`）。provider 发 HTTP 请求，把厂商的流翻译成统一事件。
9. **流回来。** 循环逐个读 provider 的事件（`agent-loop.ts:424`），把每个增量转成 `message_update`（`:445`），结束时发出带最终助手消息的 `message_end`（`:464`）。这条消息里有一个调用 `read` 的工具调用块。
10. **执行工具。** `runLoop` 发现工具调用（`:268`），进入 `executeToolCalls`（`:518`，默认并行）。每个调用：`prepareToolCall`（`:708`）找到工具、校验参数、跑 `beforeToolCall`（扩展可以在这里拦截，`agent-session.ts:723`）；`tool.execute`（`:835`）运行真正的代码（`core/tools/read.ts:245`）；`afterToolCall` 允许改写结果；结果变成一条工具结果消息（`:933`）。
11. **第二轮。** 有工具结果，内层循环再跑一次。这次模型只回答文字。两个队列都空，循环发出 `agent_end`（`:329`）。
12. **持久化贯穿全程。** 每个事件先经过 `Agent.processEvents`（`agent.ts:575`）更新内存状态，再到 `AgentSession._handleAgentEvent`（`agent-session.ts:1168`）：转给扩展，转给订阅者，并在每个 `message_end` 调用 `sessionManager.appendMessage`（`:1234`），向会话文件追加一行，`parentId` 指向上一条（`core/session-manager.ts:1226`）。
13. **循环之后。** `_handlePostAgentRun`（`:2064`）决定是否重试、压缩或继续处理排队的消息。然后发出 `agent_settled`，`session.prompt` 返回，print 模式输出最后一条助手消息的文字（`print-mode.ts:145`）。

第 2 至 13 步里未写包名的 `core/`、`modes/`、`main.ts`、`agent-session.ts`、`sdk.ts` 都在 `packages/coding-agent/src/` 下；`agent-loop.ts`、`agent.ts`、`types.ts` 在 `packages/agent/src/` 下。

### 事件顺序

```
agent_start
turn_start
  message_start/end        system（新会话的第一次运行：系统提示词和工具清单）
  message_start/end        user
  message_start            assistant
  message_update ...       文本和工具调用的增量
  message_end              assistant（含 toolCall: read）
  tool_execution_start
  tool_execution_end
  message_start/end        toolResult
turn_end
turn_start
  message_start, message_update ..., message_end    assistant（文本）
turn_end
agent_end
agent_settled              （harness 层的事件，不是循环发出的）
```

### 三个解释设计的观察

- **循环不认识 pi。** `agent-loop.ts` 只调用循环配置里的函数：钩子 `prepareRequest`、`prepareNextTurn`（`types.ts:278`，调用在 `agent-loop.ts:195`）、`transformContext`、`convertToLlm`、`beforeToolCall`、`afterToolCall`、`finishTurn`，两个取队列的函数，以及取密钥的 `getApiKey`（`types.ts:254`，调用在 `agent-loop.ts:410`）。harness 的能力分三种方式装上去：压缩和扩展走这些钩子；持久化挂在循环的事件流上（`agent-session.ts:550` 订阅 agent 的事件）；重试包在循环外面，循环返回后由 `_startRun` 调用 `_handlePostAgentRun` 和 `agent.continue()`（`agent-session.ts:1985-1989`）。
- **系统提示词在对话记录里。** 它是一条带命名小节的系统消息，工具的增减也记在系统消息上（`agent-loop.ts:342`），所以会话重放时能得到完全相同的提示词和工具集。
- **持久化由事件驱动。** 循环自己不存任何东西，会话文件只由 `message_end` 的处理器写入。

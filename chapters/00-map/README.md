# 序章：地图与一条 prompt 的旅程

你大概用过会自己读文件、跑命令的编程 agent：在输入框里敲一句「package.json 里有什么？」，过一会儿它就把文件读了，给你一段回答。中间发生了什么？这本教程带你从零把这件事做出来，用 Go，不靠任何第三方库。

动手之前，先把整件事摊开看一遍。下面没有代码，只有三样东西：agent 和 harness 这两个词各指什么；一张全景地图，标出一个能用的 agent 由哪几块组成；还有一条 prompt 在 pi 里从命令行一路走到会话文件的全过程。pi 是我们的参照实现，后面每一章都有一节「对照 pi」。

## agent 和 harness 各是什么

**agent** 是一个循环：把对话发给模型，执行模型要求的工具，把结果送回去，直到模型不再调用工具。

为什么要转圈？因为模型只会吐字。你问「package.json 里有什么？」，它没见过这个文件，答不出来，只能回一句「请帮我执行 `read`，参数是 `{"path":"package.json"}`」。这叫一次工具调用（tool call）。真正去读文件的是我们的程序。程序读完，把文件内容当作工具结果（tool result）加进对话，再问模型一次，模型这才看着文件内容作答。所以这一个问题至少要请求模型两次。把这一来一回自动转下去的那段代码，就是 agent。它不大：pi 的核心循环 [`agent-loop.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts) 不到一千行。

**harness** 是包在循环外面、让它真正能用的那一层。系统提示词、内置工具、会话存盘、上下文压缩、重试、权限、界面，都属于它。

只有循环的话，你会很快碰壁：模型不知道自己在哪个项目里、该守什么规矩；手边一个工具都没有；程序一退出，对话就没了；聊得久了，对话超出模型一次能读的长度，请求直接报错；网络抖一下，整次运行就失败；模型写出一条 `rm -rf`，也没有人拦着。这些都不是循环的事，而是 harness 的事。harness 的英文原意是马具：出力的是马，往哪儿使劲由马具定。

教程的顺序就沿着这条线走。pi 的循环很小，harness 的各种能力通过几个钩子挂在循环上，所以我们先写循环，再一层一层往外加能力。

## 全景地图

下面这张图是全书的骨架。不管用什么语言、照着谁写，一个能用的 agent 都要回答图上这些问题。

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

从下往上读。最底下的模型层把各家厂商不一样的接口翻译成同一种消息和事件；provider 指提供模型的厂商或网关。往上一层是 agent 核心，就是前面说的那个循环，加上运行中途喊停、插话的本事。再往上是 harness，最上面是用户碰得到的界面。

每一块解决什么问题、在 pi 的哪里、教程哪一章写它：

| 部分 | 解决什么问题 | pi 里在哪 | 教程 |
| --- | --- | --- | --- |
| 模型层 | 不同厂商的接口统一成一种消息和事件 | `packages/ai` | [第 1 章](../01-messages/)、[第 2 章](../02-real-model/) |
| 工具调用与校验 | 模型给的参数不可信，先校验再执行 | `packages/agent/src/types.ts`、`packages/schema` | [第 3 章](../03-tools/) |
| Agent 循环 | 请求模型、执行工具、送回结果，直到结束 | `packages/agent/src/agent-loop.ts` | [第 4 章](../04-agent-loop/) |
| 中断与排队 | 运行中打断、插话、排后续消息 | `packages/agent/src/agent.ts` | [第 5 章](../05-agent/) |
| 上下文组装、内置工具 | 系统提示词、项目说明文件、读写改文件和执行命令 | `core/system-prompt.ts`、`core/resource-loader.ts`、`core/tools/` | [第 6 章](../06-harness/) |
| 界面 | 同一个会话接到不同入口 | `modes/`、`packages/tui` | [第 6 章](../06-harness/)、[第 7 章](../07-modes/) |
| 会话持久化 | 对话存盘、恢复、分支 | `core/session-manager.ts` | [第 8 章](../08-sessions/) |
| 扩展机制 | 不改核心就能加工具、拦截调用 | `core/extensions/` | [第 9 章](../09-extensions/) |
| 执行环境与安全 | 模型生成的命令不可信：沙箱、权限确认 | `docs/security.md`、`docs/containerization.md`、`packages/durable/src/env/` | [第 10 章](../10-sandbox/) |
| 上下文压缩 | 对话超出窗口时摘要旧内容 | `core/compaction/` | 第 11 章 |
| 出错与重试 | 限流、断流、输出被截断 | `core/agent-session.ts` | 第 12 章 |
| 技能与模板 | 说明按需加载，不占上下文 | `core/skills.ts`、`core/prompt-templates.ts` | 第 13 章 |
| 测试 | 用假模型让 agent 的行为可重复 | `packages/ai/src/providers/faux.ts` | 贯穿每章 |
| 外部工具接入（MCP） | 接别人写好的工具 | `packages/mcp` | 终章，只讲不写 |
| 多 agent | 子 agent、后台任务 | `examples/extensions/subagent`、`packages/durable` | 终章，只讲不写 |
| 可观测性与评测 | 用量、成本、回归评测 | `packages/telemetry`、`packages/evals` | 终章，只讲不写 |
| 崩溃恢复 | 进程死掉后从断点继续 | `packages/durable` | 终章，只讲不写 |

表中 `core/`、`modes/`、`docs/`、`examples/` 开头的路径都在 `packages/coding-agent/` 下，其中 `core/` 和 `modes/` 在它的 `src/` 里。

地图上的问题是通用的，答案却只给一种：pi 这一派的设计，用 Go 简化重写。它是被实际产品验证过的一种设计，不是唯一的一种，教程也不拿它和别的设计比。最后四块（MCP、多 agent、可观测性与评测、崩溃恢复）只在终章讲做什么、什么时候需要，不写代码。

## pi 的仓库地图

pi 的源码在 [`earendil-works/pi`](https://github.com/earendil-works/pi)，用 TypeScript 写，MIT 许可。教程里所有指向 pi 的链接都固定在发布版本 `v1.7.0`（提交 `fb0fe823539f6d04850f6e34748c01f01f212e1f`），pi 以后怎么改，链接里的行号都不会错位。想在本机对照，就克隆下来切到这个标签：

```
git clone https://github.com/earendil-works/pi
git -C pi checkout v1.7.0
```

想装同一个版本来用，命令是 `npm install -g --ignore-scripts @earendil-works/pi-coding-agent@1.7.0`（pi 的 [README](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/README.md#L40) 里的安装命令，加上了版本号）。

打开仓库，`packages/` 和 `apps/` 下面是这些：

| 层 | 包 | 作用 |
| --- | --- | --- |
| 模型访问 | `packages/ai` | 所有 provider 之上的统一流式接口；消息和工具的类型 |
| Agent 循环 | `packages/agent` | 请求模型、执行工具、送回结果、重复，并发出事件 |
| 经典 harness | `packages/coding-agent` | `pi` 命令行：会话、工具、系统提示词、压缩、扩展、各种模式 |
| 终端 UI | `packages/tui` | 交互模式用的渲染库 |
| Durable harness | `packages/durable` | 另一套 harness，每一步先写入存储，崩溃后可恢复 |
| 对象运行时 | `packages/chord` | 文档、存储、插件；Durable 和应用建在它上面 |
| 应用 | `apps/p2`、`apps/p3` | 建在 Chord 和 Durable 上，不用 `coding-agent` |

另有几个辅助包：`schema`（JSON Schema 校验）、`mcp`（MCP 客户端）、`codemode`（只能调用工具的沙箱 JavaScript）、`env`（通过 SSH 的远程执行）、`telemetry`、`evals`。

表里有两套 agent 栈。一套是经典栈：`packages/ai`、`packages/agent`、`packages/coding-agent`，你在终端里敲 `pi` 用的就是它。另一套是 Durable 栈：它的 [README](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/README.md#L5) 开头就说，对话、模型的每一轮、每次工具调用都先写进存储再显示，进程死在半路，重新打开存储就从停下的地方接着做。两套栈的模型层都是 `packages/ai`；Durable 不用 `packages/agent`，它在 `packages/durable/src/harness/` 里有自己的循环。

教程照的是经典栈。下面这条旅程走的也是它。

## 一条 prompt 的旅程

场景：你在终端里运行 `pi -p "package.json 里有什么？"`。`-p` 是一次性输出模式，问完、打印答案、退出。模型调用一次 `read` 读文件，然后回答。假设模型走的是 Anthropic 的接口。

下面每一步的链接都指向 `v1.7.0` 里那一行。路径里的 `coding-agent/` 是 `packages/coding-agent/src/` 的简写，`agent/` 是 `packages/agent/src/` 的简写。

1. **入口。** [`cli.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/cli.ts#L6) 调用 `main()`。`main` 解析参数，[决定模式](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/main.ts#L709)，[创建会话运行时](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/main.ts#L954)，再交给 [`runPrintMode`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/main.ts#L1085)。

2. **组装。** 创建运行时的时候，`main` [调用 `createAgentSessionFromServices`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/main.ts#L924)，后者[接着调用](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session-services.ts#L223) [`createAgentSession`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/sdk.ts#L191)。这里凑齐三个对象：
   - `SessionManager`，管 JSONL 会话文件里的那棵记录树。命令行的路径上，`main` 已经[把它建好](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/main.ts#L751)传了进来；没传的话，`createAgentSession` [自己建一个](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/sdk.ts#L201)。
   - [`Agent`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/sdk.ts#L403)，循环的状态持有者，拿到 `streamFn`（怎么请求模型）、`convertToLlm` 和 `transformContext` 两个钩子。
   - [`AgentSession`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/sdk.ts#L455)，harness 本体。它[订阅 agent 的事件](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L550)，并在 [`_buildRuntime`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3777) 里创建[内置工具](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3792)和[扩展运行器](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L3808)。

3. **提交。** `runPrintMode` 先[订阅会话的事件](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/print-mode.ts#L85)，再调用 [`session.prompt(...)`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/print-mode.ts#L138)。

4. **预检。** [`AgentSession.prompt`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2177) 先看这句话是不是[扩展注册的斜杠命令](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2187)，是就直接执行，到此为止。不是的话交给 [`_preparePrompt`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2217)，它依次：让扩展的 [`input` 处理器](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2222)过目；[展开技能和提示词模板](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2237)；如果 agent [正在运行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2242)，调用方又指明了这句话是插话还是后续消息，就把它排进对应的队列，返回，没指明就[报错](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2243)；最后[检查模型和鉴权](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2262)。

5. **启动运行。** [`_startRun`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1958) 调用 [`_prepareRun`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2011)。后者按顺序：必要时[先压缩](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2016)；向扩展发出 [`before_agent_start`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2020)；[构造用户消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2038)；系统提示词和对话里记着的[不一样时](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1836)，生成一条系统消息，[放在最前面](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2060)。新会话里还没有系统消息，所以第一次运行一定带着它。然后 `_startRun` 调用 [`agent.prompt(messages)`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1984)。

6. **进入循环。** [`Agent.prompt`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L382) 把消息和工具[复制一份](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L469)，用自己的钩子和两个队列[组出循环配置](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L476)，然后[调用](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L446) [`runAgentLoop`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L111)。后者发出 [`agent_start`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L126)、`turn_start`，再为每条开头的消息发一对 `message_start`、`message_end`，然后进入 [`runLoop`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L172)。

7. **第一轮请求。** 循环先调用 [`prepareRequest`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L228) 钩子。harness 装在这里的[实现](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L854)从[会话记录重建上下文](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L858)。接着 [`streamAssistantResponse`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L390) 先跑 [`transformContext`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L400)，再跑 [`convertToLlm`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L404)：harness 有自己的消息种类，[`convertToLlm`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/messages.ts#L157) 把它们换成模型认识的消息。最后[调用 `streamFn`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L412)。

8. **到 provider。** [`streamFn`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/sdk.ts#L412) 调用 [`modelRuntime.streamSimple`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/model-runtime.ts#L749)。它解析好鉴权，[调用 provider 的 `streamSimple`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/model-runtime.ts#L781)，在这个场景里就是 [Anthropic 的实现](https://github.com/earendil-works/pi/blob/v1.7.0/packages/ai/src/api/anthropic-messages.ts#L1091)。provider 发出 HTTP 请求，把厂商的流翻译成统一的事件。

9. **流回来。** 循环[逐个读 provider 的事件](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L424)，每读到一个文字或工具调用的增量，就[发出一个 `message_update`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L445)；流结束时发出带最终助手消息的 [`message_end`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L464)。这条消息里有一个调用 `read` 的工具调用块。

10. **执行工具。** `runLoop` [找出工具调用](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L268)，进入 [`executeToolCalls`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L518)，默认[并行执行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L532)。每个调用依次经过：
    - [`prepareToolCall`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L708)：[按名字找到工具](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L725)，[校验参数](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L736)，跑 [`beforeToolCall`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L738)。扩展可以在这里拦下这次调用，harness 的实现是 [`_beforeToolCall`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L723)。
    - [`tool.execute`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L835)：运行真正干活的代码，这里是 [`read` 工具的 `execute`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/read.ts#L245)。
    - [`afterToolCall`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L875)：允许改写结果。
    - 结果[变成一条工具结果消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L933)。

11. **第二轮。** 有了工具结果，内层循环再转一次。这次模型只回答文字，没有工具调用；插话和后续消息两个队列也都是空的，循环发出 [`agent_end`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L329)。

12. **持久化贯穿全程。** 每个事件先经过 [`Agent.processEvents`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent.ts#L575) 更新内存里的状态，再到 [`AgentSession._handleAgentEvent`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1168)：转给扩展，转给订阅者，并在每个 `message_end` 调用 [`sessionManager.appendMessage`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1234)。[`appendMessage`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1226) 向会话文件追加一行，这一行的 [`parentId`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/session-manager.ts#L1230) 指向上一条记录。

13. **循环之后。** 回到 `_startRun`，[`_handlePostAgentRun`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2064) 决定要不要重试、压缩，或者接着处理排队的消息。都不需要，就[发出 `agent_settled`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1143)，`session.prompt` 返回。print 模式在 [`text` 输出模式下](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/print-mode.ts#L145)打印最后一条助手消息的文字，你在终端里看到回答。

第 7 步只说了第一轮。轮与轮之间，harness 还挂了一个 [`prepareNextTurn`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L963) 钩子，对话超过阈值时就在这里[先压缩](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L970)，再发下一次请求。

### 事件顺序

把这一路上循环发出的事件按时间排出来，是这样：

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

一次运行由 `agent_start` 和 `agent_end` 包着；每请求一次模型算一轮（turn），由 `turn_start` 和 `turn_end` 包着；每条消息有一对 `message_start` 和 `message_end`。这个场景里有两轮：第一轮模型要读文件，第二轮它看着文件内容回答。

[第 4 章](../04-agent-loop/)的 demo 打印的事件就是这个顺序，只少了开头那条系统消息和最后的 `agent_settled`：我们的系统提示词是请求里的一个字段，不是对话里的一条消息；`agent_settled` 属于 harness，第 4 章还没有 harness。

### 三个解释设计的观察

**循环不认识 pi。** `agent-loop.ts` 碰到要 harness 拿主意的地方，就调用[循环配置](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/types.ts#L193)里的一个钩子：`prepareRequest`、`prepareNextTurn`、`transformContext`、`convertToLlm`、`beforeToolCall`、`afterToolCall`、`finishTurn`，以及取插话和取后续消息的两个函数（另有一个取密钥的 `getApiKey`）。

harness 的能力分三种方式装上去。压缩和扩展走这些钩子：轮与轮之间的压缩挂在 `prepareNextTurn` 上，扩展通过 [`transformContext`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/sdk.ts#L428) 改写上下文，通过 [`beforeToolCall`、`afterToolCall`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L718) 拦截工具调用，通过 [`finishTurn`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L953) 在每轮结束时插手。持久化挂在循环的事件流上：`AgentSession` [订阅了 agent 的事件](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L550)（第 12 步）。重试包在循环外面：循环返回以后，`_startRun` 先跑 `_handlePostAgentRun`，需要重试就[再调用 `agent.continue()`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L1988)（第 13 步）。

教程的顺序就是从这里来的：先写循环（第 4、5 章），再在外面搭 harness，到第 9 章给循环留出同样的钩子。

**系统提示词在对话记录里。** 它是一条带命名小节的系统消息（第 5 步），工具的增减也[记在系统消息上](https://github.com/earendil-works/pi/blob/v1.7.0/packages/agent/src/agent-loop.ts#L342)。所以重放一个会话，得到的提示词和工具集和当时完全一样。

**持久化由事件驱动。** 循环自己不存任何东西，会话文件只由 `message_end` 的处理器写入（第 12 步）。循环不知道会话文件的存在，它只管把事件发出来。

地图和旅程都看过了。[第 1 章](../01-messages/)从最底层开始：模型的回答到底是怎么一小段一小段送过来的。

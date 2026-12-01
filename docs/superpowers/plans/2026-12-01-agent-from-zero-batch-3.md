# agent-from-zero 第三批实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 写完第 11 至 13 章和终章，根 README 定稿。做完后 harness 能在对话超出窗口时自己压缩、在出错时自己重试、按需加载技能和提示词模板；终章讲清地图上没写代码的四块。

**Architecture:** 每章仍是 `chapters/NN-名字/` 下的独立 Go 模块，是到这一章为止全部代码的完整快照。第 11 至 13 章的改动集中在 `harness`（压缩、重试、技能和模板），少量改到 `agent`（截断时的工具调用、从对话继续）、`ai`（输出上限、报错分类）、`modes`（命令和显示）和 `cmd/afz`（环境变量）。终章 `chapters/14-beyond/` 只有 README，和序章一样没有 `go.mod`。依赖方向不变：`cmd/afz`、`demo` → `modes` → `harness` → `tools`、`agent` → `ai`、`schema`；`tools` → `env`。

**Tech Stack:** Go 1.23 以上，只用标准库。`go test -race`、`gofmt`、`go vet`、`make`。

**Spec:** `docs/superpowers/specs/2026-11-28-agent-from-zero-design.md`。本计划覆盖其第 10 节的第 3 批：第 6 节的第 11、12、13 章和终章，第 8 节的两个选填环境变量，根 README 定稿。

## Global Constraints

第二批计划（`docs/superpowers/plans/2026-12-01-agent-from-zero-batch-2.md`）的 Global Constraints、线上格式、章节 README 规范和配图规范全部继续有效，下面只列新增和最相关的。

- 每章的 `go.mod` 固定为 `module afz` 和 `go 1.23` 两行。只用标准库。一个包一旦出现，后面各章不改名、不搬家。
- 新建第 N 章：`cp -R chapters/<上一章> chapters/<本章>`，删掉拷过来的 `README.md`、`diagram/`、`illustration/`，再做本章的改动。
- 中断一律通过 `context.Context`：第一个参数，不存进结构体或全局变量。
- 模型调用和工具调用的失败是数据；Go 的 `error` 只用于调用方用错了接口、配置缺失，以及 harness 自己做不下去的情况（会话文件写不进去、摘要请求失败）。
- 代码注释用英文，只解释原因。README 正文、demo 的说明性输出、交互模式的固定文字用中文。
- `go run ./demo` 不读环境变量、不联网、不需要 Docker，输出逐字节确定。**demo 里的等待一律不真等**：重试的退避通过可替换的 `Sleep` 函数打印「等 2s」之类的字而不睡。
- 环境变量（第 8 节的两个选填项）：`AFZ_CONTEXT_WINDOW`（上下文窗口，token，默认 `128000`），`AFZ_MAX_TOKENS`（单次输出上限，token，默认不设，不设就不在请求里带 `max_tokens`）。值不是正整数时，`cmd/afz` 打印 `error: AFZ_CONTEXT_WINDOW must be a positive integer, got "abc"` 这样的话并以退出码 1 结束。
- `cmd/afz` 的测试只用假模型；连真实接口的运行不在验证范围内。
- 仓库里的任何文件都不出现本机的绝对路径、人名、邮箱、公司名和内部地址。
- 提交只在本地，`git add` 写明路径。每条 git 命令前在同一条 shell 命令里执行 `export PATH="$HOME/.nix-profile/bin:$PATH" GIT_TRACE2_EVENT=0`。
- 提交前的验证：代码任务在章节目录里 `gofmt -l .` 无输出、`go vet ./...` 通过、`go test -race -count=3 ./...` 通过，根目录 `make test` 通过；README 和配图任务要求 `PI_REPO=<pi 仓库> make check` 的章节检查部分输出 `ok: N chapters`（新章节加进来以后，站点测试会因为 `site/map.json` 还没登记它而失败，这属于收尾任务）。

**这一批新增的线上格式。**

- 会话文件多一种记录，压缩记录：
  `{"type":"compaction","id":"7","parentId":"6","summary":"…","firstKeptEntryId":"5","tokensBefore":1234}`
  它和消息记录一样有 `id`、`parentId`，挂在树上；`firstKeptEntryId` 是压缩后还原样保留的第一条记录。
- harness 多一种消息，压缩摘要，只活在内存里的对话中，不写进会话文件（文件里写的是压缩记录）：
  `{"role":"compactionSummary","summary":"…","tokensBefore":1234}`（JSON 模式会把它写出来）。
- harness 多两个事件，只发给 `AgentSession` 的订阅者，字段名照 pi：
  `{"type":"auto_retry_start","attempt":1,"maxAttempts":3,"delayMs":2000,"errorMessage":"…"}`
  `{"type":"auto_retry_end","success":false,"attempt":3,"finalError":"…"}`（成功时没有 `finalError`）。
  `{"type":"compaction_end","tokensBefore":1234,"tokensAfter":321,"reason":"threshold"}`（`reason` 取 `manual`、`threshold`、`overflow`）。
  `{"type":"compaction_failed","error":"…"}`：自动压缩失败（这次运行照常进行）。

**任务的顺序。** 同第二批：代码任务按章节顺序；某一章代码评审通过后，它的 README 和配图在单独的 worktree 里写，可以和下一章的代码同时进行；README 发现的代码问题修在出问题的那一章，再同步到后面已经建好的各章。

## Review Focus

1. **压缩切在工具调用和它的结果之间。** 保留的那一段从一条工具结果开始，发给模型就是一条没有调用的结果，接口会拒绝。切分点只能落在用户消息上。（任务 1）
2. **摘要请求本身失败或被中断。** 不能写进半条压缩记录，对话保持原样，调用方拿到错误；交互模式里按 Ctrl+C 能停住正在进行的压缩。（任务 1）
3. **重试时那条失败的助手消息。** 它留在会话文件里，但发给模型的请求里不能有它（否则模型看到一条出错的回答）；重试成功后会话树是一条连贯的路径，重开文件得到同样的上下文。（任务 4）
4. **等待退避时用户喊停。** 等待马上结束，不再重试，界面说清楚停在了哪里。（任务 4）
5. **技能文件不在文件工具够得着的地方。** 第 10 章把文件工具限制在工作目录里，技能目录必须在工作目录之内，系统提示词里写给模型的路径要能被 `read` 打开。（任务 7）

---

## 第 11 章 上下文压缩（`chapters/11-compaction`）

### Task 1: 第 11 章代码：估算、切分、摘要和压缩记录

**Files:**
- Create: `chapters/11-compaction/`（从 `10-sandbox` 拷贝）
- Create: `harness/compaction.go`、`harness/compaction_test.go`
- Modify: `agent/event.go`、`harness/session_manager.go`、`harness/session_manager_test.go`、`harness/messages.go`、`harness/messages_test.go`、`harness/agent_session.go`、`harness/agent_session_test.go`、`modes/interactive.go`、`modes/interactive_test.go`、`modes/json.go`、`modes/json_test.go`、`cmd/afz/main.go`、`cmd/afz/main_test.go`、`demo/main.go`，以及因为新字段要跟着改的测试

**Interfaces:**

```go
// harness/messages.go
const RoleCompactionSummary ai.Role = "compactionSummary"

// CompactionSummaryMessage stands for every message a compaction replaced.
type CompactionSummaryMessage struct {
	Summary      string
	TokensBefore int
}
func (CompactionSummaryMessage) Role() ai.Role
func (m CompactionSummaryMessage) MarshalJSON() ([]byte, error)
```

`ConvertToLLM` 把它变成一条用户消息，文字逐字是：

```
The conversation history before this point was compacted into the following summary:

<summary>
{Summary}
</summary>
```

```go
// harness/session_manager.go
// SessionEntry is one line after the header: a message or a compaction.
type SessionEntry struct {
	ID         string
	ParentID   string
	Message    agent.AgentMessage // nil for a compaction
	Compaction *Compaction        // nil for a message
}

type Compaction struct {
	Summary          string
	FirstKeptEntryID string
	TokensBefore     int
}

// AppendCompaction adds a compaction entry under the current leaf and makes it the leaf.
func (m *SessionManager) AppendCompaction(c Compaction) (SessionEntry, error)
```

- `BuildContext`：从根到叶子的路径上如果有压缩记录，取最后一条，结果是 `CompactionSummaryMessage{Summary, TokensBefore}`，接上从 `FirstKeptEntryID` 起到这条压缩记录之前的消息，再接上压缩记录之后的消息。没有压缩记录时和第 10 章一样。原始记录都留在文件里。
- 加载时认 `"type":"compaction"`；`firstKeptEntryId` 必须是这条记录的祖先，否则报错，写明行号。
- `RenderTree` 里压缩记录一行是 `<id> compaction: <摘要的前 30 个字符>`。
- `Branch` 可以落在压缩记录上。

```go
// harness/compaction.go
type CompactionSettings struct {
	ContextWindow    int // tokens; 0 turns automatic compaction off
	ReserveTokens    int // compact when the estimate exceeds ContextWindow - ReserveTokens
	KeepRecentTokens int // keep at least this many tokens of the newest messages
}

// DefaultCompactionSettings are pi's defaults.
var DefaultCompactionSettings = CompactionSettings{ContextWindow: 128000, ReserveTokens: 16384, KeepRecentTokens: 20000}

// EstimateContextTokens estimates what messages cost: the usage of the last assistant message that
// reported one (input plus output), plus a rune/4 estimate of every message after it. Assistant
// messages that ended in error or aborted are skipped as a usage source.
func EstimateContextTokens(messages []agent.AgentMessage) int

// FindCutPoint returns the index into entries of the first entry to keep: the newest user message
// such that the entries from it to the end are estimated at KeepRecentTokens or more. ok is false
// when no user message other than the first leaves anything to summarize.
func FindCutPoint(entries []SessionEntry, keepRecentTokens int) (index int, ok bool)

// Summarize asks the model for a summary of messages. previous is the summary of an earlier
// compaction ("" when there is none); instructions are extra words from /compact.
func Summarize(ctx context.Context, stream ai.StreamFunc, messages []agent.AgentMessage, previous, instructions string) (string, error)
```

- `Summarize` 的请求：系统提示词逐字是 `You are a context summarization assistant. Read the conversation and write a structured summary that another assistant can continue from. Do not continue the conversation.`；一条用户消息，内容是对话的文字版放在 `<conversation>…</conversation>` 里（每条消息一行开头标出角色：`[User]`、`[Assistant]`、`[Tool result read]`、`[Bash]`），有上次摘要时前面加 `<previous-summary>…</previous-summary>` 并要求在它基础上更新；最后是固定的要求：按 `## Goal`、`## Progress`、`## Key Decisions`、`## Next Steps` 四节写，简洁。`instructions` 不为空时再加一行 `Additional focus: <instructions>`。不带工具。模型以出错、中断或被截断结束时返回错误，文字以 `summarize: ` 开头。
- `AgentSession`：

```go
type SessionOptions struct {
	// … chapter 10's fields …
	Compaction CompactionSettings
}

// Compact summarizes everything before the cut point and records it. It returns agent.ErrBusy
// while a run is active and ErrNothingToCompact when the cut point finds nothing to summarize.
func (s *AgentSession) Compact(ctx context.Context, instructions string) (CompactionResult, error)

var ErrNothingToCompact = errors.New("nothing to compact: the conversation is shorter than the part kept verbatim")

type CompactionResult struct{ TokensBefore, TokensAfter int }
```

  - 压缩成功：写压缩记录，`Agent` 的对话换成新的 `BuildContext()`，给订阅者发 `compaction_end`。失败：什么都不写，对话不变，返回错误。
  - 自动压缩：`Prompt` 和 `Continue` 开始运行之前，`ContextWindow > 0` 且 `EstimateContextTokens(对话) > ContextWindow - ReserveTokens` 时先压缩一次（`reason` 为 `threshold`）。自动压缩失败不挡住这次运行：发 `compaction_failed` 事件，照常运行；在压缩时被中断（`ctx` 取消）就不开始这次运行，返回取消。交互模式把失败显示成 `[通知] auto-compaction failed: <原因>`，print 模式把成功和失败各写一行到标准错误。pi 还会在一次运行的两轮之间检查，这一章不做，README 写明。
  - 这些事件由 `harness` 自己的事件类型 `CompactionEndEvent` 表示，实现 `agent.AgentEvent`（`Type()` 返回 `compaction_end`），通过 `Subscribe` 送给订阅者。为此第 11 章的 `agent/event.go` 里 `AgentEvent` 改成只有一个导出方法 `Type()` 的接口，上层包可以加自己的事件，道理和第 1 章的 `Message` 只有导出的 `Role()` 一样。
- 交互模式：`/compact [说明]` 空闲时调用 `Compact`，成功打印 `(已压缩：1234 → 321 tokens)`，`ErrNothingToCompact` 打印 `(对话还很短，没有可压缩的)`，其他错误打印 `[出错] ` 加原因；运行中打印 `(运行中不能用这条命令)`。压缩过程中按 Ctrl+C 中断它。收到 `compaction_end` 且 `reason` 不是 `manual` 时打印 `(上下文快满了，已自动压缩：1234 → 321 tokens)`。
- JSON 模式：`compaction_end` 照线上格式写一行；`CompactionSummaryMessage` 的 `MarshalJSON` 照线上格式。
- `cmd/afz`：读 `AFZ_CONTEXT_WINDOW`，规则见 Global Constraints；其余两项用默认值。

- [ ] **Step 1: 拷贝上一章，写失败的测试。** 至少这些：
  - `TestConvertCompactionSummaryExactText`、`TestCompactionSummaryJSON`。
  - `TestSessionCompactionRoundTrip`：追加 6 条消息再追加压缩记录（`FirstKeptEntryID` 是第 5 条），文件里那一行逐字节等于线上格式；重开后 `BuildContext` 是摘要消息加第 5、6 条；再追加一条消息，`BuildContext` 是摘要加第 5、6、8 条。
  - `TestSessionRejectsCompactionWithUnknownFirstKept`（行号在错误里）。
  - `TestRenderTreeShowsCompaction`。
  - `TestEstimateContextTokens`：没有用量时是全部的 rune/4；有用量时用最后一条有用量的助手消息加后面的估算；出错的助手消息不算用量来源。
  - `TestFindCutPointNeverSplitsAToolCall`（Review Focus 1）：读文件再回答、读文件再回答，`keepRecentTokens` 取各种值，返回的切分点都落在用户消息上；保留段里每个工具结果都有它的调用。
  - `TestFindCutPointNothingToSummarize`：只有一轮时 `ok` 为假。
  - `TestSummarizeRequest`：假模型记录请求：系统提示词逐字，用户消息里有 `<conversation>`、各角色的前缀、有上次摘要时有 `<previous-summary>`、有说明时有 `Additional focus:`；请求里没有工具。
  - `TestSummarizeFailures`（Review Focus 2）：假模型出错、被截断、被中断：都返回以 `summarize: ` 开头的错误。
  - `TestAgentSessionCompact`：三轮对话后 `Compact`：文件多一条压缩记录，下一次请求的第一条是摘要转成的用户消息，后面是保留的消息；订阅者收到 `compaction_end`；运行中调用返回 `ErrBusy`；太短时返回 `ErrNothingToCompact`。
  - `TestAgentSessionCompactFailureLeavesEverythingAlone`（Review Focus 2）：摘要失败后文件和 `Messages()` 都没变。
  - `TestAgentSessionAutoCompacts`：`ContextWindow` 很小时，第三次 `Prompt` 之前先压缩，`reason` 为 `threshold`；`ContextWindow` 为 0 时从不压缩。
  - `TestAgentSessionAutoCompactionFailureStillRuns`。
  - 交互模式：`/compact`、`/compact 重点记下文件名`（说明进了摘要请求）、太短、运行中、压缩时 Ctrl+C、自动压缩的提示行。
  - JSON 模式：`compaction_end` 那一行逐字节。
  - `cmd/afz`：`AFZ_CONTEXT_WINDOW=abc` 退出码 1 和那句错误；不设时用默认值。
- [ ] **Step 2: 运行，确认失败。**
- [ ] **Step 3: 实现。** 文件工具和执行环境不动。
- [ ] **Step 4: 运行，确认通过。** `go test -race -count=3 ./...`。
- [ ] **Step 5: 重写 `demo/main.go`。** 三段：
  - `== 估算 ==`：三轮对话后打印 `EstimateContextTokens` 的结果和它是怎么来的（用量那部分、估算那部分）。
  - `== 压缩 ==`：`KeepRecentTokens` 设得很小的会话，三轮之后 `Compact`；打印压缩前模型收到的消息（角色和第一行）、会话文件新增的那一行、压缩后模型收到的消息。
  - `== 窗口快满时自动压缩 ==`：`ContextWindow` 很小，连问三句，第三句之前自动压缩；打印订阅者收到的 `compaction_end` 和 `RenderTree`。
  - `go run ./demo -i` 保留，`ContextWindow` 设得很小，聊几句就能看到自动压缩，也能手动 `/compact`。
- [ ] **Step 6: 提交。** `feat(ch11): compact the conversation when it outgrows the window`

### Task 2: 第 11 章 README

- 读 pi：`packages/coding-agent/src/core/compaction/compaction.ts`（阈值约第 267 行，默认值约第 126 行，估算约第 196、298 行，切分点约第 353、791 行，摘要提示词约第 509、579 行，文件列表约第 60 行，一轮内切分约第 1011 行）、`docs/compaction.md`、`core/session-manager.ts` 的压缩记录（约第 91、1283 行）和重建（约第 470 到 515 行）、`core/messages.ts` 摘要消息的前缀（约第 11、185 行）、`core/agent-session.ts` 检查自动压缩的三处（约第 841、2016、2093 行）和 `compact`（约第 2938 行）、`modes/interactive/interactive-mode.ts` 的 `/compact`（约第 3522 行）。调研笔记里的行号核对后再用。
- 要讲清：对话为什么会超出窗口、超出时接口怎么报错；估算为什么用上次的用量再加字符数；切分点为什么只能落在用户消息上（让读者试一次切在工具结果上，看假模型——或者接口的规则——怎么说）；摘要的提示词长什么样、为什么要结构化；压缩记录为什么写进文件而不删旧记录、重开文件时怎样得到同样的上下文；自动压缩在什么时候检查。
- 试验至少：把 `KeepRecentTokens` 改大改小看切分点怎么移动；把切分规则改成允许落在工具结果上，看出什么问题；删掉 `firstKeptEntryId` 那一行再打开文件；`/compact` 加说明。
- 对照 pi：阈值和默认值；估算；切分点和 pi 能切在一轮中间（`isSplitTurn`）；摘要提示词的结构和增量摘要；摘要末尾的文件列表（我们没有）；压缩记录的字段；三处检查时机（我们只有一处）；`/compact` 的说明参数；溢出时压缩再重试留到第 12 章。

### Task 3: 第 11 章配图

按配图规范和共同规则（`picture-rules.md`）。候选：章首（铁头把一摞旧纸条压成一张摘要卡）；切分点不能落在一对纸条中间；文件里旧记录还在、只是多了一张书签。示意图候选：压缩前后 `BuildContext` 的结果和会话文件各行的对应。

---

## 第 12 章 出错与重试（`chapters/12-retry`）

### Task 4: 第 12 章代码：重试、截断和溢出

**Files:**
- Create: `chapters/12-retry/`（从 `11-compaction` 拷贝）
- Create: `harness/retry.go`、`harness/retry_test.go`、`ai/errors.go`、`ai/errors_test.go`
- Modify: `ai/openai.go`、`ai/openai_test.go`、`agent/loop.go`、`agent/loop_test.go`、`agent/agent.go`、`agent/agent_test.go`、`harness/agent_session.go`、`harness/agent_session_test.go`、`modes/interactive.go`、`modes/interactive_test.go`、`modes/json.go`、`modes/json_test.go`、`modes/print.go`、`modes/print_test.go`、`cmd/afz/main.go`、`cmd/afz/main_test.go`、`demo/main.go`

**Interfaces:**

```go
// ai/openai.go: OpenAIConfig gains MaxTokens. 0 leaves max_tokens out of the request.
type OpenAIConfig struct { /* … */ MaxTokens int }

// ai/errors.go
// IsRetryable reports whether a failed assistant message is worth sending again: rate limits,
// overloads, server errors, network errors and a stream cut short. Quota and billing errors and
// context overflow are not.
func IsRetryable(m AssistantMessage) bool

// IsContextOverflow reports whether a failed assistant message says the request did not fit the
// model's context window.
func IsContextOverflow(m AssistantMessage) bool
```

- `IsRetryable`：只看 `StopReason == error` 的消息；`ErrorMessage` 不区分大小写匹配：`HTTP 429`、`HTTP 500`、`HTTP 502`、`HTTP 503`、`HTTP 504`、`rate limit`、`overloaded`、`timeout`、`connection reset`、`connection refused`、`EOF`，以及第 2 章流被截断时的那句错误。`quota`、`billing`、`insufficient_quota` 优先判为不可重试；`IsContextOverflow` 为真时不可重试。
- `IsContextOverflow`：`HTTP 413`，或者文字含 `context length`、`context_length_exceeded`、`maximum context`、`too many tokens`、`prompt is too long`、`exceeds the context window` 之一（不区分大小写）。
- 第 2 章起 `openai.go` 的 HTTP 错误格式是 `openai: HTTP %d: …`，网络错误的格式在代码里查清楚，测试用真实格式。

```go
// agent/loop.go: an assistant message cut off by the output limit has its tool calls refused.
// agent/agent.go
// ErrNothingToRetry is returned by Retry when the transcript does not end in a failed assistant message.
var ErrNothingToRetry = errors.New("nothing to retry: the last message is not a failed assistant message")

// Retry runs the loop again on the current transcript without new messages. The failed assistant
// message stays in the transcript; the model layer leaves it out of the request.
func (a *Agent) Retry(ctx context.Context) error
```

- 截断：一条助手消息 `StopReason == length` 且有工具调用时，一个也不执行，每个调用都得到出错的工具结果，文字逐字是 pi 的 `Tool call "read" was not executed: the response hit the output token limit, so its arguments may be truncated. Re-issue the tool call with complete arguments.`（`read` 换成调用的名字）。事件照常发：每个调用一对 `tool_execution_start`、`tool_execution_end`。循环继续，让模型重发。没有工具调用的被截断消息照第 10 章的处理。
- 第 5 章起模型层发请求时已经跳过以出错或中断结束的助手消息，所以 `Retry` 不需要从对话里删掉它；测试要证明这一点（Review Focus 3）。

```go
// harness/retry.go
type RetrySettings struct {
	MaxRetries int           // 0 turns automatic retry off
	BaseDelay  time.Duration // the first wait; each next one doubles
	MaxDelay   time.Duration // a wait longer than this ends the retries instead
	// Sleep waits d or until ctx is done. nil means a real timer. Demos and tests replace it.
	Sleep func(ctx context.Context, d time.Duration) error
}

var DefaultRetrySettings = RetrySettings{MaxRetries: 3, BaseDelay: 2 * time.Second, MaxDelay: 60 * time.Second}

type AutoRetryStartEvent struct {
	Attempt, MaxAttempts int
	Delay                time.Duration
	ErrorMessage         string
}
type AutoRetryEndEvent struct {
	Success    bool
	Attempt    int
	FinalError string
}
```

- `SessionOptions` 加 `Retry RetrySettings`。一次运行（`Prompt` 或 `Continue`）结束后：
  - 最后一条是可重试的失败：发 `auto_retry_start`，按 `BaseDelay * 2^(attempt-1)` 等待（超过 `MaxDelay` 就不再重试），然后 `Agent.Retry`；成功后发 `auto_retry_end{success:true}`；用完次数发 `auto_retry_end{success:false, finalError}`。等待期间 `Abort` 或 `ctx` 取消让等待立刻结束，不再重试，发 `auto_retry_end{success:false, finalError:"retry cancelled"}`（Review Focus 4）。
  - 最后一条是上下文溢出：`Compaction.ContextWindow > 0` 且这次 `Prompt` 里还没为溢出压缩过时，先 `Compact`（`compaction_end` 的 `reason` 为 `overflow`），再 `Agent.Retry` 一次；第二次溢出就不再处理，由界面照常显示那条出错消息。
  - 其他失败、中断：照第 10 章。
- `print` 模式：重试事件写到标准错误，一次一行 `retrying in 2s (attempt 1/3): <错误>`；最终结果仍由最后一条助手消息决定退出码。
- 交互模式：`auto_retry_start` 打印 `[重试] 第 1/3 次，2 秒后再试：<错误的第一行>`；`auto_retry_end` 失败时打印 `[重试失败] <finalError>`，成功时不打印。等待时按 Ctrl+C 结束等待，回到提示符。
- JSON 模式：两个事件照线上格式。
- `cmd/afz`：读 `AFZ_MAX_TOKENS` 填 `OpenAIConfig.MaxTokens`，规则见 Global Constraints；重试用默认设置。

- [ ] **Step 1: 拷贝上一章，写失败的测试。** 至少这些：
  - `TestIsRetryableAndOverflow`：一张表，每类各一两条真实格式的错误文字，加上配额、计费各一条。
  - `TestOpenAIMaxTokens`：`MaxTokens` 为 0 时请求体里没有 `max_tokens`，为 512 时有。
  - `TestLoopRefusesToolCallsOfATruncatedMessage`：一条 `length` 的助手消息带两个工具调用：工具都没执行，两条结果文字逐字，下一次请求里有它们，循环继续到模型回答。
  - `TestAgentRetry`：脚本先出错再成功：`Retry` 之后对话是 用户、出错的助手、成功的助手；第二次请求里没有那条出错的消息（Review Focus 3）。最后一条不是失败时返回 `ErrNothingToRetry`；运行中返回 `ErrBusy`。
  - `TestAgentSessionRetriesWithBackoff`：脚本是 429、503、成功；`Sleep` 记录收到的时长：依次是 2s、4s；订阅者收到两个 `auto_retry_start` 和一个 `success:true` 的 `auto_retry_end`；会话文件重开后 `BuildContext` 的最后一条是成功的回答，发给模型的消息里没有出错的那两条。
  - `TestAgentSessionGivesUpAfterMaxRetries`、`TestAgentSessionDoesNotRetryQuotaErrors`、`TestAgentSessionRetryOff`（`MaxRetries` 为 0）。
  - `TestAgentSessionAbortDuringBackoff`（Review Focus 4）：`Sleep` 卡住直到 ctx 结束；在等待中 `Abort`：`Prompt` 很快返回，模型没有被再请求，`auto_retry_end` 的 `finalError` 是 `retry cancelled`。
  - `TestAgentSessionOverflowCompactsOnceAndRetries`：第一次溢出：压缩一次、重试成功；连续两次溢出：只压缩一次，第二次的出错消息留着。
  - print、JSON、交互模式各自的显示（逐字）。
  - `cmd/afz`：`AFZ_MAX_TOKENS=abc` 退出码 1；`AFZ_MAX_TOKENS=512` 时请求带 `max_tokens`。
- [ ] **Step 2: 运行，确认失败。**
- [ ] **Step 3: 实现。**
- [ ] **Step 4: 运行，确认通过。**
- [ ] **Step 5: 重写 `demo/main.go`。** 四段，`Sleep` 替换成只打印 `（等 2s）` 的函数：
  - `== 先失败两次再成功 ==`：假模型依次返回 `openai: HTTP 429: …`、`openai: HTTP 503: …`、正常回答；打印事件和等待。
  - `== 配额用完不重试 ==`。
  - `== 输出被截断的工具调用 ==`：假模型返回一条 `length` 的消息带一个 `write` 调用，下一次返回完整的调用；打印工具结果和文件内容。
  - `== 上下文溢出：压缩一次再试 ==`。
  - `go run ./demo -i` 保留，假模型第一次回答总是 503，可以试 Ctrl+C 打断等待。
- [ ] **Step 6: 提交。** `feat(ch12): retry failed requests and refuse truncated tool calls`

### Task 5: 第 12 章 README

- 读 pi：`packages/ai/src/utils/retry.ts`（`isRetryableAssistantError` 约第 315 行）、`packages/ai/src/utils/overflow.ts`（约第 144 行）、`packages/coding-agent/src/core/agent-session.ts` 的重试（约第 1983 到 1998、3883、3964 行）、溢出恢复（约第 3166 到 3216 行、`_overflowRecoveryAttempted` 约第 439 行）、`_omitRecoveryAttempt`（约第 1313 行）、重试事件的类型（约第 235 行）、`docs/settings.md` 的重试设置（约第 131 到 137 行）；`packages/agent/src/agent-loop.ts` 的 `failToolCallsFromTruncatedMessage`（约第 488 行）；`modes/interactive/interactive-mode.ts` 的重试显示（约第 3965 到 3987 行）；`provider-retry.ts` 的 `Retry-After`（约第 61 到 77 行）。
- 要讲清：哪些错误值得再试、哪些再试也没用；为什么要指数退避、为什么等待必须能被打断；失败的那条回答留在文件里却不发给模型；被截断的工具调用为什么一个都不执行、而不是执行看起来完整的那几个；溢出为什么压缩一次就够、为什么只给一次机会。
- 试验至少：把 `MaxRetries` 改成 0；在退避等待里喊停；把截断的处理去掉，看半截参数的 `write` 写出了什么；连续两次溢出。
- 对照 pi：判断规则是文字匹配不是状态码字段；默认 3 次、2/4/8 秒、上限 60 秒、没有抖动；agent 层不读 `Retry-After`；失败的消息在 pi 里留在历史中并用 `context_edit` 从请求里去掉，我们靠模型层跳过它；截断时的那句文字；溢出的识别模式更多、还有「静默溢出」；只给一次压缩重试的机会。

### Task 6: 第 12 章配图

候选：章首（铁头在门口等，门上挂「503」，手里拿着沙漏）；退避的等待越来越长；被截断的纸条一张都不送；只压缩一次。示意图候选：一次运行从失败到重试成功，会话文件里的各行和发给模型的消息逐条对照。

---

## 第 13 章 技能与提示词模板（`chapters/13-skills`）

### Task 7: 第 13 章代码：技能、`/skill:` 和模板

**Files:**
- Create: `chapters/13-skills/`（从 `12-retry` 拷贝）
- Create: `harness/skills.go`、`harness/skills_test.go`、`harness/templates.go`、`harness/templates_test.go`
- Modify: `harness/system_prompt.go`、`harness/system_prompt_test.go`、`harness/agent_session.go`、`harness/agent_session_test.go`、`modes/interactive.go`、`modes/interactive_test.go`、`cmd/afz/main.go`、`demo/main.go`

**Interfaces:**

```go
// harness/skills.go
// Skill is one directory under .afz/skills with a SKILL.md.
type Skill struct {
	Name        string
	Description string
	Location    string // the SKILL.md path relative to the working directory, slash-separated
	Dir         string // the skill directory, relative to the working directory
}

// SkillDiagnostic explains a skill that was skipped or loaded with a warning.
type SkillDiagnostic struct {
	Path    string
	Message string
}

// LoadSkills finds <cwd>/.afz/skills/<name>/SKILL.md, sorted by name.
func LoadSkills(cwd string) ([]Skill, []SkillDiagnostic, error)

// ParseFrontmatter reads the "key: value" lines between the leading "---" lines. It returns the
// fields and the body after the closing "---".
func ParseFrontmatter(text string) (fields map[string]string, body string, err error)
```

- 技能只在工作目录里的 `.afz/skills/` 下找（Review Focus 5）：第 10 章把文件工具限制在工作目录里，技能文件必须在 `read` 够得着的地方，容器版里它也在 `/workspace` 下。pi 还有用户级和别的项目级目录，README 写明。
- 文件头只支持 `键: 值` 的单行写法（值两边的空白去掉；值可以用一对双引号包起来）；不是这种格式的行报错，写明行号。`ParseFrontmatter` 返回 map 是因为文件头的键是开放的（信任边界上的原始输入），`LoadSkills` 立刻取出 `name`、`description` 放进结构体。
- 规则（照 pi）：`name` 缺省用目录名；只能是小写字母、数字和连字符，不以连字符开头或结尾，不含连续两个连字符，最长 64；和目录名不同时给一条警告。`description` 必须有，最长 1024；没有就跳过这个技能，给一条诊断。重名时先找到的留下（按目录名排序）。
- 系统提示词：`<project_context>` 之后、`<cwd>` 之前加 `<skills>` 段，只在有技能时出现。内容逐字：

```
<skills>
The following skills provide specialized instructions for specific tasks.
Use the read tool to load a skill's file when the task matches its description.

<available_skills>
  <skill>
    <name>release-notes</name>
    <description>Write release notes from the git log.</description>
    <location>.afz/skills/release-notes/SKILL.md</location>
  </skill>
</available_skills>
</skills>
```

  名字、描述、路径里的 `&`、`<`、`>`、`"` 按 XML 转义。

```go
// harness/templates.go
// PromptTemplate is one .md file under .afz/prompts; its name is the file name without .md.
type PromptTemplate struct {
	Name        string
	Description string // the description field, else the first non-empty body line cut to 60 runes
	Body        string
}

func LoadPromptTemplates(cwd string) ([]PromptTemplate, []SkillDiagnostic, error)

// ExpandTemplate fills $1…$9, $@ and $ARGUMENTS with args split like a shell would (double and
// single quotes group words). A placeholder without an argument becomes "".
func ExpandTemplate(body string, args string) string
```

- `AgentSession.Prompt` 处理文字的顺序：注册的扩展命令（第 9 章）；`/skill:名字 参数`；`/模板名 参数`；普通文字。
  - `/skill:名字 参数` 展开成一条用户消息，逐字是 `<skill name="名字" location="路径">\nReferences are relative to 目录.\n\n正文\n</skill>`，有参数时后面再接一个空行和参数。名字不存在时整段文字照原样发给模型。
  - `/模板名 参数` 展开成 `ExpandTemplate(正文, 参数)`，作为一条用户消息发出。名字不存在时照原样发。
  - 展开发生在提交之前，会话文件里存的是展开后的文字。
- `SessionOptions` 加 `Skills []Skill`、`Templates []PromptTemplate`。`CreateAgentSession` 不自己去找，由调用方传入（`cmd/afz` 和 demo 调 `LoadSkills`、`LoadPromptTemplates`，把诊断打印到标准错误）。
- 交互模式：`/skills` 列出技能（名字和描述各一行），`/prompts` 列出模板。运行中输入这两条打印 `(运行中不能用这条命令)`。
- 和内置命令（`/quit`、`/tree`、`/branch`、`/compact`、`/skills`、`/prompts`）重名的模板被跳过，给一条诊断。

- [ ] **Step 1: 拷贝上一章，写失败的测试。** 至少：文件头解析（正常、引号、不合法的行带行号、没有文件头）；技能规则（缺省名字、非法名字警告、没有描述被跳过、超长、重名、排序）；系统提示词逐字（一个技能、转义、没有技能时没有这一段）；`ExpandTemplate`（`$1`、`$@`、`$ARGUMENTS`、引号、缺的参数）；模板描述的缺省；`Prompt` 的展开顺序和三种展开的逐字结果、名字不存在时照原样；会话文件里存的是展开后的文字；交互模式的两条命令；和内置命令重名的模板被跳过。还有一个端到端的：假模型按描述选中技能，调用 `read` 读 `.afz/skills/…/SKILL.md`（第 10 章的 `Local` 环境），然后照着做（Review Focus 5）。
- [ ] **Step 2 到 Step 4:** 确认失败、实现、确认通过。
- [ ] **Step 5: 重写 `demo/main.go`。** 临时目录里放两个技能（一个正常，一个缺描述）和一个模板。四段：
  - `== 系统提示词里的技能 ==`：打印 `<skills>` 那一段和加载时的诊断。
  - `== 模型自己选中技能 ==`：假模型读 `SKILL.md` 再照做；打印工具调用和回答。
  - `== /skill: 直接展开 ==`：打印模型收到的那条用户消息。
  - `== 提示词模板 ==`：`/review 第 3 章 "错别字和链接"`，打印展开后的文字。
- [ ] **Step 6: 提交。** `feat(ch13): load skills on demand and expand prompt templates`

### Task 8: 第 13 章 README

- 读 pi：`packages/coding-agent/src/core/skills.ts`（发现约第 160 到 271 行，校验约第 92 到 127、304 到 345 行，重名约第 437 到 449 行，提示词段约第 358 到 388 行）、`core/system-prompt.ts` 的技能段（约第 173 到 181 行）、`core/utils/frontmatter.ts`（用 `yaml` 库）、`core/agent-session.ts` 的 `_expandSkillCommand`（约第 2314 到 2338 行）和展开顺序（约第 2186、2237、2238 行）、`core/prompt-templates.ts`（约第 25 到 341 行）、`core/package-manager.ts` 的技能目录（约第 538 到 555 行）、`docs/skills.md`（约第 45 行）。
- 要讲清：为什么系统提示词里只放描述（上下文是有限的，正文按需加载）；模型怎么知道该读哪个技能、读不读由它决定、读不读得到由第 10 章的执行环境决定；`/skill:` 为什么存在（模型可能不去读）；模板和技能的区别（模板在提交前就展开、模型看不到模板本身）；文件头为什么手写解析。
- 试验至少：把一个技能的描述写得含糊，看假模型脚本照样读它（说明选不选是模型的事，这里的脚本是写死的）；把技能目录挪到工作目录外，看 `read` 被拒；模板少给参数。
- 对照 pi：pi 的技能目录（项目级、用户级、`.agents/skills` 向上找到 git 根）和信任；`yaml` 库；字段和校验规则相同；`disable-model-invocation`；系统提示词里的 XML 格式和绝对路径；`/skill:` 展开的格式；模板的占位符 pi 还有 `${N:-默认}`、`${@:N}` 等；命令的优先顺序。

### Task 9: 第 13 章配图

候选：章首（铁头的书架上只摆书脊，要用哪本才抽出来）；`/skill:` 直接把书摊开递过去；模板是一张填空卡。示意图候选：系统提示词里的技能段、模型的 `read` 调用、`SKILL.md` 文件三者的对应。

---

## 终章 地图上没写代码的部分（`chapters/14-beyond`）

### Task 10: 终章 README

**Files:**
- Create: `chapters/14-beyond/README.md`

- 和序章一样：没有 `go.mod`、没有 `demo` 块和 `changes` 块。标题「终章：地图上没写代码的部分」。
- 四节，每节回答：解决什么问题；最小的做法是什么（用前面各章已有的东西说，例如「MCP 客户端就是第 9 章的一个扩展：起一个子进程，把它列出的工具注册成工具」）；pi 怎么做（带链接，对着 `v1.7.0` 核对）；什么情况下才需要。四节是：外部工具接入（MCP）、多 agent（子 agent 和后台任务）、可观测性与评测、崩溃恢复。
- 最后一节「接下来读 pi 的源码」：给一个从 `packages/ai` 往上的阅读顺序，每一步一个入口文件和一句话为什么从这里读，每一步对回教程的哪一章。
- 结尾回到序章的地图，一句话说现在图上每一块读者都见过了。
- 素材：调研笔记 `pi-research/ch14.md`（终章的调研）。每个说法都要核对。
- 验证：`make check` 的章节检查输出 `ok: 13 chapters`（终章没有代码，检查程序把它当作和序章一样的章节）。

### Task 11: 终章配图

插画 2 到 4 张，示意图 0 到 1 张。候选：章首（铁头站在地图前，四块虚线框外面还有路）；子 agent 是另一个铁头拿着一张单独的纸；崩溃后从书签处接着读。

---

## 收尾

### Task 12: 根 README、序章、站点地图和全景地图

**Files:**
- Modify: `README.md`、`chapters/00-map/README.md`、`site/map.json`、`site/` 下因为新章节而要改的测试、`docs/diagrams/ch00/` 和 `chapters/00-map/diagram/`（全景地图由脚本读 `site/map.json` 生成，重跑脚本即可）

- 根 README：章节目录第 11 至 13 章和终章带链接和一句话简介；「接真实模型」加 `AFZ_CONTEXT_WINDOW`、`AFZ_MAX_TOKENS`；术语表补上这一批的词（压缩、切分点、摘要、退避、溢出、技能、提示词模板）并标出第一次出现的章；「致谢与许可」不变。这是根 README 的定稿：读一遍全文，删掉还在描述「之后会写」的句子。
- 序章：表里第 11 至 13 章和终章改成链接。
- `site/map.json`：`compact`、`retry`、`skills`、`end` 填上章节；`planned` 清空；`summaries` 加上四章。站点测试里写死「下一个没写的章」的地方，改成没有未写章节时的期望（地图上所有块都是写好的或「只讲不写」的）。
- 重跑全景地图的脚本，确认第 11 至 13 章变成实心。
- 验证：`make check` 输出 `ok: 13 chapters` 和站点测试通过；`make site` 后本地起服务，第 11 至 13 章和终章的页面、图片都返回 200，首页地图上的块状态正确。

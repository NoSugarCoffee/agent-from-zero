# agent-from-zero 第一批实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 建好教程项目的骨架和检查程序，写完序章和第 1 至 5 章，做完后有一个用 Go 手写、能跑的 agent。

**Architecture:** 每章是 `chapters/NN-名字/` 下的一个独立 Go 模块，是到这一章为止全部代码的完整快照。模型层在 `ai` 包，JSON Schema 校验在 `schema` 包，工具和循环在 `agent` 包，内置工具在 `tools` 包。根目录的 `checks/` 是另一个 Go 模块，遍历所有章节做检查和测试。

**Tech Stack:** Go 1.23 以上，只用标准库。`go test -race`、`gofmt`、`go vet`、`make`。

**Spec:** `docs/superpowers/specs/2026-11-28-agent-from-zero-design.md`。本计划覆盖其第 10 节的第 1 批。第 2、3 批在第 1 批验收后各写一份计划，因为它们的接口建立在这一批定下的类型上。

## Global Constraints

- 所有路径相对仓库根目录。
- 每章的 `go.mod` 内容固定为两行：`module afz` 和 `go 1.23`。没有 `require`。根目录不放 `go.work`。
- 一个包一旦出现，后面各章不改名、不搬家。
- 新建第 N 章（N ≥ 2）的做法：`cp -R chapters/<上一章> chapters/<本章>`，删掉拷过来的 `README.md`、`diagram/` 和 `illustration/`，再做本章的改动。
- 中断正在进行的工作（模型请求、工具执行）一律通过 `context.Context`：它是函数的第一个参数，由调用方传入，不存进结构体字段或全局变量。
- 内容块和事件用带未导出方法的接口；消息接口只有导出方法 `Role()`。
- 模型调用和工具调用的失败是数据，不是 Go 的 `error`：模型失败是一条 `StopReason` 为 `error` 或 `aborted` 的助手消息，工具失败是一条 `IsError` 为真的工具结果。Go 的 `error` 只用于调用方用错了接口（例如运行中再次 `Prompt`）和配置缺失。
- 代码注释用英文，只解释原因。README 正文和 demo 的说明性输出用中文。
- `go run ./demo` 不读环境变量、不联网、输出逐字节确定（不打印时间、端口、临时目录的绝对路径）。
- 真实模型的环境变量：`AFZ_BASE_URL`（含 `/v1`）、`AFZ_API_KEY`、`AFZ_MODEL`。
- pi 的链接一律写成 `https://github.com/earendil-works/pi/blob/v1.7.0/<路径>#L<行>`。本地 pi 仓库的路径放在环境变量 `PI_REPO` 里，只读。
- 「对照 pi」里的每个说法都要打开 `v1.7.0` 的源码核对：`git -C "$PI_REPO" show v1.7.0:<路径>`。
- 提交信息用 Conventional Commits。只在本地提交，不推送。
- 提交前的验证分两种。代码任务（3、5、7、9、11）结束时章节还没有 README，`make check` 会报缺 README，所以只要求 `make test` 通过，并在章节目录里确认 `gofmt -l .` 没有输出、`go vet ./...` 通过。其余任务要求 `make check` 和 `make test` 都通过。

**章节 README 规范**（任务 4、6、8、10、12 都按它写）：

- 顺序和十二条写法照设计文档第 7 节。写之前读 `docs/research/2026-11-29-tutorial-writing-styles.md` 的第 3 到 7 节，并以 `chapters/01-messages/README.md` 为样板。
- 各任务「本章要讲清的内容」里列的问题、例子、做法是素材，不是标题。问题要变成读者能在终端里跑出来的试验。
- 每一段贴出来的输出都是真实运行得到的：在章节的临时副本里改代码、运行、原样粘贴，不在仓库里改。
- 引用的代码片段必须和源文件一致。
- 有一个 info string 为 `demo` 的代码块，内容是 `go run ./demo` 的完整标准输出，由 `make check` 核对。
- 最后一节有一个 info string 为 `changes` 的代码块，每行是 `A 路径`、`M 路径` 或 `D 路径`，相对章节目录，不列 `README.md`、`diagram/` 和 `illustration/`。
- 配图分两种，都按铁头配图 skill 画，铁头每张都出场，强调只用她头绳的红色。
  - 插画 4 到 8 张，样板是 `chapters/01-messages/illustration/`。先列出每张图放在哪一节、画面是什么、图里写哪几处字，再出图。图里的字不超过五处，逐字取自代码或真实输出。每张图打开看过，按 skill 的检查清单逐条过，没过的条目写进报告。发给出图模型的只有画面内容和定妆图。
  - 示意图 1 到 3 张，只放在读者要逐行对照的地方，按 skill 的 `references/diagram.md` 画：每张一个脚本，放在 `docs/diagrams/<章号>/`，输出到章节的 `diagram/`，样板是 `docs/diagrams/ch01/`。每张用 `qlmanage -t -s 2000 -o <临时目录> <文件>` 渲染出来看过，没有重叠和溢出。
- 「对照 pi」每个说法带一个 pi 链接。做法只讲两样：这一章自己的，和 pi 的。pi 里有几种就讲几种；pi 源码里看不到的方案不介绍。pi 做了取舍的地方写成「pi 选择了 X，理由是 Y」，理由要能在 pi 的源码或文档里找到。
- 写给没看过设计文档和这份计划的读者，只描述现在的代码，不写「之前」「改为」「新增了」这类相对于别的版本的说法（文件清单除外）。
- 写完报告自查数字：第一条运行命令的行号和全文行数；运行次数；「本章」「我们」「你」和问号各出现几次；代码块行数的中位数和最大值。

## Review Focus

设计文档没有写、测试也容易漏、但读者很可能碰到的五种情况。每条的测试已经加到对应任务里。

1. **消费方提前跳出流。** `for range` 里 `break` 之后，生产方必须停下并释放 HTTP 连接，不能 panic，也不能留下 goroutine。（任务 3、5）
2. **SSE 的非理想输入。** 工具参数的 JSON 在分片中间断开；中文字符的字节被拆到两次读取里；`data:` 后面没有空格；`: keep-alive` 注释行；CRLF 换行；流没有 `[DONE]` 也没有结束原因就断了。最后一种必须得到一条出错消息，不能当成正常结束。（任务 5）
3. **模型给的工具参数不是合法 JSON，或者是空字符串。** 空字符串按 `{}` 处理；不合法的 JSON 变成一条出错的工具结果，不能 panic。（任务 5、7）
4. **工具 panic。** 工具是别人写的代码，在 goroutine 里 panic 会杀掉整个进程。必须恢复成一条出错的工具结果。（任务 7、9）
5. **事件回调里反过来调用 Agent。** 监听器在回调里调用 `Steer`、`Abort`、`Messages` 或取消订阅，不能死锁。（任务 11）

---

### Task 1: 仓库骨架与逐章检查

**Files:**
- Create: `.gitignore`、`LICENSE`、`Makefile`
- Create: `checks/go.mod`、`checks/main.go`、`checks/chapter.go`、`checks/gochecks.go`
- Test: `checks/chapter_test.go`、`checks/gochecks_test.go`

**Interfaces:**
- Produces（`checks` 模块，包名 `main`，模块名 `afz-checks`，`go 1.23`）：

```go
// Chapter is one directory under chapters/. HasCode means it contains a go.mod.
type Chapter struct {
	Name    string // "01-messages"
	Dir     string // absolute path
	HasCode bool
}

// FindChapters lists chapters/NN-* under root, sorted by name.
func FindChapters(root string) ([]Chapter, error)

// CheckGoMod reports a problem unless go.mod is exactly "module afz\n\ngo 1.23\n".
func CheckGoMod(ch Chapter) []string

// CheckGofmt reports every file `gofmt -l .` lists.
func CheckGofmt(ch Chapter) []string

// CheckVet reports the output of a failing `go vet ./...`.
func CheckVet(ch Chapter) []string

// RunTests runs `go test -race ./...` in the chapter and reports its output on failure.
func RunTests(ch Chapter) []string
```

- `main.go`：`go run . check --root ..` 对每个 `HasCode` 的章节跑前三项检查；`go run . test --root ..` 对每个跑 `RunTests`。每个问题打印成一行 `<章节名>: <问题>`，有问题时退出码 1，没有时打印 `ok: N chapters`。
- `Makefile`：`check` 目标执行 `cd checks && go test ./... && go run . check --root ..`；`test` 目标执行 `cd checks && go run . test --root ..`。
- `LICENSE`：MIT，版权行 `Copyright (c) 2026 agent-from-zero contributors`。
- `.gitignore`：`.env`、`*.test`、`.DS_Store`。

- [ ] **Step 1: `git init`**，默认分支 `main`。把已有的 `docs/` 一起纳入。

- [ ] **Step 2: 写失败的测试。** 每个测试用 `t.TempDir()` 搭一个假的项目根。

```go
func TestFindChaptersSortsAndDetectsCode(t *testing.T)
// 目录 chapters/02-b（有 go.mod）、chapters/00-map（只有 README.md）、chapters/01-a（有 go.mod）、chapters/notes（不匹配 NN-）
// 断言：返回 3 个，Name 依次是 00-map、01-a、02-b；HasCode 依次是 false、true、true。

func TestCheckGoModRejectsDependencies(t *testing.T)
// go.mod 为 "module afz\n\ngo 1.23\n" 时没有问题。
// 加一行 "require example.com/x v1.0.0" 后有一个问题，文字包含 "go.mod"。
// 模块名是 "module other" 时有一个问题。

func TestCheckGofmtListsUnformattedFiles(t *testing.T)
// 写一个缩进用空格的 a.go。断言问题里包含 "a.go"。格式正确的文件没有问题。

func TestCheckVetAndRunTestsReportFailures(t *testing.T)
// 一个章节里有 `fmt.Printf("%d", "x")`：CheckVet 有问题。
// 一个章节里有必然失败的测试：RunTests 有问题，文字包含测试名。
```

- [ ] **Step 3: 运行，确认失败。** `cd checks && go test ./...`，预期编译失败，提示 `FindChapters` 未定义。

- [ ] **Step 4: 实现上面的五个函数和 `main.go`。** 子进程用 `os/exec`，`cmd.Dir` 设为章节目录。

- [ ] **Step 5: 运行，确认通过。** `cd checks && go test ./...` 通过。`make check` 打印 `ok: 0 chapters`。

- [ ] **Step 6: 提交。**

```bash
git add .gitignore LICENSE Makefile checks docs
git commit -m "chore: add repo skeleton and per-chapter checks"
```

---

### Task 2: 由 README 驱动的三项检查

**Files:**
- Create: `checks/manifest.go`、`checks/demo.go`、`checks/pirefs.go`
- Modify: `checks/main.go`
- Test: `checks/manifest_test.go`、`checks/demo_test.go`、`checks/pirefs_test.go`

**Interfaces:**
- Consumes: 任务 1 的 `Chapter`、`FindChapters`。
- Produces:

```go
// Change is one line of a chapter README's ```changes block.
type Change struct {
	Op   byte   // 'A', 'M' or 'D'
	Path string // relative to the chapter directory, slash-separated
}

// ParseManifest reads the ```changes block. A README without one is an error.
func ParseManifest(readme []byte) ([]Change, error)

// CheckSnapshot compares a chapter with the one before it.
func CheckSnapshot(prevDir, curDir string, changes []Change) []string

// ParseDemoBlock returns the content of the ```demo block.
func ParseDemoBlock(readme []byte) (output string, found bool)

// CheckDemoOutput runs `go run ./demo` in the chapter and compares stdout with the block.
func CheckDemoOutput(ch Chapter) []string

const (
	PinnedPiTag    = "v1.7.0"
	PinnedPiCommit = "fb0fe823539f6d04850f6e34748c01f01f212e1f" // what the tag must resolve to
)

// PiRef is one link into the pi repository found in a Markdown file.
type PiRef struct {
	Ref     string // the path segment after /blob/
	Path    string
	Line    int // 0 when the link has no #L anchor
	EndLine int // 0 when the link has no -L part
}

func FindPiRefs(markdown []byte) []PiRef

// CheckPiRefs reports refs whose Ref is not PinnedPiTag. When piRepo is not empty it also
// reports a tag that does not resolve to PinnedPiCommit, and refs whose file is missing
// at that tag or whose line is past its end.
func CheckPiRefs(refs []PiRef, piRepo string) []string
```

- `CheckSnapshot` 的规则。比较范围是两个目录里除 `README.md` 之外的全部文件。
  - 本章有、清单里没有的文件：上一章必须有同名文件且逐字节相同，否则报 `<路径>: differs from previous chapter but is not listed`。
  - `A`：上一章不能有，本章必须有。
  - `M`：两章都有且内容不同。
  - `D`：上一章有，本章没有。
  - 上一章有、本章没有、清单里也没有 `D` 的文件：报 `<路径>: removed but not listed`。
- 第一个带代码的章节没有上一章，不做快照检查，但清单里必须每个文件都是 `A`。
- 带代码的章节没有 `README.md` 时报 `README.md is missing`，不再做清单和 demo 输出检查。
- `FindPiRefs` 匹配 `https://github.com/earendil-works/pi/blob/<引用>/<路径>`，可带 `#L<n>` 或 `#L<n>-L<m>`。`<引用>` 取到下一个 `/` 为止，所以 `blob/main/...` 和写成提交号的链接也会被找到，并报为 `link does not point at v1.7.0`。
- `main.go` 的 `check` 追加：每个带代码的章节做清单与快照检查、demo 输出检查；扫描根目录和 `chapters/` 下所有 `.md` 做 pi 引用检查。pi 仓库路径来自环境变量 `PI_REPO`；为空时打印一行 `skip: PI_REPO is not set, pi links were only checked to point at v1.7.0`。`docs/` 不扫描。
- `Makefile` 的 `check` 目标不变。

- [ ] **Step 1: 写失败的测试。**

```go
func TestParseManifest(t *testing.T)
// README 含 "## 8. 本章改动的文件\n\n```changes\nA ai/openai.go\nM demo/main.go\nD old.go\n```"
// 断言得到三项，Op 和 Path 一一对应。
// 没有 changes 块：返回 error。行首不是 A/M/D：返回 error，文字包含那一行。

func TestCheckSnapshot(t *testing.T)
// 表驱动，每项搭两个临时目录：
// 未列出且相同 → 无问题
// 未列出但内容不同 → "differs from previous chapter but is not listed"
// 列为 M 但内容相同 → 有问题
// 列为 A 但上一章已有 → 有问题
// 上一章有、本章没有、未列 D → "removed but not listed"
// 列为 D 且确实删除 → 无问题
// README.md 两章不同 → 无问题

func TestParseDemoBlock(t *testing.T)
// "```demo\nline 1\nline 2\n```" → "line 1\nline 2\n", true。没有该块 → "", false。

func TestCheckDemoOutput(t *testing.T)
// 章节的 demo/main.go 打印 "hello\n"：README 块为 "hello" 时无问题；为 "bye" 时有问题，文字同时包含期望值和实际值。

func TestFindPiRefs(t *testing.T)
// ".../blob/356d…c39f/packages/agent/src/agent-loop.ts#L172" → Line 172, EndLine 0
// "...#L390-L479" → Line 390, EndLine 479
// 不带锚点 → Line 0
// ".../blob/main/README.md" → Ref "main"

func TestCheckPiRefs(t *testing.T)
// 用 git 在临时目录建一个仓库，提交一个 3 行的文件，打标签 v9.9.9，取其提交号；
// 测试里把标签名和期望的提交号作为参数传入内部函数。
// Ref 不是该标签 → 有问题。文件不存在 → 有问题。行号 4 → 有问题。行号 3 → 无问题。
// 期望的提交号和标签实际指向的不同 → 有问题，文字同时包含两个提交号。
// piRepo 为空 → 只查 Ref。
```

- [ ] **Step 2: 运行，确认失败。** `cd checks && go test ./...`，预期编译失败。

- [ ] **Step 3: 实现。** 文件存在性用 `git -C <repo> cat-file -e <commit>:<path>`，行数用 `git show <commit>:<path>` 的输出数换行。为了可测，`CheckPiRefs` 内部调用 `checkPiRefsAt(refs, piRepo, commit string)`。

- [ ] **Step 4: 运行，确认通过。** `make check` 仍打印 `ok: 0 chapters`。

- [ ] **Step 5: 提交。**

```bash
git add checks
git commit -m "feat(checks): verify snapshots, demo output and pi links from chapter READMEs"
```

---

### Task 3: 第 1 章代码：消息、流式事件与假模型

**Files:**
- Create: `chapters/01-messages/go.mod`
- Create: `chapters/01-messages/ai/message.go`、`ai/event.go`、`ai/stream.go`、`ai/faux.go`
- Create: `chapters/01-messages/demo/main.go`
- Test: `chapters/01-messages/ai/stream_test.go`、`ai/faux_test.go`

**Interfaces:**
- Produces（包 `ai`）：

```go
// message.go
type Role string

const (
	RoleUser       Role = "user"
	RoleAssistant  Role = "assistant"
	RoleToolResult Role = "toolResult"
)

// Message is one entry of a conversation. Packages above this one add their own roles.
type Message interface{ Role() Role }

type UserMessage struct{ Text string }

type AssistantMessage struct {
	Content      []AssistantContent
	StopReason   StopReason
	ErrorMessage string // set when StopReason is error or aborted
	Usage        Usage
}

type ToolResultMessage struct {
	ToolCallID string
	ToolName   string
	Text       string
	IsError    bool
}

// AssistantContent is TextContent or ToolCall.
type AssistantContent interface{ isAssistantContent() }

type TextContent struct{ Text string }

type ToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage // as the model sent it; not yet validated
}

type StopReason string

const (
	StopReasonStop    StopReason = "stop"
	StopReasonToolUse StopReason = "toolUse"
	StopReasonLength  StopReason = "length"
	StopReasonError   StopReason = "error"
	StopReasonAborted StopReason = "aborted"
)

type Usage struct{ Input, Output int } // tokens

// EstimateTokens is the rune count divided by four, rounded up.
func EstimateTokens(text string) int

type ToolDeclaration struct {
	Name        string
	Description string
	Parameters  json.RawMessage // JSON Schema
}

// Context is everything one model request carries.
type Context struct {
	SystemPrompt string
	Messages     []Message
	Tools        []ToolDeclaration
}

// Text returns the concatenated TextContent of the message.
func (m AssistantMessage) Text() string

// ToolCalls returns the ToolCall blocks of the message, in order.
func (m AssistantMessage) ToolCalls() []ToolCall
```

```go
// event.go: AssistantEvent is one of the seven types below.
type AssistantEvent interface{ isAssistantEvent() }

type EventStart struct{ Partial AssistantMessage }
type EventTextDelta struct {
	ContentIndex int
	Delta        string
	Partial      AssistantMessage
}
type EventToolCallStart struct {
	ContentIndex int
	Partial      AssistantMessage
}
type EventToolCallDelta struct {
	ContentIndex int
	Delta        string // a fragment of the arguments JSON
	Partial      AssistantMessage
}
type EventToolCallEnd struct {
	ContentIndex int
	ToolCall     ToolCall
	Partial      AssistantMessage
}
type EventDone struct{ Message AssistantMessage }
type EventError struct{ Message AssistantMessage } // StopReason is error or aborted
```

```go
// stream.go
// StreamFunc calls a model. The sequence always ends with exactly one EventDone or EventError.
type StreamFunc func(ctx context.Context, req Context) iter.Seq[AssistantEvent]

// Collect drains a stream and returns its final message.
// It returns an error when the stream ends without EventDone or EventError.
func Collect(events iter.Seq[AssistantEvent]) (AssistantMessage, error)
```

```go
// faux.go
// Faux replays scripted assistant messages, one per call.
type Faux struct {
	ChunkRunes int // runes per delta; NewFaux sets 4
	// unexported: responses, recorded calls, a mutex
}

func NewFaux(responses ...AssistantMessage) *Faux

// FauxMessage builds a scripted response. StopReason is toolUse when content has a ToolCall, else stop.
func FauxMessage(content ...AssistantContent) AssistantMessage

// Stream is a StreamFunc.
func (f *Faux) Stream(ctx context.Context, req Context) iter.Seq[AssistantEvent]

// Calls returns the requests received so far.
func (f *Faux) Calls() []Context
```

- `Faux.Stream` 的行为：
  - 脚本里 `StopReason` 为 `error` 或 `aborted` 的响应：只产出一个 `EventError`。
  - 其余响应：`EventStart`；每个文本块按 `ChunkRunes` 切成若干 `EventTextDelta`；每个工具调用产出 `EventToolCallStart`、把参数 JSON 按 `ChunkRunes` 切成的若干 `EventToolCallDelta`、`EventToolCallEnd`；最后 `EventDone`。
  - 每次产出事件之前检查 `ctx`，这个检查排在其他一切之前，包括下面的「脚本用完」。已取消时产出 `EventError`，其 `Message` 是到此为止的内容，`StopReason` 为 `aborted`，`ErrorMessage` 为 `Request aborted`，然后结束。被取消的调用不消耗脚本。
  - 调用次数超过脚本长度：产出一个 `EventError`，`StopReason` 为 `error`，`ErrorMessage` 为 `faux: no scripted response left (call N)`，N 从 1 数。
  - 用量：`Output` 是全部文本和参数的 `EstimateTokens` 之和；`Input` 是请求里系统提示词和每条消息文本的 `EstimateTokens` 之和。
  - 每个事件的 `Partial` 是独立副本：`Content` 切片不和后续事件共用底层数组。

- [ ] **Step 1: 建目录和 `go.mod`，写失败的测试。**

```go
func TestEstimateTokens(t *testing.T)
// "" → 0；"abcd" → 1；"abcde" → 2；"你好世界啊" → 2

func TestCollect(t *testing.T)
// 流以 EventDone 结束：返回那条消息，error 为 nil。
// 流以 EventError 结束：返回那条消息，error 为 nil。
// 流里没有终止事件：error 不为 nil。

func TestFauxStreamsTextAsDeltas(t *testing.T)
// f := NewFaux(FauxMessage(TextContent{Text: "你好，世界"})); f.ChunkRunes = 2
// 事件类型依次为 EventStart、EventTextDelta×3、EventDone。
// 三个 Delta 是 "你好"、"，世"、"界"，ContentIndex 都是 0。
// EventDone.Message.StopReason == StopReasonStop，Text() == "你好，世界"。

func TestFauxStreamsToolCall(t *testing.T)
// 响应为 TextContent{"我来读"} 和 ToolCall{ID: "call_1", Name: "read", Arguments: `{"path":"a.txt"}`}
// 出现 EventToolCallStart，ContentIndex 为 1。
// 全部 EventToolCallDelta 的 Delta 连起来等于 `{"path":"a.txt"}`。
// EventToolCallEnd.ToolCall 的三个字段和脚本相同。
// EventDone.Message.StopReason == StopReasonToolUse。

func TestFauxPartialsAreSnapshots(t *testing.T)
// 收集全部事件后，第一个 EventTextDelta 的 Partial.Text() 仍是第一个分片的内容。

func TestFauxOneResponsePerCallThenError(t *testing.T)
// 两条脚本，调用三次。第三次只有一个 EventError，
// StopReason == StopReasonError，ErrorMessage == "faux: no scripted response left (call 3)"。

func TestFauxScriptedErrorResponse(t *testing.T)
// 脚本为 AssistantMessage{StopReason: StopReasonError, ErrorMessage: "boom"}：只产出一个 EventError，ErrorMessage == "boom"。

func TestFauxAbortKeepsPartialContent(t *testing.T)
// ChunkRunes = 2，文本 "你好，世界"。在收到第一个 EventTextDelta 后取消 ctx。
// 下一个事件是 EventError，StopReason == StopReasonAborted，ErrorMessage == "Request aborted"，Message.Text() == "你好"。之后没有事件。

func TestFauxEarlyBreakDoesNotPanic(t *testing.T) // Review Focus 1
// 在第一个事件处 break。不 panic；随后对同一个 Faux 的下一次调用正常回放第二条脚本。

func TestFauxRecordsCallsAndUsage(t *testing.T)
// 请求带 SystemPrompt "abcd" 和 UserMessage{"abcdefgh"}，脚本文本 "abcdefghijkl"。
// Calls() 长度 1，Messages[0] 等于发出的那条。Usage == Usage{Input: 3, Output: 3}。
```

- [ ] **Step 2: 运行，确认失败。** `cd chapters/01-messages && go test ./...`，预期编译失败。

- [ ] **Step 3: 实现 `message.go`、`event.go`、`stream.go`、`faux.go`。** `Faux.Stream` 返回的函数里，`yield` 返回 `false` 时立即 `return`。

- [ ] **Step 4: 运行，确认通过。** `go test -race ./...` 通过。

- [ ] **Step 5: 写 `demo/main.go`。** 用一条包含中文文本的脚本调用 `Faux.Stream`，每个事件打印一行（事件名加关键字段），最后打印结束原因和用量。输出确定。运行 `go run ./demo` 确认。

- [ ] **Step 6: 提交。**

```bash
git add chapters/01-messages
git commit -m "feat(ch01): add message types, stream events and the faux model"
```

---

### Task 4: 第 1 章 README

**Files:**
- Create: `chapters/01-messages/README.md`

**Interfaces:**
- Consumes: 任务 3 的代码和 demo 输出；任务 2 的 `demo` 块和 `changes` 块格式。

- [ ] **Step 1: 读 pi 的对应源码**（`v1.7.0`）：`packages/ai/src/types.ts`、`packages/ai/src/providers/faux.ts`、`packages/agent/src/agent-loop.ts` 的 `streamAssistantResponse` 和 `declareToolChanges`。

- [ ] **Step 2: 按「章节 README 规范」写 README。** 本章要讲清的内容：
  - 问题：没有统一的消息和事件类型，循环就得认识每家厂商的格式；没有假模型，agent 的测试既花钱又不可重复。
  - 例子：同一句回答，以「一次性返回」和「分片到达」两种方式看是什么样。
  - 做法里要解释的 Go 写法：带未导出方法的接口加类型分支；消息接口为什么用导出的 `Role()`；迭代器函数 `iter.Seq`，以及为什么不用 channel（没有 goroutine 和关闭时机要管，消费方 `break` 就能让生产方停下）；为什么失败是流里的一个事件而不是 `error`。
  - 对照 pi 要核对并写出的点：pi 的三种消息角色和四种内容块（多了思考和图片）；pi 的事件种类（多了 `text_start`、`text_end` 和思考事件）；pi 同样把失败放在流里（`stopReason` 为 `error` 或 `aborted`）；faux provider 怎样按脚本回放；pi 把系统提示词和工具增减记成对话里的系统消息。

- [ ] **Step 3: 核对。** `PI_REPO=<pi 仓库的路径> make check` 通过，输出里有 `ok: 1 chapters`。`make test` 通过。

- [ ] **Step 4: 通读一遍。** 作为没看过设计文档的读者从头读到尾，删掉只描述历史的句子。

- [ ] **Step 5: 提交。**

```bash
git add chapters/01-messages/README.md
git commit -m "docs(ch01): explain messages, stream events and the faux model"
```

---

### Task 5: 第 2 章代码：接一个真实模型

**Files:**
- Create: `chapters/02-real-model/`（从 `01-messages` 拷贝）
- Create: `ai/sse.go`、`ai/openai.go`、`replay/replay.go`、`replay/text.sse`、`replay/toolcall.sse`
- Modify: `demo/main.go`
- Test: `ai/sse_test.go`、`ai/openai_test.go`、`replay/replay_test.go`

**Interfaces:**
- Consumes: 任务 3 的 `ai` 包。
- Produces:

```go
// ai/openai.go
type OpenAIConfig struct {
	BaseURL    string       // includes /v1
	APIKey     string
	Model      string
	HTTPClient *http.Client // nil means http.DefaultClient
}

// OpenAIConfigFromEnv reads AFZ_BASE_URL, AFZ_API_KEY and AFZ_MODEL through getenv.
// The error names every missing variable and shows an example export line for each.
func OpenAIConfigFromEnv(getenv func(string) string) (OpenAIConfig, error)

// NewOpenAI returns a StreamFunc for an OpenAI-compatible Chat Completions endpoint.
func NewOpenAI(cfg OpenAIConfig) StreamFunc
```

```go
// ai/sse.go (unexported)
// readSSE yields the payload of each "data:" line. It stops after "[DONE]" or at EOF.
func readSSE(r io.Reader) iter.Seq2[string, error]
```

```go
// replay/replay.go (package replay; imports only the standard library)
//go:embed text.sse
var TextReply []byte
//go:embed toolcall.sse
var ToolCallReply []byte

// Serve starts an HTTP server on 127.0.0.1 that answers each POST /chat/completions
// with the next fixture, as text/event-stream. After the last fixture it answers 500.
func Serve(fixtures ...[]byte) (baseURL string, stop func())
```

- 请求：`POST {BaseURL}/chat/completions`，头 `Authorization: Bearer <APIKey>` 和 `Content-Type: application/json`。请求体字段：`model`、`stream: true`、`stream_options: {"include_usage": true}`、`messages`、`tools`（没有工具时省略）。
- 消息映射：
  - `SystemPrompt` 非空时是第一条 `{"role":"system","content":…}`。
  - `UserMessage` → `{"role":"user","content":…}`。
  - `AssistantMessage` → `{"role":"assistant","content":<全部文本，没有则为 null>,"tool_calls":[{"id":…,"type":"function","function":{"name":…,"arguments":<参数的字符串形式>}}]}`，没有工具调用时省略 `tool_calls`。
  - `ToolResultMessage` → `{"role":"tool","tool_call_id":…,"content":…}`。
  - 工具声明 → `{"type":"function","function":{"name":…,"description":…,"parameters":…}}`。
- 响应分片：`choices[0].delta.content` 是文本增量；`choices[0].delta.tool_calls[i]` 带 `index`，第一次出现时有 `id` 和 `function.name`，之后的 `function.arguments` 是参数字符串的片段；`choices[0].finish_reason`；`usage.prompt_tokens` 和 `usage.completion_tokens` 在最后一个分片里，该分片的 `choices` 可以为空。
- 事件规则：
  - 收到第一个分片时产出 `EventStart`。
  - 一个工具调用在下一个 `index` 出现或收到结束原因时结束，产出 `EventToolCallEnd`。
  - 参数字符串为空时 `ToolCall.Arguments` 是 `{}`；其余情况原样保留，即使不是合法 JSON。
  - 结束原因映射：`stop` → `stop`，`tool_calls` → `toolUse`，`length` → `length`。其他值产出 `EventError`，`ErrorMessage` 为 `openai: unexpected finish_reason "<值>"`。
  - 状态码不是 2xx：只产出一个 `EventError`，`ErrorMessage` 为 `openai: HTTP <状态码>: <响应体前 500 字节>`。
  - 流在收到结束原因之前断开：产出 `EventError`，保留已有内容，`ErrorMessage` 为 `openai: stream ended before the model finished`。
  - `ctx` 取消：产出 `EventError`，`StopReason` 为 `aborted`，`ErrorMessage` 为 `Request aborted`，保留已有内容。
  - 消费方提前跳出时关闭响应体。
- 素材：`text.sse` 是一段文本回答，带用量分片（`prompt_tokens` 12，`completion_tokens` 9）和 `[DONE]`。`toolcall.sse` 是一次对 `read` 的调用，`id` 为 `call_abc`，参数 `{"path":"package.json"}` 至少分成三片，结束原因 `tool_calls`。两个文件都按 OpenAI 公开文档的流式格式手工构造。

- [ ] **Step 1: 拷贝上一章，删 README，写失败的测试。**

```go
// sse_test.go
func TestReadSSE(t *testing.T) // Review Focus 2
// 表驱动，输入经 iotest.OneByteReader 读入：
// "data: a\n\ndata: b\n\ndata: [DONE]\n\ndata: c\n\n" → ["a", "b"]
// "data:a\r\n\r\n" → ["a"]（没有空格，CRLF）
// ": keep-alive\n\ndata: a\n\n" → ["a"]
// "event: x\ndata: 你好\n\n" → ["你好"]
// "data: a\n\n"（没有 [DONE]）→ ["a"]，没有 error

// openai_test.go：每个测试用 httptest.NewServer，或 replay.Serve
func TestOpenAIRequestShape(t *testing.T)
// 请求含 SystemPrompt、一条 UserMessage、一条带工具调用的 AssistantMessage、一条 ToolResultMessage、一个工具声明。
// 断言：方法 POST，路径 /chat/completions，Authorization 为 "Bearer k"。
// 请求体解码后：model 等于配置值，stream 为 true，stream_options.include_usage 为 true；
// messages 的 role 依次为 system、user、assistant、tool；
// messages[2].tool_calls[0].function.arguments 是字符串 `{"path":"a.txt"}`；
// messages[3].tool_call_id 等于调用的 ID；tools[0].function.name 等于声明的名字。

func TestOpenAITextReply(t *testing.T)
// replay.TextReply：事件为 EventStart、若干 EventTextDelta、EventDone。
// StopReason == StopReasonStop，Usage == Usage{Input: 12, Output: 9}，Text() 等于素材里各片内容相连。

func TestOpenAIToolCallReply(t *testing.T)
// replay.ToolCallReply：EventToolCallEnd.ToolCall == ToolCall{ID: "call_abc", Name: "read", Arguments: `{"path":"package.json"}`}。
// StopReason == StopReasonToolUse。

func TestOpenAITwoToolCalls(t *testing.T)
// 内联素材，index 0 和 1 各一个调用：两个 EventToolCallEnd，顺序和 index 一致，ContentIndex 为 0 和 1。

func TestOpenAIEmptyAndInvalidArguments(t *testing.T) // Review Focus 3
// 参数片段全为空：Arguments == `{}`。
// 参数拼出来是 `{"path":`：Arguments 原样保留，流以 EventDone 结束，不 panic。

func TestOpenAILengthStop(t *testing.T)
// finish_reason "length" → StopReasonLength。

func TestOpenAIHTTPError(t *testing.T)
// 服务器回 429 和 `{"error":{"message":"rate limited"}}`：只有一个 EventError，
// StopReason == StopReasonError，ErrorMessage 包含 "HTTP 429" 和 "rate limited"。

func TestOpenAIStreamCutShort(t *testing.T) // Review Focus 2
// 服务器发两个文本分片后关闭连接：最后一个事件是 EventError，
// ErrorMessage == "openai: stream ended before the model finished"，Message.Text() 是已收到的文本。

func TestOpenAIAbort(t *testing.T)
// 服务器发一个分片后阻塞。收到第一个 EventTextDelta 后取消 ctx：
// 下一个事件是 EventError，StopReason == StopReasonAborted。

func TestOpenAIEarlyBreakClosesConnection(t *testing.T) // Review Focus 1
// 服务器发一个分片后阻塞，并在 r.Context().Done() 时关闭一个 channel。
// 消费方在第一个事件处 break。断言该 channel 在 2 秒内关闭。

func TestOpenAIConfigFromEnv(t *testing.T)
// 三个变量都给：字段一一对应。
// 都不给：error 的文字同时包含 "AFZ_BASE_URL"、"AFZ_API_KEY"、"AFZ_MODEL"。

// replay_test.go
func TestServeAnswersFixturesInOrder(t *testing.T)
// 两份素材：第一次 POST 得到第一份，第二次得到第二份，第三次状态码 500。Content-Type 为 text/event-stream。
```

- [ ] **Step 2: 运行，确认失败。** `cd chapters/02-real-model && go test ./...`，预期编译失败。

- [ ] **Step 3: 实现 `replay`、`sse.go`、`openai.go`。** `readSSE` 用 `bufio.Reader.ReadString('\n')`，不用 `bufio.Scanner`，因为一行可以超过 Scanner 的默认上限。

- [ ] **Step 4: 运行，确认通过。** `go test -race ./...` 通过。

- [ ] **Step 5: 改写 `demo/main.go`。**
  - 默认：`replay.Serve(replay.TextReply, replay.ToolCallReply)`，用 `NewOpenAI` 发两次请求，按第 1 章 demo 的格式打印两段事件。不打印服务器地址。
  - `--real`：`OpenAIConfigFromEnv(os.Getenv)`，出错时把错误打到标准错误并以退出码 1 结束；成功时发一条 `用一句话介绍你自己`，流式打印文本。
  - 运行 `go run ./demo` 两次，确认输出相同。

- [ ] **Step 6: 提交。**

```bash
git add chapters/02-real-model
git commit -m "feat(ch02): add an OpenAI-compatible streaming model and a replay server"
```

---

### Task 6: 第 2 章 README

**Files:**
- Create: `chapters/02-real-model/README.md`

- [ ] **Step 1: 读 pi 的对应源码**：`packages/ai/src/types.ts` 的 `KnownApi` 和 `KnownProvider`、`packages/ai/src/api/openai-completions.ts`（工具调用增量的拼接、结束原因的映射）、`packages/ai/src/api/anthropic-messages.ts` 的 `stream`（第 694 行起）、`packages/ai/src/env-api-keys.ts`、`packages/ai/src/providers/` 的文件列表。

- [ ] **Step 2: 按规范写 README。** 本章要讲清的内容：
  - 问题：真实接口的回答是分片到达的，一个工具调用的参数会被切成几段不完整的 JSON。
  - 为什么选 OpenAI Chat Completions：一句话，指向「对照 pi」里的数字。
  - 例子：贴 `toolcall.sse` 的几行，逐行说明每个分片带来了什么。
  - 做法：SSE 的行格式；怎样按 `index` 累积工具调用；结束原因的映射；为什么流断开必须算出错；`context` 怎样取消一个进行中的 HTTP 请求；消费方 `break` 时响应体怎样被关闭。
  - 必须写明：素材是按 OpenAI 公开文档构造的，不是从真实接口录制的；`--real` 入口没有实测过；不支持要求回传思考内容的推理模型，建议选普通对话模型；有的接口不返回用量。
  - `--real` 的用法：三个环境变量各自的含义和一个示例。
  - 对照 pi 要核对并写出的点：
    - pi 区分接口和 provider。`KnownApi` 有几种对话接口，`KnownProvider` 有多少个 provider，`packages/ai/src/providers/` 下有多少个文件引用了 `openai-completions`。三个数字从 `v1.7.0` 的源码数出来，并写明数法。
    - 一张两行的对比表：OpenAI Chat Completions 和 Anthropic Messages，列是「系统提示词放在哪」「工具调用怎么表示和分片」「工具结果怎么送回」。每一格对着 `openai-completions.ts` 和 `anthropic-messages.ts` 核对。其余接口只列 `KnownApi` 里的名字。
    - pi 的 OpenAI 实现怎样处理工具调用增量。
    - 同一种接口下各家差异为什么让 provider 这一层变大。
    - pi 从哪些环境变量取密钥。

- [ ] **Step 3: 核对。** `PI_REPO=… make check` 输出 `ok: 2 chapters`。`make test` 通过。

- [ ] **Step 4: 通读，删掉只描述历史的句子。**

- [ ] **Step 5: 提交。**

```bash
git add chapters/02-real-model/README.md
git commit -m "docs(ch02): explain streaming from an OpenAI-compatible endpoint"
```

---

### Task 7: 第 3 章代码：工具的定义、校验、执行

**Files:**
- Create: `chapters/03-tools/`（从 `02-real-model` 拷贝）
- Create: `schema/schema.go`、`agent/tool.go`、`tools/read.go`
- Modify: `demo/main.go`
- Test: `schema/schema_test.go`、`agent/tool_test.go`、`tools/read_test.go`

**Interfaces:**
- Consumes: `ai.ToolCall`、`ai.ToolResultMessage`、`ai.ToolDeclaration`。
- Produces:

```go
// schema/schema.go
// Error is the first violation found.
type Error struct {
	Path    string // JSONPath-like: "$", "$.path", "$.tags[1]"
	Message string
}

func (e *Error) Error() string // "<Path>: <Message>"

// Validate checks value against a JSON Schema subset: type, properties, required, enum, items.
// Other keywords are ignored. It returns *Error for a violation.
func Validate(schema, value json.RawMessage) error
```

```go
// agent/tool.go
// Tool is something the model can call.
type Tool struct {
	Name        string
	Description string
	Parameters  json.RawMessage // JSON Schema for the arguments object
	Execute     func(ctx context.Context, args json.RawMessage) (string, error)
}

// NewTool builds a Tool whose arguments are decoded into A before run is called.
func NewTool[A any](name, description string, parameters json.RawMessage,
	run func(ctx context.Context, args A) (string, error)) Tool

// Declarations returns what the model is told about the tools.
func Declarations(tools []Tool) []ai.ToolDeclaration

// RunToolCall validates and executes one call. Every failure comes back as an error result.
func RunToolCall(ctx context.Context, tools []Tool, call ai.ToolCall) ai.ToolResultMessage
```

```go
// tools/read.go
// NewRead returns the read tool. Relative paths resolve against root.
func NewRead(root string) agent.Tool
```

- `schema.Validate` 支持的 `type`：`object`、`array`、`string`、`number`、`integer`、`boolean`、`null`。`integer` 要求数值没有小数部分。错误文字固定为：
  - `expected <类型>, got <实际类型>`
  - `missing required property "<名字>"`
  - `value is not one of the allowed values`
  - 值不是合法 JSON：`Path` 为 `$`，`Message` 为 `arguments are not valid JSON`
- `RunToolCall` 的结果总是带上调用的 `ToolCallID` 和 `ToolName`。各种情况的 `Text`：
  - `ctx` 已取消：`Operation aborted`，不调用 `Execute`。
  - 找不到工具：`Tool <名字> not found`。
  - 校验失败：`Invalid arguments for tool <名字>: <schema 错误>`。
  - `Execute` 返回 error：该 error 的文字。
  - `Execute` panic：`Tool <名字> panicked: <panic 值>`。
  - 以上 `IsError` 都为真。成功时 `Text` 是 `Execute` 的返回值，`IsError` 为假。
- `read` 工具：参数 `{"path": string}`，`path` 必填。描述 `Read the contents of a file.`。返回文件全文。文件不存在时返回的 error 文字包含该路径。

- [ ] **Step 1: 拷贝上一章，删 README，写失败的测试。**

```go
// schema_test.go
func TestValidate(t *testing.T)
// 表驱动。schema S = {"type":"object","properties":{"path":{"type":"string"},"limit":{"type":"integer"},
//   "mode":{"enum":["r","w"]},"tags":{"type":"array","items":{"type":"string"}},
//   "opts":{"type":"object","properties":{"deep":{"type":"boolean"}},"required":["deep"]}},"required":["path"]}
// {"path":"a"} → nil
// {} → `$: missing required property "path"`
// {"path":1} → `$.path: expected string, got number`
// {"path":"a","limit":1.5} → `$.limit: expected integer, got number`
// {"path":"a","limit":2} → nil
// {"path":"a","mode":"x"} → `$.mode: value is not one of the allowed values`
// {"path":"a","tags":["x",1]} → `$.tags[1]: expected string, got number`
// {"path":"a","opts":{}} → `$.opts: missing required property "deep"`
// {"path":"a","extra":true} → nil
// "a string" → `$: expected object, got string`
// `{"path":` → `$: arguments are not valid JSON`
// schema 含未知关键字 "description" → 被忽略

// tool_test.go
func TestRunToolCall(t *testing.T)
// 工具 echo：NewTool[struct{ Text string `json:"text"` }]，参数 schema 要求 text 为必填字符串，返回 Text。
// 成功：{"text":"hi"} → Text "hi"，IsError false，ToolCallID 和 ToolName 等于调用的值。
// 未知工具 "nope" → IsError，Text == "Tool nope not found"。
// {} → Text == `Invalid arguments for tool echo: $: missing required property "text"`。
// 参数为 `{"text":` → Text == "Invalid arguments for tool echo: $: arguments are not valid JSON"。 // Review Focus 3
// Execute 返回 errors.New("disk full") → IsError，Text == "disk full"。
// ctx 已取消 → Text == "Operation aborted"，Execute 没有被调用。
// Execute panic("kaboom") → IsError，Text == "Tool boom panicked: kaboom"，测试进程不崩。 // Review Focus 4

func TestDeclarations(t *testing.T)
// 两个工具 → 两条声明，Name、Description、Parameters 一一对应，顺序不变。

// read_test.go
func TestRead(t *testing.T)
// 临时目录里写 a.txt 内容 "hello\n"。经 RunToolCall 调用 {"path":"a.txt"} → Text "hello\n"。
// {"path":"missing.txt"} → IsError，Text 包含 "missing.txt"。
// {} → IsError，Text 以 "Invalid arguments for tool read" 开头。
```

- [ ] **Step 2: 运行，确认失败。** `cd chapters/03-tools && go test ./...`，预期编译失败。

- [ ] **Step 3: 实现 `schema.go`、`tool.go`、`read.go`。** `Validate` 用 `encoding/json` 把 schema 和值解码成 `any` 后递归比较；数值解码前设 `UseNumber`，这样 `integer` 的判断不受浮点影响。

- [ ] **Step 4: 运行，确认通过。** `go test -race ./...` 通过。

- [ ] **Step 5: 改写 `demo/main.go`。**
  - 默认：在临时目录里写一个 `package.json`，构造两次 `read` 调用（一次参数正确，一次缺 `path`），用 `RunToolCall` 执行，打印两条工具结果。不打印临时目录的路径。
  - `--real`：把 `read` 的声明发给真实模型，提示词 `读一下 go.mod`，工作目录为当前目录。打印模型返回的工具调用和 `RunToolCall` 的结果，然后结束，不把结果送回模型。结尾打印一行说明：结果还没有送回模型，这是下一章的事。

- [ ] **Step 6: 提交。**

```bash
git add chapters/03-tools
git commit -m "feat(ch03): add tool definitions, argument validation and the read tool"
```

---

### Task 8: 第 3 章 README

**Files:**
- Create: `chapters/03-tools/README.md`

- [ ] **Step 1: 读 pi 的对应源码**：`packages/agent/src/types.ts` 里的 `AgentTool` 和 `AgentToolResult`；`packages/agent/src/agent-loop.ts` 的 `prepareToolCall`（第 708 行起）、`executePreparedToolCall`（第 824 行起）、`createErrorToolResult`（第 915 行起）；`packages/schema/README.md` 和 `packages/schema/src/compiler.ts` 的开头。

- [ ] **Step 2: 按规范写 README。** 本章要讲清的内容：
  - 问题：模型给的参数不可信，可能缺字段、类型不对、甚至不是合法 JSON；工具可能失败或崩溃。这些都不该让 agent 停下。
  - 例子：一次缺了 `path` 的 `read` 调用，对比「抛异常」和「把错误当结果送回模型」两种处理的后果。
  - 做法：工具的四个字段；校验器怎样递归；泛型函数 `NewTool` 怎样让工具作者只写带类型的函数；为什么所有失败都变成工具结果；`recover` 的作用。
  - 对照 pi 要核对并写出的点：pi 的 `execute` 多了哪些参数（工具调用 ID、进度回调）；pi 的准备步骤顺序（找工具、整理参数、校验、`beforeToolCall`）；pi 的错误结果文字（`Tool <名字> not found`、`Operation aborted`）；pi 的 `packages/schema` 把 schema 编译成闭包，本章的校验器是每次解释执行。

- [ ] **Step 3: 核对。** `PI_REPO=… make check` 输出 `ok: 3 chapters`。`make test` 通过。

- [ ] **Step 4: 通读，删掉只描述历史的句子。**

- [ ] **Step 5: 提交。**

```bash
git add chapters/03-tools/README.md
git commit -m "docs(ch03): explain tools, validation and error results"
```

---

### Task 9: 第 4 章代码：Agent 循环

**Files:**
- Create: `chapters/04-agent-loop/`（从 `03-tools` 拷贝）
- Create: `agent/event.go`、`agent/loop.go`
- Modify: `demo/main.go`
- Test: `agent/loop_test.go`

**Interfaces:**
- Consumes: `ai.StreamFunc`、`ai.Context`、`agent.Tool`、`agent.RunToolCall`、`agent.Declarations`。
- Produces:

```go
// agent/event.go
// AgentMessage is anything a transcript holds.
type AgentMessage = ai.Message

// AgentEvent is one of the nine types below. Type returns pi's event name.
type AgentEvent interface {
	Type() string
	isAgentEvent()
}

type AgentStart struct{}                                // "agent_start"
type AgentEnd struct{ Messages []AgentMessage }         // "agent_end"; the messages this run added
type TurnStart struct{}                                 // "turn_start"
type TurnEnd struct {                                   // "turn_end"
	Message     ai.AssistantMessage
	ToolResults []ai.ToolResultMessage
}
type MessageStart struct{ Message AgentMessage }        // "message_start"
type MessageUpdate struct {                             // "message_update"
	Message        ai.AssistantMessage
	AssistantEvent ai.AssistantEvent
}
type MessageEnd struct{ Message AgentMessage }          // "message_end"
type ToolExecutionStart struct {                        // "tool_execution_start"
	ToolCallID string
	ToolName   string
	Args       json.RawMessage
}
type ToolExecutionEnd struct {                          // "tool_execution_end"
	ToolCallID string
	ToolName   string
	Result     ai.ToolResultMessage
}
```

```go
// agent/loop.go
// AgentContext is the state a run starts from.
type AgentContext struct {
	SystemPrompt string
	Messages     []AgentMessage
	Tools        []Tool
}

type LoopConfig struct {
	Stream ai.StreamFunc
}

// EventSink receives events one at a time, never concurrently.
type EventSink func(AgentEvent)

// RunAgentLoop adds prompts to the conversation and runs until the model stops calling tools.
// It returns the messages the run added, prompts included.
func RunAgentLoop(ctx context.Context, prompts []AgentMessage, agentCtx AgentContext,
	cfg LoopConfig, emit EventSink) []AgentMessage
```

- 循环的步骤和事件顺序：
  1. `agent_start`，`turn_start`；每条 prompt 一对 `message_start`、`message_end`。
  2. 请求模型。`ai.EventStart` 对应 `message_start`；每个增量事件对应一个 `message_update`；终止事件对应 `message_end`。如果流在 `ai.EventStart` 之前就以 `ai.EventError` 结束，先补一个 `message_start` 再发 `message_end`。
  3. 助手消息的 `StopReason` 是 `error` 或 `aborted`：`turn_end`（`ToolResults` 为空），`agent_end`，返回。
  4. 有工具调用时：按调用顺序先为每个调用发 `tool_execution_start`；然后每个调用在自己的 goroutine 里执行 `RunToolCall`，各自完成时发 `tool_execution_end`；全部完成后按调用顺序为每个结果发一对 `message_start`、`message_end`。
  5. `turn_end`。没有工具调用就跳到第 6 步；否则 `turn_start`，回到第 2 步。
  6. `agent_end`。
- 发给模型的 `ai.Context`：`SystemPrompt` 和 `Messages` 来自当前对话，`Tools` 是 `Declarations(agentCtx.Tools)`。
- `RunAgentLoop` 不修改传入的 `agentCtx.Messages` 的底层数组：开始时拷贝一份。
- 对 `emit` 的调用用一把互斥锁串行化。

- [ ] **Step 1: 拷贝上一章，删 README，写失败的测试。** 测试里的事件记录器把每个事件的 `Type()` 追加到一个不加锁的切片，这样 `-race` 能发现并发调用。

```go
func TestLoopReadThenAnswerEventOrder(t *testing.T)
// 脚本：第一条响应调用 read {"path":"package.json"}，第二条响应文本 "里面有 name 和 version"。
// 工具：tools.NewRead(临时目录)，目录里有 package.json。prompt：UserMessage{"package.json 里有什么？"}。
// 去掉 message_update 后，Type() 序列恰好是：
// agent_start, turn_start, message_start, message_end,          （用户）
// message_start, message_end,                                    （助手，含工具调用）
// tool_execution_start, tool_execution_end,
// message_start, message_end,                                    （工具结果）
// turn_end, turn_start,
// message_start, message_end,                                    （助手，文本）
// turn_end, agent_end
// 至少有一个 message_update。
// 返回 4 条消息，Role 依次为 user、assistant、toolResult、assistant。
// AgentEnd.Messages 和返回值长度相同。

func TestLoopSendsToolResultBackToModel(t *testing.T)
// 同上脚本。faux.Calls()[0]：SystemPrompt 等于传入值，Messages 长度 1，Tools[0].Name == "read"。
// faux.Calls()[1].Messages 长度 3，最后一条是 ToolResultMessage，Text 是文件内容。

func TestLoopRunsToolCallsInParallel(t *testing.T)
// 一条响应里两个调用：slow（ID "a"）和 fast（ID "b"）。slow 等一个 channel，fast 完成后关闭它。
// 两个 tool_execution_start 都出现在任何 tool_execution_end 之前，顺序 a、b。
// tool_execution_end 的顺序是 b、a。
// 工具结果消息的顺序是 a、b。

func TestLoopStopsOnModelError(t *testing.T)
// 脚本只有一条 StopReason 为 error 的响应。
// Type() 序列：agent_start, turn_start, message_start, message_end, message_start, message_end, turn_end, agent_end。
// 返回 2 条消息，第二条的 StopReason == ai.StopReasonError。

func TestLoopAbortedBeforeStart(t *testing.T)
// ctx 在调用前已取消。返回的最后一条消息是 StopReason 为 aborted 的助手消息。没有 tool_execution 事件。

func TestLoopAbortDuringToolsStillRecordsEveryResult(t *testing.T)
// 一条响应里两个调用。在收到第一个 tool_execution_start 时取消 ctx。
// 两个调用都有工具结果消息，IsError 为真。最后一条消息是 StopReason 为 aborted 的助手消息。

func TestLoopToolPanicBecomesErrorResult(t *testing.T) // Review Focus 4
// 被调用的工具 panic。循环正常结束，对应的工具结果 IsError 为真，模型被请求了第二次。

func TestLoopDoesNotMutateCallerMessages(t *testing.T)
// agentCtx.Messages 是一个 cap 大于 len 的切片。运行后调用方按原长度看到的内容不变，
// 把它重新切到 cap 也看不到新消息。
```

- [ ] **Step 2: 运行，确认失败。** `cd chapters/04-agent-loop && go test ./...`，预期编译失败。

- [ ] **Step 3: 实现 `event.go` 和 `loop.go`。** `loop.go` 里分成三个未导出函数：`streamAssistantResponse`、`executeToolCalls`，以及主循环。并行执行用 `sync.WaitGroup`，结果写进按调用下标预分配的切片。

- [ ] **Step 4: 运行，确认通过。** `go test -race ./...` 通过。

- [ ] **Step 5: 改写 `demo/main.go`。**
  - 默认，两段：
    - 第一段是「读文件再回答」：按 `TestLoopReadThenAnswerEventOrder` 的场景运行，每个事件打印一行，一轮之内的事件缩进两格，`message_start`、`message_end` 后面注明角色，连续的 `message_update` 合并成一行并注明个数。
    - 第二段是「两个工具并行」：按 `TestLoopRunsToolCallsInParallel` 的场景运行，同样打印。
  - `--real`：用真实模型和 `read` 工具（根目录为当前目录）运行循环。提示词取命令行的第一个位置参数，默认 `读一下 go.mod，告诉我模块名`。流式打印文本，每次工具调用打印一行。

- [ ] **Step 6: 提交。**

```bash
git add chapters/04-agent-loop
git commit -m "feat(ch04): add the agent loop with events and parallel tool calls"
```

---

### Task 10: 第 4 章 README

**Files:**
- Create: `chapters/04-agent-loop/README.md`

- [ ] **Step 1: 读 pi 的对应源码**：`packages/agent/src/agent-loop.ts` 全文，重点是 `runAgentLoop`（第 111 行）、`runLoop`（第 172 行）、`streamAssistantResponse`（第 390 行）、`executeToolCalls`（第 518 行）、`executeToolCallsParallel`（第 592 行）。

- [ ] **Step 2: 按规范写 README。** 本章要讲清的内容：
  - 问题：模型一次只能说一段话。要让它「读了文件再回答」，必须有人把工具结果送回去再问一次，直到它不再调用工具。
  - 例子：`package.json 里有什么？` 这个问题经过的两轮请求，各自发给模型的消息列表。
  - 做法：循环的六个步骤；一「轮」是什么；事件为什么是循环对外的唯一接口（界面、存盘、扩展都靠它，循环自己不认识它们）；并行执行时哪些事件按调用顺序、哪些按完成顺序；为什么要给 `emit` 加锁；模型出错时循环怎样结束。
  - 对照 pi 要核对并写出的点：pi 的 `runLoop` 是两层循环，外层处理后续消息，内层处理工具调用和插话（下一章）；pi 默认并行，也支持顺序执行（`toolExecution` 为 `sequential`，或某个工具声明自己必须顺序执行）；pi 同样先发全部 `tool_execution_start`，工具结果消息按调用顺序发；pi 在请求前还有 `prepareRequest`、`transformContext`、`convertToLlm` 三步，工具前后有 `beforeToolCall`、`afterToolCall`，本章都没有，第 9 章加上；输出被截断（`stopReason` 为 `length`）时 pi 不执行那条消息里的工具调用，第 12 章加上。

- [ ] **Step 3: 核对。** `PI_REPO=… make check` 输出 `ok: 4 chapters`。`make test` 通过。

- [ ] **Step 4: 通读，删掉只描述历史的句子。**

- [ ] **Step 5: 提交。**

```bash
git add chapters/04-agent-loop/README.md
git commit -m "docs(ch04): explain the agent loop and its events"
```

---

### Task 11: 第 5 章代码：有状态的 Agent

**Files:**
- Create: `chapters/05-agent/`（从 `04-agent-loop` 拷贝）
- Create: `agent/agent.go`
- Modify: `agent/loop.go`、`agent/loop_test.go`、`demo/main.go`
- Test: `agent/agent_test.go`

**Interfaces:**
- Consumes: 任务 9 的 `RunAgentLoop`、`LoopConfig`、`AgentEvent`。
- Produces:

```go
// agent/loop.go: LoopConfig gains two fields. Both may be nil.
type LoopConfig struct {
	Stream ai.StreamFunc
	// GetSteeringMessages returns and removes the messages to inject before the next model request.
	GetSteeringMessages func() []AgentMessage
	// GetFollowUpMessages returns and removes the messages to run when the agent would otherwise stop.
	GetFollowUpMessages func() []AgentMessage
}
```

```go
// agent/agent.go
// ErrBusy is returned by Prompt while a run is active.
var ErrBusy = errors.New("agent is already processing a prompt; use Steer or FollowUp to queue a message, or wait for the run to finish")

type AgentOptions struct {
	SystemPrompt string
	Tools        []Tool
	Messages     []AgentMessage // an earlier conversation to continue from
	Stream       ai.StreamFunc
}

// Agent owns one conversation and runs the loop on it.
type Agent struct{ /* unexported */ }

func NewAgent(opts AgentOptions) *Agent

// Prompt adds messages and blocks until the run ends. How the run ended is in the transcript.
func (a *Agent) Prompt(ctx context.Context, messages ...AgentMessage) error

// Steer queues a message for delivery after the current turn.
func (a *Agent) Steer(message AgentMessage)

// FollowUp queues a message for delivery when the agent would otherwise stop.
func (a *Agent) FollowUp(message AgentMessage)

// Abort cancels the active run. It does nothing when idle.
func (a *Agent) Abort()

// Subscribe registers a listener and returns a function that removes it.
func (a *Agent) Subscribe(listener func(AgentEvent)) (unsubscribe func())

// Messages returns a copy of the transcript.
func (a *Agent) Messages() []AgentMessage

// IsStreaming reports whether a run is active.
func (a *Agent) IsStreaming() bool
```

- 循环的改动。主循环变成两层，事件顺序在没有排队消息时和第 4 章完全相同。
  - 运行开始时取一次插话，记为待处理消息。
  - 内层循环在「还有工具调用」或「有待处理消息」时继续：不是第一轮就发 `turn_start`；为每条待处理消息发一对 `message_start`、`message_end` 并加入对话；请求模型；执行工具；`turn_end`；再取一次插话。
  - 内层结束后取后续消息。有，就作为待处理消息回到内层；没有，就结束。
  - 一次取出的是队列里的全部消息。
- `Agent` 的行为：
  - `Prompt` 在已有运行时立即返回 `ErrBusy`，不改动任何状态。
  - 每次运行从调用方的 `ctx` 派生一个可取消的 `ctx`；`Abort` 取消它。
  - 收到 `message_end` 时把消息追加到对话，然后才通知监听器，所以监听器在回调里调用 `Messages()` 能看到这条消息。
  - 监听器按订阅顺序在运行所在的 goroutine 里被同步调用。调用监听器时不持有 Agent 的锁。
  - 运行结束后 `IsStreaming` 为假。队列里剩下的消息保留给下一次运行。

- [ ] **Step 1: 拷贝上一章，删 README，写失败的测试。** 每个可能死锁的测试都在一个 goroutine 里跑，并用 5 秒超时判定失败。

```go
// loop_test.go 追加
func TestLoopInjectsSteeringAfterTheTurn(t *testing.T)
// 脚本三条：调用 read；文本 "好的"；（不应被用到）。
// GetSteeringMessages 第一次返回空，第二次返回 UserMessage{"改成读 b.txt"}，之后返回空。
// faux.Calls()[1].Messages 的最后两条依次是工具结果和这条用户消息。
// Type() 序列里，第二个 turn_start 之后紧跟着的 message_start/message_end 是这条用户消息。

func TestLoopRunsFollowUpOnlyWhenIdle(t *testing.T)
// 脚本：调用 read；文本 "完成"；文本 "后续也完成了"。
// GetFollowUpMessages 第一次返回 UserMessage{"再做一件事"}，之后返回空。
// 模型被请求 3 次。后续消息出现在第二条助手消息之后。
// 有 3 个 turn_start 和 3 个 turn_end。

func TestLoopSteeringBeforeFollowUp(t *testing.T)
// 两个队列各有一条。插话先进入对话；后续消息在 agent 本来要停下时才进入。

func TestLoopWithNilQueueFuncsMatchesChapter4(t *testing.T)
// 两个函数都为 nil 时，TestLoopReadThenAnswerEventOrder 的序列不变。

// agent_test.go
func TestAgentPromptAppendsToTranscript(t *testing.T)
// 读文件再回答的脚本。Prompt 返回 nil。Messages() 长度 4。
// 修改返回切片的元素不影响下一次 Messages() 的结果。IsStreaming() 为假。

func TestAgentSecondPromptSeesHistory(t *testing.T)
// 两次 Prompt。第二次请求的 Messages 包含第一次的全部消息。

func TestAgentStartsFromGivenMessages(t *testing.T)
// AgentOptions.Messages 有两条。第一次请求的 Messages 长度 3。

func TestAgentPromptWhileRunningReturnsErrBusy(t *testing.T)
// 监听器在 agent_start 时调用 a.Prompt(...)：返回 ErrBusy（用 errors.Is 判断）。运行正常结束，对话里没有多出消息。

func TestAgentSteerFromListener(t *testing.T) // Review Focus 5
// 监听器在 tool_execution_start 时调用 a.Steer(UserMessage{"顺便看看 b.txt"})。
// 第二次请求的最后一条消息是这条用户消息，它排在工具结果之后。

func TestAgentFollowUp(t *testing.T)
// 运行前调用 a.FollowUp(UserMessage{"然后总结"})。模型被请求的次数比没有后续消息时多一次。
// 对话里这条消息排在第一条不含工具调用的助手消息之后。

func TestAgentAbortMidStream(t *testing.T)
// faux.ChunkRunes = 2，长文本。监听器在第一个 message_update 时调用 a.Abort()。
// Prompt 返回 nil。最后一条消息是助手消息，StopReason == ai.StopReasonAborted，Text() 非空且短于脚本文本。

func TestAgentAbortWhenIdleIsNoOp(t *testing.T)
// 空闲时 Abort() 不 panic；随后的 Prompt 正常完成，没有被取消。

func TestAgentCallerContextCancels(t *testing.T)
// 调用方在第一个 message_update 时取消自己的 ctx。结果和 Abort 相同。

func TestAgentListenerReentrancy(t *testing.T) // Review Focus 5
// 监听器在每个事件里调用 a.Messages() 和 a.IsStreaming()，并在 agent_start 时取消自己的订阅。
// 5 秒内完成。取消订阅后该监听器不再收到事件，另一个监听器收到全部事件。

func TestAgentConcurrentSteer(t *testing.T)
// 脚本是 300 条文本响应。运行期间另一个 goroutine 调用 a.Steer 100 次，每条文本不同。-race 下无数据竞争。
// 第一次 Prompt 返回、该 goroutine 也结束后，再 Prompt 一次。
// 之后对话里这 100 条插话各出现恰好一次。
```

- [ ] **Step 2: 运行，确认失败。** `cd chapters/05-agent && go test ./...`，预期编译失败。

- [ ] **Step 3: 改 `loop.go`，实现 `agent.go`。** `Agent` 用一把 `sync.Mutex` 保护对话、两个队列、监听器表和当前运行的取消函数。通知监听器前在锁内拷贝监听器表，解锁后再调用。

- [ ] **Step 4: 运行，确认通过。** `go test -race -count=5 ./...` 通过。

- [ ] **Step 5: 改写 `demo/main.go`。**
  - 默认，三段，事件的打印格式沿用第 4 章：
    - 「插话」：运行中在工具开始执行时插一句话。
    - 「后续消息」：排一条后续消息，观察它在 agent 本来要停下时才进入。
    - 「中断」：流式输出到一半时调用 `Abort`，打印最后一条消息的结束原因和已收到的文本。
  - `--real`：用 `Agent` 加 `read` 工具。提示词取第一个位置参数，默认同第 4 章。用 `os/signal` 接住 Ctrl+C 并调用 `Abort`，打印最后一条消息的结束原因。

- [ ] **Step 6: 提交。**

```bash
git add chapters/05-agent
git commit -m "feat(ch05): add the stateful Agent with abort, steering and follow-up"
```

---

### Task 12: 第 5 章 README

**Files:**
- Create: `chapters/05-agent/README.md`

- [ ] **Step 1: 读 pi 的对应源码**：`packages/agent/src/agent.ts` 全文，重点是 `PendingMessageQueue`（第 149 行）、`prompt`（第 382 行）、`createLoopConfig`（第 476 行）、`runWithLifecycle`（第 517 行）、`processEvents`（第 575 行）；`packages/agent/src/agent-loop.ts` 的 `runLoop` 里取队列的三处（第 185、304、311 行）。

- [ ] **Step 2: 按规范写 README。** 本章要讲清的内容：
  - 问题：循环是一次性的函数。真实的使用需要记住对话、让多个观察者同时看事件、在运行中打断、在运行中追加指令。
  - 例子：模型正在读文件时用户补一句「顺便看看另一个文件」，这句话该在什么时候进入对话，为什么不能插在工具调用和它的结果之间。
  - 做法：`Agent` 持有哪些状态；`Prompt` 为什么阻塞；插话和后续消息的区别和各自进入对话的时机；两层循环；取消怎样从 `Abort` 传到正在进行的 HTTP 请求和工具。
  - 必须讲的 Go 主题：运行所在的 goroutine 和调用方不同，哪些字段要加锁；为什么调用监听器时不能持有锁（监听器会回调 Agent）；`-race` 怎么用。
  - 对照 pi 要核对并写出的点：pi 的两个队列各有 `one-at-a-time` 和 `all` 两种取法，默认一次一条，本章一次取全部；pi 的 `processEvents` 同样在 `message_end` 时把消息加入状态；pi 用 `AbortController`，一次运行一个；pi 的 `prompt` 在运行中被调用时抛错，文字和 `ErrBusy` 相近；JavaScript 是单线程的，所以 pi 的 `Agent` 没有锁。

- [ ] **Step 3: 核对。** `PI_REPO=… make check` 输出 `ok: 5 chapters`。`make test` 通过。

- [ ] **Step 4: 通读，删掉只描述历史的句子。**

- [ ] **Step 5: 提交。**

```bash
git add chapters/05-agent/README.md
git commit -m "docs(ch05): explain the stateful Agent, abort and message queues"
```

---

### Task 13: 序章与根 README

**Files:**
- Create: `chapters/00-map/README.md`、`README.md`

**Interfaces:**
- Consumes: 设计文档第 5 节（地图）和附录（读 pi 源码的记录）；任务 4 至 12 的章节目录名。

- [ ] **Step 1: 写 `chapters/00-map/README.md`。** 标题「序章：地图与一条 prompt 的旅程」。四节：
  - 「agent 和 harness 各是什么」：设计文档第 1 节的两个定义，展开成两三段。
  - 「全景地图」：设计文档第 5 节的图和表。表的「教程」一列里，第 1 至 5 章写成指向章节目录的相对链接，其余写章节号。
  - 「pi 的仓库地图」：附录的包结构表和两套栈的说明。
  - 「一条 prompt 的旅程」：附录的 13 步、事件顺序、三个观察。附录里的每个 `文件:行号` 都改写成指向 `v1.7.0` 的链接。
  - 这一章没有 `demo` 块和 `changes` 块。

- [ ] **Step 2: 核对附录里的行号。** 附录中 `agent-loop.ts` 之外的行号没有复核过。逐个用 `git -C "$PI_REPO" show v1.7.0:<路径>` 打开，确认该行确实是文中所说的函数或语句，不对就改。

- [ ] **Step 3: 写根 `README.md`。** 各节：
  - 一段话说明这是什么、写给谁。紧接着一段说明定位：要解决的问题对任何 harness 都一样；解决办法教程只给一种，是 pi 这一派的设计，不是唯一的设计，教程不比较其他设计。
  - 全景地图（同序章的图），下面是章节目录：第一部分和第二部分的五章带链接和一句话简介；第三部分的八章和终章列出标题，不带链接。
  - 「怎么学」：按顺序读；每章先跑 demo 再读正文；用 `diff -r chapters/<上一章> chapters/<本章>` 看这一章加了什么。
  - 「环境要求」：Go 1.23 以上；macOS 或 Linux；`make check` 和 `make test` 的作用；`PI_REPO` 的作用。
  - 「接真实模型」：三个环境变量；写明接真实模型的入口没有实测过，素材按 OpenAI 公开文档构造；不支持的情况（设计文档第 8 节的三条）。
  - 「术语表」：中英对照，至少包括 agent、harness、轮（turn）、工具调用（tool call）、工具结果（tool result）、插话（steer）、后续消息（follow-up）、流式事件（stream event）、结束原因（stop reason）、上下文（context）、会话（session）、压缩（compaction）。
  - 「Go 和 TypeScript 对照」：一张表，包括 `AbortSignal` 对 `context.Context`；`Promise.all` 对 goroutine 加 `sync.WaitGroup`；异步迭代器对 `iter.Seq`；联合类型对接口加类型分支；动态 `import()` 对编译期注册；单线程事件循环对 goroutine 加互斥锁。
  - 「致谢与许可」：设计借鉴自 pi `v1.7.0`（MIT），带链接；本项目 MIT。

- [ ] **Step 4: 核对。** `PI_REPO=<pi 仓库的路径> make check` 通过，输出 `ok: 5 chapters`，没有 pi 引用的问题。`make test` 通过。根 README 和序章里的每个相对链接都指向存在的路径。

- [ ] **Step 5: 通读两个文件，删掉只描述历史的句子。**

- [ ] **Step 6: 提交。**

```bash
git add README.md chapters/00-map
git commit -m "docs: add the preface and the root README"
```

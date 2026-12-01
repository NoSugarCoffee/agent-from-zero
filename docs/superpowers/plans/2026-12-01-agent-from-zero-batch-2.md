# agent-from-zero 第二批实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 写完第 6 至 10 章。做完后有一个能用真实模型干活的 harness：系统提示词和四个内置工具，三种界面，会话存盘和分支，扩展，执行环境和权限确认。

**Architecture:** 每章仍是 `chapters/NN-名字/` 下的一个独立 Go 模块，是到这一章为止全部代码的完整快照。第一批的四个包（`ai`、`schema`、`agent`、`tools`）不动位置。这一批新增：`harness`（系统提示词、会话对象、会话文件、扩展接口），`modes`（三种界面），`cmd/afz`（接真实模型的命令行程序），`extensions/<名字>`（每个扩展一个包），`env`（执行环境）。依赖方向只有一个：`cmd/afz` 和 `demo` → `modes` → `harness` → `tools`、`agent` → `ai`、`schema`；`extensions/*` 只依赖 `harness`、`agent`、`ai`；`tools` 从第 10 章起依赖 `env`。

**Tech Stack:** Go 1.23 以上，只用标准库。`go test -race`、`gofmt`、`go vet`、`make`。第 10 章的容器版另需本机装有 Docker，没有时相关测试跳过。

**Spec:** `docs/superpowers/specs/2026-11-28-agent-from-zero-design.md`。本计划覆盖其第 10 节的第 2 批。第 3 批在这一批验收后另写计划。

## Global Constraints

第一批计划（`docs/superpowers/plans/2026-11-28-agent-from-zero-batch-1.md`）的 Global Constraints 全部继续有效，其中和这一批最相关的几条原样列在这里，后面是新增的。

- 所有路径相对仓库根目录；任务里写的 `ai/…`、`harness/…` 这类路径相对当前章节目录。
- 每章的 `go.mod` 固定为 `module afz` 和 `go 1.23` 两行，没有 `require`。
- 一个包一旦出现，后面各章不改名、不搬家。
- 新建第 N 章的做法：`cp -R chapters/<上一章> chapters/<本章>`，删掉拷过来的 `README.md`、`diagram/` 和 `illustration/`，再做本章的改动。
- 中断一律通过 `context.Context`：函数的第一个参数，由调用方传入，不存进结构体字段或全局变量。
- 结构化数据用结构体，不用 `map[string]any`。信任边界上的原始 JSON 用 `json.RawMessage`，先校验再解码成结构体。
- 模型调用和工具调用的失败是数据：模型失败是一条 `StopReason` 为 `error` 或 `aborted` 的助手消息，工具失败是一条 `IsError` 为真的工具结果。Go 的 `error` 只用于调用方用错了接口、配置缺失，以及 harness 自己做不下去的情况（会话文件写不进去、容器起不来）。
- 代码注释用英文，只解释原因。README 正文和 demo 的说明性输出用中文。
- `go run ./demo` 不读环境变量、不联网、不需要 Docker，输出逐字节确定：不打印时间、端口、随机数、临时目录的绝对路径。demo 用到的临时目录在输出里一律显示成 `/work`。
- 真实模型的环境变量：`AFZ_BASE_URL`（含 `/v1`）、`AFZ_API_KEY`、`AFZ_MODEL`。从第 6 章起，接真实模型的入口是 `go run ./cmd/afz`，`demo` 不再有 `--real`。`cmd/afz` 的测试只用假模型；连真实接口的运行不在这一批的验证范围内，交付说明里标明没有实测。
- pi 的链接一律写成 `https://github.com/earendil-works/pi/blob/v1.7.0/<路径>#L<行>`。本地 pi 仓库的路径在环境变量 `PI_REPO` 里，只读，读源码一律 `git -C "$PI_REPO" show v1.7.0:<路径>`。
- 命名沿用 pi 的词汇，写法按 Go 的习惯；事件名的字符串和 pi 完全一致。
- 提交信息用 Conventional Commits。只在本地提交，不推送。`git add` 写明路径。
- 提交前的验证分两种。代码任务结束时章节还没有 README，`make check` 会报缺 README，所以只要求 `make test` 通过，并在章节目录里确认 `gofmt -l .` 没有输出、`go vet ./...` 通过、`go test -race -count=3 ./...` 通过。README 任务和配图任务要求 `PI_REPO=<pi 仓库> make check` 和 `make test` 都通过。
- 仓库里的任何文件（代码、README、提示词、提交信息）都不出现本机的绝对路径、人名、邮箱、公司名和内部地址。

**这一批定下的线上格式。** 第 7 章起，消息和事件要写成 JSON（JSON 模式的输出、会话文件）。字段名就是 Go 字段名的小驼峰写法，读者能把结构体和 JSON 一一对上：

```
{"role":"user","text":"…"}
{"role":"assistant","content":[{"type":"text","text":"…"},{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"a.txt\"}"}],"stopReason":"toolUse","usage":{"input":7,"output":8}}
{"role":"toolResult","toolCallId":"call_1","toolName":"read","text":"…","isError":false}
```

- `arguments` 是一个字符串，装着模型发来的原文。模型给的参数可能不是合法 JSON（第 3 章），写成字符串才能原样存下来、原样读回去。
- `errorMessage` 只在非空时出现。其余字段总是出现。
- 事件是 `{"type":"<事件名>", …这个事件的字段}`，字段名同样是小驼峰。
- `message_update` 只带增量，不带累计到现在的整条消息：`{"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":"…"}}`。完整的消息在 `message_end` 里。pi 的 JSON 模式做了同样的裁剪。`assistantEvent.type` 的取值是 pi 的同名事件：`text_delta`、`toolcall_start`（另带 `id` 和 `toolName`）、`toolcall_delta`、`toolcall_end`（另带 `toolCall`）。
- 第 9 章的 `bashExecution` 消息写成 `{"role":"bashExecution","command":"ls","output":"…","exitCode":0}`。

**章节 README 规范**（各章的 README 任务都按它写）：

- 顺序和十二条写法照设计文档第 7 节。写之前读 `docs/research/2026-11-29-tutorial-writing-styles.md` 的第 3 到 7 节，并以 `chapters/05-agent/README.md` 为样板：小节的名字、试验的写法、代码块的大小、旁白和对照 pi 的写法都照它。
- 各任务「要讲清的内容」里列的问题、例子、做法是素材，不是标题。问题要变成读者能在终端里跑出来的试验。
- 每一段贴出来的输出都是真实运行得到的：在章节的临时副本里改代码、运行、原样粘贴，不在仓库里改。
- 引用的代码片段必须和源文件一致。
- 有一个 info string 为 `demo` 的代码块，内容是 `go run ./demo` 的完整标准输出，由 `make check` 核对。
- 最后一节有一个 info string 为 `changes` 的代码块，每行是 `A 路径`、`M 路径` 或 `D 路径`，相对章节目录，不列 `README.md`、`diagram/` 和 `illustration/`。
- README 任务不放图，图由紧接着的配图任务加。README 任务不改代码：发现代码有问题时停下来报告，写明复现步骤。
- 「对照 pi」每个说法带一个 pi 链接，写之前打开 `v1.7.0` 的源码核对。做法只讲两样：这一章自己的，和 pi 的。pi 里有几种就讲几种；pi 源码里看不到的方案不介绍。pi 做了取舍的地方写成「pi 选择了 X，理由是 Y」，理由要能在 pi 的源码或文档里找到。
- 写给没看过设计文档和这份计划的读者，只描述现在的代码，不写「之前」「改为」「新增了」这类相对于别的版本的说法（文件清单除外）。上一章的东西可以说「第 5 章的 `Agent`」。
- 写完报告自查数字：第一条运行命令的行号和全文行数；运行次数；「本章」「我们」「你」和问号各出现几次；代码块行数的中位数和最大值。

**配图规范**（各章的配图任务都按它做）：

- 两种图都按铁头配图 skill（`creative.tietou-illustrations`）画，铁头每张都出场，强调只用她头绳的红色。skill 的仓库是 `https://github.com/NoSugarCoffee/tietou-illustrations`。
- 插画 3 到 6 张，样板是 `chapters/05-agent/illustration/`。一张章首图，其余放在读者最容易卡住的地方。先列出每张图放在哪一节、画面是什么、图里写哪几处字，再出图。图里的字不超过五处，逐字取自代码或真实输出。每张图打开看过，按 skill 的检查清单逐条过，没过的条目写进报告。发给出图模型的只有画面内容和定妆图。提示词和图一起存到 `illustration/`，同名，扩展名 `.prompt.md`。
- 示意图 1 到 3 张，只放在读者要逐行对照的地方：每张一个脚本，放在 `docs/diagrams/ch<章号>/`，输出到章节的 `diagram/`，样板是 `docs/diagrams/ch05/`。每张用 `qlmanage -t -s 2000 -o <临时目录> <文件>` 渲染出来看过，没有重叠和溢出。
- PNG 出图后用 `pngquant --quality=80-98 --speed 1 --strip` 减色，压缩前后放在一起看不出差别才替换。
- 在 README 对应的位置插入图片，替代文字一句话说清图里画了什么。

**任务的顺序。** 代码任务必须按章节顺序做，因为每章从上一章拷贝。README 任务和配图任务只写本章目录下的 `README.md`、`illustration/`、`diagram/` 和 `docs/diagrams/ch<章号>/`，所以某一章的代码任务评审通过后，它的 README 和配图可以和下一章的代码任务同时进行。README 任务发现的代码问题，修在出问题的那一章，再把改过的文件同步到后面已经建好的各章，`make check` 的快照检查会核对这一步。

## Review Focus

设计文档没有写、测试也容易漏、但读者很可能碰到的五种情况。每条的测试已经加到对应任务里。

1. **截断碰上多字节字符和超长的单行。** 50 KB 的上限落在一个汉字中间时不能切出半个字符；只有一行、这一行就超过上限的文件（压缩过的 JS）也要截到上限以内。（任务 1）
2. **命令留下后台进程，或者输出没有尽头。** `sleep 100 &` 退出后子进程还拿着输出管道，等管道关闭会一直卡住；`yes` 这样的命令在超时之前能把内存写满。中断和超时要杀掉整个进程组，保留的输出要有上限。（任务 1）
3. **输入在运行结束的瞬间到达。** 交互模式里，用户的一行在模型刚答完时提交：它不能丢，也不能留到用户下一次输入才被处理。（任务 5）
4. **会话文件的最后一行只写了一半。** 进程在写一行的中途被杀。下次打开要能读出前面的记录，新记录要另起一行。（任务 8）
5. **扩展的处理器 panic，或者在处理器里回调会话。** 处理器是别人写的代码：panic 要变成一条出错的工具结果，不能带走进程；处理器里调用 `Steer`、`Messages` 不能死锁。（任务 11、12）

---

## 第 6 章 最小 harness（`chapters/06-harness`）

### Task 1: 第 6 章代码（上）：四个内置工具和截断

**Files:**
- Create: `chapters/06-harness/`（从 `05-agent` 拷贝）
- Create: `tools/truncate.go`、`tools/write.go`、`tools/edit.go`、`tools/bash.go`、`tools/coding.go`
- Modify: `tools/read.go`、`tools/read_test.go`
- Test: `tools/truncate_test.go`、`tools/write_test.go`、`tools/edit_test.go`、`tools/bash_test.go`

**Interfaces:**
- Consumes: 第 5 章的 `agent.Tool`、`agent.NewTool`、`agent.RunToolCall`。
- Produces:

```go
// tools/truncate.go
const (
	MaxLines = 2000
	MaxBytes = 50 * 1024
)

// Truncation is what a cut kept. Line numbers are 1-based and count lines of the input.
type Truncation struct {
	Text       string
	Truncated  bool
	TotalLines int
	FirstLine  int // 0 when nothing was kept
	LastLine   int
	// PartialLine reports that the only kept line was cut inside it.
	PartialLine bool
}

// TruncateHead keeps whole lines from the start until either limit would be exceeded.
func TruncateHead(text string, maxLines, maxBytes int) Truncation

// TruncateTail keeps whole lines from the end until either limit would be exceeded.
func TruncateTail(text string, maxLines, maxBytes int) Truncation
```

```go
// tools/bash.go
// CommandResult is what a finished shell command left behind.
type CommandResult struct {
	Output     string // stdout and stderr in arrival order; only the tail when the command printed more than the buffer holds
	TotalLines int    // lines the command printed, kept or not
	ExitCode   int    // -1 when the command was killed
	Aborted    bool   // ctx was cancelled
	TimedOut   bool
}

// RunCommand runs `bash -c command` in dir and waits for it. A timeout of 0 means no limit.
// The error is non-nil only when bash could not be started.
func RunCommand(ctx context.Context, dir, command string, timeout time.Duration) (CommandResult, error)
```

```go
func NewRead(root string) agent.Tool   // tools/read.go
func NewWrite(root string) agent.Tool  // tools/write.go
func NewEdit(root string) agent.Tool   // tools/edit.go
func NewBash(root string) agent.Tool   // tools/bash.go

// Coding returns the four built-in tools in the order read, bash, edit, write.
func Coding(root string) []agent.Tool  // tools/coding.go
```

- 四个工具的相对路径都相对 `root`，绝对路径原样使用。名字、参数和返回给模型的文字：

| 工具 | 参数（JSON Schema） | 成功时的文字 | 失败时的文字 |
| --- | --- | --- | --- |
| `read` | `path` 字符串必填；`offset` 整数，从 1 起的行号；`limit` 整数，行数 | 选中的那些行，经 `TruncateHead(…, MaxLines, MaxBytes)`。后面还有行没给出时，结尾加一个空行和 `[Showing lines A-B of N. Use offset=B+1 to continue.]` | 系统的错误原文；`offset` 超过行数时是 `Offset 99 is beyond end of file (3 lines total)` |
| `write` | `path`、`content` 字符串，都必填 | `Successfully wrote 12 bytes to a/b.txt`。父目录不存在就建 | 系统的错误原文 |
| `edit` | `path`、`oldText`、`newText` 字符串，都必填 | `Successfully replaced text in a.txt.` 文件原来的权限位不变 | 没找到：`Could not find the exact text in a.txt. The old text must match exactly, including whitespace and newlines.`；多于一处：`Found 3 occurrences of the text in a.txt. The text must be unique. Provide more context to make it unique.`；`oldText` 为空：`oldText must not be empty`；新旧相同：`No changes made to a.txt. The replacement text is identical to the original.` |
| `bash` | `command` 字符串必填；`timeout` 整数，秒 | 输出经 `TruncateTail`。没有输出时是 `(no output)`。有行被丢掉时结尾加一个空行和 `[Showing lines A-B of N.]` | 退出码非零：输出，空行，`Command exited with code 2`；被中断：输出，空行，`Command aborted`；超时：输出，空行，`Command timed out after 5 seconds` |

  文字里的路径是模型给的原样，不是解析后的绝对路径。
- 工具的描述（会进系统提示词，逐字使用）：
  - `read`：`Read the contents of a file. Output is limited to 2000 lines or 50KB; use offset and limit to read large files in parts.`
  - `bash`：`Execute a bash command in the working directory. Returns stdout and stderr together, limited to the last 2000 lines or 50KB. Optionally give a timeout in seconds.`
  - `edit`：`Edit a file by replacing exact text. oldText must match exactly one place in the file.`
  - `write`：`Write content to a file. Creates the file and its parent directories if needed, and overwrites it if it exists.`
- 一行被从中间切开时要告诉模型，不然它会把半行当成整行。`read` 在文字后加一个空行和 `[Line 3 is longer than 50KB; only its first 50KB is shown. Use bash to read the rest of it.]`，后面还有行时 `[Showing lines …]` 那一行紧跟在它下面。`bash` 的提示是 `[The last line of the output is longer than 50KB; only its end is shown.]`，放在 `[Showing lines …]` 的位置，两条都有时它在后。
- 上限不是正数时两个截断函数什么都不保留。
- 截断的规则：行以 `\n` 分隔，结尾的 `\n` 不算多出一个空行（`"a\nb\n"` 是 2 行）。只保留完整的行。唯一的例外是连一行都放不下的时候：`TruncateHead` 保留第一行开头不超过 `maxBytes` 的部分，`TruncateTail` 保留最后一行结尾不超过 `maxBytes` 的部分，两者都切在字符边界上。这时 `PartialLine` 为真。
- `RunCommand` 的规则：标准输入是空的；标准输出和标准错误写进同一个有上限的缓冲区，缓冲区只留最后 `2 * MaxBytes` 字节，同时数经过的换行；命令在自己的进程组里运行，`ctx` 取消或超时时对整个进程组发 `SIGKILL`；bash 退出后最多再等 1 秒让管道读完，然后返回。

- [ ] **Step 1: 拷贝上一章，删掉 `README.md`、`diagram/`、`illustration/`，写失败的测试。**

```go
// truncate_test.go
func TestTruncateHeadKeepsWholeLines(t *testing.T)
// "a\nb\nc\n"，maxLines=2：Text=="a\nb\n"，Truncated，TotalLines==3，FirstLine==1，LastLine==2。
// maxLines=10：Text 原样，Truncated 为假，LastLine==3。
// 空字符串：Text==""，TotalLines==0，FirstLine==0，LastLine==0，Truncated 为假。

func TestTruncateHeadByBytes(t *testing.T)
// 3 行，每行 "xxxxxxxxx\n"（10 字节），maxBytes=25：保留 2 行。

func TestTruncateTailKeepsTheEnd(t *testing.T)
// "a\nb\nc\n"，maxLines=2：Text=="b\nc\n"，FirstLine==2，LastLine==3。

func TestTruncateNeverSplitsARune(t *testing.T) // Review Focus 1
// 一行 30 个 "铁"（90 字节），没有换行，maxBytes=50。
// Head：Text 是 16 个 "铁"（48 字节），utf8.ValidString 为真，Truncated。
// Tail：同样是 16 个 "铁"，utf8.ValidString 为真。

func TestTruncateOneHugeLine(t *testing.T) // Review Focus 1
// 一行 200 KB 的 "a"。Head 和 Tail 的 len(Text) 都等于 maxBytes。

// read_test.go 追加
func TestReadOffsetAndLimit(t *testing.T)
// 5 行的文件。offset=2,limit=2：文字以 "行2\n行3" 开头，结尾是 "[Showing lines 2-3 of 5. Use offset=4 to continue.]"。
// offset=4：最后两行，没有提示。offset=9：IsError，文字是 "Offset 9 is beyond end of file (5 lines total)"。

func TestReadTruncatesLongFiles(t *testing.T)
// 2500 行。结果以 "[Showing lines 1-2000 of 2500. Use offset=2001 to continue.]" 结尾。

// write_test.go
func TestWriteCreatesParentDirs(t *testing.T)
// path "a/b/c.txt"，content "你好"。文件内容正确，结果文字是 "Successfully wrote 6 bytes to a/b/c.txt"。
func TestWriteOverwrites(t *testing.T)

// edit_test.go
func TestEditReplacesTheOnlyMatch(t *testing.T)
// 文件权限 0o755。改完内容正确，权限仍是 0o755。
func TestEditRejectsMissingAndAmbiguousText(t *testing.T)
// 三种失败的文字和上表逐字相同，文件没有被改动。
func TestEditRejectsEmptyOldTextAndNoOp(t *testing.T)

// bash_test.go
func TestBashReturnsCombinedOutput(t *testing.T)
// "echo out; echo err >&2"：文字包含 out 和 err，IsError 为假。
func TestBashNonZeroExitIsAnErrorResult(t *testing.T)
// "echo boom; exit 2"：IsError，文字是 "boom\n\nCommand exited with code 2"。
func TestBashNoOutput(t *testing.T)
// "true"：文字是 "(no output)"。
func TestBashRunsInRoot(t *testing.T)
// "pwd" 的输出解析符号链接后等于 root 解析符号链接后的值。
func TestBashTimeout(t *testing.T)
// command "sleep 30"，timeout 1。3 秒内返回，IsError，文字以 "Command timed out after 1 seconds" 结尾。
func TestBashAbortKillsTheProcessGroup(t *testing.T) // Review Focus 2
// "sleep 30 & echo $!; wait"，200 毫秒后取消 ctx。2 秒内返回，文字以 "Command aborted" 结尾。
// 用输出里的 pid 调 syscall.Kill(pid, 0)，1 秒内得到「没有这个进程」。
func TestBashDoesNotWaitForBackgroundChildren(t *testing.T) // Review Focus 2
// "sleep 30 & echo started"：3 秒内返回，文字包含 "started"。测试结束时杀掉那个 sleep。
func TestBashKeepsOnlyTheTailOfEndlessOutput(t *testing.T) // Review Focus 2
// "yes"，timeout 1。返回的文字不超过 MaxBytes 加 200 字节，包含 "[Showing lines"，以 "Command timed out after 1 seconds" 结尾。
func TestBashTruncationNotice(t *testing.T)
// "seq 1 3000"：文字以 "[Showing lines 1001-3000 of 3000.]" 结尾，第一行是 "1001"。
func TestCodingToolOrder(t *testing.T)
// Coding(root) 的名字依次是 read、bash、edit、write。
```

- [ ] **Step 2: 运行，确认失败。** `cd chapters/06-harness && go test ./tools/`，预期编译失败。

- [ ] **Step 3: 实现。** 进程组用 `syscall.SysProcAttr{Setpgid: true}`，杀进程组是 `syscall.Kill(-pid, syscall.SIGKILL)`，挂在 `cmd.Cancel` 上；`cmd.WaitDelay` 设 1 秒。

- [ ] **Step 4: 运行，确认通过。** `go test -race -count=3 ./...` 通过。测试结束后 `pgrep -f "sleep 30"` 没有这些测试留下的进程。

- [ ] **Step 5: 提交。**

```bash
git add chapters/06-harness
git commit -m "feat(ch06): add the write, edit and bash tools and output truncation"
```

---

### Task 2: 第 6 章代码（下）：系统提示词、会话对象、一次性输出

**Files:**
- Create: `harness/context_files.go`、`harness/system_prompt.go`、`harness/agent_session.go`、`modes/print.go`、`cmd/afz/main.go`
- Modify: `demo/main.go`
- Test: `harness/context_files_test.go`、`harness/system_prompt_test.go`、`harness/agent_session_test.go`、`modes/print_test.go`、`cmd/afz/main_test.go`

**Interfaces:**
- Consumes: 任务 1 的 `tools.Coding`；第 5 章的 `agent.Agent`。
- Produces:

```go
// harness/context_files.go
// ContextFile is one project instruction file.
type ContextFile struct {
	Path    string // absolute
	Content string
}

// LoadContextFiles returns the AGENTS.md of cwd and of each directory above it, outermost first.
// The walk stops after the directory ceiling; an empty ceiling means the filesystem root.
func LoadContextFiles(cwd, ceiling string) ([]ContextFile, error)
```

```go
// harness/system_prompt.go
type PromptOptions struct {
	Tools        []agent.Tool
	ContextFiles []ContextFile
	Cwd          string
}

// BuildSystemPrompt renders the sections in a fixed order: preamble, tools, rules, project context, cwd.
func BuildSystemPrompt(opts PromptOptions) string
```

```go
// harness/agent_session.go
type SessionOptions struct {
	Cwd            string        // absolute; where the search for AGENTS.md starts
	Stream         ai.StreamFunc
	Tools          []agent.Tool
	ContextCeiling string // passed to LoadContextFiles
}

// AgentSession is the harness around one Agent. Every interface talks to this object.
type AgentSession struct{ /* unexported */ }

// CreateAgentSession loads the context files, builds the system prompt and creates the Agent.
func CreateAgentSession(opts SessionOptions) (*AgentSession, error)

func (s *AgentSession) Prompt(ctx context.Context, text string) error
func (s *AgentSession) Steer(text string)
func (s *AgentSession) FollowUp(text string)
func (s *AgentSession) Abort()
func (s *AgentSession) Subscribe(listener func(agent.AgentEvent)) (unsubscribe func())
func (s *AgentSession) Messages() []agent.AgentMessage
func (s *AgentSession) IsStreaming() bool
func (s *AgentSession) SystemPrompt() string
```

```go
// modes/print.go
// RunPrint sends one prompt and writes the text of the last assistant message to out, followed by a newline.
// It returns an error when the run ended in error or aborted (nothing is written), or was cut off
// by the output limit (the text is written first).
func RunPrint(ctx context.Context, s *harness.AgentSession, prompt string, out io.Writer) error
```

- 系统提示词的格式固定。各段之间空一行；除开头那一段，每段包在一对标签里：

```
You are a coding assistant running inside afz, a small coding agent harness. Help users inspect files, run commands, and modify code.

<tools>
- read: <read 的描述>
- bash: <bash 的描述>
</tools>

<rules>
- Use read to examine files instead of cat or sed.
- Use edit for targeted changes and write only for new files or complete rewrites.
- Be concise in your responses.
- Show file paths clearly when working with files.
</rules>

<project_context>
Project-specific instructions and guidelines:

<project_instructions path="/work/AGENTS.md">
用中文回答。
</project_instructions>
</project_context>

<cwd>
/work
</cwd>
```

  - `<tools>` 每个工具一行；没有工具时是一行 `(none)`。
  - 规则的第一条只在有 `read` 工具时出现，第二条只在 `edit` 和 `write` 都有时出现，后两条总是出现。
  - `<project_context>` 只在有说明文件时出现，文件按 `LoadContextFiles` 给的顺序排，文件内容去掉结尾的空白。
- `LoadContextFiles`：每个目录只认 `AGENTS.md` 这一个名字；目录里没有就跳过；有但读不出来就返回错误，写明路径。
- `CreateAgentSession`：`Cwd` 为空或不是目录、`Stream` 为 nil 时返回错误，文字写明缺的是哪一项。相对的 `Cwd` 先转成绝对路径。
- `LoadContextFiles` 比较 `cwd` 和 `ceiling` 之前先解析两者的符号链接。
- `RunPrint` 返回的错误文字：出错和中断用那条助手消息的 `ErrorMessage`；被截断是 `the answer was cut off by the model's output limit`。
- `cmd/afz/main.go`：`main` 只做接线，逻辑在一个可测的函数里。

```go
// deps is everything run takes from the outside world, so tests can replace it.
type deps struct {
	Getenv    func(string) string
	Getwd     func() (string, error)
	Stdout    io.Writer
	Stderr    io.Writer
	NewStream func(cfg ai.OpenAIConfig) ai.StreamFunc
}

// run is the whole program; it returns the exit code.
func run(ctx context.Context, args []string, d deps) int
```

  - `afz -p "提示词"`：环境变量经 `ai.OpenAIConfigFromEnv` 读出，在当前目录创建会话，工具是 `tools.Coding(当前目录)`，交给 `RunPrint`。成功时退出码 0。
  - 没有 `-p`，或者 `-p` 之外还有多余的参数：向标准错误打印 `usage: afz -p "prompt"`，退出码 2。
  - 环境变量缺失、会话创建失败、`RunPrint` 返回错误：向标准错误打印 `error: <原因>`，退出码 1。
  - `main` 用 `signal.NotifyContext` 把 Ctrl+C 变成 `ctx` 的取消。

- [ ] **Step 1: 写失败的测试。**

```go
// context_files_test.go
func TestLoadContextFilesOutermostFirst(t *testing.T)
// 临时目录 r 下建 r/AGENTS.md（"外层"）、r/a/b/AGENTS.md（"内层"），r/a 里没有。
// LoadContextFiles(r/a/b, r) 返回两个，Content 依次是 "外层"、"内层"，Path 是绝对路径。
func TestLoadContextFilesStopsAtCeiling(t *testing.T)
// r/AGENTS.md、r/a/AGENTS.md。LoadContextFiles(r/a, r/a) 只返回 r/a 的那一个。
func TestLoadContextFilesNoneFound(t *testing.T)
// 返回空切片和 nil 错误。
func TestLoadContextFilesUnreadable(t *testing.T)
// AGENTS.md 是一个目录。返回的错误文字包含它的路径。

// system_prompt_test.go
func TestBuildSystemPromptExactText(t *testing.T)
// 两个工具（read、bash，描述用任务 1 的原文）、一个说明文件、Cwd "/work"：结果和上面的样例逐字相同
//（<tools> 里的描述换成原文，规则里没有第二条）。
func TestBuildSystemPromptWithoutToolsOrContext(t *testing.T)
// 没有工具：<tools> 里是 "(none)"，规则只有后两条。没有说明文件：结果不含 "<project_context>"。

// agent_session_test.go
func TestCreateAgentSessionSendsSystemPromptAndTools(t *testing.T)
// 临时目录里有 AGENTS.md。Prompt 之后 faux.Calls()[0].SystemPrompt == s.SystemPrompt()，其中包含 AGENTS.md 的内容；
// Calls()[0].Tools 的名字是 read、bash、edit、write。
func TestCreateAgentSessionRejectsMissingOptions(t *testing.T)
func TestAgentSessionEditsAndRunsAFile(t *testing.T)
// 脚本：read hello.sh；edit 把 hello 换成 你好；bash "sh hello.sh"；文本。四轮之后文件内容已改，
// 第三条工具结果的文字是 "你好\n"。
func TestAgentSessionSteerAndAbortReachTheAgent(t *testing.T)

// print_test.go
func TestRunPrintWritesTheLastAnswer(t *testing.T)
// 脚本：调用 read；文本 "答案"。out 里恰好是 "答案\n"。
func TestRunPrintReportsErrorAndAbort(t *testing.T)
// 脚本是一条 StopReason 为 error、ErrorMessage 为 "boom" 的消息：返回的错误文字包含 "boom"，out 为空。
func TestRunPrintReportsTruncation(t *testing.T)
// StopReason 为 length、文本 "半句"：out 是 "半句\n"，返回错误。

// main_test.go
func TestRunPrintsTheAnswer(t *testing.T)
// NewStream 返回一个 faux。run(ctx, []string{"-p", "你好"}, d) == 0，Stdout 是答案加换行，Stderr 为空。
func TestRunWithoutPromptPrintsUsage(t *testing.T)   // 退出码 2
func TestRunReportsMissingEnv(t *testing.T)          // 退出码 1，Stderr 提到 AFZ_BASE_URL
```

- [ ] **Step 2: 运行，确认失败。** `go test ./...`，预期编译失败。

- [ ] **Step 3: 实现。** `AgentSession` 这一章只是把文字包成 `ai.UserMessage` 再转给 `Agent`；后面各章往它上面加东西。

- [ ] **Step 4: 运行，确认通过。** `go test -race -count=3 ./...` 通过。

- [ ] **Step 5: 重写 `demo/main.go`。** 去掉 `--real`。在临时目录里放 `AGENTS.md`（内容 `用中文回答。`）和 `hello.sh`（内容 `echo hello`），`ContextCeiling` 设成这个临时目录。输出里临时目录的路径一律替换成 `/work`。三段：
  - `== 系统提示词 ==`：打印 `s.SystemPrompt()`。
  - `== 改一个文件，再运行它 ==`：`TestAgentSessionEditsAndRunsAFile` 的那个脚本。工具开始时打印一行 `[工具] <名字> <模型发来的参数原文>`，工具结束时打印一行 `[结果] <结果的第一行>`（出错时是 `[出错] `，后面还有行就加 `…`），助手消息有文字时打印一行 `[回答] <文字>`；最后打印 `hello.sh` 的内容。
  - `== 一次性输出 ==`：另一个会话，`RunPrint` 把答案写到标准输出。

- [ ] **Step 6: 提交。**

```bash
git add chapters/06-harness
git commit -m "feat(ch06): assemble the system prompt, the session and print mode"
```

---

### Task 3: 第 6 章 README

**Files:**
- Create: `chapters/06-harness/README.md`

- [ ] **Step 1: 读 pi 的对应源码**（路径相对 `packages/coding-agent/`）：`src/core/system-prompt.ts` 的 `buildSystemPromptSections`（第 128 行）和 `buildRules`（第 88 行）；`src/core/resource-loader.ts` 的 `loadContextFileFromDir`（第 214 行）和 `loadProjectContextFiles`（第 262 行）；`src/core/tools/` 下的 `read.ts`、`write.ts`、`edit.ts`、`bash.ts`、`truncate.ts`（第 11、12 行的两个上限）；`src/core/sdk.ts` 的 `createAgentSession`（第 191 行）；`src/modes/print-mode.ts`。

- [ ] **Step 2: 按规范写 README。** 要讲清的内容：
  - 问题：第 5 章的 `Agent` 能跑，但它不知道自己在哪个目录、能做什么、这个项目有什么规矩，手里也只有一个读文件的工具。把这些补齐的那一层就是 harness。
  - 例子：贯穿全章的是 demo 里那个 `hello.sh`：读它、把 `hello` 改成 `你好`、运行它。
  - 做法：系统提示词的五段各放什么、为什么是这个顺序（离用户消息最近的是工作目录和项目自己的规矩）；`AGENTS.md` 从当前目录往上找、外层在前；四个工具各自的参数和返回的文字；`edit` 为什么要求原文恰好出现一次；截断为什么文件留开头、命令输出留结尾；`CreateAgentSession` 把什么接在一起；`RunPrint` 和退出码。
  - 至少包含这些试验：把 `AGENTS.md` 的内容改掉再看系统提示词；让 `edit` 的 `oldText` 在文件里出现两次；让命令输出三千行；让命令退出码非零，看模型拿到什么。
  - 必须讲的 Go 主题：`os/exec` 怎样起子进程、合并两个输出；进程组和为什么只杀 bash 不够；`cmd.WaitDelay` 在等什么。
  - 必须写明的边界：`bash` 工具以运行 agent 的这个用户的权限执行任何命令，文件工具可以读写任何路径。第 10 章处理这件事。
  - 对照 pi 要核对并写出的点：pi 的提示词是带名字的小节，顺序是 preamble、tools、rules、docs、addendum、project_context、skills、cwd，没有日期；pi 每个目录认五个文件名、先加载全局目录里的那一份；pi 的 `edit` 一次收一组替换，精确匹配不上时再做一次宽松匹配；pi 的两个截断上限和这一章相同（2000 行、50 KB）；pi 的 `bash` 把完整输出另存到临时文件并在提示里给出路径；pi 的 print 模式在出错、被中断、被截断时退出码都是 1；pi 的默认工具也是这四个。

- [ ] **Step 3: 核对。** `PI_REPO=<pi 仓库> make check` 输出 `ok: 6 chapters`。`make test` 通过。

- [ ] **Step 4: 通读，删掉只描述历史的句子。**

- [ ] **Step 5: 提交。**

```bash
git add chapters/06-harness/README.md
git commit -m "docs(ch06): explain the system prompt, the built-in tools and print mode"
```

---

### Task 4: 第 6 章配图

**Files:**
- Create: `chapters/06-harness/illustration/*`、`chapters/06-harness/diagram/*`、`docs/diagrams/ch06/*`
- Modify: `chapters/06-harness/README.md`（只插入图片）

- [ ] **Step 1: 列图。** 按配图规范列出每张图放在哪一节、画面、图里的字。候选的地方：章首（铁头给光着的循环套上一层壳）；`AGENTS.md` 从里往外找；`edit` 的「恰好一处」；截断留头还是留尾。示意图候选：系统提示词的五段和它们各自从哪来。

- [ ] **Step 2: 出图、逐张检查、压缩、插入 README。**

- [ ] **Step 3: 核对。** `PI_REPO=<pi 仓库> make check` 输出 `ok: 6 chapters`。README 里每个图片链接都指向存在的文件。

- [ ] **Step 4: 提交。**

```bash
git add chapters/06-harness/illustration chapters/06-harness/diagram docs/diagrams/ch06 chapters/06-harness/README.md
git commit -m "docs(ch06): add illustrations and diagrams"
```

---

## 第 7 章 两种界面：交互式终端与 JSON 事件流（`chapters/07-modes`）

### Task 5: 第 7 章代码：JSON 模式和交互模式

**Files:**
- Create: `chapters/07-modes/`（从 `06-harness` 拷贝）
- Create: `ai/json.go`、`agent/json.go`、`modes/json.go`、`modes/interactive.go`
- Modify: `agent/agent.go`、`agent/agent_test.go`、`harness/agent_session.go`、`harness/agent_session_test.go`、`cmd/afz/main.go`、`cmd/afz/main_test.go`、`demo/main.go`
- Test: `ai/json_test.go`、`agent/json_test.go`、`modes/json_test.go`、`modes/interactive_test.go`

**Interfaces:**
- Consumes: 任务 2 的 `harness.AgentSession`、`modes.RunPrint`。
- Produces:

```go
// ai/json.go: each type writes the wire format of the Global Constraints.
func (m UserMessage) MarshalJSON() ([]byte, error)
func (m AssistantMessage) MarshalJSON() ([]byte, error)
func (m ToolResultMessage) MarshalJSON() ([]byte, error)
func (c TextContent) MarshalJSON() ([]byte, error)
func (c ToolCall) MarshalJSON() ([]byte, error)
```

```go
// agent/json.go
// MarshalEvent encodes an event as one JSON object whose first field is "type". The output has no newline
// and does not escape <, > or &.
func MarshalEvent(e AgentEvent) ([]byte, error)
```

```go
// agent/agent.go
// ErrNothingQueued is returned by Continue when both queues are empty.
var ErrNothingQueued = errors.New("nothing to continue from: the steering and follow-up queues are empty")

// HasQueuedMessages reports whether a steering or follow-up message is waiting.
func (a *Agent) HasQueuedMessages() bool

// Continue starts a run from the queued messages: the steering queue if it holds any, otherwise the
// follow-up queue. It blocks like Prompt and returns ErrBusy while a run is active.
func (a *Agent) Continue(ctx context.Context) error
```

```go
// harness/agent_session.go
func (s *AgentSession) HasQueuedMessages() bool
func (s *AgentSession) Continue(ctx context.Context) error
```

```go
// modes/json.go
// RunJSON sends one prompt and writes every event as one line of JSON.
// The return value follows RunPrint: an error when the run ended in error, aborted or cut off.
func RunJSON(ctx context.Context, s *harness.AgentSession, prompt string, out io.Writer) error

// modes/interactive.go
type InteractiveOptions struct {
	In        io.Reader        // the user's input, one message per line
	Out       io.Writer
	Interrupt <-chan os.Signal // one value per Ctrl+C
}

// RunInteractive reads lines until the input ends or the user quits.
func RunInteractive(ctx context.Context, s *harness.AgentSession, opts InteractiveOptions) error
```

- 各事件的字段名：`message_start` 和 `message_end` 是 `message`；`message_update` 是 `assistantEvent`；`tool_execution_start` 是 `toolCallId`、`toolName`、`args`（字符串，理由同 `arguments`）；`tool_execution_end` 是 `toolCallId`、`toolName`、`result`；`turn_end` 是 `message`、`toolResults`（没有工具结果时是 `[]`）；`agent_end` 是 `messages`；`agent_start` 和 `turn_start` 只有 `type`。
- `RunJSON` 输出的每一行就是 `MarshalEvent` 的结果加一个换行，一个事件也不过滤。
- `RunInteractive` 的行为：
  - 空闲时打印提示符 `> `（没有换行）等输入。空行忽略。`/quit` 结束，返回 nil。其他行作为提示词开始一次运行。
  - 运行中读到一行：调用 `Steer`，打印 `(已插话，这一轮结束后送到)`。
  - 运行中收到一次 `Interrupt`：调用 `Abort`。空闲时收到：结束，返回 nil。
  - 输入结束（EOF）：空闲时返回 nil；运行中等这次运行结束再返回 nil。
  - `ctx` 取消：中断当前运行，等它结束，返回 nil。
  - 一次运行结束时，`HasQueuedMessages()` 为真就立刻用 `Continue` 再开一次运行，否则回到提示符。运行以出错或中断结束时不接着跑，回到提示符；这时队列里还有消息就先打印一行 `(有插话还没送到，会和你的下一条消息一起发出)`。
  - 空闲时提交一行而队列里还有消息：先 `Steer` 这一行，再用 `Continue` 开始运行，模型收到的顺序就是输入的顺序。
  - 运行中输入 `/quit`：中断这次运行，等它结束，返回 nil。这一行不发给模型。
  - 中断还没完成时又收到一次 `Interrupt`：立刻返回 nil，不等这次运行。这是工具不理会取消时的出路。
  - 显示：助手的文字随增量到达原样写出，一条助手消息结束时换行；工具开始时一行 `[工具] read {"path":"a.txt"}`；工具结束时一行 `[结果] ` 加结果的第一行（最多 80 个字符，后面还有内容就加 `…`），出错的结果用 `[出错] `；助手消息以出错结束时一行 `[出错] ` 加 `ErrorMessage`，被中断时一行 `[已中断]`。
  - 所有对 `Out` 的写入都在同一个 goroutine 里。一行输入可以超过 64 KB。
- `cmd/afz`：`-p` 之外加 `--mode`，取值 `text`（默认）或 `json`，只和 `-p` 一起用。没有 `-p` 时进入交互模式，标准输入是 `In`，`os.Interrupt` 接到 `Interrupt` 上，这时 Ctrl+C 不再取消 `ctx`。`deps` 加一个 `Stdin io.Reader` 和一个 `Interrupt <-chan os.Signal`。

- [ ] **Step 1: 拷贝上一章，删掉 `README.md`、`diagram/`、`illustration/`，写失败的测试。**

```go
// ai/json_test.go
func TestMarshalMessagesExactBytes(t *testing.T)
// json.Marshal(ai.Message(ai.UserMessage{Text: "你好"})) == `{"role":"user","text":"你好"}`
// 助手消息（一段文本、一个工具调用，StopReason toolUse，Usage{7,8}）和工具结果消息，输出和 Global Constraints 里的三行样例逐字节相同。
func TestMarshalKeepsInvalidArguments(t *testing.T)
// ToolCall.Arguments 是 `{"pa`（不是合法 JSON）和空切片：Marshal 都成功，"arguments" 分别是 "{\"pa" 和 ""。
func TestMarshalErrorMessageOnlyWhenSet(t *testing.T)
// StopReason error、ErrorMessage "boom"：有 "errorMessage":"boom"。正常消息的输出里没有 errorMessage。
func TestMarshalEmptyAssistantContent(t *testing.T)
// Content 为 nil："content":[]，不是 null。

// agent/json_test.go
func TestMarshalEventExactLines(t *testing.T)
// 逐个事件比对：
// AgentStart → {"type":"agent_start"}
// MessageEnd{UserMessage{"你好"}} → {"type":"message_end","message":{"role":"user","text":"你好"}}
// MessageUpdate + EventTextDelta{0,"你好"} → {"type":"message_update","assistantEvent":{"type":"text_delta","contentIndex":0,"delta":"你好"}}
// MessageUpdate + EventToolCallStart（Partial 的第 0 块是 id=call_1、name=read 的工具调用）
//   → {"type":"message_update","assistantEvent":{"type":"toolcall_start","contentIndex":0,"id":"call_1","toolName":"read"}}
// MessageUpdate + EventToolCallDelta{0,`{"pa`} → …"assistantEvent":{"type":"toolcall_delta","contentIndex":0,"delta":"{\"pa"}}
// MessageUpdate + EventToolCallEnd → …"assistantEvent":{"type":"toolcall_end","contentIndex":0,"toolCall":{"type":"toolCall","id":"call_1","name":"read","arguments":"{\"path\":\"a.txt\"}"}}}
// ToolExecutionStart → {"type":"tool_execution_start","toolCallId":"call_1","toolName":"read","args":"{\"path\":\"a.txt\"}"}
// TurnEnd 没有工具结果 → …"toolResults":[]}
func TestMarshalEventDoesNotEscapeHTML(t *testing.T)
// 文本 "a < b && c"：输出里是原样的 < 和 &。

// agent/agent_test.go 追加
func TestAgentContinueRunsSteeringThenFollowUp(t *testing.T)
// 空闲时 Steer("甲")、FollowUp("乙")。HasQueuedMessages 为真。Continue：第一次请求的最后一条消息是 "甲"；
// 运行本来要停时 "乙" 进入对话。结束后 HasQueuedMessages 为假。
func TestAgentContinueWithEmptyQueues(t *testing.T)
// errors.Is(err, ErrNothingQueued)，模型没有被请求。
func TestAgentContinueWhileRunningReturnsErrBusy(t *testing.T)

// modes/json_test.go
func TestRunJSONWritesOneEventPerLine(t *testing.T)
// 读文件再回答的脚本。每一行都能被 json.Unmarshal 成 struct{ Type string }；Type 的序列和订阅者看到的事件序列相同；
// 第一行是 {"type":"agent_start"}。
func TestRunJSONReportsError(t *testing.T)

// modes/interactive_test.go：In 用 io.Pipe，模型是一个能被测试卡住和放行的 StreamFunc，每个测试 5 秒超时。
func TestInteractiveAnswersALine(t *testing.T)
// 写入 "你好\n"，再关闭 In。Out 里依次出现 "> "、答案的文字。RunInteractive 返回 nil。
func TestInteractiveLineDuringRunSteers(t *testing.T)
// 模型卡在第一轮（调用 read）时写入第二行。Out 出现 "(已插话，这一轮结束后送到)"。放行后，
// 第二次请求的最后一条消息是这一行。
func TestInteractiveInterruptAbortsTheRunButNotTheProgram(t *testing.T)
// 运行中送一次 Interrupt：Out 出现 "[已中断]"，随后再次出现 "> "；再写一行还能得到回答。
func TestInteractiveInterruptWhenIdleExits(t *testing.T)
func TestInteractiveQuitCommand(t *testing.T)
func TestInteractiveEOFWaitsForTheRun(t *testing.T)
// 写入一行后立刻关闭 In，这时模型还卡着。放行后 RunInteractive 才返回，Out 里有完整的答案。
func TestInteractiveQueuedLineIsNotLost(t *testing.T) // Review Focus 3
// 模型只回文本。在流的最后一个事件之后、运行返回之前写入一行（用 StreamFunc 的收尾处卡住来定时）。
// 不再写任何输入：模型被请求第二次，第二次请求的最后一条消息是那一行。
func TestInteractiveShowsToolsAndErrors(t *testing.T)
// Out 里有 `[工具] read {"path":"a.txt"}`、以 "[结果] " 开头的一行；工具出错时是 "[出错] "；
// 100 个字符的单行结果被截成 80 个字符加 "…"。
func TestInteractiveLongLine(t *testing.T)
// 一行 100 KB 的输入被完整送到模型。

// cmd/afz/main_test.go 追加
func TestRunJSONMode(t *testing.T)         // -p x --mode json：Stdout 的每一行都是 JSON
func TestRunRejectsUnknownMode(t *testing.T) // 退出码 2
func TestRunInteractiveFromStdin(t *testing.T) // 没有 -p，Stdin 是 "你好\n"：Stdout 里有答案，退出码 0
```

- [ ] **Step 2: 运行，确认失败。** `cd chapters/07-modes && go test ./...`，预期编译失败。

- [ ] **Step 3: 实现。** 交互模式的主循环是一个 `select`：输入行、`Interrupt`、事件、运行结束、`ctx.Done()`。读输入的 goroutine 只管把行送进 channel；事件监听器只管把事件送进 channel；是否在运行这个状态只有主循环读写。

- [ ] **Step 4: 运行，确认通过。** `go test -race -count=5 ./...` 通过。

- [ ] **Step 5: 改写 `demo/main.go`。**
  - 默认：`== JSON 模式 ==`，在放有 `hello.sh` 的临时目录里，脚本是「读 `hello.sh`，再回答」，`RunJSON` 写到标准输出。
  - `go run ./demo -i`：交互模式，背后是一个假模型：按顺序循环使用三条写好的回答，其中一条先调用 `read`；每个事件之间停 300 毫秒，每条回答长到一次运行持续 6 到 10 秒，这样来得及试插话和 Ctrl+C。停顿在 `ctx` 取消时立刻结束。这个入口的输出不进 README 的 `demo` 块。

- [ ] **Step 6: 提交。**

```bash
git add chapters/07-modes
git commit -m "feat(ch07): add JSON mode and the interactive mode"
```

---

### Task 6: 第 7 章 README

**Files:**
- Create: `chapters/07-modes/README.md`

- [ ] **Step 1: 读 pi 的对应源码**（路径相对 `packages/coding-agent/`）：`src/modes/print-mode.ts` 的 JSON 分支（第 128 行起）和 `src/modes/json-event.ts` 的 `toJsonEvent`（第 48 行）；`docs/json.md`；`src/modes/interactive/interactive-mode.ts` 里 Ctrl+C（第 4534 行附近）、Escape（第 3283 行附近）、运行中提交输入（第 3596、4773 行附近）；`src/modes/rpc/` 和 `docs/rpc.md`；`src/main.ts` 第 954 到 1090 行（创建会话、按模式分发）；`packages/agent/src/agent.ts` 的 `hasQueuedMessages`（第 334 行）；`src/core/agent-session.ts` 的 `_handlePostAgentRun`（第 2064 行起）。

- [ ] **Step 2: 按规范写 README。** 要讲清的内容：
  - 问题：同一个会话要接到不同的入口上：给人看的终端，给另一个程序读的事件流。界面不该知道循环怎么跑，循环也不该知道谁在看。
  - 例子：JSON 模式跑「读 `hello.sh` 再回答」；交互模式里先问一句，在它读文件时补一句，再按一次 Ctrl+C。
  - 做法：三种界面拿到的是同一个 `*harness.AgentSession`，只用它的 `Prompt`、`Subscribe`、`Steer`、`Abort`；消息和事件怎样变成 JSON，为什么 `arguments` 是字符串，为什么 `message_update` 不带整条消息；交互模式的主循环为什么是一个 `select`，为什么所有输出都从一个 goroutine 写；Ctrl+C 怎样从信号变成 `Abort`；运行结束的瞬间提交的一行怎样不丢（`HasQueuedMessages` 和 `Continue`）。
  - 至少包含这些试验：`go run ./demo | head -5` 看前几行；把 `demo -i` 跑起来，插一句话；按 Ctrl+C 看 `[已中断]`；让读者把「运行结束后检查队列」那两行注释掉，重现那一行被留到下一次输入才处理。
  - 必须讲的 Go 主题：`MarshalJSON` 方法和接口值的动态分派；`os/signal`；`select`；为什么不用带默认上限的 `bufio.Scanner`。
  - 对照 pi 要核对并写出的点：pi 的 JSON 模式先输出一行会话头，再每个事件一行，`message_update` 同样去掉累计的消息；pi 的交互模式是全屏终端界面，Escape 中断运行，Ctrl+C 清空输入框、连按两次退出；pi 里运行中按 Enter 是插话，Alt+Enter 是后续消息；pi 的 `_handlePostAgentRun` 在队列非空时调用 `agent.continue()`；pi 还有 RPC 模式，标准输入进命令、标准输出出事件，只列出它有哪几类命令；print、交互、RPC 三种模式都从 `main.ts` 的同一个会话运行时分发。

- [ ] **Step 3: 核对。** `PI_REPO=<pi 仓库> make check` 输出 `ok: 7 chapters`。`make test` 通过。

- [ ] **Step 4: 通读，删掉只描述历史的句子。**

- [ ] **Step 5: 提交。**

```bash
git add chapters/07-modes/README.md
git commit -m "docs(ch07): explain JSON mode and the interactive mode"
```

---

### Task 7: 第 7 章配图

**Files:**
- Create: `chapters/07-modes/illustration/*`、`chapters/07-modes/diagram/*`、`docs/diagrams/ch07/*`
- Modify: `chapters/07-modes/README.md`（只插入图片）

- [ ] **Step 1: 列图。** 候选的地方：章首（同一个会话，三个窗口）；Ctrl+C 停的是这一次运行，不是程序；刚好在结束时递进来的那张纸条。示意图候选：一个事件和它的那一行 JSON 逐字段对应；主循环的 `select` 有哪几路。

- [ ] **Step 2 到 Step 4** 同任务 4，目录换成 `07-modes` 和 `ch07`，核对时是 `ok: 7 chapters`，提交信息 `docs(ch07): add illustrations and diagrams`。

---

## 第 8 章 会话持久化（`chapters/08-sessions`）

### Task 8: 第 8 章代码：会话文件、继续和分支

**Files:**
- Create: `chapters/08-sessions/`（从 `07-modes` 拷贝）
- Create: `harness/session_manager.go`、`harness/session_files.go`
- Modify: `ai/json.go`、`ai/json_test.go`、`agent/agent.go`、`agent/agent_test.go`、`harness/agent_session.go`、`harness/agent_session_test.go`、`modes/interactive.go`、`modes/interactive_test.go`、`cmd/afz/main.go`、`cmd/afz/main_test.go`、`demo/main.go`，以及其他因为 `SessionOptions` 多了必填的 `Session` 而要跟着改的测试
- Test: `harness/session_manager_test.go`、`harness/session_files_test.go`

**Interfaces:**
- Consumes: 任务 5 的 `MarshalJSON` 方法。
- Produces:

```go
// ai/json.go
// UnmarshalMessage decodes what the MarshalJSON methods of the three message types wrote.
func UnmarshalMessage(data []byte) (Message, error)

// agent/agent.go
// SetMessages replaces the transcript. It returns ErrBusy while a run is active.
func (a *Agent) SetMessages(messages []AgentMessage) error
```

```go
// harness/session_manager.go
const SessionVersion = 1

// SessionEntry is one line of a session file after the header.
type SessionEntry struct {
	ID       string
	ParentID string // "" for an entry without a parent
	Message  agent.AgentMessage
}

// SessionManager holds the tree of one session and appends to its file.
type SessionManager struct{ /* unexported */ }

// OpenSession loads the file at path. A missing file is a new session; the file is created by the first AppendMessage.
func OpenSession(path string) (*SessionManager, error)

// InMemorySession keeps the tree in memory and never touches the disk.
func InMemorySession() *SessionManager

// AppendMessage adds an entry under the current leaf, writes its line and makes it the leaf.
func (m *SessionManager) AppendMessage(message agent.AgentMessage) (SessionEntry, error)

// Entries returns every entry in file order.
func (m *SessionManager) Entries() []SessionEntry

// LeafID is the entry the next AppendMessage hangs under; "" in an empty session.
func (m *SessionManager) LeafID() string

// Branch moves the leaf to an earlier entry. Nothing is written until the next AppendMessage.
func (m *SessionManager) Branch(id string) error

// BuildContext returns the messages on the path from the root to the leaf.
func (m *SessionManager) BuildContext() []agent.AgentMessage

// Path is the file of the session; "" for an in-memory session.
func (m *SessionManager) Path() string

// RenderTree draws the tree as text, one entry per line.
func RenderTree(m *SessionManager) string
```

```go
// harness/session_files.go
// SessionDir is where the sessions of cwd live: <home>/.afz/sessions/--<cwd with every path separator turned into a dash, leading separator dropped>--
func SessionDir(home, cwd string) string

// NewSessionPath names a new file in dir after the moment it is created, in UTC: 20261201T030405.000000000Z.jsonl
func NewSessionPath(dir string, now time.Time) string

// MostRecentSession returns the .jsonl file in dir that was modified last.
func MostRecentSession(dir string) (path string, found bool, err error)
```

```go
// harness/agent_session.go
type SessionOptions struct {
	// … the fields of chapter 7 …
	Session *SessionManager // required; InMemorySession() when nothing should be saved
}

// Branch moves the session to an earlier entry and resets the Agent's transcript to that path.
// It returns agent.ErrBusy while a run is active.
func (s *AgentSession) Branch(entryID string) error

func (s *AgentSession) SessionManager() *SessionManager
```

- 文件格式。第一行是会话头，之后每行一条记录：

```
{"type":"session","version":1}
{"type":"message","id":"1","parentId":null,"message":{"role":"user","text":"package.json 里有什么？"}}
{"type":"message","id":"2","parentId":"1","message":{"role":"assistant","content":[…],"stopReason":"toolUse","usage":{"input":7,"output":8}}}
```

  - `id` 是从 1 起的十进制数，新记录的 `id` 是已有最大值加一。
  - 追加：文件不存在时先建父目录，一次写出会话头和这条记录；存在时只追加一行。文件结尾不是换行（上次写了半行）时先补一个换行。写失败时内存里的树退回追加之前的样子；只要这一行有任何字节可能已经进了文件，它的 `id` 就不再发给别的记录。
  - 加载：第一行不是合法的会话头，或 `version` 大于 `SessionVersion`，返回错误。之后解析不了的行跳过。`type` 不是 `message` 的记录，或 `parentId` 指向不存在的 `id`，返回错误，写明行号。加载后叶子是文件里的最后一条记录。
- `Branch(id)`：`id` 不存在时返回错误。从根到 `id` 的路径上有工具调用还没有对应的工具结果时返回错误，文字写明是哪条记录、可以改从哪条记录分支。以出错或中断结束的助手消息里的工具调用不算：循环不执行它们，发给模型时这条消息也会被去掉。
- `RenderTree`：一条记录一行，格式 `<id> <role>: <摘要>`。摘要是文字的前 30 个字符（换行换成空格，超出加 `…`）；带工具调用的助手消息在摘要后加 `[read]` 这样的名字。只有一个孩子的记录，孩子和它用同样的前缀，所以一段没有分叉的对话不会越排越靠右。有几个孩子的记录，孩子按 `id` 顺序排，每个孩子的第一行在前缀后加 `├─ `（最后一个加 `└─ `），这个孩子下面的各行在前缀后加 `│  `（最后一个加三个空格）。叶子那一行结尾加 ` ←`。
- `AgentSession`：
  - 创建时先修补：从根到叶子的路径上每个还没有结果的工具调用（进程在工具执行中被杀掉时会留下），按调用顺序各补一条工具结果存进会话，`IsError` 为真，文字是 `No result: the session ended before this tool finished.`。补不进去时 `CreateAgentSession` 返回错误。
  - `Agent` 的初始对话是修补之后的 `Session.BuildContext()`。
  - 在 `message_end` 时调用 `AppendMessage`。存盘的监听器最先订阅，所以别的订阅者看到 `message_end` 时这一行已经在文件里。
  - 存盘失败：记下第一个错误，中断这次运行，`Prompt` 返回这个错误，文字以 `save session: ` 开头。运行结束后把 `Agent` 的对话重置成 `Session.BuildContext()`，内存和文件重新一致。
- 交互模式加两条空闲时可用的命令：`/tree` 打印 `RenderTree`；`/branch <id>` 调用 `Branch`，成功时打印 `(已回到 <id>)` 和新的树，失败时打印 `[出错] ` 加原因。运行中输入这两条命令时打印 `(运行中不能用这条命令)`，不当作插话。
- `cmd/afz`：默认把会话存到 `NewSessionPath(SessionDir(家目录, 当前目录), 现在)`。`-c` 继续 `MostRecentSession` 找到的那个，没有就新建。`--session <路径>` 用指定的文件。`--no-session` 用 `InMemorySession()`。三个开关同时给出多于一个时退出码 2。`deps` 加 `UserHomeDir func() (string, error)` 和 `Now func() time.Time`。

- [ ] **Step 1: 拷贝上一章，删掉 `README.md`、`diagram/`、`illustration/`，写失败的测试。**

```go
// ai/json_test.go 追加
func TestUnmarshalMessageRoundTrips(t *testing.T)
// 三种消息各一条（助手消息带文本、工具调用、不合法的 arguments `{"pa`、ErrorMessage）：
// Marshal 再 UnmarshalMessage 得到 reflect.DeepEqual 的值。
func TestUnmarshalMessageRejectsUnknownRoleAndContent(t *testing.T)
// role "system"、content 里 type "image"：返回错误，文字包含那个名字。

// agent/agent_test.go 追加
func TestAgentSetMessages(t *testing.T)
// 空闲时替换成两条消息：Messages() 就是这两条，下一次请求带着它们。运行中调用返回 ErrBusy。

// harness/session_manager_test.go
func TestSessionFileExactBytes(t *testing.T)
// 依次追加一条用户消息、一条助手消息。文件内容逐字节等于三行：会话头、id 1（parentId null）、id 2（parentId "1"）。
func TestSessionNoFileUntilFirstAppend(t *testing.T)
// OpenSession 一个不存在的路径（父目录也不存在）：不出错，磁盘上什么都没有。AppendMessage 之后文件和目录都在。
func TestSessionReopenRestoresContextAndLeaf(t *testing.T)
// 追加四条，重新 OpenSession：Entries 长度 4，LeafID "4"，BuildContext 和追加时的消息 DeepEqual。
func TestSessionBranchForksTheTree(t *testing.T)
// 1 用户、2 助手、3 用户、4 助手。Branch("2")，追加一条用户消息：新记录 id "5"、ParentID "2"。
// BuildContext 是 1、2、5 的消息。重新打开文件：LeafID "5"，BuildContext 相同。
func TestSessionBranchRejectsUnknownIDAndOpenToolCalls(t *testing.T)
// 1 用户、2 助手（调用 read）、3 工具结果、4 助手。Branch("9") 出错。Branch("2") 出错，文字提到 2 和 3。Branch("3") 成功。
func TestSessionTornLastLine(t *testing.T) // Review Focus 4
// 文件是会话头、两条完整记录，后面接半行 `{"type":"message","id":"3","par`，结尾没有换行。
// OpenSession 成功，Entries 长度 2。再追加一条：它的 id 是 "3"，文件里它独占一行；重新打开得到 3 条记录。
func TestSessionRejectsBadHeaderVersionAndParent(t *testing.T)
// 第一行是 `{"type":"message",…}`；version 2；一条记录的 parentId 是 "7"（不存在）：各自返回错误，后两种的文字包含行号。
func TestSessionAppendFailureRollsBack(t *testing.T)
// 已有两条记录的会话文件设成只读（0o444）后追加：返回错误，Entries 和 LeafID 不变。
func TestInMemorySession(t *testing.T)
// 追加、分支、BuildContext 都可用，Path() == ""。
func TestRenderTree(t *testing.T)
// TestSessionBranchForksTheTree 的那棵树，结果逐字等于：
// 1 user: 第一问
// 2 assistant: 第一答
// ├─ 3 user: 第二问
// │  4 assistant: 第二答
// └─ 5 user: 换一个问法 ←
// 分叉里再分叉时前缀叠起来；50 条不分叉的记录每一行都从第 0 列开始。
// 一条带工具调用的助手消息显示成 `2 assistant: [read]`；40 个字符的文字截成 30 个加 "…"。

// harness/session_files_test.go
func TestSessionDir(t *testing.T)
// SessionDir("/home/u", "/work/my app") == "/home/u/.afz/sessions/--work-my app--"
func TestNewSessionPath(t *testing.T)
// 2026-12-01 03:04:05.000000006 UTC → "<dir>/20261201T030405.000000006Z.jsonl"。本地时区的时间先转成 UTC。
func TestMostRecentSession(t *testing.T)
// 目录不存在：found 为假，没有错误。三个文件 a.jsonl、b.jsonl、c.txt，用 os.Chtimes 让 a 最新：返回 a。

// harness/agent_session_test.go 追加
func TestAgentSessionSavesEveryMessage(t *testing.T)
// 读文件再回答的脚本。运行后文件里有 4 条记录，角色依次是 user、assistant、toolResult、assistant。
func TestAgentSessionSavesBeforeOtherListenersRun(t *testing.T)
// 一个订阅者在每个 message_end 里读文件：这条消息已经在里面。
func TestAgentSessionContinuesFromAFile(t *testing.T)
// 第一个会话跑一轮。用同一个文件 OpenSession，创建第二个会话（新的 faux），Prompt：
// 第二个 faux 收到的第一次请求带着前一轮的全部消息加新的这一条。
func TestAgentSessionBranch(t *testing.T)
// 两轮对话后 Branch 到第一条助手消息，再 Prompt：这次请求的消息是 第一问、第一答、新的问题。运行中调用 Branch 返回 ErrBusy。
func TestAgentSessionReportsSaveFailure(t *testing.T)
// 运行前把会话目录设成只读。Prompt 返回的错误以 "save session: " 开头；模型只被请求了一次或零次。

// modes/interactive_test.go 追加
func TestInteractiveTreeAndBranchCommands(t *testing.T)
// 两轮对话后输入 /tree：Out 里有带 " ←" 的一行。/branch 2：Out 出现 "(已回到 2)"。/branch 99：出现 "[出错] "。
func TestInteractiveBranchWhileRunning(t *testing.T)
// 运行中输入 /tree：Out 出现 "(运行中不能用这条命令)"，这一行没有进入对话。

// cmd/afz/main_test.go 追加
func TestRunSavesAndContinuesASession(t *testing.T)
// 第一次 run -p 甲：家目录（临时目录）下出现一个 .jsonl。第二次 run -c -p 乙：模型收到的请求带着甲那一轮。
func TestRunNoSession(t *testing.T)          // --no-session：家目录下没有新文件
func TestRunSessionFlagConflict(t *testing.T) // -c 和 --no-session 同时给：退出码 2
```

- [ ] **Step 2: 运行，确认失败。** `cd chapters/08-sessions && go test ./...`，预期编译失败。

- [ ] **Step 3: 实现。** `SessionManager` 的方法会被存盘的监听器（运行所在的 goroutine）和调用方同时用到，用一把锁保护。

- [ ] **Step 4: 运行，确认通过。** `go test -race -count=3 ./...` 通过。

- [ ] **Step 5: 改写 `demo/main.go`。** 会话文件放在临时目录里。三段：
  - `== 第一次运行 ==`：一轮「读 `hello.sh` 再回答」，然后原样打印会话文件。
  - `== 退出，再启动，继续 ==`：丢掉第一个会话对象，用同一个文件 `OpenSession`，新建会话，再问一句；打印模型这一次收到了几条消息、各是什么角色。
  - `== 从较早的记录分支 ==`：`Branch` 到第一轮的最后一条助手消息，换一个问题再问；打印 `RenderTree`。
  - `go run ./demo -i` 保留，会话用 `InMemorySession()`，这样 `/tree` 和 `/branch` 可以手动试。

- [ ] **Step 6: 提交。**

```bash
git add chapters/08-sessions
git commit -m "feat(ch08): persist sessions as an append-only tree"
```

---

### Task 9: 第 8 章 README

**Files:**
- Create: `chapters/08-sessions/README.md`

- [ ] **Step 1: 读 pi 的对应源码**（路径相对 `packages/coding-agent/`）：`src/core/session-manager.ts` 的会话头和版本号（第 41 到 50 行）、记录的种类（第 183 到 194 行）、`id` 的生成（第 276 到 284 行）、`buildSessionPath`（第 390 行起）、坏行的处理（第 619 到 627 行、第 666 到 673 行）、延迟写入（第 1172 到 1201 行）、`appendMessage`（第 1226 行）、`createBranchedSession`（第 1654 行附近）、会话目录和文件名（第 592 到 597 行、第 1091 行）、`continueRecent`（第 1815 行附近）；`src/core/agent-session.ts` 第 1216 到 1236 行（`message_end` 时存盘）和 `navigateTree`（第 4264 行起）；`docs/session-format.md`。

- [ ] **Step 2: 按规范写 README。** 要讲清的内容：
  - 问题：进程一退出，对话就没了。存下来之后还有两个需求：接着聊，和回到之前某一步换一条路走，而且不能丢掉原来那条路。
  - 例子：demo 的三段。让读者看着文件里的行一条一条多出来，每行的 `parentId` 指着上一行；分支之后新的一行指向的不是上一行。
  - 做法：为什么是一行一条记录、只追加（写到一半被杀，坏的最多是最后一行）；为什么每条记录带 `parentId`（一个文件装得下一棵树，分支不用复制文件）；叶子是什么，重建上下文就是从叶子走到根；在哪个时机存（`message_end`，循环自己不存任何东西）；分支为什么不能落在工具调用和它的结果之间；继续上次会话时「上次」怎么找。
  - 至少包含这些试验：跑完 demo 的第一段后用 `cat` 看文件；手动把文件最后一行删掉一半再打开；`demo -i` 里聊两轮，`/tree`，`/branch 2`，再问一句，再 `/tree`；试着 `/branch` 到一条带工具调用的助手消息上，看报错。
  - 必须讲的 Go 主题：`os.OpenFile` 的 `O_APPEND`；`json.RawMessage` 用来先看 `type` 再解码；写文件的监听器和调用方不在一个 goroutine 上，所以 `SessionManager` 有锁。
  - 对照 pi 要核对并写出的点：pi 的会话头有 `version`（现在是 3）、`id`、`timestamp`、`cwd`；pi 的记录有 11 种，这一章只有 `message` 一种，第 11 章加压缩记录；pi 的 `id` 是随机的 8 位十六进制并查重，这一章用递增的数字；pi 每条记录带时间戳；pi 等到出现第一条用户或助手消息才建文件，理由写在源码注释里；pi 遇到解析不了的行同样跳过；pi 有两种分支：`/tree` 在同一个文件里移动叶子，`/fork` 把路径复制成一个新文件并在头里记下来源；pi 的会话放在 `~/.pi/agent/sessions/` 下按工作目录分的子目录里，`--continue` 取修改时间最新的那个；pi 在 `message_end` 时调用 `appendMessage`。

- [ ] **Step 3: 核对。** `PI_REPO=<pi 仓库> make check` 输出 `ok: 8 chapters`。`make test` 通过。

- [ ] **Step 4: 通读，删掉只描述历史的句子。**

- [ ] **Step 5: 提交。**

```bash
git add chapters/08-sessions/README.md
git commit -m "docs(ch08): explain the session file, resuming and branching"
```

---

### Task 10: 第 8 章配图

**Files:**
- Create: `chapters/08-sessions/illustration/*`、`chapters/08-sessions/diagram/*`、`docs/diagrams/ch08/*`
- Modify: `chapters/08-sessions/README.md`（只插入图片）

- [ ] **Step 1: 列图。** 候选的地方：章首（铁头把每句话钉在一根绳上）；从叶子走回根；回到较早的一处另钉一根绳，原来那根还在；只写了一半的最后一张。示意图候选：会话文件的几行和它们画成的树，`parentId` 的箭头逐条对上。

- [ ] **Step 2 到 Step 4** 同任务 4，目录换成 `08-sessions` 和 `ch08`，核对时是 `ok: 8 chapters`，提交信息 `docs(ch08): add illustrations and diagrams`。

---

## 第 9 章 钩子与扩展（`chapters/09-extensions`）

### Task 11: 第 9 章代码（上）：循环上的四个钩子

**Files:**
- Create: `chapters/09-extensions/`（从 `08-sessions` 拷贝）
- Modify: `agent/loop.go`、`agent/loop_test.go`、`agent/tool.go`、`agent/tool_test.go`、`agent/agent.go`、`agent/agent_test.go`

**Interfaces:**
- Consumes: 第 5 章的 `RunAgentLoop`、`LoopConfig`、`RunToolCall`。
- Produces:

```go
// agent/loop.go: LoopConfig gains four hooks. Each may be nil.
type LoopConfig struct {
	// … the fields of chapter 5 …

	// ConvertToLLM turns the transcript into what the model is sent. nil keeps the three message
	// types of package ai and drops everything else.
	ConvertToLLM func(messages []AgentMessage) []ai.Message
	// TransformContext may rewrite the transcript for one request. It runs before ConvertToLLM;
	// the transcript itself is not changed.
	TransformContext func(ctx context.Context, messages []AgentMessage) []AgentMessage
	// BeforeToolCall runs after a call's arguments are validated and before its tool executes.
	BeforeToolCall func(ctx context.Context, call ai.ToolCall) BeforeToolCallResult
	// AfterToolCall receives the result of an executed tool and returns the result to use.
	AfterToolCall func(ctx context.Context, call ai.ToolCall, result ai.ToolResultMessage) ai.ToolResultMessage
}

// BeforeToolCallResult is the verdict of BeforeToolCall.
type BeforeToolCallResult struct {
	Block  bool
	Reason string // what the model is told; "Tool execution was blocked" when empty
}
```

```go
// agent/agent.go: AgentOptions gains the same four fields, with the same names and types,
// and Prompt and Continue pass them to the loop.
```

- 一条助手消息里有多个工具调用时，执行分两段：
  1. 先为每个调用发 `tool_execution_start`（照旧，按调用顺序）。
  2. **预检，按调用顺序一个一个做：** 检查是否已被中断，找到工具，校验参数，调用 `BeforeToolCall`。预检没过的调用当场得到一条出错的工具结果，并当场发出它的 `tool_execution_end`。
  3. **执行，并行：** 通过预检的调用各在一个 goroutine 里执行工具，然后调用 `AfterToolCall`，它们的 `tool_execution_end` 按完成顺序发出。
  4. 工具结果消息仍按调用顺序送回。
- `BeforeToolCall` 返回之后、工具开始执行之前，各再检查一次是否已被中断；已中断的调用得到出错的结果 `Operation aborted`，工具不执行，`AfterToolCall` 不调用。
- 被拦下的调用：结果的 `IsError` 为真，文字是 `Reason`，`Reason` 为空时是 `Tool execution was blocked`。工具不执行，`AfterToolCall` 不调用。
- `AfterToolCall` 对每个执行过的工具都调用，包括执行返回错误和工具 panic 的情况。它返回的消息里 `ToolCallID` 和 `ToolName` 被循环改回这次调用的值。
- 钩子 panic：`BeforeToolCall` panic 时这个调用得到出错的结果 `beforeToolCall hook failed: <panic 的值>`，工具不执行；`AfterToolCall` panic 时结果换成出错的 `afterToolCall hook failed: <panic 的值>`。`ConvertToLLM` 和 `TransformContext` 的 panic 不拦，它们不许失败。
- `RunToolCall` 保留，行为不变（预检加执行，不经过钩子）。

- [ ] **Step 1: 拷贝上一章，删掉 `README.md`、`diagram/`、`illustration/`，写失败的测试。**

```go
// loop_test.go 追加
type noteMessage struct{ Text string } // Role() 返回 "note"，测试里的自定义消息

func TestLoopDefaultConvertDropsCustomMessages(t *testing.T)
// 提示是 noteMessage{"备注"} 和 UserMessage{"你好"}。faux 收到的 Messages 只有那条用户消息。
// RunAgentLoop 返回的消息里两条都在。
func TestLoopConvertToLLM(t *testing.T)
// ConvertToLLM 把 noteMessage 变成 UserMessage{"[备注] " + Text}。faux 收到两条用户消息，第一条是 "[备注] 备注"。
func TestLoopTransformContextRunsBeforeConvertAndLeavesTranscriptAlone(t *testing.T)
// TransformContext 只保留最后一条消息；ConvertToLLM 记录它收到了几条。
// 三轮的脚本：每次请求 ConvertToLLM 都只收到 1 条；返回的对话是完整的。
func TestLoopHooksRunOnEveryRequest(t *testing.T)
// 读文件再回答：两个钩子各被调用 2 次。
func TestLoopBeforeToolCallBlocks(t *testing.T)
// 一条消息里两个调用：read a.txt、read b.txt。BeforeToolCall 拦下参数里含 "b.txt" 的，Reason "不许读 b"。
// 结果：第一条正常；第二条 IsError，文字 "不许读 b"。read 工具只执行了一次。
// Reason 为空时文字是 "Tool execution was blocked"。
func TestLoopBeforeToolCallRunsSequentiallyInCallOrder(t *testing.T)
// 三个调用。BeforeToolCall 记录进入和离开，每次停 20 毫秒：三次不重叠，顺序是调用顺序。
// 钩子里看到的三个 tool_execution_start 都已经发出。
func TestLoopBeforeToolCallNotAskedForInvalidCalls(t *testing.T)
// 参数不合法的调用、不存在的工具：BeforeToolCall 没有被调用。
func TestLoopAfterToolCallRewritesResult(t *testing.T)
// AfterToolCall 把文字换成大写并返回一个 ToolCallID 被改乱的消息：送回模型的结果文字是大写，ToolCallID 仍是原来的。
// 它对执行出错的工具也被调用；对被拦下的调用不被调用。
func TestLoopToolsStillRunInParallel(t *testing.T)
// 两个各睡 200 毫秒的工具，带一个什么都不拦的 BeforeToolCall：总时间小于 350 毫秒。
func TestLoopHookPanicsBecomeErrorResults(t *testing.T) // Review Focus 5
// BeforeToolCall panic("boom")：结果文字 "beforeToolCall hook failed: boom"，工具没有执行，循环正常结束。
// AfterToolCall panic("boom")：结果文字 "afterToolCall hook failed: boom"。
func TestLoopBlockedCallEventOrder(t *testing.T)
// 两个调用，第一个被拦。事件顺序：start(1)、start(2)、end(1)、end(2)；end(1) 的 Result.IsError 为真。

// agent_test.go 追加
func TestAgentPassesHooksToTheLoop(t *testing.T)
// AgentOptions 里给四个钩子，Prompt 一次读文件再回答的脚本：四个钩子都被调用过。Continue 同样带着它们。
```

- [ ] **Step 2: 运行，确认失败。** `cd chapters/09-extensions && go test ./agent/`，预期编译失败。

- [ ] **Step 3: 实现。** `tool.go` 里把 `RunToolCall` 拆成预检和执行两个不导出的函数，`RunToolCall` 和循环都用它们。

- [ ] **Step 4: 运行，确认通过。** `go test -race -count=5 ./...` 通过；没有配钩子时，前面各章的事件顺序测试原样通过。

- [ ] **Step 5: 提交。**

```bash
git add chapters/09-extensions
git commit -m "feat(ch09): add the four hooks to the agent loop"
```

---

### Task 12: 第 9 章代码（下）：harness 的消息类型和扩展

**Files:**
- Create: `harness/messages.go`、`harness/ui.go`、`harness/extension.go`、`extensions/hello/hello.go`、`extensions/protectedpaths/protectedpaths.go`
- Modify: `agent/agent.go`、`agent/agent_test.go`、`harness/agent_session.go`、`harness/agent_session_test.go`、`harness/session_manager.go`、`harness/session_manager_test.go`、`modes/interactive.go`、`modes/interactive_test.go`、`cmd/afz/main.go`、`cmd/afz/main_test.go`、`demo/main.go`
- Test: `harness/messages_test.go`、`harness/extension_test.go`、`extensions/hello/hello_test.go`、`extensions/protectedpaths/protectedpaths_test.go`

**Interfaces:**
- Consumes: 任务 11 的四个钩子；任务 1 的 `tools.RunCommand`；任务 8 的 `SessionManager`。
- Produces:

```go
// agent/agent.go
// AppendMessage adds a message to the transcript without running the model. ErrBusy while a run is active.
func (a *Agent) AppendMessage(message AgentMessage) error
```

```go
// harness/messages.go
const RoleBashExecution ai.Role = "bashExecution"

// BashExecutionMessage records a command the user ran themselves with "!".
type BashExecutionMessage struct {
	Command  string
	Output   string
	ExitCode int
}

func (BashExecutionMessage) Role() ai.Role
func (m BashExecutionMessage) MarshalJSON() ([]byte, error)

// ConvertToLLM is what the session gives the loop: a BashExecutionMessage becomes a user message,
// the three message types of package ai pass through, anything else is dropped.
func ConvertToLLM(messages []agent.AgentMessage) []ai.Message

// UnmarshalMessage decodes a message written by this harness: its own types first, then ai.UnmarshalMessage.
func UnmarshalMessage(data []byte) (agent.AgentMessage, error)
```

```go
// harness/ui.go
// UI is how extensions and commands reach the person at the keyboard. A mode binds one with BindUI.
type UI interface {
	Notify(message string)
}
```

```go
// harness/extension.go
// Extension is a factory. It is called once while the session is created and registers what it adds.
type Extension func(api *ExtensionAPI)

// ExtensionAPI is the registration surface an Extension receives.
type ExtensionAPI struct{ /* unexported */ }

// ExtensionContext is what a handler is told about its surroundings.
type ExtensionContext struct {
	UI    UI   // never nil; does nothing when HasUI is false
	HasUI bool // false in print and JSON mode
	Cwd   string
}

type ToolCallEvent struct {
	ToolCallID string
	ToolName   string
	Args       json.RawMessage // already validated against the tool's schema
}

type ToolCallResult struct {
	Block  bool
	Reason string
}

type ToolResultEvent struct {
	ToolCallID string
	ToolName   string
	Args       json.RawMessage
	Result     ai.ToolResultMessage
}

// Command is a slash command: typing "/name rest of the line" runs it instead of asking the model.
type Command struct {
	Name        string
	Description string
	Run         func(ctx context.Context, args string, ec ExtensionContext) error
}

func (api *ExtensionAPI) RegisterTool(tool agent.Tool)
func (api *ExtensionAPI) RegisterCommand(command Command)
func (api *ExtensionAPI) OnToolCall(handler func(ctx context.Context, e ToolCallEvent, ec ExtensionContext) ToolCallResult)
func (api *ExtensionAPI) OnToolResult(handler func(ctx context.Context, e ToolResultEvent, ec ExtensionContext) ai.ToolResultMessage)
func (api *ExtensionAPI) OnContext(handler func(ctx context.Context, messages []agent.AgentMessage) []agent.AgentMessage)
func (api *ExtensionAPI) OnEvent(handler func(e agent.AgentEvent))
```

```go
// harness/agent_session.go
type SessionOptions struct {
	// … the fields of chapter 8 …
	Extensions []Extension // called in this order
}

// BindUI gives the session the UI of the mode that drives it.
func (s *AgentSession) BindUI(ui UI)

// Commands lists the registered slash commands in registration order.
func (s *AgentSession) Commands() []Command

// RunBash runs a shell command for the user, outside any model turn, and records it in the transcript
// and the session file. It returns agent.ErrBusy while a run is active.
func (s *AgentSession) RunBash(ctx context.Context, command string) (BashExecutionMessage, error)
```

```go
// extensions/hello/hello.go
// Extension adds a tool and a command, both called hello.
func Extension(api *harness.ExtensionAPI)

// extensions/protectedpaths/protectedpaths.go
// DefaultPatterns are the path fragments New protects when given none.
var DefaultPatterns = []string{".env", ".git/", "node_modules/"}

// New returns an extension that blocks write and edit calls whose path contains one of the patterns.
func New(patterns ...string) harness.Extension
```

- `BashExecutionMessage` 发给模型时变成一条用户消息，文字是下面这样；`ExitCode` 不为 0 时结尾再加一个空行和 `Command exited with code 2`；`Output` 为空时代码块里是 `(no output)`：

````
Ran `ls`
```
a.txt
```
````

- 创建会话时依次调用每个扩展的工厂。之后：
  - 工具表是 `SessionOptions.Tools` 接上扩展注册的工具，系统提示词按这个完整的表生成。两个工具同名（不管来自哪里）时 `CreateAgentSession` 返回错误，写明名字。两条命令同名同理。
  - `Agent` 的四个钩子由会话提供：`ConvertToLLM` 是 `harness.ConvertToLLM`；`TransformContext` 依次经过每个 `OnContext` 处理器；`BeforeToolCall` 依次问每个 `OnToolCall` 处理器，第一个返回 `Block` 的说了算，后面的不再问；`AfterToolCall` 让结果依次经过每个 `OnToolResult` 处理器。
  - `OnEvent` 处理器像订阅者一样收到每个事件，排在存盘之后。
  - 处理器 panic 不能带走进程：`OnToolCall`、`OnToolResult` 的 panic 由循环变成出错的工具结果；`OnContext` 的处理器 panic 时被跳过，消息原样交给下一个；`OnEvent` 的处理器 panic 时只丢掉这一个事件。后两种都通过 `UI.Notify("extension handler failed: <panic 的值>")` 报出来。
  - 工厂函数返回之后再调用注册方法，不起作用。
  - 没有 `BindUI` 时，处理器拿到的 `HasUI` 为假，`UI.Notify` 什么都不做。
- `Prompt` 的文字以 `/` 开头时：`/` 后到第一个空格之前是命令名，其余去掉首尾空白是参数。有这条命令就运行它并返回它的错误，不请求模型；没有就把整段文字当作普通提示词。
- `RunBash`：用 `tools.RunCommand` 在会话的工作目录里执行，没有超时；`Output` 是 `TruncateTail` 之后的输出；消息用 `Agent.AppendMessage` 加进对话，并存进会话文件。
- 会话文件里的消息改用 `harness.UnmarshalMessage` 解码。
- `hello`：工具 `hello`，参数 `name`（字符串，必填），描述 `Say hello to someone by name.`，返回 `Hello, <name>!`。命令 `/hello <名字>`，调用 `UI.Notify("Hello, <名字>!")`。
- `protectedpaths`：只看 `write` 和 `edit`。参数里的 `path` 包含任一模式（子串匹配）时拦下，`Reason` 是 `Path "<path>" is protected`；`HasUI` 为真时另外 `Notify("Blocked write to protected path: <path>")`。
- 交互模式：启动时 `BindUI`，`Notify` 打印成一行 `[通知] <message>`。空闲时以 `!` 开头的行交给 `RunBash`，打印它的输出，退出码非零时再打印一行 `[退出码 2]`；运行中输入这样的行时打印 `(运行中不能执行 ! 命令)`。以 `/` 开头、又不是 `/quit`、`/tree`、`/branch` 的行，空闲时照常交给 `Prompt`。
- `cmd/afz` 启用 `protectedpaths.New()`。`hello` 只在 demo 里用。

- [ ] **Step 1: 写失败的测试。**

```go
// agent/agent_test.go 追加
func TestAgentAppendMessage(t *testing.T)
// 空闲时追加一条：Messages() 多一条，没有事件发出，模型没有被请求。运行中调用返回 ErrBusy。

// harness/messages_test.go
func TestConvertToLLMExactText(t *testing.T)
// {Command "ls", Output "a.txt\n", ExitCode 0} → UserMessage，文字逐字等于上面的样例。
// ExitCode 2：结尾多 "\n\nCommand exited with code 2"。Output ""：代码块里是 "(no output)"。
func TestConvertToLLMPassesModelMessagesAndDropsUnknown(t *testing.T)
func TestBashExecutionMessageJSONRoundTrip(t *testing.T)
// Marshal 的结果逐字节等于 `{"role":"bashExecution","command":"ls","output":"a.txt\n","exitCode":0}`；
// harness.UnmarshalMessage 读回 DeepEqual 的值；它也能读 ai 的三种消息。

// harness/session_manager_test.go 追加
func TestSessionStoresBashExecution(t *testing.T)
// 追加一条 BashExecutionMessage，重新打开：BuildContext 里是同一个值。

// harness/extension_test.go
func TestExtensionToolIsOfferedAndCallable(t *testing.T)
// 一个注册工具 echo 的扩展。系统提示词的 <tools> 里有 "- echo: "；模型调用它得到正确的结果。
func TestExtensionDuplicateToolOrCommandIsAnError(t *testing.T)
// 扩展注册名叫 read 的工具：CreateAgentSession 的错误文字包含 "read"。
func TestExtensionFirstBlockWins(t *testing.T)
// 三个扩展的 OnToolCall：第一个放行，第二个拦下（Reason "二"），第三个记录自己是否被调用。
// 工具结果文字是 "二"，第三个没有被调用，工具没有执行。
func TestExtensionToolResultHandlersChain(t *testing.T)
// 两个 OnToolResult 各在文字后面加一个字：模型收到的结果是原文加两个字，顺序和注册顺序一致。
func TestExtensionContextHandlersChain(t *testing.T)
// OnContext 去掉最早的一条消息：每次请求模型收到的消息比对话少一条，Messages() 不变。
func TestExtensionEventHandlerSeesEveryEvent(t *testing.T)
func TestExtensionCommandRunsInsteadOfTheModel(t *testing.T)
// Prompt("/echo  你好 ")：命令收到 args "你好"，模型没有被请求，对话没有变。
// Prompt("/nosuch x")：整段文字作为用户消息发给了模型。命令返回的错误由 Prompt 返回。
func TestExtensionHandlerPanicBecomesAnErrorResult(t *testing.T) // Review Focus 5
// OnToolCall 处理器 panic：工具结果 IsError，工具没有执行，Prompt 正常返回。
func TestExtensionHandlerMayCallBackIntoTheSession(t *testing.T) // Review Focus 5
// OnToolCall 处理器里调用 s.Steer("处理器插的话") 和 s.Messages()；OnEvent 处理器里调用 s.IsStreaming()。5 秒内完成，插话进入了对话。
func TestExtensionContextReportsUI(t *testing.T)
// 没有 BindUI：HasUI 为假，Notify 不 panic。BindUI 之后：HasUI 为真，Notify 到了绑定的 UI。

// harness/agent_session_test.go 追加
func TestAgentSessionRunBash(t *testing.T)
// RunBash("echo hi")：返回 {Command "echo hi", Output "hi\n", ExitCode 0}；会话文件多一条 role 为 bashExecution 的记录。
// 接着 Prompt：模型收到的消息里有一条以 "Ran `echo hi`" 开头的用户消息，排在新的提示词之前。
func TestAgentSessionRunBashWhileRunning(t *testing.T) // ErrBusy

// extensions/hello/hello_test.go
func TestHelloToolAndCommand(t *testing.T)
// 模型调用 hello{name:"铁头"}：结果 "Hello, 铁头!"。Prompt("/hello 铁头")：绑定的 UI 收到 "Hello, 铁头!"。

// extensions/protectedpaths/protectedpaths_test.go
func TestProtectedPathsBlocksWriteAndEdit(t *testing.T)
// write ".env"、edit "sub/.git/config"、write "node_modules/x.js"：都被拦，文字是 `Path ".env" is protected` 这样的格式，文件没有出现。
// write "notes.txt" 和 read ".env"：照常执行。
func TestProtectedPathsCustomPatterns(t *testing.T)
// New("secrets/")：拦 "secrets/a"，不拦 ".env"。
func TestProtectedPathsNotifiesOnlyWithUI(t *testing.T)

// modes/interactive_test.go 追加
func TestInteractiveBangRunsACommand(t *testing.T)
// 输入 "!echo hi"：Out 里有 "hi"；之后的提示词发出时，模型收到那条 "Ran `echo hi`" 的消息。
// "!exit 3"：Out 里有 "[退出码 3]"。运行中输入 "!ls"：出现 "(运行中不能执行 ! 命令)"。
func TestInteractiveExtensionCommandAndNotify(t *testing.T)
// 带 hello 扩展。输入 "/hello 铁头"：Out 里有 "[通知] Hello, 铁头!"，模型没有被请求。
```

- [ ] **Step 2: 运行，确认失败。** `go test ./...`，预期编译失败。

- [ ] **Step 3: 实现。** 处理器在运行所在的 goroutine 上被调用，调用时不持有会话的任何锁。

- [ ] **Step 4: 运行，确认通过。** `go test -race -count=5 ./...` 通过。

- [ ] **Step 5: 改写 `demo/main.go`。** 四段，每段一个新会话，扩展是 `hello.Extension` 和 `protectedpaths.New()`：
  - `== 扩展加的工具 ==`：打印系统提示词里 `<tools>` 那一段；模型调用 `hello`，打印事件。
  - `== 被拦下的写入 ==`：模型想把 `KEY=1` 写进 `.env`，打印事件；然后打印 `.env` 是否存在。
  - `== 你自己跑的命令 ==`：`RunBash("cat hello.sh")`，再问一句；打印对话里各条消息的角色，和模型这一次实际收到的各条消息的角色与文字的第一行。
  - `== 命令 ==`：绑定一个把通知打印成 `[通知] …` 的 UI，`Prompt("/hello 铁头")`；打印模型被请求的次数。
  - `go run ./demo -i` 保留，带同样的两个扩展。

- [ ] **Step 6: 提交。**

```bash
git add chapters/09-extensions
git commit -m "feat(ch09): add harness messages, extensions and slash commands"
```

---

### Task 13: 第 9 章 README

**Files:**
- Create: `chapters/09-extensions/README.md`

- [ ] **Step 1: 读 pi 的对应源码**：`packages/agent/src/types.ts` 里四个钩子的定义（`BeforeToolCallResult` 在第 66 行附近、`AfterToolCallResult` 在第 92 行附近、`convertToLlm` 在第 222 行附近、`transformContext` 在第 244 行附近）和 `CustomAgentMessages`；`packages/agent/src/agent-loop.ts` 的 `streamAssistantResponse`（第 390 到 410 行）、`executeToolCalls` 的两个分支（第 518 到 660 行）、`prepareToolCall`（第 708 到 760 行）；`packages/agent/src/agent.ts` 的 `defaultConvertToLlm`（第 39 行）；`packages/coding-agent/src/core/messages.ts`（自定义消息在第 71 到 79 行，`convertToLlm` 在第 157 行，`bashExecution` 的文字在第 84 到 100 行）；`packages/coding-agent/src/core/extensions/` 下的 `types.ts`、`loader.ts`（第 604 行和第 878 行附近）、`runner.ts`（第 1271 行附近）；`packages/coding-agent/src/core/agent-session.ts` 第 723 行附近（接到 `beforeToolCall`）、第 2186 到 2192 行（命令）、第 4053 行（`recordBashResult`）；`packages/coding-agent/examples/extensions/` 下的 `hello.ts` 和 `protected-paths.ts`。

- [ ] **Step 2: 按规范写 README。** 要讲清的内容：
  - 问题：每加一种能力就去改循环，循环很快就认识了整个 harness。要让别人不改核心就能加工具、拦调用、改上下文，循环得留出几个口子。
  - 例子：一个扩展加 `hello` 工具，一个扩展拦对 `.env` 的写入；你自己用 `!` 跑的命令，模型下一轮也看得见。
  - 做法：循环上的四个钩子各在哪个时刻被调用、能改什么；为什么预检是顺序的而执行是并行的；harness 的消息类型为什么能加在另一个包里（消息接口只有导出的 `Role()`），它在对话里是什么样、发给模型时变成什么样；扩展是一个拿到注册接口的函数，它能注册的四类东西；多个扩展的处理器按什么顺序、谁说了算；命令在提示词发给模型之前被截下来；扩展在编译期接入，主程序创建会话时把它们列出来。
  - 回到第 4 章：循环只调用配置里的函数，不认识 harness。把第 4 章的 `loop.go` 和这一章的放在一起，新增的只是几次「有就调用」。
  - 至少包含这些试验：去掉 `ConvertToLLM`，看 `!` 命令的那条消息从模型的视野里消失；把 `protectedpaths` 从扩展列表里拿掉再跑一次；让模型用 `bash` 执行 `echo KEY=1 > .env`，看到它没有被拦。
  - 必须写明的边界：`protectedpaths` 只看 `write` 和 `edit` 的参数，`bash` 可以绕过它。按路径拦截挡的是失手，不是恶意。第 10 章接着讲。
  - 必须写明的差异：pi 在运行时从目录加载 TypeScript 模块，用户不用重新编译。Go 没有对等的办法：标准库的 `plugin` 包要求插件和主程序用完全相同的工具链和依赖版本编译，实际项目很少用。Go 程序要在运行时接入外部代码，通常走子进程加协议这条路，终章讲。这一章教的是钩子这个接口面，它和加载方式无关。
  - 对照 pi 要核对并写出的点：pi 的 `beforeToolCall` 同样在校验之后、逐个顺序调用，然后并行执行；被拦下时的文字同样是 `reason` 或 `Tool execution was blocked`；pi 的 `afterToolCall` 按字段替换结果；pi 没配 `convertToLlm` 时同样只留模型认识的消息；coding-agent 有四种自己的消息，`bashExecution` 转成的文字以 ``Ran `命令` `` 开头；pi 的扩展用 `pi.on("tool_call", …)` 这样的字符串事件名，事件有几十种，这一章只有四个带类型的注册方法；pi 的 `tool_call` 同样是第一个拦下的说了算；pi 从 `.pi/extensions/` 等目录用 jiti 加载扩展；pi 的命令同样在 `prompt` 里先被截下，不发给模型；`protected-paths.ts` 的规则和这一章的相同。

- [ ] **Step 3: 核对。** `PI_REPO=<pi 仓库> make check` 输出 `ok: 9 chapters`。`make test` 通过。

- [ ] **Step 4: 通读，删掉只描述历史的句子。**

- [ ] **Step 5: 提交。**

```bash
git add chapters/09-extensions/README.md
git commit -m "docs(ch09): explain the loop's hooks and extensions"
```

---

### Task 14: 第 9 章配图

**Files:**
- Create: `chapters/09-extensions/illustration/*`、`chapters/09-extensions/diagram/*`、`docs/diagrams/ch09/*`
- Modify: `chapters/09-extensions/README.md`（只插入图片）

- [ ] **Step 1: 列图。** 候选的地方：章首（循环的外壳上留了几个插口，铁头往上插东西）；预检一个一个过，过了的一起跑；`.env` 前面的那道闸，和旁边 `bash` 走的那条没有闸的路；对话里的一条消息发给模型时换了一身衣服。示意图候选：一个工具调用从校验到结果经过的各站和四个钩子的位置。

- [ ] **Step 2 到 Step 4** 同任务 4，目录换成 `09-extensions` 和 `ch09`，核对时是 `ok: 9 chapters`，提交信息 `docs(ch09): add illustrations and diagrams`。

---

## 第 10 章 执行环境与权限（`chapters/10-sandbox`）

### Task 15: 第 10 章代码（上）：执行环境接口和本机目录版

**Files:**
- Create: `chapters/10-sandbox/`（从 `09-extensions` 拷贝）
- Create: `env/env.go`、`env/local.go`
- Modify: `tools/read.go`、`tools/write.go`、`tools/edit.go`、`tools/bash.go`、`tools/coding.go` 和它们的测试、`harness/agent_session.go`、`harness/agent_session_test.go`、`cmd/afz/main.go`、`demo/main.go`，以及其他因为签名变了而要跟着改的测试
- Test: `env/local_test.go`

**Interfaces:**
- Consumes: 任务 1 的四个工具和 `RunCommand`。
- Produces:

```go
// env/env.go
// ExecResult is what a finished shell command left behind.
type ExecResult struct {
	Output     string // stdout and stderr in arrival order; only the tail when the command printed more than the env keeps
	TotalLines int
	ExitCode   int // -1 when the command was killed
	Aborted    bool
	TimedOut   bool
}

// ExecutionEnv is where the tools do their work.
type ExecutionEnv interface {
	// Cwd is the working directory as the tools and the model see it.
	Cwd() string
	// ReadFile and WriteFile resolve a relative path against Cwd. WriteFile creates missing parent
	// directories and keeps the permission bits of a file that already exists.
	ReadFile(ctx context.Context, path string) ([]byte, error)
	WriteFile(ctx context.Context, path string, data []byte) error
	// Exec runs a shell command in Cwd and waits for it. A timeout of 0 means no limit.
	// The error is non-nil only when the command could not be started.
	Exec(ctx context.Context, command string, timeout time.Duration) (ExecResult, error)
}

// OutsideRootError is returned by the file methods of Local for a path that leaves its root.
type OutsideRootError struct {
	Path string // as the caller gave it
	Root string
}

func (e *OutsideRootError) Error() string
// path "../secret.txt" is outside the working directory /work; the file tools only reach files inside it
```

```go
// env/local.go
// Local works directly on this machine. Its file methods refuse paths outside root.
// Exec is not restricted: a command can reach everything the user running the agent can.
type Local struct{ /* unexported */ }

// NewLocal returns a Local rooted at root, which must be an existing directory.
func NewLocal(root string) (*Local, error)
```

```go
// tools: every constructor takes the environment instead of a directory.
func NewRead(e env.ExecutionEnv) agent.Tool
func NewWrite(e env.ExecutionEnv) agent.Tool
func NewEdit(e env.ExecutionEnv) agent.Tool
func NewBash(e env.ExecutionEnv) agent.Tool
func Coding(e env.ExecutionEnv) []agent.Tool
```

```go
// harness/agent_session.go
type SessionOptions struct {
	// … the fields of chapter 9 …
	Env env.ExecutionEnv // required; RunBash executes here and the prompt's <cwd> is Env.Cwd()
}
```

- `tools.RunCommand` 和 `tools.CommandResult` 搬进 `env/local.go`，成为 `(*Local).Exec` 和 `env.ExecResult`，行为不变。四个工具不再直接碰 `os` 和 `os/exec`。返回给模型的文字不变。
- `Local` 判断一个路径在不在根目录里，看的是解析符号链接之后的真实位置：
  - `root` 在 `NewLocal` 里先解析一次符号链接。
  - 已存在的路径：解析它自己。还不存在的路径（要新建的文件）：解析它最深的那个已存在的祖先目录，再接上剩下的部分。
  - 结果等于根目录或在它里面才放行，比较时按路径的段比，`/work2` 不算在 `/work` 里。
- `SessionOptions.Cwd` 仍是宿主机上的目录，`AGENTS.md` 从它开始找。系统提示词里的 `<cwd>` 改用 `Env.Cwd()`。

- [ ] **Step 1: 拷贝上一章，删掉 `README.md`、`diagram/`、`illustration/`，写失败的测试。**

```go
// env/local_test.go
func TestLocalReadsAndWritesInsideRoot(t *testing.T)
// 相对路径和根目录里的绝对路径都可用；WriteFile 建出父目录；已存在的 0o755 文件写完还是 0o755。
func TestLocalRejectsPathsOutsideRoot(t *testing.T)
// "../secret.txt"、"a/../../secret.txt"、根目录外的绝对路径、和根目录同前缀的兄弟目录（root+"2/x"）：
// ReadFile 和 WriteFile 都返回能用 errors.As 取出的 *OutsideRootError，文件没有被读也没有被建。
func TestLocalRejectsSymlinkEscapes(t *testing.T)
// 根目录里的符号链接 link → 根目录外的文件：ReadFile("link") 被拒绝。
// 根目录里的符号链接 dir → 根目录外的目录：WriteFile("dir/new.txt") 被拒绝，外面没有出现 new.txt。
// 根目录里指向根目录内文件的符号链接：放行。
func TestLocalRootItselfMayBeASymlink(t *testing.T)
// NewLocal 给的是一个指向真实目录的符号链接：根目录里的文件照常可读。
func TestLocalExecIsNotConfined(t *testing.T)
// Exec("cat ../secret.txt") 成功读到根目录外的文件。这个测试记录的是边界在哪，不是缺陷。
func TestLocalExecBehavesLikeChapter6(t *testing.T)
// 任务 1 里针对 RunCommand 的那些测试（超时、中断杀进程组、后台子进程、输出上限）搬到这里，断言不变。
func TestNewLocalRejectsMissingRoot(t *testing.T)

// tools 的测试：构造工具时改传 env.NewLocal(dir)，原有断言不变。另加：
func TestFileToolsReportOutsideRoot(t *testing.T)
// read "../x"、write "/etc/afz-test"、edit "../x"：都是 IsError 的结果，文字包含 "outside the working directory"。

// harness/agent_session_test.go 追加
func TestAgentSessionUsesEnvCwdInPrompt(t *testing.T)
// 一个 Cwd() 返回 "/workspace" 的假环境：系统提示词的 <cwd> 是 /workspace，AGENTS.md 仍从 SessionOptions.Cwd 找到。
func TestAgentSessionRunBashGoesThroughEnv(t *testing.T)
// 假环境记录 Exec 收到的命令：RunBash("ls") 之后它收到了 "ls"。
```

- [ ] **Step 2: 运行，确认失败。** `cd chapters/10-sandbox && go test ./...`，预期编译失败。

- [ ] **Step 3: 实现。**

- [ ] **Step 4: 运行，确认通过。** `go test -race -count=3 ./...` 通过。

- [ ] **Step 5: 让 `demo/main.go` 和 `cmd/afz/main.go` 能编译**：会话的 `Env` 用 `env.NewLocal(目录)`，工具用 `tools.Coding(环境)`。demo 的内容在任务 16 重写。

- [ ] **Step 6: 提交。**

```bash
git add chapters/10-sandbox
git commit -m "feat(ch10): route the built-in tools through an execution environment"
```

---

### Task 16: 第 10 章代码（下）：容器版和权限确认

**Files:**
- Create: `env/docker.go`、`extensions/permissiongate/permissiongate.go`
- Modify: `harness/ui.go`、`harness/agent_session.go`、`modes/interactive.go`、`modes/interactive_test.go`、`cmd/afz/main.go`、`cmd/afz/main_test.go`、`demo/main.go`，以及实现了 `UI` 的测试替身
- Test: `env/docker_test.go`、`extensions/permissiongate/permissiongate_test.go`

**Interfaces:**
- Consumes: 任务 15 的 `env.ExecutionEnv`；任务 12 的 `harness.UI`、`ExtensionAPI.OnToolCall`。
- Produces:

```go
// env/docker.go
const DefaultDockerImage = "debian:bookworm-slim"

type DockerOptions struct {
	Image     string // must contain bash and setsid
	HostDir   string // mounted read-write at /workspace
	NoNetwork bool
}

// Docker runs every file operation and every command inside one container.
type Docker struct{ /* unexported */ }

// DockerAvailable reports whether the docker command can reach a daemon.
func DockerAvailable(ctx context.Context) bool

// StartDocker starts the container. It stays up until Close.
func StartDocker(ctx context.Context, opts DockerOptions) (*Docker, error)

// Close removes the container.
func (d *Docker) Close() error

// Cwd, ReadFile, WriteFile and Exec make *Docker an ExecutionEnv. Cwd is "/workspace".
```

```go
// harness/ui.go
type UI interface {
	Notify(message string)
	// Confirm asks a yes/no question and waits for the answer. It returns false when ctx is cancelled first.
	Confirm(ctx context.Context, title, message string) bool
}
```

```go
// extensions/permissiongate/permissiongate.go
type Mode int

const (
	AskDangerous Mode = iota // ask only for commands that match a pattern
	AskAll                   // ask before every command
)

// DangerousPatterns are the patterns AskDangerous uses when New is given none.
var DangerousPatterns = []*regexp.Regexp{ /* see below */ }

// New returns an extension that asks the user before the bash tool runs a command.
func New(mode Mode, patterns ...*regexp.Regexp) harness.Extension
```

- 容器的启动命令：`docker run -d --rm --init --user <当前用户的 uid>:<gid> -v <HostDir>:/workspace -w /workspace <镜像> sleep infinity`，`NoNetwork` 时加 `--network none`。`HostDir` 先转成绝对路径。启动失败时错误里带上 docker 的标准错误输出。
- 容器里的操作都经 `docker exec`：
  - `Exec`：在 `/workspace` 里用 `bash -c` 执行，输出的上限、`TotalLines`、超时和中断的含义和 `Local.Exec` 相同。**中断或超时后，容器里这条命令起的进程必须全部结束**：只杀掉宿主机上的 `docker exec` 进程不够，容器里的进程会留下。
  - `ReadFile`：把文件内容原样读出，二进制安全。文件不存在时返回错误，文字里有路径。
  - `WriteFile`：内容经标准输入送进去，先建父目录。
  - 相对路径相对 `/workspace`。容器版不检查路径是否越界：容器本身就是边界，`/workspace` 之外的文件属于容器，随容器一起消失。
- `DangerousPatterns`，不区分大小写：`\brm\s+(-rf?|--recursive)`、`\bsudo\b`、`\b(chmod|chown)\b.*777`。
- `permissiongate` 只看 `bash` 工具。`AskAll` 时每条命令都问；`AskDangerous` 时只问匹配任一模式的命令。要问的时候：
  - `HasUI` 为假：拦下，`Reason` 是 `Command blocked (no UI for confirmation)`。
  - 否则 `Confirm("允许执行这条命令吗？", 命令原文)`；得到假就拦下，`Reason` 是 `Blocked by user`。
- 没有绑定 UI 时，会话给处理器的 `UI.Confirm` 恒返回假。
- 交互模式的 `Confirm`：打印三行

```
[确认] 允许执行这条命令吗？
  rm -rf build
  (y/N) 
```

  然后把**下一行输入**当作回答：`y` 或 `yes`（不分大小写，去掉首尾空白）是真，其他都是假。等回答期间收到 `Interrupt`：回答为假，并且照常中断这次运行。输入结束：回答为假。等回答期间的那一行不当作插话。
- `cmd/afz` 加开关：`--docker`（用容器版，退出前 `Close`）、`--docker-image <镜像>`（默认 `DefaultDockerImage`）、`--no-network`、`--ask dangerous|all`（默认 `dangerous`）。扩展是 `protectedpaths.New()` 和 `permissiongate.New(…)`。

- [ ] **Step 1: 写失败的测试。**

```go
// extensions/permissiongate/permissiongate_test.go：UI 是一个按预设回答、并记录被问了什么的替身。
func TestGateAsksOnlyForDangerousCommands(t *testing.T)
// AskDangerous。"ls -la"：没有被问，命令执行了。"rm -rf build"、"sudo ls"、"chmod -R 777 ."、"RM -RF x"：各被问一次。
func TestGateBlocksWhenUserSaysNo(t *testing.T)
// 回答假：工具结果 IsError，文字 "Blocked by user"，命令没有执行（它要建的文件没有出现）。回答真：命令执行了。
func TestGateBlocksWithoutUI(t *testing.T)
// 没有 BindUI，"rm -rf build"：文字 "Command blocked (no UI for confirmation)"。"ls"：照常执行。
func TestGateAskAll(t *testing.T)
// AskAll："ls" 也被问。
func TestGateCustomPatterns(t *testing.T)
// New(AskDangerous, regexp.MustCompile(`\bcurl\b`))："curl x" 被问，"rm -rf x" 不被问。
func TestGateIgnoresOtherTools(t *testing.T)
// write、read 的调用不被问。
func TestGateQuestionsNeverOverlap(t *testing.T)
// 一条助手消息里三个 "rm -rf" 调用，Confirm 每次停 20 毫秒并记录进出：三次不重叠，顺序是调用顺序。

// modes/interactive_test.go 追加
func TestInteractiveConfirmReadsTheNextLine(t *testing.T)
// 带 permissiongate。模型调用 bash "rm -rf build"。Out 出现上面那三行后写入 "y\n"：命令执行了，
// "y" 没有作为插话进入对话。另一次写入 "n\n"：Out 里有以 "[出错] Blocked by user" 开头的一行。
func TestInteractiveConfirmInterruptedMeansNo(t *testing.T)
// 等回答时送一次 Interrupt：命令没有执行，Out 出现 "[已中断]"，随后回到 "> "。
func TestInteractiveConfirmAtEOFMeansNo(t *testing.T)

// env/docker_test.go：开头统一判断，DockerAvailable 为假，或 `docker image inspect <镜像>` 失败时 t.Skip 并说明原因。
// 镜像取环境变量 AFZ_TEST_DOCKER_IMAGE，没有设就是 DefaultDockerImage。测试不主动拉镜像。
func TestDockerFilesRoundTripThroughTheMount(t *testing.T)
// WriteFile("a/b.txt", 含 0x00 和中文的字节)：宿主机的 HostDir/a/b.txt 内容相同。ReadFile 读回相同的字节。
// 宿主机上新建的文件，容器里 ReadFile 读得到。
func TestDockerExecRunsInsideTheContainer(t *testing.T)
// Exec("pwd") 输出 "/workspace\n"。Exec("uname -s") 输出 "Linux\n"。Exec("exit 3") 的 ExitCode 是 3。
// Exec("cat ../secret.txt")（宿主机上 HostDir 的上一级有这个文件）：ExitCode 非零，输出里没有那个文件的内容。
func TestDockerAbortLeavesNoProcessBehind(t *testing.T)
// Exec("echo $$ > pid; exec sleep 300")，300 毫秒后取消 ctx：3 秒内返回，Aborted 为真。
// 再 Exec("kill -0 $(cat pid) 2>/dev/null && echo alive || echo gone")：输出 "gone\n"。
func TestDockerTimeout(t *testing.T)
// 同样的命令，超时 1 秒：TimedOut 为真，容器里那个进程同样不在了。
func TestDockerNoNetwork(t *testing.T)
// NoNetwork：Exec("cat /sys/class/net/eth0/operstate") 的 ExitCode 非零（没有这块网卡）。
func TestDockerCloseRemovesTheContainer(t *testing.T)
// Close 之后 `docker ps -aq --filter id=<容器 id>` 没有输出。
func TestStartDockerReportsABadImage(t *testing.T)
// 镜像名 "afz-no-such-image:0"：返回错误，文字包含 docker 的原话。

// cmd/afz/main_test.go 追加
func TestRunAskFlag(t *testing.T)          // --ask bogus：退出码 2
func TestRunPrintModeBlocksDangerousCommands(t *testing.T)
// -p 模式，模型调用 bash "rm -rf x"：工具结果是 "Command blocked (no UI for confirmation)"，目录还在。
```

- [ ] **Step 2: 运行，确认失败。** `go test ./...`，预期编译失败。

- [ ] **Step 3: 实现。** 交互模式里，`Confirm` 在运行所在的 goroutine 上被调用，它把问题交给主循环并等回答；主循环多一个「正在等回答」的状态。

- [ ] **Step 4: 运行，确认通过。** `go test -race -count=3 ./...` 通过。记下 Docker 的测试是跑了还是跳过了、用的是哪个镜像，写进任务报告。测试结束后 `docker ps -a` 里没有这些测试留下的容器。

- [ ] **Step 5: 重写 `demo/main.go`。** 临时目录的结构是 `<临时目录>/secret.txt` 和 `<临时目录>/project/`，会话的工作目录是 `project`，输出里把 `project` 的路径显示成 `/work`、临时目录显示成 `/`（所以 `secret.txt` 显示成 `/secret.txt`）。
  - `== 文件工具出不了工作目录 ==`：模型依次 `read ../secret.txt`、`read link`（一个指向 `../secret.txt` 的符号链接）、`write ../x.txt`；打印三条工具结果。
  - `== 命令不受这个限制 ==`：模型调用 `bash "cat ../secret.txt"`，打印结果：读到了。
  - `== 执行前先问 ==`：`permissiongate.New(AskDangerous)`，绑定一个把问题打印出来、按预设回答的 UI。模型先后两次调用 `bash "rm -rf build"`，第一次回答否，第二次回答是；每次之后打印 `build` 目录还在不在。
  - `== 容器 ==`：只打印一行说明：容器版需要 Docker，用 `go run ./demo --docker` 单独运行。
  - `go run ./demo --docker`：`DockerAvailable` 为假时打印原因并正常退出。否则起一个容器，模型依次 `bash "cat ../secret.txt"`、`write notes.txt`、`bash "uname -s"`，打印结果和宿主机上 `project/notes.txt` 的内容。这个入口的输出不进 README 的 `demo` 块。
  - `go run ./demo -i` 保留，带 `protectedpaths` 和 `permissiongate`，假模型的三条回答里有一条调用 `bash "rm -rf build"`，这样可以手动回答一次确认。

- [ ] **Step 6: 提交。**

```bash
git add chapters/10-sandbox
git commit -m "feat(ch10): add the Docker environment and the permission gate"
```

---

### Task 17: 第 10 章 README

**Files:**
- Create: `chapters/10-sandbox/README.md`

- [ ] **Step 1: 读 pi 的对应源码和文档**（路径相对 `packages/coding-agent/`）：`docs/security.md` 全文（重点是第 3、13 到 19、33 到 57、99 行附近）；`docs/containerization.md` 全文；`packages/durable/src/env/index.ts` 的 `ExecutionEnv`（第 377 行附近）和它继承的 `FileSystem`、`Shell`；`src/core/tools/` 下各工具的 `*Operations` 接口；`examples/extensions/permission-gate.ts` 全文；`examples/extensions/ssh.ts` 和 `examples/extensions/gondolin/`；`src/core/tools/paths.ts`（第 147 到 151 行附近）；`src/core/extensions/types.ts` 里 `confirm` 的签名（第 174 行附近）和 `runner.ts` 的 `noOpUIContext`（第 334 行附近）。

- [ ] **Step 2: 按规范写 README。** 要讲清的内容：
  - 问题：模型生成的命令不可信，可第 6 章的 `bash` 工具以你的权限执行它给的任何东西。要回答两个问题：它能碰到什么，以及执行之前要不要问你。
  - 例子：工作目录外面有一个 `secret.txt`。先看文件工具被挡住，再看 `cat ../secret.txt` 照样读到，再看容器里它读不到。
  - 做法：把「读文件、写文件、执行命令」收成一个接口，工具只认接口；本机目录版怎样判断一个路径在不在工作目录里，为什么要解析符号链接、为什么不能只比字符串前缀；容器版怎样把三种操作都变成 `docker exec`，为什么中断时要去容器里杀进程；权限确认是第 9 章的一个扩展，用的是 `OnToolCall` 加 `UI.Confirm`；预检是顺序的，所以问题一个一个来；没有界面时默认拒绝。
  - **必须写清楚的边界，放在读者第一次看到「被挡住」的输出之后**：本机目录版只限制文件工具，执行命令的工具仍然能访问整台机器，它不是安全边界。按规则确认挡的是失手，挡不住有意绕开的命令。真正的隔离来自容器版，或者把整个 agent 放进容器。
  - 至少包含这些试验：demo 的四段各跑一次；把 `Local` 里解析符号链接的那一步去掉，看 `read link` 读出了秘密；有 Docker 的读者运行 `go run ./demo --docker`，没有的读者看贴出的真实输出；`demo -i` 里对一次确认回答 `n`。
  - `go run ./demo --docker` 的输出在装有 Docker 的机器上真实运行后贴出，并写明运行它用的镜像。
  - 必须讲的 Go 主题：接口在使用方定义；`filepath.EvalSymlinks`、`filepath.Rel`；`errors.As` 取出带字段的错误。
  - 对照 pi 要核对并写出的点：pi 经典栈没有内置沙箱，命令以启动 pi 的账号的权限运行，默认不逐条询问，文档明说工作目录不是边界；pi 的文件工具不限制路径；pi 给出的三种隔离方式（直接运行、整个 pi 进容器或虚拟机、只把内置工具放进隔离环境）和 `containerization.md` 列的四种具体做法；pi 的内置工具各有一个 `operations` 选项用来把实际操作换到别处，`ssh.ts` 和 gondolin 扩展就是这样做的，这一章的 `ExecutionEnv` 是把它们收成了一个接口；`packages/durable` 里有名叫 `ExecutionEnv` 的接口，`v1.7.0` 里它没有 Docker 实现；`permission-gate.ts` 的三条规则和没有界面时的拦截理由；pi 的 `confirm` 在超时、中断时返回假，print 模式下 `hasUI` 为假。

- [ ] **Step 3: 核对。** `PI_REPO=<pi 仓库> make check` 输出 `ok: 10 chapters`。`make test` 通过。

- [ ] **Step 4: 通读，删掉只描述历史的句子。**

- [ ] **Step 5: 提交。**

```bash
git add chapters/10-sandbox/README.md
git commit -m "docs(ch10): explain execution environments and the permission gate"
```

---

### Task 18: 第 10 章配图

**Files:**
- Create: `chapters/10-sandbox/illustration/*`、`chapters/10-sandbox/diagram/*`、`docs/diagrams/ch10/*`
- Modify: `chapters/10-sandbox/README.md`（只插入图片）

- [ ] **Step 1: 列图。** 候选的地方：章首（铁头把干活的地方围起来）；栅栏只拦走门的文件工具，命令从旁边翻过去；一条伸到栅栏外面的符号链接；整个放进箱子里才算数；执行前举手问一句。示意图候选：三种操作在本机版和容器版各变成什么。

- [ ] **Step 2 到 Step 4** 同任务 4，目录换成 `10-sandbox` 和 `ch10`，核对时是 `ok: 10 chapters`，提交信息 `docs(ch10): add illustrations and diagrams`。

---

## 收尾

### Task 19: 根 README、序章和站点地图

**Files:**
- Modify: `README.md`、`chapters/00-map/README.md`、`site/map.json`，以及 `site/` 下因为新章节而要调整的测试

- [ ] **Step 1: 根 `README.md`。**
  - 章节目录：第 6 到 10 章带链接和一句话简介，写法和第 1 到 5 章一致。第 11 到 13 章和终章仍只列标题。
  - 「环境要求」：加一句第 10 章的容器版需要 Docker，没有时那一部分跳过。
  - 「接真实模型」：第 2 到 5 章是 `go run ./demo --real`；第 6 章起是 `go run ./cmd/afz`，列出到第 10 章为止的开关（`-p`、`--mode`、`-c`、`--session`、`--no-session`、`--docker`、`--docker-image`、`--no-network`、`--ask`）各一句话。保留「没有实测过」的说明。
  - 「术语表」：补上这一批出现的词，至少有系统提示词（system prompt）、项目说明文件（context file）、会话文件、叶子（leaf）、分支（branch）、钩子（hook）、扩展（extension）、执行环境（execution environment）、权限确认。每个词标明第一次出现在哪一章。

- [ ] **Step 2: `chapters/00-map/README.md`。** 全景地图那张表的「教程」一列里，第 6 到 10 章改成指向章节目录的相对链接。

- [ ] **Step 3: `site/map.json`。** `ctx` 和 `print` 的 `chapters` 填 `["06-harness"]`，`ui` 填 `["07-modes"]`，`session` 填 `["08-sessions"]`，`ext` 填 `["09-extensions"]`，`sandbox` 填 `["10-sandbox"]`；这六条的 `solves` 按写好的章节各改成两句具体的话；`planned` 里去掉第 6 到 10 章；`summaries` 加这五章，每章一句。

- [ ] **Step 4: 核对。** `PI_REPO=<pi 仓库> make check` 输出 `ok: 10 chapters`，没有 pi 引用的问题。`make test` 通过。`make site` 成功；生成的首页上第 6 到 10 章对应的块是实心的，章节表里有这五行；五个新章节的页面都生成了，页面里的图片都在。根 README 和序章里的每个相对链接都指向存在的路径。

- [ ] **Step 5: 提交。**

```bash
git add README.md chapters/00-map/README.md site
git commit -m "docs: link chapters 6 to 10 from the README, the preface and the site map"
```

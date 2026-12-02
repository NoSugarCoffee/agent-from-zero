# 第 6 章 最小 harness

你对一个编程 agent 说：「把 hello.sh 里的 hello 改成你好，再运行它。」它怎么知道 hello.sh 在哪个目录？怎么知道自己能改文件、能跑命令？又怎么知道你们项目要求用中文回答？

模型自己什么都不知道，它知道的全是每次请求里有人写给它的。第 5 章的 `Agent` 记得住对话，能喊停，能插话，可它发出去的请求里系统提示词是空的，手边的工具也只有一个读文件的 `read`。把这些补齐的那一层叫 harness：告诉模型它在哪儿、能做什么、这个项目有什么规矩，再把读、写、改文件和执行命令的工具交到它手上。

![一个两手空空、坐在凳子上耸肩的大个子，小小的铁头推着一辆小车朝它走去，车上装着标着 \<tools\> 的工具箱、AGENTS.md 和写着 \<cwd\> 的路牌](illustration/01-bring-what-it-lacks.png)

这一章做完，你手里有一个 `AgentSession`：它读项目里的 `AGENTS.md`，拼出系统提示词，带上四个内置工具，包住第 5 章的 `Agent`。还有一条命令 `afz -p "..."`，问一句，打印回答，退出。代码已经写好了，先跑起来：

```
cd chapters/06-harness
go run ./demo
```

```demo
== 系统提示词 ==
You are a coding assistant running inside afz, a small coding agent harness. Help users inspect files, run commands, and modify code.

<tools>
- read: Read the contents of a file. Output is limited to 2000 lines or 50KB; use offset and limit to read large files in parts.
- bash: Execute a bash command in the working directory. Returns stdout and stderr together, limited to the last 2000 lines or 50KB. Optionally give a timeout in seconds.
- edit: Edit a file by replacing exact text. oldText must match exactly one place in the file.
- write: Write content to a file. Creates the file and its parent directories if needed, and overwrites it if it exists.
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

== 改一个文件，再运行它 ==
[工具] read {"path":"hello.sh"}
[结果] echo hello
[工具] edit {"path":"hello.sh","oldText":"hello","newText":"你好"}
[结果] Successfully replaced text in hello.sh.
[工具] bash {"command":"sh hello.sh"}
[结果] 你好
[回答] 改好了，运行输出是：你好
hello.sh 现在是：echo 你好

== 一次性输出 ==
hello.sh 打印一行：你好
```

## 一起读这三段

demo 先建了一个临时目录，往里放两个文件：`AGENTS.md`，内容是一行「用中文回答。」；`hello.sh`，内容是一行 `echo hello`。然后让假模型在这个目录里干活。临时目录的真实路径每次运行都不一样，demo 打印时把它换成了 `/work`。

### 系统提示词：五段

第一段是系统提示词的全文，一个字没改。这个会话的每一次模型请求都带着它，试验 1 会数给你看。它由五段拼成，段与段之间空一行：

1. 第一句没有标签，告诉模型它是谁、来干什么：一个跑在 afz 里的编程助手。afz 是我们这个 agent 的名字，取自 agent from zero。
2. `<tools>`：手边有哪些工具，一行一个，名字加一句说明。
3. `<rules>`：用这些工具的规矩，比如看文件用 `read`，别用 `cat`。
4. `<project_context>`：项目自己的规矩。里面的 `<project_instructions>` 装着 `/work/AGENTS.md` 的原文，`path` 写明它来自哪个文件。
5. `<cwd>`：工作目录（current working directory），agent 就在这个目录里干活。

拿开头的三个问题对一下。hello.sh 在哪？`<cwd>` 说了，在 `/work`。能改文件、能跑命令吗？`<tools>` 里有 `edit` 和 `bash`。项目有什么规矩？`<project_context>` 里写着「用中文回答。」。

`AGENTS.md` 是放在项目目录里、写给 agent 看的项目说明文件。人在里面写测试怎么跑、代码什么风格这类规矩，agent 每次启动都去读。文件名沿用 pi 的。

为什么是这个顺序？从通用到具体。前三段换一个项目也还是这几句；后两段每个项目、每个目录都不一样。项目的规矩和工作目录排在最后，后面紧接着就是对话，用户一开口，模型刚读完的正是「这个项目有什么规矩」和「你现在在哪」。

### 改一个文件，再运行它

第二段，用户说「把 hello.sh 里的 hello 改成你好，再运行它」。demo 订阅了事件，每次工具调用打印两行：`[工具]` 是模型要用的工具名和它给的参数，`[结果]` 是工具交还给模型的文字的第一行，后面还有内容时行尾加一个 `…`。

模型一共调了三次工具，一轮一次：

- `read`，参数 `{"path":"hello.sh"}`，结果是文件内容 `echo hello`。
- `edit`，参数有三样：改哪个文件（`path`），把哪段原文（`oldText`）换成什么（`newText`）。结果是一句 `Successfully replaced text in hello.sh.`。
- `bash`，参数是一条命令 `sh hello.sh`，结果是命令打印出来的 `你好`。

然后模型不再调工具，答了一句「改好了，运行输出是：你好」，运行结束。最后一行 `hello.sh 现在是：echo 你好` 是 demo 自己从磁盘上读的，证明文件真的改了。

这里要分清哪些是真的。模型是假的：三次调用和最后那句话都是 demo 写好的台词；换成真模型，先读、再改、再跑是它看了系统提示词和工具说明以后自己决定的。工具是真的：`hello.sh` 确实被改写了，`sh hello.sh` 确实起了一个进程。第四个工具 `write` 这次没出场，它负责把一个文件整个写下去，第 4 步再看。

### 一次性输出

第三段只有一行：`hello.sh 打印一行：你好`。

这一段用的是另一个会话，问的是「hello.sh 会打印什么？」。假模型照台词先调了一次 `bash`，再回答。可屏幕上既没有 `[工具]` 也没有 `[结果]`，只有最后那句回答。

这种用法叫一次性输出：问一句，等 agent 把活干完，只打印最后一条回答的文字，然后退出。它是给脚本和管道用的，所以标准输出里除了答案什么都没有。

pi 管它叫 print 模式，所以我们的函数叫 `RunPrint`，命令行上的开关是 `-p`。

那答案没出来怎么办？脚本看退出码，试验 6 让它失败一次。

## 动手改六次

下面的试验都改 `demo/main.go`，改完运行 `go run ./demo`。每做完一个，就用 `git checkout demo/main.go` 改回原样，再做下一个。

### 试验 1：模型到底收到了什么

先让问题发生。在打印 `hello.sh 现在是` 的那一行后面加几行，用第 5 章的办法直接建一个 `Agent`，问同一句话，再看它发出去的请求：

```diff
 	fmt.Fprintf(out, "hello.sh 现在是：%s", script)
+
+	bareFaux := ai.NewFaux(ai.FauxMessage(ai.TextContent{Text: "哪个 hello.sh？"}))
+	bare := agent.NewAgent(agent.AgentOptions{SystemPrompt: "", Tools: nil, Messages: nil, Stream: bareFaux.Stream})
+	bare.Prompt(context.Background(), ai.UserMessage{Text: "把 hello.sh 里的 hello 改成你好，再运行它"})
+	req := bareFaux.Calls()[0]
+	fmt.Fprintf(out, "系统提示词=%q 工具=%d 个 消息=%d 条\n", req.SystemPrompt, len(req.Tools), len(req.Messages))
```

`bareFaux.Calls()` 是假模型记下的每一次请求。运行，`hello.sh 现在是` 那一行下面多出一行：

```
系统提示词="" 工具=0 个 消息=1 条
```

模型收到的全部东西就是那一句话。哪个目录的 hello.sh？没人告诉它。拿什么改？一个工具也没有。

再看 `AgentSession` 发出去的。把刚加的最后两行换掉：

```diff
-	req := bareFaux.Calls()[0]
-	fmt.Fprintf(out, "系统提示词=%q 工具=%d 个 消息=%d 条\n", req.SystemPrompt, len(req.Tools), len(req.Messages))
+	for i, req := range editFaux.Calls() {
+		fmt.Fprintf(out, "第 %d 次请求：系统提示词和上面那段一样=%v 工具=%d 个 消息=%d 条\n",
+			i+1, req.SystemPrompt == s.SystemPrompt(), len(req.Tools), len(req.Messages))
+	}
```

`editFaux` 是第二段用的假模型，`s` 是那个会话。再运行，那一行变成四行：

```
第 1 次请求：系统提示词和上面那段一样=true 工具=4 个 消息=1 条
第 2 次请求：系统提示词和上面那段一样=true 工具=4 个 消息=3 条
第 3 次请求：系统提示词和上面那段一样=true 工具=4 个 消息=5 条
第 4 次请求：系统提示词和上面那段一样=true 工具=4 个 消息=7 条
```

四次请求，三次换来工具调用，一次换来回答，每一次都带着同一份系统提示词和四个工具的声明。消息从 1 条涨到 7 条，每一轮多一条助手消息和一条工具结果。模型每次都是从头读：先读系统提示词，再读整段对话。所以对话拖得再长，提示词里的规矩也还在它眼前。改回去。

### 试验 2：改 `AGENTS.md`，再加一份

把 demo 写进 `AGENTS.md` 的那句话换掉：

```diff
-	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("用中文回答。\n"), 0o644); err != nil {
+	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("回答不超过三句话。\n"), 0o644); err != nil {
```

运行。系统提示词的前三段没变，没有贴，后两段是：

```
<project_context>
Project-specific instructions and guidelines:

<project_instructions path="/work/AGENTS.md">
回答不超过三句话。
</project_instructions>
</project_context>

<cwd>
/work
</cwd>
```

文件里写什么，模型就读到什么，harness 不解释它，也不挑拣。照不照做是模型的事，harness 只保证它每次请求都读得到。改回去。

项目大了，子目录常有自己的规矩。那 agent 在子目录里干活时，听谁的？在创建 `out` 的那一行下面加几行，建一个子目录 `api`，里面再放一份 `AGENTS.md`，然后直接调用会话用来找说明文件的那个函数：

```diff
 	out := &pathMasker{w: os.Stdout, path: dir, mask: "/work"}
+
+	api := filepath.Join(dir, "api")
+	os.Mkdir(api, 0o755)
+	os.WriteFile(filepath.Join(api, "AGENTS.md"), []byte("接口字段用小驼峰。\n"), 0o644)
+	files, _ := harness.LoadContextFiles(api, dir)
+	for _, f := range files {
+		fmt.Fprintf(out, "%s：%s", f.Path, f.Content)
+	}
```

`LoadContextFiles` 的第一个参数是从哪个目录开始找，第二个是找到哪个目录为止。试验代码图省事，没有检查错误。运行，输出的最前面多出两行：

```
/work/AGENTS.md：用中文回答。
/work/api/AGENTS.md：接口字段用小驼峰。
```

从 `/work/api` 出发往上找，两份都找到了，交回来时外层的在前，离工作目录最近的在后。工作目录是 `/work/api` 的会话，就按这个顺序把它们一份一份放进 `<project_context>`，两份都在，谁也不盖掉谁。道理和五段的顺序一样：外层的规矩管得宽，里层的管得具体，具体的排在后面，离对话更近。改回去。

![铁头从标着 /work/api 的台阶走上标着 /work 的台阶，手里拿着一张 AGENTS.md，正弯腰捡起第二张，再往上的台阶被标着 ceiling 的栏杆拦住](illustration/02-up-the-stairs.png)

### 试验 3：`oldText` 出现两次

`edit` 靠一段原文认地方。要是这段原文在文件里不止一处呢？给 `hello.sh` 加一行：

```diff
-	if err := os.WriteFile(filepath.Join(dir, "hello.sh"), []byte("echo hello\n"), 0o644); err != nil {
+	if err := os.WriteFile(filepath.Join(dir, "hello.sh"), []byte("echo hello\necho hello world\n"), 0o644); err != nil {
```

现在文件里有两个 `hello`。第二段变成：

```
== 改一个文件，再运行它 ==
[工具] read {"path":"hello.sh"}
[结果] echo hello…
[工具] edit {"path":"hello.sh","oldText":"hello","newText":"你好"}
[出错] Found multiple matches for the text in hello.sh. The text must be unique. Provide more context to make it unique.
[工具] bash {"command":"sh hello.sh"}
[结果] hello…
[回答] 改好了，运行输出是：你好
hello.sh 现在是：echo hello
echo hello world
```

`edit` 那一步成了 `[出错]`：有多处匹配，工具要求原文只出现一次。最后两行是磁盘上的文件，一个字没动。假模型不看结果，照旧念了「改好了」，这句是台词，现在它是错的；真模型下一轮会读到这条出错的结果。

![纸上写着 echo hello 和 echo hello world，两处 hello 都被红圈圈住，铁头举着写有 hello、挂着 oldText 标签的卡片贴上去，嘴张成小圆圈，不知道该对哪一处](illustration/03-which-hello.png)

为什么不干脆改第一处？`edit` 没有行号，也没有光标，模型指地方的唯一办法是把那段原文抄一遍。原文出现两次，这次指认就落空了，模型想改的也许是第二处。改错了地方还回一句成功，比报错糟得多：模型以为改好了，接着往下干，毛病要到很后面才露出来。报错只多花一轮，而且错误信息把下一步说清楚了：`Provide more context to make it unique`，多抄一点上下文，让它只出现一次。

照它说的做，让 `oldText` 带上行尾的换行：

```diff
-		ai.FauxMessage(ai.ToolCall{ID: "call_2", Name: "edit", Arguments: []byte(`{"path":"hello.sh","oldText":"hello","newText":"你好"}`)}),
+		ai.FauxMessage(ai.ToolCall{ID: "call_2", Name: "edit", Arguments: []byte(`{"path":"hello.sh","oldText":"hello\n","newText":"你好\n"}`)}),
```

```
== 改一个文件，再运行它 ==
[工具] read {"path":"hello.sh"}
[结果] echo hello…
[工具] edit {"path":"hello.sh","oldText":"hello\n","newText":"你好\n"}
[结果] Successfully replaced text in hello.sh.
[工具] bash {"command":"sh hello.sh"}
[结果] 你好…
[回答] 改好了，运行输出是：你好
hello.sh 现在是：echo 你好
echo hello world
```

成了。`hello` 后面紧跟换行的地方全文只有一处，`hello world` 那一行对不上。改回去。

### 试验 4：三千行

模型写的命令会打印多少，事先谁也不知道。装一次依赖、跑一遍全部测试，几千行很平常。试验 1 看到了，工具结果进了对话，往后每次请求都带着它。让一条命令打印三千行，看模型拿到多少：

```diff
-		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"hello.sh"}`)}),
+		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "bash", Arguments: []byte(`{"command":"seq 1 3000 | tee big.txt"}`)}),
 		ai.FauxMessage(ai.ToolCall{ID: "call_2", Name: "edit", Arguments: []byte(`{"path":"hello.sh","oldText":"hello","newText":"你好"}`)}),
-		ai.FauxMessage(ai.ToolCall{ID: "call_3", Name: "bash", Arguments: []byte(`{"command":"sh hello.sh"}`)}),
+		ai.FauxMessage(ai.ToolCall{ID: "call_3", Name: "read", Arguments: []byte(`{"path":"big.txt"}`)}),
```

`seq 1 3000` 打印 1 到 3000，一行一个数。`tee big.txt` 把经手的内容照样打印出来，同时存一份到 `big.txt`。所以 `bash` 的输出是这三千行，后面 `read` 读的文件也是这三千行。demo 只打印结果的第一行，结尾得自己看，在 `hello.sh 现在是` 那一行后面加：

```diff
 	fmt.Fprintf(out, "hello.sh 现在是：%s", script)
+	for _, i := range []int{2, 6} {
+		lines := strings.Split(s.Messages()[i].(ai.ToolResultMessage).Text, "\n")
+		fmt.Fprintf(out, "共 %d 行，最后三行：%q\n", len(lines), lines[len(lines)-3:])
+	}
```

对话里的第 2 条和第 6 条消息是 `bash` 和 `read` 的工具结果（从 0 数起）。第二段变成：

```
== 改一个文件，再运行它 ==
[工具] bash {"command":"seq 1 3000 | tee big.txt"}
[结果] 1001…
[工具] edit {"path":"hello.sh","oldText":"hello","newText":"你好"}
[结果] Successfully replaced text in hello.sh.
[工具] read {"path":"big.txt"}
[结果] 1…
[回答] 改好了，运行输出是：你好
hello.sh 现在是：echo 你好
共 2002 行，最后三行：["3000" "" "[Showing lines 1001-3000 of 3000.]"]
共 2002 行，最后三行：["2000" "" "[Showing lines 1-2000 of 3000. Use offset=2001 to continue.]"]
```

同样的三千行，两个工具都只交回两千行，外加一个空行和一行方括号里的说明。可留下的不是同一头：`bash` 的结果从 `1001` 开始，到 `3000`；`read` 的结果从 `1` 开始，到 `2000`。

为什么不一样？看模型接下来要什么。文件是从头读起的，没读到的部分还在磁盘上，说明里告诉了模型怎么接着读：`Use offset=2001 to continue`。命令的输出正相反。要紧的在最后，编译器的报错、测试的汇总都在结尾。而且它没法接着读，输出过去了就没有了，再跑一遍可能很慢，结果也可能不一样了。所以文件留开头，命令输出留结尾。

![铁头一只手按着标着 read 的书里挂着 offset=2001 的红书签，另一只手捏着标着 bash 的打印机刚吐出的纸带，更早吐出的那一段已经垂进她脚边的废纸篓](illustration/04-book-and-tape.png)

末尾那行说明也不能省。没有它，模型分不清「文件只有两千行」和「文件被截掉了一千行」。

上限有两个，2000 行和 50 KB，先碰到哪个算哪个。三千个数字一共不到 15 KB，这次碰到的是行数。改回去。

### 试验 5：命令失败了

让 `bash` 那一步的命令失败：

```diff
-		ai.FauxMessage(ai.ToolCall{ID: "call_3", Name: "bash", Arguments: []byte(`{"command":"sh hello.sh"}`)}),
+		ai.FauxMessage(ai.ToolCall{ID: "call_3", Name: "bash", Arguments: []byte(`{"command":"sh hello.sh; echo 找不到 config.json >&2; exit 3"}`)}),
```

这条命令先照常运行 `hello.sh`，再往标准错误（stderr）写一句「找不到 config.json」，最后以退出码 3 结束。退出码（exit code）是进程结束时留给调用者的一个整数，0 是成功，别的都是失败。再把这条工具结果完整打印出来：

```diff
 	fmt.Fprintf(out, "hello.sh 现在是：%s", script)
+	result := s.Messages()[6].(ai.ToolResultMessage)
+	fmt.Fprintf(out, "IsError=%v Text=%q\n", result.IsError, result.Text)
```

第二段变成：

```
== 改一个文件，再运行它 ==
[工具] read {"path":"hello.sh"}
[结果] echo hello
[工具] edit {"path":"hello.sh","oldText":"hello","newText":"你好"}
[结果] Successfully replaced text in hello.sh.
[工具] bash {"command":"sh hello.sh; echo 找不到 config.json >&2; exit 3"}
[出错] 你好…
[回答] 改好了，运行输出是：你好
hello.sh 现在是：echo 你好
IsError=true Text="你好\n找不到 config.json\n\nCommand exited with code 3"
```

看最后一行，模型拿到三样东西。标准输出的 `你好` 和标准错误的「找不到 config.json」合在一起，谁先写出来谁在前。空一行，是 `Command exited with code 3`。还有 `IsError=true`。命令失败时，stderr 里那句话往往就是原因，模型要靠它决定下一步，所以两路输出一路都不能丢。

还有一处值得看：`bash` 失败了，demo 照常跑完了第三段，自己的退出码是 0。工具失败不等于这次运行失败。它只是一条 `IsError` 为真的工具结果，交还给模型，由模型决定是修、是换个办法，还是告诉用户。这是第 3 章定的规矩，四个工具都守着它。改回去。

### 试验 6：回答没出来

一次性输出只打印最后的回答。要是没有回答呢？把第三段假模型的最后一句台词删掉：

```diff
 		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "bash", Arguments: []byte(`{"command":"sh hello.sh"}`)}),
-		ai.FauxMessage(ai.TextContent{Text: "hello.sh 打印一行：你好"}),
 	)
```

台词只剩一次工具调用。工具跑完，循环再去请求模型，假模型没有台词可念，交出一条结束原因为 `error` 的消息。运行时在后面接一条 `echo`，把退出码打印出来：

```
go run ./demo; echo "退出码 $?"
```

前两段和 demo 一样，第三段变成：

```
== 一次性输出 ==
faux: no scripted response left (call 2)
exit status 1
退出码 1
```

`faux: no scripted response left (call 2)` 是那条 `error` 消息带的错误信息，它走的是标准错误。`exit status 1` 是 `go run` 自己加的一行，说它运行的程序以 1 退出。标准输出里一个字的回答都没有。调用它的脚本不用猜输出是不是答案，看退出码就行，0 才是答案。改回去。

## 现在把它写出来

代码在 `chapters/06-harness`，它是第 5 章的完整拷贝，加上这一章动过的文件，清单在最后。动过的文件分在四个包里：`harness` 管系统提示词和会话，`tools` 放四个工具，`modes` 放界面，`cmd/afz` 是命令行入口。我们按 demo 输出的顺序写：先是系统提示词，再是四个工具，最后是一次性输出。

### 第 1 步：往上找 `AGENTS.md`（`harness/context_files.go`）

一份说明文件就是路径加内容：

```go
// ContextFile is one project instruction file.
type ContextFile struct {
	Path    string // absolute
	Content string
}
```

`LoadContextFiles` 从工作目录出发，一层一层往上走，每到一个目录就试着读里面的 `AGENTS.md`。循环的前半：

```go
	var files []ContextFile
	for {
		path := filepath.Join(dir, contextFileName)
		data, err := os.ReadFile(path)
		switch {
		case err == nil:
			files = append(files, ContextFile{Path: path, Content: string(data)})
		case !errors.Is(err, fs.ErrNotExist):
			// A file that exists but cannot be read would silently drop instructions the user wrote.
			return nil, fmt.Errorf("harness: load context file: %w", err)
		}
```

`switch` 后面不带值，是 Go 里 if、else if 一串的写法。读文件有三种结果。读到了，记下来。文件不存在（`fs.ErrNotExist`），这再平常不过，大多数目录里都没有这个文件，什么也不做。文件在却读不了，比如没有权限，就整个失败：用户写了规矩，agent 悄悄没读到，比启动不了更糟。

循环的后半决定接着往上走还是停：

```go
		parent := filepath.Dir(dir)
		if dir == stop || parent == dir {
			break
		}
		dir = parent
	}
	// Outer files are more general; putting them first lets the closer file have the last word.
	slices.Reverse(files)
	return files, nil
```

`filepath.Dir` 取上一层目录。走到了 `stop`，或者上一层就是自己（到了文件系统的根 `/`），就停。`stop` 来自第二个参数 `ceiling`：给一个目录，就找到那个目录为止；给空字符串，就一直找到根。循环是从里往外走的，收集到的顺序是里层在前，`slices.Reverse` 把它倒过来，试验 2 的两行输出就是倒过来以后的顺序。

为什么要有 `ceiling`？`afz` 命令给的是空字符串，一路找到根，你放在主目录里的 `AGENTS.md` 也读得到。demo 和测试给的是临时目录自己。不然你机器上临时目录的上面碰巧有一份 `AGENTS.md`，你跑出来的系统提示词就和这里贴的不一样了。`ceiling` 是按路径比较的，比较前两边都要化成同一种写法，原因在旁白 1。

这个文件有五个测试，跑一下：

```
go test ./harness -run TestLoadContextFiles -v
```

```
=== RUN   TestLoadContextFilesOutermostFirst
--- PASS: TestLoadContextFilesOutermostFirst (0.00s)
=== RUN   TestLoadContextFilesStopsAtCeiling
--- PASS: TestLoadContextFilesStopsAtCeiling (0.00s)
=== RUN   TestLoadContextFilesSymlinkedCeiling
--- PASS: TestLoadContextFilesSymlinkedCeiling (0.00s)
=== RUN   TestLoadContextFilesNoneFound
--- PASS: TestLoadContextFilesNoneFound (0.00s)
=== RUN   TestLoadContextFilesUnreadable
--- PASS: TestLoadContextFilesUnreadable (0.00s)
PASS
ok  	afz/harness	0.459s
```

外层在前、到 `ceiling` 为止、一份都没有、有一份读不了，上面说的每一种情况各有一个测试。耗时每次不一样。

### 第 2 步：拼出系统提示词（`harness/system_prompt.go`）

原料有三样，工具、说明文件、工作目录：

```go
// PromptOptions is everything the system prompt is built from.
type PromptOptions struct {
	Tools        []agent.Tool
	ContextFiles []ContextFile
	Cwd          string
}
```

五段的顺序就写在 `BuildSystemPrompt` 里，从上往下读就是屏幕上的顺序：

```go
func BuildSystemPrompt(opts PromptOptions) string {
	sections := []string{
		preamble,
		tagged("tools", toolLines(opts.Tools)),
		tagged("rules", ruleLines(opts.Tools)),
	}
	if len(opts.ContextFiles) > 0 {
		sections = append(sections, tagged("project_context", projectContext(opts.ContextFiles)))
	}
	sections = append(sections, tagged("cwd", opts.Cwd))
	return strings.Join(sections, "\n\n")
}
```

![左边是 demo 打印的系统提示词的五段，右边是 BuildSystemPrompt 里拼出每一段的那一处，红色是只在找到 AGENTS.md 时才出现的 \<project_context\>，铁头指着它](diagram/prompt-sections.svg)

看中间的 `if`：一份说明文件都没找到时，`<project_context>` 整段不出现。`preamble` 是开头那句话，一个常量。`tagged` 给一段套上一对标签：

```go
func tagged(name, body string) string {
	return fmt.Sprintf("<%s>\n%s\n</%s>", name, body, name)
}
```

标签是用来划边界的。`AGENTS.md` 里写什么的都有，可能自己就带着标题和列表。有一头一尾两个标签，模型分得清哪里是项目的规矩，哪里又回到了 harness 的话。

`<tools>` 那一段由 `toolLines` 生成，每个工具一行，名字加上它的 `Description`：

```go
	lines := make([]string, len(tools))
	for i, t := range tools {
		lines[i] = fmt.Sprintf("- %s: %s", t.Name, t.Description)
	}
	return strings.Join(lines, "\n")
```

这和随请求发出去的工具声明（第 4 章）是同一批工具、同一句说明，这里只是在提示词里再列成一张清单。

`<rules>` 有一处要小心。规矩里点了工具的名字：

```go
// ruleLines names a tool only when it is present, so the model is never told to use a tool it does not have.
func ruleLines(tools []agent.Tool) string {
	has := func(name string) bool {
		return slices.ContainsFunc(tools, func(t agent.Tool) bool { return t.Name == name })
	}
	var rules []string
	if has("read") {
		rules = append(rules, "- Use read to examine files instead of cat or sed.")
	}
	if has("edit") && has("write") {
		rules = append(rules, "- Use edit for targeted changes and write only for new files or complete rewrites.")
	}
```

`has` 是一个定义在函数里面的小函数，查某个名字的工具在不在。一条规矩提到哪个工具，就先查那个工具在不在场。我们拿掉两个工具，看规矩跟不跟着变。这是试验，改 `demo/main.go` 的 `newSession`，只留前两个工具：

```diff
-		Tools:          tools.Coding(dir),
+		Tools:          tools.Coding(dir)[:2],
```

`[:2]` 取切片的前两个元素，也就是 `read` 和 `bash`。运行，系统提示词的中间两段变成：

```
<tools>
- read: Read the contents of a file. Output is limited to 2000 lines or 50KB; use offset and limit to read large files in parts.
- bash: Execute a bash command in the working directory. Returns stdout and stderr together, limited to the last 2000 lines or 50KB. Optionally give a timeout in seconds.
</tools>

<rules>
- Use read to examine files instead of cat or sed.
- Be concise in your responses.
- Show file paths clearly when working with files.
</rules>
```

`<tools>` 剩两行，`<rules>` 里讲 `edit` 和 `write` 的那一条也跟着不见了。第二段里，台词中的那次 `edit` 拿到的是第 3 章的出错结果 `Tool edit not found`。假模型是照着台词才去调的。可要是提示词里还留着「小改动用 edit」那一条，真模型就是被我们自己的话带着去调一个不存在的工具了。改回去（`git checkout demo/main.go`）。

`ruleLines` 最后两条规矩，回答简洁、写清文件路径，和工具无关，总是在。`projectContext` 给每份说明文件套一层 `<project_instructions path="...">`，并去掉文件末尾的空白，没有贴。

### 第 3 步：两个上限，两种截法（`tools/truncate.go`）

试验 4 的两个上限是两个常量：

```go
// The limits keep one tool result from filling the model's context window.
const (
	MaxLines = 2000
	MaxBytes = 50 * 1024
)
```

注释说了它们防的是什么。模型一次请求能读的总长度有限，这个长度叫上下文窗口（context window），第 11 章细讲；现在只要知道，不能让一条工具结果把它占满。

留开头的 `TruncateHead`，核心是一个循环：

```go
	kept, size := 0, 0
	for kept < total && kept < maxLines && size+len(lines[kept]) <= maxBytes {
		size += len(lines[kept])
		kept++
	}
```

`lines` 是按行切开的文本，每行带着自己的换行符；`total` 是总行数。从第一行起一行一行地收，三个条件有一个不满足就停：行收完了，够 2000 行了，或者再收一行就超过 50 KB。所以留下的总是整行，不会把一行从中间切开。`len` 数的是 UTF-8 字节。例如「中」占 3 个字节，「𠮷」占 4 个。

留结尾的 `TruncateTail` 是同一个循环倒着走，`lines[kept]` 换成 `lines[total-1-kept]`，从最后一行往前收。

有一种情况循环一行都收不进去：第一行自己就超过 50 KB，比如压成一行的 JSON。这时 `TruncateHead` 不交白卷：

```go
	if kept == 0 && total > 0 {
		// Returning nothing would hide the file entirely; a cut first line is more useful.
		end := maxBytes
		for end > 0 && !utf8.RuneStart(lines[0][end]) {
			end--
		}
		return Truncation{Text: lines[0][:end], Truncated: true, TotalLines: total, FirstLine: 1, LastLine: 1, PartialLine: true}
	}
```

它交回这一行的前 50 KB，并把 `PartialLine` 设成 true，告诉调用它的工具「这一行是切开的」。中间那个小循环在往回退：`utf8.RuneStart` 报告一个字节是不是某个字的第一个字节，不是就再退一格，免得一刀切在一个汉字的 3 个字节中间。`TruncateTail` 也有这个分支，方向相反：最后一行自己就超过 50 KB 时，它交回这一行的最后 50 KB。

交回的 `Truncation` 除了留下的文字，还记着原文一共多少行（`TotalLines`）、留下的是第几行到第几行（`FirstLine`、`LastLine`）。工具拿这几个数写末尾那行说明。测试在 `tools/truncate_test.go`：

```
go test ./tools -run TestTruncate -v
```

```
=== RUN   TestTruncateHeadKeepsWholeLines
--- PASS: TestTruncateHeadKeepsWholeLines (0.00s)
=== RUN   TestTruncateHeadByBytes
--- PASS: TestTruncateHeadByBytes (0.00s)
=== RUN   TestTruncateTailKeepsTheEnd
--- PASS: TestTruncateTailKeepsTheEnd (0.00s)
=== RUN   TestTruncateNeverSplitsARune
--- PASS: TestTruncateNeverSplitsARune (0.00s)
=== RUN   TestTruncateOneHugeLine
--- PASS: TestTruncateOneHugeLine (0.00s)
=== RUN   TestTruncateNonPositiveLimitKeepsNothing
--- PASS: TestTruncateNonPositiveLimitKeepsNothing (0.00s)
PASS
ok  	afz/tools	0.370s
```

第四个测试拿一串汉字去截，检查没有切出半个字。

### 第 4 步：`read`、`write`、`edit`（`tools/`）

三个文件工具都用第 3 章的 `agent.NewTool` 创建，参数各是一个结构体。先看它们共用的一个小函数，`tools/coding.go`：

```go
// resolve makes a model-given path absolute. Confinement to root is added by a later chapter.
func resolve(root, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(root, path)
}
```

模型给相对路径，就接在 `root`（工作目录）后面；给绝对路径，原样用。请注意它什么都不拦。绝对路径指到哪儿就读写到哪儿，`../` 接上去以后跑出了工作目录也照办。注释说了，把路径限制在工作目录里是后面的事，那是第 10 章。

**`read`**（`tools/read.go`）的参数：

```go
type readArgs struct {
	Path   string `json:"path"`
	Offset int    `json:"offset"` // 1-based first line; 0 means from the start
	Limit  int    `json:"limit"`  // 0 means up to the truncation limits
}
```

`offset` 是从第几行读起，第一行是 1；`limit` 是最多读几行。两个都不给，就从头读到上限。工具先按这两个参数选出行，再交给 `TruncateHead`，然后决定要不要加说明：

```go
			if lastShown < len(lines) {
				notes = append(notes, fmt.Sprintf("[Showing lines %d-%d of %d. Use offset=%d to continue.]",
					start+1, lastShown, len(lines), lastShown+1))
			}
```

`lastShown` 是交回去的最后一行的行号。只要它不是文件的最后一行，就加这句说明，被上限截住的和被 `limit` 拦住的都一样。试验 4 里它是 `[Showing lines 1-2000 of 3000. Use offset=2001 to continue.]`，模型下一次带着 `"offset":2001` 再调，就读到剩下的一千行。交回的是切开的半行时，`read` 另加一句说明，说第几行超过了 50 KB、只给了它的前 50 KB，剩下的用 `bash` 去读。`offset` 要是超过了文件的行数，`read` 报错，马上就试。

**`write`**（`tools/write.go`）把一个文件整个写下去，参数是 `path` 和 `content`：

```go
			path := resolve(root, args.Path)
			defer lockFile(path)()
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return "", err
			}
			if err := os.WriteFile(path, []byte(args.Content), 0o644); err != nil {
				return "", err
			}
			unit := "bytes"
			if len(args.Content) == 1 {
				unit = "byte"
			}
			return fmt.Sprintf("Successfully wrote %d %s to %s", len(args.Content), unit, args.Path), nil
```

`lockFile` 那一行等一下和 `edit` 一起讲。上级目录不存在就先建出来（`os.MkdirAll`），文件已经在就整个盖掉，最后交回一句话，说写了多少字节、写到了哪儿。`0o755` 和 `0o644` 是八进制写的权限位，建目录、建新文件时用。

`write` 在 demo 里一次都没出场，`read` 的 `offset` 也没用过。让它们上场（试验，改 `demo/main.go`）：`read` 从第 2 行读起，而 `hello.sh` 只有一行；改文件的活交给 `write`，把整个文件重写一遍：

```diff
-		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"hello.sh"}`)}),
-		ai.FauxMessage(ai.ToolCall{ID: "call_2", Name: "edit", Arguments: []byte(`{"path":"hello.sh","oldText":"hello","newText":"你好"}`)}),
+		ai.FauxMessage(ai.ToolCall{ID: "call_1", Name: "read", Arguments: []byte(`{"path":"hello.sh","offset":2}`)}),
+		ai.FauxMessage(ai.ToolCall{ID: "call_2", Name: "write", Arguments: []byte(`{"path":"hello.sh","content":"echo 你好\n"}`)}),
```

第二段变成：

```
== 改一个文件，再运行它 ==
[工具] read {"path":"hello.sh","offset":2}
[出错] Offset 2 is beyond end of file (1 line total)
[工具] write {"path":"hello.sh","content":"echo 你好\n"}
[结果] Successfully wrote 12 bytes to hello.sh
[工具] bash {"command":"sh hello.sh"}
[结果] 你好
[回答] 改好了，运行输出是：你好
hello.sh 现在是：echo 你好
```

`read` 的错误信息告诉模型文件一共只有 1 行。`write` 写了 12 个字节：`echo` 加一个空格是 5 个，两个汉字 6 个，换行 1 个。结果和用 `edit` 一样，文件成了 `echo 你好`，可模型得把整个文件的内容重新说一遍。文件只有一行时看不出差别，换成一千行的文件，改一个词就要重写一千行，又慢又容易抄错。所以 `<rules>` 里那一条让模型只改几处时用 `edit`，建新文件或者整个重写才用 `write`。改回去（`git checkout demo/main.go`）。

**`edit`**（`tools/edit.go`）的参数是 `path`、`oldText`、`newText`，先找 `oldText` 的第一处，再检查它是否唯一：

```go
			first := strings.Index(content, args.OldText)
			if first < 0 {
				return "", fmt.Errorf("Could not find the exact text in %s. The old text must match exactly, including whitespace and newlines.", args.Path)
			}
			if strings.Contains(content[first+1:], args.OldText) {
				return "", fmt.Errorf("Found multiple matches for the text in %s. The text must be unique. Provide more context to make it unique.", args.Path)
			}
```

找到第一处后，从它的起点往后移一个字节继续找，这样连重叠的匹配也能发现。比如 `banana` 里的 `ana` 分别从第 2 个和第 4 个字节开始。一处也找不到，多半是模型记错了原文，差一个空格、一层缩进都对不上，错误信息提醒它空白和换行也要一模一样。多于 1 次就是试验 3。恰好 1 次才往下走：

```go
			updated := content[:first] + args.NewText + content[first+len(args.OldText):]
			if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
				return "", err
			}
			return fmt.Sprintf("Successfully replaced text in %s.", args.Path), nil
```

写回时，把匹配位置之前的内容、`newText` 和匹配位置之后的内容拼起来。成功时只回一句换好了，不把改完的文件贴回去，模型要看可以再 `read`。这段代码上面还有两道检查没有贴：`oldText` 是空的，报错，因为它没有指明要替换哪段文字；`newText` 和 `oldText` 一样，也报错，免得模型以为自己改了什么。

还剩一件事：一条消息里改同一个文件两处。`edit` 先把整个文件读进来，换掉一处，再整个写回去。第 4 章的循环把一条消息里的几个工具调用同时跑，模型在一条消息里发两个 `edit` 改同一个文件，两个都读到旧内容，各换各的一处，后写回去的那个把先写的盖掉。两个都回 `Successfully replaced text`，模型以为两处都改好了，磁盘上只有一处。所以 `edit` 从读到写回一直拿着这个文件的锁，`write` 写的时候也拿着：

```go
			path := resolve(root, args.Path)
			// Held from the read to the write back, so a parallel edit or write of the same file
			// cannot land in between and be overwritten.
			defer lockFile(path)()
```

锁在 `tools/file_lock.go`，一个文件一把，认的是 `resolve` 算出的绝对路径再用 `filepath.Clean` 理干净，`a/./b.txt` 和 `a/b.txt` 用同一把。改不同的文件不用等，照样同时跑。`edit_test.go` 里的 `TestEditConcurrentEditsOfOneFileAllLand` 让 50 个 `edit` 同时改一个文件的 50 处；把 `defer lockFile(path)()` 删掉再跑，每次都有几处没改上。

这几种失败在代码里都是 `return "", err`。第 3 章的 `RunToolCall` 把工具交回的 `error` 变成一条 `IsError` 为真的工具结果，文字就是错误信息。所以这些英文句子是写给模型看的，每一句都说了错在哪、下一步怎么办。

### 第 5 步：`bash`，起一个子进程（`tools/bash.go`）

第四个工具做的事不一样：它不碰文件，它运行模型写的命令。运行命令的是 `RunCommand`，用的是 Go 标准库的 `os/exec` 包。它的中段：

```go
	output := &tailBuffer{limit: 2 * MaxBytes}
	cmd := exec.CommandContext(runCtx, "bash", "-c", command)
	cmd.Dir = dir
	// One writer for both streams makes exec use a single pipe, so lines keep their arrival order.
	cmd.Stdout = output
	cmd.Stderr = output
```

`exec.CommandContext` 描述一个要起的进程：程序是 `bash`，参数是 `-c` 和命令的原文，意思是让 bash 把这个字符串当脚本执行。所以管道、重定向、`;` 这些 shell 的写法都能用，试验 4 的 `seq 1 3000 | tee big.txt` 靠的就是它。这时进程还没起来，`cmd` 只是一张填好的单子：`cmd.Dir` 是进程的工作目录，`runCtx` 是能叫停它的那个 ctx。

我们起的这个 bash 叫子进程（child process），它是我们这个 Go 程序的孩子。`cmd.Stdout` 和 `cmd.Stderr` 说的是子进程的两路输出各往哪儿写，这里两个字段给的是同一个 `output`。

给同一个是有讲究的。`os/exec` 发现两边是同一个写入者，就只建一条管道（pipe）。管道是一根单向的通道，子进程从一头写，我们从另一头读。子进程的 stdout 和 stderr 都接在写的那一头，于是两路输出按写出来的先后混在一条流里，试验 5 的「你好」和「找不到 config.json」就是这样排在一起的。要是给两个不同的写入者，那就是两条管道，两路输出各自到达。各收各的，就说不清哪一行在前；收到同一个地方，也只能按数据块到达的先后排，谁先谁后要看操作系统怎么调度，不一定是写出来的先后。

`output` 是一个 `tailBuffer`，它只留最后 100 KB，旁白 2 讲它。

单子填完，起进程，等它结束：

```go
	if err := cmd.Start(); err != nil {
		return CommandResult{}, err
	}
	// Wait's error repeats what ProcessState and the contexts already say:
	// a non-zero exit, a kill after cancellation, or ErrWaitDelay for a lingering child.
	_ = cmd.Wait()
```

`cmd.Start` 才真正把 bash 起起来，起不来才返回错误，比如机器上没有 bash。`cmd.Wait` 等两件事：进程退出，管道里的输出全部读完。`_ =` 是明说这个返回值不要了。命令以非零退出时 `Wait` 也返回 error，可那不是我们的错误，是命令的结果，下面从别处取：

```go
	return CommandResult{
		Output:     string(output.data),
		TotalLines: output.lines(),
		ExitCode:   cmd.ProcessState.ExitCode(),
		Aborted:    ctx.Err() != nil,
		TimedOut:   ctx.Err() == nil && runCtx.Err() != nil,
	}, nil
```

`cmd.ProcessState` 是进程结束后留下的状态，退出码从这里拿。最后两行分辨进程是被谁叫停的。`ctx` 是调用方给的，`Abort` 取消的就是它。`runCtx` 是在它上面加了期限的那一个，模型给了 `timeout` 参数才加。`ctx` 没事而 `runCtx` 到头了，就是超时。

工具这一层把 `CommandResult` 变成给模型的文字。先用 `TruncateTail` 留结尾，截过就加一行方括号里的说明：试验 4 的那一句，或者最后一行被切开时的 `[The last line of the output is longer than 50KB; only its end is shown.]`。一点输出都没有就写 `(no output)`。然后按结局接上一行：

```go
			switch {
			case result.Aborted:
				return "", errors.New(withNote(text, "Command aborted"))
			case result.TimedOut:
				return "", errors.New(withNote(text, fmt.Sprintf("Command timed out after %d seconds", args.Timeout)))
			case result.ExitCode != 0:
				return "", errors.New(withNote(text, fmt.Sprintf("Command exited with code %d", result.ExitCode)))
			}
			return text, nil
```

`withNote` 在文字后面空一行再接一句。三种不顺利的结局都带着已有的输出，作为 error 返回，模型拿到的是 `IsError` 为真、输出一行不少的结果。试验 5 的 `"你好\n找不到 config.json\n\nCommand exited with code 3"` 就是第三个分支拼出来的。

### 第 6 步：喊停要杀一整组，等也不能一直等（`tools/bash.go`）

第 5 步跳过了 `RunCommand` 里的三行设置：

```go
	// Children such as `sleep 30 &` would outlive a kill of bash alone; their own
	// process group lets one signal reach all of them.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	// A background child keeps the pipe open after bash exits; do not wait for it forever.
	cmd.WaitDelay = time.Second
```

它们对付的是同一类麻烦：bash 自己还会起进程。命令末尾加一个 `&`，比如 `sleep 30 &`，这条命令就在后台跑，bash 不等它。

**先说喊停。** `runCtx` 一取消，`os/exec` 就调用 `cmd.Cancel`。不设置的话，它默认杀掉自己起的那个进程，也就是 bash。只杀 bash 够不够？试一下。这是试验，改 `tools/bash.go`，把 `cmd.Process.Pid` 前面的负号删掉，让它只杀 bash：

```diff
-	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
+	cmd.Cancel = func() error { return syscall.Kill(cmd.Process.Pid, syscall.SIGKILL) }
```

```
go test ./tools -run TestBashAbortKillsTheProcessGroup -v
```

```
=== RUN   TestBashAbortKillsTheProcessGroup
    bash_test.go:102: background sleep 87467 still alive after abort
--- FAIL: TestBashAbortKillsTheProcessGroup (2.21s)
FAIL
FAIL	afz/tools	2.718s
FAIL
```

这个测试让 bash 执行 `sleep 30 & echo $!; wait`：在后台起一个 `sleep 30`，打印它的进程号，然后等着。0.2 秒后测试取消 ctx。bash 被杀了，可测试接着发现那个 `sleep` 还活着（进程号每次不一样）。bash 死了，它的孩子不会跟着死。换成模型在后台起的一个开发服务器，就是你喊了停，它还占着端口。

先说「杀」是怎么回事。杀一个进程，是给它发一个信号（signal）。信号是操作系统通知进程的办法，终端里的 `kill` 命令发的就是它，`SIGKILL` 是其中进程拦不住也躲不开的那一个。

信号可以一次发给一组进程。操作系统允许把几个进程编成一组，叫进程组（process group）。`Setpgid: true` 让 bash 一出生就自己另立一组，组的编号就是 bash 的进程号，它起的孩子都落在这一组里。`syscall.Kill` 的第一个参数写成负数，意思是发给这个编号的整个组，所以 `-cmd.Process.Pid` 一下杀掉 bash 和它所有的孩子。

你可能会问，为什么要另立一组，直接杀 bash 原来所在的那一组不行吗？不行。不另立的话，bash 和我们这个 Go 程序在同一组里，杀那一组就把 agent 自己也杀了。

![左边只杀 bash，bash 死了，它的孩子 sleep 30 还活着；右边带负号杀一整组，红框里的进程组装着 bash 和 sleep 30，两个都被杀，我们的 Go 程序在组外，铁头指着红框](diagram/kill-the-group.svg)

把 `tools/bash.go` 改回去（`git checkout tools/bash.go`）。超时走的也是这条路：`runCtx` 到期，`cmd.Cancel` 被调用，整组被杀。

**再说等。** 没人喊停、命令自己顺利结束时，后台进程照样惹麻烦。拿 `sleep 30 & echo started` 来说，bash 打印完 `started` 立刻就退出了。可 `cmd.Wait` 等的是两件事，第二件是管道读完，而管道要等拿着写入那一头的进程全都放手才算到头。后台的 `sleep` 是 bash 的孩子，出生时继承了 bash 的输出，手里也攥着这一头。它一个字都不写，但只要它活着，管道就不到头。试验：删掉 `cmd.WaitDelay` 那一行：

```diff
 	// A background child keeps the pipe open after bash exits; do not wait for it forever.
-	cmd.WaitDelay = time.Second
```

```
go test ./tools -run TestBashDoesNotWaitForBackgroundChildren -v
```

这次要等半分钟：

```
=== RUN   TestBashDoesNotWaitForBackgroundChildren
    bash_test.go:110: {"command":"sleep 30 & echo started $!"} took 30.013784458s, want under 3s
--- FAIL: TestBashDoesNotWaitForBackgroundChildren (30.02s)
FAIL
FAIL	afz/tools	30.465s
FAIL
```

bash 早就退出了，`Wait` 却陪着 `sleep` 等了整整 30 秒。模型要是在后台起了一个不会自己退出的服务，agent 就永远卡在这一次工具调用上。

`cmd.WaitDelay` 给 `Wait` 的等待加一个期限。它从 bash 退出或者 ctx 被取消的那一刻开始计时，哪个先到算哪个。期限到了，进程要是还没退出，`os/exec` 就杀掉它；管道要是还开着，就强行关掉，让 `Wait` 返回。喊停时 `cmd.Cancel` 已经杀了整组，所以我们用得上的是后一半。期限给的是一秒：bash 退出后，最多再等一秒钟的输出。像 `sleep 30 & echo started` 这样 bash 自己已经退出、后台进程还攥着管道的情况，一秒后 `os/exec` 关掉的只是管道，后台的 `sleep` 没有被杀，它接着跑，只是它后面再打印什么，已经没人读了。改回去，这个测试一秒出头就通过。

![标着 bash 的凳子已经空了，标着 sleep 30 的小人睡在水管另一头，手还攥着管口，铁头在这一头端着空盘子，看着挂着 WaitDelay 标签的秒表等](illustration/05-still-holding-the-pipe.png)

### 第 7 步：接在一起（`tools/coding.go`、`harness/agent_session.go`）

四个工具由一个函数一起交出来：

```go
// Coding returns the four built-in tools in the order read, bash, edit, write.
func Coding(root string) []agent.Tool {
	return []agent.Tool{NewRead(root), NewBash(root), NewEdit(root), NewWrite(root)}
}
```

系统提示词里 `<tools>` 的四行就是这个顺序。

`CreateAgentSession` 要四样东西：

```go
// SessionOptions configures CreateAgentSession.
type SessionOptions struct {
	Cwd            string // where the search for AGENTS.md starts; a relative path is made absolute
	Stream         ai.StreamFunc
	Tools          []agent.Tool
	ContextCeiling string // passed to LoadContextFiles
}
```

工作目录，模型（第 1 章的 `StreamFunc`，假的真的都行），工具，还有第 1 步的 `ceiling`。它先检查 `Cwd` 是一个存在的目录、`Stream` 不是 nil，然后把前面几步接起来：

```go
	files, err := LoadContextFiles(cwd, opts.ContextCeiling)
	if err != nil {
		return nil, err
	}
	systemPrompt := BuildSystemPrompt(PromptOptions{Tools: opts.Tools, ContextFiles: files, Cwd: cwd})
	return &AgentSession{
		agent: agent.NewAgent(agent.AgentOptions{
			SystemPrompt: systemPrompt,
			Tools:        opts.Tools,
			Messages:     nil,
			Stream:       opts.Stream,
		}),
		systemPrompt: systemPrompt,
	}, nil
```

找说明文件（第 1 步），拼系统提示词（第 2 步），建一个第 5 章的 `Agent`。同一份 `opts.Tools` 用了两次，一次写进提示词，一次交给 `Agent` 去执行，所以提示词里说有的工具一定真的有。

`AgentSession` 自己只有两个字段：那个 `Agent`，和拼好的提示词。它的方法几乎都是转手：

```go
// Prompt sends text as a user message and blocks until the run ends. How the run ended is in Messages.
func (s *AgentSession) Prompt(ctx context.Context, text string) error {
	return s.agent.Prompt(ctx, ai.UserMessage{Text: text})
}
```

`Steer`、`FollowUp`、`Abort`、`Subscribe`、`Messages`、`IsStreaming` 也都只有一行，交给里面的 `Agent`。调用的人只管给字符串，不用自己造 `ai.UserMessage`。

只是转手，也值得单独立一个类型吗？值得，它是一个固定的接头。类型上面的注释写着 `Every interface talks to this object`：每一种界面都只和它打交道。demo、下一步的 `RunPrint`、第 7 章的交互式终端，拿到的都是 `*AgentSession`。后面几章给 harness 加能力，就加在这个类型里，界面那边的代码不用跟着动。

名字里的 session 是会话。在这一章，它指 harness 包着的这一段对话，还不会存盘，程序一退出对话就没了。把会话存进文件是第 8 章的事。

demo 就是照这一步接的：`demo/main.go` 的 `newSession` 调用 `CreateAgentSession`，工具给的是 `tools.Coding(dir)`。同一个文件里的 `printToolTraffic` 是打印 `[工具]`、`[结果]`、`[回答]` 的那个监听器，`pathMasker` 把临时目录换成 `/work`，都是管道代码，没有贴。

### 第 8 步：一次性输出和退出码（`modes/print.go`、`cmd/afz/main.go`）

`RunPrint` 的前半：

```go
func RunPrint(ctx context.Context, s *harness.AgentSession, prompt string, out io.Writer) error {
	if err := s.Prompt(ctx, prompt); err != nil {
		return err
	}
	last, ok := lastAssistant(s.Messages())
	if !ok {
		return errors.New("the run ended without an assistant message")
	}
```

发出问题，等运行结束（`Prompt` 跑完才返回，第 5 章），从对话里找出最后一条助手消息。中间那几轮的助手消息和工具结果一概不看。`out` 的类型 `io.Writer` 是 Go 里「能往里写字节的东西」：demo 传的是那个把路径换成 `/work` 的写入者，`afz` 传的是标准输出 `os.Stdout`。

后半按结束原因分三种情况：

```go
	switch last.StopReason {
	case ai.StopReasonError, ai.StopReasonAborted:
		return errors.New(last.ErrorMessage)
	}
	if _, err := fmt.Fprintln(out, last.Text()); err != nil {
		return err
	}
	// A cut-off answer is still worth showing, but a script must be able to tell it from a complete one.
	if last.StopReason == ai.StopReasonLength {
		return errors.New("the answer was cut off by the model's output limit")
	}
	return nil
```

- `error` 或 `aborted`：什么都不写，把错误信息作为 error 返回。试验 6 走的是这一条。
- 正常结束：把回答的文字写到 `out`，后面加一个换行，返回 nil。
- `length`：回答撞上了模型单次输出的上限，只说了一半（第 1 章的结束原因之一）。先把这一半写出去，再返回 error。注释说了为什么两样都做：半个回答也有用，但脚本得分得出它不完整。

`cmd/afz/main.go` 的 `run` 把 error 变成退出码：

```go
	prompt := flags.String("p", "", "the prompt to answer")
	// Words after the prompt are most likely an unquoted rest of it; answering only the first word would mislead.
	if err := flags.Parse(args); err != nil || *prompt == "" || flags.NArg() > 0 {
		fmt.Fprintln(d.Stderr, `usage: afz -p "prompt"`)
		return 2
	}

	if err := answer(ctx, *prompt, d); err != nil {
		fmt.Fprintf(d.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
```

| 退出码 | 意思 | 标准输出 | 标准错误 |
| --- | --- | --- | --- |
| 0 | 答完了 | 回答 | 空 |
| 1 | 没答成，或者没答完 | 空，或者半个回答 | `error: ...` |
| 2 | 命令行用错了 | 空 | `usage: afz -p "prompt"` |

`answer` 做的事和 demo 的 `newSession` 一样，只是全换成真的：从三个环境变量读模型的配置（第 2 章的 `ai.OpenAIConfigFromEnv`），取当前目录当工作目录，用 `tools.Coding(cwd)` 配四个工具，`ContextCeiling` 给空字符串，最后调用 `modes.RunPrint(ctx, s, prompt, d.Stdout)`。`d` 是一个 `deps`，`run` 要从外面拿的东西都装在里面：环境变量、当前目录、两个输出、建模型的函数。测试把它们换成假的，所以 `cmd/afz/main_test.go` 不联网就能把三个退出码测完。

其中两个退出码，不联网也能在终端里看到。`go run` 会把程序的退出码一律报成 1，所以先编译再运行：

```
go build -o afz ./cmd/afz
./afz; echo "退出码 $?"
```

```
usage: afz -p "prompt"
退出码 2
```

没给 `-p`，退出码 2。问题里有空格却没加引号，也是 2：`./afz -p hello.sh 会打印什么？` 会被 shell 拆成两个参数，只回答前一半没有意义，代码里那句注释说的就是这件事。接着给上 `-p`，但不设环境变量（你的终端里要是已经设了那三个变量，先 `unset` 掉，不然这一条会真的去请求模型）：

```
./afz -p "hello.sh 会打印什么？"; echo "退出码 $?"
```

```
error: openai: missing environment variables; set them, for example:
  export AFZ_BASE_URL=https://api.openai.com/v1
  export AFZ_API_KEY=sk-...
  export AFZ_MODEL=gpt-4o-mini
退出码 1
```

错误信息把缺的变量和设法都列出来了，这是第 2 章写的。三个都设上，再在你的项目目录里运行编译出来的 `afz -p "..."`，它就会连上真模型：以当前目录为工作目录，从这里往上找 `AGENTS.md`，一直找到根。做完试验，把编译出来的 `afz` 删掉（`rm afz`）。

**连真模型以前，先弄清它能干什么。** 这个入口没有在真实的端点上跑过，上面贴的输出全部来自假模型和不联网的运行。连上真模型以后：

- `bash` 工具以运行 `afz` 的这个用户的权限执行模型写的任何命令，执行前不问你。删文件、强推分支、下载脚本来跑，模型写了就执行。
- `read`、`write`、`edit` 能读写这个用户够得着的任何路径，不限于工作目录（第 4 步的 `resolve`）。
- 工具读到的文件内容、命令的输出，都会作为工具结果发给模型服务。

系统提示词里的规矩拦不住这些。规矩是写给模型的话，不是锁。真正的限制要到第 10 章才加。在那以前，要试就在一台弄坏了也不心疼的机器上，或者在容器里试。

全部改回去以后，跑一遍全部测试：

```
go test -race ./...
```

```
ok  	afz/agent	3.314s
ok  	afz/ai	2.530s
ok  	afz/cmd/afz	3.245s
?   	afz/demo	[no test files]
ok  	afz/harness	3.501s
ok  	afz/modes	3.968s
ok  	afz/replay	4.341s
ok  	afz/schema	4.765s
ok  	afz/tools	6.971s
```

这一章做过的试验大多已经固定成了测试，在 `harness/`、`tools/`、`modes/` 和 `cmd/afz` 各自的 `_test.go` 文件里。

## 旁白

主线走完了。下面三段是路上绕开的东西，跳过去不影响后面的章节。

### 旁白 1：`/var` 还是 `/private/var`

`LoadContextFiles` 靠 `dir == stop` 判断走没走到 `ceiling`，这是在比两个字符串。可同一个目录能有两种写法。macOS 上 `/var` 是一个符号链接（symlink，文件系统里的快捷方式），指向 `/private/var`，而系统的临时目录就在它下面。要是 `cwd` 写成 `/private/var/...`，`ceiling` 写成 `/var/...`，两个字符串永远不相等，循环就会一路走过 `ceiling`，找到根去。所以比较前两边都先过一遍 `harness/context_files.go` 里的 `resolvePath`：

```go
func resolvePath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}
```

`filepath.Abs` 把相对路径变成绝对路径，`filepath.EvalSymlinks` 把路径里的符号链接都换成它们指向的真实位置。测试 `TestLoadContextFilesSymlinkedCeiling` 守着这一点。

### 旁白 2：停不下来的输出

`yes` 这条命令会不停地打印 `y`，直到被杀掉。模型要是跑了这样一条命令，把输出全收进内存，没等到截断，内存先满了。所以 `RunCommand` 不用普通的缓冲区，用的是 `tools/bash.go` 里的 `tailBuffer`。它的 `Write` 方法的后半：

```go
	b.data = append(b.data, p...)
	if extra := len(b.data) - b.limit; extra > 0 {
		b.data = append(b.data[:0], b.data[extra:]...)
	}
	return len(p), nil
```

每来一块输出就接在后面，超过 `limit` 就把最前面多出来的丢掉。`limit` 是 100 KB，上限的两倍，所以不管命令打印了多少，内存里最多留 100 KB。留两倍还有一个好处：缓冲区的开头多半落在某一行的中间，这半截行排不进最后的 50 KB，`TruncateTail` 挑出来的仍然都是整行。

丢掉的行没法再数，所以 `Write` 的前半在每一块输出经过时就数好了换行符。末尾那句 `[Showing lines 1001-3000 of 3000.]` 里的总行数用的是这个数。测试 `TestBashKeepsOnlyTheTailOfEndlessOutput` 跑的就是 `yes`，限时一秒。

### 旁白 3：`afz` 的 Ctrl+C

`cmd/afz/main.go` 的 `main` 开头：

```go
	// Ctrl+C cancels ctx, which aborts the run instead of killing the process mid-tool.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	// After the first Ctrl+C the default handler is back, so a second one ends
	// the process even if a tool ignores the cancellation.
	context.AfterFunc(ctx, stop)
```

`signal.NotifyContext` 交回一个 ctx，Ctrl+C 一按它就被取消。这个 ctx 一路传到 `RunPrint`、`Prompt`、模型请求和 `bash` 的 `runCtx`，所以正在跑的命令整组被杀（第 6 步），运行以 `aborted` 结束，`afz` 打印 `error: Request aborted`，退出码 1，`cmd/afz/main_test.go` 的 `TestRunReportsAbortedRun` 测的就是这一串。`context.AfterFunc(ctx, stop)` 在 ctx 取消后把 Ctrl+C 恢复成系统默认的行为，万一哪个工具不听 ctx 的，第二次 Ctrl+C 还能直接结束进程。

## 对照 pi

我们照的是 pi 的 `packages/coding-agent`：系统提示词在 [`core/system-prompt.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts)，说明文件在 [`core/resource-loader.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/resource-loader.ts)，工具在 `core/tools/`，会话的组装在 [`core/sdk.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/sdk.ts)，一次性输出在 [`modes/print-mode.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/print-mode.ts)。下面每一条都对着 `v1.7.0` 的源码。

**提示词是带名字的小节，内置八种，没有日期。** pi 的 [`buildSystemPromptSections`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L128) 交回的不是一个字符串，是[按名字存的一组小节](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L56)。顺序是 [`preamble`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L155)、[`tools`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L160)、[`rules`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L161)、[`docs`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L162)、[`addendum`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L171)、[`project_context`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L172)、[`skills`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L180)、[`cwd`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L182)，除了 `preamble`，每一节[套一对同名的标签](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L189)。调用方还能[在 `cwd` 后面追加自己的小节](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L183-L185)；用户换掉开头那句话时，[`tools`、`rules`、`docs` 三节不生成](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L152)。我们的五段是内置八节里的五节，顺序相同；另外三节是 pi 自己的文档在哪、用户追加的提示词、技能（第 13 章）。[生成这些小节的代码](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L151-L185)里没有当前日期。pi 选择带名字的小节，理由在[类型的注释](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L52)里：标签和小节同名，提示词中途有变动时，模型能把更新对上原来的那一节；这些小节也原样记进对话里的系统消息。我们的提示词在一个会话里不变，拼成一个字符串就够了。

**规矩跟着工具走，pi 做得更彻底。** pi 的每个工具自己带着一行简介和几条规矩，比如 `read` 带的就是 [`Use read to examine files instead of cat or sed.`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/read.ts#L22)。[`buildRules`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L88) 把在场的工具的规矩[按工具的顺序收到一起](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L118)，最后[总是加上回答简洁、写清路径那两条](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L122)。`<tools>` 里每行用的是[工具的一行简介](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L159)，不是完整的说明。我们的 `ruleLines` 把规矩写在一个函数里，四个工具够用。

**每个目录认五个文件名，先读全局的那一份。** [`loadContextFileFromDir`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/resource-loader.ts#L214) 在一个目录里[依次试五个名字](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/resource-loader.ts#L215)：`AGENTS.override.md`、`AGENTS.md`、`AGENTS.MD`、`CLAUDE.md`、`CLAUDE.MD`，取第一个存在的。[`loadProjectContextFiles`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/resource-loader.ts#L262) [先读全局目录里的那一份](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/resource-loader.ts#L272)（[默认是 `~/.pi/agent`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/config.ts#L634)），再从工作目录[一直往上走到根](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/resource-loader.ts#L296)，每找到一份就[插到最前面](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/resource-loader.ts#L292)，所以也是外层在前。它没有 `ceiling`。pi 的文档说，全局那一份是[对所有工作目录都生效的用户说明](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/configuration.md#L18)，一份说明文件[对它所在的目录和下面的所有目录生效](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/configuration.md#L43)。碰到读不了的文件，pi [打印一条警告，接着试下一个名字](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/resource-loader.ts#L228)；我们选择报错停下。

**`edit` 一次收一组替换，精确匹配不上再宽松地匹配一次。** pi 的 `edit` 的参数是 `path` 和[一个 `edits` 数组](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/edit.ts#L32)，每项一对 `oldText`、`newText`，每一项都[对着原文件匹配，不是对着上一项改完的结果](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/edit-diff.ts#L337)。[`fuzzyFindText`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/edit-diff.ts#L250) 先精确地找，找不到就把两边都[归一化](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/edit-diff.ts#L77)再找一次：去掉行尾的空白，弯引号换成直引号，各种横线换成 `-`，特殊空格换成普通空格。pi 用 [`split` 统计互不重叠的匹配](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/edit-diff.ts#L290)，数到多处就[报错并给出次数](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/edit-diff.ts#L310)。例如把 `banana` 里的 `ana` 换成 `X`，pi 数到一处，结果是 `bXna`。本章的工具也检查重叠的起点，因此会拒绝这次编辑，文件仍是 `banana`。pi 选择加这一层宽松匹配，[更新记录里有一条](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/CHANGELOG.md#L3695)讲到它的用处：把 Unicode 的兼容写法也归一以后，误报的「找不到 oldText」少了，举的例子是中日韩文字和全角字符。我们只做精确匹配，一次一处。

**同一个文件的修改排队。** pi 的 `edit` 和 `write` 都把读写包在 [`withFileMutationQueue`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/file-mutation-queue.ts#L32) 里（[`edit.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/edit.ts#L158)、[`write.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/write.ts#L66)），同一个文件的修改一个接一个，不同的文件照样并行。它认文件用的是 [`realpath`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/file-mutation-queue.ts#L19)，符号链接和它指向的文件算同一个；我们只把路径理干净，这两个算两个文件。

**两个截断上限相同，留哪一头的理由也相同。** pi 的上限是 [`DEFAULT_MAX_LINES = 2000`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/truncate.ts#L11) 和 [`DEFAULT_MAX_BYTES = 50 * 1024`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/truncate.ts#L12)。两个函数的注释各写了一句：[`truncateHead` 适合读文件，要看的是开头](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/truncate.ts#L77)；[`truncateTail` 适合 bash 的输出，要看的是结尾的报错和最后的结果](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/truncate.ts#L168)。有一处不同：第一行自己就超过上限时，pi 的 `truncateHead` [交回空内容](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/truncate.ts#L107)，`read` 换成[一句话，教模型用 `sed` 和 `head` 去读那一行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/read.ts#L321)；我们交回这一行的前 50 KB。

**`bash` 把完整输出另存到临时文件。** 输出被截断时，pi 把完整的输出写进一个临时文件，并在末尾的说明里[写上 `Full output:` 和文件路径](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/bash.ts#L381)，[其余部分和我们的说明一样](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/bash.ts#L388)。模型想看被截掉的部分，可以去读那个文件。我们不存文件，截掉的就没有了。

**喊停杀的也是整个进程组，等管道的办法不一样。** pi 起 shell 时[带着 `detached`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/bash.ts#L132)（Windows 除外），让 shell 自己另立一组；喊停和超时都调用 [`killProcessTree`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/utils/shell.ts#L269)，里面是 [`process.kill(-pid, "SIGKILL")`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/utils/shell.ts#L298)，负号的意思和我们的一样。macOS 上它还先[给整组发一个 `SIGSTOP`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/utils/shell.ts#L291)，为的是减少 shell 抢在自己被杀以前再起一条命令的情况；这一步我们没有做。等后台进程攥着的管道，pi 不用固定的期限：[`waitForChildProcess`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/utils/child-process.ts#L49) 在 shell 退出后等管道安静下来，[每来一块输出就重新计时](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/utils/child-process.ts#L88)，[一次 100 毫秒](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/utils/child-process.ts#L16)。注释说了为什么不用固定期限：[期限过后还在写的输出会被悄悄丢掉](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/utils/child-process.ts#L41)。我们用的是 `os/exec` 现成的 `WaitDelay`，固定一秒。

**命令失败是一条出错的工具结果，文字也相同。** 退出码非零时，pi 交回[标着 `isError` 的结果](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/bash.ts#L452)，文字是输出加一行 [`Command exited with code`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/bash.ts#L449) 和退出码。超时是 [`Command timed out after`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/bash.ts#L417)，中断是 [`Command aborted`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/bash.ts#L413)，没有输出是 [`(no output)`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/bash.ts#L371)。这几句话我们照搬了。

**两路输出，pi 用的是两条管道。** pi 起 shell 时给 stdout 和 stderr [各开一条管道](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/bash.ts#L134)，两边来的数据块[交给同一个函数](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/bash.ts#L166)，按到达的先后接在一起。这就是第 5 步说的另一种做法：两路输出混在一条流里，可同一时刻两边都有数据时，谁排在前面不一定是写出来的先后。我们让 `os/exec` 只建一条管道，顺序就是写出来的顺序。

**默认工具也是这四个。** pi 的 [`DEFAULT_TOOL_NAMES`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/settings-manager.ts#L87) 是 `read`、`bash`、`edit`、`write`，顺序也一样。没有专门用来搜索和列目录的工具时，pi 在规矩里加一条，[让模型用 bash 做这些事](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L114)。

**`createAgentSession` 接的东西多得多。** pi 的 [`createAgentSession`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/sdk.ts#L191) 除了建 [`Agent`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/sdk.ts#L403) 和 [`AgentSession`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/sdk.ts#L455)，还要备好[设置](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/sdk.ts#L200)、[会话的存储](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/sdk.ts#L201)和[资源加载器](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/sdk.ts#L204)，说明文件就是资源加载器读的。它建 `Agent` 时[系统提示词是空的](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/sdk.ts#L405)，提示词到每次运行开始时才生成，[序章](../00-map/)的第 5 步讲过。我们在创建会话时就拼好，一个会话用到底。

**print 模式：出错、被中断、被截断，退出码都是 1。** pi 的 [`runPrintMode`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/print-mode.ts#L34) 等 `prompt` 结束后看[最后一条消息](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/print-mode.ts#L147)。结束原因是 `error` 或 `aborted`，[错误信息写到标准错误，退出码 1](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/print-mode.ts#L151)；否则[把文字写到标准输出](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/print-mode.ts#L155)；结束原因是 `length` 时文字照写，再[往标准错误写一句回答被截断了，退出码 1](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/print-mode.ts#L160)。我们的 `RunPrint` 是同一个流程。命令行上，`-p` 后面紧跟的那个参数[被当成问题](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/cli/args.ts#L221)。

**pi 的工具也不拦。** pi 的文档开头就写明，它[以启动它的那个账户的权限读、改、执行文件，而且不是每次工具调用前都征求同意](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/security.md#L3)；工作目录只决定从哪儿找资源、工具默认在哪儿干活，[拦不住命令去碰别的路径](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/security.md#L19)。它给的办法是[把 pi 整个放进容器、虚拟机或沙箱](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/security.md#L16)。

## 你现在手里有什么

回到开头的三个问题。它怎么知道 hello.sh 在哪、自己能做什么、项目有什么规矩？因为 harness 把这三样写进了系统提示词，每次请求都带着：`<cwd>`、`<tools>` 和 `<rules>`、`<project_context>`。

具体到代码，你手里有：

- `harness.LoadContextFiles(cwd, ceiling)`：从工作目录往上找 `AGENTS.md`，外层在前。
- `harness.BuildSystemPrompt(...)`：五段，从通用到具体；规矩只提在场的工具。
- `tools.Coding(root)`：`read`、`bash`、`edit`、`write` 四个工具。失败都是一条 `IsError` 为真的工具结果，文字说明错在哪、下一步怎么办。
- `edit` 只在原文恰好出现一次时才改。
- 两个上限，2000 行和 50 KB。文件留开头，命令输出留结尾，截过的结果末尾有一行说明。
- `tools.RunCommand`：用 `bash -c` 起子进程，两路输出合成一条流，喊停和超时杀掉整个进程组，bash 退出后最多再等一秒的输出。
- `harness.CreateAgentSession(...)`：把上面这些和第 5 章的 `Agent` 接在一起，交回每种界面都用的 `*AgentSession`。
- `modes.RunPrint` 和 `afz -p "..."`：只打印最后的回答；退出码 0 是答完了，1 是没答成或没答完，2 是命令行用错了。
- 一条还没解决的边界：`bash` 以你的权限执行任何命令，文件工具能读写任何路径。第 10 章处理它。

第 7 章给同一个 `AgentSession` 再做两种界面：一个能来回对话、运行中可以插话和喊停的交互式终端，和一条给别的程序读的 JSON 事件流。

## 这一章的文件

```changes
A cmd/afz/main.go
A cmd/afz/main_test.go
M demo/main.go
A harness/agent_session.go
A harness/agent_session_test.go
A harness/context_files.go
A harness/context_files_test.go
A harness/system_prompt.go
A harness/system_prompt_test.go
A modes/print.go
A modes/print_test.go
A tools/bash.go
A tools/bash_test.go
A tools/coding.go
A tools/edit.go
A tools/edit_test.go
A tools/file_lock.go
M tools/read.go
M tools/read_test.go
A tools/truncate.go
A tools/truncate_test.go
A tools/write.go
A tools/write_test.go
```

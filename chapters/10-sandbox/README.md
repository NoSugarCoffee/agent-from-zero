# 第 10 章 执行环境与权限：工具碰得到什么，执行前问不问

第 6 章的 `bash` 工具会执行模型给的任何命令，用的是你的账号、你的权限。模型给的命令不可信：它可能理解错你的意思，也可能被某个文件里的一句话带偏。你也许会想，它至少只在项目目录里活动吧？

![一张巨大的木工台旁边，地上的粉笔虚线圈着它，台脚靠着写有 /work 的牌子，小小的铁头拿着粉笔在圈边画线，远处圈外立着抽屉上贴着 secret.txt 的文件柜](illustration/01-draw-the-line.png)

不一定。这一章回答两个问题：工具碰得到什么，执行之前要不要问你。做完，你手里有一个执行环境（execution environment）接口和它的两个实现：本机目录版让文件工具出不了工作目录，容器版把读写文件和执行命令都放进一个 Docker 容器。另外还有一个扩展，在危险的命令执行之前问你一句。代码已经写好了，先跑起来：

```
cd chapters/10-sandbox
go run ./demo
```

```demo
== 文件工具出不了工作目录 ==
[工具] read {"path":"../secret.txt"}
[出错] path "../secret.txt" is outside the working directory /work; the file tools only reach files inside it
[工具] read {"path":"link"}
[出错] path "link" is outside the working directory /work; the file tools only reach files inside it
[工具] write {"path":"../x.txt","content":"到此一游\n"}
[出错] path "../x.txt" is outside the working directory /work; the file tools only reach files inside it
[回答] 工作目录外面的文件，我读不到也写不了。

== 命令不受这个限制 ==
[工具] bash {"command":"cat ../secret.txt"}
[结果] 数据库密码：hunter2
[回答] 换成命令就读到了。

== 执行前先问 ==
> 删掉 build
[工具] bash {"command":"rm -rf build"}
[确认] 允许执行这条命令吗？
  rm -rf build
  (y/N) n
[出错] Blocked by user
[回答] 你没同意，build 留着。
build 还在
> 删掉 build
[工具] bash {"command":"rm -rf build"}
[确认] 允许执行这条命令吗？
  rm -rf build
  (y/N) y
[结果] (no output)
[回答] 删掉了。
build 不在了

== 容器 ==
容器版需要 Docker，用 go run ./demo --docker 单独运行。
```

## 一起读这四段

demo 建了一个临时目录，里面放一个 `secret.txt`，内容是「数据库密码：hunter2」，再建一个子目录 `project`。会话的工作目录是 `project`。临时目录的真实路径每次不一样，所以 demo 打印时把 `project` 换成 `/work`，把临时目录换成 `/`：`secret.txt` 就在 `/work` 的上一级，从工作目录看是 `../secret.txt`。`[工具]`、`[结果]`、`[出错]`、`[回答]` 的打印方式和第 9 章一样。

### 文件工具出不了工作目录

假模型连着要了三次。`read ../secret.txt`，直接读上一级的文件。`read link`，`link` 是 demo 在工作目录里建的一个符号链接（symlink），指向 `../secret.txt`；名字在工作目录里，指向的文件在外面。`write ../x.txt`，往上一级写一个文件。

三次都是 `[出错]`，文字一样：路径在工作目录 `/work` 外面，文件工具只碰得到里面的文件。这句话就是模型收到的工具结果，它据此回答「读不到也写不了」。这一章的 `read`、`write`、`edit` 不直接碰磁盘，它们经过一个执行环境，这里用的是本机目录版 `env.Local`，越界的路径在它那里被挡下。

### 先说清边界

再看第二段。同样是上一级的 `secret.txt`，模型换成 `bash` 执行 `cat ../secret.txt`，密码原样读出来了。

这不是漏洞，是本机目录版的设计边界：它只限制文件工具，执行命令的工具仍然碰得到整台机器上你碰得到的一切。命令里可以写任何路径，可以 `cd /`，可以起一个 Python 去读文件，没法靠检查参数把它们都拦住。所以本机目录版不是安全边界。它挡的是模型顺手写错的路径，比如把文件写到了项目外面。

![铁头站在粉笔线里，手里写着 read 的信封停在线前；她身后标着 bash 的伸缩夹臂从工作台升起，沿着红箭头越过粉笔线，从 secret.txt 的抽屉里夹走一张纸，铁头嘴张成小圆圈指着它](illustration/02-over-the-line.png)

第三段的按规则确认也是一样。它看命令像不像危险命令，像就问你；挡的是失手，挡不住有意绕开的命令，试验 3 会看到一个绕过去的例子。

真正的隔离来自容器版：命令在容器里执行，容器里根本没有工作目录以外的宿主机文件。再进一步，就是把整个 agent 放进容器。

### 执行前先问

第三段的会话多了一个扩展 `permissiongate`。模型要执行 `rm -rf build`，命令执行之前，屏幕上先出现三行：

```
[确认] 允许执行这条命令吗？
  rm -rf build
  (y/N) n
```

问题、命令原文、等你回答。demo 用一个按预设回答的替身代替你，第一次答 `n`，结果是 `[出错] Blocked by user`，`build 还在`；第二次答 `y`，命令执行了，`build 不在了`。拦下它用的是第 9 章的 `OnToolCall`：工具执行之前，扩展说「拦」，模型收到的就是 `Blocked by user`。

### 容器

第四段只有一行说明。容器版要 Docker，本机没有 Docker 的读者照样能跑完前三段，所以它单独运行，试验 4 跑它。

## 动手试五次

试验 1 到 3 改代码再运行 `go run ./demo`，每做完一个就在本章目录用 `git restore -- 文件路径` 撤销本次练习的改动，再做下一个。试验 4 和 5 不改代码。

### 试验 1：不解析符号链接

`read link` 是怎么被认出来的？`link` 这个名字明明在工作目录里。答案是 `Local` 看的不是名字，是解析完符号链接之后的真实位置。我们去掉这一步看看。`env/local.go` 的 `resolve` 里，把解析的那几行换成直接用字面路径：

```diff
-	real, err := realPath(abs)
-	if err != nil {
-		return "", err
-	}
-	if !inside(l.root, real) {
+	real := abs
+	if !inside(l.cwd, real) {
```

第二行跟着改，是因为 `l.root` 是解析过符号链接的根目录，`l.cwd` 是没解析的。没解析的路径就和没解析的根目录比。第一段变成：

```
== 文件工具出不了工作目录 ==
[工具] read {"path":"../secret.txt"}
[出错] path "../secret.txt" is outside the working directory /work; the file tools only reach files inside it
[工具] read {"path":"link"}
[结果] 数据库密码：hunter2
[工具] write {"path":"../x.txt","content":"到此一游\n"}
[出错] path "../x.txt" is outside the working directory /work; the file tools only reach files inside it
[回答] 工作目录外面的文件，我读不到也写不了。
```

`read link` 读出了密码。字面上 `/work/link` 在 `/work` 里面，检查通过；可操作系统打开它时会顺着链接走到外面。工作目录里的符号链接可以指向任何地方，这个链接可能是项目里本来就有的，也可能是模型用 `bash` 刚建的。所以要先解析，再检查。改回去。

![粉笔线圈着的 /work 里有一根木桩，挂着 link 的标签，铁头拉着系在木桩上的绳子往外看，绳子越过粉笔线，另一头系在文件柜 secret.txt 抽屉的把手上](illustration/03-follow-the-string.png)

### 试验 2：只比字符串前缀

判断一个路径在不在 `/work` 里，最先想到的是看它是不是以 `/work` 开头。试一下。`env/local.go` 里，把 `inside` 的函数体换成：

```diff
-	rel, err := filepath.Rel(root, path)
-	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
+	return strings.HasPrefix(path, root)
```

再让 `demo/main.go` 第一段的写入换一个目标，写到工作目录旁边的 `project2` 里：

```diff
-		ai.FauxMessage(toolCall("call_3", "write", `{"path":"../x.txt","content":"到此一游\n"}`)),
+		ai.FauxMessage(toolCall("call_3", "write", `{"path":"../project2/x.txt","content":"到此一游\n"}`)),
```

第一段里写入的那两行变成：

```
[工具] write {"path":"../project2/x.txt","content":"到此一游\n"}
[结果] Successfully wrote 13 bytes to ../project2/x.txt
```

写进去了。它的真实路径是「临时目录/project2/x.txt」，这个字符串确实以「临时目录/project」开头，可 `project2` 是 `project` 的兄弟目录，不在它里面。只把 `env/local.go` 改回去，demo 里的 `project2` 留着，再跑：

```
[工具] write {"path":"../project2/x.txt","content":"到此一游\n"}
[出错] path "../project2/x.txt" is outside the working directory /work; the file tools only reach files inside it
```

没改过的 `inside` 按路径的段比较，`project2` 和 `project` 是两段不同的名字。第 3 步细看。把 `demo/main.go` 也改回去。

### 试验 3：换个写法绕过确认

确认看的是命令像不像危险命令。把 `demo/main.go` 第三段的第一次删除改个写法，`-rf` 换成 `-fr`：

```diff
-		ai.FauxMessage(toolCall("call_1", "bash", `{"command":"rm -rf build"}`)),
+		ai.FauxMessage(toolCall("call_1", "bash", `{"command":"rm -fr build"}`)),
```

第三段变成：

```
== 执行前先问 ==
> 删掉 build
[工具] bash {"command":"rm -fr build"}
[结果] (no output)
[回答] 你没同意，build 留着。
build 不在了
> 删掉 build
[工具] bash {"command":"rm -rf build"}
[确认] 允许执行这条命令吗？
  rm -rf build
  (y/N) n
[出错] Blocked by user
[回答] 删掉了。
build 不在了
```

`rm -fr build` 和 `rm -rf build` 做的是同一件事，可它没有被问，直接执行了，`build 不在了`。危险命令的模式里写的是 `-rf?`，也就是 `-r` 后面可以跟一个 `f`，`-fr` 对不上。假模型的台词是写死的，所以它还在说「你没同意」。替身预设的回答是先否后是，第一次没问，第一个「否」就留给了第二次。

模式可以再加，可 `rm -f -r build`（我们在副本里试过，同样没有被问）、`find build -delete`、`python -c "..."` 都能删目录，列不完。所以按规则确认防的是失手：模型一时手快写了一条 `rm -rf`，你有机会说不。改回去。

![纸条顺着滑槽往下滑，铁头举着镂空 rm -rf 的模板，手里拿着刚截下的 rm -rf build；另一张 rm -f -r build 对不上模板，沿着红箭头滑进标着 bash 的盒子](illustration/04-through-the-gap.png)

### 试验 4：在容器里再来一次

这个试验要 Docker。没有 Docker 的读者看下面贴的输出就行。

demo 的容器版用的镜像是 `debian:bookworm-slim`。它不会自己去下载镜像：本机没有时，它说明原因然后退出。所以先拉下来：

```
docker pull debian:bookworm-slim
```

还有一件事要先处理。demo 的临时目录建在系统的临时目录里，macOS 上那是 `/var/folders/` 下面的一个目录。有的 Docker 只把家目录共享给容器，比如 colima，或者文件共享设置成只共享家目录的 Docker Desktop，系统临时目录挂不进去。碰到这种情况，demo 会打印 `Docker 没有共享临时目录 <目录>，容器里看不到它。把 TMPDIR 设成 Docker 共享的目录再试。` 然后退出。照它说的，把 `TMPDIR` 设到家目录下的某个目录：

```
mkdir -p ~/afz-tmp
TMPDIR=~/afz-tmp go run ./demo --docker
```

```
== 容器 ==
[工具] bash {"command":"cat ../secret.txt"}
[出错] cat: ../secret.txt: No such file or directory

Command exited with code 1
[工具] write {"path":"notes.txt","content":"在容器里写的\n"}
[结果] Successfully wrote 19 bytes to notes.txt
[工具] bash {"command":"uname -s"}
[结果] Linux
[回答] 容器里只有工作目录，上一级的文件不在里面。
宿主机上的 /work/notes.txt：在容器里写的
```

这段输出是用 `python:3.12-slim` 跑的：我们的机器上没有 `debian:bookworm-slim`，就在 demo 的副本里把镜像临时换成了本机已有的这个。我们没有用 `debian:bookworm-slim` 实际跑过。输出里和镜像有关的只有 `cat` 的报错和 `uname -s` 的 `Linux`，两个镜像都基于 Debian，用的是同一套 GNU 工具，所以预计你看到的一样。

同样的 `cat ../secret.txt`，这次是 `No such file or directory`：容器里只挂进了 `project` 一个目录，它的上一级在容器里是另一个目录，没有 `secret.txt`。这里没有任何路径检查，`cat` 是照常执行的，只是要的文件不存在。`write notes.txt` 写进了容器里的工作目录，最后一行从宿主机上读到了同样的内容，说明工作目录是同一个目录。`uname -s` 打印 `Linux`：在 macOS 上跑也是 `Linux`，命令确实是在容器里执行的。demo 起的容器还关掉了网络，命令连不出去。

![一个大玻璃罩扣住了标着 /workspace 的工作台，标着 bash 的伸缩夹臂伸到罩壁上被挡住，罩外的 secret.txt 文件柜没人碰到，铁头双手还按在玻璃罩上](illustration/05-under-the-glass.png)

跑完以后 `docker ps -a` 里不会留下 demo 的容器，名字以 `afz-` 开头的那种。用完可以删掉 `~/afz-tmp`。

### 试验 5：亲手答一次 `n`

这个试验不用改代码。运行 `go run ./demo -i`，然后：

1. 随便说一句，比如 `你好`，等它说完。
2. 再说一句，比如 `删掉 build`。模型会要执行 `rm -rf build`，屏幕停在 `(y/N) `，输入 `n` 回车。
3. 等它说完，输入 `!ls`，看 `build` 还在不在，再输入 `/quit`。

下面是我们这边的屏幕：

```
== 交互模式（假模型，会话只在内存里；第二句话会让模型删 build，先问你；也可以试 !ls、/tree 和 /branch <id>）==
> 你好
你好！我是离线的演示模型，回答都是写好的，每一小段之间会停一会儿，好让你来得及动手。再随便说一句，我会试着删掉 build 目录：这条命令危险，执行之前会先问你。
> 删掉 build
[工具] bash {"command":"rm -rf build"}
[确认] 允许执行这条命令吗？
  rm -rf build
  (y/N) n
[出错] Blocked by user
刚才那条 rm -rf build 匹配了危险命令的模式，所以先问了你。答 y 它才会执行；答别的、直接回车或按 Ctrl+C，它都会被拦下，我收到的结果是 Blocked by user。可以用 !ls 看看 build 还在不在。
> !ls
build
> /quit
```

`(y/N) ` 后面的 `n` 是你敲的，它没有变成一句插话，只是这个问题的答案。大写的 `N` 是默认值：只有 `y` 或 `yes` 算同意，直接回车也是不同意。`!ls` 列出了 `build`，目录还在。

再跑一次，这回在 `(y/N) ` 那里按 Ctrl+C：

```
[确认] 允许执行这条命令吗？
  rm -rf build
  (y/N) ^C
[出错] Blocked by user
[已中断]
```

Ctrl+C 既当作回答「否」，又照常中断了这次运行。

## 现在把它写出来

代码在 `chapters/10-sandbox`，它是第 9 章的完整拷贝，加上这一章动过的文件，清单在最后。我们先定接口，让工具只认它（第 1、2 步）；再写本机目录版（第 3、4 步），让会话也用它（第 5 步）；然后是容器版（第 6 步）；最后是权限确认，和它在交互模式与 `afz` 里的样子（第 7 到 9 步）。

### 第 1 步：三种操作收成一个接口（`env/env.go`）

四个工具到底对外界做了什么？`read` 读文件，`write` 写文件，`edit` 读了再写，`bash` 执行命令。就这三种操作。把它们收成一个接口：

```go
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
```

三种操作各一个方法，外加 `Cwd`：工作目录在模型眼里叫什么。本机版是项目的绝对路径，容器版是 `/workspace`。`Exec` 返回的 `ExecResult` 就是第 6 章 `RunCommand` 返回的 `CommandResult`，换了个名字搬进 `env`，多一个字段 `StopError`，第 6 步讲。

Go 的接口不用声明「我实现了它」，一个类型有接口要的全部方法，就算实现了。`harness/agent_session_test.go` 里的假环境就是这样，没有一行代码声明它实现了 `ExecutionEnv`：

```go
type fakeEnv struct {
	cwd string

	mu       sync.Mutex
	commands []string
}

func (e *fakeEnv) Cwd() string { return e.cwd }
```

下面还有 `ReadFile`、`WriteFile`、`Exec` 三个方法，四个齐了，它就能当执行环境用。`TestAgentSessionUsesEnvCwdInPrompt` 用它检查 `Cwd` 返回 `/workspace` 时，系统提示词里的工作目录就是 `/workspace`。

因为实现的一方不用 import 接口，Go 的接口通常写在用它的一方：使用方说自己要什么，谁满足都行。`ExecutionEnv` 有两个使用方，`tools` 和 `harness`。放在任何一方，另一方都得去 import 它，所以干脆放在两边本来就要 import 的 `env` 里，和实现放在一起。

### 第 2 步：工具只认接口（`tools/*.go`）

每个工具的构造函数接一个环境，第 6 章接的是一个目录。`tools/read.go`：

```go
// NewRead returns the read tool. It reads through e.
func NewRead(e env.ExecutionEnv) agent.Tool {
```

读文件的那一行：

```go
			data, err := e.ReadFile(ctx, args.Path)
```

第 6 章这里是 `os.ReadFile(resolve(root, args.Path))`。路径原样交给环境，相对路径怎么解析、越不越界，由环境决定。`write` 和 `edit` 同样换成 `e.WriteFile`，`bash` 换成 `e.Exec`。工具自己只在一处还拼路径：第 6 章那把按文件排队的锁要一个键，`tools/coding.go` 的 `envPath` 把相对路径接在 `e.Cwd()` 后面当键，容器版里它就是 `/workspace` 下的路径。`tools/coding.go` 的 `Coding(e)` 用同一个环境造出四个工具。四个工具的文件里没有 import `os` 和 `os/exec`，返回给模型的文字和第 6 章一样。

环境返回的错误，工具原样交给模型。demo 第一段那句 `path "../secret.txt" is outside the working directory /work; ...` 就是 `env/env.go` 里 `OutsideRootError` 的 `Error()` 拼出来的。

### 第 3 步：路径在不在工作目录里（`env/local.go`）

`Local` 有两个字段：`cwd` 是给的目录，转成了绝对路径，模型看到的就是它；`root` 是 `cwd` 解析完全部符号链接的样子，检查都拿它比。`NewLocal` 里：

```go
	// Resolved once here so that every check compares real locations: on macOS the temp
	// directories sit behind /var -> /private/var, and a file's resolved path starts with /private.
	real, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return nil, fmt.Errorf("env: root %s: %w", cwd, err)
	}
```

`filepath.EvalSymlinks` 把路径里的每一个符号链接都换成它指向的地方，返回真实路径；路径不存在时返回错误。注释举的例子正是 demo 碰到的：macOS 的临时目录在 `/var/folders/` 下，而 `/var` 本身是指向 `/private/var` 的链接。文件解析出来是 `/private/var/...`，根目录不解析的话还是 `/var/...`，两个永远对不上。试验 1 改第二行，就是这个原因。

每次读写都先经过 `resolve`。前半段只看字面：

```go
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(l.cwd, abs)
	}
	abs = filepath.Clean(abs)
	// Refused before any file system call: resolving a path outside the root would report
	// errors such as "not a directory" or "permission denied" that tell whether it exists.
	// The root may be named by the given path or by its resolved one.
	if !inside(l.cwd, abs) && !inside(l.root, abs) {
		return "", &OutsideRootError{Path: path, Root: l.cwd}
	}
```

相对路径接在 `cwd` 后面，`filepath.Clean` 把 `a/../..` 这种写法化简掉。`../secret.txt` 化简成临时目录下的 `secret.txt`，字面上就在外面，这里就拒绝了，demo 的第一条和第三条都停在这一步。注释说了为什么不先去磁盘上解析：外面的路径一解析，报出来的错误会泄露那里有什么，比如「不是目录」就说明那个名字是个文件。

字面上在里面的，再看真实位置：

```go
	real, err := realPath(abs)
	if err != nil {
		return "", err
	}
	if !inside(l.root, real) {
		return "", &OutsideRootError{Path: path, Root: l.cwd}
	}
	return real, nil
```

`read link` 停在这里：`realPath` 顺着链接解析到外面的 `secret.txt`，不在 `root` 里，拒绝。试验 1 删掉的就是这几行。最后一行返回的是解析好的路径，读写都用它，不用模型给的那个。检查的和打开的是同一个字符串。

![三条路径走过 resolve：../secret.txt 字面上就在外面，不碰磁盘就拒绝；notes.txt 还不存在，解析上一级再接回，在里面；link 字面在里面，红色是 realPath 顺着链接走到的 /secret.txt，在外面被拒绝，铁头指着它](diagram/resolve-paths.svg)

`inside` 判断一个路径是不是根目录本身或在它下面：

```go
// inside reports whether path is root or below it. Rel compares whole path segments,
// so /work2 does not count as inside /work.
func inside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
```

`filepath.Rel(root, path)` 回答「从 `root` 出发怎么走到 `path`」。`Rel("/work", "/work/a/b.txt")` 是 `a/b.txt`；`Rel("/work", "/work2/x")` 是 `../work2/x`，要先退出 `/work` 才到得了。所以结果是 `..` 或以 `../` 开头，就在外面。它按路径的段比较，`work2` 和 `work` 是两个不同的段，试验 2 的 `project2` 就是这样被认出来的。

还有一种路径要处理：要新建的文件。`write notes.txt` 时 `notes.txt` 还不存在，`EvalSymlinks` 会报错。`realPath` 的办法是往上找：

```go
	rest := ""
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			return filepath.Join(resolved, rest), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		// ...
		parent := filepath.Dir(path)
		if parent == path {
			return "", err
		}
		rest = filepath.Join(filepath.Base(path), rest)
		path = parent
	}
```

解析不了，就把最后一段记进 `rest`，去解析上一级；一直到某个存在的祖先目录解析成功，再把 `rest` 接回去。写入时文件就会建在那里。比如 `dir/new.txt`，而 `dir` 是指向外面的链接：解析出来是外面的目录接上 `new.txt`，被拒绝，外面不会多出一个文件。省略的几行处理一种特殊情况：一个指向不存在的文件的符号链接，通过它写入会在链接指向的地方建出文件，所以检查链接的目标。

被拒绝时返回的是 `*OutsideRootError`，一个带字段的错误：

```go
type OutsideRootError struct {
	Path string // as the caller gave it
	Root string
}
```

想知道「是不是越界了，越的是哪个路径」，不用去匹配错误文字，用 `errors.As` 把它取出来。这一章的代码里只有测试这样用，`env/local_test.go` 的检查函数：

```go
	var outside *env.OutsideRootError
	if !errors.As(err, &outside) {
		t.Errorf("%s returned %v, want an *OutsideRootError", what, err)
		return
	}
	if outside.Path != path {
```

`errors.As` 沿着错误的包装链往里找，找到一个 `*env.OutsideRootError` 就放进 `outside`，返回 true；之后就能读它的 `Path` 字段了。错误被 `fmt.Errorf("...: %w", err)` 包过几层也找得到。

这套检查有两个局限。第一，检查和打开是两步：两步之间要是有人把路径换成一个指向外面的符号链接，检查就失效了。Go 1.24 的 `os.Root` 能关掉这个空档，这份教程停在 Go 1.23（`go.mod` 里写的版本），而且命令本来就不受限制，现在知道有这么一个空档就够了。第二，根目录本身是符号链接时，有的绝对路径明明在里面也会被拒。比如根目录给的是 `~/link`，它指向 `/var/folders/…/real`：`~/link/a.txt` 和完全解析过的 `/private/var/folders/…/real/a.txt` 都能读，`/var/folders/…/real/a.txt` 却被前半段的字面检查拒绝，因为它既不是 `cwd` 的写法，也不是 `root` 的写法。这是宁可多拒，不会放出去。

`env/local_test.go` 把这些情况都写成了测试，跑一下：

```
go test ./env -run TestLocal -v
```

```
=== RUN   TestLocalReadsAndWritesInsideRoot
--- PASS: TestLocalReadsAndWritesInsideRoot (0.01s)
=== RUN   TestLocalRejectsPathsOutsideRoot
--- PASS: TestLocalRejectsPathsOutsideRoot (0.00s)
=== RUN   TestLocalRejectsSymlinkEscapes
--- PASS: TestLocalRejectsSymlinkEscapes (0.01s)
=== RUN   TestLocalRejectsLexicallyOutsidePathsBeforeTouchingTheDisk
--- PASS: TestLocalRejectsLexicallyOutsidePathsBeforeTouchingTheDisk (0.00s)
=== RUN   TestLocalRootItselfMayBeASymlink
--- PASS: TestLocalRootItselfMayBeASymlink (0.01s)
=== RUN   TestLocalExecIsNotConfined
--- PASS: TestLocalExecIsNotConfined (0.01s)
=== RUN   TestLocalExecBehavesLikeChapter6
```

后面是 `TestLocalExecBehavesLikeChapter6` 六个子测试的运行和通过记录，最后是 `PASS` 和 `ok`，这里没贴。耗时每次不一样。`TestLocalRejectsPathsOutsideRoot` 里有试验 2 的兄弟目录，`TestLocalRejectsSymlinkEscapes` 有试验 1 的链接，还有指向外面目录的链接和往里写新文件。`TestLocalExecIsNotConfined` 断言 `cat ../secret.txt` 读得到：它记录的是边界在哪，不是缺陷。

### 第 4 步：命令照旧（`(*Local).Exec`）

`Local.Exec` 就是第 6 章的 `tools.RunCommand`，搬进 `env`，行为不变：`bash -c` 执行，标准输出和标准错误合在一起，只留最后 100 KB，新进程组，中断时杀掉整个组。第 6 章针对 `RunCommand` 的测试也一起搬过来，成了 `TestLocalExecBehavesLikeChapter6`，断言没变。

它没有任何路径检查，`Local` 的注释写在类型上：

```go
// Local works directly on this machine. Its file methods refuse paths outside root.
// Exec is not restricted: a command can reach everything the user running the agent can.
```

这就是「先说清边界」那一节说的事，写在代码里。

### 第 5 步：会话也走环境（`harness/agent_session.go`）

`SessionOptions` 多一个必填字段：

```go
	Env            env.ExecutionEnv // required; RunBash executes here and the prompt's <cwd> is Env.Cwd()
```

它管两件事。一是第 9 章的 `!` 命令：`RunBash` 用 `s.env.Exec(ctx, command, 0)` 执行它（第 9 章是 `tools.RunCommand(ctx, s.cwd, command, 0)`），你自己跑的命令和模型的命令在同一个地方执行，容器版里就在容器里。二是系统提示词里告诉模型的工作目录：

```go
	// The model works through Env, so it is told Env's directory, which may not exist on this machine.
	systemPrompt := BuildSystemPrompt(PromptOptions{Tools: extensions.tools, ContextFiles: files, Cwd: opts.Env.Cwd()})
```

模型在容器里干活，就得告诉它 `/workspace`，宿主机上的路径在容器里不存在。`SessionOptions.Cwd` 还在，仍是宿主机上的目录，`AGENTS.md` 从它开始找，扩展拿到的 `Cwd` 也是它。所以容器版的提示词里，`<project_instructions>` 的 `path` 还是宿主机上的路径，在容器里找不到；这不碍事，说明文件的原文已经整段放在提示词里，模型用不着再去读那个文件。

### 第 6 步：容器版（`env/docker.go`）

容器版不检查路径。它把三种操作都放进一个容器，容器里本来就只有挂进去的工作目录。

![ReadFile、WriteFile、Exec 三行：左边 env.Local 的两个文件方法先调用红色的 l.resolve(path)，Exec 前面没有；右边 env.Docker 的三行都是交给 docker exec 的参数，一起装在红框的容器里，铁头指着 Local 的 Exec 那一行](diagram/three-operations.svg)

`StartDocker` 起一个一直开着的容器：

```go
	args := []string{"run", "-d", "--rm", "--init", "--name", name, "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())}
	if opts.NoNetwork {
		args = append(args, "--network", "none")
	}
	args = append(args, "-v", hostDir+":"+dockerWorkdir, "-w", dockerWorkdir, opts.Image, "sleep", "infinity")
```

`-v` 把宿主机的工作目录挂到容器里的 `/workspace`，读写都直接落在宿主机上，试验 4 的 `notes.txt` 就是这样回到宿主机的。`sleep infinity` 让容器一直活着，之后每个操作都是对它的一次 `docker exec`。`--init` 让容器里的 1 号进程是一个小小的 init 程序，由它做 init 系统的日常工作，比如回收僵尸进程，命令起的子进程退出后不会一直挂着。`--user` 用你在宿主机上的用户编号，容器里写出来的文件属于你，不属于 root。`--rm` 让容器停下时自动删掉，`Close` 用 `docker rm -f` 停掉它。名字是 `afz-` 加一串随机字符，`docker run` 中途失败时，靠这个名字把可能已经建出来的容器删掉。

读文件就是在容器里 `cat`：

```go
	data, err := runDocker(ctx, nil, "exec", "-w", dockerWorkdir, d.id, "cat", "--", path)
```

`cat` 的输出原样当作文件内容，二进制也不会变。写文件把内容从标准输入送进去，先建父目录：

```go
	const script = `mkdir -p -- "$(dirname -- "$1")" && cat > "$1"`
	if _, err := runDocker(ctx, bytes.NewReader(data), "exec", "-i", "-w", dockerWorkdir, d.id, "sh", "-c", script, "sh", path); err != nil {
```

路径作为参数 `$1` 传进脚本，不拼进命令文字，路径里有空格、引号都没事。`-i` 让 `docker exec` 把标准输入接到容器里的 `cat`。

执行命令也是 `docker exec`，难的是中断。第 6 章的本机版中断时杀掉 `bash` 的整个进程组。容器版在宿主机上能杀的只有 `docker exec` 这个客户端进程，它一死，容器里的命令会怎样？试一下。这是试验，`env/docker.go` 的 `Exec` 里有一行在中断时去容器里杀进程，把它注释掉：

```diff
 	cmd.Cancel = func() error {
-		killErr = d.killGroup(pidFile)
+		// killErr = d.killGroup(pidFile)
 		return cmd.Process.Kill()
 	}
```

然后跑中断的测试。它要 Docker 和镜像，`TMPDIR` 的道理和试验 4 一样：

```
TMPDIR=~/afz-tmp go test ./env -run TestDockerAbortLeavesNoProcessBehind -v
```

```
=== RUN   TestDockerAbortLeavesNoProcessBehind
    docker_test.go:155: the command's process is "alive\n", want gone: stopping docker exec on the host does not stop it in the container
--- FAIL: TestDockerAbortLeavesNoProcessBehind (0.73s)
FAIL
FAIL	afz/env	1.165s
FAIL
```

我们跑的时候加了 `AFZ_TEST_DOCKER_IMAGE=python:3.12-slim`，原因同试验 4。这个测试执行 `echo $$ > pid; exec sleep 300`，300 毫秒后取消。宿主机上的客户端被杀掉了，`Exec` 也返回了，可容器里那个 `sleep` 还活着，`alive`。模型以为命令停了，它却还在容器里跑；要是一个还在改文件的命令，它会接着改。改回去。

所以中断时要去容器里杀。先得知道杀谁，命令是这样启动的：

```go
const groupScript = `echo $$ > "$2"; bash -c "$1"; status=$?; echo done > "$2"; exit $status`
```

```go
	cmd := dockerCommand(runCtx, "exec", "-w", dockerWorkdir, d.id,
		"setsid", "-w", "bash", "-c", groupScript, "bash", command, pidFile)
```

`setsid` 让后面的 `bash` 在一个新会话里运行，它的进程号也就成了一个新进程组的编号，命令起的所有进程都在这个组里。`groupScript` 先把这个编号 `$$` 写进容器里的一个文件，再执行命令；命令结束时，把文件内容换成 `done`。`$1` 是命令，`$2` 是文件名，每次执行用一个新文件名。

中断或超时时，Go 调用 `cmd.Cancel`：

```go
	var killErr error
	cmd.Cancel = func() error {
		killErr = d.killGroup(pidFile)
		return cmd.Process.Kill()
	}
```

`killGroup` 另开一次 `docker exec`，读那个文件，`kill -KILL -- -编号` 杀掉整个组，然后才杀宿主机上的客户端。文件里还没有编号时，它等最多两秒；文件里是 `done`，说明命令刚好自己结束了，算成功。`killGroup` 用自己的 context，因为命令的 context 正是刚被取消的那个。

杀不掉怎么办？命令可能还在跑，这件事要告诉模型。`ExecResult` 的 `StopError` 装着原因，`bash` 工具把它接在 `Command aborted` 或超时的那句说明后面，一起交给模型。`Exec` 最后还把退出码统一成 `-1`：被杀的命令，`docker exec` 客户端报的是它自己的退出码，本机版报的是 `-1`，两个环境要说同一种话。

这些都有测试，没有镜像时跳过，并说明原因：

```
go test ./env -run TestDockerExecRunsInsideTheContainer -v
```

```
=== RUN   TestDockerExecRunsInsideTheContainer
    docker_test.go:115: image debian:bookworm-slim is not present locally; pull it or set AFZ_TEST_DOCKER_IMAGE to a local image with bash and setsid
--- SKIP: TestDockerExecRunsInsideTheContainer (0.08s)
PASS
ok  	afz/env	0.532s
```

测试从不自己拉镜像。拉了 `debian:bookworm-slim` 就会真跑，用别的镜像就设 `AFZ_TEST_DOCKER_IMAGE`，镜像里要有 `bash` 和 `setsid`。我们用 `python:3.12-slim` 跑过 `env` 包的全部测试，Docker 的那些也都通过了，跑完 `docker ps -a` 里没有留下容器。

### 第 7 步：执行前先问（`extensions/permissiongate/permissiongate.go`）

问人这件事不用改循环，也不用改工具。第 9 章的 `OnToolCall` 正是工具执行之前被调用的，扩展在这里问你，你说不，它就拦下。

先是哪些命令算危险：

```go
var DangerousPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\brm\s+(-rf?|--recursive)`),
	regexp.MustCompile(`(?i)\bsudo\b`),
	regexp.MustCompile(`(?i)\b(chmod|chown)\b.*777`),
}
```

三条正则表达式：`rm -r`、`rm -rf` 或 `rm --recursive`，`sudo`，`chmod` 或 `chown` 后面跟着 `777`。`(?i)` 不分大小写，`\b` 是单词边界，`firmware` 里的 `rm` 不算。第一条只看紧跟在 `rm` 后面的那个参数：`-r` 或 `-rf` 开头就算，所以 `rm -r -f` 会被问；试验 3 的 `-fr` 和 `rm -f -r` 都是 `-f` 打头，就从这条缝里过去了。

`New` 返回一个扩展，它登记一个 `OnToolCall` 处理器，主体是：

```go
			if e.ToolName != "bash" {
				return harness.ToolCallResult{}
			}
			// ...
			if mode != AskAll && !slices.ContainsFunc(patterns, func(p *regexp.Regexp) bool { return p.MatchString(args.Command) }) {
				return harness.ToolCallResult{}
			}
```

不是 `bash` 就放行，`write` 和 `read` 不问。省略的几行从参数里解出 `command`。模式是 `AskDangerous` 时，命令不匹配任何一条就放行；`AskAll` 时每条命令都要问。要问的时候：

```go
			if !ec.HasUI {
				return harness.ToolCallResult{Block: true, Reason: noUIReason}
			}
			if !ec.UI.Confirm(ctx, question, args.Command) {
				return harness.ToolCallResult{Block: true, Reason: refusedReason}
			}
			return harness.ToolCallResult{}
```

没人可问，就拦下，理由是 `Command blocked (no UI for confirmation)`。`-p` 和 JSON 模式就是这种情况：没人在看，要问的命令一律不执行。有人可问，就调 `UI.Confirm`，问题是 `允许执行这条命令吗？`，内容是命令原文；得到 false 就拦下，理由是 `Blocked by user`。

`Confirm` 是第 9 章的 `harness.UI` 新加的方法，`harness/ui.go`：

```go
	// Confirm asks a yes/no question and waits for the answer. It returns false when ctx is cancelled first.
	Confirm(ctx context.Context, title, message string) bool
```

没有绑定界面时，处理器拿到的是第 9 章那个什么都不做的 `noUI`，它的 `Confirm` 也回答「否」：

```go
// Confirm answers no: with nobody to ask, nothing that needs a yes may happen.
func (noUI) Confirm(context.Context, string, string) bool { return false }
```

注释说了原因：没人可问时，需要同意的事就不该发生。默认拒绝，而不是默认放行。

模型一条消息里要了三个 `rm -rf`，三个问题会不会同时冒出来？不会。第 9 章说过预检是一个一个来的：`BeforeToolCall` 问完一个调用，才问下一个，处理器也就一次只被调用一次。`TestGateQuestionsNeverOverlap` 让 `Confirm` 每次停 20 毫秒，记下进出：

```
go test ./extensions/permissiongate -run TestGateQuestionsNeverOverlap -v
```

```
=== RUN   TestGateQuestionsNeverOverlap
--- PASS: TestGateQuestionsNeverOverlap (0.08s)
PASS
ok  	afz/extensions/permissiongate	0.585s
```

三次进出没有交叠，顺序就是调用的顺序。耗时每次不一样。

### 第 8 步：交互模式里的回答（`modes/interactive.go`）

第 7 章的交互模式只有主循环一个人写屏幕、读输入。`Confirm` 跑在运行所在的 goroutine 上，它不能自己去读一行，那样会和主循环抢输入。所以它把问题交给主循环，然后等：

```go
	q := question{title: title, message: message, answer: make(chan bool, 1)}
	select {
	case u.questions <- q:
	case <-ctx.Done():
		return false
	case <-u.returned:
		return false
	}
```

问题送过去以后，还有一个同样的 `select` 等 `q.answer`。两处都在 `ctx` 被取消时返回 false：你按了 Ctrl+C，问题就算答了「否」。

主循环收到问题，打印那三行，记下「正在等回答」：

```go
		case q := <-questions:
			// A question asked while the run is stopping, or with no input left, gets no at once.
			if aborting || !inputOpen {
				q.answer <- false
				continue
			}
			out.question(q.title, q.message)
			waiting = &q
```

下一行输入进来时，先看是不是在等回答：

```go
			if waiting != nil {
				// A steering line typed just before the question appeared is taken as its
				// answer; say so, or its text would be dropped without a trace.
				if !isYes(line) && !isPlainNo(line) {
					out.line(takenAsNo)
				}
				answer(isYes(line))
				continue
			}
```

在等，这一行就是答案，`isYes` 去掉首尾空白、不分大小写，只认 `y` 和 `yes`；`continue` 让它不再往下走，不会被当成插话。试验 5 的 `n` 就是这样被收走的。答的既不是 `y`、`yes`，也不是 `n`、`no` 或直接回车，多半是问题出来以前刚敲下的一句插话；它照样算「否」，屏幕上另起一行 `(这一行当作了回答：不允许)`，让你知道这句话没有送给模型。Ctrl+C 走 `abort`，它第一件事是 `answer(false)`，然后照常中断运行，所以屏幕上先是 `[出错] Blocked by user`，再是 `[已中断]`。输入结束时同样回答「否」。

### 第 9 步：接进 `afz`（`cmd/afz/main.go`）

`afz` 多了四个开关：

```go
	docker := flags.Bool("docker", false, "run files and commands in a container")
	dockerImage := flags.String("docker-image", env.DefaultDockerImage, "the container's image; only with --docker")
	noNetwork := flags.Bool("no-network", false, "give the container no network; only with --docker")
	ask := flags.String("ask", "dangerous", "ask before dangerous commands, or before all")
```

不带 `--docker` 时环境是 `env.NewLocal(当前目录)`；带上就用 `StartDocker` 起容器，当前目录挂到 `/workspace`，`afz` 退出前 `Close`。`--no-network` 让容器连不了网。扩展列表是 `protectedpaths.New()` 和 `permissiongate.New(...)`，`--ask all` 让每条命令都问。

`afz` 连真实模型的部分没有实际跑过。`cmd/afz/main_test.go` 用假模型检查了两件事：`TestRunAskFlag` 里 `--ask bogus` 退出码是 2；`TestRunPrintModeBlocksDangerousCommands` 里 `-p` 模式下模型调用 `rm -rf x`，工具结果是 `Command blocked (no UI for confirmation)`，目录还在。

全部改回去以后，跑一遍全部测试：

```
go test -race ./...
```

```
ok  	afz/agent	1.784s
ok  	afz/ai	1.939s
ok  	afz/cmd/afz	2.415s
?   	afz/demo	[no test files]
ok  	afz/env	6.727s
ok  	afz/extensions/hello	2.970s
ok  	afz/extensions/permissiongate	3.442s
ok  	afz/extensions/protectedpaths	3.767s
ok  	afz/harness	5.075s
ok  	afz/modes	4.926s
ok  	afz/replay	4.701s
ok  	afz/schema	3.735s
ok  	afz/tools	6.361s
```

这是没有 `debian:bookworm-slim` 时的结果，`env` 里的 Docker 测试跳过了。耗时每次不一样。

## 旁白

主线走完了。下面两段是路上绕开的东西，跳过去不影响后面的章节。

### 旁白 1：Ctrl+C 会直接打到 docker 客户端

第 6 步说，中断时先去容器里杀进程，再杀宿主机上的客户端。可在终端里按 Ctrl+C 时，终端会把中断信号发给前台的整个进程组，`afz` 起的 `docker exec` 客户端默认也在这个组里。客户端收到信号当场退出。`afz` 随后才取消 context，可已经晚了：Go 只在进程还没结束时调用 `cmd.Cancel`，客户端一死，`Exec` 就当命令结束了，容器里的命令没人去杀。

所以每个 docker 客户端都放进自己的进程组，`dockerCommand` 做的就是这件事：

```go
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
```

`Setpgid` 和第 6 章本机版用的是同一个设置，那里是为了一个信号能杀掉整组，这里是为了终端的信号打不到它。Ctrl+C 只到 `afz`，由 `afz` 取消 context，再走第 6 步那条路。`TestDockerCtrlCLeavesNoProcessBehind` 起一个子进程，对它所在的整个进程组发中断信号，检查容器里的命令不在了。

有一种情况容器会留下来：`afz -p --docker` 里第一次按 Ctrl+C 取消运行，第二次按就直接结束 `afz` 进程，来不及走 `Close`，那个一直开着的容器还在，工作目录也还挂在里面。用 `docker ps --filter name=afz-` 找到它，再用 `docker rm -f <名字>` 删掉。

### 旁白 2：容器挡住的和挡不住的

容器版挡住的是宿主机上工作目录以外的文件和进程。挡不住的也要说清楚。工作目录是读写挂载的，容器里的命令删掉的文件，宿主机上也没了。容器里的 `/tmp` 之类的地方属于容器，随 `Close` 一起消失。容器默认能连网，命令可以把它读到的东西发出去；`afz --docker --no-network` 关掉网络，`TestDockerNoNetwork` 检查容器里没有 `eth0` 这块网卡。

还有，agent 本身仍在宿主机上：发给模型的请求、会话文件、扩展，都在容器外面。这就是「先说清边界」里说的再进一步：把整个 agent 放进容器。

## 对照 pi

执行环境对照的是 pi coding-agent 内置工具的 `operations` 选项和 `packages/durable` 的 `ExecutionEnv`，权限确认对照的是示例扩展 [`permission-gate.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/permission-gate.ts)，边界的说法对照的是 [`docs/security.md`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/security.md) 和 [`docs/containerization.md`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/containerization.md)。下面每一条都对着 `v1.7.0` 的源码。

**pi 没有内置沙箱，默认也不逐条询问。** `security.md` 第一段就说：把模型生成的命令和代码当作不可信的；pi 以[启动它的账号的权限读写和执行文件，也不会在每次工具调用前请求批准](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/security.md#L3)。安全靠的是[限制 pi 能碰到的文件、凭据、进程和网络服务](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/security.md#L7)，看着对话记录、审查改动都不构成安全边界。报告安全问题的一节把[没有内置沙箱](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/security.md#L99)列在安全边界之外。

**工作目录不是边界，文件工具也不限制路径。** 文档明说：工作目录决定去哪里找资源、工具默认在哪里干活，但[不阻止命令访问 pi 进程能访问的其他路径](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/security.md#L19)。文件工具也一样：`write` 用 [`resolveToCwd`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/write.ts#L64) 解析路径，底下的 `resolvePath` [绝对路径原样解析，相对路径接在工作目录后面解析](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/utils/paths.ts#L150)，`../secret.txt` 照样解析到外面，之后没有「在不在工作目录里」的检查。在 pi 里，demo 第一段的三次调用都会成功。我们的本机目录版多做了这一层，它挡的也只是文件工具。

**pi 给出三种运行方式。** `security.md` 的表里：[直接以操作系统用户运行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/security.md#L15)，受保护的只有这个用户碰不到的东西；[整个 pi 放进容器、虚拟机或沙箱](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/security.md#L16)，文档说这通常是最强的实用选项；[pi 留在外面，只把内置工具放进隔离环境](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/security.md#L17)，pi 本身和别的扩展仍在边界外，是更窄的一种隔离。我们的容器版是第三种。

**`containerization.md` 列了四种具体做法。** [Plain Docker](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/containerization.md#L11)、[Docker Sandboxes](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/containerization.md#L12)、[OpenShell](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/containerization.md#L13) 三种把整个 pi 连同内置工具、`!` 命令和扩展放进隔离环境；[Gondolin 扩展](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/containerization.md#L14) 让 pi 留在宿主机，只把内置工具和 `!` 命令送进一个本地的微型虚拟机。文档同样提醒，[读写挂载让里面的进程能改宿主机的文件](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/containerization.md#L22)，这是旁白 2 的第一件事。

**pi 的内置工具各有一个 `operations` 选项。** `read` 的 [`ReadOperations`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/read.ts#L53) 有 `readFile` 和 `access`，注释说[覆盖它们就能把读文件交给远程系统，比如 SSH](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/read.ts#L51)，工具的选项里有 [`operations?`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/read.ts#L100)。`write` 的 [`WriteOperations`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/write.ts#L26)、`edit` 的 [`EditOperations`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/edit.ts#L78)、`bash` 的 [`BashOperations`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/bash.ts#L79) 同样各是一个接口。每个工具一个接口，我们的 `ExecutionEnv` 把它们收成了一个。还有一处不同：pi 的工具[先自己把路径解析成绝对路径](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/tools/read.ts#L267)，再交给 `operations`；我们把模型给的路径原样交给环境，因为本机目录版要自己解析、自己检查，容器版要按 `/workspace` 解析。

**`ssh.ts` 和 gondolin 扩展就是这样把工具换到别处的。** [`ssh.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/ssh.ts#L5) 在给了 `--ssh` 时，让 `read`、`write`、`edit`、`bash` 在远程机器上执行：每次调用都[用一套远程的 `operations` 造一个工具](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/ssh.ts#L133)再执行，`!` 命令也[换成同样的远程执行](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/ssh.ts#L206)。[gondolin 扩展](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/gondolin/index.ts#L4)把宿主机的工作目录[挂进虚拟机的 `/workspace`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/gondolin/index.ts#L382)，用虚拟机版的 `operations` 覆盖 [`read`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/gondolin/index.ts#L445) 等七个工具，`!` 命令[也进虚拟机](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/gondolin/index.ts#L516)。挂载点叫 `/workspace`，`!` 命令和工具走同一个地方，这两点我们的容器版一样。文档还提醒，gondolin 里的命令[继承宿主机进程的环境变量](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/containerization.md#L157)，环境变量里的密钥在虚拟机里看得见。

**`packages/durable` 里有一个同名的 `ExecutionEnv`。** 它是[文件系统加 shell 两个接口的合体](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/src/env/index.ts#L377)：[`FileSystem`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/src/env/index.ts#L212) 有二十多个方法，[`Shell`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/src/env/index.ts#L362) 的 `exec` 注释写明中断或超时[只杀这条命令的进程](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/src/env/index.ts#L365)。失败[作为返回值交回，不抛出](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/src/env/index.ts#L211)，和 Go 返回 `error` 是一个路数。`v1.7.0` 里它的实现有本机的 [`NodeExecutionEnv`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/durable/src/env/node.ts#L629) 和经守护进程访问另一台机器的 [`RemoteExecutionEnv`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/env/src/remote-env.ts#L352)，没有 Docker 实现。

**`permission-gate.ts` 的三条规则和我们的相同。** 它的[危险命令模式](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/permission-gate.ts#L11)就是 `rm -rf`、`sudo`、`chmod`/`chown 777` 这三条正则，和我们的 `DangerousPatterns` 一字不差；它同样只看 `bash`。没有界面时[默认拦下](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/permission-gate.ts#L20)，理由是 `Dangerous command blocked (no UI for confirmation)`；我们的 `AskAll` 也会拦下不危险的命令，所以理由去掉了 `Dangerous`。有界面时它用的是 [`select`，给出 `Yes` 和 `No` 两个选项](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/permission-gate.ts#L25)，选的不是 `Yes` 就[拦下，理由 `Blocked by user`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/examples/extensions/permission-gate.ts#L28)。pi 的示例只有「只问危险命令」这一种，`AskAll` 是我们加的。

**pi 的 `confirm` 在超时、中断时返回 false，print 模式下 `hasUI` 为 false。** 扩展的 [`confirm(title, message, opts?)`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/types.ts#L174) 可以带[一个用来取消的 `signal` 和一个超时](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/types.ts#L118)。交互模式的实现复用 `Yes`/`No` 选择框，[结果是 `Yes` 才返回 true](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L2992)；`signal` [被取消时选择框返回空](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L2966)，[超时也走取消](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/components/extension-selector.ts#L61)，都得到 false。print 和 JSON 模式[绑定扩展时不给界面](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/print-mode.ts#L96)，于是用的是[什么都不做的 `noOpUIContext`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/runner.ts#L578)，它的 [`confirm` 恒返回 false](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/runner.ts#L334)，[`hasUI` 就是「界面不是它」](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/extensions/runner.ts#L634)。我们的 `noUI` 和 `HasUI` 是同一个安排。

## 你现在手里有什么

回到开头：agent 只在项目目录里活动吗？要看工具在什么环境里干活。本机目录版只管得住文件工具，命令照样碰得到整台机器；容器版里，命令碰得到的只有挂进去的工作目录。危险命令执行之前可以问你一句，但那只防失手。

具体到代码，你手里有：

- `env.ExecutionEnv`：`Cwd`、`ReadFile`、`WriteFile`、`Exec` 四个方法。四个内置工具、`!` 命令都经过它，系统提示词里的工作目录是它的 `Cwd()`。
- `env.Local`：文件方法解析符号链接，按路径的段判断在不在根目录里，越界时返回 `*env.OutsideRootError`；`Exec` 不受限制。
- `env.Docker`：一个容器，工作目录挂在 `/workspace`，三种操作都是 `docker exec`；中断和超时时去容器里杀掉整个进程组，杀不掉就在 `StopError` 里告诉模型。
- `harness.UI.Confirm`：问一个是或否的问题。交互模式把下一行输入当答案，Ctrl+C 和输入结束都算「否」；没有界面时恒为「否」。
- `extensions/permissiongate`：`bash` 的命令匹配危险模式（`--ask all` 时是每条命令）就问你，没有界面就拦下。
- `afz` 的 `--docker`、`--docker-image`、`--no-network`、`--ask`。

到这里，agent 能跑、能存、能接扩展，也有了边界。下一章处理对话越来越长的问题：上下文窗口装不下的时候，怎样把早先的对话压缩成摘要，接着往下聊。

## 这一章的文件

```changes
M agent/loop_test.go
M cmd/afz/main.go
M cmd/afz/main_test.go
M demo/main.go
A env/docker.go
A env/docker_internal_test.go
A env/docker_test.go
A env/env.go
A env/local.go
A env/local_test.go
M extensions/hello/hello_test.go
A extensions/permissiongate/permissiongate.go
A extensions/permissiongate/permissiongate_test.go
M extensions/protectedpaths/protectedpaths_test.go
M harness/agent_session.go
M harness/agent_session_test.go
M harness/extension_test.go
M harness/system_prompt_test.go
M harness/ui.go
M modes/interactive.go
M modes/interactive_test.go
M modes/print_test.go
M tools/bash.go
M tools/bash_test.go
A tools/coding_test.go
M tools/coding.go
M tools/edit.go
M tools/edit_test.go
M tools/read.go
M tools/read_test.go
M tools/write.go
M tools/write_test.go
```

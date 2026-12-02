# 第 13 章 技能与提示词模板：用到时再读进来

假设你们团队写发布说明有一套规矩：用 git log 列出上个版本以来的提交，按「新功能」「修复」「文档」分组，不写内部重构。想让 agent 照着做，最直接的办法是写进 `AGENTS.md`，第 6 章把它整段放进了系统提示词。一套规矩这样做没问题，可规矩会越攒越多：写发布说明、审代码、升级依赖、查线上问题，每套几十上百行。全都放进系统提示词，每次请求都得带上，哪怕你只是问一句「这个函数是干什么的」。

![一个巨大的书架挂着 \<available_skills\> 的牌子，满架的书都只露出书脊，小小的铁头站在凳子上，只把书脊上写着 release-notes 的那一本抽出来一半](illustration/01-only-the-spines.png)

这一章换个做法：系统提示词里只放每套规矩的名字、一句描述和文件路径，模型觉得用得上，再自己用 `read` 去读正文。这样的一套规矩叫一个技能（skill）。你也可以不等模型判断，敲 `/skill:名字` 直接把正文放进消息。另外还有提示词模板：常敲的一段话写成文件，敲 `/review 第 3 章` 这样一个命令，它在发出之前就展开了。代码已经写好了，先跑起来：

```
cd chapters/13-skills
go run ./demo
```

```demo
== 系统提示词里的技能 ==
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
加载时的诊断：
  .afz/skills/draft/SKILL.md: description is required; skipped
提示词里只有名字、描述和路径，正文要等模型用 read 去读。

== 模型自己选中技能 ==
> 帮我写 v1.2 的发布说明
[工具] read {"path":".afz/skills/release-notes/SKILL.md"}
[结果]
  ---
  name: release-notes
  description: Write release notes from the git log.
  ---
  
  # 写发布说明
  
  1. 用 git log 列出上个版本以来的提交。
  2. 按「新功能」「修复」「文档」分组，每条一行。
  3. 不写内部重构。
[回答] 照 release-notes 技能来：先用 git log 列出 v1.1 以来的提交，再按新功能、修复、文档分组，内部重构不写。
路径是相对工作目录的，read 只开得了工作目录里的文件，所以技能放在 .afz/skills/ 下。

== /skill: 直接展开 ==
> /skill:release-notes 只写 v1.2
模型收到的用户消息：
<skill name="release-notes" location=".afz/skills/release-notes/SKILL.md">
References are relative to .afz/skills/release-notes.

# 写发布说明

1. 用 git log 列出上个版本以来的提交。
2. 按「新功能」「修复」「文档」分组，每条一行。
3. 不写内部重构。
</skill>

只写 v1.2

== 提示词模板 ==
> /review 第 3 章 "错别字和链接"
模型收到的用户消息：
检查第 3 章的 README，重点看错别字和链接。逐条列出问题和所在的行。
参数像 shell 一样按空格切开，依次填进 $1 到 $9；一对引号里的字算一个参数，空格也留在里面。
```

## 一起读这四段

demo 建了一个临时目录当工作目录，在里面写了三个文件，都在 `.afz/` 下：

```
.afz/skills/release-notes/SKILL.md
.afz/skills/draft/SKILL.md
.afz/prompts/review.md
```

`.afz/skills/` 下的每个子目录是一个技能，目录里的 `SKILL.md` 是它的文件。`.afz/prompts/` 下的每个 `.md` 是一个模板。

### 系统提示词里的技能

先看 `release-notes` 的 `SKILL.md` 长什么样，第二段的 `[结果]` 里有它的全文。开头两行 `---` 之间的部分叫文件头（frontmatter），一行一个 `键: 值`，这里是 `name` 和 `description`。第二个 `---` 下面是正文，写的就是开头那套规矩。

第一段打印的是系统提示词里的 `<skills>` 那一段，夹在第 6 章的 `<project_context>` 和 `<cwd>` 之间。它先用两行英文告诉模型：下面这些技能各管一类任务，任务和描述对得上时，用 `read` 工具读技能的文件。然后每个技能一个 `<skill>`，只有三样东西：名字 `release-notes`，描述 `Write release notes from the git log.`，路径 `.afz/skills/release-notes/SKILL.md`。正文的三条规矩一个字也没有。正文写一百行，这一段也还是这么长。

`draft` 没有出现在列表里。诊断说 `description is required; skipped`：它的文件头里没写描述。模型是靠描述决定读不读一个技能的，没有描述，列出来也没用，所以跳过。

### 模型自己选中技能

第二段，你说「帮我写 v1.2 的发布说明」，模型没有直接回答，先要了一次 `read`，路径正是 `<location>` 里写的那个。工具结果是 `SKILL.md` 的全文，文件头也在里面。模型照着正文回答：先 git log，再分组，不写内部重构。

![左上是系统提示词里的技能列表，左下是模型的 read 调用，右边是 read 读到的 SKILL.md；红色是路径 .afz/skills/release-notes/SKILL.md，从 \<location\> 原样抄进 read 的参数，再打开这个文件；文件头的名字和描述抄进了提示词，正文只有 read 了才进来，铁头指着 read 调用里的路径](diagram/skill-three-places.svg)

加载技能没有专门的工具，用的就是第 6 章的 `read`，系统提示词里那句「用 read 工具读」就是全部的指示。所以读不读，由模型决定：它拿你的话和每条描述去比。这里的假模型是写死的，第一条回答就是 `read`，它其实什么也没比；试验 1 会看到这一点。读不读得到，则由第 10 章的执行环境决定：`read` 只开得了工作目录里的文件，所以路径写成相对工作目录的，技能也只放在工作目录里的 `.afz/skills/` 下。这就是第二段最后一行说的事，试验 2 把技能挪出去看看。

### `/skill:` 直接展开

模型也可能该读的时候没去读：描述写得不够贴切，或者它觉得自己会。这时你可以敲 `/skill:release-notes 只写 v1.2`，不让它选。

第三段打印的是模型实际收到的那条用户消息。`/skill:release-notes` 不见了，换成一个 `<skill>` 块：属性里是名字和路径，第一行说技能里的相对路径以 `.afz/skills/release-notes` 为准，然后是去掉文件头的正文。块后空一行，是你在名字后面写的 `只写 v1.2`。

![写着 /skill:release-notes 的纸条揉皱了丢在地上，铁头站在桌上按着订书机，把标着 \<skill\> 的几页纸订在写着「只写 v1.2」的便条上面，红箭头指向旁边的空托盘](illustration/02-staple-it-on.png)

第一行是给技能里的相对路径用的。一个技能目录里除了 `SKILL.md`，还可以放别的文件，比如 `references/formats.md`，正文里写「先读 references/formats.md」。模型要把它接在技能目录后面，才是 `read` 打得开的路径。

### 提示词模板

`review.md` 的正文只有一行：

```
检查$1 $2 $3的 README，重点看$4。逐条列出问题和所在的行。
```

`/review 第 3 章 "错别字和链接"` 中，`/review` 是文件名去掉 `.md`，后面的部分是参数，像 shell 一样按空格切开，引号里的空格不切：`第`、`3`、`章`、`错别字和链接`，四个参数依次填进 `$1` 到 `$4`。模型收到的是填好的那句话。

![画架上立着一张挂着 /review 标签的填空卡，前面的空已经填上，铁头双手举着写着「错别字和链接」的字块，沿着红箭头塞进最后那个印着 $4 的空里](illustration/03-fill-the-gap.png)

模板和技能都用 `/` 开头的命令，区别在于模型知道多少。技能列在系统提示词里，模型自己决定读不读；`/skill:` 也只是替它读了一次。模板只在你这一侧：它在消息发出之前就展开了，模型既不知道有这个模板，也看不到 `$1` 这样的占位符，收到的就是一条普通的用户消息。

## 动手试六次

试验 1 到 5 改代码再运行 `go run ./demo`，每做完一个就在本章目录用 `git restore -- 文件路径` 撤销本次练习的改动，再做下一个。例如，试验 1 结束后运行 `git restore -- demo/main.go`。试验 6 不改代码。

### 试验 1：描述写得含糊

模型靠描述选技能，那描述写得含糊会怎样？把 `demo/main.go` 里 `release-notes` 的描述换成一句什么都没说的话：

```diff
-description: Write release notes from the git log.
+description: Helps with stuff.
```

再跑。和原来的输出比，只有两行变了，第一段的 `<description>` 和第二段 `[结果]` 里的文件头：

```
    <description>Helps with stuff.</description>
```

```
  description: Helps with stuff.
```

模型照样读了技能，照样照着做。这不说明描述无所谓，只说明这个假模型不看描述：它的台词是写死的，第一条就是 `read`。换成真模型，它看到的只有 `Helps with stuff.`，没有理由把它和「写发布说明」联系起来。所以描述要写清两件事：这个技能做什么，什么时候该用它。改回去。

![铁头一只手举着写着「写发布说明」的纸条，嘴抿成一条平线，看着身边一排书里书脊上写着 Helps with stuff. 的那一本，旁边浮着一个红色问号](illustration/04-helps-with-stuff.png)

### 试验 2：技能放在工作目录外面

常见的做法是把几个项目共用的技能放在一个地方，再在每个项目里建一个符号链接指过去。我们让 demo 也这样做：把 `release-notes` 目录挪到另一个临时目录，原地留一个指向它的链接。`demo/main.go` 里，写完文件之后、`LoadSkills` 之前加五行：

```diff
+	shared, _ := os.MkdirTemp("", "afz-shared-")
+	defer os.RemoveAll(shared)
+	skill := filepath.Join(dir, ".afz", "skills", "release-notes")
+	os.Rename(skill, filepath.Join(shared, "release-notes"))
+	os.Symlink(filepath.Join(shared, "release-notes"), skill)
 	skills, skillDiagnostics, err := harness.LoadSkills(dir)
```

这是试验代码，返回的错误都没有检查。前三段变成：

```
== 系统提示词里的技能 ==
<skills>

</skills>
加载时的诊断：
  .afz/skills/draft/SKILL.md: description is required; skipped
  .afz/skills/release-notes/SKILL.md: SKILL.md resolves outside the working directory; skipped
提示词里只有名字、描述和路径，正文要等模型用 read 去读。

== 模型自己选中技能 ==
> 帮我写 v1.2 的发布说明
[工具] read {"path":".afz/skills/release-notes/SKILL.md"}
[出错]
  path ".afz/skills/release-notes/SKILL.md" is outside the working directory <临时目录>; the file tools only reach files inside it
[回答] 照 release-notes 技能来：先用 git log 列出 v1.1 以来的提交，再按新功能、修复、文档分组，内部重构不写。
路径是相对工作目录的，read 只开得了工作目录里的文件，所以技能放在 .afz/skills/ 下。

== /skill: 直接展开 ==
> /skill:release-notes 只写 v1.2
模型收到的用户消息：
/skill:release-notes 只写 v1.2
```

临时目录的真实路径每次不一样，这里写成 `<临时目录>`。`release-notes` 被跳过了，诊断说它的 `SKILL.md` 解析完符号链接落在工作目录外面。两个技能都不在，系统提示词里就没有 `<skills>` 这一段，demo 截不到东西，两个标签之间是空的。假模型照样去读，`read` 拒绝了，报的是第 10 章那句「在工作目录外面」。`/skill:release-notes` 也找不到这个技能，原样发给了模型。

为什么要跳过，列出来不行吗？试一下。保留上面的改动，再把 `harness/skills.go` 里检查的那几行删掉：

```diff
-		if !isWithin(root, resolved) {
-			diagnostics = append(diagnostics, SkillDiagnostic{Path: location, Message: "SKILL.md resolves outside the working directory; skipped"})
-			continue
-		}
+		_ = root
```

`_ = root` 是为了让 Go 编译通过：`root` 只在被删掉的那几行里用过，Go 不允许声明了不用的变量。第一段回到了和原来一样的技能列表，`release-notes` 带着路径列在里面，第二段却是：

```
[工具] read {"path":".afz/skills/release-notes/SKILL.md"}
[出错]
  path ".afz/skills/release-notes/SKILL.md" is outside the working directory <临时目录>; the file tools only reach files inside it
```

系统提示词让模型去读一个文件，模型照做，`read` 却打不开它。名字在工作目录里，可第 10 章的 `env.Local` 看的是解析完链接之后的真实位置。模型拿到一个错误，规矩一条也没读到。所以加载的时候就按 `read` 的规则检查一遍，`read` 打不开的不列。两个文件都改回去。

### 试验 3：名字不合规矩，模板占了内置命令

`draft` 补上描述，名字改成带大写字母和下划线的 `My_Draft`；再加一个叫 `compact.md` 的模板。`demo/main.go`：

```diff
 	".afz/skills/draft/SKILL.md": `---
-name: draft
+name: My_Draft
+description: Not finished yet.
 ---
```

```diff
+	".afz/prompts/compact.md": "压缩一下。",
 	".afz/prompts/review.md": `---
```

第一段变成：

```
== 系统提示词里的技能 ==
<skills>
The following skills provide specialized instructions for specific tasks.
Use the read tool to load a skill's file when the task matches its description.

<available_skills>
  <skill>
    <name>My_Draft</name>
    <description>Not finished yet.</description>
    <location>.afz/skills/draft/SKILL.md</location>
  </skill>
  <skill>
    <name>release-notes</name>
    <description>Write release notes from the git log.</description>
    <location>.afz/skills/release-notes/SKILL.md</location>
  </skill>
</available_skills>
</skills>
加载时的诊断：
  .afz/skills/draft/SKILL.md: name must be lowercase letters, digits and hyphens
  .afz/skills/draft/SKILL.md: name "My_Draft" differs from the directory name "draft"
  .afz/prompts/compact.md: /compact is a built-in command; skipped
提示词里只有名字、描述和路径，正文要等模型用 read 去读。
```

`My_Draft` 有两条警告：名字只能用小写字母、数字和连字符；名字和目录名 `draft` 不一样。可它照样列进了提示词，排在 `release-notes` 前面，因为技能按目录名排序，`draft` 在前。名字不合规矩只是警告，没有描述才跳过。描述超过 1024 个字符也一样，只警告。

`compact.md` 被跳过了：`/compact` 是第 11 章的内置命令，交互模式会先把它当压缩处理，这个模板永远轮不到，不如加载时就说清楚。改回去。

### 试验 4：多行的 YAML

文件头的写法来自 YAML，一种配置文件格式。YAML 里长字符串可以折成几行写，`>` 表示下面缩进的几行合成一个值。把 `release-notes` 的描述这样写：

```diff
-description: Write release notes from the git log.
+description: >
+  Write release notes from the git log.
```

第一段的技能列表空了，和试验 2 一样只剩 `<skills>` 和 `</skills>`，诊断变成两条：

```
加载时的诊断：
  .afz/skills/draft/SKILL.md: description is required; skipped
  .afz/skills/release-notes/SKILL.md: frontmatter line 4: want "key: value", got "  Write release notes from the git log."; skipped
```

我们的文件头解析是手写的，只认一行一个 `键: 值`。第 3 行的值是 `>`，第 4 行没有冒号，解析器报错，带着行号，整个技能被跳过。后面两段也跟着变了：第二段的假模型照样读到了文件，因为文件就在工作目录里，可真模型的提示词里已经没有这个技能，它不会知道要去读；第三段的 `/skill:release-notes` 找不到技能，原样发了出去。

为什么不用一个完整的 YAML 解析器？这份教程只用 Go 的标准库，标准库里没有 YAML。技能的文件头只需要 `name` 和 `description` 两个字符串，一行一个够用了。解析不了的写法，报出是哪一行，总比悄悄解析成别的值好。改回去。

### 试验 5：参数少给一个

`demo/main.go` 第四段的命令去掉最后的参数：

```diff
-	if err := ask(ctx, s, `/review 第 3 章 "错别字和链接"`); err != nil {
+	if err := ask(ctx, s, `/review 第 3 章`); err != nil {
```

```
== 提示词模板 ==
> /review 第 3 章
模型收到的用户消息：
检查第 3 章的 README，重点看。逐条列出问题和所在的行。
参数像 shell 一样按空格切开，依次填进 $1 到 $9；一对引号里的字算一个参数，空格也留在里面。
```

`$4` 没有对应的参数，就变成空字符串，「重点看」后面直接是句号。展开不会报错，也不会提醒你少了参数。再换成不加引号的 `/review 第 3 章 错别字 和 链接`：

```
检查第 3 章的 README，重点看错别字。逐条列出问题和所在的行。
```

这回是六个参数，`$4` 只拿到 `错别字`，后面的 `和`、`链接` 是 `$5`、`$6`，模板里没用到，就丢了。想让带空格的话成为一个参数，就加引号。两次的最后一行都是同一句说明（第二次也一样，这里没有贴），它讲的是切分的规矩，不针对哪个命令。改回去。

### 试验 6：在交互模式里敲

这个试验不改代码。运行 `go run ./demo -i`，它在同一个临时目录里打开第 7 章的交互模式，换了一个假模型：它只复述收到的消息的第一行，消息不止一行就在后面加 `…`。依次输入 `/skills`、`/prompts`、`/review 第 3 章 "错别字"`、`/skill:release-notes 只写 v1.2`、`/skill:nope 你好`，最后 `/quit`。下面是我们这边的屏幕：

```
== 交互模式（假模型，只复述收到的第一行；试试 /skills、/prompts、/skill:release-notes、/review 第 3 章 "错别字"）==
> /skills
release-notes
  Write release notes from the git log.
> /prompts
review
  Review a chapter.
> /review 第 3 章 "错别字"
（演示模型）收到：检查第 3 章的 README，重点看错别字。逐条列出问题和所在的行。
> /skill:release-notes 只写 v1.2
（演示模型）收到：<skill name="release-notes" location=".afz/skills/release-notes/SKILL.md">…
> /skill:nope 你好
（演示模型）收到：/skill:nope 你好
> /quit
```

`/skills` 和 `/prompts` 是交互模式自己的命令，不发给模型：名字一行，描述缩进两格一行。模板的描述 `Review a chapter.` 来自 `review.md` 的文件头。`/review` 展开以后才发出去，模型复述的是填好的句子。`/skill:release-notes` 展开成多行的 `<skill>` 块，模型复述了第一行。没有叫 `nope` 的技能，`/skill:nope 你好` 就原样发了出去，不报错。

## 现在把它写出来

代码在 `chapters/13-skills`，它是第 12 章的完整拷贝，加上这一章动过的文件，清单在最后。我们先写文件头的解析（第 1 步），再找技能、把它们写进系统提示词（第 2、3 步）；然后是模板（第 4 步）；最后让会话在发出消息之前展开命令（第 5、6 步），接进交互模式和 `afz`（第 7 步）。

### 第 1 步：文件头（`harness/skills.go`）

技能和模板都用同一种文件头，解析函数是：

```go
// ParseFrontmatter reads the "key: value" lines between the leading "---" lines. It returns the
// fields and the body after the closing "---".
func ParseFrontmatter(text string) (fields map[string]string, body string, err error) {
```

返回的 `fields` 是一个 `map[string]string`，Go 的字典，键和值都是字符串。不用结构体，是因为文件头是用户写的，里面有什么键事先不知道；调用的一方取出自己要的键就行。函数先处理第一行：

```go
	// Files written on Windows must parse the same: editors there may add a byte order mark and CRLF.
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\uFEFF"), "\r\n", "\n")
	fields = map[string]string{}
	first, rest, _ := strings.Cut(text, "\n")
	if first != frontmatterFence {
		return fields, text, nil
	}
```

`strings.Cut(s, sep)` 在第一个 `sep` 处把字符串切成前后两半。第一行不是 `---`，就当作没有文件头：字段为空，全文都是正文。注释说的是 Windows 上的编辑器：文件开头可能多一个看不见的字节顺序标记，换行是 `\r\n`，先统一掉。

然后一行一行往下读，直到第二个 `---`：

```go
		key, value, found := strings.Cut(line, ":")
		key = strings.TrimSpace(key)
		if !found || key == "" || strings.ContainsAny(key, " \t") {
			return nil, "", fmt.Errorf("frontmatter line %d: want \"key: value\", got %q", lineNumber, line)
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`) {
			value = value[1 : len(value)-1]
		}
		fields[key] = value
```

在第一个冒号处切开，所以值里可以再有冒号。没有冒号、键是空的、键里有空格，都报错，`%d` 是行号，`%q` 把那一行带引号原样打出来，试验 4 看到的就是这句。值两边的空白去掉；值整个包在一对双引号里，就去掉引号，引号里的空格留着。空行跳过（这里没贴）。读完了也没碰到第二个 `---`，返回 `frontmatter: no closing "---" line`。

### 第 2 步：找技能（`LoadSkills`）

一个技能在 Go 里是这样的：

```go
type Skill struct {
	Name        string
	Description string
	Location    string // the SKILL.md path relative to the working directory, slash-separated
	Dir         string // the skill directory, relative to the working directory
}
```

`Location` 是写进系统提示词的那个路径，`Dir` 是 `/skill:` 块第一行的那个目录，都是相对工作目录的。为什么是相对的？模型拿这个路径去调 `read`，`read` 按执行环境的工作目录解析它：本机目录版是项目目录，第 10 章的容器版是 `/workspace`。写成相对路径，两种环境里都打得开。

技能目录的位置写死在工作目录里，注释说了原因：

```go
// skillsDir lives inside the working directory because the file tools only reach that far:
// the model loads a skill with read, and read refuses paths outside the working directory.
var skillsDir = path.Join(".afz", "skills")
```

`LoadSkills(cwd)` 列出 `.afz/skills/` 下的每一项。`os.ReadDir` 返回的目录项按名字排好了序，后面「重名时先到的留下」靠的就是这个顺序。每一项先用 `os.Stat` 确认是目录，它会跟着符号链接走，所以一个指向工作目录里别处的链接目录也算技能。然后是试验 2 删掉的那一段：

```go
		location := path.Join(dir, skillFileName)
		resolved, err := filepath.EvalSymlinks(filepath.Join(cwd, filepath.FromSlash(location)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		// ...
		if !isWithin(root, resolved) {
			diagnostics = append(diagnostics, SkillDiagnostic{Path: location, Message: "SKILL.md resolves outside the working directory; skipped"})
			continue
		}
```

`filepath.EvalSymlinks` 是第 10 章用过的函数，把路径里的链接全部换成真实位置。目录里没有 `SKILL.md` 就不是技能，跳过。`root` 是函数开头同样解析过的工作目录，`isWithin` 和第 10 章 `env/local.go` 的 `inside` 一模一样，按路径的段比较。解析完落在外面的，`read` 一定会拒绝，就不列，留一条诊断。链接可能在 `.afz` 上、`skills` 上、技能目录上或 `SKILL.md` 本身，最后都归结为这一个文件的真实位置，一次检查全管住了。

读出文件内容后交给 `parseSkill`，它按这几条规则决定留不留：

```go
	description := fields["description"]
	if strings.TrimSpace(description) == "" {
		// Without a description the model has nothing to choose the skill by.
		return Skill{}, append(warnings, "description is required; skipped"), false
	}
```

描述至少要有一个非空白字符，否则跳过这个技能。第一段的 `draft` 就缺了描述。在这之前，`name` 没写就用目录名；名字交给 `skillNameProblems` 检查：最长 64 个字符，只能是小写字母、数字和连字符，不以连字符开头或结尾，不含连续两个连字符；和目录名不同再加一条。这些都只是警告，`ok` 仍然是 true，试验 3 的 `My_Draft` 照样加载了。描述超过 1024 个字符也只警告。为什么名字有这些规矩？`skillNameProblems` 的注释说，它们让名字能放进 `/skill:名字`：第 5 步会看到，名字到第一个空白就结束了。

回到 `LoadSkills`，最后一关是重名：

```go
		if first, taken := claimed[skill.Name]; taken {
			diagnostics = append(diagnostics, SkillDiagnostic{Path: location,
				Message: fmt.Sprintf("name %q is already used by %s; skipped", skill.Name, first)})
			continue
		}
		claimed[skill.Name] = location
```

`claimed` 记着每个名字是被哪个文件先占的。`first, taken := claimed[...]` 是 Go 查字典的写法，`taken` 说明这个键在不在。两个目录的文件头写了同一个名字，按目录名排在前面的留下，后面的跳过，诊断里写明输给了谁。

`SkillDiagnostic` 只有 `Path` 和 `Message` 两个字段。`LoadSkills` 不打印，诊断交给调用方，第 7 步看 `afz` 怎么用它们。

### 第 3 步：写进系统提示词（`harness/system_prompt.go`）

`PromptOptions` 多一个 `Skills` 字段，`BuildSystemPrompt` 在项目说明之后、工作目录之前加一段：

```go
	if len(opts.Skills) > 0 {
		sections = append(sections, tagged("skills", skillList(opts.Skills)))
	}
	sections = append(sections, tagged("cwd", opts.Cwd))
```

没有技能就整段不出现，试验 2 里截不到东西就是这个原因。`tagged` 是第 6 章的函数，在内容两边加上 `<skills>` 和 `</skills>`。`skillList` 先写那两行英文说明和 `<available_skills>`，然后每个技能五行：

```go
	for _, s := range skills {
		lines = append(lines,
			"  <skill>",
			"    <name>"+xmlEscaper.Replace(s.Name)+"</name>",
			"    <description>"+xmlEscaper.Replace(s.Description)+"</description>",
			"    <location>"+xmlEscaper.Replace(s.Location)+"</location>",
			"  </skill>",
		)
	}
```

正文不进来，进来的只有第一段看到的三样。描述是用户写的，里面可能有 `<` 或 `&`，比如 `Use when a <form> breaks`，原样放进去，模型就分不清哪里是标签。所以三个值都先经过 `xmlEscaper`：

```go
var xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
```

`strings.NewReplacer` 接一串「旧、新」对，`Replace` 一次把它们全换掉。它上面的注释说了为什么不用标准库的 `xml.EscapeText`：那个函数连换行、制表符和单引号也转义，换行成了 `&#xA;`，双引号写成 `&#34;` 这样的数字写法，模型读起来不如原文顺。

`CreateAgentSession` 把 `SessionOptions.Skills` 传给 `BuildSystemPrompt`。系统提示词在会话建立时就定了，会话自己不去找技能，由调用方先 `LoadSkills` 再传进来。

### 第 4 步：模板（`harness/templates.go`）

模板的结构体：

```go
// PromptTemplate is one .md file under .afz/prompts; its name is the file name without .md.
type PromptTemplate struct {
	Name        string
	Description string // the description field, else the first non-empty body line cut to 60 runes
	Body        string
}
```

`LoadPromptTemplates(cwd)` 读 `.afz/prompts/` 下直接的 `.md` 文件，不进子目录。文件名去掉 `.md` 就是命令名。名字为空或含空白字符时，加载器会报告文件路径并跳过它。命令遇到空白就开始读参数。例如，把模板存成 `book-review.md`，就可以输入 `/book-review 第 3 章` 调用它。

文件用第 5 步要讲的 `readWithin` 读：模板的正文会原样发给模型，所以解析完符号链接落在工作目录外面的，和技能一样跳过，留一条诊断。文件头用第 1 步的 `ParseFrontmatter` 解析，模板只看 `description`；没写的话，取正文第一个非空行，最多 60 个字符（rune，Go 里的一个 Unicode 字符）。文件头解析失败的跳过，留一条诊断。试验 3 的 `compact.md` 是在读文件之前就被拦下的：

```go
		if slices.Contains(BuiltinCommands, name) {
			diagnostics = append(diagnostics, SkillDiagnostic{Path: location, Message: fmt.Sprintf("/%s is a built-in command; skipped", name)})
			continue
		}
```

`BuiltinCommands` 是交互模式自己处理的六个命令，第 7 步再看它。诊断用的还是 `SkillDiagnostic`，两种文件的诊断长得一样，`afz` 可以一起打印。

展开靠 `ExpandTemplate(body, args)`。它先把参数切成词，再从头到尾扫一遍正文：

```go
		switch {
		case strings.HasPrefix(rest, "$ARGUMENTS"):
			out.WriteString(all)
			i += len("$ARGUMENTS") - 1
		case strings.HasPrefix(rest, "$@"):
			out.WriteString(all)
			i++
		case len(rest) >= 2 && rest[0] == '$' && rest[1] >= '1' && rest[1] <= '9':
			if n := int(rest[1] - '1'); n < len(words) {
				out.WriteString(words[n])
			}
			i++
```

`rest` 是正文从当前位置到结尾的部分，`all` 是全部参数用一个空格连起来。`$ARGUMENTS` 和 `$@` 都换成全部参数，`$1` 到 `$9` 换成对应的那一个。`n < len(words)` 不成立，就什么也不写，试验 5 的 `$4` 就这样变成了空的。只认一位数字，`$10` 是 `$1` 后面跟一个 `0`。其他字符原样抄过去（`default` 分支，没贴）。

为什么不用 `strings.ReplaceAll` 一个个替换？假设参数本身写着 `$2`：先把 `$1` 换成 `$2`，再换 `$2` 时，就把参数里的那个也换了。从头扫一遍，写出去的东西不会再被扫到，参数里写什么，模型就收到什么。`ExpandTemplate` 的注释写的就是这件事。

切词的 `splitArgs` 一个字符一个字符地看，记着当前在不在引号里：

```go
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '"' || r == '\'':
			quote, inWord = r, true
		case unicode.IsSpace(r):
```

在引号里，碰到同一种引号就出来，别的字符都算进当前的词，空格也算。不在引号里，碰到引号就进去；碰到空白，结束当前的词（后面几行，没贴）。双引号和单引号都行。引号可以出现在词中间，`x"y z"w` 是一个词 `xy zw`，和 shell 一样。

`TestExpandTemplate` 把这些情况都列了出来：

```
go test ./harness -run 'TestExpandTemplate$' -v
```

```
=== RUN   TestExpandTemplate
=== RUN   TestExpandTemplate/positional
=== RUN   TestExpandTemplate/all_arguments
=== RUN   TestExpandTemplate/double_quotes_group_words
=== RUN   TestExpandTemplate/single_quotes_group_words
=== RUN   TestExpandTemplate/quotes_inside_a_word
=== RUN   TestExpandTemplate/missing_arguments_become_empty
=== RUN   TestExpandTemplate/only_one_digit
=== RUN   TestExpandTemplate/other_dollars_stay
=== RUN   TestExpandTemplate/arguments_are_not_expanded_again
--- PASS: TestExpandTemplate (0.00s)
```

后面是九个子测试各自的 `PASS` 行和最后的 `ok`，没贴。`arguments_are_not_expanded_again` 就是上面说的参数里写着 `$2` 的情况。

### 第 5 步：发出之前展开（`harness/agent_session.go`）

`SessionOptions` 多两个字段：

```go
	Skills         []Skill          // listed in the system prompt and run with /skill:name; see LoadSkills
	Templates      []PromptTemplate // run with /name; see LoadPromptTemplates
```

展开的规则都在 `Expand` 里。它先把名字和参数分开：

```go
	rest, isCommand := strings.CutPrefix(text, "/")
	if !isCommand {
		return text, nil
	}
	name, args := rest, ""
	if i := strings.IndexFunc(rest, unicode.IsSpace); i >= 0 {
		name, args = rest[:i], strings.TrimSpace(rest[i:])
	}
```

不以 `/` 开头的文字原样返回。名字到第一个空白为止，空格、制表符、换行都算；后面去掉首尾空白，就是参数。所以技能名字里不能有空格，第 2 步的命名规矩就是为这个。接下来：

```go
	if skillName, isSkill := strings.CutPrefix(name, "skill:"); isSkill {
		i := slices.IndexFunc(s.skills, func(skill Skill) bool { return skill.Name == skillName })
		if i < 0 {
			return text, nil
		}
		return s.expandSkill(s.skills[i], args)
	}
	i := slices.IndexFunc(s.templates, func(t PromptTemplate) bool { return t.Name == name })
	if i < 0 {
		return text, nil
	}
	return ExpandTemplate(s.templates[i].Body, args), nil
```

名字以 `skill:` 开头，就在技能里找；否则在模板里找。`slices.IndexFunc` 返回第一个让函数为真的下标，找不到是 -1。找不到时返回原文，试验 6 的 `/skill:nope 你好` 就是这样原样发出去的。

`expandSkill` 在这时才读技能文件：

```go
	data, err := readWithin(s.cwd, skill.Location)
	if err != nil {
		return "", fmt.Errorf("harness: /skill:%s: %w", skill.Name, err)
	}
```

不在加载时把正文存起来，注释说了理由：你在会话中途改了 `SKILL.md`，下次 `/skill:` 用的就是新内容，和模型用 `read` 读到的一样。`readWithin` 在 `harness/skills.go` 里，它把第 2 步那道检查再做一遍：解析完符号链接，落在工作目录外面就不读，返回一个错误。加载时查过了，为什么还要查？加载之后，有人可以把 `SKILL.md` 换成一个指向外面的链接，不再查一遍，外面的文件就进了发给模型的消息，`TestAgentSessionSkillLinkedOutsideAfterLoadingIsAnError` 测的就是这种情况。文件在加载之后被删了，这里同样返回一个错误，什么也不发。Go 的 `error` 留给 harness 自己做不下去的情况：你要它展开技能，它展开不了，就不该悄悄把 `/skill:release-notes` 这串字发给模型。`TestAgentSessionSkillFileGoneIsAnError` 检查了这件事，模型一次也没被调用。

读到之后，去掉文件头，拼成第三段看到的块：

```go
	block := fmt.Sprintf("<skill name=\"%s\" location=\"%s\">\nReferences are relative to %s.\n\n%s\n</skill>",
		xmlEscaper.Replace(skill.Name), xmlEscaper.Replace(skill.Location), xmlEscaper.Replace(skill.Dir), strings.TrimSpace(body))
	if args == "" {
		return block, nil
	}
	return block + "\n\n" + args, nil
```

`\"` 是 Go 字符串里的双引号。名字、路径、目录同样经过 `xmlEscaper`，名字和路径放在属性的引号里，一个没转义的 `"` 就会把属性提前结束。

`Prompt` 在扩展命令之后、运行之前调用它：

```go
	if command, args, ok := s.findCommand(text); ok {
		return s.runCommand(ctx, command, args)
	}
	text, err := s.Expand(text)
	if err != nil {
		return err
	}
	if err := s.compactIfFull(ctx); err != nil {
		return err
	}
```

所以顺序是：第 9 章注册的扩展命令先匹配，匹配上就执行命令，不展开；然后是 `/skill:`，然后是模板；都不是，就是普通文字。扩展命令和模板重名时，扩展命令赢，`TestAgentSessionExtensionCommandWinsOverTemplate` 检查的就是这个。

展开发生在第 5 章的 `Agent` 看到消息之前，后面的一切看到的都是展开后的文字：发给模型的请求，第 8 章写进会话文件的那一行，第 11 章估算的 token 数。以后改了模板，重开旧会话，看到的仍是当时展开出来的那句话。

### 第 6 步：插话和后续消息也展开

第 7 章说过，运行中敲的一行不会开始新的运行，而是通过 `Steer` 插话，这一轮结束后送到。插话里敲 `/review 第 3 章`，该不该展开？我们先看看不展开会怎样。这是试验，`harness/agent_session.go` 的 `Steer` 里，把展开的那四行删掉：

```diff
 func (s *AgentSession) Steer(text string) error {
-	text, err := s.Expand(text)
-	if err != nil {
-		return err
-	}
 	s.agent.Steer(ai.UserMessage{Text: text})
```

然后跑交互模式里关于插话的两个测试：

```
go test ./modes -run 'TestInteractiveSteeredTemplateIsExpanded|TestInteractiveTemplateAfterHeldSteeringIsExpanded' -v
```

```
=== RUN   TestInteractiveSteeredTemplateIsExpanded
    interactive_test.go:1240: second request ends with "/fix 第3章", want the expanded template
--- FAIL: TestInteractiveSteeredTemplateIsExpanded (0.01s)
=== RUN   TestInteractiveTemplateAfterHeldSteeringIsExpanded
    interactive_test.go:1265: request ends with []ai.Message{ai.UserMessage{Text:"插话"}, ai.UserMessage{Text:"/fix 第3章"}}, want the steered line, then the expanded template
--- FAIL: TestInteractiveTemplateAfterHeldSteeringIsExpanded (0.01s)
FAIL
FAIL	afz/modes	1.496s
FAIL
```

测试里有一个模板 `fix`。第一个测试在模型运行时敲 `/fix 第3章`，模型收到的是 `/fix 第3章` 这几个字，不是模板的内容。第二个更隐蔽：第 7 章讲过，一次运行被中断以后，还没送到的插话会留着，和你的下一条消息一起发出。这时屏幕上明明没在运行，你敲的 `/fix 第3章` 走的却是插话那条路，同样没展开。同一个命令，展不展开取决于你看不见的队列状态，这说不过去。改回去。

所以 `/名字` 不管什么时候敲都是同一个意思。`FollowUp` 是第 7 章说过的后续消息，模型要停下时才送到；交互模式没有用它，可它和 `Steer` 一样是排进队列的话。两个都先展开再排队：

```go
// Steer queues text for delivery after the current turn. It is expanded as in Prompt, so /name
// means the same whenever it is typed; when that fails nothing is queued.
func (s *AgentSession) Steer(text string) error {
	text, err := s.Expand(text)
	if err != nil {
		return err
	}
	s.agent.Steer(ai.UserMessage{Text: text})
	return nil
}
```

展开会失败（技能文件读不到），所以它们多了一个 `error` 返回值，失败时什么也不排队。`FollowUp` 是同样的四行。`Expand` 是导出的，`Steer` 和 `FollowUp` 用它，你在别的地方也可以用。它不管扩展命令，扩展命令只在 `Prompt` 里匹配。

### 第 7 步：交互模式和 `afz`

交互模式里插话的那一支接住这个错误：

```go
			case running:
				if err := s.Steer(line); err != nil {
					out.line("[出错] " + err.Error())
					continue
				}
				out.line(steeredNotice)
```

失败就打印 `[出错]` 和原因，不显示「已插话」。有留着的插话时的那一支（第二个测试走的那条路）也一样。

`/skills` 和 `/prompts` 是两个新的内置命令。它们和第 8 章的 `/tree` 一样，归在 `isSessionCommand` 里，运行中输入只打印 `(运行中不能用这条命令)`，不当插话发给模型。空闲时调用 `listSkills` 或 `listTemplates`：

```go
	for _, skill := range skills {
		out.line(skill.Name)
		out.line("  " + skill.Description)
	}
```

名字一行，描述缩进两格一行，试验 6 看到的就是它；一个都没有时打印 `(没有技能)` 或 `(没有模板)`。名字和描述来自 `AgentSession` 的 `Skills()`、`Templates()`，它们返回会话建立时传进来的列表的拷贝。

内置命令的名单有两份。交互模式里是 `quitCommand`、`treeCommand` 这些常量；`harness` 里是给 `LoadPromptTemplates` 用的 `BuiltinCommands`：

```go
// BuiltinCommands are the commands the interactive mode handles itself, without the slash. A
// template with one of these names could never run, so LoadPromptTemplates skips it.
var BuiltinCommands = []string{"quit", "tree", "branch", "compact", "skills", "prompts"}
```

为什么不直接用交互模式的常量？`modes` 包 import 了 `harness`，`harness` 再去 import `modes` 就成了循环，Go 不允许。两份名单会不会对不上？`modes/export_test.go` 只在测试时编译，它把交互模式的常量导出给测试，`TestBuiltinCommandsAreReservedForTemplates` 逐个检查它们都在 `harness.BuiltinCommands` 里。以后加一个内置命令却忘了登记，这个测试会失败。

最后是 `cmd/afz/main.go`。建会话之前加载技能和模板，打印诊断：

```go
	// A skipped skill or template is worth a line, not a failed start: the rest still work.
	for _, diagnostic := range append(skillDiagnostics, templateDiagnostics...) {
		fmt.Fprintf(d.Stderr, "warning: %s: %s\n", diagnostic.Path, diagnostic.Message)
	}
```

一个技能坏了，`afz` 照样启动，坏的那个在标准错误上留一行 `warning:`。只有目录或文件读不了、工作目录解析不了，才算启动失败。然后 `Skills` 和 `Templates` 传进 `SessionOptions`。

`afz` 连真实模型的部分没有实际跑过。`TestRunLoadsSkillsAndTemplates` 用假模型检查了它：一个缺描述的技能和一个叫 `tree.md` 的模板，标准错误上各一行 `warning:`；系统提示词里有正常那个技能的路径；`-p "/review 第3章"` 发给模型的是展开后的文字。

全部改回去以后，跑一遍全部测试：

```
go test -race ./...
```

```
ok  	afz/agent	2.656s
ok  	afz/ai	2.138s
ok  	afz/cmd/afz	2.695s
?   	afz/demo	[no test files]
ok  	afz/env	6.745s
ok  	afz/extensions/hello	2.871s
ok  	afz/extensions/permissiongate	3.331s
ok  	afz/extensions/protectedpaths	3.733s
ok  	afz/harness	4.123s
ok  	afz/modes	3.937s
ok  	afz/replay	4.123s
ok  	afz/schema	4.368s
ok  	afz/tools	7.116s
```

耗时每次不一样，没有 Docker 镜像时 `env` 里的 Docker 测试跳过，和第 10 章一样。`harness` 里的 `TestAgentSessionModelLoadsASkillWithRead` 是这一章最要紧的一个：它用第 10 章真正的 `env.Local`，假模型从系统提示词里取出 `<location>` 去调 `read`，检查读到的是技能文件，而且模型照着它回答了。

## 旁白

主线走完了。下面两段是路上绕开的东西，跳过去不影响后面的章节。

### 旁白 1：`/skill:` 不经过执行环境

第 5 步的 `expandSkill` 直接读宿主机上的文件，没有经过第 10 章的执行环境。它是 harness 自己在读，不是模型的工具调用。容器版里也没问题：宿主机的工作目录就挂在容器的 `/workspace`，两边是同一个文件。

不经过执行环境，`read` 的那条规矩就得自己守，`readWithin` 守的就是它。试验 2 的后半段里，`LoadSkills` 的检查删掉以后，`release-notes` 列进了系统提示词，第三段的 `/skill:release-notes` 却展开不了，demo 停在一行错误上：

```
harness: /skill:release-notes: .afz/skills/release-notes/SKILL.md: the file resolves outside the working directory
```

模型用 `read` 打不开的，`/skill:` 也不读。`LoadSkills` 的那道检查让两条路看到同一批技能，`readWithin` 保证展开的那一刻仍然如此。

### 旁白 2：改了技能要不要重启

要看改的是什么。技能和模板的列表是 `afz` 启动时加载一次的，系统提示词也在那时定下来。新加一个技能、改了描述，要重启 `afz` 才会进提示词。技能的正文不一样：模型每次用 `read` 读的都是当时的文件，`/skill:` 也是展开时现读。所以改正文不用重启。模板的正文是加载时读进 `Body` 的，改了要重启。

## 对照 pi

技能对照的是 pi coding-agent 的 [`skills.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L168) 和文档 [`docs/skills.md`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/skills.md#L1)，模板对照的是 [`prompt-templates.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/prompt-templates.ts#L25) 和 [`docs/prompt-templates.md`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/prompt-templates.md#L1)。下面每一条都对着 `v1.7.0` 的源码。

**pi 选择了提示词里只放描述，理由是正文用到时再进上下文。** 文档开头就说，pi [列出每个技能的名字和描述，任务需要时才加载完整的说明](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/skills.md#L3)；启动时[把名字、描述和路径加进系统提示词，不加完整的说明](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/skills.md#L43)。代价也写了：[模型可能没去加载一个相关的技能，所以需要时用 `/skill:name` 强制](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/skills.md#L45)。关于描述，文档的建议是[写清技能做什么、什么时候用](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/skills.md#L37)，像「Helps with PDFs」这样的描述不够模型判断，试验 1 的 `Helps with stuff.` 就是这种。

**pi 的技能目录有好几处，也不限于工作目录。** 项目级的是 [`.pi/skills/`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/package-manager.ts#L2730)，和 Agent Skills 规范的 `.agents/skills/`，后者[从工作目录一级级往上找，到 git 仓库的根为止](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/package-manager.ts#L538)。两种都只在项目[受信任](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/package-manager.ts#L2701)时加载，不受信任时[往上找的那几层也不找](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/package-manager.ts#L2702)。用户级的是 `~/.pi/agent/skills/`（[`getAgentDir`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/config.ts#L637) 加 [`skills`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/package-manager.ts#L2690)）和 [`~/.agents/skills/`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/package-manager.ts#L2700)，另外设置和包里还能写[显式的路径](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L473)。pi 能这样做，是因为它的 `read` 不限制路径：第 10 章对照过，它的路径[绝对路径原样解析](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/utils/paths.ts#L150)，之后不检查在不在工作目录里；系统提示词里写的也是 [`SKILL.md` 的绝对路径](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L381)，家目录里的技能照样读得到。我们的 `read` 出不了工作目录，所以技能只能在工作目录里，路径也写成相对的。文档提醒，项目里的技能可以让模型运行脚本、改文件，[信任一个陌生项目之前先看看它的技能](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/skills.md#L65)；我们没有信任这一层，工作目录里的技能都会加载。

**pi 递归地找技能。** [一个目录里有 `SKILL.md` 就是技能的根，不再往下找；否则继续进子目录](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L164)，技能目录的根上直接放的 `.md` 文件[也能当技能](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L262)。我们只看 `.afz/skills/` 下一层的目录。重名时 pi 同样是[先找到的留下，记一条冲突](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L437)；谁先谁后按[优先级排序](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/package-manager.ts#L255)，项目级在用户级前面。

**pi 的文件头用 `yaml` 库解析。** [`frontmatter.ts`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/utils/frontmatter.ts#L1) import 的是 `yaml` 的 `parse`，[两行 `---` 之间的内容整个交给它](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/utils/frontmatter.ts#L36)，试验 4 那种折行的写法也认。没有第二个 `---` 时，它[当作没有文件头](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/utils/frontmatter.ts#L19)；我们报错。`SKILL.md` 解析失败时[给一条警告，不加载](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L296)，和我们一样。

**技能名字与描述。** 名字[最长 64，只能是小写字母、数字和连字符，不以连字符开头或结尾，不含连续的连字符](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L92)；一般从目录发现的技能，[描述至少要有一个非空白字符](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L305)，[超过 1024 个字符会收到警告](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L117)；名字没写就[用目录名](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L321)。代码里写着[有警告也照样加载，除非没有描述](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L329)，文档的说法是[多数不合规矩的字段只给警告，不会让启动失败](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/skills.md#L7)。不同的是名字和目录名不一样时：pi [既不要求一样，也不警告](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/skills.md#L83)，文档说别的实现可能要求一样，所以一样的名字更便于移植；我们给一条警告，试验 3 的第二条就是它。

**pi 有 `disable-model-invocation`。** 文件头里写 [`disable-model-invocation: true`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L341)，这个技能就[不进系统提示词](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L359)，只能用 `/skill:名字` 调用。文档说它用于[只该通过命令使用的技能](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/skills.md#L53)。我们没有这个字段。

**系统提示词里的那一段格式相同，pi 多一行说明。** 同样是 XML，同样的前两行和 `<available_skills>`。第三行是 [`Resolve relative paths against the skill's directory (parent of SKILL.md). Use absolute paths in tool calls.`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L372)：pi 的路径是绝对的，让模型在工具调用里也用绝对路径；我们的路径是相对工作目录的，没有这一行。转义时 pi [还转义单引号](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L396)。第二行随工具变：有 `read` 时说用 read，[只有 `bash` 时说用 bash](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L369)；两个都没声明、但其中一个能间接用到时，[整段照放，第二行不点工具的名字](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/skills.ts#L371)；[两个都用不了时整段不放](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/system-prompt.ts#L174)。我们总写 read。

**`/skill:` 展开的格式相同，读不到文件时 pi 原样发出。** 块的写法[一字不差](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2327)，只是路径和目录都是绝对路径，三个值也都不转义；参数接在空行后面，[找不到技能原样透传](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2322)。读文件失败时，pi [通过扩展的错误事件报出来，然后返回原文](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2329)，`/skill:名字` 这串字会发给模型；我们返回错误，什么也不发。

**展开的顺序和时机相同。** pi 的 `prompt` 先[试扩展命令](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2186)，然后[先展开 `/skill:`，再展开模板](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2237)。插话和后续消息也展开：`steer`、`followUp` 共用的那个函数里同样[先技能后模板](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2358)，注释写着[展开技能命令和提示词模板，碰到扩展命令报错](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/agent-session.ts#L2373)。交互模式里运行中敲的一行，pi [交给 `prompt` 并标明是插话](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L3593)，走的也是这一套。

**pi 的模板占位符更多。** 除了 `$1`、`$@`、`$ARGUMENTS`，还有 [`${1:-默认值}`、`${@:-默认值}`、`${@:N}`、`${@:N:L}`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/prompt-templates.md#L40)；试验 5 里少给的 `$4`，在 pi 里可以写成 `${4:-正确性}`。数字不限一位，[`$10` 是第十个参数](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/prompt-templates.ts#L96)。同样是一次替换完，[参数里的 `$1` 不会再被替换](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/prompt-templates.ts#L89)。

**pi 选择了引号只在参数开头才算数，理由是词里的撇号要保持原样。** 源码注释写着[引号只在一个参数的开头才开始引用，所以词里的撇号保持字面](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/prompt-templates.ts#L47)，文档举的例子是 [`doesn't`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/prompt-templates.md#L49)。我们照 shell 的规矩，引号在词中间也算，`/review doesn't work` 里的 `'` 会开始一段引号，一直到结尾。没有闭合的引号，pi [把引号当普通字符，从那里重新解析](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/prompt-templates.ts#L63)；引号里 `\"` 是一个字面的引号。模板描述的缺省值同样取第一个非空行的前 60 个字符，[截断时 pi 在后面加 `...`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/prompt-templates.ts#L159)，我们不加。

**模板占了内置命令的名字，pi 不给诊断。** pi 只对[和内置命令重名的扩展命令给警告](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L836)。交互模式的提交处理先逐个比较内置命令，然后才交给 `prompt`。比如 [`/compact` 带不带参数都先被拦下](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L3522)，所以一个叫 `compact.md` 的模板在交互模式里运行不到。有的内置命令只拦完全相同的一行，比如 [`/tree`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L3496)，`/tree 参数` 会交给 `prompt`，照常展开同名的模板。pi [直接拿文件名去掉 `.md` 当模板名](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/prompt-templates.ts#L150)。本章的加载器会跳过三种名字并给出诊断：空名字、含空白字符的名字，以及内置命令名。模板之间重名，pi [先到的留下，记一条冲突](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/src/core/resource-loader.ts#L1200)；我们的模板只来自一个目录，文件名不会重复。

**pi 有 `/reload`。** 文档说会话中途改了技能或模板，[运行 `/reload`](https://github.com/earendil-works/pi/blob/v1.7.0/packages/coding-agent/docs/skills.md#L89)。我们没有，旁白 2 说了要重启的情况。

## 你现在手里有什么

回到开头：规矩越攒越多，全塞进系统提示词不行，那怎么办？提示词里只放名字、描述和路径，模型觉得用得上再用 `read` 读正文。读不读由模型决定，所以描述要写清楚；读不读得到由执行环境决定，所以技能放在工作目录里。模型没去读，你就用 `/skill:` 替它读。常敲的话写成模板，`/名字 参数` 在发出之前展开，模型看到的只是一条普通消息。

具体到代码，你手里有：

- `harness.ParseFrontmatter`：一行一个 `键: 值` 的文件头，不合格的行报错并带行号。
- `harness.LoadSkills`：`.afz/skills/<目录>/SKILL.md`，按目录名排序；没有描述、文件头坏了、解析完落在工作目录外的跳过；名字不合规矩、描述太长只警告；重名时先到的留下。
- 系统提示词里的 `<skills>` 段：每个技能的名字、描述和相对路径，按 XML 转义。
- `harness.LoadPromptTemplates` 和 `ExpandTemplate`：`.afz/prompts/*.md`，`$1` 到 `$9`、`$@`、`$ARGUMENTS`，参数像 shell 一样切开；名字为空、含空白字符或与内置命令重名的模板都会跳过。
- `AgentSession.Expand`：`/skill:名字` 和 `/模板名` 的展开。`Prompt`、`Steer`、`FollowUp` 都先展开，`Steer` 和 `FollowUp` 因此会返回错误。
- 交互模式的 `/skills`、`/prompts`，`afz` 在标准错误上打印加载时的诊断。

下一章是终章：地图上还有几块我们没写代码的部分，看看它们在 pi 里是什么样子。

## 这一章的文件

```changes
M cmd/afz/main.go
M cmd/afz/main_test.go
M demo/main.go
M harness/agent_session.go
M harness/agent_session_test.go
A harness/skills.go
A harness/skills_test.go
M harness/system_prompt.go
M harness/system_prompt_test.go
A harness/templates.go
A harness/templates_test.go
A modes/export_test.go
M modes/interactive.go
M modes/interactive_test.go
```
